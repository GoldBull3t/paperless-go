# Master Issue Register — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)  
**Total Open Findings (Deduplicated):** 4 HIGH · 14 MEDIUM · 10 LOW

| Master ID | Domain | Severity | Component | Summary | Cross-Refs |
| :--- | :--- | :---: | :--- | :--- | :--- |
| `MASTER-01` | Security / Vault | **HIGH** | `internal/vault/vault.go:462-477` | `ChangeMasterPassword` skips `oldPassword` check when vault is unlocked. | `SEC-NEW-01` |
| `MASTER-02` | Security / Vault / Data Integrity | **HIGH** | `internal/vault/vault.go:633-702` | Non-atomic `RotateVaultKeyWithRecovery` overwrites files before DB commit. | `SEC-NEW-03`, `BUG-NEW-01` |
| `MASTER-03` | Security / SSRF / AuthZ | **HIGH** | `internal/scanner/escl.go:79-85`, `handler_scan.go` | eSCL SSRF bypass (no DNS resolve/pin, follows redirects) + missing `requireSuperuser`. | `SEC-NEW-02` |
| `MASTER-04` | Security / Backend / QA | **HIGH** | `handler_documents_bulk.go:404-520`, `handler_documents_pdf.go:220-231` | Bulk `rotate`/`merge`/`reprocess` bypass vault lock & decryption; `Merge` misses `srcPath` #2..N; heavy I/O inside SQLite `WithTx`. | `SEC-NEW-04`, `BUG-NEW-03`, `BUG-NEW-05` |
| `MASTER-05` | Security / QA / AuthZ | **MEDIUM** | `internal/api/handler_bulk.go:54-62,154-160` | `BulkEditObjects` wrong column `custom_field_id` + missing superuser check + `owner_id IS NULL` hijack. | `SEC-NEW-07`, `BUG-NEW-02` |
| `MASTER-06` | Security / Crypto | **MEDIUM** | `internal/api/handler_mail.go:188-206,292-320` | Silent plaintext credential fallback if `crypto.EncryptString` fails. | `SEC-NEW-05` |
| `MASTER-07` | Security / Auth | **MEDIUM** | `internal/api/middleware.go:60-68` | `AuthMiddleware` writes raw permanent `*user.AuthToken` into `sessionid` cookie. | `SEC-NEW-06` |
| `MASTER-08` | Security / Proxy | **MEDIUM** | `handler_auth.go:176,355,707,1049,1101`, `sessions.go:122-135`, `router.go:34` | Unconditional trust of `X-Forwarded-Proto`/`X-Forwarded-For` ignoring `PAPERLESS_TRUSTED_PROXIES`. | `SEC-NEW-08` |
| `MASTER-09` | Security / MFA | **MEDIUM** | `handler_auth.go:840,903`, `totp.go:121` | `DeactivateTotp` lacks re-auth; `ActivateTotp` not rate-limited; plaintext recovery codes. | `SEC-NEW-09` |
| `MASTER-10` | Security / Auth | **MEDIUM** | `internal/api/handler_users.go:346-378` | Admin password reset/disable doesn't revoke `user_sessions` or rotate `auth_token`; no min password length. | `SEC-NEW-10` |
| `MASTER-11` | Security / Perf | **MEDIUM** | `internal/api/handler_search.go:53-70` | Semantic search loads all users' embeddings without `owner_id` filter. | `SEC-NEW-11` |
| `MASTER-12` | Security / Privacy | **MEDIUM** | `internal/api/handler_documents.go:1932` | Thumbnails served with `Cache-Control: public, max-age=86400`. | `SEC-NEW-12` |
| `MASTER-13` | Security / DoS | **MEDIUM** | `internal/api/handler_system.go:54` | `SystemStatus` runs `PRAGMA quick_check` on every GET for any authenticated user. | `SEC-NEW-14`, `BUG-NEW-11` |
| `MASTER-14` | Security / Backup | **MEDIUM** | `internal/backup/manager.go`, `handler_documents.go:2741` | Automated and manual backups written/streamed unencrypted. | `SEC-NEW-20` |
| `MASTER-15` | Security / CSP | **MEDIUM** | `internal/api/middleware.go:29` | CSP allows `'unsafe-inline' 'unsafe-eval'` in `script-src`. | `SEC-NEW-13` |
| `MASTER-16` | QA / UX | **MEDIUM** | `internal/api/handler_documents_pdf.go:150-415` | `Rotate`/`EditPDF`/`RemovePassword` swallow errors and return HTTP 200 `"OK"`. | `BUG-NEW-06`, `UX-NEW-02` |
| `MASTER-17` | QA / Search | **MEDIUM** | `internal/api/handler_search.go:591-615` | `Autocomplete` scans zstd-compressed content without decompressing. | `BUG-NEW-04` |
| `MASTER-18` | QA / UX / A11y | **MEDIUM** | Custom Go HTML portals | Hardcoded `<html lang="en">` & English-only copy across 5 portals despite 37 Angular locales. | `UX-NEW-01`, `A11Y-NEW-03` |
| `MASTER-19` | Backend / QA | **LOW** | `internal/api/handler_documents_trash.go:154-174` | `TrashAction` `empty` relies on implicit cascades for child tables. | `BUG-NEW-07` |
| `MASTER-20` | Security / Upload | **LOW** | `handler_documents.go:1318-1350,1511`, `encryption.go:29,467` | `PostDocument` skips magic-byte check; webhook/vault buffer whole files in RAM; bare SHA-256 `DeriveKey`. | `SEC-NEW-16`, `SEC-NEW-17`, `BE-NEW-08` |
| `MASTER-21` | Security / Web | **LOW** | `handler_websocket.go`, `router.go:478,488,509`, `handler_share_links.go:397` | WS origin parity, GET logout CSRF, `/static/` dir listing, path prefix trailing separator. | `SEC-NEW-15`, `SEC-NEW-18`, `SEC-NEW-19`, `SEC-NEW-23` |
| `MASTER-22` | DevSecOps / Hygiene | **LOW** | `internal/*/data/.secret_key`, `docker-compose.yml`, `.github/workflows/docker.yml` | Untracked `.secret_key` test artifacts; missing `govulncheck`/`gosec`/`gitleaks`/`trivy`; container hardening. | `SEC-NEW-21`, `SEC-NEW-22`, `BUG-NEW-10` |
| `MASTER-23` | A11y / UX | **LOW** | `handler_scan.go:453`, `handler_vault.go:400`, `handler_share_links.go:538` | Missing `aria-label="Close"`, `100vh` vs `100dvh`, clipboard `.catch()`, missing `prefers-reduced-motion`. | `A11Y-NEW-01`, `A11Y-NEW-02`, `UX-NEW-03`, `UX-NEW-04` |
