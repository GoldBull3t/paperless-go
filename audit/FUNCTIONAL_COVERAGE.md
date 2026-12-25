# Functional Coverage Matrix — `paperless-go`

> **Test Environment:** `go version go1.27.2 windows/amd64`  
> **Architecture Note:** Go 1.26 single binary with SQLite WAL + FTS5, `go-chi/chi/v5`, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`, and bundled Angular v3.3.2 UI. Not Django/Python/Celery/Redis/PostgreSQL.

---

## 1. Measured Statement Coverage by Package (`go test -cover ./...`)

| Package | Coverage | Test Duration | Notes |
| :--- | :---: | :---: | :--- |
| `cmd/server` | **0.0%** | — | No test files (CLI `export`, `import`, `rename`, `sanity_check`, `doctor` untested via `cmd`) |
| `internal/consumer` | **40.1%** | 9.148s | Core ingestion, OCR, mail fetcher, similarity — major gaps |
| `internal/api` | **47.4%** | 30.507s | Largest package; many handlers tested only for happy path |
| `internal/workflow` | **52.7%** | 1.270s | Missing tests for email attachment, webhook failure, FTS sync |
| `internal/auth` | **55.6%** | 4.733s | Core auth/TOTP/rate limiter covered; edge cases remain |
| `internal/crypto` | **58.6%** | 3.079s | Encryption/integrity/shred tested; integration w/ PDF/consumer weak |
| `internal/exporter` | **58.7%** | 3.998s | Missed `customfieldinstance` schema mismatch (`QA-002`) |
| `internal/oidc` | **62.4%** | 2.105s | Missed unverified claim account-linking bug (`QA-004`) |
| `internal/vault` | **69.6%** | 6.355s | Solid unit tests; weak coverage across bulk/PDF endpoints |
| `internal/mail` | **70.5%** | 2.003s | SMTP unit tests present |
| `internal/database` | **74.0%** | 6.351s | Migrations & WAL tested |
| `internal/ai` | **74.1%** | 1.644s | Missed loop `defer` leak (`QA-026`) |
| `internal/backup` | **76.7%** | 3.588s | Snapshot & rotation covered (DB only; HTTP ZIP backup misses archive/thumbs) |
| `internal/queue` | **77.3%** | 7.193s | Missed >100 recovery cap (`QA-029`) |
| `internal/scanner` | **77.5%** | 0.693s | Missed HTTPS fallback leak & merge error drop (`QA-025`) |
| `internal/barcode` | **78.0%** | 5.408s | Separation & ASN tests present |
| `internal/compress` | **87.5%** | 2.034s | Unit-level strong; integration with SQL queries broken (`QA-007`/`009`/`010`) |
| `internal/classifier` | **87.6%** | 2.006s | Good unit coverage |
| `internal/logger` | **89.5%** | 2.423s | Good unit coverage |
| `internal/config` | **92.9%** | 2.904s | Good unit coverage |
| `internal/search` | **96.6%** | 1.134s | Query sanitizer strong; API layer ranking/fallback bugs (`QA-019`/`020`) |
| `internal/metrics` | **100.0%** | 3.697s | Full coverage |
| `internal/models` | — | — | No test files (struct definitions) |

---

## 2. Workflow Coverage & Gap Matrix

| Functional Area | Status in Code | Test Depth | Critical Gaps |
| :--- | :--- | :--- | :--- |
| Document upload & ingestion | Implemented | Medium | `EncryptionAtRest=true` breaks archive/thumb/pHash (`QA-008`); temp file leak on queue shutdown; trash duplicate check mismatch (`QA-030`) |
| Preview / Download / Thumb | Implemented | Medium | `Preview` lacks Range, `Content-Length`, and bit-rot check (`QA-048`) |
| Edit metadata / Notes / Tags | Implemented | Medium | `document_count` includes trashed/other users' docs (`QA-037`) |
| Soft-delete / Trash / Restore | Implemented | Medium | Partial success response on unauthorized IDs |
| Bulk edit (`bulk_edit`) | **Partial / Broken** | Low | `merge` causes data loss (`QA-003`); `rotate`/`delete_pages`/`edit_pdf`/`remove_password` are stubs (`QA-005`) |
| Dedicated PDF endpoints | Implemented w/ bugs | Low | Broken on encrypted files; silent HTTP 200 on failure (`QA-006`); `Merge` corrupts zstd text (`QA-007`) |
| Bulk edit objects | **Partial / Broken** | Low | `custom_fields` delete always fails (`QA-001`); `set_permissions` ignores user/group sets (`QA-038`) |
| Duplicate detection (SHA-256 + pHash + fuzzy) | Implemented | Medium | `FindFuzzyDuplicates` unquoted `NEAR` operator (`QA-028`); runs on every `GET /api/documents/{id}/` |
| Search & Autocomplete | Implemented w/ bugs | High (unit) / Low (integration) | Zstd breaks `LIKE` fallback, Autocomplete, `content__icontains` (`QA-009`/`010`); BM25 NULL ordering (`QA-019`); punctuation-only query returns all docs (`QA-020`); hardcoded empty facets (`QA-017`) |
| Share links & Bundles | **Partial** | Medium | Single links work; bundles have **no public download endpoint** (`QA-015`) |
| Users, Groups, Sessions, TOTP, OIDC | Implemented w/ bugs | Medium | Users/groups read lacks superuser check (`QA-011`); token→cookie leak (`QA-012`); OIDC email/username takeover (`QA-004`); TOTP disable needs no password/OTP (`QA-031`) |
| IMAP / OAuth2 Mail Fetcher | **Partial** | Low | Default port 993 uses StartTLS (`QA-021`); unbounded reads & ignored rule actions (`QA-022`); failed ingestion skips UID forever (`QA-023`); nil cfg deref (`QA-024`); cross-user GET leak (`QA-013`) |
| eSCL Network Scanner | Implemented w/ bugs | Medium | `altResp.Body` leak, unbounded page reads, silent page loss on merge error (`QA-025`) |
| AI / RAG (Ollama, OpenAI, Gemini) | Implemented w/ bugs | Medium | `defer resp.Body.Close()` inside loops (`QA-026`); full embedding table scan (`QA-050`) |
| Workflows & Webhooks | **Partial** | Low | `ActionEmail` drops attachments; `ActionWebhook` logs false success; SSRF incomplete; 2 action types unimplemented (`QA-027`, `QA-036`) |
| Queue & Crash Recovery | Implemented w/ bugs | Medium | >100 recovery drop & blocking enqueue (`QA-029`); hardcoded WS type (`QA-042`) |
| Backup & Exporter/Importer | **Partial / Broken** | Low | `SystemBackup` omits archive/thumbs (`QA-018`); importer schema drift (`QA-002`); missing entities & swallowed errors (`QA-032`) |
| Tasks & System Status | **Stubbed endpoints** | Low | `POST /api/tasks/run/` fake success (`QA-014`); `GET /api/status/` hardcoded timestamps (`QA-016`) |
