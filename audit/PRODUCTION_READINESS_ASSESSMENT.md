# PRODUCTION READINESS ASSESSMENT — `paperless-go`

**Assessment Date:** 2026-12-25  
**Overall Status:** **FAIL (NOT PRODUCTION-READY)**  
**Production Readiness Gate Score:** **0 / 10**

---

## 1. Domain-by-Domain Readiness Matrix

| Dimension | Status | Evidence Summary | Primary Blockers |
|---|---|---|---|
| **Security (AuthN / AuthZ)** | 🔴 FAIL | `SEC-001`, `SEC-003`/`QA-004`, `SEC-004`, `SEC-009` | Cross-user Vault unlock; OIDC unverified auto-link; Mail/User IDOR |
| **Security (Upload / XSS / SSRF)** | 🔴 FAIL | `SEC-002`, `SEC-007`, `SEC-008`, `SEC-013`/`UX-003` | eSCL SSRF; stored XSS via inline preview; DOM XSS on `/scan` |
| **Data Integrity & Crypto** | 🔴 FAIL | `QA-003`, `BE-001`/`QA-001`, `QA-002`, `SEC-005`, `SEC-006`, `BE-002`, `QA-006`, `QA-008` | `bulk_edit merge` data loss; wrong `custom_field_id` column; swallowed crypto errors; no thumbnail shred; OCR/PDF ops on encrypted files |
| **Backup & Disaster Recovery** | 🔴 FAIL | `BE-004`/`QA-018` | Scheduled backup omits `media/`; manual omits `archive/`/`thumbnails/`; `.secret_key` omitted; no restore test verified |
| **Backend Reliability & Queue** | 🟠 PARTIAL | `BE-003`, `QA-029`, `BE-005`/`QA-026` | Non-persistent HTTP ingestion queue; `defer resp.Body.Close()` in loops; `cmd/server` 0.0% test coverage |
| **Functional Parity** | 🟠 PARTIAL | Refutes `AUDITORIA_PARIDADE.md` 100% claim | Stubs in `bulk_edit`, `/api/tasks/run/`, `/api/status/`, search facets, share link bundle downloads |
| **Performance & Search** | 🟠 PARTIAL | `QA-009`, `QA-010`, `QA-019`, `QA-035` | `LIKE` on zstd-compressed `content`; full-table decompression on `/api/statistics/`; NULL BM25 sorting bug |
| **UI / UX & Accessibility** | 🔴 FAIL | `UX-001`–`UX-010` | Broken JS rendered on `/scan`; 1.01:1 dark-mode contrast; contrast failures; missing ARIA/landmarks; fragmented two-UI navigation |
| **Deployment & Containers** | 🟡 WARN | `Dockerfile` uses non-root `appuser`, multi-stage Go build | No `gosec`/`govulncheck`/`trivy`/`gitleaks` in CI; `docker-compose.yml` uses placeholder key (rejected at runtime) |
| **Observability & Audit Logs** | 🟡 WARN | `slog` + Prometheus `/metrics` exist | `/metrics` unauthenticated (`SEC-014`); fake `SUCCESS` rows in `/api/tasks/run/` |
| **Upstream Maintainability** | 🟠 PARTIAL | Prebuilt `web/static/frontend/` without `src-ui/` | Cannot patch Angular UI bugs or CVEs from source; custom pages embedded as raw Go string literals |
| **Documentation Accuracy** | 🔴 FAIL | `AUDITORIA_PARIDADE.md` & `VAULT_SECURITY_MODEL.md:82` | Claims 100% parity (false) and thumbnail shredding (unimplemented) |

---

## 2. Production Readiness Gate Checklist (0 / 10)

| # | Gate Criterion | Status | Evidence / Blocker |
|---|---|---|---|
| 1 | Zero unresolved CRITICAL or HIGH vulnerabilities after independent validation | `[ ]` FAIL | 7 CRITICAL + 18 HIGH consolidated open issues |
| 2 | Authorization tests covering all document access types | `[ ]` FAIL | Vault cross-user (`SEC-001`), Mail IDOR (`SEC-004`), Users/Groups (`QA-011`) open |
| 3 | Backup recovery tests completed via real restores | `[ ]` FAIL | Backups incomplete (`BE-004`/`QA-018`); no end-to-end restore test including `media/` & `.secret_key` |
| 4 | Database & file integrity tests verified | `[ ]` FAIL | `bulk_edit merge` data loss (`QA-003`), `custom_field_id` bug (`BE-001`), OCR on encrypted files (`QA-008`) |
| 5 | Core workflows covered by automated tests | `[ ]` FAIL | `cmd/server` 0.0%, `internal/consumer` 40.1%, `internal/api` 47.4%; no Playwright E2E |
| 6 | Zero known CRITICAL or HIGH bugs | `[ ]` FAIL | 4 CRITICAL + 14 HIGH confirmed QA bugs open |
| 7 | Worker, queue, and document-processing failure tests | `[ ]` FAIL | Non-persistent `q.Enqueue()` (`BE-003`); no crash-recovery test for HTTP ingestion |
| 8 | Accessibility & responsiveness validation (WCAG 2.2 AA) | `[ ]` FAIL | OS dark mode 1.01:1 (`UX-002`), light-mode contrast 1.63:1–1.92:1 (`UX-005`), missing ARIA/labels (`UX-008`) |
| 9 | Logs free of credentials or confidential content | `[ ]` FAIL | No automated secret/PII log-scrubbing test or `gitleaks` CI gate verified |
| 10 | Documented upgrade & rollback procedure | `[ ]` FAIL | Missing rollback runbook for SQLite migrations + bundled Angular frontend updates |

---

## 3. Tooling Mapping (Prompt vs. Go Stack)

| Prompt Tool | Applicable? | Recommended `paperless-go` Equivalent | Status in Current CI (`.github/workflows/docker.yml`) |
|---|---|---|---|
| Bandit | No (Python) | **`gosec`** + `go vet ./...` | Only `go vet` present |
| Semgrep | Yes | **Semgrep** (Go + JS + Dockerfile rules) | Not configured |
| Gitleaks | Yes | **Gitleaks** | Not configured |
| `pip-audit` | No (Python) | **`govulncheck ./...`** | Not configured |
| OWASP ZAP | Yes | **OWASP ZAP** (baseline + OpenAPI scan) | Not configured |
| Playwright | Yes | **Playwright** (E2E against running binary) | Not configured |
| `pytest` | No (Python) | **`go test -race -count=1 ./...`** | `go test -count=1 ./...` (no `-race`, no coverage gate) |
| `axe-core` | Yes | **`@axe-core/playwright`** | Not configured |
| Trivy | Yes | **Trivy** (fs + Docker image scan) | Not configured |
