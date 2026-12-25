# Master Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Repository:** `paperless-go` (`c:\Users\Bernas\Downloads\paperless-go-main`, commit `8382be9`)  
**Decision:** **🔴 NO-GO FOR PRODUCTION (Confidential / Multi-User Workloads)**

---

## 1. Critical Clarification: Actual Tech Stack
The initial audit brief assumed a Python/Django/Celery/Redis/PostgreSQL fork of Paperless-ngx. Source inspection established that this repository is **`paperless-go`**, a **single-binary Go 1.26 rewrite** using:
- **Backend:** Go 1.26 + Chi v5 + Gorilla WebSocket
- **Database & Search:** SQLite (WAL mode) + FTS5 (BM25) + 9 versioned migrations
- **Queue:** In-process Goroutine workers + SQLite-backed task table & DLQ
- **Crypto & Vault:** `Argon2id + HKDF + AES-256-GCM` + `PPLX:ENC:2` streaming AEAD
- **Frontend:** Pre-built official Paperless-ngx Angular v3.3.2 SPA (`web/static/frontend/`) + 5 custom Go-rendered HTML portals
- **Automated Baseline:** `go vet ./...` passed (0 issues); `go test -count=1 ./...` passed (21/21 packages, ~19s).

---

## 2. Executive Answers to the Eight Core Questions

1. **Is this repository safe to deploy?** **No** — not for highly confidential or multi-user production data until CRITICAL and HIGH findings are fixed and re-tested.
2. **What are the critical blockers?**
   - **OIDC account takeover (`SEC-001`)** via unverified email/username linking.
   - **Global search & autocomplete vault data leak (`SEC-002`)**.
   - **Silent data loss in `BulkEdit` `merge` (`BUG-001`)**.
   - **Cross-user vault bypass across 19 global `IsUnlocked()` checks (`SEC-003`)**.
   - **Vault rate-limit bypass via `r.RemoteAddr` port (`SEC-004`)**.
   - **Broken recovery key after VMEK rotation (`SEC-005`/`BUG-004`)**.
   - **Incomplete backups omitting all media files (`BE-001`/`BUG-006`)**.
3. **What must be fixed immediately?** Phase 1 in [PRIORITIZED_REMEDIATION_ROADMAP.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/PRIORITIZED_REMEDIATION_ROADMAP.md).
4. **What functionality is unreliable?** Bulk PDF operations (`merge`, `rotate`, `edit_pdf`, `delete_pages`, `remove_password`), PDF edits on encrypted/vault files, automated backups, vault recovery post-rotation, and the `/scan` portal UI.
5. **What UX improvements have the greatest impact?** Fixing `/scan` stray JS & DOM XSS, reflecting real SMTP/AI flags in `ui_settings`, adding confirmation + downloadable Emergency Kit on `/vault`, and consolidating custom portals into shared templates.
6. **What architectural risks remain?** Single-writer SQLite contention under heavy concurrency, global in-memory vault state (single active unlocked user model), lack of shared HTML/template/i18n layer, and no CI security/E2E gates.
7. **What tests are required before production?** Full security regression suite ([SECURITY_TEST_PLAN.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/SECURITY_TEST_PLAN.md)), backup-and-restore drill, `-race` tests on Linux CI, Playwright + `axe-core` E2E, `govulncheck`, `gitleaks`, `trivy`, and OWASP ZAP.
8. **What evidence supports this assessment?** Direct source inspection with exact file paths/line numbers across all backend packages, `go vet ./...`, and `go test -count=1 ./...` execution.

---

## 3. Cross-Domain Interactions Identified
- **Authorization ↔ Search ↔ Vault (`SEC-002`, `SEC-003`, `SEC-016`):** Even though `DocumentsHandler.Get` locks vault items, global `/api/search/`, `/api/search/autocomplete/`, and `/api/documents/{id}/duplicates/` bypass vault/owner protections.
- **Crypto ↔ PDF Operations ↔ Bulk Actions (`BUG-001`, `BUG-003`, `BUG-007`):** Users performing routine merge/rotate actions on encrypted or `zstd:`-compressed documents can corrupt or silently lose files while receiving HTTP 200 `"OK"`.
- **UI ↔ Security (`SEC-009`, `BUG-002`, `UX-002`):** Custom `/scan` page renders raw JS text AND has DOM XSS; `ui_settings` exposes unconfigured Email/AI buttons.
- **Backup ↔ Encryption (`BE-001`, `BUG-006`, `BUG-017`):** Automated backups omit all media files, and on-demand backups omit `archive/`/`thumbnails/` and encryption key recovery instructions.

---

## 4. Deliverables Index

- **Security & Backend:** [SECURITY_AUDIT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/SECURITY_AUDIT.md) · [BACKEND_AUDIT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/BACKEND_AUDIT.md) · [VULNERABILITY_REGISTER.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/VULNERABILITY_REGISTER.md) · [SECURITY_REMEDIATION_ROADMAP.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/SECURITY_REMEDIATION_ROADMAP.md) · [SECURITY_TEST_PLAN.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/SECURITY_TEST_PLAN.md)
- **QA & Reliability:** [QA_AUDIT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/QA_AUDIT.md) · [BUG_REGISTER.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/BUG_REGISTER.md) · [FUNCTIONAL_COVERAGE.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/FUNCTIONAL_COVERAGE.md) · [PERFORMANCE_REPORT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/PERFORMANCE_REPORT.md) · [REGRESSION_TEST_PLAN.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/REGRESSION_TEST_PLAN.md) · [RELIABILITY_ROADMAP.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/RELIABILITY_ROADMAP.md)
- **UI/UX & Accessibility:** [UX_AUDIT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/UX_AUDIT.md) · [UI_VISUAL_AUDIT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/UI_VISUAL_AUDIT.md) · [ACCESSIBILITY_AUDIT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/ACCESSIBILITY_AUDIT.md) · [DESIGN_SYSTEM_REVIEW.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/DESIGN_SYSTEM_REVIEW.md) · [USER_WORKFLOW_ANALYSIS.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/USER_WORKFLOW_ANALYSIS.md) · [UX_IMPROVEMENT_ROADMAP.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/UX_IMPROVEMENT_ROADMAP.md)
- **Master Orchestrator:** [MASTER_AUDIT_REPORT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/MASTER_AUDIT_REPORT.md) · [MASTER_ISSUE_REGISTER.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/MASTER_ISSUE_REGISTER.md) · [PRODUCTION_READINESS_ASSESSMENT.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/PRODUCTION_READINESS_ASSESSMENT.md) · [PRIORITIZED_REMEDIATION_ROADMAP.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/PRIORITIZED_REMEDIATION_ROADMAP.md) · [RELEASE_ACCEPTANCE_CRITERIA.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/RELEASE_ACCEPTANCE_CRITERIA.md)
