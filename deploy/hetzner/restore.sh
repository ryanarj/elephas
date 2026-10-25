#!/usr/bin/env bash
# ==============================================================================
# Elephas Disaster Recovery — PostgreSQL + pgvector Restore Script
# ==============================================================================
# Restores a compressed SQL dump (.sql.gz) into the running 'elephas-postgres'
# container. Matches the 15-Minute DR Playbook in SOLO_ENGINEER_SCALE_AND_ROLLOUT_PLAN.md.
#
# Usage:
#   ./deploy/hetzner/restore.sh /mnt/pgdata/backups/latest-dump.sql.gz
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_DIR="$(cd "$SCRIPT_DIR/../.." && pwd)"
BACKUP_FILE="${1:-/mnt/pgdata/backups/latest-dump.sql.gz}"

if [ ! -f "$BACKUP_FILE" ]; then
  echo "Error: Backup file not found at '$BACKUP_FILE'"
  echo "Usage: $0 </path/to/elephas_db_YYYYMMDD.sql.gz>"
  exit 1
fi

if [ -f "$APP_DIR/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  source "$APP_DIR/.env"
  set +a
fi

POSTGRES_USER="${POSTGRES_USER:-elephas}"
POSTGRES_DB="${POSTGRES_DB:-elephas_db}"
CONTAINER_NAME="${POSTGRES_CONTAINER:-elephas-postgres}"

echo "==> Verifying archive integrity for '$BACKUP_FILE'..."
gzip -t "$BACKUP_FILE"

echo "==> Restoring '$BACKUP_FILE' into database '$POSTGRES_DB' ($CONTAINER_NAME)..."
gunzip -c "$BACKUP_FILE" | docker exec -i "$CONTAINER_NAME" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"

echo "==> Restore completed successfully!"
