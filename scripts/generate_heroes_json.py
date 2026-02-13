#!/usr/bin/env python3
from __future__ import annotations

import argparse
import datetime as dt
import hashlib
import json
import re
import time
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Dict, List, Optional, Tuple

import urllib.error
import urllib.request


OPENDOTA_BASE_URL = "https://api.opendota.com"
STEAM_CDN_BASE = "https://cdn.cloudflare.steamstatic.com"

DEFAULT_MIN_GAMES = 200
DEFAULT_TOP_N = 15
DEFAULT_TOP_K_ITEMS = 12
DEFAULT_PHASE_START_MAX_MIN = 20
DEFAULT_PHASE_MID_MAX_MIN = 40
DEFAULT_REQUEST_SLEEP_SEC = 1.05
DEFAULT_TIMEOUT_SEC = 30

LANE_ROLE_TO_LANE: Dict[int, str] = {
    1: "safe",
    2: "mid",
    3: "offlane",
    4: "other",
}

SUPPORTISH_ITEM_NAMES = {
    "ward_observer",
    "ward_sentry",
    "smoke_of_deceit",
    "dust",
}


def utc_now_iso() -> str:
    return dt.datetime.now(tz=dt.timezone.utc).replace(microsecond=0).isoformat().replace("+00:00", "Z")


def hero_key_from_npc_name(npc_name: str) -> str:
    return re.sub(r"^npc_dota_hero_", "", npc_name).strip().lower()


def ensure_dir(path: Path) -> None:
    path.mkdir(parents=True, exist_ok=True)


def stable_json_dump(data: Any, path: Path) -> None:
    ensure_dir(path.parent)
    with path.open("w", encoding="utf-8") as f:
        json.dump(data, f, ensure_ascii=False, indent=2, sort_keys=True)
        f.write("\n")


def percentile_to_1_10(p: float) -> int:
    if p <= 0:
        return 1
    if p >= 1:
        return 10
    return int(p * 9) + 1


def value_to_percentile(value: float, sorted_values: List[float]) -> float:
    n = len(sorted_values)
    if n <= 1:
        return 0.5

    import bisect

    left = bisect.bisect_left(sorted_values, value)
    right = bisect.bisect_right(sorted_values, value)
    mid_rank = (left + right - 1) / 2.0
    return mid_rank / (n - 1)


def normalize_media_url(value: Any, fallback_path: str) -> str:
    raw = str(value or "").strip()
    if raw.startswith("http://") or raw.startswith("https://"):
        return raw
    if raw.startswith("/"):
        return f"{STEAM_CDN_BASE}{raw}"
    return f"{STEAM_CDN_BASE}{fallback_path}"


@dataclass(frozen=True)
class FetchConfig:
    base_url: str
    cache_dir: Path
    sleep_sec: float
    timeout_sec: float


class OpenDotaClient:
    def __init__(self, cfg: FetchConfig) -> None:
        self.cfg = cfg
        ensure_dir(self.cfg.cache_dir)

    def _cache_path_for_url(self, url: str) -> Path:
        h = hashlib.sha256(url.encode("utf-8")).hexdigest()[:24]
        return self.cfg.cache_dir / f"{h}.json"

    def _http_get_json(self, url: str) -> Any:
        req = urllib.request.Request(
            url,
            headers={
                "Accept": "application/json",
                "User-Agent": "dota2-heroes-generator/2.0",
            },
            method="GET",
        )
        try:
            with urllib.request.urlopen(req, timeout=self.cfg.timeout_sec) as resp:
                raw = resp.read()
        except urllib.error.HTTPError as e:
            body = None
            try:
                body = e.read(2048)
            except Exception:
                body = None
            raise RuntimeError(f"HTTPError {e.code} for {url}; body={body!r}") from e
        except urllib.error.URLError as e:
            raise RuntimeError(f"URLError for {url}: {e}") from e

        try:
            return json.loads(raw.decode("utf-8"))
        except Exception as e:
            raise RuntimeError(f"Failed to parse JSON from {url}: {e}") from e

    def get_json(self, path: str) -> Any:
        url = self.cfg.base_url.rstrip("/") + "/" + path.lstrip("/")
        cache_path = self._cache_path_for_url(url)

        if cache_path.exists():
            with cache_path.open("r", encoding="utf-8") as f:
                return json.load(f)

        data = self._http_get_json(url)
        with cache_path.open("w", encoding="utf-8") as f:
            json.dump(data, f, ensure_ascii=False)

        time.sleep(self.cfg.sleep_sec)
        return data


def parse_item_ids_constants(item_ids_obj: Dict[str, str]) -> Dict[int, str]:
    out: Dict[int, str] = {}
    for k, v in (item_ids_obj or {}).items():
        try:
            item_id = int(k)
        except ValueError:
            continue
        out[item_id] = str(v)
    return out


def compute_lane_for_hero(lane_roles_rows: List[Dict[str, Any]], hero_id: int) -> Tuple[str, Dict[str, int]]:
    games_by_role: Dict[int, int] = {}
    for row in lane_roles_rows:
        try:
            row_hero_id = int(row.get("hero_id"))
            role = int(row.get("lane_role"))
            games = int(row.get("games") or 0)
        except (TypeError, ValueError):
            continue
        if row_hero_id != hero_id:
            continue
        games_by_role[role] = games_by_role.get(role, 0) + games

    lane_games: Dict[str, int] = {"safe": 0, "mid": 0, "offlane": 0, "other": 0}
    for role, games in games_by_role.items():
        lane = LANE_ROLE_TO_LANE.get(role, "other")
        lane_games[lane] = lane_games.get(lane, 0) + games

    lane = max(lane_games.items(), key=lambda kv: kv[1])[0]
    return lane, lane_games


def compute_support_score_from_item_popularity(
    item_popularity: Dict[str, Dict[str, int]],
    item_id_to_name: Dict[int, str],
) -> float:
    start_items = item_popularity.get("start_game_items") or {}
    if not start_items:
        return 0.0

    total = 0
    supportish = 0
    for item_id_str, cnt in start_items.items():
        try:
            item_id = int(item_id_str)
            count = int(cnt or 0)
        except (TypeError, ValueError):
            continue
        if count <= 0:
            continue
        total += count
        if item_id_to_name.get(item_id) in SUPPORTISH_ITEM_NAMES:
            supportish += count

    return (supportish / total) if total > 0 else 0.0


def compute_position(lane: str, roles: List[str], support_score: float) -> str:
    roles_set = {str(r).lower() for r in (roles or [])}
    has_support_role = "support" in roles_set
    supportish = support_score >= 0.10 or (support_score >= 0.05 and has_support_role)

    if lane == "mid":
        return "pos2"
    if lane == "safe":
        return "pos5" if supportish else "pos1"
    if lane == "offlane":
        return "pos4" if supportish else "pos3"
    if support_score >= 0.12:
        return "pos5"
    return "pos4" if has_support_role else "pos4"


def bucket_durations_winrates(
    durations: List[Dict[str, Any]],
    start_max_min: int,
    mid_max_min: int,
) -> Tuple[Optional[float], Optional[float], Optional[float], Dict[str, int]]:
    start_max_s = start_max_min * 60
    mid_max_s = mid_max_min * 60

    wins_start = games_start = 0
    wins_mid = games_mid = 0
    wins_late = games_late = 0

    for row in durations:
        try:
            duration_bin = int(row.get("duration_bin") or 0)
            games = int(row.get("games_played") or 0)
            wins = int(row.get("wins") or 0)
        except (TypeError, ValueError):
            continue
        if games <= 0:
            continue

        if duration_bin <= start_max_s:
            games_start += games
            wins_start += wins
        elif duration_bin <= mid_max_s:
            games_mid += games
            wins_mid += wins
        else:
            games_late += games
            wins_late += wins

    wr_start = (wins_start / games_start) if games_start else None
    wr_mid = (wins_mid / games_mid) if games_mid else None
    wr_late = (wins_late / games_late) if games_late else None
    return wr_start, wr_mid, wr_late, {"start": games_start, "mid": games_mid, "late": games_late}


def top_items_by_stage(
    item_popularity: Dict[str, Dict[str, int]],
    item_id_to_name: Dict[int, str],
    top_k: int,
) -> Dict[str, List[str]]:
    result: Dict[str, List[str]] = {}
    allowed = {"start_game_items", "early_game_items", "mid_game_items", "late_game_items"}
    for stage_key, items_map in item_popularity.items():
        if stage_key not in allowed:
            continue
        rows: List[Tuple[int, str]] = []
        for item_id_str, cnt in (items_map or {}).items():
            try:
                item_id = int(item_id_str)
                count = int(cnt or 0)
            except (TypeError, ValueError):
                continue
            if count <= 0:
                continue
            name = item_id_to_name.get(item_id)
            if not name or name == "ability_base" or name.startswith("recipe_"):
                continue
            rows.append((count, name))
        rows.sort(key=lambda t: (-t[0], t[1]))
        result[stage_key] = [name for _, name in rows[:top_k]]

    return {
        "start": result.get("start_game_items", []),
        "early": result.get("early_game_items", []),
        "mid": result.get("mid_game_items", []),
        "late": result.get("late_game_items", []),
    }


def compute_counters(
    matchups: List[Dict[str, Any]],
    hero_id_to_key: Dict[int, str],
    min_games: int,
    top_n: int,
) -> List[Dict[str, Any]]:
    rows: List[Dict[str, Any]] = []
    for entry in matchups:
        try:
            enemy_id = int(entry.get("hero_id"))
            games = int(entry.get("games_played") or 0)
            wins = int(entry.get("wins") or 0)
        except (TypeError, ValueError):
            continue
        if games < min_games:
            continue
        enemy_key = hero_id_to_key.get(enemy_id)
        if not enemy_key:
            continue
        winrate = wins / games if games else 0.0
        badness = max(0.0, 0.5 - winrate)
        rows.append({"hero": enemy_key, "games": games, "winrate": round(winrate, 4), "badness": badness})

    max_badness = max((r["badness"] for r in rows), default=0.0)
    for row in rows:
        row["score"] = round((row["badness"] / max_badness) if max_badness > 0 else 0.0, 4)

    counters = [r for r in rows if r["score"] > 0]
    counters.sort(key=lambda r: (-r["score"], -r["games"]))
    counters = counters[:top_n]
    for row in counters:
        del row["badness"]
    return counters


def extract_hero_extra_fields(hero_row: Dict[str, Any]) -> Dict[str, Any]:
    excluded = {
        "id",
        "name",
        "localized_name",
        "primary_attr",
        "attack_type",
        "roles",
        "img",
        "icon",
    }
    extra: Dict[str, Any] = {}
    for key, value in hero_row.items():
        if key in excluded:
            continue
        if isinstance(value, (str, int, float, bool)) or value is None:
            extra[key] = value
    return extra


def main() -> int:
    parser = argparse.ArgumentParser(description="Generate full Dota 2 heroes JSON using OpenDota.")
    parser.add_argument(
        "--out",
        default=str(Path("data") / "heroes.json"),
        help="Output JSON path (default: data/heroes.json)",
    )
    parser.add_argument("--cache-dir", default=str(Path(".cache") / "opendota"), help="Cache directory")
    parser.add_argument("--min-games", type=int, default=DEFAULT_MIN_GAMES, help="Min games for matchup rows")
    parser.add_argument("--top-n", type=int, default=DEFAULT_TOP_N, help="How many counters to keep for each hero")
    parser.add_argument("--top-k-items", type=int, default=DEFAULT_TOP_K_ITEMS, help="Top K items per stage")
    parser.add_argument("--start-max-min", type=int, default=DEFAULT_PHASE_START_MAX_MIN, help="Start phase max minutes")
    parser.add_argument("--mid-max-min", type=int, default=DEFAULT_PHASE_MID_MAX_MIN, help="Mid phase max minutes")
    parser.add_argument("--sleep-sec", type=float, default=DEFAULT_REQUEST_SLEEP_SEC, help="Sleep between uncached requests")
    parser.add_argument("--timeout-sec", type=float, default=DEFAULT_TIMEOUT_SEC, help="HTTP timeout seconds")
    parser.add_argument("--max-heroes", type=int, default=0, help="Limit hero count for debugging (0 = all)")
    args = parser.parse_args()

    cfg = FetchConfig(
        base_url=OPENDOTA_BASE_URL,
        cache_dir=Path(args.cache_dir),
        sleep_sec=max(0.0, float(args.sleep_sec)),
        timeout_sec=max(1.0, float(args.timeout_sec)),
    )
    client = OpenDotaClient(cfg)

    heroes = client.get_json("/api/heroes")
    if not isinstance(heroes, list):
        raise RuntimeError("Unexpected /api/heroes response shape")

    hero_id_to_key: Dict[int, str] = {}
    hero_id_to_base: Dict[int, Dict[str, Any]] = {}
    for hero_row in heroes:
        try:
            hero_id = int(hero_row.get("id"))
        except (TypeError, ValueError):
            continue

        npc_name = str(hero_row.get("name") or "")
        hero_key = hero_key_from_npc_name(npc_name)
        img_url = normalize_media_url(hero_row.get("img"), f"/apps/dota2/images/dota_react/heroes/{hero_key}.png")
        icon_url = normalize_media_url(hero_row.get("icon"), f"/apps/dota2/images/dota_react/heroes/icons/{hero_key}.png")

        hero_id_to_key[hero_id] = hero_key
        hero_id_to_base[hero_id] = {
            "id": hero_id,
            "key": hero_key,
            "npc_name": npc_name,
            "localized_name": hero_row.get("localized_name"),
            "primary_attr": hero_row.get("primary_attr"),
            "attack_type": hero_row.get("attack_type"),
            "roles": hero_row.get("roles") or [],
            "media": {
                "img_url": img_url,
                "icon_url": icon_url,
            },
            "extra": extract_hero_extra_fields(hero_row),
        }

    item_ids_obj = client.get_json("/api/constants/item_ids")
    item_id_to_name = parse_item_ids_constants(item_ids_obj if isinstance(item_ids_obj, dict) else {})
    lane_roles_rows = client.get_json("/api/scenarios/laneRoles")
    if not isinstance(lane_roles_rows, list):
        raise RuntimeError("Unexpected /api/scenarios/laneRoles response shape")

    hero_ids = sorted(hero_id_to_key.keys())
    if args.max_heroes and args.max_heroes > 0:
        hero_ids = hero_ids[: int(args.max_heroes)]

    per_hero: Dict[str, Dict[str, Any]] = {}
    phase_wr_start: Dict[str, float] = {}
    phase_wr_mid: Dict[str, float] = {}
    phase_wr_late: Dict[str, float] = {}

    for hero_id in hero_ids:
        hero_key = hero_id_to_key[hero_id]
        hero_base = hero_id_to_base[hero_id]

        matchups = client.get_json(f"/api/heroes/{hero_id}/matchups")
        durations = client.get_json(f"/api/heroes/{hero_id}/durations")
        item_popularity = client.get_json(f"/api/heroes/{hero_id}/itemPopularity")

        lane, lane_games = compute_lane_for_hero(lane_roles_rows, hero_id)
        support_score = compute_support_score_from_item_popularity(
            item_popularity=item_popularity if isinstance(item_popularity, dict) else {},
            item_id_to_name=item_id_to_name,
        )
        position = compute_position(
            lane=lane,
            roles=hero_base.get("roles") or [],
            support_score=support_score,
        )

        counters = compute_counters(
            matchups=matchups if isinstance(matchups, list) else [],
            hero_id_to_key=hero_id_to_key,
            min_games=int(args.min_games),
            top_n=int(args.top_n),
        )

        wr_start, wr_mid, wr_late, duration_games = bucket_durations_winrates(
            durations=durations if isinstance(durations, list) else [],
            start_max_min=int(args.start_max_min),
            mid_max_min=int(args.mid_max_min),
        )
        if wr_start is not None:
            phase_wr_start[hero_key] = wr_start
        if wr_mid is not None:
            phase_wr_mid[hero_key] = wr_mid
        if wr_late is not None:
            phase_wr_late[hero_key] = wr_late

        objects = top_items_by_stage(
            item_popularity=item_popularity if isinstance(item_popularity, dict) else {},
            item_id_to_name=item_id_to_name,
            top_k=int(args.top_k_items),
        )

        per_hero[hero_key] = {
            "lane": lane,
            "position": position,
            "counters": counters,
            "game": {
                "start": None,
                "mid": None,
                "late": None,
            },
            "objects": objects,
            "hero": {
                "id": hero_base["id"],
                "key": hero_base["key"],
                "npc_name": hero_base["npc_name"],
                "localized_name": hero_base["localized_name"],
                "primary_attr": hero_base["primary_attr"],
                "attack_type": hero_base["attack_type"],
                "roles": hero_base["roles"],
                "media": hero_base["media"],
                "extra": hero_base["extra"],
            },
            "sample": {
                "lane_games": lane_games,
                "support_score": round(float(support_score), 4),
                "durations_games": duration_games,
                "min_games_matchups": int(args.min_games),
            },
        }

    sorted_start = sorted(phase_wr_start.values())
    sorted_mid = sorted(phase_wr_mid.values())
    sorted_late = sorted(phase_wr_late.values())
    for hero_key, hero_obj in per_hero.items():
        wr_start = phase_wr_start.get(hero_key)
        wr_mid = phase_wr_mid.get(hero_key)
        wr_late = phase_wr_late.get(hero_key)

        s_score = percentile_to_1_10(value_to_percentile(wr_start, sorted_start)) if wr_start is not None else None
        m_score = percentile_to_1_10(value_to_percentile(wr_mid, sorted_mid)) if wr_mid is not None else None
        l_score = percentile_to_1_10(value_to_percentile(wr_late, sorted_late)) if wr_late is not None else None
        hero_obj["game"] = {"start": s_score, "mid": m_score, "late": l_score}

    out_obj: Dict[str, Any] = {
        "__meta": {
            "generated_utc": utc_now_iso(),
            "source": "opendota",
            "opendota_base_url": OPENDOTA_BASE_URL,
            "min_games": int(args.min_games),
            "top_n": int(args.top_n),
            "top_k_items": int(args.top_k_items),
            "phase_minutes": {
                "start_max": int(args.start_max_min),
                "mid_max": int(args.mid_max_min),
            },
            "score_method": "delta_winrate",
            "patch_policy": "weekly_or_on_patch",
            "schema_version": 2,
        }
    }
    out_obj.update(per_hero)
    stable_json_dump(out_obj, Path(args.out))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
