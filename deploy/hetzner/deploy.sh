#!/usr/bin/env bash
# ==============================================================================
# Elephas Remote Deployment Script for Hetzner Cloud
# ==============================================================================
# Syncs the repository to the Hetzner server (/opt/elephas), builds and starts
# the production Docker Compose stack (Caddy + Elephas + PostgreSQL 16 pgvector),
# installs the nightly backup cron job, and verifies /health.
#
# Usage:
#   ./deploy/hetzner/deploy.sh <SERVER_IP_OR_HOST> [SSH_USER]
# ==============================================================================

set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
SERVER_HOST="${1:-${HETZNER_HOST:-}}"
SSH_USER="${2:-${HETZNER_USER:-root}}"
REMOTE_DIR="/opt/elephas"

if [ -z "$SERVER_HOST" ]; then
  if command -v hcloud >/dev/null 2>&1; then
    SERVER_HOST="$(hcloud server ip "${SERVER_NAME:-elephas-prod-01}" 2>/dev/null || true)"
  fi
fi

if [ -z "$SERVER_HOST" ]; then
  echo "Usage: $0 <SERVER_IP_OR_HOST> [SSH_USER]"
  echo "Or set HETZNER_HOST=<ip> in your environment."
  exit 1
fi

SSH_TARGET="${SSH_USER}@${SERVER_HOST}"

echo "==> Checking SSH connectivity to $SSH_TARGET..."
ssh -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new "$SSH_TARGET" "mkdir -p $REMOTE_DIR /mnt/pgdata/pgdata /mnt/pgdata/backups"

echo "==> Syncing Elephas repository to $SSH_TARGET:$REMOTE_DIR..."
rsync -az --delete \
  --exclude '.git' \
  --exclude '.github' \
  --exclude '.env' \
  --exclude 'bin/' \
  --exclude 'tmp/' \
  --exclude 'documentation/' \
  --exclude 'coverage*' \
  --exclude '.DS_Store' \
  "$REPO_ROOT/" "${SSH_TARGET}:${REMOTE_DIR}/"

# If a local .env.prod exists, offer/upload it if remote .env is not configured yet
if [ -f "$REPO_ROOT/.env.prod" ]; then
  echo "==> Uploading local .env.prod to $SSH_TARGET:$REMOTE_DIR/.env..."
  scp "$REPO_ROOT/.env.prod" "${SSH_TARGET}:${REMOTE_DIR}/.env"
  ssh "$SSH_TARGET" "chmod 600 ${REMOTE_DIR}/.env"
fi

echo "==> Verifying remote .env configuration and launching production stack..."
ssh "$SSH_TARGET" bash -s <<EOF
set -euo pipefail
cd "$REMOTE_DIR"

if [ ! -f .env ]; then
  cp .env.prod.example .env
  chmod 600 .env
  echo ""
  echo "=============================================================================="
  echo " [ACTION REQUIRED] Created initial $REMOTE_DIR/.env from .env.prod.example."
  echo " Please edit $REMOTE_DIR/.env on the server (or create .env.prod locally)"
  echo " and set POSTGRES_PASSWORD, METRICS_PASSWORD, and your API keys, then re-run:"
  echo "   ./deploy/hetzner/deploy.sh $SERVER_HOST"
  echo "=============================================================================="
  exit 1
fi

if grep -q "CHANGE_ME" .env; then
  echo "Error: $REMOTE_DIR/.env still contains placeholder 'CHANGE_ME' values."
  echo "Please populate real secrets in $REMOTE_DIR/.env (or local .env.prod) and re-run."
  exit 1
fi

chmod +x deploy/hetzner/*.sh

echo "==> Building and starting Docker Compose production services..."
docker compose -f docker-compose.prod.yml --env-file .env up -d --build --remove-orphans

echo "==> Waiting for Elephas backend health check..."
for i in {1..20}; do
  if docker exec elephas-backend wget -qO- http://localhost:8080/health >/dev/null 2>&1; then
    echo "==> Elephas backend is healthy!"
    break
  fi
  if [ "\$i" -eq 20 ]; then
    echo "Error: Backend did not become healthy within 40 seconds."
    docker compose -f docker-compose.prod.yml logs --tail=50 backend
    exit 1
  fi
  sleep 2
done

echo "==> Installing nightly PostgreSQL backup cron job..."
./deploy/hetzner/backup.sh --install-cron

echo ""
docker compose -f docker-compose.prod.yml ps
EOF

echo ""
echo "=============================================================================="
echo " Deployment Complete! Verify live endpoint:"
echo "   curl -i https://\$(grep '^API_DOMAIN=' .env.prod 2>/dev/null | cut -d= -f2 || echo 'api.therapet.app')/health"
echo "=============================================================================="
