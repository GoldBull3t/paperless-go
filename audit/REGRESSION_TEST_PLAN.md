# Regression Test Plan — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)

## 1. Automated Go Regression Tests Required
- `internal/api`:
  - `BulkEditObjects` delete `custom_fields` uses `field_id` and enforces superuser (`BUG-NEW-02`, `SEC-NEW-07`).
  - `DocumentsHandler.Merge` merges 2+ vault/at-rest encrypted PDFs (`BUG-NEW-03`).
  - `BulkEdit` `rotate`/`merge`/`reprocess` rejects locked vault docs with `423` and runs I/O outside write tx (`BUG-NEW-03`, `BUG-NEW-05`).
  - `Rotate`/`EditPDF`/`RemovePassword` return non-200 on failure (`BUG-NEW-06`).
  - `SearchHandler.Autocomplete` decompresses zstd content (`BUG-NEW-04`).
  - `SearchHandler.Search` filters `document_embeddings` by `owner_id` (`SEC-NEW-11`).
  - `TrashAction` `empty` cleans `share_links`, `document_embeddings`, `document_history`, `share_link_bundle_items` (`BUG-NEW-07`).
  - `SystemStatus` does not run `PRAGMA quick_check` on every request (`BUG-NEW-11`).
- `internal/vault`:
  - `ChangeMasterPassword` rejects wrong `oldPassword` while unlocked (`SEC-NEW-01`).
  - `RotateVaultKeyWithRecovery` rolls back cleanly on mid-loop failure (`BUG-NEW-01`).
- `internal/config` / `internal/api`:
  - Ensure all tests set `PAPERLESS_DATA_DIR` to `t.TempDir()` so `data/.secret_key` is never created in repo dirs (`BUG-NEW-10`).

## 2. End-to-End & Failure-Injection Drills
- **Playwright Suite:** Login (+2FA), upload PDF, search & highlight, edit metadata, bulk edit, trash/restore/empty, `/vault` setup/unlock/change password/rotate key, `/scan` register/scan, `/share/{slug}` preview & download.
- **Backup Restore Drill:** Stop app, delete data/media volumes in a fresh staging container, restore from `paperless-full-backup-*.zip` + offline `.secret_key`, verify `check` sanity check + login + document checksums + vault unlock.
- **Crash Recovery:** Kill server mid-consume job; verify `RecoverInterruptedTasks()` recovers cleanly on restart with zero corrupted documents.
