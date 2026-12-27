#!/bin/sh
# Runs one keyless feed / aggregator ingest in a throwaway container so a crawl
# never shares the API container's cgroup memory budget. Cron calls this script.
#
# Usage:
#   ingest-free.sh run <provider> [ingest args...]   # one run under a global lock
#   ingest-free.sh batch-light                       # fast remote feeds
#   ingest-free.sh eures-next                        # next EURES country in rotation
set -u

ROOT_DIR=${TAPROOT_DIR:-/srv/taproot}
cd "$ROOT_DIR" || exit 1
STATE_DIR="$ROOT_DIR/run"
LOG_DIR="$ROOT_DIR/logs"
mkdir -p "$STATE_DIR" "$LOG_DIR"
LOCK_FILE="$STATE_DIR/free-ingest.lock"
LOG_FILE="$LOG_DIR/free-ingest.log"

log() { echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) $*" >> "$LOG_FILE"; }

one_run() {
  provider=$1
  shift
  budget=${FREE_INGEST_TIMEOUT:-1200}
  reserve=${FREE_INGEST_SWEEP_RESERVE:-300}

  exec 9>"$LOCK_FILE"
  if ! flock -xn 9; then
    log "free-ingest busy: skipped $provider $*"
    return 0
  fi

  safe=$(printf '%s' "$provider" | tr -c 'a-z0-9' '-')
  name="taproot-free-${safe}-$$"
  cleanup() {
    docker rm -f "$name" >/dev/null 2>&1 || true
    flock -u 9 2>/dev/null || true
    exec 9>&- 2>/dev/null || true
  }
  trap cleanup EXIT INT TERM

  log "start provider=$provider args=$* budget=${budget}s reserve=${reserve}s"
  timeout --kill-after=20 "$((budget + 180))" \
    docker compose -f docker-compose.yml -f deploy/docker-compose.prod.yml run --rm --no-deps -T \
      --name "$name" --entrypoint /app/ingest \
      -e "INGEST_RUN_TIMEOUT_SECONDS=$budget" \
      -e "INGEST_SWEEP_RESERVE_SECONDS=$reserve" \
      app "$provider" "$@" >> "$LOG_FILE" 2>&1
  rc=$?
  log "exit provider=$provider rc=$rc"
  trap - EXIT INT TERM
  cleanup
  return $rc
}

cmd=${1:-}
if [ -n "$cmd" ]; then
  shift
else
  echo "usage: ingest-free.sh run|batch-light|eures-next|ats-next" >&2
  exit 2
fi

case "$cmd" in
  run)
    [ $# -ge 1 ] || { echo "run needs a provider" >&2; exit 2; }
    one_run "$@"
    ;;
  batch-light)
    FREE_INGEST_TIMEOUT=360 one_run nodesk
    FREE_INGEST_TIMEOUT=360 one_run workingnomads
    FREE_INGEST_TIMEOUT=360 one_run justremote
    FREE_INGEST_TIMEOUT=360 one_run crossover
    FREE_INGEST_TIMEOUT=360 one_run flexprofessionals
    ;;
  eures-next)
    countries="at be bg hr cy cz dk ee fi fr de el hu is ie it lv li lt lu mt nl no pl pt ro sk si es se ch"
    total=0
    for _c in $countries; do total=$((total + 1)); done
    idx=0
    [ -f "$STATE_DIR/eures-index" ] && idx=$(cat "$STATE_DIR/eures-index" 2>/dev/null || echo 0)
    case "$idx" in ''|*[!0-9]*) idx=0 ;; esac
    pos=0
    code=""
    for c in $countries; do
      if [ "$pos" -eq "$((idx % total))" ]; then code=$c; break; fi
      pos=$((pos + 1))
    done
    echo "$(( (idx + 1) % total ))" > "$STATE_DIR/eures-index.tmp" && mv "$STATE_DIR/eures-index.tmp" "$STATE_DIR/eures-index"
    [ -n "$code" ] || exit 0
    FREE_INGEST_TIMEOUT=1800 FREE_INGEST_SWEEP_RESERVE=300 one_run eures "--board=$code"
    ;;
  ats-next)
    prov=${1:?provider}
    shards=${2:-4}
    case "$shards" in ''|*[!0-9]*|0) echo "shards must be a positive integer" >&2; exit 2 ;; esac
    sf="$STATE_DIR/ats-shard-$prov"
    idx=0
    [ -f "$sf" ] && idx=$(cat "$sf" 2>/dev/null || echo 0)
    case "$idx" in ''|*[!0-9]*) idx=0 ;; esac
    cur=$((idx % shards))
    echo "$(( (cur + 1) % shards ))" > "$sf.tmp" && mv "$sf.tmp" "$sf"
    FREE_INGEST_TIMEOUT=${ATS_TIMEOUT:-1800} one_run "$prov" "--shard=$((cur + 1))/$shards"
    ;;
  *)
    echo "unknown mode: $cmd" >&2
    exit 2
    ;;
esac
exit 0
