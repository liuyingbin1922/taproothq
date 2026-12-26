#!/bin/sh
# Run one of the image's worker binaries inside the running app container.
# Every worker inherits DATABASE_URL, MEILI_* and REDIS_URL from the container env.
# Non-blocking flock per binary name: if the previous cron run is still going,
# skip this tick with exit 0 instead of stacking concurrent workers in `app`.
set -e
cd "${TAPROOT_DIR:-/srv/taproot}"

bin=${1:?usage: worker.sh /app/<worker> [args...]}
key=$(printf '%s' "$(basename "$bin")" | tr -c 'a-zA-Z0-9_.-' '_')
exec flock -xn "/tmp/taproot-worker-${key}.lock" \
  docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app "$@" < /dev/null
