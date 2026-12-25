# Backend & Architecture Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Target:** Go 1.26 Backend (`cmd/server/`, `internal/*`) + SQLite WAL + FTS5

---

## 1. Architecture Overview

```text
cmd/server/main.go
  ├── config.Load()              -> Env vars + .secret_key generation
  ├── database.Open()            -> SQLite WAL + foreign_keys(ON) + 9 versioned migrations + FTS5
  ├── auth.Service               -> bcrypt, user_sessions (SHA-256), TOTP, rate limiter
  ├── backup.Manager             -> Periodic VACUUM INTO (DB only — see BE-001)
  ├── queue.Queue                -> Buffered channel (cap 100) + Goroutine workers + SQLite DLQ
  ├── consumer.Consumer          -> PDF/Office/OCR/Barcode/pHash/Classifier/Workflow pipeline
  ├── consumer.Watcher           -> Consume directory polling
  ├── consumer.MailFetcher       -> IMAPS polling + OAuth2 XOAUTH2
  └── api.NewRouter()            -> Chi v5 router, CORS, Auth, CSRF, SecurityHeaders, WS Hub, Angular SPA
```

**Strengths:**
- Clean single-binary architecture with zero external Redis/Celery/PostgreSQL dependencies.
- Versioned migrations (`0001`–`0009`), `PRAGMA quick_check(10)` on startup, `PRAGMA foreign_keys(ON)`, WAL mode with `busy_timeout(5000)`, periodic `wal_checkpoint(PASSIVE)` and `PRAGMA optimize`.
- `WithTx()` helper with jittered backoff retry on `SQLITE_BUSY` and panic-safe rollback.
- Crash recovery for persisted tasks (`RecoverInterruptedTasks`).
- `go vet ./...` clean; all 21 Go test packages pass.

---

## 2. Data Integrity, Loss & Corruption Risks

| ID | Severity | File & Lines | Issue | Impact |
| :--- | :--- | :--- | :--- | :--- |
| **BE-001** | **HIGH** | `internal/backup/manager.go:25-45`; `internal/api/handler_documents.go:2705-2745` | Automated backup (`CreateSnapshot`) only saves `paperless.db` and **omits all media files**. On-demand `SystemBackup` only zips `paperless.db` + `originals/`, omitting `archive/`, `thumbnails/`, and encryption key recovery notice. | Catastrophic document loss on disk failure or incomplete restore. |
| **BE-002** | **HIGH** | `internal/vault/vault.go:635-668` | `RotateVaultKey()` ignores errors from `crypto.EncryptVaultFile`, still shreds `tmpDecrypted`, updates `vault_key_version`, replaces `v.vmek`, and **never re-wraps `recovery_wrapped_key_hex`**. | Permanent document corruption/unrecoverability on rotation error or emergency recovery. |
| **BE-003** | **HIGH** | `internal/vault/vault.go:718-765` | `ToggleDocument()` ignores errors from `EncryptVaultFile`/`DecryptVaultFile` and still flips `is_vault` in SQLite. Also never shreds pre-existing plaintext thumbnails (contradicts `docs/VAULT_SECURITY_MODEL.md`). | DB state diverges from disk encryption state; plaintext thumbnail remains on disk. |
| **BE-004** | **HIGH** | `internal/api/handler_documents_pdf.go:115-142` | `Merge()` concatenates `content = content || '\n\n' || ?` directly in SQL even when `content` is `zstd:` compressed, and soft-deletes source documents even if `MergePDFs` failed or was skipped. | Corrupts compressed text blob; silently loses source documents on failed merge. |
| **BE-005** | **HIGH** | `internal/api/handler_documents_bulk.go:357-405` | `BulkEdit` `merge` only bumps `modified` without merging PDFs yet still soft-deletes secondary docs when `delete_originals: true`. `rotate`, `delete_pages`, `edit_pdf`, and `remove_password` are no-op stubs returning `"OK"`. | Silent data loss and false-success responses. |
| **BE-006** | **HIGH** | `internal/api/handler_documents_pdf.go:60-270` | `Rotate`, `Merge`, `EditPDF`, `RemovePassword` run `pdfcpu` directly against on-disk paths without decrypting/re-encrypting files when `PAPERLESS_ENCRYPTION_AT_REST=true` or `is_vault=1`. | Fails or corrupts encrypted/vault documents; ignores errors and returns `"OK"`. |
| **BE-007** | **MEDIUM** | `internal/workflow/engine.go:119-127` | When a workflow renames a document whose `content` is `zstd:` compressed, migration `0009` trigger guard (`substr(new.content, 1, 5) != 'zstd:'`) skips updating `documents_fts`. | FTS5 search index becomes stale on title updates for compressed documents. |
| **BE-008** | **MEDIUM** | `internal/api/handler_documents_bulk.go:395-415` | `BulkEdit` `reprocess` runs `ExtractText` / `GenerateThumbnail` on locked vault files without checking `is_vault`. | Potential overwrite or plaintext thumbnail generation for vault docs. |
| **BE-009** | **MEDIUM** | `internal/api/handler_documents_trash.go:95-190` | `TrashAction` (`restore` / `empty`) does not check `is_vault` lock status before deleting/restoring. | Locked vault docs can be purged permanently. |

---

## 3. Concurrency, Transactions & Queue Reliability

- **BE-010 (MEDIUM) — Unretried Direct Writes on SQLite WAL:** Most handlers execute `db.Exec(...)` directly instead of `db.WithTx(...)`. Under concurrent uploads/edits, `SQLITE_BUSY` errors beyond `busy_timeout(5000)` fail without retry, and many errors are silently discarded (`_, _ = h.db.Exec(...)`).
- **BE-011 (MEDIUM) — Queue Backpressure & Goroutine Leak:** `internal/queue/queue.go:54` uses a fixed buffered channel of 100 (`make(chan TaskPayload, 100)`). If 100+ tasks enqueue faster than OCR workers drain them, HTTP upload handlers block indefinitely. On 15-minute task timeout (`line 277`), legacy `p.Execute` goroutines ignore `taskCtx` and leak until process exit.
- **BE-012 (MEDIUM) — WebSocket Hub Mutex Held During Network I/O:** `internal/api/handler_websocket.go:113-131` holds `h.mu.Lock()` while calling `conn.WriteMessage` with no write deadline across all clients. One slow/stalled client stalls broadcasts globally.
- **BE-013 (LOW) — `auth.EnsureAdminUser` Hardcoded IDs:** `internal/auth/auth.go:95-106` inserts `ui_settings` for `user_id = 1` and `saved_views` for `owner_id = 1` instead of using `res.LastInsertId()`.
- **BE-014 (LOW) — Unbounded `mfaChallenges` Map:** `internal/api/handler_auth.go:252` never evicts expired MFA challenge tokens unless redeemed.

---

## 4. Database Query Efficiency & Performance Bottlenecks

- **BE-015 (HIGH) — Full Table ID Scan in `DocumentsHandler.List`:** `internal/api/handler_documents.go:425-445` runs an unpaginated `SELECT d.id ...` for every request just to compute `totalCount` and populate `all: [...]`. On 50k–100k documents, this consumes excessive CPU, SQLite read locks, and JSON payload bandwidth on every page load.
- **BE-016 (MEDIUM) — Broken `content__icontains` on Compressed Documents:** `internal/api/handler_documents.go:366` runs SQL `LIKE` against `d.content`, which misses matches in `zstd:`-compressed documents.
- **BE-017 (MEDIUM) — UTF-8 Byte Slicing in Global Search:** `internal/api/handler_search.go:183` truncates `docs[i].Content[:100]` by byte index rather than runes, splitting multi-byte UTF-8 characters (`ç`, `ã`, `é`).
- **BE-018 (LOW) — Inconsistent `TagsHandler.Get` Document Count:** `internal/api/handler_tags.go:149` counts deleted and unauthorized documents, whereas `TagsHandler.List` filters by `deleted_at IS NULL` and `owner_id`.
- **BE-019 (LOW) — Silent Error Suppression:** Widespread `_, _ = h.db.Exec(...)` and `_, _ = json.NewEncoder(w).Encode(...)` hide DB constraint violations and disk write failures from operators and clients.

---

## 5. Error Handling & API Consistency

- Multiple endpoints return plain text via `http.Error(...)` instead of JSON (`{"detail": "..."}`), and some pass JSON strings to `http.Error` which sets `Content-Type: text/plain; charset=utf-8` (e.g., `handler_vault.go:36`, `handler_auth.go:696`).
- Raw internal errors (`err.Error()`) are echoed to clients in several endpoints (`handler_documents.go:1750`, `handler_mail.go:195`, `handler_auth.go:1023`).
