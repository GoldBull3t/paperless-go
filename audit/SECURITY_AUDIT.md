# Security Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Target Repository:** `paperless-go` (`c:\Users\Bernas\Downloads\paperless-go-main`)  
**Head Commit:** `8382be9` (`Atualizar README.md com documentacao profissional e precisa`)  
**Overall Security Posture:** **NOT READY FOR PRODUCTION WITH HIGHLY CONFIDENTIAL DOCUMENTS**

> **Stack Discrepancy Notice:** The audit brief references a customized Python/Django/Celery/Redis/PostgreSQL fork of Paperless-ngx. Repository inspection confirmed that this codebase is **`paperless-go`**, a **single-binary Go 1.26 rewrite** using **SQLite WAL + FTS5**, in-process **Goroutine task queue**, pure-Go crypto/vault (`Argon2id + HKDF + AES-256-GCM`), and static serving of the official **Paperless-ngx Angular v3.3.2 SPA**. Accordingly, Python-specific checks (Bandit, `pip-audit`, Django ORM, Celery, Redis, PostgreSQL) are **N/A** and were mapped to their Go/SQLite equivalents (`go vet`, `go test`, Go stdlib/chi/sqlite/crypto audit).

---

## 1. Executive Summary

`paperless-go` demonstrates thoughtful security engineering foundations: Argon2id + HKDF envelope encryption for the Vault, parameterized SQL queries throughout, bcrypt password hashing, per-device SHA-256-hashed sessions, CSRF middleware for cookie auth, attachment validation in the email/webhook path, `VACUUM INTO` online backups, `ShredFile` overwrite helpers, and non-root Alpine container execution.

However, the audit identified **multiple confirmed CRITICAL and HIGH vulnerabilities** that break document confidentiality, multi-user isolation, vault protection, authentication safety, and brute-force defenses:

| Severity | Confirmed | Potential | Total |
| :--- | :---: | :---: | :---: |
| **CRITICAL** | 2 | 0 | 2 |
| **HIGH** | 12 | 2 | 14 |
| **MEDIUM** | 11 | 2 | 13 |
| **LOW** | 5 | 1 | 6 |
| **INFO** | 2 | 0 | 2 |
| **Total** | **32** | **5** | **37** |

### Top Blockers
1. **OIDC Account Takeover (SEC-001, CRITICAL):** `OIDCCallback` links external identities by unverified `email` OR `username`, overwriting `oidc_sub` on existing accounts including superusers, and ignores `OIDCAutoCreate`.
2. **Global Search & Autocomplete Leak Locked Vault Documents (SEC-002, CRITICAL):** `/api/search/` and `/api/search/autocomplete/` do not filter `is_vault = 0` when the vault is locked, leaking titles, content snippets, and highlights.
3. **Systematic Cross-User Vault Isolation Bypass (SEC-003, HIGH):** 19 call sites in `handler_documents.go`, `handler_documents_bulk.go`, and `handler_documents_pdf.go` call global `h.vm.IsUnlocked()` instead of `h.vm.IsUnlockedForUser(user.ID)`. Additionally, `Setup()`, `Recover()`, and `RotateVaultKey()` leave `unlockedUserID = 0`, opening the vault to all users.
4. **Vault Rate-Limit Bypass via `r.RemoteAddr` Port (SEC-004, HIGH):** `/api/vault/unlock/` and `/api/vault/recover/` key the rate limiter on `r.RemoteAddr` (including ephemeral TCP port), allowing unlimited brute-force attempts.
5. **Broken Vault Recovery Key After VMEK Rotation (SEC-005, HIGH):** `RotateVaultKey()` never re-wraps `recovery_wrapped_key_hex` with the new VMEK and ignores encryption errors before shredding the temp file.
6. **IDOR / BOLA on Mail Rules, Mail Accounts, Processed Mail & User Directory (SEC-006, HIGH):** Non-superusers can read, update, and delete other users' mail rules and read mail accounts/logs and the full user directory.
7. **Stored / Inline XSS via Upload & Public Share Links (SEC-007, HIGH):** `PostDocument` skips `ValidateAttachment`; `Preview` and `PublicAccess` serve arbitrary MIME types inline while CSP allows `'unsafe-inline' 'unsafe-eval'`.
8. **CORS Prefix Bypass (SEC-008, HIGH):** Default `AllowOriginFunc` checks `strings.HasPrefix(origin, "http://localhost")`, matching `http://localhost.evil.com` with `AllowCredentials: true`.

---

## 2. Scope & Methodology

- **Static & Manual Source Review:** `cmd/server/`, `internal/api/`, `internal/auth/`, `internal/vault/`, `internal/crypto/`, `internal/consumer/`, `internal/scanner/`, `internal/workflow/`, `internal/database/`, `internal/queue/`, `internal/backup/`, `internal/oidc/`, `internal/mail/`, `Dockerfile`, `docker-compose.yml`, `.github/workflows/docker.yml`.
- **Automated Baseline Executed:**
  - `go vet ./...` → **Exit 0 (0 issues)**.
  - `go test -count=1 ./...` → **All 21 test packages passed (19s)**.
  - `go test -race ./...` → Unavailable on host (`CGO_ENABLED=0` / no C compiler).
- **Tools Not Installed on Audit Host:** `govulncheck`, `gosec`, `gitleaks`, `semgrep`, `trivy`, `docker`. Recommended for CI execution in [SECURITY_TEST_PLAN.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/SECURITY_TEST_PLAN.md).

---

## 3. Domain-by-Domain Assessment

### 3.1 Authentication & Session Management
- **Strengths:** Bcrypt hashing, dummy bcrypt compare against user enumeration on login, SHA-256 hashed session tokens in `user_sessions`, TOTP 2FA with server-side short-lived `mfaChallenges` map, random initial admin password generation on first boot, `createsuperuser` refuses silent overwrite without `--force-reset`.
- **Weaknesses:**
  - OIDC account linking via unverified `email`/`username` (**SEC-001**).
  - No session expiration enforcement in `AuthenticateRequest` (`expires_at` column exists in `user_sessions` but is never checked) (**SEC-011**).
  - Permanent API tokens (`users.auth_token`) are inserted into `user_sessions` on use, blurring revocable sessions and permanent tokens (**SEC-012**).
  - `UpdateProfile` allows password/email changes without verifying the current password and without password length policy or revoking existing sessions (**SEC-013**).
  - `ActivateTotp` accepts an attacker-supplied `secret` if `GET /api/profile/totp/` was not called first; `DeactivateTotp` requires no password/TOTP confirmation (**SEC-014**).
  - `Logout` accepts `GET` requests (logout CSRF); `LoginPage` POST is CSRF-exempt (login CSRF) (**SEC-018**).
  - `mfaChallenges` map is never pruned (unbounded memory growth) (**SEC-021**).
  - `X-Forwarded-Proto` is trusted unconditionally when setting `Secure` cookie flags, and `internal/auth/sessions.go:getIP` unconditionally trusts `X-Forwarded-For`/`X-Real-IP` (**SEC-019**).
  - `GenerateToken()` returns a hardcoded static fallback string on `rand.Read` failure (**SEC-022**).

### 3.2 Authorization & Multi-User Isolation
- **Strengths:** Most document CRUD handlers call `checkDocumentAccess(r, id)` and `filterAllowedDocuments`.
- **Weaknesses:**
  - Cross-user vault bypass via global `IsUnlocked()` at 19 call sites (**SEC-003**).
  - `handler_mail.go`: `GetAccount`, `GetRule`, `UpdateRule`, `DeleteRule`, and `ListProcessedMail` lack ownership checks; `CreateAccount`/`CreateRule` trust client-supplied `owner` (**SEC-006**).
  - `handler_users.go`: `List`, `Get`, `ListGroups`, and `GetGroup` lack `requireSuperuser` (**SEC-015**).
  - `handler_documents_bulk.go`: `BulkEdit` `set_permissions` lets non-superusers reassign `owner_id` to arbitrary users or `NULL` (**SEC-010**).
  - `handler_documents.go`: `CheckDuplicate` (pHash branch) and `GetDuplicates` omit `owner_id` and `is_vault` filters (**SEC-016**).
  - `handler_vault.go`: Any authenticated non-superuser can call `POST /api/vault/lock/` and lock the vault for everyone (**SEC-024**).
  - `handler_websocket.go`: During `PENDING`/`STARTED` before a document exists, `ownerID` is `nil`, so task filenames/IDs broadcast to all connected users (**SEC-025**).

### 3.3 API Security, CORS, CSRF & Web Security
- **CORS prefix bypass** in `internal/api/router.go:53` (**SEC-008**).
- **CSP weakness:** `script-src 'self' 'unsafe-inline' 'unsafe-eval'` (**SEC-017**).
- **CSRF middleware logic flaw:** Non-empty invalid `Authorization` header bypasses CSRF check while `AuthMiddleware` falls through to `sessionid` cookie (**SEC-020**). Non-constant-time comparison on `csrftoken`.
- **Unauthenticated `/metrics` endpoint** leaks document counts, vault counts, runtime/OS/memory metadata (**SEC-023**).
- **DOM XSS in `/scan` page** via `innerHTML` interpolation of `t.result` and `err.message` (**SEC-009**).

### 3.4 Document Processing & File Security
- **Upload validation gap:** `PostDocument` accepts any file extension/MIME type without calling `consumer.ValidateAttachment` (**SEC-007**).
- **Zip bomb / zlib decompression bomb:** `consumer/office.go:extractXMLText` and `consumer/parser.go:decompressStream` use unbounded `io.ReadAll` (**SEC-026**).
- **ZIP Slip on BulkDownload:** `zw.Create(entryName)` uses `origName` and formatted storage path without rejecting `../` (**SEC-027**).
- **Unbounded in-memory reads:** `PostDocumentWebhook` (`io.ReadAll`), `EmailDocuments` (`io.ReadAll`), `Metadata` (`os.ReadFile`), `OpenVaultDecryptedStream` (`os.ReadFile`) (**SEC-028**).

### 3.5 SSRF & External Integrations
- **Incomplete SSRF blocklists** in `internal/scanner/escl.go` and `internal/workflow/engine.go` only block 3 exact hostnames (`169.254.169.254`, `metadata.google.internal`, `100.100.100.200`); bypassable via DNS resolution, IPv4-mapped IPv6, decimal/hex IPs, or private RFC1918/loopback ranges (**SEC-029**).
- **Workflow Webhook exfiltrates vault document content** without checking `is_vault` (**SEC-030**).
- **SMTP STARTTLS silent downgrade** in `internal/mail/smtp.go` when `UseTLS` is true on non-465 ports and server omits `STARTTLS` (**SEC-031**).

### 3.6 Data Protection, Cryptography & Infrastructure
- **Encryption key derivation:** `crypto.DeriveKey` uses bare SHA-256 without salt/HKDF; `DecryptString` silently passes through plaintext without `ENC:` prefix (**SEC-032**).
- **Overly permissive directories:** `dataDir` (`0755`) and `BackupDir` (`0755`) should be `0700` (**SEC-033**).
- **Incomplete backups:** Both automated snapshots (`backup/manager.go`) and `/api/system/backup/` omit required artifacts (`archive/`, `thumbnails/`, and automated backup omits all media files!) (**SEC-034** — also tracked in Backend Audit).
- **Docker & CI:** Non-root user (`appuser:1000`), minimal Alpine runtime, multi-stage static build (`CGO_ENABLED=0`) — **strong**. However, `docker-compose.yml` uses placeholder `PAPERLESS_SECRET_KEY=change-this-to-a-secure-random-key` (handled by `config.go` fallback), exposes port `8000:8000` without TLS/reverse proxy, and `.github/workflows/docker.yml` disables `provenance: false` and `sbom: false` and has no security scan step (`govulncheck`, `trivy`, `gitleaks`) (**SEC-035**).

---

## 4. Production Readiness Verdict

**FAIL — Do Not Deploy for Highly Confidential Multi-User Workloads** until all CRITICAL and HIGH findings in [VULNERABILITY_REGISTER.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/VULNERABILITY_REGISTER.md) are remediated and independently verified with automated regression tests.
