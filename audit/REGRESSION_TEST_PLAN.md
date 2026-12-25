# Regression Test Plan — `paperless-go`

> **Architecture Note:** `paperless-go` is a Go 1.26 single-binary application backed by SQLite WAL + FTS5 (`modernc.org/sqlite`), `go-chi/chi/v5`, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`, and the static Angular v3.3.2 frontend. Regression suites must target Go tests (`go test`), HTTP/WebSocket integration tests, and browser E2E tests (Playwright) against the compiled binary — **not** Django/pytest/Celery.

---

## 1. Priority Tiers

- **P0 (Release Blockers):** Must pass before any production deployment. Covers data integrity, encryption at rest, authentication/authorization, and known CRITICAL/HIGH bugs.
- **P1 (Core Functional & Parity):** Covers search accuracy, IMAP/SMTP, workflows, backup/restore, queue recovery, and Angular frontend contracts.
- **P2 (Performance, Chaos & Edge Cases):** Covers concurrency, large files, malformed inputs, SSRF, and soak testing.

---

## 2. Go Unit & Integration Tests (`go test`)

### P0 — Critical Bug Regressions & Security
| Test ID | Package | Scenario | Maps to Bug |
| :--- | :--- | :--- | :--- |
| RT-001 | `internal/api` | `POST /api/bulk_edit_objects/` deleting `custom_fields` removes field & `document_custom_fields` rows atomically; non-admin gets 403 | QA-001, QA-049 |
| RT-002 | `internal/exporter` | Import `manifest.json` with `documents.customfieldinstance` round-trips value into `document_custom_fields` (`field_id`, `value_text`) | QA-002, QA-032 |
| RT-003 | `internal/api` | `POST /api/documents/bulk_edit/` with `method: "merge"` actually merges PDF pages and text before soft-deleting originals | QA-003 |
| RT-004 | `internal/api` | `POST /api/documents/bulk_edit/` for `rotate`, `delete_pages`, `edit_pdf`, `remove_password` mutates real PDF bytes & updates checksum/page_count | QA-005 |
| RT-005 | `internal/api` | OIDC callback rejects unverified email/username collision with existing local user and empty `sub` | QA-004 |
| RT-006 | `internal/api` | Token-authenticated requests do not set `sessionid` cookie to static `auth_token` | QA-012 |
| RT-007 | `internal/api` | Non-admin user receives 403 on `GET /api/users/`, `/api/groups/`, other user's `/api/mail_accounts/{id}/`, `/api/mail_rules/{id}/`, and cannot reassign `owner` | QA-011, QA-013 |
| RT-008 | `internal/consumer` | Ingest PDF/image with `EncryptionAtRest=true`; verify thumbnail, PDF/A archive, and `phash` are produced and readable after decrypt | QA-008 |
| RT-009 | `internal/api` | PDF mutation endpoints (`rotate`, `merge`, `edit_pdf`, `remove_password`) succeed with `EncryptionAtRest=true` and return 4xx/5xx (no success history) on bad password/corrupt PDF | QA-006 |
| RT-010 | `internal/api` | `POST /api/documents/merge/` decompresses zstd `content`, merges plaintext, recompresses, and updates `documents_fts` | QA-007 |

### P1 — Search, Parity, Mail, Backup, Queue
| Test ID | Package | Scenario | Maps to Bug |
| :--- | :--- | :--- | :--- |
| RT-011 | `internal/api` | `GET /api/search/autocomplete/` and `GET /api/documents/?content__icontains=...` match text inside zstd-compressed documents | QA-009, QA-010 |
| RT-012 | `internal/api` | `GET /api/search/` ranks exact FTS5 match above `LIKE`/semantic fallback (`NULL` BM25) | QA-019 |
| RT-013 | `internal/api` | `GET /api/documents/?query=---` returns 0 results (not full document list) | QA-020 |
| RT-014 | `internal/api` | `GET /api/search/` returns matching `groups`, `mail_accounts`, and `mail_rules` facets | QA-017 |
| RT-015 | `internal/api` | `GET /api/system/backup/` ZIP contains `paperless.db`, `documents/originals`, `documents/archive`, and `documents/thumbnails` | QA-018 |
| RT-016 | `internal/api` | `POST /api/tasks/run/` executes real background task and transitions `PENDING` → `STARTED` → `SUCCESS`/`FAILURE`; non-admin gets 403 | QA-014 |
| RT-017 | `internal/api` | `GET /api/status/` updates timestamps after real index/classifier/sanity task execution | QA-016 |
| RT-018 | `internal/api` | Share link bundle public endpoint downloads ZIP containing bundled docs; respects expiration and vault lock | QA-015 |
| RT-019 | `internal/consumer` | `FindFuzzyDuplicates` with content containing `"near"`, `"and"`, `"or"`, `"not"` does not trigger FTS5 syntax error | QA-028 |
| RT-020 | `internal/consumer` | `MailFetcher` with oversized body, failing consumer, and OAuth2 with `nil` config handles errors safely without dropping UID silently | QA-022, QA-023, QA-024 |
| RT-021 | `internal/scanner` | Mock eSCL server returning 500 on HTTPS fallback, multi-page ADF with corrupt page 2 returns error (does not silently drop pages) | QA-025 |
| RT-022 | `internal/queue` | Restart recovery with >150 `PENDING` tasks executes all 150+ tasks without dropping past channel cap of 100 | QA-029 |
| RT-023 | `internal/api` | `DELETE /api/profile/totp/` requires current password or valid OTP code | QA-031 |
| RT-024 | `internal/workflow` | `ActionEmail` attaches document; `ActionWebhook` blocks RFC1918/loopback targets and logs real HTTP result | QA-027, QA-036 |
| RT-025 | `cmd/server` | Add CLI smoke tests for `export`, `import --dry-run`, `sanity_check`, `rename`, and `doctor` | Coverage gap |

### P2 — Race Detector, Edge Cases, Portability
- Run `go test -race -count=1 ./...` in CI on **both Linux (Docker/Ubuntu) and Windows** runners (currently verified only on `windows/amd64` without `-race`).
- Test unusual filenames (Unicode accents, spaces, quotes, 200-char names, no extension, double extensions).
- Test long metadata strings (10KB titles/notes) and empty database cold start.
- Test concurrent uploads + searches + bulk edits (10+ goroutines) asserting zero `SQLITE_BUSY` failures.

---

## 3. End-to-End Browser Tests (Playwright)

Run against a freshly compiled `paperless-go` binary serving the bundled Angular v3.3.2 UI:
1. **Auth & Session Flow:** Login → TOTP setup → logout → verify cookie revoked → re-login with TOTP & recovery code.
2. **Document Lifecycle:** Upload PDF → wait for WebSocket `SUCCESS` → edit title/tags/correspondent → preview → download → soft-delete to trash → restore → permanently delete.
3. **Bulk Actions UI:** Select 2+ PDFs → rotate 90° → verify visual change → merge → verify page count → bulk delete custom field.
4. **Search & Filtering UI:** Full-text query with accents/quotes → autocomplete suggestions → `content__icontains` filter → empty punctuation query.
5. **Global Search & Admin:** Search for group/mail account name → verify facet appears → switch to non-admin user and verify Users/Groups/Config pages are denied.
6. **Share Links & Bundles:** Create single share link (verify public preview & expiry) and bundle share link (verify download).

---

## 4. Failure-Injection & Chaos Scenarios

| Scenario | Injection Method | Expected Behavior |
| :--- | :--- | :--- |
| Worker crash mid-OCR | `SIGKILL` server while task is `STARTED` | Restart recovers task up to `max_attempts`, then moves to DLQ |
| Disk full during upload/backup | Mount small tmpfs (10MB) for `MEDIA_DIR` / `BACKUP_DIR` | Clean 500 error, no partial DB row committed, no orphaned temp file |
| Corrupted PDF / encrypted PDF | Upload truncated PDF & password-protected PDF | Task marked `FAILURE` with clear message, moved to `.failed/`, no panic |
| Bit-rot on disk | Flip 1 byte in original file on disk | `Download` returns 409 Conflict; `/api/system/integrity/` flags `CORRUPTED` |
| Hung external AI / IMAP / eSCL | Mock HTTP/TCP server sleeping > timeout | Request/poll cancels cleanly within timeout; worker pool stays responsive |
| SQLite lock contention | External writer holding `BEGIN IMMEDIATE` lock | `WithTx` retries with backoff up to 5s busy timeout; recovers cleanly |
