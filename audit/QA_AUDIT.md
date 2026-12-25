# QA & Software Reliability Audit — `paperless-go`

> **Target Repository:** `C:\Users\Bernas\.gemini\antigravity\scratch\paperless-go`  
> **Test Environment:** `go version go1.27.2 windows/amd64` (module `go 1.26.0`)  
> **Architecture Note:** `paperless-go` is a Go single-binary reimplementation of Paperless-ngx using SQLite WAL + FTS5 (`modernc.org/sqlite`), `go-chi/chi/v5`, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`, and a bundled static Angular v3.3.2 frontend. It is **not** Django/Python/Celery/Redis/PostgreSQL.

---

## 1. Executive Summary

Automated tests compile and pass (`go test -count=1 ./...`: **21/21 tested packages PASS**, 0 failures, 0 skipped tests). However, our code-level QA audit uncovered **50 findings** (**4 CRITICAL**, **14 HIGH**, **19 MEDIUM**, **13 LOW** — 43 confirmed bugs, 7 potential problems), several of which cause **silent data loss, broken core features, encryption-at-rest failures, and authorization bypasses**.

**Verdict: NOT production-ready until Phase 0 blockers in [RELIABILITY_ROADMAP.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/RELIABILITY_ROADMAP.md) are resolved.**

See the complete defect list in [BUG_REGISTER.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/BUG_REGISTER.md).

---

## 2. Critique of `AUDITORIA_PARIDADE.md` ("100.0% Parity — 67/67")

`AUDITORIA_PARIDADE.md` claims **67/67 (100.0%)** complete parity with Paperless-ngx v3.3.2 and asserts *"sem stubs ou mocks"*. **This claim is inaccurate.** Direct inspection of the code contradicts multiple "COMPLETA" entries:

| Parity ID | Claim in `AUDITORIA_PARIDADE.md` | Actual State in Code | Defect Ref |
| :--- | :--- | :--- | :--- |
| REQ-BLK-01 | `POST /api/documents/bulk_edit/` supports `rotate`, `merge`, `set_permissions`, etc. | `merge` **soft-deletes originals without merging PDFs**; `rotate`, `delete_pages`, `edit_pdf`, `remove_password` are **no-op stubs**; `set_permissions` ignores view/change user/group lists. | QA-003, QA-005, QA-038 |
| REQ-BLK-09 | `POST /api/bulk_edit_objects/` supports `delete` and `set_permissions` | Bulk delete of `custom_fields` uses non-existent column `custom_field_id` (always rolls back HTTP 500); `set_permissions` ignores `Permissions`; `All` and `Merge` fields are ignored. | QA-001, QA-038 |
| REQ-TSK-01 | `POST /api/tasks/run/` dispatches manual background tasks | **Complete stub**: inserts `status='SUCCESS'` immediately without executing any task. | QA-014 |
| REQ-CFG-04 | `GET /api/status/` reports full system status | Hardcoded `"OK"` and `"2026-10-28T12:00:00Z"` for index, classifier, and sanity check. | QA-016 |
| REQ-SRC-01 | `GET /api/search/` returns facets for `groups`, `mail_rules`, `mail_accounts` | Hardcoded empty arrays `[]interface{}{}` for all three. | QA-017 |
| REQ-SHR-02 | Share link bundles support creation, listing, and download | CRUD only — **no public access or ZIP download route exists**. | QA-015 |
| REQ-CLI-01 | Exporter/importer compatible with Paperless-ngx | `Export` omits custom field values, notes, users, groups, workflows, mail, share links; `Import` uses non-existent columns for `customfieldinstance` and swallows errors. | QA-002, QA-032 |
| REQ-MAL-04 | Full IMAP mail rule consumer | Ignores `rule.action`, `assign_tags_json`, `assign_correspondent_id`, `assign_document_type_id`, `filter_to`, `filter_body`, `maximum_age`, `stop_processing`. | QA-022 |
| REQ-WFL-03 | Workflow execution supports email, webhooks, etc. | `ActionEmail` drops attachments; `ActionWebhook` logs success before HTTP call; `ActionRemoteOcr` and `ActionApplyAiSuggestion` are unimplemented constants. | QA-027 |

---

## 3. Automated Test Suite Assessment

Measured via `go test -count=1 ./...` (1m30s wall clock) and `go test -cover ./...` (59s warm cache):
- **Inventory:** 49 `*_test.go` files, **165 `Test*` functions**, **0 `.Skip` calls**.
- **Missing test packages:** `cmd/server` (`0.0%`), `internal/models` (structs only).
- **Lowest coverage in critical packages:**
  - `internal/consumer`: **40.1%** (core ingestion, OCR, mail fetcher, similarity)
  - `internal/api`: **47.4%** (largest surface area — REST API, auth, PDF, bulk, search)
  - `internal/workflow`: **52.7%**
  - `internal/auth`: **55.6%**
  - `internal/crypto`: **58.6%**
  - `internal/exporter`: **58.7%**
- **Key gaps:**
  - Tests rarely cover **encryption-at-rest + derivative generation / PDF mutations** (missed QA-006, QA-008).
  - Tests rarely cover **zstd-compressed content** across search/autocomplete/merge/`content__icontains` (missed QA-007, QA-009, QA-010).
  - **Superficial parity tests** pass against stubs (`POST /api/tasks/run/`, `GET /api/status/`, `bulk_edit` PDF ops) without asserting real side effects.
  - **No `-race` or Linux CI execution** confirmed in this audit environment (`windows/amd64` only).

---

## 4. Production Blockers (Must Fix Before Go-Live)

1. **QA-001** (`internal/api/handler_bulk.go:164`) — Bulk delete of `custom_fields` always fails with `no such column: custom_field_id`.
2. **QA-002** (`internal/exporter/exporter.go:472`) — Importer fails silently on `customfieldinstance` due to wrong column names.
3. **QA-003** (`internal/api/handler_documents_bulk.go:354-370`) — `bulk_edit` `merge` soft-deletes originals without merging PDFs (**data loss**).
4. **QA-004** (`internal/api/handler_auth.go:1089`) — OIDC auto-linking matches unverified email/username (**account takeover risk**).
5. **QA-006 & QA-008** (`handler_documents_pdf.go`, `consumer.go:489-504`) — Encryption at rest breaks OCR/archive/thumbnails and PDF mutations.
6. **QA-007, QA-009, QA-010** (`handler_documents_pdf.go:118`, `handler_search.go:117,552`, `handler_documents.go:349`) — Zstd compression breaks `Merge`, `Autocomplete`, `Search` fallback, and `content__icontains`.
7. **QA-011, QA-012, QA-013** (`handler_users.go`, `middleware.go:57`, `handler_mail.go:97,336,460`) — Authorization gaps and static `auth_token` leakage into `sessionid` cookie.
8. **QA-018** (`handler_documents.go:2559`) — `SystemBackup` omits `documents/archive` and `documents/thumbnails`.

---

## 5. Audit Deliverables

1. [QA_AUDIT.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/QA_AUDIT.md) — Executive summary & parity critique (this document)
2. [BUG_REGISTER.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/BUG_REGISTER.md) — 50 findings (`QA-001`–`QA-050`) with evidence and fixes
3. [FUNCTIONAL_COVERAGE.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/FUNCTIONAL_COVERAGE.md) — Workflow & package test coverage matrix
4. [PERFORMANCE_REPORT.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/PERFORMANCE_REPORT.md) — Static performance/reliability hotspots & measured test timings
5. [REGRESSION_TEST_PLAN.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/REGRESSION_TEST_PLAN.md) — Prioritized `go test`, Playwright E2E, and chaos plan
6. [RELIABILITY_ROADMAP.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/RELIABILITY_ROADMAP.md) — Phased remediation roadmap
