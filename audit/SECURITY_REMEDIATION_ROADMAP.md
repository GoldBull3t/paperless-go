# Security Remediation Roadmap — `paperless-go`

A prioritized, phased plan to resolve all confirmed vulnerabilities, backend reliability bugs, and hardening gaps without breaking existing Paperless-ngx API compatibility.

---

## Phase 1 — Immediate / Hotfix (Week 1)
*Goal: Eliminate active HIGH-severity authorization bypasses, SSRF, XSS, and silent data-loss bugs.*

1. **Fix Cross-User Vault Unlock Bypass (`SEC-001`)**
   - Add a helper `h.isVaultUnlockedForRequest(r)` calling `h.vm.IsUnlockedForUser(user.ID)`.
   - Replace all 19 `h.vm.IsUnlocked()` call sites across `handler_documents.go`, `handler_documents_bulk.go`, and `handler_documents_pdf.go`.
   - Pass caller `userID` into `VaultManager.SetupForUser()` and `RecoverForUser()`.
2. **Shred Vault Thumbnails & Fix Vault Key Management (`SEC-005`, `SEC-006`, `BE-002`)**
   - Shred `documents/thumbnails/{id}.png` in `VaultManager.ToggleDocument()` and avoid writing plaintext thumbnails for vaulted documents.
   - Refuse `Setup()` if vault is already enabled.
   - Always verify `oldPassword` in `ChangeMasterPassword()`.
   - Re-wrap `recovery_wrapped_key_hex` in `RotateVaultKey()` and propagate all file crypto/shred errors instead of ignoring them.
3. **Close IDOR/BOLA Gaps (`SEC-004`, `SEC-009`, `SEC-011`)**
   - Apply `canModifyMailRow()` / owner checks to `GetAccount`, `GetRule`, `UpdateRule`, `DeleteRule`, and filter `ListProcessedMail`.
   - Restrict `UsersHandler`, `CustomFieldsHandler`, and shared-object ownership changes in `BulkEditObjects` / `BulkEdit`.
   - Filter `CheckDuplicate` (`phash`) and `GetDuplicates` (exact checksum) by `owner_id` and Vault lock state.
4. **Stop Stored & DOM XSS (`SEC-007`, `SEC-013`, `BE-010`)**
   - Call `consumer.ValidateAttachment()` inside `PostDocument` and sanitize temp file extensions.
   - Force `Content-Disposition: attachment` in `Preview` / `PublicAccess` for non-PDF/non-raster MIME types.
   - Replace `innerHTML` with `textContent` in `ScanPage` and remove stray trailing JS lines.
5. **Fix OIDC Account Linking (`SEC-003`)**
   - Match existing accounts by `oidc_sub` only; allow email linking only when `EmailVerified == true` and never auto-link by `preferred_username`.
   - Do not overwrite non-empty `oidc_sub`.
6. **Fix Bulk Custom Field Delete Bug (`BE-001`)**
   - Fix `custom_field_id` → `field_id` in `internal/api/handler_bulk.go:169`.

---

## Phase 2 — High-Priority Hardening (Weeks 2–3)
*Goal: Harden network boundaries, session security, backups, and queue durability.*

1. **Centralized SSRF-Safe HTTP Client (`SEC-002`, `SEC-008`)**
   - Create `internal/netutil/ssrf.go` with a custom `net.Dialer` `Control` hook that blocks loopback, link-local, metadata, and configured disallowed CIDRs at connect time.
   - Reuse in `internal/scanner/escl.go` (including `Location` header validation) and `internal/workflow/engine.go`.
   - Require `requireSuperuser` on scanner registration/test/delete endpoints.
2. **Real `TrustedProxies` Enforcement (`SEC-010`)**
   - Parse `PAPERLESS_TRUSTED_PROXIES` CIDRs and only trust `X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Proto` from matching peer IPs.
   - Update `router.go`, `middleware.go`, `handler_auth.go`, and `auth/sessions.go`.
3. **Re-Authentication & Session Revocation (`SEC-012`)**
   - Require current password on `PATCH /api/profile/` password change; revoke other `user_sessions` and rotate `auth_token`.
   - Require password or TOTP confirmation on `DELETE /api/profile/totp/`.
   - Remove old token session rows when calling `GenerateAuthToken`.
4. **Metrics Protection & CORS Tightening (`SEC-014`, `SEC-015`)**
   - Gate `/metrics` behind `PAPERLESS_METRICS_TOKEN` (optional or default-enabled) or localhost-only bind.
   - Reject `CORS` wildcard `*` when `AllowCredentials: true`; restrict default CORS/WebSocket origins to exact same-origin.
5. **Queue Durability & Complete Backups (`BE-003`, `BE-004`)**
   - Migrate HTTP upload, webhook, scan, and reprocess handlers to `EnqueuePersistent()`.
   - Update `backup/manager.go` and `SystemBackup` to include `documents/originals/` and `documents/archive/` and document `data/.secret_key` backup requirements.

---

## Phase 3 — Architecture, Crypto & CI/CD Maturity (Weeks 4–6)
*Goal: Eliminate medium/low technical debt and automate security regression checks.*

1. **Crypto & MFA Polish (`SEC-016`, `SEC-017`)**
   - Replace `==`/`!=` with `subtle.ConstantTimeCompare` for CSRF, OIDC state, TOTP, and Vault verifier.
   - Implement TOTP replay tracking (`last_totp_step`).
   - Add PKCE + `nonce` verification in `internal/oidc/oidc.go`.
   - Remove static token fallback in `GenerateToken`; move Gemini API key to `x-goog-api-key` header; introduce `PPLX:VAULT:2` streaming AEAD with `docID` AAD.
2. **Database, Resource Leaks & Atomicity (`BE-005` – `BE-009`, `BE-011`, `BE-012`)**
   - Fix `defer resp.Body.Close()` inside loops in `internal/ai/provider.go`.
   - Wrap migrations in transactions; add missing `UNIQUE` constraints and indexes (`0010_constraints_and_indexes`).
   - Guard `os.Remove(dst)` in `crypto/atomic.go` to Windows only.
   - Fix `DeleteNote` document-ID binding and Vault lock check.
   - Cap scanner/webhook response reads with `io.LimitReader` and bound webhook goroutines.
   - Prune `mfaChallenges`/`pendingTOTP` periodically.
3. **CI/CD Supply-Chain Security (`SEC-019`)**
   - Pin `Dockerfile` base image and GitHub Actions by digest/SHA.
   - Enable `provenance: true` and `sbom: true`.
   - Add `gosec`, `govulncheck`, `go test -race`, and Trivy container scanning to `.github/workflows/docker.yml`.
4. **Defense-in-Depth (`SEC-018`)**
   - Increase Vault minimum password length to 12 chars.
   - Tighten CSP headers on server-rendered portals.
   - Block or explicitly opt-in external cloud AI calls for Vaulted documents.
