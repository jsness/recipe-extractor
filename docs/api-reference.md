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

The recipe library's **Sort by** control offers title A to Z, title Z to A,
extracted newest first, and extracted oldest first. Sorting happens in the browser
after title filtering and does not require additional requests. The browser remembers
the selection across reloads and profile switches. Date comparisons use the full
timestamp. This additive response field needs no database migration.

## Recipe reminders

Migration `006_recipe_reminders.sql` renames the former notice column to
`reminder`, preserving previously saved text. Restart the backend after updating
so it applies the migration and exposes the renamed endpoint.

Recipe details include an optional `reminder` string, separate from extracted `notes`.
Reminders are written by users and are preserved during extraction updates. A reminder
appears above Ingredients in the UI, in printed recipes, and on the recipe’s
meal card in Weekly Plan. Grocery quantities use the recipe and serving settings.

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

## Weekly plans

Migration `008_weekly_plans.sql` adds a plan per profile and Monday. All weekly
plan operations require `X-Profile-Id`. Use an ISO Monday date such as `2026-12-14`.

| Method | Path | Action |
|---|---|---|
| `GET` | `/api/v1/weekly-plans/{week}` | Get the menu and grocery list. An unsaved week has revision `0`. |
| `PUT` | `/api/v1/weekly-plans/{week}` | Replace the menu and recalculate the grocery list. |
| `PATCH` | `/api/v1/weekly-plans/{week}/groceries` | Update grocery items and ingredient decisions. |
| `POST` | `/api/v1/weekly-plans/{week}/groceries/suggestion` | Request an Anthropic suggestion for a source that needs review. |

To save a menu, send `revision` and an ordered `meals` array. Omit
`default_servings` or send `0` to use each recipe's quantities as written.
An optional positive `default_servings` sets a weekly serving override.
A new meal takes a `recipe_id` from the active profile. Use the returned meal
`id` on subsequent saves to keep its recipe snapshot. Optional `servings` and
`base_servings` set a serving override for that meal and correct the recipe's
original serving count respectively. A meal override takes precedence over
a weekly override. Use `0` to clear either override. The optional
`day` is `0` for Monday through `6` for Sunday or `null` for any day.

Grocery changes send `revision` and `action`. Use `add` with item text in `value`,
`remove` with a manual item's `id`, or `status` with an item's `id` and a
`value` of `needed`, `pantry`, or `purchased`. Use `correct` with a grocery
source's `id` and a replacement ingredient line for the recipe's original yield.
An empty correction restores the original line. Responses include the new
revision, meals, grocery quantities, statuses, and contributing recipe lines.
A stale revision returns `409` and the client must reload the week.

Use `refresh` to rebuild a saved list from its planned recipes and retain checklist
decisions for unchanged requirements. Use `choose` with a source `id` and one of
its returned `options` as `value`. An empty value clears the choice. An unresolved
choice contributes no quantity to the other grocery rows. Optional items, pantry
prompts, and ingredients with unspecified amounts have a separate `kind` in the
list response and retain their original recipe lines.


The suggestion endpoint accepts a plan `revision` and a source `id` and returns a
`correction` and a `saved` flag. It sends only the selected ingredient line to
Anthropic and does not update the plan. Use `confirm_suggestion` with the same
source `id`, current `revision`, and the approved or edited correction in
`value` to apply it. Migration `009_grocery_interpretations.sql` stores confirmed
interpretations by profile, recipe, and source line so an unchanged line
can offer the saved suggestion in a later week. Each week still requires confirmation.
For a package, the correction can include its size, e.g.
`2 cans (14 oz each) diced tomatoes`.

In Pantry Check, `pantry_amount` takes the grocery item's `id` and a number or
fraction in `value`, using the unit shown on the grocery row. Use zero or an empty
value to clear the amount. The response includes `on_hand`, `remaining_min`, and
`remaining_max`. These quantities reflect pantry coverage while the original
`min` and `max` stay available for recipe and pantry views. When the amount on
hand covers the full requirement, the item moves to Covered by pantry.

For measured items, a `purchased` checkmark records the amount still needed.
For an actual amount purchased, use `purchase_amount` with the item's `id` and a
positive number or fraction in `value`. Purchases accumulate in
`purchased_amount` and reduce the remaining quantity after menu edits.
Use `clear_purchases` to clear the recorded amount or uncheck a completed
purchase to return it to the checklist. An older range checkmark credits
its original lower amount because the exact purchase was not recorded.

Use the `organize` grocery action to request a single whole-week optimization
through Anthropic. It uses recipe ingredient lines to suggest clearer names,
aisles and interpretations. The server still scales and adds compatible
quantities. Manual corrections, ingredient choices and tracked grocery rows
keep their current interpretation. The plan changes only after the full pass
succeeds, and unresolved lines stay in Needs review.
