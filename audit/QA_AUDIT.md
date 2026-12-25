# QA & Reliability Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Target:** Commit `f6cd0a8`  
**Test Execution:** `go test -count=1 ./...` — **21/21 packages passing** (18s on `go1.27.2 windows/amd64`); `go vet ./...` — Exit 0.  
**Test Inventory:** 53 `*_test.go` files across `internal/`.

---

## 1. Executive Summary

The automated Go test suite is healthy and fast (21/21 packages pass, covering API, auth, vault, backup, consumer, crypto, DB, exporter, mail, OIDC, queue, scanner, search, workflow). **However, our independent code-level QA review uncovered confirmed functional bugs and reliability defects** that are NOT caught by the current tests:

1. **CRITICAL/HIGH Data-Integrity Bug (`BUG-NEW-01`):** `VaultManager.RotateVaultKeyWithRecovery` (`internal/vault/vault.go:633-702`) mutates encrypted document files on disk before updating `vault_config`. A mid-rotation error leaves the vault in an irrecoverably mixed-key state.
2. **HIGH Functional Bug (`BUG-NEW-02`):** `BulkEditObjects` custom field deletion (`internal/api/handler_bulk.go:157`) references non-existent column `custom_field_id` instead of `field_id` — guaranteed 500 error & rollback every time.
3. **HIGH Functional Bug (`BUG-NEW-03`):** `DocumentsHandler.Merge` (`internal/api/handler_documents_pdf.go:220-231`) only decrypts `targetPath` and passes encrypted `srcPath` (#2..N) straight into `pdfcpu`, causing merge failures on encrypted/vault source documents. `BulkEdit` `rotate`/`merge`/`reprocess` ignore encryption/vault altogether.
4. **MEDIUM Functional Bug (`BUG-NEW-04`):** `SearchHandler.Autocomplete` (`internal/api/handler_search.go:591-615`) scans zstd-compressed `documents.content` without calling `compress.DecompressText`, breaking content-based autocomplete.
5. **MEDIUM Reliability Bug (`BUG-NEW-05`):** `BulkEdit` runs heavy PDF rotation/merge/OCR/thumbnail generation inside `db.WithTx` (`internal/api/handler_documents_bulk.go:404-520`), starving concurrent readers/writers with SQLite write-lock contention.
6. **MEDIUM Functional Bug (`BUG-NEW-06`):** `Rotate`, `EditPDF`, and `RemovePassword` (`internal/api/handler_documents_pdf.go:150-415`) swallow errors and always return HTTP 200 `{"result": "OK"}` — users receive false success notifications even when a password is wrong or PDF processing fails!
7. **MEDIUM Hygiene Bug (`BUG-NEW-07`):** Running package tests leaves untracked `internal/api/data/.secret_key` and `internal/config/data/.secret_key` files inside the source tree.

## 2. Missing Coverage Areas
- No **Playwright** end-to-end browser tests verifying Angular UI + Go API + custom Go portals (`/vault`, `/scan`, `/accounts/login/`, `/share/{slug}`).
- No **live backup-and-restore drill** on a clean instance verifying DB integrity + decrypted file checksums.
- No **failure-injection tests** (mid-rotation I/O failure, disk full, worker crash during OCR/consume, corrupted PDF uploads).
- No **load/benchmark tests** with 10,000+ documents (FTS5, BM25, `allIDs`, hybrid vector search).
