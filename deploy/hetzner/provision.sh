#!/usr/bin/env bash
# ==============================================================================
# Elephas Hetzner Cloud Infrastructure Provisioner (Phase 1 MVP)
# ==============================================================================
# Provisions:
#   1. Hetzner Cloud Firewall (SSH 22, HTTP 80, HTTPS/HTTP3 443)
#   2. Hetzner Private VPC Network (10.0.0.0/16)
#   3. Hetzner Persistent Block Storage Volume (20GB ext4 for PostgreSQL + pgvector)
#   4. Hetzner Cloud Server (Ubuntu 24.04 + cloud-init Docker/Caddy bootstrap)
#
# Prerequisites:
#   brew install hcloud
#   hcloud context create elephas-prod
# ==============================================================================

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# Configurable defaults (override via environment variables)
SERVER_NAME="${SERVER_NAME:-elephas-prod-01}"
SERVER_TYPE="${SERVER_TYPE:-cpx21}"           # cpx21 (3 AMD vCPU, 4GB RAM) or cax21 (4 ARM vCPU, 8GB RAM)
IMAGE="${IMAGE:-ubuntu-24.04}"
LOCATION="${LOCATION:-ash}"                   # ash (US-East), hil (US-West), fsn1/nbg1 (Germany), hel1 (Finland)
NETWORK_ZONE="${NETWORK_ZONE:-us-east}"       # us-east, us-west, or eu-central (must match LOCATION region)
FIREWALL_NAME="${FIREWALL_NAME:-elephas-firewall}"
NETWORK_NAME="${NETWORK_NAME:-elephas-private-net}"
VOLUME_NAME="${VOLUME_NAME:-elephas-pgdata}"
VOLUME_SIZE="${VOLUME_SIZE:-20}"              # Size in GB
SSH_KEY_NAME="${SSH_KEY_NAME:-}"              # Optional: specific hcloud SSH key name

echo "==> Checking Hetzner Cloud CLI (hcloud)..."
if ! command -v hcloud >/dev/null 2>&1; then
  echo "Error: 'hcloud' CLI is not installed."
  echo "Install it via Homebrew: brew install hcloud"
  echo "Then authenticate:       hcloud context create elephas-prod"
  exit 1
fi

if ! hcloud server list >/dev/null 2>&1; then
  echo "Error: 'hcloud' cannot authenticate with Hetzner Cloud API."
  echo "Run: hcloud context create elephas-prod (or export HCLOUD_TOKEN=<token>)"
  exit 1
fi

# Resolve SSH key
if [ -z "$SSH_KEY_NAME" ]; then
  SSH_KEY_NAME="$(hcloud ssh-key list -o noheader -o columns=name | head -n 1 || true)"
  if [ -z "$SSH_KEY_NAME" ]; then
    if [ -f "$HOME/.ssh/id_ed25519.pub" ]; then
      SSH_KEY_NAME="elephas-deploy-key"
      echo "==> Uploading local ~/.ssh/id_ed25519.pub as '$SSH_KEY_NAME'..."
      hcloud ssh-key create --name "$SSH_KEY_NAME" --public-key-from-file "$HOME/.ssh/id_ed25519.pub"
    else
      echo "Error: No SSH key found in Hetzner Cloud account and ~/.ssh/id_ed25519.pub does not exist."
      echo "Generate one with: ssh-keygen -t ed25519 -C 'elephas-deploy'"
      exit 1
    fi
  fi
fi
echo "==> Using SSH Key: $SSH_KEY_NAME"

# 1. Firewall
if ! hcloud firewall describe "$FIREWALL_NAME" >/dev/null 2>&1; then
  echo "==> Creating Firewall '$FIREWALL_NAME'..."
  hcloud firewall create --name "$FIREWALL_NAME"
  hcloud firewall add-rule "$FIREWALL_NAME" \
    --direction in --protocol tcp --port 22 \
    --source-ips 0.0.0.0/0 --source-ips ::/0 \
    --description "SSH Access"
  hcloud firewall add-rule "$FIREWALL_NAME" \
    --direction in --protocol tcp --port 80 \
    --source-ips 0.0.0.0/0 --source-ips ::/0 \
    --description "HTTP & ACME Challenge"
  hcloud firewall add-rule "$FIREWALL_NAME" \
    --direction in --protocol tcp --port 443 \
    --source-ips 0.0.0.0/0 --source-ips ::/0 \
    --description "HTTPS API & SSE"
  hcloud firewall add-rule "$FIREWALL_NAME" \
    --direction in --protocol udp --port 443 \
    --source-ips 0.0.0.0/0 --source-ips ::/0 \
    --description "HTTP/3 QUIC"
else
  echo "==> Firewall '$FIREWALL_NAME' already exists."
fi

# 2. Private VPC Network
if ! hcloud network describe "$NETWORK_NAME" >/dev/null 2>&1; then
  echo "==> Creating Private VPC Network '$NETWORK_NAME' (10.0.0.0/16 in $NETWORK_ZONE)..."
  hcloud network create --name "$NETWORK_NAME" --ip-range 10.0.0.0/16
  hcloud network add-subnet "$NETWORK_NAME" \
    --network-zone "$NETWORK_ZONE" \
    --type cloud \
    --ip-range 10.0.1.0/24
else
  echo "==> Private Network '$NETWORK_NAME' already exists."
fi

# 3. Persistent Block Storage Volume for PostgreSQL + pgvector
if ! hcloud volume describe "$VOLUME_NAME" >/dev/null 2>&1; then
  echo "==> Creating ${VOLUME_SIZE}GB Block Storage Volume '$VOLUME_NAME' in $LOCATION..."
  hcloud volume create \
    --name "$VOLUME_NAME" \
    --size "$VOLUME_SIZE" \
    --location "$LOCATION" \
    --format ext4
else
  echo "==> Block Storage Volume '$VOLUME_NAME' already exists."
fi

# 4. Cloud Server
if ! hcloud server describe "$SERVER_NAME" >/dev/null 2>&1; then
  echo "==> Provisioning Server '$SERVER_NAME' ($SERVER_TYPE, $IMAGE) in $LOCATION..."
  hcloud server create \
    --name "$SERVER_NAME" \
    --type "$SERVER_TYPE" \
    --image "$IMAGE" \
    --location "$LOCATION" \
    --ssh-key "$SSH_KEY_NAME" \
    --firewall "$FIREWALL_NAME" \
    --network "$NETWORK_NAME" \
    --volume "$VOLUME_NAME" \
    --automount \
    --user-data-from-file "$SCRIPT_DIR/cloud-init.yaml"
else
  echo "==> Server '$SERVER_NAME' already exists."
fi

SERVER_IP="$(hcloud server ip "$SERVER_NAME")"

echo ""
echo "=============================================================================="
echo " Hetzner Cloud Infrastructure Ready!"
echo "=============================================================================="
echo " Server Name : $SERVER_NAME ($SERVER_TYPE)"
echo " Public IPv4 : $SERVER_IP"
echo " Location    : $LOCATION ($NETWORK_ZONE)"
echo " PG Volume   : $VOLUME_NAME (${VOLUME_SIZE}GB -> /mnt/pgdata)"
echo "=============================================================================="
echo " Next Steps:"
echo "   1. Point your DNS A record (e.g. api.therapet.app) -> $SERVER_IP"
echo "   2. Wait ~60s for cloud-init to finish installing Docker."
echo "   3. Deploy Elephas:"
echo "      ./deploy/hetzner/deploy.sh $SERVER_IP"
echo "=============================================================================="
