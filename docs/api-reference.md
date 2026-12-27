# API Reference

The library API lives under `/api/v1`. It relies on the deployment's authentication layer.

| Method | Path | Description |
|---|---|---|
| `GET` | `/api/v1/profiles` | List available profiles. |
| `POST` | `/api/v1/profiles` | Create a profile. Body: `{"name": "Weeknight"}`. |
| `POST` | `/api/v1/recipes` | Submit a URL for extraction. Body: `{"url": "https://..."}`. Returns `extraction_id` and initial `status`. |
| `GET` | `/api/v1/recipe-extractions/{id}` | Poll extraction status. Status values: `queued`, `extracting`, `done`, `failed`. |
| `GET` | `/api/v1/archived-snapshot?url=...` | Find an available Wayback snapshot. Returns `archived_url` and `timestamp`, or `404` when none is available. |
| `GET` | `/api/v1/recipes` | List saved recipes for the active profile. Requires header `X-Profile-Id`. |
| `GET` | `/api/v1/recipes/search` | Search summaries within the active profile. Requires `X-Profile-Id`. |
| `GET` | `/api/v1/recipes/{id}` | Get full recipe details for the active profile. Requires header `X-Profile-Id`. |
| `DELETE` | `/api/v1/recipes/{id}` | Delete a saved recipe in the active profile. Requires header `X-Profile-Id`. Returns `204` on success and `404` if the recipe does not exist. |
| `PATCH` | `/api/v1/recipes/{id}/reminder` | Save or remove a user reminder. Requires `X-Profile-Id`. Body: `{"reminder":"Use less salt next time."}`. Returns updated recipe details. |
| `GET` | `/healthz` | Health check. |

Library recipe and extraction endpoints require the `X-Profile-Id` header.

Fetching and archive lookups use bounded retries. When an archived extraction
fails, the worker can try up to two alternative captures. The saved recipe's
`source_url` identifies the successful capture; the extraction's `source_url`
remains the submitted URL. See [Extraction Reliability](extraction-reliability.md)
for limits and diagnostics.

## Recipe list and sorting

`GET /api/v1/recipes` returns summaries containing `id`, `title`, `created_at`, and
`original_servings` when the recipe yield gives a single serving count. It also
includes `reminder` when the profile has saved one:

```json
[
  {
    "id": "e5f6g7h8-...",
    "title": "Chocolate Chip Cookies",
    "created_at": "2026-03-28T12:00:00Z"
  }
]
```

`created_at` is the timestamp when the recipe was first successfully saved to the
active profile. Extraction updates preserve it. It is not the source publication,
extraction job creation, or archive capture date. The list remains newest first
by default; an empty profile returns `[]`.

The unfiltered library sorts locally and remembers the chosen title or extraction order across reloads and profile switches. Weekly Menu continues to use the full list.

## Recipe search

`GET /api/v1/recipes/search` requires `X-Profile-Id`. The Go entry point is `app.SearchRecipes(ctx, profileID, core.RecipeSearch{...})`. No new migration or PostgreSQL extension is required.

| Parameter | Meaning |
|---|---|
| `q` | Search titles, ingredient lines and personal Reminders. |
| `include` | Repeat once per required ingredient. |
| `match` | `all` (default) or `any` for included ingredients. |
| `exclude` | Repeat to exclude recipes matching any listed ingredient. |
| `has_reminder` | `true` or `false`. Omit for either. |
| `reminder` | Case-insensitive substring of the personal Reminder. |
| `sort` | `relevance` (default), `title-asc`, `title-desc`, `extracted-asc`, or `extracted-desc`. |
| `limit`, `offset` | Page size 1–100 (default 20) and zero-based offset (default 0). |

Filters combine with AND. Each ingredient term must match a single ingredient line. Different terms can match different lines. PostgreSQL English full-text matching handles word order and stemming. Selected whole ingredient names expand to aliases, including chuck roast and beef chuck. Group headings and instructions are excluded. Relevance ranks exact titles, title substrings, full-text title matches, ingredient matches and then Reminder substrings. Ties use newest first, then title and ID.

For example, `/api/v1/recipes/search?include=chicken&include=spinach&exclude=celery` requests both chicken and spinach without celery. Use `?q=chuck+roast` to search all fields. Each response contains `total` before pagination and a `results` array of summaries, optionally including `matched_ingredients` (original lines) and `matched_reminder` (true). An empty page returns `results: []`.

Text terms are limited to 150 characters each and at most 20 combined include/exclude terms. Invalid limits, unsupported filter modes and empty ingredient terms return HTTP 400.

## Recipe reminders

Migration `006_recipe_reminders.sql` renames the former notice column to
`reminder`, preserving previously saved text. Restart the backend after updating
so it applies the migration and exposes the renamed endpoint.

Recipe details include an optional `reminder` string, separate from extracted `notes`.
Reminders are written by users and are preserved during extraction updates. A reminder
appears above Ingredients in the UI, in printed recipes, and on the recipe’s
meal card in Weekly Menu.

Use `PATCH /api/v1/recipes/{id}/reminder` with `Content-Type: application/json` and
the active profile's `X-Profile-Id` header to add or edit a reminder:

```json
{"reminder":"Use less salt next time.\nBake five extra minutes."}
```

Send `{"reminder":""}` to remove it. Leading/trailing whitespace is trimmed;
whitespace-only text also removes the reminder. Internal line breaks are preserved.
Success returns `200` with full recipe details; `reminder` is omitted after removal.
Missing/null/non-string reminders, unknown fields, malformed JSON, or invalid IDs
return `400`. Missing recipes and recipes outside the requested profile return
`404`; unexpected persistence errors return `500`. Only the reminder is updated.

For database integration tests, set `RECIPE_TEST_DATABASE_URL` to a disposable
PostgreSQL database before running `go test ./...` from `server/`. The reminder test
applies migrations and creates temporary fixtures. Without that variable, the
database integration test is skipped.

## Recipe sharing

Migration `007_recipe_sharing.sql` assigns a random UUID to existing and new recipes. Sharing starts disabled. Updates to the saved recipe, including Reminder changes, appear at the current share link without changing its UUID.

The following operations require the recipe's `X-Profile-Id` and belong behind the deployment's authentication layer:

| Method | Path | Action |
| --- | --- | --- |
| `GET` | `/api/v1/recipes/{id}/share` | Read the current link. |
| `PUT` | `/api/v1/recipes/{id}/share` | Enable sharing, preserving any active link. |
| `POST` | `/api/v1/recipes/{id}/share` | Enable sharing with a new UUID and invalidate any previous link. |
| `DELETE` | `/api/v1/recipes/{id}/share` | Disable sharing and invalidate the link. Enabling again issues a different link. |

Each returns `200` with `{"url":"/recipe/{guid}"}` or `{"url":null}` when sharing is disabled. If configured, `PUBLIC_BASE_URL` makes the link absolute.

Anonymous visitors use `/recipe/{guid}`. The page reads `GET /api/public/recipes/{guid}`, which supports no mutations and returns only recipe content, including the Reminder when present. Unknown, inactive, and revoked UUIDs return `404`. The response uses `Cache-Control: no-store`.

### Copy a recipe to another profile

`POST /api/v1/recipes/{id}/copy` uses the source profile's `X-Profile-Id` header and accepts a destination profile ID.

```json
{"destination_profile_id":"00000000-0000-4000-8000-000000000000"}
```

The endpoint returns `201` with `{"id":"<new recipe ID>"}`. The copy contains the saved recipe content, source URL, and current Reminder. Edits to either Reminder affect only that profile's copy. The copy starts with public sharing off and receives a separate GUID. Related recipes and extraction history stay with their original profiles.

Malformed requests or selecting the source profile return `400`. A missing recipe, a recipe outside the source profile, or a missing destination returns `404`. A matching source URL in the destination returns `409` and preserves the destination recipe. No migration is required.

## Example: Create a Profile

```bash
curl -X POST http://localhost:8080/api/v1/profiles \
  -H "Content-Type: application/json" \
  -d '{"name": "Weeknight"}'
```

```json
{
  "id": "a1b2c3d4-...",
  "name": "Weeknight",
  "created_at": "2026-03-28T12:00:00Z"
}
```

## Example: Submit a URL

```bash
curl -X POST http://localhost:8080/api/v1/recipes \
  -H "Content-Type: application/json" \
  -H "X-Profile-Id: a1b2c3d4-..." \
  -d '{"url": "https://example.com/chocolate-chip-cookies"}'
```

```json
{
  "extraction_id": "a1b2c3d4-...",
  "status": "queued"
}
```

## Example: Poll Status

```bash
curl http://localhost:8080/api/v1/recipe-extractions/a1b2c3d4-... \
  -H "X-Profile-Id: a1b2c3d4-..."
```

```json
{
  "id": "a1b2c3d4-...",
  "source_url": "https://example.com/chocolate-chip-cookies",
  "status": "done",
  "recipe_id": "e5f6g7h8-..."
}
```

## Weekly Menu

Migration `008_weekly_plans.sql` stores an ordered menu per profile and Monday.
Send `X-Profile-Id` and use an ISO Monday date for `{week}`, e.g. `2026-12-14`.

- `GET /api/v1/weekly-plans/{week}` returns `week_start`, `revision`, `default_servings` and `meals`. An unsaved week starts at revision 0.
- `PUT /api/v1/weekly-plans/{week}` saves the ordered menu with its current `revision`. A stale revision returns 409. Reload the week before retrying.

Send up to 35 meals. Use `recipe_id` for new entries and retain the returned meal `id` for existing entries.
An optional `day` runs from Monday (0) to Sunday (6), or null for any day.
A meal's `servings` overrides the week's `default_servings` (1–100). Zero or omitted means inherit, falling back to the recipe as written.
The response includes the saved title, yield, original ingredient groups and detected `original_servings` for each meal.
Use `base_servings` (1–10000) to specify the original count manually.
The clipboard export includes these original quantities, serving targets and current Reminders from the recipe library.
