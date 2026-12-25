# Performance & Reliability Report — `paperless-go`

> **Testing Environment:** Windows (`windows/amd64`), Go `go1.27.2`, SQLite via `modernc.org/sqlite` (pure Go, WAL mode).  
> **Evidence Policy:** Only real measured test timings are reported below. No synthetic load-test RPS/latency numbers are fabricated.

---

## 1. Measured Test Execution Timings

From actual `go test -count=1 ./...` and `go test -cover ./...` runs in this audit:
- Full suite cold run (`go test -count=1 ./...`): **1m30s total** (21 tested packages, all PASS).
- Full suite warm coverage run (`go test -cover ./...`): **59s total**.
- Slowest packages under `-cover`:
  - `internal/api`: **30.507s** (47.4% coverage)
  - `internal/consumer`: **9.148s** (40.1% coverage)
  - `internal/queue`: **7.193s** (77.3% coverage)
  - `internal/database`: **6.351s** (74.0% coverage)
  - `internal/vault`: **6.355s** (69.6% coverage)
  - `internal/barcode`: **5.408s** (78.0% coverage)

> Note: No Go benchmarks (`func Benchmark*`) were present in the repository, and no live multi-user load test was executed during this static/unit audit.

---

## 2. Static Performance & Memory Hotspots

| Severity | Issue | Location | Impact | Recommended Fix |
| :--- | :--- | :--- | :--- | :--- |
| HIGH | Full-table OCR decompression on every statistics request | `internal/api/handler_statistics.go:71-83` | CPU/RAM spike on every dashboard load at 10k+ docs | Persist `character_count` on `documents` and use `SUM(character_count)` |
| HIGH | Unbounded `os.ReadFile` for PDF metadata | `internal/api/handler_documents.go:1966` | Up to 500MB allocated per request (matches upload limit) | Use streaming/bounded reader or `pdfcpu` API |
| HIGH | Unbounded `io.ReadAll` on IMAP message body | `internal/consumer/mail_fetcher.go:257-263` | OOM crash on oversized email attachment/bomb | Wrap `item.Literal` with `io.LimitReader` |
| HIGH | Unbounded `io.ReadAll` on bulk email attachments | `internal/api/handler_documents.go:2784` | Multi-document RAM spike with no total cap | Enforce max total attachment size (e.g., 25MB) |
| HIGH | Unbounded `io.ReadAll` per page in eSCL scanner loop (up to 100 pages) | `internal/scanner/escl.go:400` | OOM on high-DPI ADF scans | Spool scanned pages to temp files on disk |
| MEDIUM | Full-table scan + JSON decode of `document_embeddings` per search | `internal/api/handler_search.go:45` | O(N) CPU & GC pressure on every query when AI is enabled | Filter by `deleted_at`/`owner_id`; store compact float32 BLOB or in-memory index |
| MEDIUM | `FindFuzzyDuplicates` called on every `GET /api/documents/{id}/` | `internal/api/handler_documents.go:2261` | Decompresses up to 30 docs + Jaccard/shingles on every detail view | Move to async post-ingest job or cache result |
| MEDIUM | Two full queries + unbounded `allIDs` slice in `List()` | `internal/api/handler_documents.go:416-435` | Memory grows linearly with total document count; runs `bm25()` twice | Use `COUNT(*)` for total; consider optional `all` or bounded ID list |
| MEDIUM | `defer resp.Body.Close()` inside loop (AI Embed) | `internal/ai/provider.go:180-210, 415-450` | Keeps HTTP connections open until entire batch finishes | Extract per-item helper or close explicitly per iteration |
| MEDIUM | `altResp.Body` leak on non-200 HTTPS fallback | `internal/scanner/escl.go:142` | Socket/FD leak on failing scanner probes | Always close `altResp.Body` when `altErr == nil` |
| MEDIUM | Redundant full-file read in `IngestEmailFile` | `internal/consumer/mail_fetcher.go:404` | Discards entire `.eml` buffer (`_ = data`) | Remove unused `os.ReadFile` |
| LOW | N+1 query in `ShareLinksHandler.ListBundles` | `internal/api/handler_share_links.go:780` | 1 extra query per bundle | Batch-load bundle items with `WHERE bundle_id IN (...)` |
| LOW | Unbounded `go c.clf.Train()` per consumed doc | `internal/consumer/consumer.go:446` | Concurrent full-table classifier queries during bulk upload | Debounce with singleflight or timer |

---

## 3. SQLite Reliability & Concurrency Notes

- **Configuration (`internal/database/db.go:20-35`):** `journal_mode(WAL)`, `busy_timeout(5000)`, `foreign_keys(ON)`, `SetMaxOpenConns(10)`, `SetMaxIdleConns(5)`, `PRAGMA quick_check(10)` on startup, periodic `wal_checkpoint(PASSIVE)` and `PRAGMA optimize`.
- **Risk:** With `modernc.org/sqlite` and 10 open connections, concurrent writers outside `WithTx` (direct `h.db.Exec(...)` calls in handlers) do not share `WithTx`'s retry-on-busy wrapper and can surface transient `SQLITE_BUSY` under bursts.
- **Queue Contention (`internal/queue/queue.go`):** In-memory buffered channel of size 100 caps startup recovery and blocks `EnqueuePersistent` callers when saturated. Switching to a DB-polling dispatcher eliminates both issues.

---

## 4. Recommended Benchmarking Next Steps

1. Seed synthetic SQLite DBs with 1,000 / 10,000 / 50,000 documents (zstd-compressed) and run `go test -bench` on `List()`, `Search()`, `Autocomplete()`, `Statistics.Get()`, and `FindFuzzyDuplicates()`.
2. Run `go test -race -count=1 ./...` on Linux (Docker) and Windows CI.
3. Monitor `process_resident_memory_bytes`, `go_goroutines`, and WAL file size during a 500-document concurrent upload soak test.
