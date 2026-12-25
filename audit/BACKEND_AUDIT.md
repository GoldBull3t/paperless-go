# Backend Architecture & Reliability Audit — `paperless-go`

**Repository:** `C:\Users\Bernas\.gemini\antigravity\scratch\paperless-go`  
**Audit Date:** 2026-12-25  
**Stack:** Go 1.26 (`go-chi/chi/v5`, `modernc.org/sqlite` WAL + FTS5, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`)  
**Note on Requested Stack:** Unlike upstream Paperless-ngx (Django/Python/Redis/Celery/PostgreSQL), `paperless-go` is a single-binary Go + embedded SQLite architecture with an in-process worker channel queue.

---

## 1. Architecture Assessment

### Strengths
- Clean separation of packages (`cmd/server`, `internal/api`, `internal/auth`, `internal/vault`, `internal/crypto`, `internal/consumer`, `internal/database`, `internal/queue`, `internal/backup`, `internal/workflow`, `internal/ai`, `internal/scanner`).
- SQLite runs in WAL mode with `foreign_keys(ON)`, `busy_timeout(5000)`, startup `PRAGMA quick_check(10)`, and hourly `wal_checkpoint(PASSIVE)` + `PRAGMA optimize`.
- Good batch-loading helpers (`batchLoadDocTagsAndFields` in `handler_documents.go:2368`, `batchLoadUserAccess` in `handler_users.go:111`) avoid obvious N+1 queries on document and user list endpoints.
- Graceful shutdown wired with `rootCancel()`, `srv.Shutdown(ctx)`, `taskQueue.Close()`, `watcher.Stop()`, and `mailFetcher.Stop()`.
- Structured logging via `log/slog` (`internal/logger/logger.go`).

### Key Weaknesses
- Dual enqueue path (`Enqueue` vs `EnqueuePersistent`) leaves HTTP-submitted tasks unrecoverable across restarts.
- Backup strategy (`backup/manager.go` and `SystemBackup`) is incomplete relative to full disaster recovery (`media/` and `data/.secret_key`).
- Error swallowing in Vault crypto file operations creates risk of silent DB/disk state divergence.
- Schema lacks several critical uniqueness constraints and secondary indexes.

---

## 2. Detailed Backend Findings (`BE-001` – `BE-012`)

### `BE-001` — Wrong Column Name Breaks Bulk Custom Field Deletion
- **Severity:** HIGH
- **Classification:** Confirmed bug
- **Affected Files & Lines:** `internal/api/handler_bulk.go:169` vs `internal/database/schema.go:175`
- **Details:** `BulkEditObjects` runs:
  ```sql
  DELETE FROM document_custom_fields WHERE custom_field_id = ?
  ```
  The schema defines the column as `field_id`, not `custom_field_id`. Calling `POST /api/bulk_edit_objects/` with `object_type: "custom_fields"` and `operation: "delete"` always fails with a SQLite error and rolls back the transaction.
- **Remediation:** Change `custom_field_id` to `field_id` in `handler_bulk.go:169` and add a regression test.

---

### `BE-002` — Swallowed Crypto I/O Errors in Vault Key Rotation & Toggle
- **Severity:** HIGH
- **Classification:** Confirmed reliability gap
- **Affected Files & Lines:** `internal/vault/vault.go:647-663`, `731-764`
- **Details:** `RotateVaultKey()` and `ToggleDocument()` discard return errors from `crypto.EncryptVaultFile`, `crypto.DecryptVaultFile`, and `crypto.ShredFile` (`_ = ...`).
  - If `EncryptVaultFile` fails during `RotateVaultKey` after decrypting to `.rekey_tmp`, `ShredFile` runs on the temp file while the database advances `key_version` and `wrapped_key_hex` to `newVMEK`, leaving the document encrypted under `oldVMEK` (or lost).
  - If `EncryptVaultFile` fails during `ToggleDocument`, the DB still sets `is_vault = 1` while the file remains plaintext on disk.
- **Remediation:** Check and propagate every crypto and filesystem error. Perform rotation with a journal/rollback or copy-verify-swap protocol before updating `vault_config.wrapped_key_hex`.

---

### `BE-003` — Non-Persistent Queue Path Drops HTTP Tasks on Restart
- **Severity:** HIGH
- **Classification:** Confirmed reliability gap
- **Affected Files & Lines:** `internal/queue/queue.go:75-136`, `180-221`; `internal/api/handler_documents.go:1388`, `1558`, `873`; `internal/api/handler_scan.go:265`
- **Details:** Although `queue.go` implements `EnqueuePersistent()` and `RecoverInterruptedTasks()`, the HTTP handlers (`PostDocument`, `PostDocumentWebhook`, `ReprocessDocuments`, `TriggerScan`) all call legacy `q.Enqueue()`, which stores no `payload_json`. On server restart, `RecoverInterruptedTasks()` marks these tasks as permanently failed in DLQ (`handler missing` / `exceeded max retries`).
- **Remediation:** Migrate all ingestion entry points to `EnqueuePersistent()` using stable staging files inside `data/staging/`.

---

### `BE-004` — Incomplete Automated & Manual Backups
- **Severity:** HIGH
- **Classification:** Confirmed data-loss/backup gap
- **Affected Files & Lines:** `internal/backup/manager.go:25-44`; `internal/api/handler_documents.go:2690-2716`
- **Details:**
  - Scheduled backups (`backup/manager.go`) snapshot only SQLite `paperless.db`, omitting `media/` documents completely.
  - Manual `GET /api/system/backup/` archives `paperless.db` and `documents/originals/`, omitting `documents/archive/` and `documents/thumbnails/`.
  - Neither backs up `data/.secret_key` (required to decrypt `PPLX:ENC:*` files and `mail_accounts` encrypted passwords if `PAPERLESS_SECRET_KEY` is auto-generated).
- **Remediation:** Document and/or implement full backup bundles including `paperless.db`, `documents/originals/`, `documents/archive/`, and optional encrypted key backup guidance for `data/.secret_key`.

---

### `BE-005` — HTTP Response Body / Connection Leak in AI Embedding Loops
- **Severity:** MEDIUM
- **Classification:** Confirmed bug
- **Affected Files & Lines:** `internal/ai/provider.go:206` (`OllamaProvider.Embed`), `internal/ai/provider.go:449` (`GeminiProvider.Embed`)
- **Details:** Both methods place `defer resp.Body.Close()` inside a `for _, text := range texts` loop. Connections remain open until the entire loop finishes, risking FD exhaustion on large batches.
- **Remediation:** Extract per-item request execution into a helper function or call `resp.Body.Close()` explicitly at the end of each loop iteration.

---

### `BE-006` — Non-Atomic Schema Migrations & Partial `SQLITE_BUSY` Retry
- **Severity:** MEDIUM
- **Classification:** Confirmed reliability/concurrency gap
- **Affected Files & Lines:** `internal/database/db.go:97-117`, `240-360`
- **Details:**
  - `migrate()` runs each migration's DDL and records it in `schema_migrations` without wrapping both inside a transaction. A mid-migration failure can leave the DB partially migrated without a version record.
  - `WithTx()` retries `BeginTx` up to 3 times on `SQLITE_BUSY`, but does not retry on `Exec`/`Commit` lock errors.
- **Remediation:** Wrap each migration execution and its `schema_migrations` insert in a transaction (where SQLite supports transactional DDL). Increase write serialization (or separate reader/writer pools) for SQLite write-heavy workloads.

---

### `BE-007` — Unbounded Memory Reads & Goroutine Lifecycle Leaks
- **Severity:** MEDIUM
- **Classification:** Confirmed performance/memory risk
- **Affected Files & Lines:**
  - `internal/crypto/encryption.go:401,431,467` (Vault encrypt/decrypt reads full file with `os.ReadFile`)
  - `internal/scanner/escl.go:145,417` (`io.ReadAll` without size limit on scanner responses)
  - `internal/api/handler_documents.go:1460` (`PostDocumentWebhook` calls `io.ReadAll` up to 50MB per concurrent upload)
  - `internal/workflow/engine.go:480` (unbounded `go func()` per webhook call)
  - `internal/queue/queue.go:303` (on task timeout/shutdown, legacy `Execute` goroutine continues running unmonitored)
- **Remediation:** Add chunked streaming AEAD support (`PPLX:VAULT:2`) for Vault files; wrap `io.ReadAll` with `io.LimitReader`; use a bounded worker pool for outbound webhooks; pass `context.Context` into all task handlers.

---

### `BE-008` — Missing Unique Constraints & Secondary Indexes
- **Severity:** MEDIUM
- **Classification:** Confirmed schema/index gap
- **Affected Files & Lines:** `internal/database/schema.go:154-363`
- **Details:**
  - `documents.archive_serial_number` lacks a `UNIQUE` index (allows duplicate ASNs under concurrent requests).
  - `processed_mail` lacks a `UNIQUE` index on `(account_id, folder, uid)` (risk of duplicate email ingestion on crash/retry).
  - Missing foreign-key/filter indexes: `document_history(document_id)`, `share_links(document_id)`, `tasks(status)`, `tasks(date_created)`, `mail_rules(account_id)`, `processed_mail(account_id)`.
- **Remediation:** Add a new migration `0010_constraints_and_indexes` adding the missing indexes (after deduplicating any existing duplicate rows if present).

---

### `BE-009` — Non-Atomic Window in `AtomicWrite`
- **Severity:** MEDIUM
- **Classification:** Confirmed atomicity gap
- **Affected Files & Lines:** `internal/crypto/atomic.go:61-65`
- **Details:** `AtomicWrite()` calls `_ = os.Remove(dst)` before `os.Rename(tmpPath, dst)` unconditionally on all platforms. On Linux/macOS, `os.Rename` atomically replaces `dst` directly; removing `dst` first opens a crash window where neither file exists at `dst`.
- **Remediation:** Guard `os.Remove(dst)` behind `runtime.GOOS == "windows"` (or use a Windows-specific build-tagged helper).

---

### `BE-010` — Broken Trailing JS in `ScanPage` & Unbounded Auth Maps
- **Severity:** LOW
- **Classification:** Confirmed bug
- **Affected Files & Lines:** `internal/api/handler_scan.go:657-663`, `internal/api/handler_auth.go:40-41`
- **Details:**
  - `ScanPage` emits duplicate JavaScript lines outside the closing `</script>` tag, rendering raw JS text at the bottom of the page.
  - `AuthHandler.mfaChallenges` and `pendingTOTP` maps are never periodically pruned (expired challenges are only evicted if resubmitted).
  - `VaultManager.Lock()` locks a single global VMEK state; any user calling `POST /api/vault/lock/` locks the vault globally.
- **Remediation:** Remove the stray lines in `handler_scan.go:657-663`; add periodic pruning/max-size cap for `mfaChallenges`/`pendingTOTP`; consider per-user vault lock scoping or superuser-only lock control.

---

### `BE-011` — `DeleteNote` Missing Document-ID Binding & Vault Lock Check
- **Severity:** LOW
- **Classification:** Confirmed bug
- **Affected Files & Lines:** `internal/api/handler_documents.go:2309-2326`
- **Details:** `DeleteNote` deletes purely by `note_id` without checking `document_id = ?`, does not check `is_vault == 1 && !IsUnlockedForUser`, and returns `204 No Content` even when the note ID does not exist.
- **Remediation:** Include `document_id = ?` in the lookup/delete query, enforce Vault lock check, and return `404` when not found.

---

### `BE-012` — Pre-Release Dependency & Legacy Non-Streaming Crypto
- **Severity:** LOW
- **Classification:** Maintenance note
- **Affected Files & Lines:** `go.mod:6`, `internal/crypto/encryption.go`
- **Details:** `go.mod` pins `github.com/emersion/go-imap/v2 v2.0.0-beta.8` (beta). `encryption.go` retains non-streaming v1 `EncryptFile`/`DecryptFile` helpers alongside streaming v2 `EncryptFileStream`.
- **Remediation:** Track stable releases of `go-imap/v2` and migrate remaining callers to streaming v2 encryption.
