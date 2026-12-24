# Paid aggregator sources and how to connect them

Every aggregator adapter already exists in `internal/ingest/sources`. A provider is
registered only when its credential is in the app container's environment, so enabling
one is configuration plus (for the board-based ones) board rows — no code change.

The keys must reach the `app` container: `deploy/docker-compose.prod.yml` passes each of
them through from `.env`. After editing `.env`, recreate the container:

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d --force-recreate app
```

Then set the provider's board rows (see "Boards" below) and run it once by hand:

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app /app/ingest <provider>
```

`deploy/ingest-aggregators.sh` (cron, every 6 hours) runs every provider whose credential
is set. The adapters' page budgets assume four runs a day, so do not schedule them more
often than that.

## Keyless free feeds

No credential is needed for these providers; they are seeded as active rows in `boards`
(one `board = ''` row for boardless feeds, one country-code row per country for `eures`).

`deploy/ingest-free.sh` runs them in throwaway containers (`docker compose run --rm --no-deps
--entrypoint /app/ingest ...`) so a crawl never shares the API container's memory limit, and
serializes them behind `/srv/taproot/run/free-ingest.lock`. Its cron schedule is versioned in
`deploy/cron.taproot` (installed to `/etc/cron.d/taproot`):

- `batch-light` (hourly): `nodesk`, `workingnomads`, `justremote`, `crossover`, `flexprofessionals`.
- `eures-next` (hourly): one EURES country per tick, rotating through all 31 covered countries
  (EU/EFTA). Each country is an IT-scoped, full-board listing (30 min budget covers initial
  detail hydration of large countries such as NL, ~10k jobs in ~10 min).
- `remote100k` (every 4h, sitemap + posting pages; withholds stale closes on unreadable pages).
- `jobtech` (every 4h, 72h change window, self-closing; measured ~11 min/run), `jobnet` (every 6h,
  full catalogue; measured ~23k jobs in ~11 min), `nofluffjobs` (every 6h, streamed listing +
  detail hydration), `mycareersfuture` (once daily, full paginated walk).
- Slow paced `hubstafftalent` on its own low-frequency slot (`53 2,14 * * *`) so it never starves fast
  feeds; needs a >=1800s budget because its 6 s/req pacing makes listing + 120 details ~17 min and the
  pipeline reserves write time out of `budget - reserve`.
  `skipthedrive` is left unscheduled because its detail pages return HTTP 429 from this host's egress
  IP (its list-only fallback produces body-less rows that search withholds).

Logs go to `/srv/taproot/logs/free-ingest.log`. Sources whose endpoints refuse this host
(HTTP 403 on Jobspresso, Jobgether and Remotli) are intentionally not scheduled — do not
bypass their edge blocks. `remotedotcom` is left out because its RSC parser currently
yields 0 listings on the live site, and `skipthedrive` because detail pages return HTTP 429.

## Keyed providers

| Provider | Where to get a key | Env vars | Board shape | How to add it |
|---|---|---|---|---|
| **Adzuna** | https://developer.adzuna.com/ — free "Basic" tier: 250 requests/day, 2,500/month (enforced by the adapter's page budget: 4 boards × 15 pages × 4 runs/day) | `ADZUNA_APP_ID`, `ADZUNA_APP_KEY` | `region` = country code (`gb`, `us`, `de`, `au`, …); `board` = category (e.g. `it-jobs`) | Board rows, see below |
| **Jooble** | https://jooble.org/api/about — one key per country site (a `jooble.org` key sees US listings); free plan 100 requests/day | `JOOBLE_API_KEY` | `region` = location string (country/city); `board` = keywords | Board rows |
| **Careerjet** | https://www.careerjet.com/partners/ — Partner API (key is Basic-auth username; `user_ip` is required and should be the server's public egress IP: `43.156.188.100`) | `CAREERJET_API_KEY`, `CAREERJET_USER_IP` | `region` = locale (`en_GB`, `en_US`, `de_DE`); `board` = keywords | Board rows |
| **USAJOBS** | https://developer.usajobs.gov/ — free, sign up with email, set a User-Agent | `USAJOBS_API_KEY` | boardless | No board row — registers on key |
| **Reed** | https://www.reed.co.uk/developers — free API key | `REED_API_KEY` | boardless (adapter searches a curated IT keyword set) | No board row |
| **France Travail** | https://francetravail.io/ — create an app, request "Offres d'emploi v2" access (OAuth2 client credentials) | `FRANCE_TRAVAIL_CLIENT_ID`, `FRANCE_TRAVAIL_CLIENT_SECRET` | `board` = département code (`75`, `2A`, …) | Board rows |
| **WhatJobs** | https://www.whatjobs.com/ — publisher/affiliate program; one publisher id per market | `WHATJOBS_PUBLISHER_IDS` = `us:7065,br:7076` style list | provider per market (`whatjobs`, `whatjobs-br`, …), `board` = keyword | Board rows |
| **Arc** (optional) | Browser session cookie of an Arc account — not a paid API | `ARC_SESSION_COOKIE` | boardless | No board row |

### Boards

Board-based providers read their work list from the `boards` table. Add one row per slice
(insert directly — `cmd/add-board` validates against the registry, so it only works from a
shell that has the credential exported):

```sql
INSERT INTO boards (provider, board, region, company, status, surface, activated_at)
VALUES
  ('adzuna', 'it-jobs', 'gb', 'Adzuna UK IT', 'active', 'curator', now()),
  ('adzuna', 'it-jobs', 'us', 'Adzuna US IT', 'active', 'curator', now()),
  ('jooble', 'software engineer', 'United States', 'Jooble US', 'active', 'curator', now())
ON CONFLICT DO NOTHING;
```

Remember the page budget: Adzuna is budgeted for **4 boards**, Jooble for **4 boards**.

## Keyless aggregators already in the code

These need no key and can be added the same way (a board row where noted):

- `eures` — EU cross-border public employment portal (board = country code, e.g. `de`)
- `jobtech` — Sweden (boardless)
- `jobnet` — Denmark (boardless)
- `nofluffjobs` — Poland (boardless)

## Free boardless feeds already running

`himalayas`, `remoteok`, `remotive`, `jobicy`, `arbeitnow`, `weworkremotely` are seeded in
`boards` and scheduled in `/etc/cron.d/taproot`.

## Blocked networks

`arbeitnow` / `themuse` / `weworkremotely` answer 403 from some datacenter ranges, and
`remoteok`/`remotive` can time out. Keyed providers whose prod IP is anti-bot-blocked
(e.g. `naukri`, `djinni`) can be routed through an egress proxy by setting
`SOURCES_PROXY_URL` in `.env` (passed to the container by the prod overlay); individual
adapters opt in via `ApplyProxyEgress` in `internal/ingest/sources/proxy.go`.
