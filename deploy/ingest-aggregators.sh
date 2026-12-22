#!/bin/sh
# Runs every keyed aggregator whose credential is set in /srv/taproot/.env, plus every
# WhatJobs market with a publisher id. Cron runs it every six hours: the adapters'
# per-board page budgets assume four runs a day (Adzuna 250 req/day, Jooble 100/day).
# Providers without a credential are skipped silently.
set -u
cd /srv/taproot || exit 1
ENV_FILE=/srv/taproot/.env
get() { grep -E "^$1=" "$ENV_FILE" 2>/dev/null | tail -1 | cut -d= -f2-; }
run() {
  p=$1
  echo "ingest-aggregators: $p"
  docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app /app/ingest "$p" \
    || echo "ingest-aggregators: $p failed"
}
if [ -n "$(get ADZUNA_APP_ID)" ] && [ -n "$(get ADZUNA_APP_KEY)" ]; then run adzuna; fi
if [ -n "$(get JOOBLE_API_KEY)" ]; then run jooble; fi
if [ -n "$(get CAREERJET_API_KEY)" ] && [ -n "$(get CAREERJET_USER_IP)" ]; then run careerjet; fi
if [ -n "$(get USAJOBS_API_KEY)" ]; then run usajobs; fi
if [ -n "$(get REED_API_KEY)" ]; then run reed; fi
if [ -n "$(get FRANCE_TRAVAIL_CLIENT_ID)" ] && [ -n "$(get FRANCE_TRAVAIL_CLIENT_SECRET)" ]; then run francetravail; fi
if [ -n "$(get WHATJOBS_PUBLISHER_IDS)" ]; then
  for pair in $(get WHATJOBS_PUBLISHER_IDS | tr ',' ' '); do
    code=${pair%%:*}
    [ -n "$code" ] || continue
    if [ "$code" = "us" ]; then run whatjobs; else run "whatjobs-$code"; fi
  done
fi
exit 0
