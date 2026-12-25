# Performance Report — `paperless-go`

**Testing Environment:** Windows amd64, Go `go1.27.2`, single-host local run (no synthetic load generator installed).  
**Honesty Note:** Per audit rules, **no fabricated latency/throughput numbers are reported**. Only measured test durations and static complexity findings are included.

## 1. Measured Baseline
- `go test -count=1 ./...` completed all **21 packages** in **~19 seconds** total (slowest: `internal/api` 9.29s, `internal/queue` 5.41s, `internal/vault` 3.03s).

## 2. Static Performance & Scalability Bottlenecks

| ID | Impact | Location | Root Cause | Recommendation |
| :--- | :---: | :--- | :--- | :--- |
| **PERF-001** | HIGH | `internal/api/handler_documents.go:425-445` | `DocumentsHandler.List` executes an unpaginated `SELECT d.id ...` on every request to compute `Count` and `All`. O(N) memory/CPU/JSON per page load. | Use `SELECT COUNT(*)` for total count; add optional `include_all=true` or cursor pagination for large archives. |
| **PERF-002** | HIGH | `internal/crypto/encryption.go:443` | `OpenVaultDecryptedStream` reads entire vault file into RAM (`os.ReadFile`). | Implement chunked streaming AEAD `PPLX:VAULT:2` (matching `PPLX:ENC:2`). |
| **PERF-003** | MEDIUM | `internal/api/handler_documents.go:1906, 2799` | `Metadata` and `EmailDocuments` buffer full document bytes into RAM. | Stream headers/attachments with bounded buffers. |
| **PERF-004** | MEDIUM | `internal/api/handler_websocket.go:113` | Global mutex held during WebSocket `WriteMessage` without write deadlines. | Use per-client buffered send channel + goroutine writer with deadline. |
| **PERF-005** | MEDIUM | `internal/database/db.go:29` | Concurrent writers contend on single SQLite WAL writer lock; non-`WithTx` calls lack retry. | Route multi-step writes through `WithTx` and benchmark under concurrent load. |
| **PERF-006** | LOW | `internal/api/handler_documents.go:2300+` | `fetchDocumentWithUser` runs per-document fuzzy duplicate scan across DB when fetching a single doc (`FindFuzzyDuplicates`). | Limit candidate set or cache/index n-grams/SimHash. |

## 3. Recommended Benchmarks (To Execute on Staging)
1. Seed 10k, 50k, and 100k documents; measure p50/p95/p99 latency for `GET /api/documents/`, `GET /api/search/`, and `POST /api/documents/bulk_edit/`.
2. Benchmark OCR worker memory/CPU RSS with 50-page scanned PDFs under `PAPERLESS_OCR_WORKERS=1,2,4`.
3. Benchmark `VACUUM INTO` duration and lock contention while 20 concurrent readers/writers run.
