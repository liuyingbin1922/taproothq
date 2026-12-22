# import-hf

Backfills the catalogue from the public
[freehire jobs dataset](https://huggingface.co/datasets/istrelov/freehire-jobs) on
Hugging Face. The dataset is a **snapshot** (the current export was written on
2026-08-07), not a live feed. Use it to bootstrap an empty catalogue; the normal
ingest workers remain the source of freshness.

## Download

The dataset is ~7 GB compressed in 20 JSONL gzip shards. From this network the
Hugging Face mirror is reachable; the canonical host may not be.

```bash
base=https://hf-mirror.com/datasets/istrelov/freehire-jobs/resolve/main
mkdir -p data/hf-jobs
for i in $(seq -w 0 19); do
  curl -fL --retry 3 -C - "$base/freehire_jobs_part_0$i.jsonl.gz" \
    -o "data/hf-jobs/freehire_jobs_part_0$i.jsonl.gz"
done
```

Check the dataset card's licence before using the data commercially. The
repository's MIT licence covers the pipeline code, not the postings.

The export itself is not always valid JSON: roughly one row in seven escapes its
embedded quotes twice (`\\"`), which `encoding/json` rejects. The importer retries
such a line after collapsing that one sequence, which recovered all 8,327 failing
lines of a 60,000-row shard and never altered a line that parsed. Repaired rows
are counted separately in the report.

## Report first

Measure the age window from the snapshot's export date, not from today:

```bash
go run ./cmd/import-hf --dir data/hf-jobs --as-of=2026-08-07 --min-posted-days=30
```

`--as-of` matters: the window is otherwise measured from the current time, so once
the snapshot is older than the window every row is skipped. The report prints the
resolved window, then counts rows that are closed in the snapshot, older than the
window, non-technical (only with `--tech-only`), undated (no `posted_at`), invalid,
duplicates, and rows whose line needed the quote repair. Nothing is written without
`--apply`.

## Import a small batch

```bash
DATABASE_URL='postgres://hire:hire@127.0.0.1:15432/hire?sslmode=disable' \
go run ./cmd/import-hf \
  --dir data/hf-jobs \
  --as-of=2026-08-07 \
  --min-posted-days=30 \
  --limit=10000 \
  --apply
```

Each row goes through `jobderive` and `jobhash`, exactly like an ingest write:
slugs, dictionary facets, company slug, content hash and role fingerprint are
derived locally, and `UpsertJob` writes the job with the dataset's structured
facets. The dataset does not carry `external_id`; the importer uses
`public_slug` as the stable identity. A later live crawl of the same role is
clustered through `role_fingerprint`, so a reindex can collapse the snapshot
copy rather than show both.

Decoding and the dictionary passes run on `GOMAXPROCS` workers; batches go to a
small pool of writing connections. Against local Postgres this measures ~250–500
accepted rows/s, so a 500k-row window is roughly half an hour and the whole
six-million-row snapshot is a few hours, not days. `IMPORT_HF_WORKERS` and
`IMPORT_HF_WRITERS` tune both, and raising the writer count is worth it only when
the database is remote (each row is a round trip there).

## After the import

```bash
go run ./cmd/backfill-derive
go run ./cmd/recount-companies
go run ./cmd/rollup-stats
go run ./cmd/rollup-facets
go run ./cmd/reindex
```

`cmd/recount-companies` refreshes the denormalized company job counts and facets
that the list endpoints read; `cmd/import-collections` (run separately) is what
writes `collections`, since membership comes from the curated sources in
`internal/job/collections`, not from the snapshot.

Then start the normal ingest path: add boardless providers, configure keyed
aggregators (Adzuna, Jooble, Careerjet, …), harvest ATS boards, and let
`cmd/ingest` plus `cmd/liveness` replace stale snapshot rows with live data.

A snapshot row carries the posting only as it stood on the export date, so the
newest row it can hold is already months old by the time it is imported. Nothing
here refreshes it: freshness comes from A — `cmd/ingest <provider>` on a timer per
provider (boardless feeds and keyed aggregators), `cmd/harvest-ats` /
`cmd/harvest-boards` to grow the ATS catalog, `cmd/liveness` to close what died,
`cmd/search-drain` to push the new writes, and `cmd/reindex` for the periodic full
rebuild. Treat the import as a one-time floor under an empty catalogue.

## Filtering choices

- `--as-of` defaults to now; pass the snapshot's export date so the window stays fixed
  as the snapshot ages.
- `--min-posted-days` defaults to 45, measured back from `--as-of`. Set `0` to import
  the whole snapshot.
- Closed snapshot rows are skipped unless `--include-closed` is passed.
- Rows with no `posted_at` are skipped (counted as `undated`): a date the posting did
  not state is not one the importer may invent.
- `--tech-only` drops rows whose dataset `is_tech` is false.
- `--limit` caps accepted rows globally.
- `--batch` controls transaction size (default 500). Deadlocked rows are retried;
  every upsert writes its company row, so concurrent writers can deadlock on it.
