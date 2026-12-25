# Prioritized Remediation Roadmap — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)

## PHASE 1 — Critical Security & Data Integrity Blockers (Days 1–3)
- [ ] **`MASTER-01`** (`internal/vault/vault.go:462-477`): Require `oldPassword` verification in `ChangeMasterPassword` even while vault is unlocked. *Test: `TestVaultChangePasswordRequiresOldWhileUnlocked`.*
- [ ] **`MASTER-02`** (`internal/vault/vault.go:633-702`): Two-phase atomic `RotateVaultKeyWithRecovery` (write all sidecars -> commit DB -> rename -> shred old). *Test: `TestVaultRotateKeyAtomicOnMidLoopFailure`.*
- [ ] **`MASTER-03`** (`internal/scanner/escl.go`, `internal/api/handler_scan.go`): Pin resolved IP in `DialContext`, block redirects, require superuser on scanner mutations/probes/scans. *Tests: SSRF + 403 RBAC.*
- [ ] **`MASTER-04`** (`handler_documents_bulk.go`, `handler_documents_pdf.go`): Enforce vault lock & `withDecryptedPDFFile` on `BulkEdit` (`rotate`/`merge`/`reprocess`) and all `srcPath` inputs in `Merge`; move I/O outside `db.WithTx`.

## PHASE 2 — High-Priority Functional & Security Bugs (Days 4–7)
- [ ] **`MASTER-05`** (`handler_bulk.go`): Fix `custom_field_id` → `field_id`, add `requireSuperuser` on `custom_fields`, block non-superuser hijack of `owner_id IS NULL`.
- [ ] **`MASTER-06`** (`handler_mail.go`): Fail closed if `crypto.EncryptString` fails.
- [ ] **`MASTER-07`** (`middleware.go`): Stop writing `*user.AuthToken` into `sessionid` cookie.
- [ ] **`MASTER-08`** (`handler_auth.go`, `sessions.go`, `router.go`): Unified `PAPERLESS_TRUSTED_PROXIES` helper; remove unconditional `middleware.RealIP`.
- [ ] **`MASTER-09`** (`handler_auth.go`, `totp.go`): Re-auth for `DeactivateTotp`; rate-limit `ActivateTotp`; hash recovery codes.
- [ ] **`MASTER-10`** (`handler_users.go`): Revoke sessions & rotate token on password reset / deactivation; enforce ≥8 char passwords.
- [ ] **`MASTER-16`** (`handler_documents_pdf.go`): Return real HTTP 4xx/5xx on PDF op failures instead of false 200 `"OK"`.
- [ ] **`MASTER-17`** (`handler_search.go`): Call `compress.DecompressText` in `Autocomplete`.

## PHASE 3 — Backend Reliability & Performance (Week 2)
- [ ] **`MASTER-11`** (`handler_search.go`): Filter `document_embeddings` by `owner_id`.
- [ ] **`MASTER-12`** (`handler_documents.go`): Set thumbnail `Cache-Control: private, max-age=86400`.
- [ ] **`MASTER-13`** (`handler_system.go`): Remove per-request `PRAGMA quick_check` from `/api/system/status/`.
- [ ] **`MASTER-14`** (`backup/manager.go`, `handler_documents.go`): Add optional encrypted backup output.
- [ ] **`MASTER-19`** (`handler_documents_trash.go`): Explicit cleanup of child tables on permanent delete.
- [ ] **`MASTER-20`**: Magic-byte validation in `PostDocument`; streaming webhook uploads & `PPLX:VAULT:2`.

## PHASE 4 — UI/UX & Accessibility (Week 2–3)
- [ ] **`MASTER-23`**: Add `aria-label="Close"` on `#btnCloseAddScanner`, `100dvh` on `/vault`, clipboard `.catch()` on `/share/{slug}`.
- [ ] **`MASTER-18`**: Extract shared `embed.FS` portal templates + `portals.css` (reduced-motion, focus-visible) + i18n (`en-US`, `pt-PT`, `pt-BR`).

## PHASE 5 — Hardening & DevSecOps (Week 3)
- [ ] **`MASTER-15` / `MASTER-21`**: Tighten CSP, WS origin parity, GET logout -> POST, disable `/static/` dir listing, trailing separator on path prefix checks.
- [ ] **`MASTER-22`**: Delete untracked `.secret_key` files & fix tests to use `t.TempDir()`. Add `govulncheck`, `gosec`, `gitleaks`, `trivy` to CI. Harden `docker-compose.yml`.

## PHASE 6 — Final Production Validation (Week 4)
- [ ] Execute Linux `-race`, OWASP ZAP, Playwright + `axe-core`, 10k-doc benchmark, and real clean-container backup restore drill.
