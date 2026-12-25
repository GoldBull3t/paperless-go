# QA & Reliability Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Target:** `paperless-go` (Commit `8382be9`)  
**Automated Test Baseline:** `go vet ./...` (0 issues), `go test -count=1 ./...` (**21/21 packages passing in ~19s**).

---

## 1. Executive Summary

Although all existing Go unit/integration tests pass, manual code inspection uncovered **multiple confirmed functional defects, silent data-loss bugs, and broken UI/backend contracts** that existing tests did not catch.

| Severity | Confirmed Bugs | Potential Issues | Total |
| :--- | :---: | :---: | :---: |
| **CRITICAL** | 1 | 0 | 1 |
| **HIGH** | 6 | 1 | 7 |
| **MEDIUM** | 6 | 2 | 8 |
| **LOW** | 3 | 0 | 3 |
| **Total** | **16** | **3** | **19** |

### Most Critical Production Blockers
1. **`BUG-001` (CRITICAL):** `BulkEdit` `merge` does **not** actually merge PDFs yet soft-deletes secondary documents when `delete_originals: true`, silently losing user documents while returning `"OK"`.
2. **`BUG-002` (HIGH):** `handler_scan.go:760-767` has orphaned JavaScript code outside `<script>` tags, rendering raw JS text visibly at the bottom of the `/scan` portal.
3. **`BUG-003` (HIGH):** `DocumentsHandler.Merge` concatenates `zstd:`-compressed blobs directly in SQL (`content || '\n\n' || ?`), corrupting document text, and soft-deletes originals even if `MergePDFs` fails.
4. **`BUG-004` (HIGH):** `VaultManager.RotateVaultKey()` fails to re-wrap `recovery_wrapped_key_hex` with the new VMEK and ignores encryption errors, breaking emergency recovery after rotation.
5. **`BUG-005` (HIGH):** `BulkEdit` `rotate`, `delete_pages`, `edit_pdf`, and `remove_password` are stubbed no-ops that only update `modified` timestamp and return HTTP 200 `"OK"`.
6. **`BUG-006` (HIGH):** Automated scheduled backups (`backup/manager.go`) save only `paperless.db` and omit all document files (`originals/`, `archive/`, `thumbnails/`).
7. **`BUG-007` (HIGH):** PDF operations (`Rotate`, `Merge`, `EditPDF`, `RemovePassword`) do not decrypt/re-encrypt files when `PAPERLESS_ENCRYPTION_AT_REST=true` or `is_vault=1`, silently failing while reporting `"OK"`.

---

## 2. Testing Gaps Identified
- **No `-race` execution on Windows host** (`CGO_ENABLED=0` / no C compiler). Enable `-race` in Linux CI.
- **No E2E Playwright tests** exercising the official Angular SPA against the Go backend (`web/static/frontend/`).
- **No backup-and-restore integration test** verifying media files + DB + encryption keys together.
- **No failure-injection tests** for `SQLITE_BUSY` contention, disk full, worker crash mid-OCR, or corrupted PDF/ZIP inputs.
- **No multi-user vault isolation tests** covering `Setup()`, `Recover()`, `RotateVaultKey()`, `BulkDownload`, and `Search`.
