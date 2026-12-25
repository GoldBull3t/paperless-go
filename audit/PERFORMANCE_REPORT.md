# Performance Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Environment:** `go1.27.2 windows/amd64` (local dev machine). No production load-test cluster was available; therefore **no synthetic/invented latency numbers are reported.**

## 1. Measured Baseline
- `go test -count=1 ./...` completed across all **21 packages in ~18 seconds** total (longest: `internal/api` 12.5s, `internal/queue` 4.9s, `internal/vault` 3.3s).

## 2. Confirmed Code-Level Performance Bottlenecks
1. **SQLite Write-Lock Starvation (`BUG-NEW-05`, `internal/api/handler_documents_bulk.go:404-520`):** Heavy PDF rotation/merge/OCR/thumbnail generation executes inside `db.WithTx`. Under concurrent uploads or searches, this triggers `SQLITE_BUSY` stalls.
2. **Full `allIDs` Scan on Every Document List Request (`BE-NEW-06`, `internal/api/handler_documents.go:425-445`):** `SELECT d.id ... LIMIT 10000` runs in addition to `SELECT COUNT(*)` on every paginated page load.
3. **Full Embedding Table Scan in Semantic Search (`SEC-NEW-11`, `internal/api/handler_search.go:53-70`):** Loads JSON-encoded embeddings for **all** users' documents into memory, JSON-decodes them, and computes cosine similarity per request.
4. **Per-Request `PRAGMA quick_check` (`BUG-NEW-11`, `internal/api/handler_system.go:54`):** Runs a DB consistency scan on every `GET /api/system/status/`.
5. **Whole-File RAM Buffering (`BE-NEW-08`):** `OpenVaultDecryptedStream` (`internal/crypto/encryption.go:467`) uses `os.ReadFile(path)` and `PostDocumentWebhook` (`handler_documents.go:1511`) uses `io.ReadAll(file)`.

## 3. Recommended Benchmarks (Before Production)
- Seed SQLite with **10,000** and **50,000** documents; measure p50/p95/p99 for `/api/documents/`, `/api/search/`, and `/api/search/autocomplete/`.
- Measure RSS peak memory during concurrent 50 MB webhook uploads and 100 MB vault PDF downloads.
- Measure `BulkEdit` throughput with concurrent read traffic before/after moving PDF I/O outside `WithTx`.
