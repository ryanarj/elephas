# Elephas Backend: Changes for the Privacy-First Model

## Goal
Bring the `elephas` Go backend in line with [TAILORED_LAUNCH_PLAN_NY.md](file:///Users/ryanarj/iosApps/theraPet/Documentation/TAILORED_LAUNCH_PLAN_NY.md): **no user accounts, no developer-run database of user behavior, guidance generated on the device, and StoreKit-native subscriptions.** This is the server-side companion to [privacy_first_migration_plan.md](file:///Users/ryanarj/iosApps/theraPet/Documentation/PRIVACY_FIRST_MIGRATION_PLAN.md).

## What elephas does today vs. the target

| Area | Today ([router.go](file:///Users/ryanarj/iosApps/elephas/internal/server/router.go)) | Under the launch plan | Verdict |
|---|---|---|---|
| Auth | `internal/auth` (OIDC/JWKS, HMAC, dev), auth middleware, `POST /v1/webhooks/auth` | No accounts | **Remove** |
| Owner/household | `/v1/users/me/{profile,household,emergency-contacts,caregivers,aggregate-stats}` | Not collected / local only | **Remove** |
| Pets | `/v1/pets` CRUD (incl. `photo_data BYTEA`) | Local SwiftData, no photo | **Remove** |
| Events | `/api/v1/{check-ins,incidents,training-sessions}` | Local only | **Remove** |
| Analytics | `/api/v1/pets/{id}/{metrics,analytics,clinical-report[/pdf]}` | Computed on the device | **Remove** |
| Lifetime | `/api/v1/pets/{id}/lifetime/*` | Computed on the device | **Remove** |
| AI coach | `/v1/conversations/*` SSE, `memories` + pgvector embeddings, `internal/llm` | Bundled decision trees | **Remove** |
| Subscriptions | `/v1/subscriptions/verify`, `/v1/users/me/entitlements`, App Store webhook, usage quotas, tier catalog | StoreKit 2 on the device | **Remove** (see Q2) |
| Feature flags | `GET /v1/config/features` | Not needed (flags are compiled into the app) | **Remove** |
| Ops | `/health`, `/metrics`, Postgres, Hetzner + Caddy, k8s, Grafana | Nothing to run | **Remove** |

**Data held that the plan specifically rules out:** `users.email`, `display_name`, `pet_profiles.photo_data`, clinic/emergency-hospital phone and address, caregiver `email`/`phone`, `messages` (free-text behavior conversations), and `memories.embedding`. All 23 tables are keyed to a `user_id`.

```mermaid
flowchart LR
    subgraph Today
        App1[theraPet] -->|JWT| E[elephas API]
        E --> PG[(Postgres + pgvector<br/>23 user-keyed tables)]
        E --> OAI[OpenAI]
        Apple1[App Store] -->|ASN webhook| E
    end
    subgraph Target
        App2[theraPet] --> SK[StoreKit 2 on the device]
        SK --> Apple2[App Store]
        App2 -.opens in browser.-> Static[Static legal/support pages]
    end
```

## User Review Required

> [!WARNING]
> **Recommendation: retire elephas completely (Option A).** Every endpoint either handles personal or behavior data or duplicates something StoreKit 2 already does on the device. A trimmed "privacy-safe" server would still be a server you have to secure, pay for, and disclose under SHIELD, with nothing gained in return.

> [!NOTE]
> **Confirmed 2026-10-25: elephas was never deployed and has no real or TestFlight users.** It has only run locally, with seed and dev data. So: **no sunset window, no 410 shim, and no production data deletion.** Phases B1–B3 shrink to a local cleanup.

## Open Questions

> [!IMPORTANT]
> 1. ~~Is elephas deployed?~~ **No.** Resolved.
> 2. **Server-side subscription features:** are you OK losing the admin "comp grant" (`POST /admin/users/{id}/comp`), founding-member grandfathering (migration 000007), and server-side refund/ASN processing? Without accounts these can't be tied to a person anyway. Promo/offer codes in App Store Connect are the replacement.
> 3. **Where should the Privacy Policy, Terms, and support page live?** Apple requires a public Privacy Policy URL. Options: GitHub Pages, Cloudflare Pages, Netlify, or a tiny elephas-lite (Option B). I recommend a static host.
> 4. **Repo fate:** archive `elephas` on GitHub (read-only, history kept) or delete it? I recommend archiving.

---

## Option A (recommended): Retire elephas

### Phase B1: Cut the app over (no backend changes)
- The theraPet plan's Phases 1–3 remove `APIClient`, auth, and `LLMService`. Since no shipped build ever used elephas, **there's no 410 shim and no sunset window.**

### Phase B2: Local cleanup (dev data only)
1. `dropdb elephas_db` (local Homebrew Postgres) and `docker compose down -v` (removes any compose volumes).
2. Delete any local `pg_dump` / backup files and `bin/elephas`.
3. Rotate or revoke any **real** keys used during development: `OPENAI_API_KEY`, Supabase project keys (delete the project if one was created), App Store Connect API key. `elephas/.env` is gitignored and **was never committed** (checked).
4. If you ever created a Hetzner server, Supabase project, or Grafana Cloud stack (even empty), delete it and cancel billing. Otherwise skip this.
5. Add a short note to `documentation/DECOMMISSION_RECORD.md`: "Never deployed; local dev data dropped on <date>."

### Phase B3: Infrastructure
- **Nothing to take down** (never deployed). `deploy/`, `k8s/`, and `docker-compose.prod.yml` stay in the archived history only.

### Phase B4: Archive the repo
#### [MODIFY] README.md
- Add a banner at the top: "**Retired 2026-xx-xx.** theraPet v2 runs fully on the device; see theraPet/Documentation/TAILORED_LAUNCH_PLAN_NY.md."
#### [NEW] documentation/DECOMMISSION_RECORD.md
#### [MODIFY] .github/workflows/ci.yml → disable or delete (stops CI from running against a dead service)
- Then archive the GitHub repo (read-only).

### Phase B5: Static legal and support pages (replaces any server need)
#### [NEW] `theraPet/Documentation/site/` (or a separate `therapet-site` repo)
- `privacy.html`, `terms.html`, `safety.html`, `support.html`. Plain HTML with **no analytics, no cookies, and no third-party fonts or scripts**.
- Support goes through a `mailto:` link only. The privacy policy discloses that sending an email shares your address with the developer, and how long it's kept.
- Deploy to GitHub Pages. Add those URLs in App Store Connect and in theraPet `LegalTerms.swift`.

---

## Option B (fallback): "elephas-lite"
Use this only if you want to keep a Go service for a concrete reason (for example a future Android build that needs Google Play RTDN handling).

| Keep | Remove |
|---|---|
| `cmd/api/main.go` (trimmed), `internal/logger` (**no IP/UA/user logging**), `/health`, static legal pages | `internal/{auth,repository,database,llm,subscription,metrics}`, all `migrations/`, Postgres from `docker-compose*`, pgvector, the auth middleware, rate limiting tied to a user |

- No database. Stateless. Logs stay off by default.
- About 95% of the 24k lines would be deleted. **This is still more to maintain than a static site**, which is why A is recommended.

---

## Verification Plan

### Automated
```bash
# theraPet: prove the app no longer knows the backend exists
cd ~/iosApps/theraPet && grep -rnE "THERAPET_API_BASE_URL|localhost:8080|/v1/|/api/v1/|elephas" theraPet/ ; echo "exit=$? (1 = clean)"

# elephas (only for the Option A sunset window, or Option B)
cd ~/iosApps/elephas && go build ./... && go test ./...
psql -l | grep elephas_db || echo "local DB dropped"
```

### Manual
1. Run the new theraPet build behind Proxyman/Charles. The **only** hosts contacted are Apple's (StoreKit). There's no traffic to elephas, OpenAI, or Supabase.
2. Any dev API keys (OpenAI, etc.) show as revoked in their dashboards.
4. The public privacy, terms, and support URLs load with no third-party requests (browser devtools Network tab).

## Order relative to the app plan
```mermaid
flowchart LR
    P1["App P1–P3: remove auth/API/LLM"] --> B1["B1 cutover / 410"] --> B2["B2 data deletion"] --> B3["B3 infra teardown"] --> B4["B4 archive"]
    P5["App P5: legal docs"] --> B5["B5 static pages"]
```
