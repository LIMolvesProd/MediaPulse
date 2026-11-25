# Seed generation and reconcile (task 2.8)

Generates fixed simulator datasets and checks Platform mention counts after ETL.

## Generate

```bash
cd tools/scripts/seed
go run ./cmd/generate -preset tiny -out ../../../testdata/seed/tiny
```

Presets: `default` (matches built-in simulator seed), `control` (OpenAPI control set), `tiny`, `medium` (≈11k), `large` (≈111k), `custom`.

Custom sizes:

```bash
go run ./cmd/generate -preset custom -paged 1000 -cursor 100 -webhook 10 -out ../../../testdata/seed/custom
```

Writes `dataset.json` (for simulator `SEED_PATH`) and `expected.json` (`total_mentions`, `unique_keys`, `by_source`).

## Load into simulator

```bash
SEED_PATH=/path/to/dataset.json
```

## Verify

Self-check (dataset vs expected):

```bash
go run ./cmd/verify -expected ../../../testdata/seed/tiny/expected.json -dataset ../../../testdata/seed/tiny/dataset.json
```

Against Platform Postgres after sync:

```bash
go run ./cmd/verify -expected ../../../testdata/seed/tiny/expected.json \
  -dsn 'postgres://platform:platform@localhost:5432/platform?sslmode=disable' \
  -workspace 1
```

Or pass a dumped aggregates file via `-actual`.

## Checks

- **count** — `total_mentions`
- **uniqueness** — distinct `(source_key, external_id)` per workspace
- **aggregates** — `by_source` (same shape as Platform report summary)
