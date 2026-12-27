# Deploying on one small Linux host

The reference host is a Tencent Cloud Lighthouse instance in Singapore: 2 vCPU,
4 GB RAM, a 59 GB system disk and Ubuntu. This is enough for the whole stack —
Postgres, Meilisearch, Redis, the Go API and the SvelteKit frontend — but every
number below is a real measurement from a full catalogue, so read the budget
before deciding to keep it.

`docker-compose.yml` is the development stack. Production is that file plus
[`deploy/docker-compose.prod.yml`](../deploy/docker-compose.prod.yml), which adds
resource ceilings and a Postgres tuned for the box. Nothing here changes what the
internet can reach: the base file publishes every port through `${*_HOST_PORT}`,
so the production `.env` binds them to loopback and only the reverse proxy in
front of `web` is public.

## What the catalogue costs

Measured on the reference catalogue (the Hugging Face snapshot imported by
`cmd/import-hf`):

| Thing | Size |
|---|---|
| `jobs` rows | 805,703 (799,515 indexed) |
| `companies` rows | 79,069 |
| Postgres database | 4.95 GB |
| `pg_dump -Fc` of it | 1.35 GB |
| Meilisearch `data.ms` | 11.3 GB |
| Images (app + web + db + meili + redis + s3mock) | ~2.5 GB |

Disk budget on a 59 GB disk with ~17 GB already used by the OS:

```
OS + docker engine        17.3 GB
Meilisearch index         11.3 GB
Postgres + WAL             6.0 GB
Images                     2.5 GB
Swap file                  4.0 GB
Backups (3 × 1.4 GB)       4.2 GB
----------------------------------
                          45.3 GB   (~13 GB free)
```

That fits, with the swap file doing real work during a reindex. If the box starts
swapping hard under normal load rather than during a rebuild, the lever is the
catalogue: import a narrower window (300k postings indexes to roughly 4 GB and
fits 4 GB RAM comfortably), or move to 4 vCPU / 8 GB.

Measured on a live 2 vCPU / 4 GB host with a 300,000-posting catalogue: Postgres
1.8 GB, `data.ms` 4.9 GB, and the containers at 934 MB (Meili), 444 MB (Postgres),
183 MB (API), 121 MB (web), 4 MB (Redis) — 1.7 GB resident in total, with 1.4 GB
left for the OS, the page cache and whatever else the host runs.

## 1. Free the laptop

The development stack is what grows without bound: a rebuild of the 800k-document
index temporarily needs two copies of it, and Docker Desktop never gives the space
back on its own.

```bash
# Build cache and dangling layers: usually the largest single win.
docker builder prune -af
docker image prune -af          # keeps images a running container uses
docker system df                # check what is left

# The snapshot itself, once it is imported: 7.2 GB in data/hf-jobs/.
rm -rf data/hf-jobs

# The local catalogue, if it now lives on the server: the volume holds the 5 GB
# database and the 11 GB index.
docker compose down -v          # destroys pgdata and meilisearch_data
```

`docker compose down -v` is destructive — take the dump in §6 first if the local
catalogue is the one you are migrating.

## 2. Host baseline

Run as root over SSH. The instance ships with password login and no swap; both
matter on a public box.

```bash
adduser --disabled-password --gecos "" deploy
usermod -aG sudo deploy
install -d -m 700 -o deploy -g deploy /home/deploy/.ssh
cp ~/.ssh/authorized_keys /home/deploy/.ssh/ && chown deploy:deploy /home/deploy/.ssh/authorized_keys

sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/' /etc/ssh/sshd_config
sed -i 's/^#\?PermitRootLogin.*/PermitRootLogin no/' /etc/ssh/sshd_config
systemctl reload ssh

apt update && apt -y upgrade
apt -y install fail2ban unattended-upgrades ufw
timedatectl set-timezone UTC

ufw allow OpenSSH && ufw allow 80,443/tcp && ufw --force enable
```

Swap, because a reindex will otherwise OOM-kill Meilisearch:

```bash
fallocate -l 4G /swapfile && chmod 600 /swapfile && mkswap /swapfile && swapon /swapfile
echo '/swapfile none swap sw 0 0' >> /etc/fstab
sysctl -w vm.swappiness=10 && echo 'vm.swappiness=10' > /etc/sysctl.d/99-swap.conf
```

Docker, with log rotation before anything runs (an unbounded `json-file` log is
how small disks die):

```bash
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] \
https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo $VERSION_CODENAME) stable" \
  > /etc/apt/sources.list.d/docker.list
apt update && apt -y install docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

cat >/etc/docker/daemon.json <<'EOF'
{ "log-driver": "json-file", "log-opts": { "max-size": "10m", "max-file": "3" } }
EOF
systemctl restart docker
usermod -aG docker deploy
```

The Tencent console has its own firewall for the instance: allow TCP 22, 80 and
443 there too, or `ufw` will be the only thing that is configured.

## 3. Code on the host

This checkout has never been committed, so `git clone` needs a remote first. The
fastest reliable path is rsync of the working tree; do it from the repository root.

```bash
rsync -az --delete \
  --exclude node_modules --exclude .next --exclude .svelte-kit --exclude dist \
  --exclude 'data/' --exclude '.git' \
  ./ deploy@43.156.188.100:/srv/taproot/
```

`data/` carries the 7 GB snapshot and must not travel; the server gets its
catalogue from the dump in §6.

## 4. `.env`

Copy `.env.example` to `.env` on the server and set at least these. Everything is
in one file: Compose reads it, and so does the container environment.

```bash
ENV=production
COOKIE_SECURE=true
JWT_SECRET=<openssl rand -hex 32>

# Public origin. WEB_ORIGIN is baked into the web image at build time; changing it
# means rebuilding web.
WEB_ORIGIN=https://taproot.example.com
FRONTEND_ORIGIN=https://taproot.example.com

# Loopback-only publishing. Without these the base file binds 5432/7700/9000 on
# 0.0.0.0 and the internet can reach Postgres and Meilisearch directly.
DB_HOST_PORT=127.0.0.1:5432
MEILI_HOST_PORT=127.0.0.1:7700
S3_HOST_PORT=127.0.0.1:9000
WEB_HOST_PORT=127.0.0.1:8090
HIRE_HOST_PORT=127.0.0.1:8080

POSTGRES_PASSWORD=<openssl rand -hex 16>
MEILI_MASTER_KEY=<openssl rand -hex 32>

# Sign-in. The provider you leave empty is simply disabled.
OAUTH_GOOGLE_CLIENT_ID=
OAUTH_GOOGLE_CLIENT_SECRET=

# Optional model-backed surfaces (assistant, enrichment, fit analysis).
LLM_BASE_URL=
LLM_API_KEY=
LLM_MODEL=
```

Two things bite here:

- **`ENV=production` requires `COOKIE_SECURE=true`** and a `JWT_SECRET` of at
  least 32 bytes; the server validates both and refuses to boot otherwise.
- **Set `OUTBOUND_ORIGIN` to your own domain.** Outbound apply redirects
  (`/api/v1/go/<slug>`) are built on `OUTBOUND_ORIGIN` (or `WEB_ORIGIN`); leaving it
  unset falls back to the code's default brand origin, which a self-hosted deployment
  does not own.

For Google sign-in, register `https://<domain>/api/v1/auth/oauth/google/callback`
as the redirect URI. It is derived from `FRONTEND_ORIGIN`, so the two must agree.

**`OUTBOUND_ORIGIN`** — every outbound apply link (`/api/v1/go/<slug>`) is built on a
fixed brand origin, so a self-hosted site that is not that domain must set
`OUTBOUND_ORIGIN` to its own public origin or the Apply button leads users to a host
the operator does not own. A value that is not a bare absolute http(s) URL is ignored
and the brand domain is used.

**Meilisearch prerequisite (`editDocumentsByFunction`)**: `search-drain` marks closed
and duplicate documents in place via Meilisearch's `documents/edit` route. On every new
Meilisearch data volume, enable that experimental flag once (persisted in `data.ms`); without
it every deletion wave fails with HTTP 400 `feature_not_enabled` and outbox rows back up.
Use the loopback port from `MEILI_HOST_PORT` (`7700` by default):

```bash
MK=$(grep -E '^MEILI_MASTER_KEY=' .env | tail -1 | cut -d= -f2-)
curl -s -X PATCH -H "Authorization: Bearer $MK" -H "Content-Type: application/json" \
  -d '{"editDocumentsByFunction": true}' http://127.0.0.1:${MEILI_HOST_PORT##*:}/experimental-features
```

**Account mail** (email verification, password reset) needs a transport and a sender:

```bash
SMTP_URL=smtps://user:password@host:465     # implicit TLS only; wins over SES
NOTIFY_EMAIL_FROM=no-reply@your.domain
AWS_REGION=ap-southeast-1                  # only the gate that enables the path
```

A verified Resend domain is the cheapest way to get a real sender. Add the domain in
the Resend dashboard, publish the four records it returns (`resend._domainkey` TXT,
`send` MX, `send` SPF TXT, `rsend` CNAME), verify, then:

```bash
SMTP_URL=smtps://resend:<api-key>@smtp.resend.com:465
NOTIFY_EMAIL_FROM=no-reply@your.domain
```

Two mistakes are worth knowing: a value pasted with a stray character (a backtick
from a Markdown block, say) keeps the domain `pending` with no error message, and the
From address must be on the verified domain or the relay rejects the message.

Without `SMTP_URL`, AWS SES is used and needs real AWS credentials plus a verified
sender. With a relay, SES is never called and no AWS credentials are required;
`AWS_REGION` is just the switch that turns the mail path on. Until both the transport
and `NOTIFY_EMAIL_FROM` are set the API logs
`accounts: AWS_REGION/NOTIFY_EMAIL_FROM unset — email verification and password reset are unavailable`
and those two flows answer 503.

## 5. Build and boot

Set the public origin before the build, because SvelteKit bakes it in:

```bash
cd /srv/taproot
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml build
```

On two cores this takes a while: the Go build compiles every `cmd/` binary and the
web image runs two pnpm installs plus a SvelteKit build. If the build is killed for
memory, the swap file from §2 is what saves it.

Bring the data services up first; the database applies `migrations/*.sql` on first
initialisation of an empty volume, which is 417 files:

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d db redis s3 s3-init
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T db pg_isready -U hire
```

Then the API and the frontend:

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d app web
curl -fsS http://127.0.0.1:8090/health && echo ok
```

Later schema changes are applied with the migration runner that ships in the
image, not by the initdb path:

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app /app/migrate
```

## 6. The catalogue

### Postgres

```bash
# On the laptop, from the local stack:
docker exec hire-db-1 pg_dump -U hire -d hire -Fc > hire.dump        # 1.35 GB
scp hire.dump deploy@43.156.188.100:/srv/taproot/

# On the host, over the schema the migrations just created:
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml \
  exec -T db pg_restore -U hire -d hire --clean --if-exists --no-owner < /srv/taproot/hire.dump
```

`--clean` is what makes this safe to run against an initialised database: the
dump's own schema replaces the one initdb created.

### Meilisearch

The index is rebuilt from Postgres, so nothing has to be transferred:

```bash
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app /app/reindex
```

On this catalogue that is 799,515 documents and, on two cores with one indexing
thread, hours rather than minutes — run it overnight. It streams open jobs into a
fresh index and swaps it in atomically, so the site serves the old index (empty on
a first boot) until the swap.

If the index must be live sooner, a dump from the laptop imports in minutes at the
cost of a multi-gigabyte upload:

```bash
# laptop: create the dump, then copy it out of the container
curl -s -X POST -H "Authorization: Bearer $MEILI_MASTER_KEY" http://127.0.0.1:7700/dumps
docker exec hire-meilisearch-1 ls -l /meili_data/dumps
docker cp hire-meilisearch-1:/meili_data/dumps/<uid>.dump ./meili.dump

scp meili.dump deploy@43.156.188.100:/srv/taproot/
# host: stop the live one, import once into the same volume, then start it normally
docker compose stop meilisearch
docker cp /srv/taproot/meili.dump hire-meilisearch-1:/meili_data/dumps/
docker compose run --rm -e MEILI_IMPORT_DUMP=/meili_data/dumps/meili.dump meilisearch
docker compose start meilisearch
```

After either path, publish the figures every public surface quotes:

```bash
docker compose exec -T app /app/recount-companies
docker compose exec -T app /app/rollup-stats
docker compose exec -T app /app/rollup-facets
```

`rollup-stats` publishes through Redis, so it must run inside the stack (it is in
the `app` image); running it on the host writes to a cache nobody reads.

## 7. TLS

Caddy on the host, proxying to the web container's loopback port. The web image
already routes `/api` and `/health` to the API, so one upstream is all that is
needed and the auth cookie stays same-origin.

```bash
apt -y install debian-keyring debian-archive-keyring apt-transport-https curl
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' \
  | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' \
  > /etc/apt/sources.list.d/caddy-stable.list
apt update && apt -y install caddy

cat >/etc/caddy/Caddyfile <<'EOF'
taproot.example.com {
	encode zstd gzip
	reverse_proxy 127.0.0.1:8090
}
EOF
systemctl reload caddy
```

Point the domain's A record at 43.156.188.100 first — Caddy issues the certificate
on the first request and fails until DNS resolves.

### Moving to a different public domain

Four places name the origin, and they fail differently when they disagree:

1. `WEB_ORIGIN` — baked into the web image at build time (canonical, sitemap, JSON-LD).
   Changing it means rebuilding `web`; the build is the peak-memory step on a small
   host, so stop Meilisearch first and let `NODE_OPTIONS` (set in `docker-compose.yml`)
   cap the bundler's heap.
2. `FRONTEND_ORIGIN` / `OUTBOUND_ORIGIN` — read by the API at start; a restart applies
   them. Until the API restarts, same-origin checks and apply links keep the old host.
3. The reverse proxy's site block — the new host needs its own `taproothq.work { … }`
   entry, and the old one becomes a `redir … permanent`.
4. `NOTIFY_EMAIL_FROM` — must stay an address the mail transport is allowed to send as.

**The search index stores `apply_url` per document**, so a domain change also needs a
`reindex` (or the drain only fixes the documents that change afterwards).

## Payments (Stripe)

Billing is off until three things are set; with any missing, `/api/v1/billing/*` is not
mounted and `/api/v1/plans` returns `"prices": []`. In the Stripe dashboard:

1. Create the products and their **recurring** prices:
   - `taproot Pro` — monthly and yearly (weekly optional; the pricing page shows it only
     when present).
   - `taproot Ultra` — monthly and yearly.
   - Optional, only if selling API access: the API product with its two prices.
2. Add a webhook endpoint `https://<domain>/api/v1/billing/stripe/webhook` subscribed to
   `checkout.session.completed`, `customer.subscription.created|updated|deleted`,
   `invoice.paid`, `invoice.payment_failed`.
3. Enable the Customer Portal (Settings → Billing → Customer portal) for `manage`.
4. Set in `.env` and restart `app` (no rebuild — `deploy/docker-compose.prod.yml` passes
   them through):

```bash
STRIPE_SECRET_KEY=sk_live_...
STRIPE_WEBHOOK_SECRET=whsec_...
STRIPE_PRICE_IDS=price_pro_month,price_pro_year     # first = default "upgrade" price
STRIPE_ULTRA_PRICE_IDS=price_ultra_month,price_ultra_year
# optional API product
STRIPE_API_PRICE_IDS=
STRIPE_API_DATA_PRICE_IDS=
```

Check: `/api/v1/plans` lists the prices with tier/interval/amount; `/pricing` shows them.
`active`, `trialing` and `past_due` subscriptions grant the tier; canceled/unpaid do not.
`cmd/billing-sync` (hourly cron) reconciles subscriptions whose webhook was lost.

## 8. Verify

```bash
curl -fsS https://taproot.example.com/health
curl -fsS https://taproot.example.com/api/v1/stats/catalog
#   expect "exact":true with open_jobs / unique_open_jobs / companies filled in
curl -fsS 'https://taproot.example.com/api/v1/jobs/search?q=engineer&limit=3'
#   expect a real total, not the whole catalogue, and no meta.ignored_params
```

Then in a browser: the job list renders with counts, one job page opens, the
apply button redirects to the employer, and a sign-in completes.

Two indexes are not optional. `reindex` builds the job index the search and the job
sitemaps read; **`reindex-companies` builds the company index the company sitemap and the
company pages read**. Without the second one, `/sitemap.xml` answers 500 with
`Index companies not found` even though the site otherwise looks healthy.

Redis is a cache with no persistence here (`--save ""`), so a reboot empties it and the
public figures fall back to estimates (`"exact": false`) until `rollup-stats` runs again.

## 9. Scheduled work

The base compose runs nothing on a timer: ingest, the search drain and the rollups
are run-once workers. Inside the `app` container they already have
`DATABASE_URL`, `MEILI_*` and `REDIS_URL`, so `/etc/cron.d/taproot` is enough:

```cron
SHELL=/bin/sh
PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

# New and changed postings reach Meilisearch through the outbox.
*/5  * * * * deploy cd /srv/taproot && docker compose exec -T app /app/search-drain

# Live sources. Each boardless provider is one crawl; add providers as you enable
# them (the boards table after the restore already lists the ones this fork has).
17   * * * * deploy cd /srv/taproot && for p in himalayas jobicy; do docker compose exec -T app /app/ingest "$p"; done

# Close postings whose page is gone; recount company facets from what is open.
23   3 * * * deploy cd /srv/taproot && docker compose exec -T app /app/liveness
41   3 * * * deploy cd /srv/taproot && docker compose exec -T app /app/recount-companies && docker compose exec -T app /app/rollup-stats && docker compose exec -T app /app/rollup-facets

# Full index rebuild. Weekly on two cores; nightly is a bigger box's schedule.
7    4 * * 0 deploy cd /srv/taproot && docker compose exec -T app /app/reindex
```

Two of these need a key that is optional everywhere else: `reindex` and
`rollup-facets` read `MEILI_MASTER_KEY` from the container environment (already
set), and `liveness` only touches the database.

## 10. Backups

Backups run via `deploy/backup.sh` from `/etc/cron.d/taproot-backup`:

```cron
15 2 * * * root flock -xn /tmp/taproot-backup.lock /srv/taproot/deploy/backup.sh >> /srv/taproot/logs/backup.log 2>&1
```

`backup.sh` writes to `.tmp`, verifies the archive, then renames atomically so an
interrupted run never masquerades as a good backup:

- Postgres: `pg_dump -Fc` checked with `pg_restore -l` into `hire-YYYY-MM-DD.dump`.
- S3 object data (`s3_data` volume): tar archive checked with `gzip -t` into `objects-YYYY-MM-DD.tar.gz`.
- Local retention is two days for both (COS keeps 14 days off-box).

Off-box copies to Tencent Cloud COS are enabled by setting `COS_BACKUP_BUCKET`,
`COS_BACKUP_REGION`, `COS_BACKUP_SECRET_ID` and `COS_BACKUP_SECRET_KEY` in `.env`
(`rclone` on the host uploads both archives and prunes remote files older than 14 days).
A host-local backup is not disaster recovery until that off-box sync is configured.

The five-minute watchdog (`deploy/watchdog.py`, cron in `/etc/cron.d/taproot-watchdog`)
checks the public site, public search API, Postgres, key containers (running, not paused),
disk usage, certificate expiry and backup freshness, and emails `WATCHDOG_ALERT_TO`
via `SMTP_URL` only on state changes (with a 6-hour reminder while still failing).

## 11. Upgrades

```bash
cd /srv/taproot
rsync -az --delete ... ./ deploy@43.156.188.100:/srv/taproot/   # or git pull
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml build
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml up -d
docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app /app/migrate
```

Run `migrate` before `up -d app` when the change reads new schema; the runner is
idempotent and refuses to re-run an applied file.

## Known gaps

- **Résumé blobs do not survive a restart.** The base file runs `adobe/s3mock`,
  an in-memory S3. Uploads work and are lost on `up -d`. A production bucket is
  `S3_ENDPOINT` / `S3_BUCKET` / `S3_ACCESS_KEY` / `S3_SECRET_KEY` pointing at COS
  or any S3-compatible store; `internal/platform/blobstore` speaks the generic S3
  API. Until then the feature degrades, it does not break.
- **No systemd units in this repository.** The production host's units live in
  the private `taproot-ops` repository; the crontab above is the equivalent for a
  single box run from here.
- **A full reindex is CPU-hours on two cores.** Everything else on this box is
  comfortable; the rebuild is the one operation sized for a larger machine. On the
  reference host a 300,000-document rebuild took 25 minutes; 800,000 took 29
  minutes on a fast desktop and would take hours here.
- **`docker compose run app <cmd>` does not run `<cmd>`.** The image's entrypoint is
  the server, so the arguments are ignored and a second API starts instead. Run a
  worker with `docker compose run --rm --no-deps --entrypoint /app/<cmd> app`, or
  `docker compose exec -T app /app/<cmd>` against the running container (which is
  what the cron entries in §9 do).
- **`s3mock` needs ~384 MB.** It is a JVM application whose own memory calculator
  refuses to start below ~148 MB; a `mem_limit: 96m` crash-loops it.
