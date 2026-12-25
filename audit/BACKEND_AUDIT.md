# Backend Architecture & Quality Audit — `paperless-go`

**Audit Date:** 2026-12-25  
**Target:** Commit `f6cd0a8`  
**Stack:** Go 1.26 (`go1.27.2` local), `chi/v5`, `modernc.org/sqlite` (WAL + FTS5), `pdfcpu`, `go-imap/v2`, `gorilla/websocket`, `zstd`.

---

## 1. Architecture Summary

`paperless-go` is a single-binary Go rewrite of Paperless-ngx backed by SQLite in WAL mode with FTS5 full-text search, an in-process persistent task queue (`internal/queue`), directory watcher + IMAPS fetcher (`internal/consumer`), optional AI/RAG (`internal/ai`), OIDC (`internal/oidc`), eSCL network scanning (`internal/scanner`), and an AES-256-GCM + Argon2id cryptographic vault (`internal/vault`).

**Major strength:** Zero external runtime broker dependency (no Redis/Celery/PostgreSQL required for single-node deployments), atomic SQLite transactions via `db.WithTx` with busy-lock retries (`internal/database/db.go:94-129`), and `VACUUM INTO` online backups (`db.go:133-139`).

---

## 2. Confirmed Backend Defects & Architectural Risks

### `BE-NEW-01` — HIGH: Non-Atomic Multi-Document Key Rotation (Permanent Data Loss Risk)
- **Location:** `internal/vault/vault.go:633-702`
- **Issue:** `RotateVaultKeyWithRecovery` decrypts and overwrites each document's original and archive files in place with `newVMEK`, updating `documents.vault_key_version` per document, **before** persisting `newWrappedVMEK` into `vault_config`.
- **Failure Mode:** If document #3 of 5 fails (disk full, permission error, I/O fault), documents #1 and #2 are already encrypted with `newVMEK` on disk while `vault_config` still holds `oldVMEK`. Those documents become **permanently undecryptable** without an external backup.
- **Remediation:** Two-phase rotation — encrypt all new copies to `*.v<new>.enc` sidecar files first, update `vault_config` and `documents.vault_key_version` in a single SQLite transaction, then atomically rename sidecars into place (and retain encrypted rollback journal until committed).

### `BE-NEW-02` — HIGH: Heavy PDF I/O Executed Inside SQLite Write Transaction
- **Location:** `internal/api/handler_documents_bulk.go:404-520`
- **Issue:** `BulkEdit` `rotate`, `merge`, and `reprocess` execute `pdfProc.RotatePDF`, `pdfProc.MergePDFs`, `consumer.ExtractText`, and `consumer.GenerateThumbnail` **inside** `h.db.WithTx(...)`.
- **Impact:** Holds SQLite's single writer lock for seconds or minutes, causing `SQLITE_BUSY` failures for all concurrent requests and background ingestion workers.
- **Remediation:** Perform all filesystem/PDF/OCR work outside the DB transaction; open `WithTx` only to commit metadata/checksum/page_count updates.

### `BE-NEW-03` — HIGH: Broken SQL Column Name in `BulkEditObjects` Custom Field Deletion
- **Location:** `internal/api/handler_bulk.go:154-160`
- **Issue:** Executes `DELETE FROM document_custom_fields WHERE custom_field_id = ?`. The actual column name in the schema (and used in `handler_documents_bulk.go:349` and `handler_documents_trash.go:171`) is **`field_id`**.
- **Impact:** Bulk deleting custom fields always fails with `no such column: custom_field_id` and rolls back.

### `BE-NEW-04` — MEDIUM: `Autocomplete` Ignores Zstd Compression
- **Location:** `internal/api/handler_search.go:591-615`
- **Issue:** Queries `SELECT content FROM documents WHERE ... content LIKE ?` and iterates `strings.Fields(content)` without calling `compress.DecompressText(content)`.
- **Impact:** Compressed document content either never matches or leaks compressed token fragments as autocomplete suggestions.

### `BE-NEW-05` — MEDIUM: Incomplete Cleanup in `TrashAction` Empty
- **Location:** `internal/api/handler_documents_trash.go:154-174`
- **Issue:** Permanent deletion removes rows from `documents`, `documents_fts`, `document_tags`, `document_notes`, and `document_custom_fields`, but does not explicitly clean `share_links`, `document_embeddings`, `document_history`, or `share_link_bundle_items` (relying solely on FK cascade config where present).

### `BE-NEW-06` — MEDIUM: Unbounded `allIDs` Query Still Fetches Up to 10,000 IDs Per Page Load
- **Location:** `internal/api/handler_documents.go:425-445`
- **Issue:** `DocumentsHandler.List` correctly replaced the unbounded count query with `SELECT COUNT(*)`, and caps `allIDs` with `LIMIT 10000` — a good improvement — but still executes the full sorted ID scan on every single page load (including `page_size=25`).
- **Remediation:** Only populate `all` when requested or cache briefly / cap tighter when sorting by BM25.

### `BE-NEW-07` — MEDIUM: Raw SQL/Internal Error Disclosure
- **Locations:** `internal/api/handler_users.go` (`List`, `Delete`, `ListGroups`), `internal/api/handler_mail.go:212`, `internal/api/handler_auth.go:1120`, `internal/api/handler_scan.go:111,148,210`.
- **Issue:** Returns `err.Error()` directly in HTTP error bodies, exposing internal SQLite schema, file paths, or OIDC transport details.

### `BE-NEW-08` — LOW: Unbounded In-Memory `os.ReadFile` in Vault Streaming & Webhook Upload
- **Locations:** `internal/crypto/encryption.go:467`, `internal/api/handler_documents.go:1511`.
- **Issue:** `OpenVaultDecryptedStream` buffers entire vault files into RAM; `PostDocumentWebhook` calls `io.ReadAll(file)` (up to 50 MB per request).
- **Remediation:** Introduce chunked AEAD format `PPLX:VAULT:2` (mirroring `PPLX:ENC:2`) and stream webhook uploads directly to a `0600` temp file with `io.LimitReader`.

### `BE-NEW-09` — LOW: Untracked `.secret_key` Artifacts Created by Tests
- **Locations:** `internal/api/data/.secret_key`, `internal/config/data/.secret_key`
- **Issue:** Running tests without overriding `PAPERLESS_DATA_DIR` to `t.TempDir()` creates persistent `data/.secret_key` files inside source packages.

### `BE-NEW-10` — LOW: Duplicate `config.Load()` Inconsistency on `EncryptionKey`
- **Location:** `internal/config/config.go:137`
- **Issue:** If `PAPERLESS_ENCRYPTION_KEY` is omitted, `EncryptionKey` defaults to `SecretKey`, coupling session/credential encryption and file-at-rest encryption to the same secret.
