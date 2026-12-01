# Architecture

Heidelguide is one Go program, `cmd/server`, that renders HTML on the server with `html/template` and stores its data in a SQLite file. The browser gets complete pages; HTMX swaps in one HTML fragment (the rating widget) and Alpine.js holds small bits of client state (dark mode, star hover). There is no JSON API and no frontend build step.

## Packages and directories

| Path | Contents |
| --- | --- |
| `cmd/server` | The `main` package: opens the database, parses the templates, loads the docs, builds the router and listens on `PORT` |
| `cmd/docgen` | Generator and checker for the documentation (see [Development](development.md#documentation-tooling)) |
| `internal/handler` | HTTP handlers as methods on `handler.Handler`, the route table `handler.Handler.Routes`, the template data `handler.PageData` and the template functions |
| `internal/store` | SQLite access through `store.Store`: migrations, seeding, landmark and rating queries |
| `internal/model` | Plain structs such as `model.Landmark` and `model.LandmarkView` |
| `internal/i18n` | The German and English UI labels returned by `i18n.Labels` |
| `internal/middleware` | `middleware.RequestLogger`, which logs every request |
| `internal/docs` | Loads `docs/*.md` and renders it to HTML for `/docs` (`docs.Load`, `docs.Render`) |
| `templates/` | `templates/base.html` (layout), one file per page, and `templates/partials/rating_widget.html` |
| `static/` | Files served under `/static/`: vendored JavaScript in `static/js/`, images in `static/img/` |
| `docs/` | This documentation, as Markdown |
| `tests/` | Playwright browser tests |

## Components

```mermaid
flowchart LR
    Browser["Browser: HTMX, Alpine.js, Tailwind CDN script, Mermaid"]
    subgraph server [cmd/server]
        Logger["middleware.RequestLogger"]
        Router["chi router"]
        Handler["handler.Handler"]
        Files["http.FileServer on static/"]
        Store["store.Store"]
        Templates["templates/*.html"]
        Labels["i18n.Labels"]
        Docs["docs.Site, rendered from docs/*.md at startup"]
    end
    DB[("heidelberg.db (SQLite)")]
    Browser -->|"HTTP"| Logger
    Logger --> Router
    Router --> Handler
    Router -->|"/static/*"| Files
    Handler --> Store
    Store --> DB
    Handler --> Templates
    Handler --> Labels
    Handler --> Docs
```

## Startup

`main` in `cmd/server/main.go` runs these steps in order and exits with status 1 if any of them fails:

1. Sets a `log/slog` text logger on stdout at level Info as the default logger.
2. Opens the database with `store.Open` at `heidelberg.db`, a path relative to the working directory.
3. Calls `store.Store.Bootstrap`, which runs the migrations, seeds the landmarks, seeds the categories and assigns the default categories (see [Data Model](data-model.md)). It logs `database ready`.
4. Parses the templates. Each page (`templates/landing.html`, `templates/detail.html`, `templates/404.html`, `templates/docs.html`) is parsed together with `templates/base.html` into its own template set; the detail page also gets `templates/partials/rating_widget.html`. The rating widget is parsed a second time on its own for HTMX responses.
5. Loads and renders the documentation with `docs.Load` from `docs/`.
6. Creates the handler with `handler.New`, passing the store, the templates, `i18n.Labels` and the docs.
7. Creates a chi router, adds `middleware.RequestLogger` and registers every entry of `handler.Handler.Routes`.
8. Listens on `:$PORT`, with `PORT` defaulting to 8080.

```mermaid
sequenceDiagram
    participant M as main (cmd/server)
    participant S as store.Store
    participant T as html/template
    participant D as internal/docs
    participant R as chi router
    M->>S: store.Open("heidelberg.db")
    M->>S: Bootstrap()
    Note over S: Migrate, Seed, SeedCategories, AssignDefaultCategories
    M->>T: parse each page with templates/base.html
    M->>T: parse the rating widget on its own
    M->>D: docs.Load("docs")
    M->>M: handler.New(store, templates, labels, site)
    M->>R: Use(middleware.RequestLogger)
    M->>R: Method(rt.Method, rt.Pattern, rt.Handler) for each route
    M->>R: http.ListenAndServe(":" + PORT)
```

Because `heidelberg.db`, `templates/`, `static/` and `docs/` are relative paths, start the server from the repository root (`make run` does). Templates and docs are read once at startup, so a change to them needs a restart; `make dev` restarts automatically.

## Request flow

The route table lives in `internal/handler/routes.go` and is listed below. Every request passes `middleware.RequestLogger`, which logs method, path, status and duration after the handler returns. The page handlers `handler.Handler.Landing` and `handler.Handler.Detail` read the locale with `handler.getLocale`, query the store, fill a `handler.PageData` and execute the base.html template of their page. `handler.Handler.DocsPage` does the same without a store query, `handler.Handler.SubmitRating` returns only the rating widget (see [Ratings and Device IDs](ratings.md)), and `handler.Handler.SwitchLanguage` only sets a cookie and redirects.

This is the flow for a landmark detail page, `GET /landmarks/{id}`, handled by `handler.Handler.Detail`:

```mermaid
sequenceDiagram
    actor B as Browser
    participant L as middleware.RequestLogger
    participant R as chi router
    participant H as handler.Handler.Detail
    participant S as store.Store
    participant T as detail.html template set
    B->>L: GET /landmarks/3 (Cookie lang)
    L->>R: next.ServeHTTP
    R->>H: route /landmarks/{id}
    H->>H: parse id as integer
    alt id is not an integer
        H-->>B: 404 page (renderNotFound)
    end
    H->>H: getLocale reads cookie lang, default de
    H->>S: GetLandmark(id, locale)
    alt landmark not found
        H-->>B: 404 page (renderNotFound)
    end
    H->>S: GetRatingSummary(id, X-Device-ID header)
    H->>T: ExecuteTemplate(w, "base.html", PageData)
    T-->>B: 200 text/html
    L->>L: slog "request" with method, path, status, duration
```

A store error in `store.Store.GetLandmark` returns a plain-text 500. Errors from `store.Store.GetRatingSummary` (detail page) and `store.Store.GetAllRatingSummaries` (landing page) are ignored, and the page renders without ratings.

## Templates

`templates/base.html` contains the HTML head, the navigation bar and the footer, and renders the page body with `{{block "content" .}}`. Each page file defines `content` with `{{define "content"}}`. Handlers look up their page in `handler.Handler.Templates` by file name (for example "detail.html") and call `ExecuteTemplate(w, "base.html", data)`. Every page has its own template set, so the `content` definitions do not collide.

The detail page includes the rating widget with `{{template "rating_widget" .}}`. `handler.Handler.SubmitRating` executes the same `rating_widget` definition from the standalone set stored under the key "rating_widget.html", so the HTMX response is exactly the widget markup. See [Ratings and Device IDs](ratings.md).

The templates can call three functions, registered in `cmd/server/main.go`:

| Template function | Go function | Purpose |
| --- | --- | --- |
| `categoryColorClass` | `handler.CategoryColorClass` | Tailwind classes for a category colour (`rose`, `emerald`, `amber`, `violet`), stone as fallback |
| `seq` | `handler.Seq` | The integers from start to end, inclusive; the widget uses `seq 1 5` for the stars |
| `ratingFor` | `handler.RatingFor` | The average rating of a landmark formatted with one decimal, or an empty string when it has no ratings |

## Not-found handling

`handler.Handler.renderNotFound` sends status 404 with `templates/404.html`. It is used for non-numeric and unknown landmark IDs and for unknown docs pages such as `/docs/nope`. It always uses the German labels, even when the `lang` cookie is `en`. Paths that match no route, such as `/nope` or `/docs/` with a trailing slash, get chi's plain-text `404 page not found`, and a wrong method on a known path (for example `GET /language`) gets chi's 405.

## Routes

<!-- BEGIN GENERATED: routes (cmd/docgen; do not edit, run make docs) -->

_Generated by `cmd/docgen` from `internal/handler/routes.go`. Do not edit by hand; run `make docs`._

| Method | Path | Handler | Description |
| --- | --- | --- | --- |
| `GET` | `/` | `handler.Handler.Landing` | Landing page listing all landmarks (highlighted first) with their average ratings |
| `GET` | `/landmarks/{id}` | `handler.Handler.Detail` | Detail page for one landmark; unknown or non-numeric IDs render the 404 page |
| `POST` | `/landmarks/{id}/rating` | `handler.Handler.SubmitRating` | Stores the score (1-5) for the device in the X-Device-ID header and returns the updated rating widget fragment |
| `POST` | `/language` | `handler.Handler.SwitchLanguage` | Sets the lang cookie (de or en) and redirects (303) to the Referer or / |
| `GET` | `/docs` | `handler.Handler.DocsPage` | Documentation index rendered from docs/README.md |
| `GET` | `/docs/{page}` | `handler.Handler.DocsPage` | Documentation page rendered from docs/{page}.md; unknown pages render the 404 page |
| `GET` | `/static/*` | — | Serves files from the static/ directory |

<!-- END GENERATED: routes -->
