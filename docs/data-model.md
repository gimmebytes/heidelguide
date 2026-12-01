# Data Model

All data lives in one SQLite file, `heidelberg.db`. The `internal/store` package owns it: `store.Store` wraps a `database/sql` connection, and every query is written as SQL in that package. The schema and seed data further down are generated from a database that `cmd/docgen` bootstraps exactly like the server does.

## Database driver

The store uses `modernc.org/sqlite`, a SQLite implementation in pure Go, registered under the driver name `sqlite`. No C compiler is needed, which is why the Docker build can use `CGO_ENABLED=0` (see [Docker and Deployment](deployment.md)). `store.Open` opens the file and pings it; SQLite creates the file if it does not exist. Tests open `:memory:` instead of a file.

The tables declare `FOREIGN KEY` clauses, but SQLite only enforces them on connections that run `PRAGMA foreign_keys = ON`, and the store never does. For example, `POST /landmarks/999/rating` stores a rating for a landmark that does not exist.

## Startup: migrations and seeding

`store.Store.Bootstrap` runs four steps in this order and wraps an error with the name of the failing step:

| Step | Method | Runs |
| --- | --- | --- |
| migrate | `store.Store.Migrate` | Every start: executes every statement in `store.migrations` |
| seed landmarks | `store.Store.Seed` | Only if the `landmarks` table is empty: inserts the landmarks from `store.seedData` with German and English texts in one transaction (listed under [Seeded landmarks](#seeded-landmarks)) |
| seed categories | `store.Store.SeedCategories` | Only if the `categories` table is empty: inserts the categories with German and English names in one transaction (listed under [Seeded categories](#seeded-categories)) |
| assign default categories | `store.Store.AssignDefaultCategories` | Every start: sets `category_id` (looked up by slug) and `highlighted` for every landmark ID in its assignment list |

There is no schema version table. The `CREATE TABLE IF NOT EXISTS` statements do nothing for tables that already exist. SQLite has no `ADD COLUMN IF NOT EXISTS`, so on an existing database the two `ALTER TABLE landmarks ADD COLUMN` statements fail with "duplicate column name", and `store.isDuplicateColumnError` lets `store.Store.Migrate` skip that error. Two consequences follow:

- Editing an existing `CREATE TABLE` statement changes nothing in a database that already has the table. Schema changes have to be new statements in `internal/store/migrations.go` that are safe to run on every start.
- Editing the seed texts in `internal/store/seed.go` or `internal/store/categories.go` changes nothing in an existing database, because seeding only fills empty tables. Delete `heidelberg.db` (for example with `make clean`) and restart to reseed. The category and highlight assignments are the exception: `store.Store.AssignDefaultCategories` runs on every start and overwrites manual changes to those two columns.

`store.Store.Seed` inserts landmarks without a `category_id`, so they briefly have the column default 1 until `store.Store.AssignDefaultCategories` sets the real category.

## Reading landmarks

`store.Store.ListLandmarks` and `store.Store.GetLandmark` join four tables for one locale and return `model.LandmarkView` values:

- `landmark_translations` is an inner join on the locale, so a landmark without a translation in that locale is left out (`store.Store.GetLandmark` then returns nil, the same as for an unknown ID).
- `categories` and `category_translations` are left joins. Without a translation the category name falls back to the slug.
- `store.Store.ListLandmarks` sorts highlighted landmarks first, then by ID.

Ratings have their own queries in `internal/store/ratings.go`; see [Ratings and Device IDs](ratings.md).

## Model types

| Type | Meaning |
| --- | --- |
| `model.Landmark` | One row of `landmarks`. `model.Landmark.YearDestroyed` is a pointer: nil means the landmark still stands. `model.Landmark.YearBuilt` is 0 when no year is recorded, and the detail page only shows a built year greater than 0. |
| `model.LandmarkTranslation` | One row of `landmark_translations`: name, description and history in one locale |
| `model.LandmarkView` | What the store returns and the templates use: `model.Landmark` and `model.LandmarkTranslation` embedded, plus the translated category name, slug and colour |

`model.Category`, `model.CategoryTranslation` and `model.LandmarkWithTranslation` are declared in `internal/model/landmark.go` but not used by the store or the handlers.

## The database file

- `heidelberg.db` is created in the working directory when the server starts, and seeded if it is empty.
- The file is tracked in git, although `.gitignore` lists it. Ratings you submit while testing change it; restore the committed copy with `git checkout -- heidelberg.db` if you do not want to commit them.
- `make clean` deletes it together with `bin/`.
- The Docker image does not contain it, so every container starts with a freshly seeded database (see [Docker and Deployment](deployment.md)).

## Schema

<!-- BEGIN GENERATED: schema (cmd/docgen; do not edit, run make docs) -->

_Generated by `cmd/docgen` from `internal/store/migrations.go`. Do not edit by hand; run `make docs`._

```mermaid
erDiagram
    categories {
        INTEGER id PK
        TEXT slug
        TEXT color
    }
    category_translations {
        INTEGER id PK
        INTEGER category_id FK
        TEXT locale
        TEXT name
    }
    landmark_translations {
        INTEGER id PK
        INTEGER landmark_id FK
        TEXT locale
        TEXT name
        TEXT description
        TEXT history
    }
    landmarks {
        INTEGER id PK
        REAL latitude
        REAL longitude
        TEXT image_filename
        INTEGER year_built
        INTEGER year_destroyed
        INTEGER category_id FK
        INTEGER highlighted
    }
    ratings {
        INTEGER id PK
        INTEGER landmark_id FK
        TEXT device_id
        INTEGER score
        TEXT created_at
        TEXT updated_at
    }
    categories ||--o{ category_translations : "category_id"
    landmarks ||--o{ landmark_translations : "landmark_id"
    categories |o--o{ landmarks : "category_id"
    landmarks ||--o{ ratings : "landmark_id"
```

### categories

| Column | Type | Not null | Default | Key |
| --- | --- | --- | --- | --- |
| `id` | INTEGER | yes (rowid alias) | — | PK |
| `slug` | TEXT | yes | — | — |
| `color` | TEXT | yes | — | — |

Unique: `slug`

### category_translations

| Column | Type | Not null | Default | Key |
| --- | --- | --- | --- | --- |
| `id` | INTEGER | yes (rowid alias) | — | PK |
| `category_id` | INTEGER | yes | — | FK → `categories.id` |
| `locale` | TEXT | yes | — | — |
| `name` | TEXT | yes | — | — |

Unique: `category_id, locale`

### landmark_translations

| Column | Type | Not null | Default | Key |
| --- | --- | --- | --- | --- |
| `id` | INTEGER | yes (rowid alias) | — | PK |
| `landmark_id` | INTEGER | yes | — | FK → `landmarks.id` |
| `locale` | TEXT | yes | — | — |
| `name` | TEXT | yes | — | — |
| `description` | TEXT | yes | — | — |
| `history` | TEXT | yes | — | — |

Unique: `landmark_id, locale`

### landmarks

| Column | Type | Not null | Default | Key |
| --- | --- | --- | --- | --- |
| `id` | INTEGER | yes (rowid alias) | — | PK |
| `latitude` | REAL | yes | — | — |
| `longitude` | REAL | yes | — | — |
| `image_filename` | TEXT | yes | — | — |
| `year_built` | INTEGER | yes | — | — |
| `year_destroyed` | INTEGER | no | — | — |
| `category_id` | INTEGER | no | `1` | FK → `categories.id` |
| `highlighted` | INTEGER | yes | `0` | — |

### ratings

| Column | Type | Not null | Default | Key |
| --- | --- | --- | --- | --- |
| `id` | INTEGER | yes (rowid alias) | — | PK |
| `landmark_id` | INTEGER | yes | — | FK → `landmarks.id` |
| `device_id` | TEXT | yes | — | — |
| `score` | INTEGER | yes | — | — |
| `created_at` | TEXT | yes | `datetime('now')` | — |
| `updated_at` | TEXT | yes | `datetime('now')` | — |

Unique: `landmark_id, device_id`

<!-- END GENERATED: schema -->

The `ratings.score` column also has a `CHECK(score >= 1 AND score <= 5)` constraint, which the generated tables above do not show.

## Seed data

### Seeded categories

<!-- BEGIN GENERATED: seed-categories (cmd/docgen; do not edit, run make docs) -->

_Generated by `cmd/docgen` from `internal/store/categories.go`. Do not edit by hand; run `make docs`._

| ID | Slug | Color | Name (de) | Name (en) |
| --- | --- | --- | --- | --- |
| 1 | `architecture` | `rose` | ARCHITEKTUR | ARCHITECTURE |
| 2 | `nature` | `emerald` | NATUR | NATURE |
| 3 | `history` | `amber` | GESCHICHTE | HISTORY |
| 4 | `culture` | `violet` | KULTUR | CULTURE |

<!-- END GENERATED: seed-categories -->

The colour is a Tailwind colour name; `handler.CategoryColorClass` turns it into the classes of the category pill.

### Seeded landmarks

<!-- BEGIN GENERATED: seed-landmarks (cmd/docgen; do not edit, run make docs) -->

_Generated by `cmd/docgen` from `internal/store/seed.go` and `internal/store/categories.go`. Do not edit by hand; run `make docs`._

| ID | Name (de) | Name (en) | Category | Highlight | Built | Destroyed | Image |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | Heidelberger Schloss | Heidelberg Castle | `architecture` | yes | 1214 | 1693 | `static/img/landmarks/castle.jpg` |
| 2 | Alte Brücke (Karl-Theodor-Brücke) | Old Bridge (Karl Theodor Bridge) | `architecture` | yes | 1788 | — | `static/img/landmarks/old_bridge.jpg` |
| 3 | Philosophenweg | Philosophers' Walk | `nature` | no | 1817 | — | `static/img/landmarks/philosophers_walk.jpg` |
| 4 | Heiliggeistkirche | Church of the Holy Spirit | `architecture` | no | 1398 | — | `static/img/landmarks/holy_spirit_church.jpg` |
| 5 | Studentenkarzer | Student Prison | `history` | yes | 1778 | — | `static/img/landmarks/student_prison.jpg` |
| 6 | Universitätsbibliothek Heidelberg | Heidelberg University Library | `culture` | no | 1905 | — | `static/img/landmarks/university_library.jpg` |
| 7 | Königstuhl | Königstuhl | `nature` | no | — | — | `static/img/landmarks/koenigstuhl.jpg` |
| 8 | Neckarwiese | Neckar Meadow | `nature` | no | — | — | `static/img/landmarks/neckar_meadow.jpg` |

— = not set

<!-- END GENERATED: seed-landmarks -->

The images are in `static/img/landmarks/`.
