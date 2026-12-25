# PRIORITIZED REMEDIATION ROADMAP — `paperless-go`

Follow strict change management: small isolated PRs, regression tests added with every fix, no weakening of security controls, and full migration/rollback validation.

---

## PHASE 1 — Critical Security & Data Integrity Blockers (Immediate / P0)

| Task ID | Description | Fixes | Affected Components | Acceptance Criteria | Required Tests | Risk | Status |
|---|---|---|---|---|---|---|---|
| **REM-101** | Replace all 19 global `h.vm.IsUnlocked()` checks with `IsUnlockedForUser(user.ID)` and fix `unlockedUserID == 0` in `Setup`/`Recover` | `MAS-001` | `handler_documents*.go`, `internal/vault/vault.go` | User B cannot access User A's unlocked vault documents | Multi-user vault isolation test | Low | Open |
| **REM-102** | Require `EmailVerified == true` in OIDC linking; disable `preferred_username` fallback; add PKCE, `nonce`, and ID-token signature validation | `MAS-002` | `handler_auth.go:1087`, `internal/oidc/oidc.go` | Unverified OIDC claims cannot hijack local accounts | OIDC negative spoofing + PKCE tests | Medium | Open |
| **REM-103** | Implement real PDF merge in `bulk_edit` OR fail safely with HTTP 501 without soft-deleting originals | `MAS-003` | `handler_documents_bulk.go:400-418` | Calling `merge` never deletes documents unless merge succeeded | Bulk merge integrity test | Low | Open |
| **REM-104** | Fix `custom_field_id` → `field_id` in `handler_bulk.go:169` and align `exporter.go:472` `document_custom_fields` schema + check errors | `MAS-004`, `MAS-005` | `handler_bulk.go`, `internal/exporter/exporter.go` | Bulk delete & import/export preserve custom fields with zero silent errors | Round-trip export/import + bulk delete tests | Low | Open |
| **REM-105** | Remove stray JS/HTML lines on `/scan` (`handler_scan.go:759-767`) and replace `innerHTML` with `textContent`/DOM APIs | `MAS-006`, `MAS-008` | `internal/api/handler_scan.go` | Zero raw JS visible; HTML payloads render as inert text | Playwright E2E + XSS payload test | Low | Open |
| **REM-106** | Add `data-bs-theme` detection + accessible CSS color variables to all 6 custom Go pages | `MAS-007`, `MAS-022` | `handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `router.go` | All text achieves ≥4.5:1 WCAG 2.2 AA contrast in light & dark mode | `axe-core` contrast check | Low | Open |
| **REM-107** | Shred thumbnails on Vault lock/enclose; fail closed (no silent `_ =`) on all Vault crypto/I/O errors; fix `Setup`/`ChangeMasterPassword`/`RotateVaultKey` | `MAS-011`, `MAS-012` | `internal/vault/vault.go` | Zero plaintext thumbnails remain; DB flips only after crypto succeeds; recovery key re-wrapped | Vault error-injection + shred test | Medium | Open |

---

## PHASE 2 — High-Priority Security, AuthZ & Functional Fixes (P1)

| Task ID | Description | Fixes | Affected Components | Acceptance Criteria | Required Tests | Risk | Status |
|---|---|---|---|---|---|---|---|
| **REM-201** | Add strict SSRF guard (DNS resolution + private/loopback/link-local/metadata IP block + disable redirects) to eSCL scanner & workflow webhooks; gate eSCL with `requireSuperuser` | `MAS-009`, `SEC-008` | `internal/scanner/escl.go`, `handler_scan.go`, `internal/workflow/engine.go` | Internal IPs (`127.0.0.1`, `169.254.169.254`, RFC1918) blocked even via redirect | SSRF unit tests with `httptest` | Medium | Open |
| **REM-202** | Enforce ownership / `requireSuperuser` on Mail accounts/rules/processed mail, Users/Groups List/Get, and `/vault` UI controls | `MAS-010`, `MAS-020`, `MAS-021` | `handler_mail.go`, `handler_users.go`, `handler_vault.go` | Non-owners/non-admins receive HTTP 403 on all restricted routes | Endpoint AuthZ matrix test | Low | Open |
| **REM-203** | Enforce upload MIME/type allowlist & serve active content (HTML/SVG/XML) as `attachment` with `X-Content-Type-Options: nosniff` + sandbox CSP | `MAS-013` | `handler_documents.go` | Uploaded HTML/SVG cannot execute JS same-origin | Stored XSS integration test | Low | Open |
| **REM-204** | Fix encryption-at-rest pipeline order: perform OCR/Office/thumbnailing on plaintext temp file before encrypting; decrypt to temp file for PDF mutations | `MAS-014`, `MAS-015` | `consumer.go`, `handler_documents_pdf.go` | Encrypted-at-rest docs generate valid PDF/A & thumbnails and merge/rotate cleanly; zstd content decompressed before merge | Encrypted pipeline integration tests | High | Open |
| **REM-205** | Unify backups (DB + `originals` + `archive` + `thumbnails` + encrypted `.secret_key` manifest) and add CLI restore verification | `MAS-018` | `internal/backup/manager.go`, `handler_documents.go` | Full restore onto clean volume yields readable docs & intact DB | Automated backup + restore test | Medium | Open |
| **REM-206** | Replace stubs (`bulk_edit` PDF ops, `/api/tasks/run/`, `/api/status/`, search facets, share bundle download) with real implementations or explicit `501 Not Implemented` | `MAS-019` | Multiple handlers + update `AUDITORIA_PARIDADE.md` | Zero fake `SUCCESS` or hardcoded `"OK"` responses | Contract & parity tests | Medium | Open |

---

## PHASE 3 — Backend Reliability & Performance (P2)

- **REM-301:** Switch HTTP & scan ingestion endpoints to persistent `q.EnqueuePersistent()` (`BE-003`) + fix recovery cap (`QA-029`).
- **REM-302:** Decompress or use FTS5 cleanly instead of `SQL LIKE` on zstd-compressed `content` (`QA-009`, `QA-010`); fix BM25 NULL ordering (`QA-019`) and full-table decompression on `/api/statistics/` (`QA-035`).
- **REM-303:** Fix `defer resp.Body.Close()` inside loops in `internal/ai/provider.go` (`BE-005`/`QA-026`) and `altResp.Body` leak in `scanner/escl.go` (`QA-025`).
- **REM-304:** Honor `TrustedProxies` CIDR list (`SEC-010`), protect `/metrics` (`SEC-014`), stop copying `auth_token` into `sessionid` cookie (`QA-012`), require re-auth on password change / MFA disable (`QA-031`/`SEC-012`).

---

## PHASE 4 — UI/UX & Accessibility Improvements (P2–P3)

- **REM-401:** Add `<h1>`, `<main>`, `lang`, explicit `<label>`, `aria-label`, `aria-live`, and `prefers-reduced-motion` across all custom Go pages (`UX-008`).
- **REM-402:** Fix silent errors in `/vault`, add plain-HTTP clipboard fallback, replace blocking `alert()` calls, add loading states for VMEK rotation (`UX-007`).
- **REM-403:** Bundle ReDoc fonts locally so CSP stops blocking them (`UX-009`); add navigation link/switcher between Angular SPA, `/vault`, and `/scan` (`UX-010`); remove hardcoded dummy scanner (`UX-020`).
- **REM-404:** Extract shared HTML/CSS design-system templates using Go `html/template` (auto-escaping by default!) and eliminate dead legacy Django static directories.

---

## PHASE 5 — Architecture, CI/CD & Technical Debt (P3)

- Add `go test -race`, coverage thresholds, `gosec`, `govulncheck`, `gitleaks`, `trivy`, Playwright + `axe-core` to `.github/workflows/docker.yml`.
- Document strategy for updating/rebuilding the bundled Angular v3.3.2 SPA cleanly from upstream source.
- Add structured upgrade & rollback runbook for SQLite migrations.

---

## PHASE 6 — Final Production Validation

Execute every check in `RELEASE_ACCEPTANCE_CRITERIA.md` in a staging environment with realistic confidential-sized document volume before declaring Production Ready.
