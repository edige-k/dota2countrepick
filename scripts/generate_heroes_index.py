#!/usr/bin/env python3
from __future__ import annotations

import argparse
import json
import re
from pathlib import Path
from typing import Any, Dict, List


def normalize_name_for_prefix_search(value: str) -> str:
    text = (value or "").strip().lower()
    text = re.sub(r"[^a-z0-9]+", " ", text)
    text = re.sub(r"\s+", " ", text).strip()
    return text


def load_json(path: Path) -> Dict[str, Any]:
    with path.open("r", encoding="utf-8") as f:
        data = json.load(f)
    if not isinstance(data, dict):
        raise RuntimeError("Expected root object in heroes.json")
    return data


def extract_index_rows(heroes_obj: Dict[str, Any]) -> List[Dict[str, Any]]:
    rows: List[Dict[str, Any]] = []
    for key, entry in heroes_obj.items():
        if key == "__meta" or not isinstance(entry, dict):
            continue
        hero = entry.get("hero")
        if not isinstance(hero, dict):
            continue

        localized_name = str(hero.get("localized_name") or key)
        hero_id = hero.get("id")
        try:
            hero_id_int = int(hero_id)
        except (TypeError, ValueError):
            hero_id_int = -1

        rows.append(
            {
                "id": hero_id_int,
                "key": str(key),
                "localized_name": localized_name,
                "normalized_name": normalize_name_for_prefix_search(localized_name),
            }
        )

    rows.sort(key=lambda r: (r["localized_name"].lower(), r["key"]))
    return rows


def main() -> int:
    parser = argparse.ArgumentParser(description="Generate heroes index for frontend search.")
    parser.add_argument(
        "--in",
        dest="input_path",
        default=str(Path("data") / "heroes.json"),
        help="Input heroes JSON path (default: data/heroes.json)",
    )
    parser.add_argument(
        "--out",
        dest="output_path",
        default=str(Path("data") / "heroes_index.json"),
        help="Output index JSON path (default: data/heroes_index.json)",
    )
    args = parser.parse_args()

    input_path = Path(args.input_path)
    output_path = Path(args.output_path)

    heroes_obj = load_json(input_path)
    rows = extract_index_rows(heroes_obj)

    output_path.parent.mkdir(parents=True, exist_ok=True)
    with output_path.open("w", encoding="utf-8") as f:
        json.dump(rows, f, ensure_ascii=False, indent=2)
        f.write("\n")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
