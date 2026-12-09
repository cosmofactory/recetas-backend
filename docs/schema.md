# Database schema

Written by hand from `db/migrations/` (00002–00012); the migrations are the source of truth.

## Conventions

Every human-readable field lives in a `*_translations` table keyed by its parent plus `locale`, which references the `locales` table (`en`, `es`, `ru`). Imports must supply all three locales (D-BE3-3). Regional dish names (`region_regional_dishes.name`) are Spanish proper names, so they're stored once and not translated. Keys (`regions.key`, `dishes.key`, `variations.recipe_key`) are ASCII slugs matching `^[a-z0-9]+(-[a-z0-9]+)*$`, enforced by check constraints. Editorial order is `regions.sort_order` and `dishes.sort_order`, both unique. Variations have no rank or `is_primary` column: a dish's variations are all equal and are listed in region order, then its Spanish (Spain-wide) variations by `position`, the bundle order within the dish (D-ESP-4). A Spanish variation has `region_id` NULL and a `slug` (a check enforces exactly one of the two; the slug is unique within the dish); `esp` is never a `regions` row (D-ESP-1). `variations.score` is the hidden importance score (stack.md X15): it orders the dish list (by the sum over each dish's variations, derived in the query, never stored) and region lists, and is never returned by the API. Every foreign key from a child to its parent is `ON DELETE CASCADE` and is backed by an index; foreign keys to `locales` are `RESTRICT`. Tables with `updated_at` keep it current with the `set_updated_at()` trigger. A recipe's time is stored as `time_minutes`, an integer the frontend formats (D-BE3-1); the optional `recipe_translations.time_note` adds text such as "+ soaking", and a recipe without a note has no rows there.

## Tables

| Table | Key | Columns and constraints |
|-------|-----|-------------------------|
| `locales` | `code` | Seeded with `en`, `es`, `ru` |
| `regions` | `id` | `key` unique slug, `sort_order` unique, `tile_color` `#RRGGBB`, timestamps |
| `region_translations` | `(region_id, locale)` | `name`, `map_label`, `description` |
| `region_regional_dishes` | `(region_id, position)` | `name` (untranslated) |
| `dishes` | `id` | `key` unique slug, `sort_order` unique, `course` (`tapas\|mains\|desserts\|basics`), `season` (`summer\|winter\|easter\|all`), flags `is_vegetarian`, `is_seafood`, `has_pork`, `is_quick`, `is_slow_cooked` (default false), nullable `photo_thumb`/`photo_card`/`photo_hero`, nullable `photo_credit jsonb` (see below), timestamps |
| `dish_translations` | `(dish_id, locale)` | `name`, `description` |
| `variations` | `id` | `dish_id`, nullable `region_id` (NULL for a Spanish variation), unique `(dish_id, region_id)`, nullable `slug` (set exactly when `region_id` is NULL; unique `(dish_id, slug)` among Spanish variations), `position` (`> 0`, unique `(dish_id, position)`, deferrable), `recipe_key` unique slug, nullable photo keys and `photo_credit jsonb`, `score double precision` default 0, `>= 0` |
| `variation_translations` | `(variation_id, locale)` | `name`, `description` |
| `recipes` | `id` | `variation_id` unique (1:1), `time_minutes > 0`, `base_servings` 1–20 |
| `recipe_translations` | `(recipe_id, locale)` | `time_note` (optional per recipe) |
| `recipe_ingredients` | `(recipe_id, position)` | `quantity numeric(10,3) > 0`, `unit` NULL (counted) or `g\|ml\|tsp` |
| `recipe_ingredient_translations` | `(recipe_id, position, locale)` | `name` |
| `recipe_steps` | `(recipe_id, position)` | none beyond the key |
| `recipe_step_translations` | `(recipe_id, position, locale)` | `text` |
| `recipe_tips` | `(recipe_id, position)` | none beyond the key; 0–3 per recipe (the importer's limit), no rows means no tips |
| `recipe_tip_translations` | `(recipe_id, position, locale)` | `text` |
| `content_versions` | `id` | `imported_at`, `source`, `checksum`; the latest row feeds the API ETag |

Positions are 1-based.

`photo_credit` (00012, CNT-6) is the credit of a free photo, covering every photo role of its dish or variation; NULL means a generated photo or none. It holds the bundle's credit object as is (`{"author", "authorUrl", "license", "licenseUrl", "sourceUrl", "title", "cropped"}`, `authorUrl` and `title` may be null); a check requires an object with `author`, `license`, `licenseUrl`, `sourceUrl` and `cropped`. It's `jsonb` rather than seven columns per table because it's always read and written whole, never filtered or joined on, and its rules (licence codes, URL schemes) are the importer's.

## ERD

Translation tables also reference `locales`; those edges are left out for readability.

```mermaid
erDiagram
    regions ||--o{ region_translations : ""
    regions ||--o{ region_regional_dishes : ""
    regions ||--o{ variations : ""
    dishes ||--o{ dish_translations : ""
    dishes ||--o{ variations : ""
    variations ||--o{ variation_translations : ""
    variations ||--|| recipes : ""
    recipes ||--o{ recipe_translations : ""
    recipes ||--o{ recipe_ingredients : ""
    recipes ||--o{ recipe_steps : ""
    recipes ||--o{ recipe_tips : ""
    recipe_ingredients ||--o{ recipe_ingredient_translations : ""
    recipe_steps ||--o{ recipe_step_translations : ""
    recipe_tips ||--o{ recipe_tip_translations : ""

    regions {
        bigint id PK
        text key UK
        int sort_order UK
        text tile_color
    }
    dishes {
        bigint id PK
        text key UK
        int sort_order UK
        text course
        text season
    }
    variations {
        bigint id PK
        bigint dish_id FK
        bigint region_id FK "NULL for esp"
        text slug "esp only"
        int position
        text recipe_key UK
        double score
    }
    recipes {
        bigint id PK
        bigint variation_id FK,UK
        int time_minutes
        int base_servings
    }
    recipe_ingredients {
        bigint recipe_id PK,FK
        int position PK
        numeric quantity
        text unit
    }
    recipe_steps {
        bigint recipe_id PK,FK
        int position PK
    }
    recipe_tips {
        bigint recipe_id PK,FK
        int position PK
    }
    content_versions {
        bigint id PK
        timestamptz imported_at
        text source
        text checksum
    }
```
