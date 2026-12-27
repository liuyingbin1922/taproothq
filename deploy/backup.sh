#!/bin/sh
# Atomic daily backup of Postgres and the S3 object volume, with optional COS upload.
# Cron: 15 2 * * * root flock -xn /tmp/taproot-backup.lock /srv/taproot/deploy/backup.sh
set -eu

ROOT_DIR=${TAPROOT_DIR:-/srv/taproot}
BACKUP_DIR=${BACKUP_DIR:-/var/backups/taproot}
ENV_FILE=${ENV_FILE:-$ROOT_DIR/.env}
DATE=$(date -u +%Y-%m-%d)
mkdir -p "$BACKUP_DIR" "$ROOT_DIR/logs"
chmod 0755 "$BACKUP_DIR" 2>/dev/null || true

log() { echo "$(date -u +%Y-%m-%dT%H:%M:%SZ) $*"; }

env_val() {
  if [ -f "$ENV_FILE" ]; then
    awk -v k="$1" 'index($0, k "=") == 1 { sub(/^[^=]*=/, ""); print }' "$ENV_FILE" \
      | tail -n 1 | sed -e 's/^"//' -e 's/"$//'
  fi
}

dump="$BACKUP_DIR/hire-$DATE.dump"
dump_tmp="$dump.tmp"
obj="$BACKUP_DIR/objects-$DATE.tar.gz"
obj_tmp="$obj.tar.gz.tmp"
trap 'rm -f "$dump_tmp" "$obj_tmp"' EXIT

rm -f "$dump_tmp"
log "pg_dump starting -> $dump"
docker exec -i taproot-db-1 pg_dump -U hire -d hire -Fc < /dev/null > "$dump_tmp"
[ -s "$dump_tmp" ]
docker exec -i taproot-db-1 pg_restore -l < "$dump_tmp" > /dev/null
mv -f "$dump_tmp" "$dump"
log "pg_dump verified and atomically renamed"

vol=$(docker volume ls --format '{{.Name}}' | grep -E '(^|_)s3_data$' | head -n 1 || true)
if [ -n "$vol" ]; then
  rm -f "$obj_tmp"
  log "archiving S3 volume $vol"
  docker run --rm -v "$vol:/data:ro" -v "$BACKUP_DIR:/backup" alpine:3.20 \
    tar -czf "/backup/objects-$DATE.tar.gz.tmp" -C /data .
  gzip -t "$obj_tmp"
  mv -f "$obj_tmp" "$obj"
  log "S3 volume archive verified"
else
  log "S3 volume s3_data not found; object archive skipped"
fi

trap - EXIT
find "$BACKUP_DIR" -name 'hire-*.dump' -mtime +3 -delete
find "$BACKUP_DIR" -name 'objects-*.tar.gz' -mtime +3 -delete
find "$BACKUP_DIR" -name '*.tmp' -mtime +1 -delete

cos_bucket=$(env_val COS_BACKUP_BUCKET)
cos_region=$(env_val COS_BACKUP_REGION)
cos_sid=$(env_val COS_BACKUP_SECRET_ID)
cos_sk=$(env_val COS_BACKUP_SECRET_KEY)
if [ -n "$cos_bucket" ] && [ -n "$cos_region" ] && [ -n "$cos_sid" ] && [ -n "$cos_sk" ]; then
  if command -v rclone > /dev/null 2>&1; then
    export RCLONE_CONFIG_COS_TYPE=s3
    export RCLONE_CONFIG_COS_PROVIDER=TencentCOS
    export RCLONE_CONFIG_COS_ACCESS_KEY_ID="$cos_sid"
    export RCLONE_CONFIG_COS_SECRET_ACCESS_KEY="$cos_sk"
    export RCLONE_CONFIG_COS_ENDPOINT="https://cos.${cos_region}.myqcloud.com"
    rclone copyto "$dump" "cos:$cos_bucket/db/$(basename "$dump")"
    rclone ls "cos:$cos_bucket/db/$(basename "$dump")" > /dev/null
    if [ -f "$obj" ]; then
      rclone copyto "$obj" "cos:$cos_bucket/objects/$(basename "$obj")"
      rclone delete --min-age 14d "cos:$cos_bucket/objects/" || log "warn: COS objects prune failed"
    fi
    rclone delete --min-age 14d "cos:$cos_bucket/db/" || log "warn: COS db prune failed"
    log "COS offsite sync verified (14-day remote retention)"
  else
    log "warn: COS_BACKUP_* set but rclone is not installed on host"
  fi
else
  log "offsite skipped (set COS_BACKUP_BUCKET/REGION/SECRET_ID/SECRET_KEY in .env to enable)"
fi
log "backup complete"
