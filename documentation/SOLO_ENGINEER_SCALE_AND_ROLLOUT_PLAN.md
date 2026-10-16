# Solo Engineer Playbook: Scaling & Rolling Out TheraPet + Elephas (100 → 1,000 → 10,000 → N DAU)

> **Target Systems**: [`theraPet`](file:///Users/ryanarj/iosApps/theraPet) (Native Swift/SwiftUI iOS Client) & [`elephas`](file:///Users/ryanarj/iosApps/elephas) (Go 1.23 Microservice + PostgreSQL 16 `pgvector`)  
> **Role Context**: Solo Full-Stack Mobile & Infrastructure Engineer (1-Person Team)  
> **Primary Goals**: Operational simplicity, zero-downtime reliability, strict LLM token cost control, and painless progressive scaling.

---

## 1. Executive Summary & Core Constraints

Supporting a real-time behavioral veterinary platform with AI coaching, video/audio desensitization, longitudinal analytics, and subscription entitlements as a **single engineer** requires a radically disciplined engineering philosophy:
1. **Boring, Proven Technology**: Go’s standard library HTTP server + PostgreSQL 16 (`pgvector`) is capable of sustaining **20,000+ QPS on a single modern machine** when properly indexed. Avoid distributed microservices, Kubernetes clusters, or multi-region setups until forced by scale.
2. **Zero-Maintenance Infrastructure**: Outsource undifferentiated heavy lifting (Auth via Supabase OIDC JWKS, App Store IAP via StoreKit 2 + App Store Server Notifications v2, Error Tracking via Sentry).
3. **Strict LLM & Database Unit Economics**: LLM API calls and unindexed vector embeddings are the two primary vectors for financial ruin and service degradation. Model tiering (Tier 1 Flash vs. Tier 2 Deep) and client quota enforcement must be active from Day 1.
4. **Asymmetric Failure Isolation**: The iOS app must remain 100% functional offline (SwiftData local storage, on-device CoreML breed scanner, local clicker/audio synthesis) even if the Elephas backend or external AI APIs experience outages.

---

## 2. System Architecture & Feature Interaction Topology

```mermaid
flowchart TD
    subgraph ClientLayer ["iOS Client (theraPet)"]
        UI["SwiftUI Views\n(Home, Pet, CoachChat, Studio)"]
        SD[("Local SwiftData\nOffline First Cache")]
        StoreKit["StoreKit 2\n(Free / Calm / Thrive)"]
        ClientCoreML["CoreML MobileNetV2\n(Breed Scanner on Device)"]
        ClientAudio["AVAudioEngine\n(Desensitization Studio)"]
        APIClient["APIClient.swift\n(Bearer Auth + SSE Stream)"]
        
        UI <--> SD
        UI --> ClientCoreML
        UI --> ClientAudio
        UI <--> APIClient
        UI <--> StoreKit
    end

    subgraph EdgeAndIngress ["Edge & Reverse Proxy"]
        DNS["Cloudflare DNS / Let's Encrypt"]
        Proxy["Caddy 2 / Hetzner Load Balancer\n(SSL Termination, Rate Limiting)"]
        DNS --> Proxy
    end

    subgraph BackendCore ["Elephas Go Backend (cmd/api/main.go)"]
        AuthMiddleware["Auth & JIT Cache\n(OIDC JWKS / Dev Token)"]
        RateLimit["Token-Bucket Rate Limiter"]
        QuotaSvc["Subscription & Quota Engine\n(Free: 3 msgs/day, Calm: 20, Thrive: 100)"]
        ConvHandler["Conversation & SSE Stream\n(/v1/conversations/{id}/messages)"]
        LifetimeHandler["Lifetime Behavioral Engine\n(Life Stages, Human Age, 3-3-3)"]
        Metrics["Prometheus APM (/metrics)"]
    end

    subgraph LLMOrchestrator ["LLM Pipeline & Inference"]
        Guardrail["Guardrail & Intent Classifier\n(Pet Clinical Scope Check)"]
        Tier1Model["Tier 1 Fast Model\n(Gemini 1.5 Flash / GPT-4o-mini)"]
        Tier2Model["Tier 2 Clinical Model\n(GPT-4o / Gemini 1.5 Pro)"]
    end

    subgraph DataTier ["Persistence & Semantic Memory"]
        PG[("PostgreSQL 16\n(Relational: Pets, Check-ins, Incidents)")]
        PGVector[("pgvector\n(Memories & Clinical Embeddings)")]
        Backups[("Automated Backups\n(S3 / Hetzner Storage Box)")]
    end

    APIClient -->|HTTPS / SSE| Proxy
    Proxy --> AuthMiddleware
    AuthMiddleware --> RateLimit
    RateLimit --> QuotaSvc
    QuotaSvc --> ConvHandler
    QuotaSvc --> LifetimeHandler
    ConvHandler --> Guardrail
    Guardrail -->|Routine Inquiries| Tier1Model
    Guardrail -->|Dunbar 3+ / High Severity| Tier2Model
    ConvHandler <--> PGVector
    LifetimeHandler <--> PG
    PG --> Backups
```

---

## 3. Unit Economics & Traffic Modeling per Active User

To plan capacity and budgets accurately, we establish the baseline activity profile of **1 Daily Active User (DAU)**:

### 3.1 Typical Daily User Workload
| Action | Frequency / User / Day | Data Payload | Compute / API Impact |
| :--- | :--- | :--- | :--- |
| **App Launch & Sync** | 2 sessions | GET `/v1/users/me/profile`, `/v1/pets` | 2 light relational queries (cached in Go memory) |
| **Daily FAS Check-In** | 1 check-in | POST `/api/v1/check-ins` | 1 DB insert, streak increment, quota tick |
| **Incident / Trigger Log** | 0.2 incidents (avg) | POST `/api/v1/incidents` | 1 DB insert, optional memory embedding |
| **Lifetime Journey / Stats** | 1 view | GET `/api/v1/pets/{id}/lifetime/summary` | Mathematical calculation in Go (<1ms) |
| **AI Behavioral Coach Chat**| 4 messages (average) | POST `/v1/conversations/{id}/messages` (SSE) | 4 LLM calls, 4 vector similarity searches, ~2,000 prompt tokens + ~600 output tokens |
| **Total Daily API Requests**| **~10 – 15 requests/DAU** | ~50 KB bandwidth | Minimal CPU; bottleneck is LLM latency and DB connections |

### 3.2 Peak-to-Average Traffic Math
- Pet activity is diurnal: ~60% of all activity occurs during two peak windows: **Morning (7:00 AM – 9:00 AM)** and **Evening (6:00 PM – 9:00 PM)** (total 5 peak hours).
- **Peak QPS Multiplier**: ~4.0x average QPS.

---

## 4. Phase-by-Phase Scaling Blueprint (100 → 1,000 → 10,000 → N DAU)

```
[Scale Progression Matrix]
100 DAU      ───►  1,000 DAU    ───►  10,000 DAU   ───►  N DAU (50k - 100k+)
Single VM          Split DB/App       Multi-Pod/K3s      Distributed Read-Replicas
Docker Compose     Automated WAL-G    PgBouncer Pool     Self-Hosted SLM / Semantic Cache
~$7 / month        ~$25 / month       ~$120 / month      ~$800 - $1,500 / month
```

---

### Phase 1: 100 DAU (Beta & Launch Validation)

*Target: Validate stability, test on real devices, establish zero-touch CI/CD, and keep total overhead near zero.*

#### 1. System Metrics & Capacity
- **Daily Requests**: ~1,200 requests/day
- **Average QPS**: ~0.015 req/sec (Peak: ~0.1 QPS)
- **Concurrent SSE Streams**: 1–3 simultaneous streams
- **Database Size**: < 20 MB total storage
- **LLM Monthly Cost**: ~$5 – $15/month

#### 2. Infrastructure Setup (The "Boring Stack")
- **Compute**: 1x Hetzner Cloud Server (**CPX21**: 3 AMD vCPUs, 4GB RAM @ €6.99/mo) or CAX21 (4 ARM vCPUs, 8GB RAM @ €6.89/mo).
- **Architecture**: Single-box `docker-compose.yml`:
  - `caddy:2-alpine`: Reverse proxy, automated Let's Encrypt TLS certificates, HTTP/2 termination.
  - `elephas`: Native compiled Go binary container (non-root `appuser`, ~25MB image).
  - `postgres:16-pgvector`: Database container with data mounted on Hetzner attached block storage volume (10 GB @ €0.50/mo).
- **Client Configuration**:
  - Point `APIClient.swift` `baseURL` to `https://api.therapet.app`.
  - Migrate `CoachChatView` from direct client-side OpenAI calls to Elephas SSE endpoint (`/v1/conversations/{id}/messages`), keeping API secrets off client binaries.

#### 3. Solo Engineer Operational Checklist for 100 DAU
- [ ] **Automated Backups**: Nightly cron executing `docker exec postgres pg_dump -U elephas | gzip` and uploading to an encrypted S3 bucket or Hetzner Storage Box. Retain 7 daily snapshots.
- [ ] **Health Monitoring**: Set up a free UptimeRobot or BetterUptime ping to `GET /health` every 60 seconds with push notifications to your phone.
- [ ] **Client Crash Telemetry**: Configure Apple Crashlytics or Sentry iOS SDK in `TheraPetApp.swift`.
- [ ] **StoreKit Sandbox Testing**: Complete end-to-end StoreKit 2 testing for Essentials, Calm, and Thrive tiers using Xcode StoreKit Configuration file.

---

### Phase 2: 1,000 DAU (Early Traction & Public App Store Launch)

*Target: High availability, crash prevention, structured logs, and automated deployment pipelines.*

#### 1. System Metrics & Capacity
- **Daily Requests**: ~15,000 requests/day
- **Average QPS**: ~0.2 req/sec (Peak: ~1.5 – 3.0 QPS)
- **Concurrent SSE Streams**: 10–25 simultaneous streams
- **Database Size**: ~500 MB (grows ~50 MB/month)
- **LLM Monthly Cost**: ~$50 – $150/month (with Tier 1 routing)

#### 2. Architecture & Infrastructure Evolution
- **Split App & Database**:
  - **App Server**: 1x Hetzner **CPX21** (3 AMD vCPU, 4GB RAM) running `elephas` + Caddy.
  - **Database Server**: 1x Dedicated Hetzner **CPX21** running PostgreSQL 16 + pgvector on a private VPC network (10.0.0.0/16).
  - **Why?** A runaway database query or vector index rebuild must never starve the Go API of CPU or memory.
- **Database Tuning**:
  ```sql
  -- Tune postgresql.conf for 4GB RAM
  shared_buffers = 1GB
  effective_cache_size = 3GB
  maintenance_work_mem = 256MB
  checkpoint_completion_target = 0.9
  wal_buffers = 16MB
  default_statistics_target = 100
  random_page_cost = 1.1
  effective_io_concurrency = 200
  work_mem = 10MB
  ```
- **Vector Search Optimization**:
  - Ensure an HNSW cosine index exists on `memories(embedding)` (already applied in migration `000009_add_scale_indexes_and_optimizations.up.sql`):
    ```sql
    CREATE INDEX IF NOT EXISTS idx_memories_embedding_hnsw ON memories USING hnsw (embedding vector_cosine_ops);
    ```

#### 3. LLM Guardrails & Quota Enforcement
- Enforce `QuotaService` strictly:
  - **Essentials (Free)**: 3 coach messages / day.
  - **Calm (Tier 1)**: 20 coach messages / day.
  - **Thrive (Tier 2)**: 100 coach messages / day.
- Route 95% of queries to **Tier 1 Fast Model** (`gemini-1.5-flash` or `gpt-4o-mini`). Only escalate to **Tier 2** (`gpt-4o`) if Dunbar Bite Level $\ge 3$ or explicit medical disclaimer generation is needed.

#### 4. Solo Engineer Operational Checklist for 1,000 DAU
- [ ] **Continuous Deployment (CI/CD)**: GitHub Actions workflow on `main` push:
  1. Run `make test` & `golangci-lint`.
  2. Build and push Docker image to GitHub Container Registry (GHCR).
  3. SSH into Hetzner host and execute zero-downtime rolling reload: `docker compose pull && docker compose up -d`.
- [ ] **X-Request-ID Correlation**: Ensure every client request passes `X-Request-ID` from `APIClient.swift` to `elephas` logger so client errors can be matched in Go logs with one query.
- [ ] **Observability**: Expose `/metrics` to Grafana Cloud (Free Tier) to track 5xx error rates, response latencies, and Go goroutine counts.

---

### Phase 3: 10,000 DAU (Scale-up, Revenue Generation & High Concurrency)

*Target: Eliminating single points of failure, protecting against connection pool exhaustion, and optimizing cost-per-user.*

#### 1. System Metrics & Capacity
- **Daily Requests**: ~150,000 – 200,000 requests/day
- **Average QPS**: ~2.5 req/sec (Peak: **25 – 45 QPS**)
- **Concurrent SSE Streams**: 150 – 350 persistent HTTP streams
- **Database Size**: 5 – 10 GB
- **LLM Monthly Cost (Unoptimized)**: ~$1,500 – $3,000/month
- **LLM Monthly Cost (Optimized via Caching & Tiering)**: **~$350 – $600/month**

#### 2. Architecture & Infrastructure Evolution

```mermaid
flowchart TD
    Client["10,000 DAU Mobile Clients"] --> LB["Hetzner Managed Load Balancer (€5/mo)\nHealthchecks / SSL Offloading"]
    
    subgraph AppCluster ["Stateless Backend Cluster (Private Network)"]
        Node1["Elephas Instance 1\n(2 vCPU, 4GB RAM)"]
        Node2["Elephas Instance 2\n(2 vCPU, 4GB RAM)"]
    end
    
    LB --> Node1
    LB --> Node2

    subgraph DataCluster ["Data & Caching Tier"]
        Redis[("Redis / Dragonfly\n(Rate Limiting & Token Buckets)")]
        PgBouncer["PgBouncer Connection Pooler\n(max_connections: 500 -> 25)"]
        PrimaryDB[("PostgreSQL 16 Primary\n(Dedicated Server: 8 vCPU, 16GB RAM)")]
    end

    Node1 <--> Redis
    Node2 <--> Redis
    Node1 --> PgBouncer
    Node2 --> PgBouncer
    PgBouncer --> PrimaryDB
```

#### 3. Key Scaling Bottlenecks & Solo-Engineer Solutions

##### A. PostgreSQL Connection Exhaustion
- **The Problem**: 350 concurrent SSE streaming connections will keep 350 HTTP connections open for 15–30 seconds. If each goroutine holds an active SQL connection, Postgres will crash from thread exhaustion (`FATAL: remaining connection slots are reserved`).
- **The Solution**: 
  - Release the database transaction **before** entering the long-running SSE chunk streaming loop!
  - Place **PgBouncer** in transaction-pooling mode in front of Postgres. Even with 1,000 open backend goroutines, PgBouncer multiplexes them onto **25 physical Postgres server connections**.

##### B. Redis / Dragonfly Shared Rate Limiting
- Move from in-memory Go rate limiting to Redis. Use sliding-window rate limiting to prevent DDOS, credential stuffing, or script abuse across scaled API instances.

##### C. LLM Cost Containment Engine
1. **Semantic Memory Cache**: Hash user queries. If a user asks *"What treat should I use for puppy crate training?"*, check similarity against recent high-quality answers. If similarity $> 0.94$, serve cached response without hitting LLM API.
2. **Context Window Pruning**: Do not send the entire pet history in prompt context. Summarize old incidents into a 3-line structured signalment string (`domain.BuildLifetimePromptContext`).
3. **Provider Fallback Circuit Breaker**: If OpenAI has an outage, automatically failover to Gemini 1.5 Flash via standard interface (`internal/llm/client.go`).

#### 4. Solo Engineer Operational Checklist for 10,000 DAU
- [ ] **Automated Database Snapshots & Point-In-Time-Recovery (PITR)**: Configure `wal-g` or `pgBackRest` with continuous WAL streaming to Cloudflare R2 / S3. Test full database restoration monthly using a test script.
- [ ] **On-Call & Alerting**: Connect Grafana Cloud alerts to **PagerDuty** or **Opsgenie** (or Pushover for low cost). Alert ONLY on actionable conditions:
  - Error rate $> 2\%$ for 3 consecutive minutes.
  - Disk space $> 80\%$.
  - Database pool saturation $> 90\%$.
- [ ] **App Store Server Notifications v2**: Verify `internal/subscription/notification_processor.go` processes refunds, renewals, and cancellations immediately so entitlement states never get out of sync.

---

### Phase 4: N DAU (50,000 – 100,000+ DAU & Beyond)

*Target: Enterprise throughput, read/write splitting, automated sharding/partitioning, and self-hosted inference.*

#### 1. System Metrics & Capacity
- **Daily Requests**: 1,000,000+ requests/day
- **Average QPS**: ~15 – 25 req/sec (Peak: **150 – 350 QPS**)
- **Concurrent SSE Streams**: 1,000 – 3,000 streams
- **Database Size**: 50 GB – 200 GB+

#### 2. Advanced Scaling Architecture
1. **PostgreSQL Read Replicas**:
   - Split queries in Go repositories:
     - Primary DB: Writes (Check-ins, Incidents, User edits, Badges).
     - Read Replica: Heavy queries (FAS Progress Chart 90-day aggregations, Clinical Report generation, Historical timelines).
2. **Table Partitioning**:
   - Partition `pet_check_ins` and `behavior_incidents` by calendar year/month (`PARTITION BY RANGE (created_at)`).
3. **Cold Storage Archival**:
   - Conversations older than 90 days are compressed and moved to object storage (Cloudflare R2), keeping primary database tables lean and memory-resident.
4. **Self-Hosted Small Language Models (SLMs)**:
   - Run a quantized `Llama-3.1-8B-Instruct` or `Mistral-7B` on a dedicated GPU instance (e.g. Hetzner GEX44 or RunPod @ ~$150/mo) using **vLLM**.
   - Use this self-hosted model for guardrails, intent parsing, and entity extraction.
   - **Cost Savings**: Slashes token expenses by **80%** compared to commercial proprietary APIs at 100k DAU.

---

## 5. Mobile Client Rollout Strategy (`theraPet`)

A backend failure is bad, but a buggy iOS client update shipped to 10,000 users can take days to fix due to Apple App Store review cycles. The solo engineer must adopt strict defensive release practices:

```mermaid
flowchart LR
    A["TestFlight Internal\n(1-2 Devices)"] --> B["TestFlight Public Beta\n(50-100 Users)"]
    B --> C["App Store Phased Rollout\nDay 1: 1%"]
    C --> D["Day 2: 2%\nDay 3: 5%\nDay 4: 10%"]
    D --> E["Day 5: 20%\nDay 6: 50%\nDay 7: 100%"]
    
    C -.->|Crash Spike Detected| Halt["Halt Phased Release in App Store Connect"]
```

### 1. Client Defensive Rules
- **Runtime Feature Flags**: All major features (e.g. `enableBreedScanner`, `enableHouseholdTeam`, AI Coach streaming) must be gated by remote feature flags (`FeatureFlags.swift`), allowing immediate client-side kill without waiting for App Store approval.
- **Graceful Network Degradation**: If `APIClient.swift` receives 5xx or network timeout, the UI must seamlessly persist check-ins and notes to local SwiftData and show a non-intrusive *"Offline - Changes will sync when connected"* banner.
- **StoreKit 2 Transaction Listener**: Keep `Transaction.updates` active throughout the app lifecycle so subscription upgrades take effect immediately without requiring app restarts.

---

## 6. The Solo-Engineer On-Call & Disaster Recovery Playbook

When you are the only engineer, **simplicity is your SLA**. You cannot afford complicated recovery manuals.

### 6.1 The 15-Minute Disaster Recovery Plan (RTO < 15 min, RPO < 1 hr)
If the primary Hetzner host experiences hardware failure:
1. **Infrastructure as Code**: Keep a single `docker-compose.prod.yml` and environment template in Git.
2. **Spin Up New Server**: Launch a new Hetzner cloud server in any available datacenter via CLI:
   ```bash
   hcloud server create --type cpx21 --image ubuntu-24.04 --name elephas-dr --ssh-key my-key
   ```
3. **One-Command Database Restore**:
   ```bash
   # Pull latest WAL / snapshot from S3
   aws s3 cp s3://therapet-backups/latest-dump.sql.gz .
   gunzip -c latest-dump.sql.gz | docker exec -i elephas-postgres psql -U elephas elephas_db
   ```
4. **DNS Flip**: Point Cloudflare DNS record `api.therapet.app` to the new server's IPv4 address. Caddy automatically provisions a new TLS certificate within 15 seconds.

### 6.2 The Three Golden Rules for Solo Sanity
1. **Never Deploy on Friday Afternoons**: Mobile review cycles and weekend outages will ruin your life. Deploy on Tuesday mornings.
2. **Alert on Symptoms, Not Causes**: Do not page yourself because CPU hit 75%. Page yourself only if:
   - 5xx error rate exceeds 2% for 3 minutes.
   - External OpenAI/Gemini API error rate exceeds 5%.
   - Database disk space drops below 15%.
3. **Automate Repository Hygiene**: Run `make test`, `make test-race`, and database schema checks automatically on every pull request. No untested code ever touches production.

---

## 7. Cost Projection Summary

| Tier | DAU | Monthly Compute & DB | LLM API Token Spend | Observability & Tools | Total Cost / Month | Est. Monthly Revenue (Calm/Thrive @ 4% Conv) |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Phase 1** | **100** | $7 (Single VM) | $15 (OpenAI/Gemini) | $0 (Free tiers) | **~$22 / mo** | ~$40 / mo (Breakeven) |
| **Phase 2** | **1,000** | $25 (App + DB) | $90 (Tier 1 Routing) | $0 (Grafana Free) | **~$115 / mo** | ~$400 / mo |
| **Phase 3** | **10,000**| $120 (LB + App + DB + Redis) | $450 (Cached + Flash) | $35 (Sentry/Pager) | **~$605 / mo** | ~$4,000 / mo |
| **Phase 4** | **100,000**| $650 (Cluster + Replicas) | $2,200 (Self-hosted/SLM)| $150 (Dedicated APM)| **~$3,000 / mo**| ~$40,000 / mo |

---

## 8. Summary Action Plan for the Engineer

1. **Immediate Next Step**:
   - Deploy `elephas` to Hetzner using the Phase 1 Docker Compose topology outlined in `HETZNER_CLOUD_INTEGRATION_PLAN.md`.
2. **Wire Mobile AI Coach to Elephas**:
   - Update `theraPet`'s `CoachChatView` and `APIClient` to point chat traffic to Elephas `/v1/conversations/{id}/messages` instead of direct client-side OpenAI keys.
3. **Enable Quota & StoreKit Sync**:
   - Set up the App Store Server Notification webhook endpoint in Elephas (`POST /v1/webhooks/appstore`) to synchronize entitlements automatically.
4. **Set Up Automated Nightly Backups**:
   - Create the S3/Hetzner Storage Box backup cron job for PostgreSQL + pgvector before opening TestFlight to public users.
