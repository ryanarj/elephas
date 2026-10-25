#!/usr/bin/env bash
# ==============================================================================
# Elephas Automated PostgreSQL 16 + pgvector Backup Script
# ==============================================================================
# Features:
#   - Dumps PostgreSQL database from 'elephas-postgres' container via pg_dump
#   - Compresses with gzip -9 and validates archive integrity
#   - Optional off-site upload to S3 / Cloudflare R2 / Hetzner Object Storage
#   - Prunes local snapshots older than BACKUP_RETENTION_DAYS (default: 7 days)
#   - Supports '--install-cron' to register a nightly 03:00 UTC cron job
#
# Usage:
#   ./deploy/hetzner/backup.sh                # Run backup immediately
#   ./deploy/hetzner/backup.sh --install-cron # Register nightly cron in /etc/cron.d
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
CRON_FILE="/etc/cron.d/elephas-postgres-backup"

if [ "${1:-}" = "--install-cron" ]; then
  echo "==> Installing nightly PostgreSQL backup cron job at $CRON_FILE (03:00 UTC)..."
  cat <<EOF > "$CRON_FILE"
SHELL=/bin/bash
PATH=/usr/local/sbin:/usr/local/bin:/sbin:/bin:/usr/sbin:/usr/bin
0 3 * * * root $APP_DIR/deploy/hetzner/backup.sh >> /var/log/elephas-backup.log 2>&1
EOF
  chmod 0644 "$CRON_FILE"
  echo "==> Cron job installed successfully."
  exit 0
fi

# Load environment configuration if present
if [ -f "$APP_DIR/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  source "$APP_DIR/.env"
  set +a
fi

POSTGRES_USER="${POSTGRES_USER:-elephas}"
POSTGRES_DB="${POSTGRES_DB:-elephas_db}"
CONTAINER_NAME="${POSTGRES_CONTAINER:-elephas-postgres}"
BACKUP_DIR="${BACKUP_DIR:-/mnt/pgdata/backups}"
BACKUP_RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-7}"
TIMESTAMP="$(date -u +"%Y%m%dT%H%M%SZ")"
BACKUP_FILE="${BACKUP_DIR}/elephas_db_${TIMESTAMP}.sql.gz"
LATEST_LINK="${BACKUP_DIR}/latest-dump.sql.gz"

mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

echo "[$(date -u +"%Y-%m-%dT%H:%M:%SZ")] Starting PostgreSQL backup for '$POSTGRES_DB'..."

# Execute consistent pg_dump inside container and compress stream
docker exec -i "$CONTAINER_NAME" \
  pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists --no-owner --no-privileges \
  | gzip -9 > "$BACKUP_FILE"

# Verify backup file is non-empty and passes gzip integrity check
if [ ! -s "$BACKUP_FILE" ] || ! gzip -t "$BACKUP_FILE"; then
  echo "Error: Backup file '$BACKUP_FILE' failed integrity check!"
  rm -f "$BACKUP_FILE"
  exit 1
fi

chmod 600 "$BACKUP_FILE"
ln -sf "$BACKUP_FILE" "$LATEST_LINK"

BACKUP_SIZE="$(du -h "$BACKUP_FILE" | cut -f1)"
echo "[$(date -u +"%Y-%m-%dT%H:%M:%SZ")] Local backup verified: $BACKUP_FILE ($BACKUP_SIZE)"

# Optional off-site S3 / Cloudflare R2 / Hetzner Object Storage upload
if [ -n "${BACKUP_S3_BUCKET:-}" ]; then
  if command -v aws >/dev/null 2>&1; then
    ENDPOINT_ARGS=()
    if [ -n "${BACKUP_S3_ENDPOINT:-}" ]; then
      ENDPOINT_ARGS=(--endpoint-url "$BACKUP_S3_ENDPOINT")
    fi
    echo "==> Uploading snapshot to ${BACKUP_S3_BUCKET}..."
    aws s3 cp "${ENDPOINT_ARGS[@]}" "$BACKUP_FILE" "${BACKUP_S3_BUCKET}/elephas_db_${TIMESTAMP}.sql.gz"
    aws s3 cp "${ENDPOINT_ARGS[@]}" "$BACKUP_FILE" "${BACKUP_S3_BUCKET}/latest-dump.sql.gz"
  elif command -v rclone >/dev/null 2>&1; then
    echo "==> Uploading snapshot via rclone to ${BACKUP_S3_BUCKET}..."
    rclone copyto "$BACKUP_FILE" "${BACKUP_S3_BUCKET}/elephas_db_${TIMESTAMP}.sql.gz"
    rclone copyto "$BACKUP_FILE" "${BACKUP_S3_BUCKET}/latest-dump.sql.gz"
  else
    echo "Warning: BACKUP_S3_BUCKET is set, but neither 'aws' nor 'rclone' CLI is installed."
  fi
fi

# Prune local backups older than BACKUP_RETENTION_DAYS
echo "==> Pruning local backups older than ${BACKUP_RETENTION_DAYS} days..."
find "$BACKUP_DIR" -maxdepth 1 -type f -name "elephas_db_*.sql.gz" -mtime "+${BACKUP_RETENTION_DAYS}" -delete

echo "[$(date -u +"%Y-%m-%dT%H:%M:%SZ")] Backup finished cleanly."
