# Ratings and Device IDs

Visitors can rate every landmark with one to five stars on its detail page. There are no user accounts. Instead, each browser gets a random device ID, and the server keeps one rating per device and landmark.

## The device ID

The commit that added ratings calls this "device fingerprinting", but the app does not fingerprint the browser. An inline script in `templates/base.html`, which runs on every page, stores a random UUID from `crypto.randomUUID()` in `localStorage` under the key `device_id` if there is none yet. `.kiro/specs/landmark-rating/design.md` records why: a `localStorage` UUID is simple, privacy-friendly and good enough for a demo, and clearing the browser storage creates a new ID, which can then rate again.

The ID only leaves the browser as the `X-Device-ID` header of a rating request. The server stores it in `ratings.device_id`.

## The rating widget

`templates/partials/rating_widget.html` renders five star buttons and a text with the average and the number of ratings (or the `no_ratings` label). It combines Alpine.js and HTMX:

- **Alpine.js** holds `hoverScore`, `userScore` (the device's own score from `store.RatingSummary.UserScore`) and `avgScore` (the average, or 0 without ratings). While the pointer is on a star, exactly the stars up to the hovered one are amber, whatever the own score or the average is. While no star is hovered, star *i* is amber if `userScore` is at least *i*, or, if there is no own score, if `avgScore` is at least *i*. An average of 3.5 therefore lights three stars. Clicking a star sets `userScore` right away.
- **HTMX** attributes on each star send the request: `hx-post` to `/landmarks/{id}/rating`, `hx-vals` with the score, `hx-headers` that reads `device_id` from `localStorage` into the `X-Device-ID` header, and `hx-target="#rating-widget"` with `hx-swap="outerHTML"`, so the response replaces the whole widget.

The star buttons' `aria-label` is German ("N Sterne vergeben") in both languages.

## Submitting a rating

```mermaid
sequenceDiagram
    actor U as User
    participant W as Rating widget (Alpine.js and HTMX)
    participant H as handler.Handler.SubmitRating
    participant S as store.Store
    U->>W: click the fourth star
    W->>W: Alpine sets userScore = 4
    W->>H: POST /landmarks/1/rating, body score=4, header X-Device-ID
    H->>H: check id, X-Device-ID and score 1 to 5, else 400
    H->>S: UpsertRating(1, deviceID, 4)
    Note over S: INSERT, or UPDATE on conflict of (landmark_id, device_id)
    H->>S: GetRatingSummary(1, deviceID)
    S-->>H: Average, Count, UserScore
    H-->>W: 200 with the rating_widget fragment
    W->>W: HTMX replaces the widget element (outerHTML)
```

`handler.Handler.SubmitRating` answers as follows:

| Condition | Status | Body |
| --- | --- | --- |
| `{id}` is not an integer | 400 | `invalid landmark id` |
| No `X-Device-ID` header | 400 | `missing X-Device-ID header` |
| `score` is not an integer from 1 to 5 | 400 | `score must be 1-5` |
| A store error | 500 | `Internal Server Error` |
| Otherwise | 200 | The rating widget, rendered with the new summary and the labels of the current locale |

The handler does not check that the landmark exists, and SQLite does not enforce the foreign key (see [Data Model](data-model.md#database-driver)), so a rating for an unknown ID is stored.

## Storage

Ratings live in the `ratings` table ([schema](data-model.md#schema)):

- `UNIQUE(landmark_id, device_id)` allows one row per device and landmark.
- `CHECK(score >= 1 AND score <= 5)` rejects other scores in the database as well.
- `store.Store.UpsertRating` inserts a row or, on conflict, updates `score` and `updated_at`; `created_at` keeps the time of the first rating.

## Reading ratings

| Function | Used by | Returns |
| --- | --- | --- |
| `store.Store.GetRatingSummary` | `handler.Handler.Detail`, `handler.Handler.SubmitRating` | `store.RatingSummary` for one landmark: `Average` (0 without ratings), `Count` and the `UserScore` of the given device ID (0 if it has not rated) |
| `store.Store.GetAllRatingSummaries` | `handler.Handler.Landing` | A map from landmark ID to `store.RatingSummary` with `Average` and `Count`, only for landmarks that have ratings |

The landing page cards show the average through `handler.RatingFor` with one decimal, and nothing for landmarks without ratings.

## Own score after a page load

`handler.Handler.Detail` passes the `X-Device-ID` request header to `store.Store.GetRatingSummary`, but only the HTMX rating request sends that header; a normal page load does not. On a full page load the own score is therefore always 0, and the stars show the average until the user clicks a star. The device's rating is still stored, and the next click updates it instead of adding a second one.
