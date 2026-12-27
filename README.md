# Taproot

**The search engine for remote & visa-sponsoring tech jobs — plus the workspace to apply to them.**

[**taproothq.work**](https://taproothq.work) · [Browse jobs](https://taproothq.work/jobs) · [Pricing](https://taproothq.work/pricing) · [API docs](https://taproothq.work/docs/api) · [Sources](https://taproothq.work/sources) · [Architecture](docs/architecture.md)

Taproot aggregates tech and remote roles from company applicant-tracking systems (ATS), official public employment services, and job boards, deduplicates them into one catalogue, and pairs search with CV tailoring, application tracking, alerts, a browser extension, and an AI assistant.

## Why Taproot

- **Direct from employers and public feeds.** Listings come from company career pages on Workday, Greenhouse, Lever, Ashby, SmartRecruiters and dozens more ATS platforms, plus national employment feeds and remote job boards. Every posting links back to its original apply destination and keeps its source attribution.
- **One normalized, deduplicated schema.** Cross-postings of the same role are collapsed into a canonical job, with faceted filters for region, work mode, seniority, skills and salary built on curated dictionaries rather than guesses.
- **Built for cross-border candidates.** Remote-friendly roles, visa-sponsorship signals and timezone/region filters surface opportunities outside a candidate's home market.
- **Find, apply and track in one place.** Search, alerts and saved boards are free. Paid tiers add AI CV tailoring, fit analysis, an assistant that knows your CV, form-filling autofill, and background auto-apply within your plan limits.
- **Open HTTP API and MCP.** Public job reads need no API key, and agents can search and act through the built-in MCP endpoint at `/api/v1/mcp`.

## Plans

Prices are in USD and billed through Stripe Checkout. Manage or cancel a subscription from the billing portal on the site.

| Tier | Price | What you get |
| --- | --- | --- |
| **Free** | $0 | Full job search and filters, saved searches, email alerts, application tracking board, public API |
| **Pro** | **$5/month** or **$50/year** | Higher/unlimited AI quotas for CV tailoring, cover letters, match analysis, assistant, mail replies and auto-apply |
| **Ultra** | **$19/month** or **$190/year** | Larger monthly quotas across every paid AI feature |

Exact per-feature limits and price IDs are served live by `GET /api/v1/plans` and listed on [taproothq.work/pricing](https://taproothq.work/pricing).

## Features

| Area | What it covers |
| --- | --- |
| **Find** | Faceted full-text search, curated company/job collections, saved searches with email/Telegram/Feishu digests, market analytics |
| **Apply** | CV builder with ATS-safe PDF templates, deterministic CV↔vacancy scoring, AI fit analysis, CV tailoring, cover letters, referrals |
| **Track** | Application board with stages, employer reply inbox linked to applications, append-only event timeline, reminders, auto-apply rules |
| **Assistant & tools** | In-app assistant (chat, job browse, profile, CV tailoring, interview rehearsal), Chrome side-panel extension with form autofill, browser-tool relay |
| **Integrate** | Keyless public REST API, built-in MCP endpoint, Stripe subscriptions and promos |

Further reading: [feature reference](docs/features.md) · [architecture](docs/architecture.md).

## Stack

- **Go** + [Fiber v2](https://gofiber.io/) — HTTP API and background workers (`cmd/server` and `cmd/*`)
- **PostgreSQL** + **pgvector** — primary storage, relational filtering and vector chunks; [sqlc](https://sqlc.dev/) for typed SQL
- **[Meilisearch](https://www.meilisearch.com/)** — full-text and faceted job search, fed by a transactional outbox
- **SvelteKit 3** (Svelte 5 runes, Tailwind CSS 4, `adapter-node`) — server-rendered frontend in `web/`
- **Shared design system** (`design-system/`) — design tokens (Taproot green palette) and components shared by `web/` and `extension/`
- **Redis** — rate limiting, caches and pub/sub · **S3-compatible object storage** — CVs, headshots and generated PDFs
- **OpenAI-compatible LLM client** (`langchaingo`, optional Bifrost gateway + Langfuse tracing) — DeepSeek and other OpenAI-compatible endpoints work via `LLM_BASE_URL`
- **Docker Compose** — local stack and single-host production overlay

## Quick start (local)

Requirements: Docker (with Compose) or Podman Compose, plus Go 1.27+ and Node/pnpm via [mise](https://mise.jdx.dev/) if you want to run tests or binaries directly on the host.

```bash
cp .env.example .env        # edit JWT_SECRET at minimum
make up                     # docker compose up --build -d: app, web, postgres, meilisearch, redis, s3
curl localhost:8080/health
curl localhost:8080/api/v1/jobs
```

- Web UI: `http://localhost:8090` (`WEB_HOST_PORT` overrides the host port; `HIRE_HOST_PORT` overrides the API host port, default `8080`).
- Migrations run on first Postgres volume initialization (`migrations/` mounted into `/docker-entrypoint-initdb.d`). To apply new migrations to an existing database, run `make migrate` (or the `/app/migrate` binary inside the app image) before restarting the server.

### Local development without rebuilding containers

```bash
mise run db:up              # shared Postgres, create and migrate this checkout
mise exec -- make run       # API server on host, reading checkout DATABASE_URL
pnpm --dir design-system install
pnpm --dir web install && pnpm --dir web dev
```

The Vite dev server proxies `/api` to the backend so auth cookies stay same-origin. `web/` resolves `design-system` through a `link:` symlink — install `design-system` dependencies before `web` or `extension`.

## Configuration

All configuration comes from environment variables (see [`.env.example`](.env.example)). Optional integrations stay disabled when their credentials are unset.

| Area | Variables |
| --- | --- |
| Core | `DATABASE_URL`, `JWT_SECRET`, `FRONTEND_ORIGIN`, `COOKIE_SECURE`, `MEILI_URL`, `MEILI_MASTER_KEY`, `REDIS_URL`, `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY` |
| OAuth sign-in | `OAUTH_GOOGLE_CLIENT_ID` / `OAUTH_GOOGLE_CLIENT_SECRET`, `OAUTH_GITHUB_CLIENT_ID` / `OAUTH_GITHUB_CLIENT_SECRET` (also LinkedIn, WeChat, Apple — setup notes in [docs/oauth-setup.md](docs/oauth-setup.md)) |
| LLM / AI | `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_MODEL` (any OpenAI-compatible endpoint; used by `enrich`, match analysis, CV tailoring and the assistant) |
| Email | `SMTP_URL` (e.g. `smtps://user:pass@host:465` or Resend SMTP), `NOTIFY_EMAIL_FROM` |
| Billing (Stripe) | `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_PRICE_IDS` (Pro), `STRIPE_ULTRA_PRICE_IDS` (Ultra), `STRIPE_AUTOMATIC_TAX` |
| Keyed job feeds | `ADZUNA_APP_ID` / `ADZUNA_APP_KEY`, `JOOBLE_API_KEY`, `CAREERJET_API_KEY` / `CAREERJET_USER_IP`, `USAJOBS_API_KEY`, `REED_API_KEY`, `FRANCE_TRAVAIL_CLIENT_ID` / `FRANCE_TRAVAIL_CLIENT_SECRET`, `WHATJOBS_PUBLISHER_IDS` |
| Ingest budgets | `INGEST_RUN_TIMEOUT_SECONDS`, `INGEST_SWEEP_RESERVE_SECONDS`, `ENRICH_MAX_RUN_SECONDS`, `ENRICH_MAX_AGE_DAYS` |

Never commit `.env` or live credentials.

## Data sources

The API server only serves HTTP. Crawling, LLM enrichment, search indexing, lifecycle sweeps and billing reconciliation run as **run-once worker binaries** (`ls cmd/`), typically launched from cron:

```bash
go run ./cmd/ingest himalayas        # crawl one provider's boards and upsert jobs
go run ./cmd/search-drain            # push outbox writes into Meilisearch
go run ./cmd/enrich                  # LLM-enrich recent postings (needs LLM_*)
go run ./cmd/liveness                # close dead postings
go run ./cmd/reindex                 # full Meilisearch rebuild from Postgres
```

The single-host cron helpers (repo `worker.sh` and `deploy/`):

- `worker.sh <binary> [args...]` (repo root) — runs a worker inside the running `app` container via `docker compose exec`.
- `deploy/ingest-free.sh` — runs keyless feed crawls in **throwaway `compose run --rm` containers** with their own memory budget, a global `flock` so free-feed crawls never overlap each other, and bounded crawl/sweep timeouts. It covers:
  - Remote boards: Remote OK, Remotive, Himalayas, Jobicy, We Work Remotely, Arbeitnow, NoDesk, Working Nomads, JustRemote, FlexProfessionals, Crossover, Hubstaff Talent, Remote100k.
  - Public national / regional feeds (keyless): **EURES** (EU/EFTA, rotated one country per run so the 31-country cycle completes in under 24 hours), **Jobtech** (Sweden's Arbetsförmedlingen stream), **Jobnet** (Denmark), **NoFluffJobs** (Poland/CEE IT), **MyCareersFuture** (Singapore).
- `deploy/ingest-aggregators.sh` — runs every keyed aggregator whose credential is set in `.env` (Adzuna, Jooble, Careerjet, USAJobs, Reed, France Travail, WhatJobs). Providers without keys are skipped silently.

**Live production catalogue figures** always come from the rollup snapshot, not hardcoded numbers: `GET /api/v1/stats/catalog` for totals and `GET /api/v1/sources` (or [taproothq.work/sources](https://taproothq.work/sources)) for per-source counts.

### Adding a source

- **Add a company board:** submit it through the site's board-contribution form, or run:

  ```bash
  go run ./cmd/add-board --provider=greenhouse --board=acme --company="Acme" --apply
  ```

  The provider must exist in the adapter registry (`internal/ingest/sources`) and boardless feeds take an empty `--board`.
- **Add an adapter:** implement `Source` in `internal/ingest/sources` (or a family package such as `sources/aggregators`), register it in `sources.All`, keep source attribution (`sourceId` / `sourceUrl`), and add a fixture-based test. Board IDs and company slugs belong in the `boards` catalog, never hardcoded in adapter code.

## Content & SEO blog

The blog lives at `/blog` (`web/src/routes/blog` + curated posts in `web/src/posts/`). To add a post from an outline, follow [docs/blog-guide.md](docs/blog-guide.md). Sitemap entries for posts are generated automatically into `/sitemap-pages.xml`.

## Repository layout

```
cmd/                 server (built as /app/hire) + standalone workers (ingest, enrich, search-drain, ...)
migrations/          versioned SQL migrations (sqlc source + Postgres init)
openapi/ typespec/   HTTP API contract and TypeSpec inputs (generated code is never hand-edited)
internal/
  api/               HTTP handlers and route wiring
  job/               job domain, dedupe identity, public wire shape
  search/            Meilisearch indexing and query layer, outbox drain
  ingest/            sources/ (adapters), boardcatalog/, pipeline/ (fetch -> normalize -> upsert -> sweep)
  identity/          accounts, auth, OAuth/phone sign-in, Stripe billing, promo codes
  candidate/         CV builder (cv, cvedit), match scoring (cvmatch, matchanalysis), fit analysis
  application/       application tracking, auto-apply, mailbox ingestion and reply linking
  engage/            alerts, digests and notifications
  ai/                LLM enrichment, embeddings, the in-app assistant
  dict/              curated location, skill, seniority and language dictionaries
  platform/          config, DB pool and sqlc code, LLM client, storage, worker bootstrap
web/                 SvelteKit 3 SSR frontend (proxies /api same-origin via nginx)
design-system/       shared tokens and Svelte components
extension/           browser extension (WXT / Manifest V3 side panel + form autofill)
deploy/              production compose overlay, cron scripts and rollback helper
docs/                architecture, feature reference, deployment and agent docs
```

## API

Public job reads need no token:

```bash
curl "https://taproothq.work/api/v1/jobs?q=golang&remote=true&limit=10"
```

Responses use `{"data": ...}` for single objects, `{"data": ..., "meta": {...}}` for lists, and `{"error": msg}` on failure. Jobs and companies are addressed by public slug. Full parameter and filter documentation: **[taproothq.work/docs/api](https://taproothq.work/docs/api)** (OpenAPI spec: `openapi/api.openapi.json`).

MCP and account-mutating endpoints require authentication; keep API tokens and OAuth secrets server-side.

## Production deployment (single host)

For a small VPS (tested on 2 vCPU / 4 GB RAM / 60 GB disk, Singapore), use the production overlay on top of the base compose file:

```bash
# On the server, with .env populated and secrets set (POSTGRES_PASSWORD, JWT_SECRET, Stripe, SMTP/LLM...):
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml build app web
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml run --rm --no-deps --entrypoint /app/migrate app
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d
```

The overlay caps container memory (`app` 600m, `web` 500m, `db` 1200m, `meilisearch` 1500m) so one container cannot take down the host. Bind public ports to loopback and terminate TLS with Caddy or nginx in front of `web`; set `WEB_ORIGIN` / `FRONTEND_ORIGIN` to `https://taproothq.work` (or your own domain) before building `web` because SvelteKit bakes the origin into canonical URLs, sitemap and JSON-LD at build time. Full runbook: [docs/deploy.md](docs/deploy.md).

## Browser extension

The browser extension (`extension/`) opens a side panel next to any supported ATS posting: match score against your Taproot CV, autofill of application fields, and assistant tools. It fills forms on request — the user reviews and submits.

## Tests and checks

```bash
sh scripts/heavy.sh go test ./...   # Go tests (queued per machine)
pnpm --dir web test                 # SvelteKit unit/cluster tests
pnpm --dir design-system test       # design-system vitest
pnpm --dir extension test           # extension vitest
python3 scripts/check-local.py --base origin/main --run
```

CI runs backend unit/integration tests, web/design-system/extension checks, generated-code consistency (`sqlc` / TypeSpec), migration guards and contract fuzzing. Keep `go.mod` packages behind `scripts/heavy.sh` when running in parallel on one machine.

## Security

Report vulnerabilities privately — see [SECURITY.md](SECURITY.md). Do not open public issues for security-sensitive findings.

## License & attribution

Taproot is released under the [MIT License](LICENSE). The codebase builds on the freehire open-source project (MIT, © freehire contributors; see [LICENSE](LICENSE) and [NOTICE](NOTICE)) and is maintained at [liuyingbin1922/taproothq](https://github.com/liuyingbin1922/taproothq).
