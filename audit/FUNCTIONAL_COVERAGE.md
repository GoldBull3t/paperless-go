# Functional Coverage Matrix — `paperless-go`

**Last Updated:** 2026-12-25 (Commit `f6cd0a8`)  
**Automated Suite:** 21/21 Go packages passing (`go test -count=1 ./...`), 53 test files.

| Workflow / Area | Automated Unit/API Tests | Live Browser E2E | Known Gaps / Bugs |
| :--- | :---: | :---: | :--- |
| Document upload / consume | ✅ `consumer`, `api` | ❌ Missing | `PostDocument` skips magic-byte check (`SEC-NEW-16`) |
| Document list / filter / sort | ✅ `api` | ❌ Missing | `allIDs` caps at 10,000 but still scans per page (`BE-NEW-06`) |
| Full-text search (FTS5 / BM25) | ✅ `search`, `api` | ❌ Missing | `Autocomplete` ignores zstd (`BUG-NEW-04`); semantic search missing owner filter (`SEC-NEW-11`) |
| PDF ops (`rotate`, `merge`, `edit_pdf`, `remove_password`) | 🟡 Partial | ❌ Missing | `BUG-NEW-03`, `BUG-NEW-05`, `BUG-NEW-06`, `BUG-NEW-08` |
| Trash restore / permanent delete | ✅ `api` | ❌ Missing | Orphan child tables check (`BUG-NEW-07`) |
| Bulk edit objects (tags/corr/type/path/fields) | 🟡 Partial | ❌ Missing | Custom field delete crashes (`BUG-NEW-02`); permission hijack (`SEC-NEW-07`) |
| Auth / Sessions / TOTP / OIDC | ✅ `auth`, `oidc`, `api` | ❌ Missing | `SEC-NEW-06`, `SEC-NEW-08`, `SEC-NEW-09`, `SEC-NEW-10` |
| Cryptographic Vault | ✅ `vault`, `api` | ❌ Missing | `SEC-NEW-01` (change pwd bypass), `BUG-NEW-01` (non-atomic rotation) |
| Mail accounts & rules (IMAPS/OAuth2) | ✅ `mail`, `consumer`, `api` | ❌ Missing | Plaintext fallback on encrypt error (`SEC-NEW-05`) |
| eSCL Network Scanner | ✅ `scanner`, `api` | ❌ Missing | SSRF bypass & missing superuser check (`SEC-NEW-02`) |
| Share links & bundles | ✅ `api` | ❌ Missing | Clipboard fallback (`BUG-NEW-09`) |
| Backups (automated & manual) | ✅ `backup`, `api` | ❌ Missing | Unencrypted backups (`SEC-NEW-20`); no live restore drill |
| AI / RAG / Metadata extraction | ✅ `ai`, `api` | ❌ Missing | Prompt injection hardening untested |
| Workflows / Triggers / Actions | ✅ `workflow`, `api` | ❌ Missing | Private RFC1918 webhook review |
| Barcodes & Patch-T splitting | ✅ `barcode`, `consumer` | ❌ Missing | Needs large batch PDF test |
| WebSockets | 🟡 Partial | ❌ Missing | Origin check parity (`SEC-NEW-15`) |
