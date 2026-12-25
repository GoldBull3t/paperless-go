# MASTER AUDIT REPORT — `paperless-go`

**Role:** Chief Software Architect & Technical Audit Orchestrator  
**Repository:** `https://github.com/GoldBull3t/paperless-go` (commit `bf24422`)  
**Audit Date:** 2026-12-25  
**Scope:** Full Security, Backend Architecture, QA/Reliability, and UI/UX/Accessibility Audit (3 independent domain audits + cross-domain validation)  
**Source Code Modified:** None (read-only audit; 22 markdown deliverables created under `audit/`)

---

## 1. Executive Summary

> **VERDICT: NOT SAFE FOR PRODUCTION DEPLOYMENT (with confidential or multi-user documents)**  
> **Production Readiness Gate:** **0 / 10** criteria validated for production.

`paperless-go` is an ambitious, single-binary **Go 1.26** reimplementation of Paperless-ngx designed to eliminate the 5–6 container Django/Celery/Redis/PostgreSQL stack in favor of **SQLite WAL + FTS5 (`modernc.org/sqlite`)**, `go-chi/chi/v5`, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`, and a bundled static Angular v3.3.2 frontend (`web/static/frontend/`).

While the codebase compiles cleanly (`go vet ./...` exit 0) and passes all existing unit/integration tests (`go test -count=1 ./...`: 21/21 packages, 165 tests, 0 skips, ~1m30s on Windows/amd64 Go 1.27.2), **independent code inspection uncovered severe cross-domain blockers** affecting confidentiality, data integrity, authentication, backup recoverability, and frontend usability.

### Key Architectural Reality (Prompt vs. Actual Stack)

The initial audit prompt assumed a customized **Paperless-ngx Django/Python/Celery/Redis/PostgreSQL** fork. **That assumption does not apply to this repository:**

| Layer | Prompt Assumption | Actual `paperless-go` Stack |
|---|---|---|
| Backend | Python / Django / DRF | Go 1.26 (`go-chi/chi/v5`, single binary) |
| Database | PostgreSQL | SQLite WAL + FTS5 (`modernc.org/sqlite`) |
| Queue / Workers | Celery + Redis + Beat | Goroutines + SQLite tasks table (`internal/queue/queue.go`) |
| Search | Whoosh / Tantivy | SQLite FTS5 + BM25 + `LIKE` fallback |
| Document Processing | Gotenberg / Apache Tika / OCRmyPDF | Pure-Go Office extractor, `pdfcpu`, `tesseract-ocr`, `poppler-utils` |
| Frontend | Editable Angular `src-ui/` | Prebuilt static Angular v3.3.2 bundle (7,253 files, no `src-ui/`) + custom Go-rendered HTML/CSS/JS pages |
| Security Tools | Bandit, `pip-audit`, `pytest` | `gosec`, `govulncheck`, `go vet`, `go test -race`, `trivy`, `gitleaks`, Playwright, `axe-core`, OWASP ZAP |

---

## 2. Consolidated Findings Summary (After Cross-Domain Deduplication)

Raw findings across the 3 domain audits totaled **106** (31 Security/Backend + 50 QA/Reliability + 25 UI/UX — plus 3 verified false positives/mitigated items). After deduplicating overlapping issues and reconciling severities:

| Severity | Unique Consolidated Issues | Key Examples |
|---|---|---|
| **CRITICAL** | **7** | Cross-user Vault unlock (`SEC-001`), OIDC unverified account takeover (`SEC-003`/`QA-004`), `bulk_edit` `merge` data-loss stub (`QA-003`), `custom_field_id` schema mismatch breaking bulk delete & importer (`BE-001`/`QA-001`/`QA-002`), broken raw JS rendered visibly on `/scan` (`UX-001`), OS dark-mode 1.01:1 invisible text across 6 custom pages (`UX-002`), `/scan` DOM XSS via unescaped `innerHTML` (`SEC-013`/`UX-003`) |
| **HIGH** | **18** | eSCL SSRF (`SEC-002`), Mail IDOR/BOLA (`SEC-004`), Vault key management flaws (`SEC-005`), Vault thumbnails not shredded (`SEC-006`), Stored XSS via unvalidated uploads + inline preview (`SEC-007`), PDF ops & OCR running on encrypted-at-rest files (`QA-006`/`QA-008`), `Merge` concatenating raw zstd blobs (`QA-007`), Search/filter `LIKE` on zstd (`QA-009`/`QA-010`), incomplete backups (`BE-004`/`QA-018`), non-persistent HTTP ingestion queue (`BE-003`), swallowed crypto errors (`BE-002`), stubbed APIs (`QA-005`/`QA-014`/`QA-015`/`QA-016`/`QA-017`), `/vault` missing role gating (`UX-004`), contrast failures (`UX-005`/`UX-006`) |
| **MEDIUM** | **26** | Workflow webhook SSRF (`SEC-008`), missing authz on Users/Groups/CustomFields/Bulk (`SEC-009`/`QA-011`), `TrustedProxies` ignored (`SEC-010`), token copied into `sessionid` cookie (`QA-012`), unauthenticated `/metrics` (`SEC-014`), ReDoc CSP blocking Google Fonts (`UX-009`), fragmented UI lacking nav links to `/vault`/`/scan` (`UX-010`), `defer resp.Body.Close()` in loops (`BE-005`/`QA-026`), etc. |
| **LOW / INFO** | **18** | Minor UI/a11y polish, dead legacy Django static files, documentation mismatches |

---

## 3. Chief Architect Verification & Challenge of Subagent Claims

Per orchestrator guidelines, critical findings were **independently verified against source code** rather than accepted blindly:

| Claim | Source Spot-Check | Verification Result |
|---|---|---|
| Bulk delete `custom_fields` uses wrong column `custom_field_id` | `internal/api/handler_bulk.go:169` | **CONFIRMED** (QA cited `:164`, Security cited `:169`; actual SQL line is **`169`**) |
| `bulk_edit` `merge` soft-deletes originals without merging PDFs | `internal/api/handler_documents_bulk.go:400-418` | **CONFIRMED** (`rotate` at `:382-398` also does `_ = degrees`; `delete_pages`/`edit_pdf`/`remove_password` at `:420-425` are no-op stubs) |
| `/scan` renders stray raw JS/HTML after `</script>` & unescaped `innerHTML` | `internal/api/handler_scan.go:735-772` | **CONFIRMED** (lines `759-767` sit outside `</script>`; `t.result` and `err.message` injected raw at `:741,753`) |
| OIDC auto-links unverified `email`/`preferred_username` and overwrites `oidc_sub` | `internal/api/handler_auth.go:1087-1122` | **CONFIRMED** — **Upgraded from HIGH to CRITICAL** due to deterministic account takeover risk |
| Vault does not shred thumbnails & swallows crypto errors | `internal/vault/vault.go:730-764` | **CONFIRMED** (contradicts `docs/VAULT_SECURITY_MODEL.md:82`; `_ = crypto.EncryptVaultFile/DecryptVaultFile` silently ignores failures while flipping `is_vault`) |
| Cross-user Vault unlock via global `h.vm.IsUnlocked()` | `internal/api/handler_documents.go:104` (+18 other sites) | **CONFIRMED** (should use per-user `IsUnlockedForUser(user.ID)`) |
| `AUDITORIA_PARIDADE.md` claims "100.0% parity (67/67), zero stubs" | Cross-checked against `handler_documents_bulk.go`, `handler_tasks.go`, `handler_statistics.go`, `handler_search.go`, `handler_share_links.go` | **REFUTED** — Claim is inaccurate; multiple "COMPLETA" endpoints are stubs or hardcoded responses |

---

## 4. Answers to Core Executive Questions

1. **Is this fork safe to deploy?**  
   **No.** Not for confidential documents, multi-user environments, or any deployment where OIDC, eSCL scanning, Vault, encryption-at-rest, or bulk PDF operations are used.
2. **What are the critical blockers?**  
   See `PRIORITIZED_REMEDIATION_ROADMAP.md` Phase 1: Vault cross-user unlock (`SEC-001`), OIDC account takeover (`SEC-003`/`QA-004`), `bulk_edit` `merge` data loss (`QA-003`), `custom_field_id` schema mismatch (`BE-001`/`QA-001`/`QA-002`), broken `/scan` HTML + DOM XSS (`UX-001`/`UX-003`), and Vault/encryption-at-rest silent corruption (`BE-002`/`QA-006`/`QA-008`).
3. **What must be fixed immediately?**  
   All Phase 1 CRITICAL security, authorization, and data-loss defects before any exposure beyond localhost single-user testing.
4. **What functionality is unreliable?**  
   Bulk PDF operations (`merge`, `rotate`, `edit_pdf`, `delete_pages`, `remove_password`), encryption-at-rest combined with OCR/PDF editing, IMAP rule actions, `exporter` custom field import, backups (missing `archive/`, `thumbnails/`, `media/`, `.secret_key`), non-persistent HTTP ingestion queue, and `/api/tasks/run/`.
5. **What UX improvements have the greatest impact?**  
   Fixing `/scan` stray JS, setting `data-bs-theme` / dark-mode contrast tokens on all custom Go pages (1.01:1 → ≥4.5:1), fixing `/vault` role gating and silent error states, and adding navigation links from the Angular SPA (or login/home hub) to `/vault` and `/scan`.
6. **What architectural risks remain?**  
   Bundled Angular v3.3.2 build output without `src-ui/` source (high upgrade/security-patch maintenance cost), embedded raw HTML/CSS/JS string literals inside Go handlers (no templating/auto-escaping/CSP nonces), and SQLite single-writer contention under heavy concurrent OCR/search/API load.
7. **What tests are required before production?**  
   AuthZ matrix across every endpoint, Vault multi-user isolation + crash/error tests, real backup-and-restore verification (including `media/` and `.secret_key`), `go test -race`, `gosec`/`govulncheck`/`trivy`/`gitleaks`, Playwright E2E + `axe-core` WCAG 2.2 AA scans, and OWASP ZAP API scan.
8. **What evidence supports this assessment?**  
   Exact file/line source citations across all 22 reports in `audit/`, plus real execution of `go vet ./...` (exit 0) and `go test -count=1 ./...` (exit 0, 21/21 packages, 165 tests, 0 skips).

---

## 5. Deliverable Index (`audit/`)

- **Security & Backend:** `SECURITY_AUDIT.md`, `BACKEND_AUDIT.md`, `VULNERABILITY_REGISTER.md`, `SECURITY_REMEDIATION_ROADMAP.md`, `SECURITY_TEST_PLAN.md`
- **QA & Reliability:** `QA_AUDIT.md`, `BUG_REGISTER.md`, `FUNCTIONAL_COVERAGE.md`, `PERFORMANCE_REPORT.md`, `REGRESSION_TEST_PLAN.md`, `RELIABILITY_ROADMAP.md`
- **UI/UX & Accessibility:** `UX_AUDIT.md`, `UI_VISUAL_AUDIT.md`, `ACCESSIBILITY_AUDIT.md`, `DESIGN_SYSTEM_REVIEW.md`, `USER_WORKFLOW_ANALYSIS.md`, `UX_IMPROVEMENT_ROADMAP.md`
- **Master / Orchestrator:** `MASTER_AUDIT_REPORT.md`, `MASTER_ISSUE_REGISTER.md`, `PRODUCTION_READINESS_ASSESSMENT.md`, `PRIORITIZED_REMEDIATION_ROADMAP.md`, `RELEASE_ACCEPTANCE_CRITERIA.md`
