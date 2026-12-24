#!/bin/sh
# Run one of the image's worker binaries inside the running app container.
# Every worker inherits DATABASE_URL, MEILI_* and REDIS_URL from the container env.
set -e
cd /srv/taproot
exec docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml exec -T app "$@"
