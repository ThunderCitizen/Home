# fetcher

Manual operator CLI for refreshing curated source data. One binary, no flags.

```
fetcher              # interactive menu
fetcher gtfs         # Thunder Bay GTFS static schedule
fetcher votes        # eSCRIBE council meetings
fetcher votes-local  # parse/import already-downloaded council minutes
fetcher wards        # Open North ward boundaries
fetcher chunks       # rebuild transit metric chunks for a past date range
```

## How it works

Every subcommand follows the same flow:

1. **Discover** — call the upstream's cheap "list" endpoint (no heavy downloads). For `gtfs` this is just a single hardcoded URL; for `votes` it's the eSCRIBE meeting pagination; for `wards` it's the Open North list endpoint.
2. **Print** — show every URL that would be downloaded, numbered.
3. **Prompt** — `Proceed? [y/N]:` on the terminal. Anything other than `y`/`yes` cancels.
4. **Fetch** — only after explicit confirmation: download, parse, write to disk and/or DB.

The CLI requires a real terminal. If stdin isn't a TTY (cron, CI, piped input), it errors with a clear message — this is by design. Manual operator use only.

## What lands where

| Subcommand | Static files | Database tables |
|---|---|---|
| `gtfs`   | `static/transit/gtfs/*.txt` | (none — server reloads on next 4h tick) |
| `votes`  | `static/councillors/votes_*.json`, `static/councillors/minutes/*.pdf` | `council_meetings`, `council_motions`, `council_vote_records` |
| `wards`  | `static/councillors/thunder-bay-wards.geojson` | (none) |
| `chunks` | (none) | `transit.metric_passage`, `transit.route_band_chunk` |

`votes` and `chunks` write to the database. `DATABASE_URL` is read from `secrets.conf` (or the env).

## Programmatic / scheduled use

If you need to run a fetch from cron or a script, **don't try to drive `fetcher`** — it'll refuse to run without a TTY. Instead, call the underlying internal packages directly:

- `internal/transit` — `DiscoverGTFSSources`, `FetchGTFS`
- `internal/council` — `DiscoverVoteSources`, `FetchVotes`, `VotesFetchOptions{Term, SkipDownload}`
- `internal/wards` — `DiscoverSources`, `Fetch`

## After fetching

Source data lives in the dev DB and on disk. To ship it to production, republish the signed muni bundle:

```bash
make muni-publish       # extract + sign + zip + upload in one step (= muni release)
git add static/...      # commit refreshed static JSON (bundle TSVs are not committed)
git commit
```

The next server boot downloads the new bundle, verifies the signature, and applies any new datasets into the DB automatically.
