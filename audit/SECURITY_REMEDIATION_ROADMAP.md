# Security Remediation Roadmap — `paperless-go`

**Target:** Commit `f6cd0a8`  
**Objective:** Close all open HIGH and MEDIUM vulnerabilities prior to handling highly confidential production documents.

## Sprint 1 — Immediate Blockers (HIGH, 1–2 days)
1. **`SEC-NEW-01` (`internal/vault/vault.go:462-477`):** Always verify `oldPassword` via Argon2id + constant-time verifier comparison in `ChangeMasterPassword`, regardless of lock state.
2. **`SEC-NEW-02` (`internal/scanner/escl.go`, `internal/api/handler_scan.go`):**
   - Mirror `internal/workflow/engine.go:513-532` by using a custom `DialContext` that resolves DNS and blocks loopback (unless `PAPERLESS_ESCL_ALLOW_LOOPBACK=true`), link-local, unspecified, and multicast IPs at dial time.
   - Add `CheckRedirect` returning `http.ErrUseLastResponse` or re-validating redirect target.
   - Add `requireSuperuser(w, r)` on `AddScanner`, `DeleteScanner`, `TestScanner`, and `TriggerScan`.
3. **`SEC-NEW-03` (`internal/vault/vault.go:633-702`):** Convert `RotateVaultKeyWithRecovery` to two-phase atomic sidecar rotation (write all new ciphertext files -> commit DB -> rename into place -> shred old files).
4. **`SEC-NEW-04` (`handler_documents_bulk.go`, `handler_documents_pdf.go`):**
   - Enforce `hasLockedVaultDoc` and `withDecryptedPDFFile` on `BulkEdit` (`rotate`, `merge`, `reprocess`).
   - Move all file/PDF/OCR I/O **outside** `db.WithTx`.
   - Decrypt **all** source PDFs (`srcPath` #2..N) in `DocumentsHandler.Merge`.

## Sprint 2 — Auth, Session & API Hardening (MEDIUM, 2–3 days)
5. **`SEC-NEW-05` (`handler_mail.go`):** Fail closed (HTTP 500) if `crypto.EncryptString` fails — never store plaintext secrets.
6. **`SEC-NEW-06` (`middleware.go`):** Stop writing `*user.AuthToken` into `sessionid` cookie.
7. **`SEC-NEW-07` (`handler_bulk.go`):** Require superuser for `custom_fields` bulk deletion; fix `custom_field_id` → `field_id`; disallow non-superusers from reassigning `owner_id IS NULL` objects to others.
8. **`SEC-NEW-08` (`handler_auth.go`, `internal/auth/sessions.go`, `router.go`):** Create a single shared `isTrustedProxy(r)` / `isSecureRequest(r)` / `clientIP(r)` helper honoring `PAPERLESS_TRUSTED_PROXIES`. Remove unconditional `middleware.RealIP`.
9. **`SEC-NEW-09` (`handler_auth.go`, `internal/auth/totp.go`):** Require current password or valid TOTP for `DeactivateTotp`; rate-limit `ActivateTotp`; hash recovery codes with SHA-256 + salt (or bcrypt); check `rand.Read` error.
10. **`SEC-NEW-10` (`handler_users.go`):** Revoke `user_sessions` and rotate `auth_token` on password reset or `is_active = false`; enforce minimum password length (≥8).
11. **`SEC-NEW-11` (`handler_search.go`):** Add `owner_id` filter to the `document_embeddings` SQL query.
12. **`SEC-NEW-12` (`handler_documents.go:1932`):** Change thumbnail header to `Cache-Control: private, max-age=86400`.
13. **`SEC-NEW-14` (`handler_system.go:54`):** Remove `PRAGMA quick_check` from `/api/system/status/` (or cache result for ≥5 min / restrict to superuser).
14. **`SEC-NEW-20` (`internal/backup/manager.go`, `handler_documents.go`):** Add optional AES-256-GCM encrypted backup output (`age` or passphrase-wrapped archive) and document key custody.

## Sprint 3 — Defense-in-Depth & DevSecOps (LOW, 2–4 days)
15. **`SEC-NEW-13`:** Tighten CSP (remove `'unsafe-eval'`/`'unsafe-inline'` where Angular permits; add nonces to Go HTML portals).
16. **`SEC-NEW-15`:** Sync WS `CheckOrigin` with CORS config; scope `BroadcastDocumentsDeleted` by owner.
17. **`SEC-NEW-16` / `SEC-NEW-17`:** Call `consumer.ValidateAttachment` (or magic-byte validator) in `PostDocument`; stream webhook uploads to temp file; add `PPLX:VAULT:2` chunked streaming; upgrade `DeriveKey` to HKDF/Argon2id when secret is not 64-char hex.
18. **`SEC-NEW-18` / `SEC-NEW-19` / `SEC-NEW-23`:** Add trailing `os.PathSeparator` to prefix checks; disable directory listing on `/static/*`; restrict logout to `POST` with CSRF.
19. **`SEC-NEW-21` / `SEC-NEW-22`:** Delete untracked `.secret_key` files and fix tests to use `t.TempDir()`. Add `govulncheck`, `gosec`, `gitleaks`, and `trivy` jobs to `.github/workflows/docker.yml`. Harden `docker-compose.yml`.
