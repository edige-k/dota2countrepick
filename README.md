## Dota 2 heroes JSON

Этот репозиторий генерирует **большой JSON** по всем героям Dota 2, используя публичный API OpenDota.

### Быстрый старт

```bash
python scripts/generate_heroes_json.py
```

Результат: `data/heroes.json`

### Ручные правки (чтобы не “слетали”)

Файл `data/heroes.json` генерируется из статистики и при следующем запуске будет перезаписан.
Чтобы **вручную исправлять** любые поля и сохранять правки, используй `data/overrides.json`.

Формат:

```json
{
  "storm_spirit": {
    "counter_picks": ["huskar", "viper"],
    "counter-peaks": ["huskar", "viper"],
    "game": { "start": 5, "mid": 10, "late": 7 },
    "objects": { "start": ["tango", "branches"] }
  }
}
```

Запуск (по умолчанию overrides уже подключены):

```bash
python scripts/generate_heroes_json.py --overrides data/overrides.json
```

### Формат `data/heroes.json`

Корневой объект:
- `__meta`: метаданные генерации (дата, параметры, версия схемы)
- `<hero_key>`: объект героя, где `hero_key` это строка вроде `storm_spirit`, `axe` и т.д.

Поля героя:
- `lane`: `"safe" | "mid" | "offlane" | "other"` (из OpenDota `laneRoles`)
- `position`: `"pos1" | "pos2" | "pos3" | "pos4" | "pos5"` (эвристика, см. ниже)
- `counter_picks`: массив `hero_key` — самые неприятные матчапы (низкий winrate героя против них)
- `counter-peaks`: алиас `counter_picks` (оставлен для совместимости с исходной просьбой)
- `game`: `{ "start": 1..10 | null, "mid": 1..10 | null, "late": 1..10 | null }`
- `objects`: `{ "start": string[], "early": string[], "mid": string[], "late": string[] }` — топ предметов по стадиям
- `hero`: базовые сведения (id, localized_name, primary_attr, attack_type, roles)
- `sample`: служебные показатели (разбивка игр по лейнам, support_score, объёмы данных)

### Как считаются ключевые поля

**Контрпики** (`counter_picks`):
- берём `/api/heroes/{id}/matchups`
- фильтруем `games_played >= min_games` (по умолчанию 200)
- сортируем по winrate героя (wins/games_played) по возрастанию
- берём top-N (по умолчанию 10)

**Сила по стадиям** (`game.start/mid/late`):
- берём `/api/heroes/{id}/durations` (бин — секунды)
- считаем winrate отдельно для фаз:
  - start: `duration_bin <= 20m`
  - mid: `20m < duration_bin <= 40m`
  - late: `duration_bin > 40m`
- переводим winrate в оценку 1..10 через процентиль среди всех героев в этой фазе

**Предметы** (`objects`):
- берём `/api/heroes/{id}/itemPopularity`
- маппим `item_id -> item_name` через `/api/constants/item_ids`
- выкидываем `recipe_*` и `ability_base`
- берём top-K по count (по умолчанию 12)

**Лейн** (`lane`):
- берём `/api/scenarios/laneRoles`
- суммируем `games` по `lane_role` для героя (по всем `time`)
- берём лейн с максимальным количеством игр

**Позиция** (`position`):
- базово: `mid -> pos2`, `safe -> pos1`, `offlane -> pos3`
- если герой выглядит саппортом по стартовым предметам (`ward_observer`, `ward_sentry`, `smoke_of_deceit`, `dust`)
  и/или роли `Support`, то:
  - `safe -> pos5`
  - `offlane -> pos4`
  - `other -> pos4/pos5`

### Параметры генерации

Посмотреть все флаги:

```bash
python scripts/generate_heroes_json.py --help
```

