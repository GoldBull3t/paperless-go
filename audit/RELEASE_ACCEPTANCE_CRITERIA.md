# Release Acceptance Criteria — `paperless-go`

All 10 gates below must pass with recorded evidence on a staging build before approving production deployment for confidential documents:

1. **Zero unresolved CRITICAL/HIGH findings** in [MASTER_ISSUE_REGISTER.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/MASTER_ISSUE_REGISTER.md), independently re-tested.
2. **Automated authorization & vault isolation suite** passing across all endpoints (Search, Autocomplete, Documents, Preview, Download, Thumb, Bulk, Duplicates, Mail, Share Links, WebSocket, Vault).
3. **Real backup & restore drill** verified on a clean container: DB integrity (`PRAGMA integrity_check`), every original/archive/thumbnail checksum, and vault decryption post-restore.
4. **Data integrity tests** passing for `BulkEdit` `merge`, `zstd:` merge/rename, encrypted/vault PDF edits, `ToggleDocument`, and `RotateVaultKey` + emergency recovery.
5. **Core workflows covered by Playwright E2E tests** with zero browser console errors (including `/scan` clean DOM).
6. **Zero known CRITICAL/HIGH functional bugs** open in [BUG_REGISTER.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/BUG_REGISTER.md).
7. **Concurrency & failure-injection tests** passing (`go test -race ./...` in Linux CI, `SQLITE_BUSY` stress, mid-OCR restart recovery, malformed ZIP/PDF bombs).
8. **Accessibility & responsiveness verified** via `axe-core` + desktop/mobile viewport checks on all custom portals and core Angular views.
9. **Security scans clean** (`govulncheck`, `gosec`, `gitleaks`, `trivy`, OWASP ZAP baseline) and logs verified free of secrets/document content.
10. **Upgrade & rollback runbook documented**, including `.secret_key` backup, DB migration rollback snapshot, and reverse-proxy TLS configuration.
