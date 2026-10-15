# Hetzner Cloud Integration & Infrastructure Connection Plan

> **Target Systems**: `elephas` Go API Backend, PostgreSQL + `pgvector`, and Hetzner Cloud (HCloud)  
> **Repository**: [`elephas`](file:///Users/ryanarj/iosApps/elephas)  
> **Author**: Antigravity  

---

## 1. Overview & Objective

The objective of this plan is to establish a secure, reproducible, and automated connection between the local developer environment, CI/CD pipelines, and **Hetzner Cloud (HCloud)** to host and run the **Elephas** backend service ([`cmd/api/main.go`](file:///Users/ryanarj/iosApps/elephas/cmd/api/main.go)) and its backing data stores (PostgreSQL 16 with `pgvector`).

Hetzner Cloud provides cost-effective, high-performance European/US cloud compute with native private networking, managed firewalls, attached block storage, and load balancers.

---

## 2. Hetzner Cloud Connection Methods Matrix

Connecting to Hetzner Cloud can be done at multiple layers depending on operational needs:

| Method | Best For | Prerequisites | Pros / Cons |
| :--- | :--- | :--- | :--- |
| **1. Official CLI (`hcloud`)** | Workstation dev control, ad-hoc server inspection, debug | `brew install hcloud`, API token | **Pros**: Instant setup, interactive contexts, human-friendly.<br>**Cons**: Manual steps, not state-tracked. |
| **2. Terraform / OpenTofu (`hetznercloud/hcloud`)** | Production IaC, reproducible infra, team collaboration | `terraform` or `tofu`, API token | **Pros**: Declarative state, full resource lifecycle, drift detection.<br>**Cons**: Requires managing state file (S3/local). |
| **3. Kubernetes / K3s (`hetzner-k3s` / CCM & CSI)** | Utilizing existing [`k8s/`](file:///Users/ryanarj/iosApps/elephas/k8s) manifests (`deployment.yaml`, `hpa.yaml`) | `kubectl`, `helm`, K3s cluster | **Pros**: Native multi-pod scaling, zero downtime rolling updates.<br>**Cons**: Higher operational complexity. |
| **4. Docker Context over SSH** | Single-node Docker Compose deployments | SSH key, remote Docker daemon | **Pros**: Run `docker compose up` remotely with no local overhead.<br>**Cons**: Single-node SPOF unless clustered. |
| **5. Go SDK (`hcloud-go/v2`)** | Custom deployment tooling, automated backend integration | Go dependency | **Pros**: Full programmatic API control in native Go.<br>**Cons**: Requires writing custom automation code. |

---

## 3. Architecture Topologies for Elephas on Hetzner

```mermaid
graph TD
    Client["Client Traffic (iOS theraPet)"] --> LB["Hetzner Cloud Load Balancer / Reverse Proxy"]
    LB -->|HTTPS 443 / SSL Termination| FW["Hetzner Cloud Firewall"]
    
    subgraph Hetzner_Private_Network ["Hetzner VPC (10.0.0.0/16 Private Network)"]
        FW --> API["Elephas Go Backend (Docker / K3s Pod)"]
        API -->|Port 5432| DB[("PostgreSQL 16 + pgvector (Attached Volume)")]
        API -->|Scrape /metrics| Prom["Prometheus / Grafana Cloud"]
    end

    Dev["Local Workstation / CI/CD"] -->|hcloud CLI / SSH / Terraform| HCloudAPI["Hetzner Cloud API"]
```

### Topology Options:
1. **Tier 1: Minimal MVP (Single Cloud Server + Docker Compose)**
   - **Compute**: 1x Hetzner Server (CPX21: 3 AMD vCPU, 4GB RAM or CAX21: 4 ARM vCPU, 8GB RAM @ ~€6-7/mo).
   - **Storage**: Attached Hetzner Block Storage Volume for `/var/lib/postgresql/data` (isolated from OS disk).
   - **Stack**: [`docker-compose.yml`](file:///Users/ryanarj/iosApps/elephas/docker-compose.yml) running `elephas` + `postgres:16-pgvector` + Caddy (automatic Let's Encrypt SSL).
   - **Security**: Hetzner Cloud Firewall exposing only ports 22 (SSH with key), 80, and 443.

2. **Tier 2: Production-Grade K3s Cluster (Utilizing [`k8s/`](file:///Users/ryanarj/iosApps/elephas/k8s))**
   - **Compute**: 1x Control Plane node + 2x Worker nodes.
   - **Networking**: Hetzner Private Network connecting nodes; Hetzner Cloud Controller Manager (CCM) managing routes.
   - **Ingress**: Hetzner Cloud Load Balancer forwarding to Traefik/Ingress-NGINX.
   - **Workloads**: Directly applies [`k8s/deployment.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/deployment.yaml), [`k8s/service.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/service.yaml), [`k8s/hpa.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/hpa.yaml), and [`k8s/configmap.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/configmap.yaml).

---

## 4. Step-by-Step Implementation Plan

### Phase 1: Hetzner Cloud Account & Authentication Setup
1. **Create Project**:
   - Log into [Hetzner Cloud Console](https://console.hetzner.cloud).
   - Create a dedicated project (e.g., `elephas-backend` or `therapet-prod`).
2. **Generate API Token**:
   - Navigate to **Security** -> **API Tokens**.
   - Create a Read & Write token with label `elephas-admin`.
   - Store securely in password manager / local environment.
3. **Configure SSH Keys**:
   - Generate local key if needed: `ssh-keygen -t ed25519 -C "ryan@elephas-deploy"`
   - Upload public key to Hetzner Cloud Console under **Security** -> **SSH Keys**.

---

### Phase 2: Local Workstation Connection & CLI Tooling
1. **Install `hcloud` CLI**:
   ```bash
   brew install hcloud
   ```
2. **Initialize CLI Context**:
   ```bash
   hcloud context create elephas-prod
   # Enter API Token when prompted
   ```
3. **Verify Connectivity**:
   ```bash
   hcloud server-type list
   hcloud datacenter list
   ```

---

### Phase 3: Infrastructure Provisioning & Networking Setup

#### 1. Define Security Firewall
Create a Hetzner Cloud Firewall (`elephas-firewall`):
- **Inbound Rules**:
  - `TCP 22`: SSH (restrict to developer IP or WireGuard subnet).
  - `TCP 80`: HTTP (Let's Encrypt validation & redirect).
  - `TCP 443`: HTTPS (Client API traffic).
- **Outbound Rules**:
  - Allow all IPv4 & IPv6 (needed for OIDC JWKS fetching, LLM API calls, package updates).

#### 2. Create Private VPC Network
- Subnet: `10.0.0.0/16` with zone `eu-central` (Falkenstein/Nuremberg) or `us-east` (Ashburn).
- Subnet name: `elephas-private-net`.

#### 3. Provision Compute & Storage
- Create persistent Block Storage Volume (`elephas-pgdata`, 20GB-50GB, XFS/EXT4).
- Launch Server attached to:
  - SSH Key: Registered key.
  - Firewall: `elephas-firewall`.
  - Network: `elephas-private-net`.

---

### Phase 4: Database & Application Deployment

#### For Docker Compose Deployment (Fastest Path to Cloud):
1. SSH into the provisioned server:
   ```bash
   ssh root@<SERVER_IP>
   ```
2. Mount the Hetzner persistent volume to `/mnt/pgdata`.
3. Clone or copy [`docker-compose.yml`](file:///Users/ryanarj/iosApps/elephas/docker-compose.yml) and environment file `.env`.
4. Configure production environment:
   ```bash
   DATABASE_URL=postgres://elephas:<SECURE_PASSWORD>@db:5432/elephas_db?sslmode=disable
   AUTH_MODE=oidc
   AUTH_JWKS_URL=https://<your-project>.supabase.co/auth/v1/.well-known/jwks.json
   ```
5. Launch service:
   ```bash
   docker compose up -d
   ```

#### For Kubernetes Deployment:
1. Deploy K3s with Hetzner CCM & CSI using `hetzner-k3s` or kubeconfig.
2. Create Kubernetes secrets from [`k8s/secret.yaml.example`](file:///Users/ryanarj/iosApps/elephas/k8s/secret.yaml.example).
3. Apply manifests:
   ```bash
   kubectl apply -f k8s/configmap.yaml
   kubectl apply -f k8s/deployment.yaml
   kubectl apply -f k8s/service.yaml
   kubectl apply -f k8s/hpa.yaml
   ```

---

### Phase 5: CI/CD Pipeline Automation (GitHub Actions)
Configure GitHub Actions to automatically deploy updates to Hetzner:
1. Add Repository Secrets in GitHub:
   - `HCLOUD_TOKEN`: Hetzner API Token.
   - `SSH_PRIVATE_KEY`: Deployment SSH private key.
   - `SERVER_IP`: Public IP of Hetzner server.
2. Add deploy step in [`.github/workflows/ci.yml`](file:///Users/ryanarj/iosApps/elephas/.github/workflows/ci.yml) to trigger remote image update on `main` merge.

---

## 5. Summary of Recommended Next Steps

1. Confirm preferred hosting model:
   - **Option 1**: Single VPS with Docker Compose & Hetzner Volume (Recommended for current stage, simplest & lowest maintenance).
   - **Option 2**: K3s Kubernetes Cluster (Recommended if multi-node redundancy and scaling via `hpa.yaml` are needed immediately).
   - **Option 3**: Terraform / OpenTofu IaC configuration script to automate everything.
2. Install `hcloud` via Homebrew on your Mac.
3. Retrieve or create the Hetzner Cloud API token.
