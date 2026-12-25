# Bug Register — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)

| ID | Severity | Feature | File & Line | Reproduction / Cause | Expected | Actual |
| :--- | :---: | :--- | :--- | :--- | :--- | :--- |
| `BUG-NEW-01` | **HIGH** | Vault key rotation | `internal/vault/vault.go:633-702` | Trigger I/O or decryption error on doc #2 during `RotateVaultKeyWithRecovery`. | All-or-nothing rollback; doc #1 stays decryptable. | Doc #1 overwritten with `newVMEK`, DB still holds `oldVMEK` (corrupted). |
| `BUG-NEW-02` | **HIGH** | Bulk delete custom fields | `internal/api/handler_bulk.go:157` | `POST /api/bulk_edit_objects/` with `object_type: "custom_fields"`, `operation: "delete"`. | Deletes custom field and related `document_custom_fields` rows. | SQL error `no such column: custom_field_id`; transaction rolls back. |
| `BUG-NEW-03` | **HIGH** | Merge / Bulk PDF ops on encrypted docs | `handler_documents_pdf.go:220-231`, `handler_documents_bulk.go:404-520` | Merge or bulk-rotate/merge/reprocess vault or at-rest encrypted PDFs. | All inputs decrypted, processed, re-encrypted atomically. | Only `targetPath` decrypted in `Merge`; `BulkEdit` runs directly on ciphertext. |
| `BUG-NEW-04` | **MEDIUM** | Search autocomplete | `internal/api/handler_search.go:591-615` | Query `/api/search/autocomplete/?term=invoice` when content is zstd-compressed. | Returns matching words from decompressed OCR text. | Scans raw compressed blob without `DecompressText`. |
| `BUG-NEW-05` | **MEDIUM** | BulkEdit concurrency | `internal/api/handler_documents_bulk.go:404-520` | Run bulk `rotate`/`merge`/`reprocess` on large PDFs alongside API traffic. | Heavy I/O runs outside DB write transaction. | SQLite write lock held during entire PDF/OCR operation (`SQLITE_BUSY`). |
| `BUG-NEW-06` | **MEDIUM** | PDF edit error reporting | `internal/api/handler_documents_pdf.go:150-415` | Call `RemovePassword` with wrong password or `Rotate`/`EditPDF` on corrupt PDF. | Returns HTTP 4xx/5xx with descriptive error. | Silently swallows error and returns HTTP 200 `{"result": "OK"}`; logs history anyway. |
| `BUG-NEW-07` | **MEDIUM** | Trash permanent delete | `internal/api/handler_documents_trash.go:154-174` | Empty trash containing docs with share links/embeddings/history. | All child records removed cleanly. | Only deletes `documents`, `documents_fts`, `tags`, `notes`, `custom_fields`. |
| `BUG-NEW-08` | **MEDIUM** | Merge `GetPageCount` on encrypted file | `internal/api/handler_documents_pdf.go:249` | Merge two encrypted PDFs. | `GetPageCount` runs inside `withDecryptedPDFFile` on plaintext. | Runs on encrypted `targetPath` on disk after re-encryption. |
| `BUG-NEW-09` | **LOW** | Share page copy button | `internal/api/handler_share_links.go:538` | Click "Copy Link" over plain HTTP or denied clipboard permission. | Graceful fallback/error toast. | Unhandled promise rejection (`navigator.clipboard.writeText`). |
| `BUG-NEW-10` | **LOW** | Test artifact hygiene | `internal/api/data/.secret_key`, `internal/config/data/.secret_key` | Run `go test ./...`. | Tests use `t.TempDir()` only. | Leaves untracked `.secret_key` files in repo working tree. |
| `BUG-NEW-11` | **LOW** | `system_status` DB load | `internal/api/handler_system.go:54` | Poll `/api/system/status/` frequently. | Cheap health metrics only. | Runs `PRAGMA quick_check` on every HTTP GET. |
