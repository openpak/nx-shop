# Changelog -- nx-shop

## Unreleased

- Mitigate `dragons` `/v2/elicenses/revoke` log/traffic flood from FW 23.5/23.6 consoles (`openpak/prds#768`):
  - Wrap `ServeHTTP` once via `sync.Once` and fold fast `2xx` `dragons` `/elicenses/revoke` responses into 60-second `httplog` summaries (errors and slow responses still log immediately).
  - Suppress the duplicate `[shop] dragons POST /elicenses/revoke` handler log line on no-op revokes (actual revocations still log) and add bounded per-device pacing (`pacer.go`: burst 4/10s free, 500ms pace above burst) for no-op revokes.
- Prevent stale `pushmo` download replays and cross-console sentinel device collisions (`openpak/prds#707`):
  - Automatically transition open `ShopTask` rows to `completed` (and advance `ShopEntitlement.Version`) when `atum` finishes serving the target `c2` content NCA (waiting for the patch NCA when a title has a published update; ignoring `HEAD`, `c1`, control/meta fetches, and partial ranges).
  - Expire uncompleted open tasks older than 24 h (`pushmoTaskMaxAge`) out of `pushmo` so abandoned, console-canceled, or legacy pre-fix queued tasks never replay when the `pushmo` ETag changes (e.g., on a Switch Patcher update).
  - Reject non-unique sentinel device identities (`openpak-device` and all-zero blanked-PRODINFO `did`s) from `deviceIdentity`, `beach` links, digital bundles, and `pushmo` device lookups, and prune any previously persisted sentinel links/redemptions from `shop_state` on startup.

## v0.5.11 — 2026-12-20

- Fix multi-account `pushmo` task shadowing (openpak/prds#636): collect and sort open download tasks newest-first (`CreatedAt DESC`, `UpdatedAt DESC`, insertion order `DESC`) across all accounts on a console/Penne registration before deduplicating by title ID, so a newer download request from one account is never shadowed by an older open task from an earlier account (which previously caused `pushmo` to return `304 Not Modified` and NIM to silently skip starting the install).

## v0.5.10 — 2026-12-20

- Fix Switch eShop WebProcess OOM/crash when opening **Game Items** with large Rewards catalogs (8,350+ items across 10 games): add server-side `game`, `q`, `has_art`, `offset`, and `limit` filtering/pagination plus `games` summary metadata to `GET /ashigaru/api/v1/game-items`, and update the storefront to render Game Items with game filter chips and fixed 25-item pages (5×5 grid).
- Reduce startup payload and eliminate duplicate `/game-items` fetches via a 5-item summary query (`?limit=5&has_art=1`) with in-flight request deduplication, and move Search's Game Items matching to server-side `?q=...&limit=10`.
- Register all hosted Switch Rewards games (display names and title IDs) in `gameMeta` so `GET /ashigaru/api/v1/game-items/icon` serves real icons instead of 404s, and replace the closure-scoped inline `onerror="this.outerHTML=GIFTBOX"` handler with a delegated capturing error listener.

## v0.5.9 — 2026-12-19

- Serve a dedicated unsupported-DLC notice page (instead of falling back to the OpenPak eShop main page) when a Switch game opens the eShop for DLC, add-on content, catalog tickets, retail product details, `mode=mini`, or non-system `src_app_id` launches. Includes a focused **Return to game** button and `B` footer/key binding that exit the shop applet cleanly (`endApplet` with `eshop://success` fallback). Also fixes client-side `route()` races where `section('highlights')` asynchronously overwrote detail/unavailable views and avoids passing a dummy callback to zero-argument `nxCall('endApplet', [], null)`.

## v0.5.8 — 2026-12-17

- Preserve native A-button handling in `window.nx.footer` (`setDefaultAssign('A')` instead of overriding `A` with `setAssign`) and remove the Search input's `Enter` `preventDefault()` / `blur()`+`setTimeout` workaround so selecting Search on Switch hardware opens the on-screen keyboard (`swkbd`).

## v0.5.7 — 2026-12-16

- Return an empty consumables array when a Switch game such as Fall Guys asks for paid product groups. Keep the existing device and account checks.

## v0.5.6 — 2026-12-14

- Handle termination during service restarts. Allow active requests up to six seconds to finish. Long-lived connections can close at the deadline.

## v0.5.1 -- 2026-12-02

- Cards #141, #148: add `stumble-guys` (`0100A9E01AE9A000`) to `gameIconID` so `GET /ashigaru/api/v1/game-items/icon?game=stumble-guys` serves the Stumble Guys Switch title icon for its Game Items section header.

## v0.5.0 -- 2026-11-06

- Card #152 (owner decision 2026-11-06): the on-console shop is laid out like the Switch eShop, in OpenPak colours. A top bar with the account icon, the Rewards points balance (once the console is linked) and the store name; a flat left menu (Home, Search, Browse, Game Items, Your Titles, Close); a Home page with a banner carousel and shelves of square tiles; frameless tiles with the name and price under the art; a detail page with art on the left, price and one button on the right (a locked chest shows a disabled "Needs <character>" button); Search with a keyword field, Search button and Category and Price filters. Light and dark themes. Points only, no money wording.

## v0.4.4 -- 2026-11-06

- Card #150: the tile badge says "Needs 3 characters" when a chest needs several; the detail page names them.

## v0.4.3 -- 2026-11-06

- Card #150: the Game Items screen follows the game's purchase rules. A chest the game would not sell yet (it holds skins for Wanda, Wormwood, Wortox or Wurt and the player has not unlocked that character) shows "Needs <character>" and no unlock button; the ledger refuses it too (409 `requires`).

## v0.4.2 -- 2026-11-06

- Pack art fills about 60% of the tile and the per-tile game line is gone (the section header names the game). Card #148 (owner rule 2026-11-06): the Game Items screen is grouped into one section per game, headed by the game's name and icon (`GET /ashigaru/api/v1/game-items/icon?game=`). Each pack shows only its own picture from the ledger; the game-icon stand-in is gone.

## v0.4.1 -- 2026-11-06

- Card #148: the ledger holds no per-pack art (game cosmetics host none), so a pack shows its game's own icon (Don't Starve Together: the Switch icon, the same the website draws), fetched from `NX_SHOP_ICON_BASE` (default https://openpak.org) and cached; the pack's own art wins if the ledger ever has some. Gift icon only when neither exists.

## v0.4.0 -- 2026-11-06

- Game items for Rewards points: `GET /ashigaru/api/v1/game-items` and `POST .../game-items/redeem` relay through shop-core (`NX_SHOP_CORE_URL`, `NX_SHOP_CORE_KEY`) to the Rewards ledger by the player's BAAS id; a Game Items section in the storefront lists them (DST Wilson packs) and unlocks them for points. Points only. Each pack shows its own art (`GET /ashigaru/api/v1/game-items/{item}/art`, relayed through shop-core; the gift icon only when it has none); the "All titles are free" note is hidden on the Game Items screens. Unset env: the section is hidden and nothing changes.

## v0.3.1 -- 2026-11-05

- Card #141: pearljam `GET /civil/v1/consumables/<id>/items` answers an empty, well-formed list (`consumable_items: []`, `length`/`total` 0, `inc_tax_message`) instead of `{}`. Don't Starve Together asks for its currency-pack list (`BOLTPACKS0000001`) at the main menu and before its in-game Shop; without `consumable_items` it logs "Error parsing JSON while receiving product list" and the Shop stays on "Loading...". OpenPak sells nothing for money, so the list is empty. Kept pearljam request dumps no longer contain tokens, cookies or Authorization values.

## v0.3.0 -- 2026-11-04

- Account erasure (card #120): `DELETE /internal/accounts/{account_id}/data` with `Authorization: Bearer $ACCOUNT_ERASE_KEY` on the internal listener (`NX_API_ADDR`, default `:20070`, container network; console hosts never reach it). Unset key = 503, bad key = 401, non-UUID = 400. Reply `{"service":"nx-shop","rows":N}`, one `account erased` log line.
- The OpenPak account is mapped to its Nintendo Account id (and BAAS user id) through nx-baas's existing identity API (read-only, `NX_CORE_URL`). Erased: entitlements (the library and purchases), download tasks, beach device links, bundle redemptions. The state document is written before memory changes, so a failed write deletes nothing and the call can be repeated. An account with no Switch identity is 0 rows.
- Kept: per-title download statistics (aggregate counters, no account), the catalog, the firmware blocklist. No wishlist is stored here.

## v0.2.8 -- 2026-11-03

- Release workflow pushes the image with `GHCR_TOKEN` like the other nx-* repos (the repo token was denied `read_package`, so v0.2.6 and v0.2.7 never published). No code change from v0.2.7.

## v0.2.7 -- 2026-11-03

- The shop's player and admin state (entitlements, download tasks, device links, per-title stats, bundle redemptions, firmware blocklist) now lives in Postgres, table `shop_state` (one jsonb document, pool of 2), instead of `state.json` on the volume. `NX_SHOP_DATABASE_URL` is required; the service exits at start without it or if the database is unreachable.
- An existing `state.json` is imported once into an empty database, the counts are verified by reading the row back and logged, and the file is kept untouched. The catalog stays in `catalog.json` (content); `state.json`'s catalog mirror is no longer read.
- Tests: restart-in-Postgres and one-time-import tests (`NX_SHOP_TEST_DATABASE_URL`); the existing suite runs on an in-memory store.

## v0.2.6 -- 2026-11-03

- Every HTTP request now writes one access line to stderr: `http <method> <host> <path> -> <status> <ms>ms ua=...` (shared `nx-common/httplog`, vendored). The query string, headers and bodies are never logged; before, the request line carried the full URI including the query, and no status or duration. `/healthz` is skipped.
