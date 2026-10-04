# TheraPet & Elephas — Supabase Auth Integration Plan

> **Comprehensive Technical Blueprint for Production Authentication**  
> Adopting Supabase Auth as the managed Identity Provider (IdP) for `theraPet` (iOS) and `elephas` (Go backend), covering Sign in with Apple, Keychain session persistence, 0-hop JWKS verification, and webhook synchronization.

---

## 1. Executive Summary & Architecture

The `elephas` backend is structured as an **OAuth 2.0 / OIDC Resource Server**. It does not handle passwords, MFA, or social OAuth handshakes. Instead, it relies on cryptographically verified JWT Bearer tokens and Just-In-Time (JIT) user synchronization with its PostgreSQL `users` table.

**Supabase Auth** serves as the **Identity Provider (IdP)**:
- Handles native **Sign in with Apple**, Email/Password, magic links, and MFA.
- Mints RS256-signed JWT Access Tokens with standard OIDC claims.
- Manages refresh tokens and session revocation.
- Streams user lifecycle events (`user.deleted`, `user.updated`) to `elephas` via HTTP Webhooks.

```mermaid
flowchart TD
    subgraph iOSClient["theraPet (iOS Client)"]
        AppleBtn["Sign in with Apple (ASAuthorization)"]
        SPClient["SupabaseClient (supabase-swift)"]
        AuthMgr["AuthSessionManager (Keychain Storage)"]
        APIClient["APIClient.swift (Bearer <JWT>)"]
        AppleBtn --> SPClient
        SPClient --> AuthMgr
        AuthMgr --> APIClient
    end

    subgraph SupabaseCloud["Supabase Auth (Managed IdP)"]
        GoTrue["Supabase Auth Engine"]
        JWKS["JWKS Endpoint\n(/.well-known/jwks.json)"]
        Hooks["Database Webhooks\n(user.deleted -> elephas)"]
        GoTrue --> JWKS & Hooks
    end

    subgraph ElephasBackend["Elephas Service (:8080)"]
        Router["server/router.go"]
        AuthMid["middleware/AuthMiddleware"]
        JWKSVer["auth/OIDCVerifier (RS256, In-Memory JWKS Cache)"]
        JITCache["auth/IdentityCache (15m TTL)"]
        UserRepo["repository/UserRepository"]
        WebHookHdlr["handler/AuthWebhookHandler (POST /v1/webhooks/auth)"]
        Postgres[(PostgreSQL: users, pet_profiles)]
        
        Router --> AuthMid & WebHookHdlr
        AuthMid --> JWKSVer
        AuthMid --> JITCache
        JITCache -.->|"Cache Miss Only"| UserRepo
        WebHookHdlr --> UserRepo
        UserRepo --> Postgres
    end

    SPClient <-->|"1. Exchange Credentials / Token"| GoTrue
    JWKS -.->|"Cached Public Keys"| JWKSVer
    APIClient -->|"2. HTTP Request + Bearer <JWT>"| Router
    Hooks -.->|"3. Lifecycle Webhooks"| WebHookHdlr
```

---

## 2. Supabase Dashboard & Apple Developer Setup

### 2.1 Apple Developer Portal Configuration
1. Go to **Certificates, Identifiers & Profiles** in the Apple Developer account.
2. Under **Identifiers**, create or select the App ID (e.g. `com.therapet.app`) and ensure **Sign in with Apple** is enabled.
3. Create a **Services ID** (e.g. `com.therapet.app.auth`):
   - Configure Web Authentication redirect URI to: `https://<your-project-ref>.supabase.co/auth/v1/callback`.
4. Create a **Key** for Sign in with Apple:
   - Download the `.p8` private key file.
   - Note the **Key ID** and **Team ID**.

### 2.2 Supabase Dashboard Configuration
1. Navigate to **Authentication ➔ Providers ➔ Apple**.
2. Turn on **Enable Apple provider**.
3. Input:
   - **Services ID**: `com.therapet.app.auth`
   - **Team ID**: Your 10-character Apple Team ID
   - **Key ID**: The Key ID from Apple Developer portal
   - **Private Key**: Paste the contents of your `.p8` key
4. Save changes.

---

## 3. iOS Client Implementation (`theraPet`)

### 3.1 Dependency: `supabase-swift`
Add the official Swift Package Manager dependency:
- Repository: `https://github.com/supabase-community/supabase-swift.git`
- Version: `2.0.0` or later

### 3.2 `SupabaseAuthProvider.swift` (`theraPet/Services/Auth/`)
Implements the `AuthProvider` protocol:

```swift
import Foundation
import Supabase
import AuthenticationServices

final class SupabaseAuthProvider: AuthProvider {
    private let client: SupabaseClient

    init(supabaseURL: URL, supabaseKey: String) {
        self.client = SupabaseClient(supabaseURL: supabaseURL, supabaseKey: supabaseKey)
    }

    func signInWithApple(credential: ASAuthorizationAppleIDCredential) async throws -> AuthSession {
        guard let identityTokenData = credential.identityToken,
              let idToken = String(data: identityTokenData, encoding: .utf8) else {
            throw APIError.serverError(statusCode: 400, message: "Invalid Apple credentials")
        }

        let session = try await client.auth.signInWithIdToken(
            credentials: .init(provider: .apple, idToken: idToken)
        )

        return AuthSession(
            accessToken: session.accessToken,
            refreshToken: session.refreshToken,
            expiresAt: Date(timeIntervalSince1970: session.expiresAt),
            user: AuthUser(
                id: session.user.id.uuidString,
                email: session.user.email ?? "",
                displayName: session.user.userMetadata["full_name"]?.stringValue ?? "Pet Parent",
                authProvider: "apple",
                emailVerified: true
            )
        )
    }

    func signInWithEmail(email: String, password: String) async throws -> AuthSession {
        let session = try await client.auth.signIn(email: email, password: password)
        return AuthSession(
            accessToken: session.accessToken,
            refreshToken: session.refreshToken,
            expiresAt: Date(timeIntervalSince1970: session.expiresAt),
            user: AuthUser(
                id: session.user.id.uuidString,
                email: session.user.email ?? email,
                displayName: session.user.userMetadata["full_name"]?.stringValue ?? "Pet Parent",
                authProvider: "email",
                emailVerified: session.user.confirmedAt != nil
            )
        )
    }

    func signUpWithEmail(email: String, password: String, name: String) async throws -> AuthSession {
        let response = try await client.auth.signUp(
            email: email,
            password: password,
            data: ["full_name": .string(name)]
        )
        guard let session = response.session else {
            throw APIError.serverError(statusCode: 200, message: "Confirmation email sent. Please verify before signing in.")
        }
        return AuthSession(
            accessToken: session.accessToken,
            refreshToken: session.refreshToken,
            expiresAt: Date(timeIntervalSince1970: session.expiresAt),
            user: AuthUser(
                id: session.user.id.uuidString,
                email: email,
                displayName: name,
                authProvider: "email"
            )
        )
    }

    func refreshSession(refreshToken: String) async throws -> AuthSession {
        let session = try await client.auth.refreshSession()
        return AuthSession(
            accessToken: session.accessToken,
            refreshToken: session.refreshToken,
            expiresAt: Date(timeIntervalSince1970: session.expiresAt),
            user: AuthUser(
                id: session.user.id.uuidString,
                email: session.user.email ?? "",
                displayName: session.user.userMetadata["full_name"]?.stringValue ?? "Pet Parent",
                authProvider: "supabase"
            )
        )
    }

    func signOut() async throws {
        try await client.auth.signOut()
    }
}
```

### 3.3 Dynamic Token Injection in `APIClient.swift`
Update `APIClient.makeRequest(path:method:body:)`:
```swift
if let token = try? await AuthSessionManager.shared.getValidAccessToken() {
    request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
}
```

---

## 4. Backend Configuration (`elephas`)

`elephas` is already equipped with `OIDCVerifier`, `IdentityCache`, and `AuthWebhookHandler`. Simply configure runtime environment variables:

```bash
# Auth Mode & Endpoints
AUTH_MODE=oidc
AUTH_ISSUER=https://<your-project-ref>.supabase.co/auth/v1
AUTH_AUDIENCE=authenticated
AUTH_JWKS_URL=https://<your-project-ref>.supabase.co/auth/v1/.well-known/jwks.json

# Webhook Signing Secret (from Supabase Database Webhook settings)
AUTH_WEBHOOK_SECRET=whsec_your_supabase_webhook_secret

# Disable development bypass
AUTH_DEV_MODE=false
```

### Supabase Database Webhook Setup
In the Supabase Dashboard:
1. Navigate to **Database ➔ Webhooks ➔ Create Webhook**.
2. **Table**: `auth.users`
3. **Events**: `DELETE`, `UPDATE`
4. **Method**: `POST`
5. **URL**: `https://api.therapet.app/v1/webhooks/auth`
6. **HTTP Headers**: Add `X-Webhook-Signature` with secret.

---

## 5. Verification & Acceptance Checklist

- [ ] `supabase-swift` builds cleanly with zero Xcode warnings.
- [ ] Sign in with Apple modal launches and returns valid `ASAuthorizationAppleIDCredential`.
- [ ] Supabase exchanges token and caches session securely in `KeychainManager`.
- [ ] Outgoing calls to `elephas` carry `Authorization: Bearer <supabase_jwt>`.
- [ ] `elephas` verifies RS256 signature locally with cached JWKS public keys (< 0.1ms).
- [ ] JIT sync automatically provisions user in PostgreSQL `users` table on first API request.
- [ ] Deleting a user in Supabase dashboard invokes webhook and cascades cleanup in PostgreSQL.
