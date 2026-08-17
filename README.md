# evcalc — European EV Transition Quantitative Measurement Tool

`evcalc` is a self-contained, locally reproducible scientific-computing tool that
quantifies the European automotive industry's electrification transition. It
ingests three raw input files (monthly new-vehicle registrations by country and
powertrain, annual employment-position forecasts, and battery/parts investment
projects), cleans them, computes per-country indicators over a configurable time
window, and writes a deterministic report with a comparison table and trend
charts.

No network access, no online data sources, and no HTTP service are required or
used. The tool is a pure command-line program.

## Inputs

All inputs are CSV files with a header row. Sample files live in `testdata/`.

| File | Required columns | Optional | Granularity |
|------|------------------|----------|-------------|
| Registrations | `country, powertrain, year, month, count` | — | monthly |
| Employment | `country, sector, year, positions` | — | annual |
| Investment | `country, project_type, year, amount_eur` | `capacity_gwh` | per project |

Country and powertrain values may use common aliases (e.g. `DE`/`Deutschland` →
`Germany`, `battery electric` → `BEV`, `diesel` → `ICE`); they are normalised
during cleaning.

## Outputs

Running `evcalc` writes into the output directory (default `out/`):

- `report.md` — human-readable report: configuration, input-processing summary,
  country comparison table, and per-country ASCII trend charts (BEV penetration
  and total employment by year).
- `summary.csv` — machine-readable per-country indicators.
- `run.log.json` — structured run log (files accepted/skipped, compute/load
  counts, per-country notes).

With `--clean-only`, the cleaned datasets are written to `out/cleaned/`
instead of computing metrics.

Checkpoints are written to the checkpoint directory (default `checkpoint/`), one
JSON file per completed country, enabling resumable runs.

## Indicators (per country, over the configured window)

- **BEV penetration** at start and end year = BEV registrations / total registrations.
- **BEV CAGR** = (end BEV count / start BEV count)^(1/years) − 1. A non-positive
  base is reported as 0; a positive base decaying to zero is −1.
- **Employment net change** = total positions at end year − start year.
- **Supply-chain stress index** (0–100), a weighted blend of:
  - ICE employment decline pressure (fraction of ICE jobs lost over the window),
  - EV transition lag (1 − BEV penetration at end year),
  - investment gap (1 − investment / (EV jobs × per-job target)).
  Weights are configurable and normalised to sum to one.

## Cleaning rules

- Duplicate registration records (same country/powertrain/year/month) collapse,
  keeping the larger count; exact-duplicate investment rows are removed.
- Missing months/years within the window are filled by linear interpolation
  between the nearest known points (clamped to ≥ 0); series with no data
  contribute 0.
- Outliers are truncated: values above `outlier_factor × median` of their series
  are clamped to that cap.
- Rows with unparseable numbers, missing required fields, or out-of-range months
  are recorded as a skip reason and skipped; the rest of the file is still
  processed. Files that are empty or missing required columns are skipped with a
  recorded reason and the run continues with the remaining files.

## Determinism and resumability

- Identical inputs always produce byte-identical `report.md`/`summary.csv`
  (countries, years and powertrains are summed in a fixed, sorted order; floats
  are formatted with fixed precision; checkpoints store no timestamps).
- An interrupted run (Ctrl-C) stops dispatching new countries and persists
  completed countries to the checkpoint directory. The next run resumes:
  countries whose cleaned-input hash matches their checkpoint are loaded instead
  of recomputed; changed inputs invalidate the checkpoint automatically.

## Build and run

Requires Go 1.26.

```sh
go build -o evcalc ./cmd/evcalc
./evcalc -config config.json
```

Output appears in `out/`; checkpoints in `checkpoint/`.

### Common flags

```
-config <path>            JSON config file (defaults applied otherwise)
-registrations <path>     override registrations CSV
-employment <path>        override employment CSV
-investment <path>        override investment CSV
-start <year> -end <year> override time window
-countries DE,FR          comma list, or "all"
-outdir <dir>             output directory
-checkpoint-dir <dir>     checkpoint directory
-workers <n>              concurrent country workers
-clean-only               only clean inputs and write cleaned CSVs
```

Example: scope to two countries over 2025–2030.

```sh
./evcalc -config config.json -countries Germany,France -start 2025 -end 2030 -workers 2
```

## Testing

```sh
go fmt ./...
go mod tidy
go mod verify
go list -mod=readonly -m all
go build ./...
go test -timeout=120s -count=1 ./...
```

Tests cover normal paths, error paths (missing columns, malformed rows, empty
files), state transitions (checkpoint load/save/invalidation), concurrency and
cancellation, and failure recovery (interrupt then resume). Tests use temporary
directories and need no external services.

## Docker

The Dockerfile uses a pinned `golang:1.26-bookworm` build image (no `latest`)
and a slim `debian:bookworm-slim` runtime image that contains only the binary
and sample data.

```sh
docker build -t evcalc .
docker run --rm -v "$PWD/out:/workspace/out" -v "$PWD/checkpoint:/workspace/checkpoint" evcalc -config config.json
```

Multi-arch builds (amd64 and arm64) are supported via buildx; the binary is built
with `CGO_ENABLED=0` so it cross-compiles cleanly:

```sh
docker buildx build --platform linux/amd64,linux/arm64 -t evcalc .
```
