# Security Audit Report — `paperless-go`

**Repository:** `C:\Users\Bernas\.gemini\antigravity\scratch\paperless-go`  
**Audit Date:** 2026-12-25  
**Auditor Role:** Senior Security Engineer & Backend Architect  
**Scope:** Full static review of Go backend, authentication/OIDC, authorization/IDOR, cryptographic vault, document ingestion/processing, SSRF/webhooks/AI, database, backup, Docker & CI/CD configuration.  
**Constraints Observed:** Zero source code modifications; zero real secrets exposed; every finding verified directly against file paths and line numbers.

---

## 1. Executive Summary

> [!IMPORTANT]
> **Critical Stack Mismatch Documented:**  
> The audit request referenced a "customized Paperless-ngx fork (Django / Python / Redis / Celery / PostgreSQL)". Direct inspection confirms this repository is **`paperless-go`**, a **Go 1.26** single-binary reimplementation of Paperless-ngx using:
> - **HTTP Router:** `github.com/go-chi/chi/v5` + `github.com/go-chi/cors`
> - **Database:** SQLite (`modernc.org/sqlite` v1.60.1) in WAL mode + FTS5
> - **Realtime:** `github.com/gorilla/websocket` v1.5.3
> - **PDF / OCR / Barcodes:** `github.com/pdfcpu/pdfcpu` v0.9.1, `tesseract-ocr`, `poppler-utils` (`pdftotext`, `pdftoppm`, `pdfinfo`), `github.com/makiuchi-d/gozxing`
> - **Frontend:** Prebuilt static Angular v3.3.2 assets (`web/static/frontend/`) + server-rendered HTML portals (`/accounts/login/`, `/scan`, `/vault`, `/share/{slug}`)
> - **Background Queue:** In-process Go channel worker pool backed by SQLite `tasks` table (no Redis/Celery)
> - **Crypto:** `golang.org/x/crypto` (bcrypt, Argon2id, HKDF) + stdlib `crypto/aes` / `crypto/cipher` (AES-256-GCM)
>
> All security checks and CI tool mappings have been adapted from Python/Django equivalents (`Bandit`, `pip-audit`, `pytest`, `django-axes`) to Go equivalents (`gosec`, `govulncheck`, `go vet`, `go test -race`, `trivy`).

### Overall Risk Posture: **HIGH**

While `paperless-go` demonstrates solid security engineering in several areas—parameterized SQL queries, Argon2id + HKDF envelope encryption for the Vault, bcrypt password hashing with dummy-hash enumeration protection, path-sanitized storage path templates, constant-time webhook token validation, and non-root Docker execution—multiple **HIGH** severity vulnerabilities remain, primarily around **multi-user authorization isolation**, **cross-user Vault session scoping**, **SSRF**, **OIDC account linking**, **unvalidated Web UI uploads leading to Stored XSS**, and **Vault key management edge cases**.

### Finding Summary Matrix

| Severity | Confirmed Vulnerabilities | Potential Vulnerabilities | Security Improvements | False Positives / Mitigated |
| :--- | :---: | :---: | :---: | :---: |
| **CRITICAL** | 0 | 0 | 0 | 0 |
| **HIGH** | 7 | 0 | 0 | 0 |
| **MEDIUM** | 7 | 1 | 0 | 0 |
| **LOW** | 2 | 0 | 2 | 0 |
| **INFO** | 0 | 0 | 0 | 3 |
| **Total** | **16** | **1** | **2** | **3** |

---

## 2. Threat Model & Trust Boundaries

1. **Unauthenticated External Attacker** → Targets `/accounts/login/`, `/api/token/`, `/api/auth/oidc/*`, `/api/ingest/webhook/`, `/share/{slug}`, and unauthenticated `/metrics`.
2. **Authenticated Standard (Non-Superuser) User** → Attempts horizontal/vertical privilege escalation (IDOR/BOLA on documents, mail rules, users, custom fields, shared objects, Vault unlock state, SSRF via scanner endpoints, Stored XSS via uploaded files).
3. **Malicious Document / External File** → Uploaded via Web UI, consume directory, email attachment, or webhook; targets PDF/OCR subprocesses, preview rendering, and storage paths.
4. **Network / Proxy Boundary** → Reverse proxy forwarding headers (`X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Proto`) vs `PAPERLESS_TRUSTED_PROXIES`.
5. **Host / Disk Compromise (At Rest)** → Protects Vault-encrypted documents, thumbnails, `data/.secret_key`, and SQLite backups.

---

## 3. Detailed Security Findings

### `SEC-001` — Cross-User Vault Unlock Bypass Across 19 Document Endpoints
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_documents.go`: lines `104`, `354`, `467`, `614`, `648`, `820`, `937`, `1003`, `1100`, `1736`, `1782`, `1852`, `1937`, `2016`, `2162`, `2191`, `2616`
  - `internal/api/handler_documents_bulk.go`: line `44`
  - `internal/api/handler_documents_pdf.go`: line `17`
  - `internal/vault/vault.go`: lines `265`, `353-360`, `568`
- **Technical Explanation:** `VaultHandler.Status` and `VaultHandler.ToggleDocumentVault` (`internal/api/handler_vault.go:126,267`) properly call `h.vm.IsUnlockedForUser(user.ID)`. However, all 19 Vault guards in `handler_documents.go`, `handler_documents_bulk.go`, and `handler_documents_pdf.go` call the **global** `h.vm.IsUnlocked()` instead. Additionally, `VaultManager.Setup()` (`vault.go:265`) and `VaultManager.Recover()` (`vault.go:568`) set `v.isUnlocked = true` without setting `v.unlockedUserID`, leaving `v.unlockedUserID == 0` so `IsUnlockedForUser()` returns `true` for every authenticated user.
- **Reproduction Scenario:**
  1. Superuser unlocks the vault via `POST /api/vault/unlock/`.
  2. While the vault remains unlocked (default 15–30 min window), a non-superuser calls `GET /api/documents/{shared_vault_doc_id}/download/`, `GET /api/documents/{id}/preview/`, `POST /api/documents/chat/`, or `DELETE /api/documents/{id}/`.
  3. The check `h.vm.IsUnlocked()` returns `true` and serves decrypted Vault content.
- **Impact:** Complete bypass of per-user Vault unlock isolation during another user's active Vault window.
- **Remediation:** Replace every `h.vm.IsUnlocked()` check in API handlers with a helper `h.isVaultUnlockedForRequest(r)` calling `h.vm.IsUnlockedForUser(user.ID)`. Pass `user.ID` into `SetupForUser` and `RecoverForUser` (or refuse `unlockedUserID == 0` in HTTP handlers).
- **Regression Tests:** Test that User B receives HTTP `423 Locked` on `List` (search), `Get`, `Download`, `Preview`, `Thumb`, `Metadata`, `History`, `Suggestions`, `AISuggestions`, `GetNotes`, `CreateNote`, `Delete`, `Chat`, and `BulkDownload` while User A has the vault unlocked.

---

### `SEC-002` — Server-Side Request Forgery (SSRF) in eSCL Network Scanner
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/scanner/escl.go`: lines `86-88` (`CleanBaseURL`), `145` (`QueryCapabilities`), `389-401` (`PerformScan` `Location` header)
  - `internal/api/handler_scan.go`: lines `36-50` (`GetScanners`), `100-163` (`AddScanner`), `202-218` (`TestScanner`), `220-260` (`TriggerScan`)
- **Technical Explanation:** `CleanBaseURL()` only blocks three hardcoded hostnames (`169.254.169.254`, `metadata.google.internal`, `100.100.100.200`). It allows:
  - Loopback addresses (`127.0.0.1`, `::1`, `localhost`)
  - Alternate IP encodings (decimal `http://2852039166/`, hex `http://0xa9fea9fe/`, IPv6-mapped `::ffff:169.254.169.254`)
  - HTTP redirects (`http.Client` follows 301/302 redirects to metadata endpoints)
  - DNS rebinding
  - Arbitrary internal RFC1918 hosts and ports  
  Furthermore, `PerformScan()` (`escl.go:389-401`) follows the server-returned `Location` header for `NextDocument` without re-validating the target host, and none of the scanner management endpoints enforce `requireSuperuser`.
- **Reproduction Scenario:** An authenticated non-superuser sends `POST /api/scanners/test/` with `{"scanner_url": "http://127.0.0.1:8000/metrics"}` or `{"scanner_url": "http://0xa9fea9fe/latest/meta-data/"}`.
- **Impact:** Internal port scanning, cloud metadata credential access, and internal HTTP service probing by any authenticated user.
- **Remediation:** Gate scanner management (`AddScanner`, `DeleteScanner`, `TestScanner`) with `requireSuperuser`. Implement a hardened `net.Dialer` `Control` function that resolves DNS and blocks loopback, link-local (`169.254.0.0/16`, `fe80::/10`), multicast, and metadata CIDRs on the actual dialed IP (preventing DNS rebinding and alternate IP tricks). Disable redirects or re-validate redirect targets and `Location` headers in `PerformScan`. Cap response body sizes with `io.LimitReader`.
- **Regression Tests:** Verify requests targeting `127.0.0.1`, `::1`, `169.254.169.254`, `0xa9fea9fe`, `http://localhost:8000/metrics`, and a 302 redirect to `169.254.169.254` are rejected.

---

### `SEC-003` — Unverified OIDC Account Linking & Missing PKCE / Nonce / ID Token Verification
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_auth.go`: lines `1089-1096`, `1118` (`OIDCCallback`)
  - `internal/oidc/oidc.go`: lines `126-225` (`GetAuthURL`, `ExchangeCode`, `GetUserInfo`)
- **Technical Explanation:** In `OIDCCallback`, existing accounts are matched with:
  ```sql
  SELECT id, auth_token, is_active FROM users
  WHERE oidc_sub = ? OR (email != '' AND email = ?) OR username = ?
  ```
  1. `userInfo.EmailVerified` is parsed in `UserInfo` (`oidc.go:40`) but **never checked** before linking.
  2. Matching by `preferred_username` allows linking to an existing local admin account (e.g., `admin`) if the IdP allows user-chosen usernames.
  3. Line `1118` unconditionally overwrites `users.oidc_sub = ?` on match.
  4. The OIDC flow does not implement PKCE (`code_challenge` / `code_verifier`), does not send/validate `nonce`, and does not verify the `id_token` JWT signature/claims.
- **Reproduction Scenario:** If OIDC is enabled against a multi-tenant or self-registration IdP, an attacker registers an account with `preferred_username: "admin"` or an unverified email matching the local admin email and logs in via `/api/auth/oidc/login`, taking over the local admin account.
- **Impact:** Account takeover (potentially superuser) in misconfigured or self-service OIDC deployments.
- **Remediation:** Match exclusively by `oidc_sub` for already-linked accounts; only link by `email` when `userInfo.EmailVerified == true` (and ideally via explicit user action). Never auto-link by `preferred_username` alone, and never overwrite an existing non-empty `oidc_sub`. Add PKCE (`S256`) and verify `nonce` / `id_token`.
- **Regression Tests:** Unit test `OIDCCallback` ensuring an unverified email or matching `preferred_username` cannot log into or overwrite `oidc_sub` of an existing local user.

---

### `SEC-004` — IDOR / BOLA on Mail Accounts, Mail Rules, and Processed Mail
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_mail.go`: lines `93-124` (`GetAccount`), `478-524` (`GetRule`), `631-764` (`UpdateRule`), `766-775` (`DeleteRule`), `777-816` (`ListProcessedMail`)
- **Technical Explanation:** While `UpdateAccount` and `DeleteAccount` use `canModifyMailRow()` to check ownership (`handler_mail.go:228-238`), the following endpoints omit ownership checks completely:
  - `GET /api/mail_accounts/{id}/` (`GetAccount`)
  - `GET /api/mail_rules/{id}/` (`GetRule`)
  - `PUT/PATCH /api/mail_rules/{id}/` (`UpdateRule`)
  - `DELETE /api/mail_rules/{id}/` (`DeleteRule`)
  - `GET /api/processed_mail/` (`ListProcessedMail`)
- **Reproduction Scenario:** Authenticated non-superuser B calls `GET /api/mail_accounts/1/`, `GET /api/mail_rules/1/`, `PATCH /api/mail_rules/1/`, or `DELETE /api/mail_rules/1/` targeting admin-owned resources.
- **Impact:** Unauthorized disclosure of mail server configurations, email subjects/errors, and unauthorized modification/deletion of mail ingestion rules.
- **Remediation:** Enforce ownership checks (`isSuperuser || ownerID == user.ID`) on `GetAccount`, `GetRule`, `UpdateRule`, `DeleteRule`, and filter `ListProcessedMail` by `owner_id` (or require superuser).
- **Regression Tests:** Add tests to `audit_fixes_test.go` verifying non-superuser receives `403 Forbidden` on another user's mail account/rule IDs and cannot see other users' `processed_mail` rows.

---

### `SEC-005` — Vault `Setup`, `ChangeMasterPassword`, and `RotateVaultKey` Authorization & Recovery Flaws
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/vault/vault.go`: lines `195-270` (`Setup`), `449-495` (`ChangeMasterPassword`), `577-695` (`RotateVaultKey`)
- **Technical Explanation:**
  1. `Setup()` executes `INSERT INTO vault_config ... ON CONFLICT(id) DO UPDATE`, allowing a superuser session to silently overwrite an existing vault configuration and generate a new VMEK without verifying the old master password—permanently orphaning existing vaulted files.
  2. `ChangeMasterPassword()` (`vault.go:454-466`) calls `v.GetActiveVMEK()` first; if the vault is already unlocked, **`oldPassword` is never verified**.
  3. `RotateVaultKey()` (`vault.go:577-695`) re-encrypts files with `newVMEK` and updates `wrapped_key_hex`, **but does NOT re-wrap `recovery_wrapped_key_hex`**. After key rotation, the Emergency Recovery Key still wraps the old `VMEK_v1`, silently breaking emergency recovery. It also ignores errors on file decryption/encryption/shredding (`_ = ...`).
- **Impact:** Silent lockout/data loss of vaulted documents, broken disaster recovery after VMEK rotation, and password change without verifying current master password when unlocked.
- **Remediation:**
  1. Reject `Setup()` if `vault_config` row `id=1` already has `is_enabled=1`.
  2. Always verify `oldPassword` in `ChangeMasterPassword()` even when unlocked.
  3. Re-wrap `recovery_wrapped_key_hex` with `newVMEK` (using the existing recovery salt/key or issuing a new recovery key) in `RotateVaultKey()`, and fail fast on any file crypto error without persisting partial state.
- **Regression Tests:** Test that calling `Setup()` twice returns an error, `ChangeMasterPassword()` rejects a wrong `oldPassword` even when unlocked, and `Recover()` succeeds after `RotateVaultKey()`.

---

### `SEC-006` — Vault Thumbnails Not Shredded on Disk (Doc vs Implementation Gap)
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/vault/vault.go`: lines `710-767` (`ToggleDocument`)
  - `docs/VAULT_SECURITY_MODEL.md`: line `82`
- **Technical Explanation:** `docs/VAULT_SECURITY_MODEL.md` explicitly states: *"Ao proteger um documento no vault, qualquer thumbnail previamente gerado na diretoria de cache de thumbnails é destruído com sobrescrita criptográfica (`crypto.ShredFile`), prevenindo fugas forenses de imagens reduzidas em disco."* However, `VaultManager.ToggleDocument()` only encrypts `documents/originals/{id}{ext}` and `documents/archive/{id}.pdf`; it never shreds or deletes `documents/thumbnails/{id}.png`.
- **Impact:** Plaintext rendered thumbnail images of Vault-protected documents remain on disk and in thumbnail caches, exposing sensitive document contents (e.g., IDs, contracts, tax forms) to anyone with filesystem/backup access.
- **Remediation:** In `ToggleDocument()` when `newVault == 1`, call `crypto.ShredFile(filepath.Join(dir, "documents", "thumbnails", fmt.Sprintf("%07d.png", docID)))`. Also avoid generating/persisting plaintext thumbnails on disk in `Thumb()` (`handler_documents.go:1857-1865`) when `isVault == 1`.
- **Regression Tests:** Verify thumbnail file is deleted/shredded when a document is moved into the Vault, and that accessing `/thumb/` while unlocked does not leave a plaintext PNG in `documents/thumbnails/`.

---

### `SEC-007` — Stored XSS via Unvalidated Web UI Upload & Same-Origin Inline Preview
- **Severity:** HIGH
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_documents.go`: lines `1299-1326` (`PostDocument`), `1762-1763` (`Preview`)
- **Technical Explanation:** Unlike `PostDocumentWebhook`, which calls `consumer.ValidateAttachment()` (`handler_documents.go:1472`), the standard upload endpoint `PostDocument` accepts arbitrary file extensions and MIME types without allowlist or magic-byte checks, and passes `filepath.Ext(header.Filename)` straight into `os.CreateTemp`. When viewed via `GET /api/documents/{id}/preview/`, the server sends `Content-Type: <stored mime_type>` with `Content-Disposition: inline` on the same origin. An uploaded `.html` or `.svg` file executes JavaScript in the viewer's origin (and because `csrftoken` is `HttpOnly: false`, the script can immediately perform authenticated state-changing API calls).
- **Impact:** Same-origin Stored XSS leading to full session hijack / privilege escalation if an attacker's document is previewed by a superuser.
- **Remediation:** Enforce `consumer.ValidateAttachment` (or strict extension allowlist excluding `.html`, `.htm`, `.svg`, `.xml`, `.js`) on `PostDocument`. For `Preview` and public `ShareLinks.PublicAccess`, force `Content-Disposition: attachment` and/or sandbox headers for any MIME type other than `application/pdf` and safe raster images (`image/png`, `image/jpeg`, `image/webp`, `image/gif`).
- **Regression Tests:** Verify uploading `.html` or `.svg` via `POST /api/documents/post_document/` is rejected (`400`), and verify `Preview` forces `attachment` for non-PDF/non-raster MIME types.

---

### `SEC-008` — Workflow Webhook SSRF & Full Document Content Exfiltration
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/workflow/engine.go`: lines `473-507` (`ActionWebhook`)
- **Technical Explanation:** Workflow webhook validation uses the same 3-hostname blocklist (`169.254.169.254`, `metadata.google.internal`, `100.100.100.200`) as the eSCL scanner, leaving it bypassable via loopback, private RFC1918 IPs, alternate IP encodings, DNS rebinding, and HTTP redirects. It also marshals and POSTs the full `models.Document` struct (including decrypted `Content`).
- **Impact:** Internal SSRF from workflow execution and potential unintended disclosure of full document text.
- **Remediation:** Reuse the shared hardened dialer/SSRF validator from `SEC-002`, disable redirects (or re-validate), and limit webhook payloads to non-sensitive metadata unless explicitly opted in.
- **Regression Tests:** Verify workflow webhooks to `127.0.0.1`, `169.254.169.254`, and redirect chains to loopback/metadata are blocked.

---

### `SEC-009` — Broken Access Control on Users, Groups, Custom Fields, and Bulk Ownership APIs
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_users.go`: lines `199` (`List`), `244` (`Get`), `424` (`ListGroups`), `462` (`GetGroup`)
  - `internal/api/handler_custom_fields.go`: all endpoints (`Create`, `Update`, `Delete`)
  - `internal/api/handler_bulk.go`: lines `53-70` (`set_permissions`), `164-173` (`delete` `custom_fields`)
  - `internal/api/handler_documents_bulk.go`: line `346` (`BulkEdit` `set_permissions`)
- **Technical Explanation:**
  - Any authenticated non-superuser can enumerate all users (emails, superuser/staff flags, MFA status, groups, permissions) and groups.
  - `custom_fields` endpoints have no superuser or ownership checks.
  - In `BulkEditObjects` and `BulkEdit`, non-superusers can reassign `owner_id` of shared/global objects (`owner_id IS NULL`) to themselves or another user, locking other users out of shared resources.
- **Impact:** User/permission enumeration, unauthorized modification/deletion of global custom fields, and takeover of shared (`owner_id IS NULL`) objects.
- **Remediation:** Gate user/group listing (or restrict non-superusers to minimal username/ID projections if needed by Angular UI) and gate `custom_fields` mutations with `requireSuperuser`. Disallow non-superusers from changing `owner_id` on objects they do not exclusively own (`owner_id = user.ID`).
- **Regression Tests:** Verify non-superusers get `403` when deleting custom fields, listing full user details, or reassigning ownership of `owner_id IS NULL` objects.

---

### `SEC-010` — `TrustedProxies` Misconfiguration & Header Spoofing
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/router.go`: lines `34-36` (`middleware.RealIP`)
  - `internal/api/handler_auth.go`: lines `60-76` (`getClientIP`)
  - `internal/api/middleware.go`: line `36` (`X-Forwarded-Proto`)
  - `internal/auth/sessions.go`: lines `122-135` (`getIP`)
- **Technical Explanation:** `cfg.TrustedProxies` is only checked for non-emptiness (`!= ""`); the actual CIDR/IP list is never parsed or verified against `r.RemoteAddr`. Furthermore, `sessions.go:getIP()` and `middleware.go` (`isSecure`) trust `X-Forwarded-For`, `X-Real-IP`, and `X-Forwarded-Proto` unconditionally even when `TrustedProxies` is empty.
- **Impact:** Login/Vault rate-limit bypass via spoofed `X-Forwarded-For` headers when `PAPERLESS_TRUSTED_PROXIES` is set, and falsified session IPs in `user_sessions`.
- **Remediation:** Parse `PAPERLESS_TRUSTED_PROXIES` as a list of IPs/CIDRs and only honor forwarding headers when the immediate peer IP (`r.RemoteAddr`) falls inside a trusted proxy CIDR. Remove `chi/middleware.RealIP` in favor of this trusted-proxy middleware.
- **Regression Tests:** Verify spoofed `X-Forwarded-For` headers from untrusted peers are ignored for rate limiting and session recording.

---

### `SEC-011` — Cross-User Duplicate Check Information Disclosure
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_documents.go`: lines `1581` (`CheckDuplicate` `phash` branch), `1656` (`GetDuplicates` exact checksum query)
- **Technical Explanation:** Unlike `CheckDuplicate`'s checksum branch (`handler_documents.go:1618`), the `phash` branch (`line 1581`) and `GetDuplicates`'s checksum lookup (`line 1656`) do not filter by `(owner_id IS NULL OR owner_id = ?)` or exclude locked Vault documents.
- **Impact:** Any authenticated user can probe perceptual hashes or checksums to confirm existence and read `document_id`, `title`, `original_filename`, and `created` timestamp of another user's private or Vaulted document.
- **Remediation:** Add ownership filtering (`(owner_id IS NULL OR owner_id = ?)`) and `is_vault = 0` (when vault is locked for user) to both queries.
- **Regression Tests:** Verify User B cannot discover User A's documents via `/api/documents/check_duplicate/?phash=...` or `/api/documents/{id}/duplicates/`.

---

### `SEC-012` — Sensitive Account Actions Lack Re-Authentication & Session Revocation
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_auth.go`: lines `753-758` (`UpdateProfile`), `857-869` (`DeactivateTotp`), `871-881` (`GenerateAuthToken`)
- **Technical Explanation:**
  - `PATCH /api/profile/` allows changing the password without verifying the current password, and does not revoke existing `user_sessions` or rotate `users.auth_token`.
  - `DELETE /api/profile/totp/` disables MFA without requiring password or TOTP/recovery code confirmation.
  - `POST /api/profile/generate_auth_token/` rotates `users.auth_token` without deleting old token sessions from `user_sessions`.
- **Impact:** Brief access to an unlocked browser session allows persistent account takeover (password change + MFA removal) without knowing credentials, and password resets fail to kick out compromised sessions.
- **Remediation:** Require `current_password` for password change and `password`/`totp_code` for MFA deactivation. Revoke all other `user_sessions` on password change and delete old token session rows when regenerating `auth_token`.
- **Regression Tests:** Verify password change fails without valid `current_password` and invalidates other active sessions upon success; verify `DELETE /api/profile/totp/` requires re-authentication.

---

### `SEC-013` — DOM XSS in eSCL Scanner Web Portal
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/handler_scan.go`: lines `639-643`
- **Technical Explanation:** `ScanPage` builds error messages using `innerHTML`:
  ```javascript
  resultContainer.innerHTML = '<div class="alert alert-danger p-3">Scan failed: ' + (t ? (t.result || 'Unknown error') : 'Timeout') + '</div>';
  ```
  and similarly with `err.message`. If a scanner endpoint returns HTML/JS in an error body, it is executed in the user's browser session.
- **Impact:** DOM XSS in `/scan` portal when interacting with untrusted/compromised scanner responses.
- **Remediation:** Construct alert elements with `document.createElement` and assign text via `.textContent`.
- **Regression Tests:** Mock a scanner returning `<img src=x onerror=alert(1)>` and confirm it renders as inert text.

---

### `SEC-014` — Unauthenticated Prometheus `/metrics` Endpoint
- **Severity:** MEDIUM
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/router.go`: line `370`
  - `internal/api/handler_system.go`: lines `137-209`
- **Technical Explanation:** `/metrics` is mounted outside `RequireAuth` and exposes document counts, Vault document counts, pending tasks, processed mail count, Go version, OS/arch, goroutine count, and memory usage to unauthenticated callers.
- **Impact:** Information disclosure aiding reconnaissance (software version, activity level, Vault usage).
- **Remediation:** Protect `/metrics` with an optional bearer token env var (`PAPERLESS_METRICS_TOKEN`) or restrict binding to localhost/internal scrape interface.
- **Regression Tests:** Verify unauthenticated `GET /metrics` returns `401` when `PAPERLESS_METRICS_TOKEN` is configured.

---

### `SEC-015` — Permissive CORS & WebSocket Origin Policy with Credentials
- **Severity:** MEDIUM
- **Classification:** Potential vulnerability
- **Confidence:** Medium
- **Affected Files & Lines:**
  - `internal/api/router.go`: lines `60-85`
  - `internal/api/handler_websocket.go`: lines `20-35`
- **Technical Explanation:**
  - `router.go` configures `AllowCredentials: true`. If an operator sets `PAPERLESS_CORS_ALLOWED_HOSTS=*`, `AllowOriginFunc` returns `true` for every origin with credentials enabled.
  - When `PAPERLESS_CORS_ALLOWED_HOSTS` is unset, both CORS and WebSocket `CheckOrigin` allow any `http(s)://localhost:*` or `127.0.0.1:*` origin with credentials, enabling cross-port attacks from malicious local dev servers.
- **Impact:** Potential cross-origin credentialed requests if wildcard CORS is configured or in shared workstation environments.
- **Remediation:** Disallow `*` when `AllowCredentials: true`. Restrict default CORS/WebSocket origins strictly to exact same-origin (`u.Host == r.Host`).

---

### `SEC-016` — Non-Constant-Time Secret Comparisons & TOTP Replay Window
- **Severity:** LOW
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/middleware.go`: line `108` (CSRF token)
  - `internal/api/handler_auth.go`: line `1066` (OIDC state)
  - `internal/auth/totp.go`: lines `97-115` (TOTP verification)
  - `internal/vault/vault.go`: line `299` (vault verifier hash)
- **Technical Explanation:** Secret comparisons use standard Go `==`/`!=` instead of `subtle.ConstantTimeCompare`. `auth.VerifyCode` accepts codes across a ±30s (90s total) window without recording the last accepted time-step to prevent code replay.
- **Remediation:** Switch all secret/token/hash comparisons to `subtle.ConstantTimeCompare`. Store `last_totp_step` per user to reject replayed TOTP codes.

---

### `SEC-017` — Cryptographic & Rate-Limiter Hardening Gaps
- **Severity:** LOW
- **Classification:** Confirmed vulnerability
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/auth/auth.go`: line `231` (`GenerateToken` static fallback `"fallback-token-random-paperless-go"` on `rand.Read` failure)
  - `internal/crypto/encryption.go`: lines `30-32` (`DeriveKey` uses unsalted SHA-256), `401` (`EncryptVaultFile` uses AES-GCM without document-ID AAD)
  - `internal/ai/provider.go`: lines `389`, `439` (Gemini API key passed in URL query string `?key=%s`)
  - `internal/auth/rate_limiter.go`: lines `96-100` (`Allow()` mixes `window` and `blockTime`)
- **Remediation:** Panic/return error instead of static fallback in `GenerateToken`. Use HKDF with domain separation for `DeriveKey` and bind `docID` as AAD for new Vault envelope versions (`PPLX:VAULT:2`). Use `x-goog-api-key` header for Gemini API instead of query parameter. Track explicit `blockedUntil` timestamps in `RateLimiter`.

---

### `SEC-018` — Security Improvements (CSP, Password Policy, File Validation, AI Data Egress)
- **Severity:** LOW
- **Classification:** Security improvement
- **Confidence:** High
- **Affected Files & Lines:**
  - `internal/api/middleware.go`: line `27` (CSP permits `'unsafe-inline' 'unsafe-eval'` in `script-src`)
  - `internal/vault/vault.go`: lines `196`, `450`, `500` (minimum password length is `6`, vs `8` in HTML UI)
  - `internal/consumer/mail_security.go`: line `70` (double-extension check inspects only second-to-last extension; no magic-byte check for `.tiff`/`.odt`/`.ods`/`.eml`)
  - `internal/oidc/oidc.go`: lines `183`, `217` (raw IdP response body propagated to client on error)
  - `internal/api/handler_documents.go`: line `1087` (`Chat` sends unlocked Vault document text to configured external AI providers)
- **Remediation:** Tighten CSP where feasible for server-rendered portals; enforce 12+ character Vault password minimum; inspect all dot-separated extensions in `ValidateAttachment`; sanitize OIDC errors; warn/block external cloud AI calls for `is_vault=1` documents unless explicitly enabled.

---

### `SEC-019` — Container & CI/CD Supply-Chain Hardening
- **Severity:** LOW
- **Classification:** Security improvement
- **Confidence:** High
- **Affected Files & Lines:**
  - `Dockerfile`: line `26` (`alpine:3.21` unpinned by digest; good: runs as non-root `USER appuser`)
  - `.github/workflows/docker.yml`: lines `20-79` (no `gosec`, `govulncheck`, `-race`, Trivy scan; `provenance: false`, `sbom: false`; actions pinned by major tag instead of commit SHA)
- **Remediation:** Pin Docker base image and GitHub Actions by SHA/digest, enable `provenance: true` and `sbom: true`, and add `gosec`, `govulncheck`, `go test -race`, and Trivy scanning to CI.

---

### `SEC-020` — Hardcoded `PAPERLESS_SECRET_KEY` in `docker-compose.yml` *(False Positive / Mitigated)*
- **Severity:** INFO
- **Classification:** False positive (mitigated in code)
- **Affected Files & Lines:** `docker-compose.yml:11`, `internal/config/config.go:216`
- **Explanation:** Although `docker-compose.yml` ships with `PAPERLESS_SECRET_KEY=change-this-to-a-secure-random-key`, `loadOrGenerateSecretKey()` explicitly ignores that exact placeholder string and generates a 256-bit random key stored in `data/.secret_key` (`0600`). Recommend replacing the placeholder comment to avoid confusion and ensuring `data/.secret_key` is backed up.

---

### `SEC-021` — Zip Slip in `BulkDownload` `FollowFormatting` *(False Positive / Mitigated)*
- **Severity:** INFO
- **Classification:** False positive (mitigated in code)
- **Affected Files & Lines:** `internal/api/handler_documents_bulk.go:93`, `internal/consumer/storage_path_formatter.go:57-74`
- **Explanation:** `FormatStoragePath()` normalizes backslashes, splits path components, drops empty/`.`/`..` segments, and regex-sanitizes characters via `cleanPathRegex`. Zip entry names cannot escape via `../`.

---

### `SEC-022` — SQL Injection via `fmt.Sprintf` *(False Positive / Verified Safe)*
- **Severity:** INFO
- **Classification:** False positive (verified safe)
- **Affected Files & Lines:** `handler_bulk.go:58-66`, `handler_documents.go:284,414,2384,2396`, `handler_documents_bulk.go:143-215`, `handler_mail.go:230`, `handler_search.go:509-537`, `handler_share_links.go:73`, `handler_users.go:73,126-160`, `database/db.go:157,179`
- **Explanation:** Every audited `fmt.Sprintf` SQL call interpolates only hardcoded switch-selected table names, static clause fragments, or dynamically generated `?,?,?` placeholder lists with bound query arguments.
