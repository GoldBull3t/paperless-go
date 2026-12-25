# Reliability Roadmap — `paperless-go`

> **Architecture Note:** Tailored specifically for `paperless-go` (Go 1.26 single binary, SQLite WAL + FTS5, `go-chi/chi/v5`, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`, Angular v3.3.2).

---

## Phase 0 — Immediate Blockers (Week 1)
**Goal:** Eliminate data loss, broken core mutations, and high-severity security bugs before any production use.

1. **Fix `document_custom_fields` schema drift** (`QA-001`, `QA-002`): align `handler_bulk.go` and `exporter.go` to `field_id` / `value_text`.
2. **Fix `bulk_edit` silent data loss & no-ops** (`QA-003`, `QA-005`): delegate `merge`, `rotate`, `delete_pages`, `edit_pdf`, and `remove_password` to a single shared PDF service layer.
3. **Fix encryption-at-rest ordering** (`QA-008`, `QA-006`): generate archive/thumbnails before encrypting originals; add decrypt-temp → mutate → re-encrypt wrapper for PDF endpoints; propagate errors before logging history.
4. **Fix zstd content corruption & search regressions** (`QA-007`, `QA-009`, `QA-010`, `QA-019`, `QA-020`): decompress/recompress in `Merge`, route `content__icontains`/Autocomplete/Search fallback through FTS5 + decompression, fix BM25 NULL ordering and empty-query behavior.
5. **Close authentication & authorization gaps** (`QA-004`, `QA-011`, `QA-012`, `QA-013`, `QA-031`, `QA-041`, `QA-049`): tighten OIDC auto-linking, enforce `requireSuperuser`/ownership on users/groups/mail/tasks/custom_fields, stop setting `sessionid` to static `auth_token`, require password/OTP on TOTP disable.

**Exit Criteria:** All P0 regression tests (`RT-001` through `RT-010`) pass under `go test -race`.

---

## Phase 1 — Parity Honesty & Operational Integrity (Weeks 2–3)
**Goal:** Replace remaining stubs/hardcoded responses and make backups, mail, and exports trustworthy.

1. **Real task runner & live `/api/status/`** (`QA-014`, `QA-016`): wire `POST /api/tasks/run/` to actual queue handlers (`train_classifier`, `sanity_check`, `index_optimize`); persist last-run timestamps and errors.
2. **Complete backup/restore & exporter** (`QA-018`, `QA-032`): include `archive` and `thumbnails` in `SystemBackup`; export notes, custom field values, users, groups, workflows, mail, and share links; stop swallowing import errors; decompress before FTS5 insert.
3. **Complete global search facets & share link bundles** (`QA-015`, `QA-017`): query `groups`, `mail_rules`, `mail_accounts` in global search; implement public bundle ZIP/HTML route.
4. **Fix `MailFetcher` reliability** (`QA-021`, `QA-022`, `QA-023`, `QA-024`, `QA-039`): fix default `imap_security=3` for port 993, cap email body reads, add dial timeouts, implement rule actions & metadata assignment, record failures accurately, remove plaintext credential fallback.
5. **Update `AUDITORIA_PARIDADE.md`** to reflect verified reality rather than an unsubstantiated 100.0% claim.

**Exit Criteria:** All P1 regression tests (`RT-011` through `RT-025`) pass on Linux and Windows.

---

## Phase 2 — Performance, Resource Safety & Hardening (Weeks 4–6)
**Goal:** Eliminate OOM vectors, leaks, and scaling bottlenecks.

1. **Bounded memory & streaming I/O** (`QA-025`, `QA-026`, `QA-033`, `QA-034`, `QA-046`): fix `defer resp.Body.Close()` inside loops, close `altResp.Body`, apply `io.LimitReader` on eSCL/IMAP/AI error bodies, replace `os.ReadFile` in metadata extraction and `io.ReadAll` in bulk email.
2. **Eliminate hot-path full-table scans** (`QA-035`, `QA-050`): persist `character_count` column on `documents`; filter embeddings by `deleted_at`/`owner_id` (or adopt compact binary float32 BLOB + ANN/cache).
3. **DB-backed queue dispatcher** (`QA-029`, `QA-042`, `QA-044`, `QA-045`): replace fixed 100-slot startup recovery channel with polling loop; broadcast true task types; debounce classifier retraining with singleflight/timer.
4. **SSRF & HTTP hardening** (`QA-036`, `QA-047`, `QA-048`): IP-range dialer validation for webhooks (and configurable LAN policy for eSCL), constant-time CSRF compare, Range/Content-Length/integrity check on `Preview`.
5. **Consistent counts & REST hygiene** (`QA-037`, `QA-038`, `QA-040`, `QA-043`): filter `document_count` by `deleted_at IS NULL` and owner; derive `email_enabled`/`ai_enabled` from real config; remove DB insert from `GET /api/config/`.

---

## Phase 3 — Continuous Verification & Observability (Ongoing)
1. **CI Pipeline Enhancements:** Add Linux + Windows matrix, `go test -race -cover`, `go vet`, `govulncheck`, and `cmd/server` CLI tests.
2. **Playwright E2E Suite:** Automated nightly run against Docker image with bundled Angular v3.3.2 frontend.
3. **Load & Soak Testing:** Benchmark with 10,000+ synthetic documents, measure p95/p99 latency on `/api/documents/`, `/api/search/`, `/api/statistics/`, and track SQLite WAL checkpoint duration & busy-retry counts via `/metrics`.
