# Master Audit Report — `paperless-go`

**Orchestrator Role:** Chief Software Architect & Technical Audit Orchestrator  
**Audit Date:** 2026-12-25  
**Target:** `c:\Users\Bernas\Downloads\paperless-go-main` (Commit `f6cd0a8`)  
**Verification Run:** `go vet ./...` (Exit 0) · `go test -count=1 ./...` (**21/21 packages pass**, 18s on `go1.27.2 windows/amd64`)

---

## 1. Architectural Finding: Go Rewrite, Not Python/Django Fork
The audit brief references a customized Paperless-ngx Python/Django fork and Python tooling (`bandit`, `pip-audit`, `pytest`). This repository is actually **`paperless-go`** — a Go 1.26 / `chi/v5` / SQLite (WAL + FTS5) backend serving the compiled upstream Angular Paperless-ngx UI (`web/static/frontend/<37 locales>/`). All findings, tooling recommendations, and release gates in these reports are calibrated to the real Go codebase.

## 2. Independent Challenge of Prior `audit/RE_AUDIT_REPORT.md`
We did **not** trust the pre-existing `audit/` directory at face value. Spot-checking the live code at commit `f6cd0a8` revealed:
- **Over-claimed fixes (still vulnerable!):**
  - `M-019` (eSCL SSRF): `internal/scanner/escl.go:79-85` never resolves hostnames, never pins IPs in `DialContext`, and follows HTTP redirects. Furthermore, `/api/scanners` and `/api/scan` lack `requireSuperuser`.
  - `SEC-019` (`X-Forwarded-Proto`): `handler_auth.go` lines `176, 355, 707, 1049, 1101` and `internal/auth/sessions.go:122-135` still trust proxy headers unconditionally.
- **Stale open items (actually improved in `f6cd0a8`):**
  - `M-024` (`List` count): `handler_documents.go:425-445` now uses `SELECT COUNT(*)` + `LIMIT 10000`.
  - `SEC-015` (`UsersHandler`): `handler_users.go` now restricts non-superusers to their own account and blocks group listing/mutation.
  - `M-017` (PDF ops on encrypted docs): `handler_documents_pdf.go` now has `withDecryptedPDFFile`, **but** `Merge` misses `srcPath` #2..N and `BulkEdit` misses it completely.
- **Brand-new confirmed issues missed entirely by prior audit:**
  - `SEC-NEW-01`: `VaultManager.ChangeMasterPassword` skips verifying `oldPassword` while unlocked.
  - `BUG-NEW-01` / `SEC-NEW-03`: `RotateVaultKeyWithRecovery` overwrites files before updating `vault_config` (permanent data-loss hazard on mid-loop failure).
  - `BUG-NEW-02` / `SEC-NEW-07`: `BulkEditObjects` custom field delete crashes on wrong column `custom_field_id` (should be `field_id`), lacks `requireSuperuser`, and lets non-superusers reassign `owner_id IS NULL` objects.
  - `SEC-NEW-05`: `MailHandler` silently falls back to plaintext credentials if `crypto.EncryptString` fails.
  - `SEC-NEW-06`: `AuthMiddleware` writes raw permanent `*user.AuthToken` into `sessionid` cookie.
  - `SEC-NEW-11`: `SearchHandler.Search` loads all users' `document_embeddings` without `owner_id` filter.
  - `SEC-NEW-12`: Thumbnails served with `Cache-Control: public, max-age=86400`.
  - `SEC-NEW-14`: `SystemStatus` runs `PRAGMA quick_check` on every request for any authenticated user.
  - `BUG-NEW-04`: `Autocomplete` scans zstd-compressed content without decompressing.
  - `BUG-NEW-06`: `Rotate`/`EditPDF`/`RemovePassword` swallow errors and return HTTP 200 `{"result": "OK"}`.

## 3. Direct Answers to Executive Questions
- **Is this fork safe to deploy for highly confidential documents?** **NO — not yet.** It is suitable for local/staging evaluation, but **4 HIGH** code issues (`SEC-NEW-01`..`04` / `BUG-NEW-01`..`03`) plus runtime verification gates remain open.
- **What are the critical blockers?**
  1. Vault `ChangeMasterPassword` bypass while unlocked (`SEC-NEW-01`).
  2. Non-atomic vault key rotation risking permanent data loss (`SEC-NEW-03` / `BUG-NEW-01`).
  3. eSCL SSRF bypass + missing superuser authorization (`SEC-NEW-02`).
  4. Encrypted/vault PDF merge & bulk-edit corruption/bypass (`SEC-NEW-04` / `BUG-NEW-03`).
- **What must be fixed immediately?** The 4 HIGH blockers above + `BUG-NEW-02` (broken custom field bulk delete) + `SEC-NEW-05` (plaintext mail credential fallback) + `SEC-NEW-06` (API token leaked into cookie).
- **What UX improvements have the greatest impact?** Stop returning false HTTP 200 `"OK"` on failed PDF edits (`BUG-NEW-06`/`UX-NEW-02`), unify the Go HTML portals with `embed.FS` + i18n (`UX-NEW-01`), and fix `#btnCloseAddScanner` `aria-label` (`A11Y-NEW-01`).
- **What evidence supports this assessment?** Direct source inspection of `internal/api/`, `internal/auth/`, `internal/vault/`, `internal/crypto/`, `internal/scanner/`, `internal/backup/`, `internal/workflow/`, `internal/database/`, `Dockerfile`, `docker-compose.yml`, `.github/workflows/docker.yml`, plus live execution of `go vet ./...` and `go test -count=1 ./...`.
