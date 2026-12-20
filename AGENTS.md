# AGENTS.md

## Commands

```bash
go test ./...             # All tests
make dev                  # Run with hot reload (auto-applies migrations + muni bundle)
make all                  # Build all helper binaries into bin/
templ generate            # Regenerate templ → Go
npm run css               # Rebuild SCSS → CSS
npm run build:js          # Type-check + rebuild TS → JS
npm run lint              # ESLint static/ and web/
```

Other targets (`muni-extract`, `muni-publish`, `test-integration`, `perftest`, `ogshot`, `fetcher`, backups) are in `Makefile` and [docs/development.md](docs/development.md).

## Key Patterns & Invariants

- **Route → Handler → ViewModel → Template** for all pages.
- **pgx/v5** plain SQL, no ORM.
- **Generated files — never edit directly:** `*_templ.go` (run `templ generate`) or `static/css/style.css` (edit SCSS partials `_tokens.scss`, `_mixins.scss`, `_placeholders.scss`, `_budget.scss`, `_transit.scss`, `_council.scss` and run `npm run css`).
- **Standalone Go tools** live in `cmd/`, not `scripts/`.
- **Curated data** (councillors, budget, council votes, wards) ships as signed muni bundles applied automatically on boot — no manual seed step.
- **Transit data:** GTFS-RT writes to append-only `transit_*` tables. `Service` does not cache report/reference queries in memory — optimize the requested range and aggregate in SQL. Browser cache-control uses named strategies in `internal/cache/cache.go`.
- **Analytics:** Server-side GoatCounter middleware (`internal/analytics`) — no client JS, pixels, cookies, or bot pre-filtering.

## UI & CSS Rules

Terminal aesthetic (Solarized cream light / green phosphor dark). Never hardcode hex; use CSS custom properties and `color-mix()`.

- `--accent` is interactive (links/buttons/focus); `--heading` is headings/labels — never swap them.
- Snap spacing, type, weight, and radius to `_tokens.scss`; `--font-mono` is the only typeface.
- Badges/pills: `%badge-base` + `%badge-info`/`%badge-action` + symmetric `badge-light-hue`/`badge-dark-hue` mixins (mirror both themes).
- Cards: `%card-accent` (list rows) vs `%card-base` (standalone); never on table cells.
- Segmented controls: `@extend %segmented-shell` (`_placeholders.scss`) with flush children (no `gap`/`margin`).
- Responsive toolbars: CSS grid with named areas + `display: contents` on group wrappers; never `flex-wrap` a labeled toolbar.

## Docs (read before editing the area)

- [docs/architecture.md](docs/architecture.md) — Stack, request flow, muni bundle provenance
- [docs/development.md](docs/development.md) — Local setup, commands, helper CLIs
- [docs/database.md](docs/database.md) — Schema, PostGIS, indexes, pooling/caching
- [docs/docker.md](docs/docker.md) — Docker Compose services
- [docs/design-system.md](docs/design-system.md) — Full palette, typography, phosphor pills, header patterns
- [docs/responsive-patterns.md](docs/responsive-patterns.md) — Sticky table headers, toolbar wrap grid
- [docs/transit.md](docs/transit.md) — GTFS-RT, recorder, RAPTOR planner, live/kiosk UI, shared `LeafletMap`
- [docs/transit-metrics.md](docs/transit-metrics.md) — Chunk model, OTP/EWT/CV definitions, rebuilds
- [docs/route-performance.md](docs/route-performance.md) — SQL query measurements and validation
- [docs/council.md](docs/council.md) — Minutes scraping, vote parsing, councillors card grid & ward colors
- [docs/summarize-motions.md](docs/summarize-motions.md) — LLM motion classification runbook
- [docs/data-visualization.md](docs/data-visualization.md) — Chart selection and principles
- [docs/accessibility.md](docs/accessibility.md) — WCAG 2.2 AA targets and compliance notes
- [cmd/fetcher/README.md](cmd/fetcher/README.md) · [cmd/seedtransit/README.md](cmd/seedtransit/README.md) · [DEPLOY.md](DEPLOY.md)
