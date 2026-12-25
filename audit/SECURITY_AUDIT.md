# Security Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Target:** `c:\Users\Bernas\Downloads\paperless-go-main` (Commit `f6cd0a8`)  
**Auditor Role:** Senior Application Security Engineer & Backend Architect  
**Scope:** Independent, fresh security audit of the entire codebase (no source code modified during audit).

> [!IMPORTANT]
> **Critical Architectural Reality:** Despite the audit brief referencing a Python/Django Paperless-ngx fork, this repository is **`paperless-go`** — a ground-up **Go 1.26 / chi / SQLite (WAL + FTS5)** backend serving the compiled Angular Paperless-ngx frontend (`web/static/frontend/<37 locales>/`). Python/Django tools (`bandit`, `pip-audit`, `pytest`) do not apply; Go equivalents (`go vet`, `go test -race`, `gosec`, `govulncheck`, `gitleaks`, `trivy`) apply instead.

---

## 1. Executive Summary

Commit `f6cd0a8` remediated many serious issues from an earlier audit (including OIDC account takeover by email, vault search leaks, CORS prefix bypass, `/scan` DOM XSS, and `/metrics` exposure). **However, our independent re-audit identified multiple confirmed HIGH and MEDIUM vulnerabilities** — including two critical gaps where `audit/RE_AUDIT_REPORT.md` incorrectly marked issues as remediated:

1. **Confirmed HIGH — `SEC-NEW-01` (Vault Master Password Bypass While Unlocked):** `VaultManager.ChangeMasterPassword` (`internal/vault/vault.go:462-477`) **never verifies `oldPassword`** if the vault is currently unlocked. A hijacked/unattended superuser session can permanently take over the vault master password.
2. **Confirmed HIGH — `SEC-NEW-02` (Incomplete SSRF Protection in eSCL Scanner):** Despite a comment claiming to resolve hostnames, `scanner.CleanBaseURL` (`internal/scanner/escl.go:79-85`) only calls `net.ParseIP(hostLower)`. Hostnames like `http://localhost:8000` or DNS aliases to `169.254.169.254`, plus HTTP `302` redirects, bypass the guard completely. Compounded by **missing `requireSuperuser`** on all `/api/scanners` and `/api/scan` mutation/probe routes (`internal/api/handler_scan.go`).
3. **Confirmed HIGH — `SEC-NEW-03` (Vault/At-Rest Key Rotation Data-Loss Hazard):** `RotateVaultKeyWithRecovery` (`internal/vault/vault.go:633-702`) overwrites encrypted files in place with `newVMEK` **before** updating `vault_config`. Any mid-loop failure leaves earlier documents **permanently undecryptable** with `oldVMEK`.
4. **Confirmed HIGH — `SEC-NEW-04` (Bulk PDF Operations Bypass Vault Lock & Decryption):** `BulkEdit` `rotate`, `merge`, and `reprocess` (`internal/api/handler_documents_bulk.go:404-520`) do **not** call `hasLockedVaultDoc` or `withDecryptedPDFFile`. `DocumentsHandler.Merge` (`internal/api/handler_documents_pdf.go:220-231`) decrypts only `targetPath`, not `srcPath` (#2..N).
5. **Confirmed MEDIUM — `SEC-NEW-05` (Silent Plaintext Credential Fallback):** `MailHandler.CreateAccount` and `UpdateAccount` (`internal/api/handler_mail.go:188-206`, `292-320`) silently persist plaintext IMAP passwords and OAuth secrets/refresh tokens if `crypto.EncryptString` returns an error.
6. **Confirmed MEDIUM — `SEC-NEW-06` (Auth Cookie Leaks Permanent API Token):** `AuthMiddleware` (`internal/api/middleware.go:60-68`) sets the `sessionid` cookie to raw `*user.AuthToken` when a request authenticates via header without a cookie.
7. **Confirmed MEDIUM — `SEC-NEW-07` (`BulkEditObjects` Ownership Hijack & Missing Superuser Check):** `BulkEditObjects` (`internal/api/handler_bulk.go:54-62`, `154-160`) lets non-superusers reassign `owner_id IS NULL` shared tags/correspondents/document_types/storage_paths to arbitrary users, and lets non-superusers delete global `custom_fields` (which currently also crashes due to wrong column name `custom_field_id`).
8. **Confirmed MEDIUM — `SEC-NEW-08` (`X-Forwarded-Proto` / `X-Forwarded-For` Spoofing):** `handler_auth.go` lines `176, 355, 707, 1049, 1101` ignore `PAPERLESS_TRUSTED_PROXIES` for `Secure` cookies; `internal/auth/sessions.go:122-135` blindly trusts `X-Forwarded-For`/`X-Real-IP`; `router.go:34` uses `middleware.RealIP` unconditionally.

**Verdict:** **NOT YET READY for highly confidential production workloads.** Do not deploy for sensitive multi-user production until all HIGH findings above and the runtime verification gates (Linux `-race`, `govulncheck`, `gosec`, `trivy`, Playwright/axe-core, backup restore drill) are completed.

---

## 2. Verification Environment & Tooling

| Check / Tool | Status | Notes |
| :--- | :--- | :--- |
| `go version` | `go1.27.2 windows/amd64` | Repo `go.mod` targets `go 1.26.0` |
| `go vet ./...` | ✅ Exit 0 | Clean |
| `go test -count=1 ./...` | ✅ 21/21 packages pass | Executed directly in this audit (18s) |
| `go test -race ./...` | ⏭️ Not run locally | Windows environment lacks CGO GCC; runs in Linux CI (`.github/workflows/docker.yml`) |
| `gosec` / `govulncheck` / `gitleaks` / `trivy` | ❌ Not installed | Not present in local workspace or CI workflow yet |
| `bandit` / `pip-audit` / `pytest` | N/A | Go codebase, not Python/Django |

---

## 3. Domain-by-Domain Assessment

### 3.1 Authentication & Sessions
- **Strengths:** bcrypt hashing, dummy bcrypt comparison on unknown usernames (`handler_auth.go:114-116`), rate limiting (`5` failures / `5m`), server-side MFA challenge tokens (no password embedded in HTML), constant-time CSRF/TOTP/OIDC state comparison, per-login SHA-256-hashed `user_sessions` with 30-day TTL, OIDC matching strictly on immutable `oidc_sub`.
- **Weaknesses:**
  - `SEC-NEW-06`: `AuthMiddleware` copies permanent `user.AuthToken` into `sessionid` cookie.
  - `SEC-NEW-08`: Inconsistent `PAPERLESS_TRUSTED_PROXIES` enforcement across `handler_auth.go` and `internal/auth/sessions.go`.
  - `SEC-NEW-09`: `DeactivateTotp` (`handler_auth.go:903`) requires no password or TOTP re-verification; `ActivateTotp` (`handler_auth.go:840`) has no rate limit on code verification; `GenerateRecoveryCodes` (`internal/auth/totp.go:121`) stores plaintext recovery codes in DB and ignores `rand.Read` error.
  - `SEC-NEW-10`: `UsersHandler.Update` (`handler_users.go:346-378`) does not revoke `user_sessions` or rotate `auth_token` on password reset or `is_active = false`, and enforces no minimum password length on admin user create/update.
  - Logout (`router.go:478`) accepts `GET /accounts/logout/` (minor logout CSRF).

### 3.2 Authorization & Object-Level Access Control
- **Strengths:** `DocumentsHandler.List/Get/Update/Delete/Preview/Download/Thumb` enforce `owner_id` and `isVaultLockedFor(user)`. `ShareLinksHandler` checks document ownership. `UsersHandler` restricts non-superusers to viewing their own profile and blocks group listing/mutation. `ConfigHandler.Patch`, `WorkflowsHandler.Create/Update/Delete`, `SystemIntegrityCheck`, and `SystemBackup` require superuser.
- **Weaknesses:**
  - `SEC-NEW-01`: `VaultManager.ChangeMasterPassword` skips `oldPassword` check when unlocked.
  - `SEC-NEW-02`: `/api/scanners` and `/api/scan` lack `requireSuperuser`.
  - `SEC-NEW-04`: `BulkEdit` `rotate`/`merge`/`reprocess` bypass vault lock check.
  - `SEC-NEW-07`: `BulkEditObjects` allows non-superuser `set_permissions` on `owner_id IS NULL` records and lacks `requireSuperuser` on `custom_fields` deletion.
  - `SEC-NEW-11`: `SearchHandler.Search` (`internal/api/handler_search.go:53-70`) loads **all users'** `document_embeddings` into RAM without filtering `d.owner_id`.

### 3.3 API & Web Security
- **Strengths:** Security headers middleware (`nosniff`, `SAMEORIGIN`, `Referrer-Policy`, `Permissions-Policy`, `COOP`, `CORP`), CORS rejects wildcard with credentials and exact-matches loopback hostnames, CSRF double-submit token enforced for cookie-authenticated mutations.
- **Weaknesses:**
  - `SEC-NEW-12`: `DocumentsHandler.Thumb` (`internal/api/handler_documents.go:1932`) sends `Cache-Control: public, max-age=86400` on private document thumbnails (should be `private, max-age=86400`).
  - `SEC-NEW-13`: `Content-Security-Policy` (`internal/api/middleware.go:29`) permits `'unsafe-inline' 'unsafe-eval'` in `script-src`.
  - `SEC-NEW-14`: `SystemStatus` (`internal/api/handler_system.go:54`) runs `PRAGMA quick_check` on every request for **any** authenticated user (DoS vector).
  - `SEC-NEW-15`: `WebSocketHub.CheckOrigin` (`internal/api/handler_websocket.go:18-33`) ignores `PAPERLESS_CORS_ALLOWED_HOSTS` and `::1`; `BroadcastDocumentsDeleted` broadcasts globally to all users.

### 3.4 Document Processing & File Security
- **Strengths:** `PostDocumentWebhook` validates size (35 MB), extension allowlist, double extensions, and magic bytes (`consumer.ValidateAttachment`). `office.go`/`parser.go` have bounded decompression. Vault files use AES-256-GCM with Argon2id + HKDF domain separation. `data/` uses `0700`.
- **Weaknesses:**
  - `SEC-NEW-16`: `PostDocument` (`internal/api/handler_documents.go:1318-1350`) checks extension/double extension but **skips magic-byte verification** and allows up to 500 MB. `PostDocumentWebhook` reads the entire upload into RAM via `io.ReadAll(file)` (up to 50 MB per concurrent request).
  - `SEC-NEW-17`: `internal/crypto/encryption.go:29` (`DeriveKey`) uses single-round SHA-256 (weak if operator provides a low-entropy passphrase via `PAPERLESS_ENCRYPTION_KEY`); `OpenVaultDecryptedStream` (`encryption.go:467`) buffers entire vault files in RAM (`os.ReadFile`).
  - `SEC-NEW-18`: `router.go:509` and `handler_share_links.go:397` use `strings.HasPrefix(filepath.Clean(target), cleanBase)` without trailing path separator.
  - `SEC-NEW-19`: `router.go:488` exposes `/static/*` via `http.FileServer` (directory listing enabled).

### 3.5 Data Protection, Backups & Infrastructure
- **Strengths:** Multi-stage Alpine Dockerfile runs as non-root `appuser` (UID 1000). CI runs `go vet`, `go test -race`, and Buildx provenance + SBOM. Backups use SQLite `VACUUM INTO` and include `originals/`, `archive/`, and `thumbnails/` with `0700` dir / `0600` temp zip.
- **Weaknesses:**
  - `SEC-NEW-20`: Automated (`internal/backup/manager.go`) and manual (`handler_documents.go:2741`) backups are stored/streamed **unencrypted** (containing `users.totp_secret`, `users.auth_token`, `mail_accounts`, and plaintext media if `EncryptionAtRest=false`).
  - `SEC-NEW-21`: Untracked test artifacts `internal/api/data/.secret_key` and `internal/config/data/.secret_key` exist in the working tree.
  - `SEC-NEW-22`: `docker-compose.yml` lacks `read_only`, `cap_drop: [ALL]`, `no-new-privileges`, resource limits, and TLS reverse proxy; contains placeholder `PAPERLESS_SECRET_KEY`. CI lacks `govulncheck`, `gosec`, `gitleaks`, and `trivy`.
