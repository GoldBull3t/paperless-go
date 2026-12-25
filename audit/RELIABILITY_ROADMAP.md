# Reliability Roadmap — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)

1. **Immediate (Week 1):**
   - Implement two-phase atomic vault key rotation (`BUG-NEW-01`).
   - Fix `custom_field_id` → `field_id` in `BulkEditObjects` (`BUG-NEW-02`).
   - Fix `Merge` multi-doc decryption & `BulkEdit` vault/tx separation (`BUG-NEW-03`, `BUG-NEW-05`).
   - Stop swallowing errors in `Rotate`/`EditPDF`/`RemovePassword` (`BUG-NEW-06`).
2. **Short-Term (Weeks 2–3):**
   - Decompress zstd in `Autocomplete` (`BUG-NEW-04`).
   - Remove per-request `PRAGMA quick_check` from `SystemStatus` (`BUG-NEW-11`).
   - Clean up child tables explicitly in `TrashAction` `empty` (`BUG-NEW-07`).
   - Fix test temp dir isolation (`BUG-NEW-10`) and delete untracked `.secret_key` files.
3. **Medium-Term (Month 1–2):**
   - Streaming chunked vault encryption (`PPLX:VAULT:2`) and streaming webhook uploads (`BE-NEW-08`).
   - Add automated CI backup-and-restore verification drill.
   - Add Playwright E2E + k6/vegeta load benchmark suite with 10k+ seeded documents.
