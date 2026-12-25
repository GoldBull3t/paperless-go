# Functional Coverage Matrix — `paperless-go`

| Workflow Area | Backend Endpoint / Package | Existing Go Tests | Audit Findings | Status |
| :--- | :--- | :---: | :--- | :---: |
| Upload & Ingestion | `PostDocument`, `consumer`, `watcher` | Partial (`api_test`, `consumer_test`) | Missing upload MIME validation (`SEC-007`); queue backpressure (`BUG-019`) | ⚠️ Gaps |
| Mobile Webhook Ingest | `PostDocumentWebhook` | Yes (`handler_webhook_test`) | `io.ReadAll` OOM risk (`SEC-028`); `owner_id=NULL` | ⚠️ Gaps |
| OCR & Office Extraction | `parser.go`, `office.go` | Partial (`office_test`) | Decompression bombs (`SEC-026`) | ⚠️ Gaps |
| Barcode & Patch-T Split | `internal/barcode`, `barcode_splitter.go` | Yes | Clean | ✅ Good |
| Preview / Download / Thumb | `Preview`, `Download`, `Thumb` | Yes | Cross-user vault bypass (`SEC-003`); inline XSS (`SEC-007`) | ❌ Blockers |
| Metadata Edit & Custom Fields | `Update`, `handler_tags`, `correspondents`, `document_types`, `storage_paths` | Yes | `Tags.Get` count mismatch (`BUG-013`) | ✅ Good |
| PDF Rotate / Merge / Edit / Decrypt | `handler_documents_pdf.go` | Partial | Corrupts `zstd:` (`BUG-003`); fails on encrypted/vault (`BUG-007`) | ❌ Blockers |
| Bulk Operations | `handler_documents_bulk.go` | Partial | **Data loss in `merge` (`BUG-001`)**; fake stubs (`BUG-005`); `set_permissions` (`SEC-010`) | ❌ Blockers |
| Trash & Restore | `handler_documents_trash.go` | Yes | Missing vault lock guard (`BUG-016`) | ⚠️ Gaps |
| Search & Autocomplete | `handler_search.go`, `fts.go` | Yes | **Vault leak (`SEC-002`)**; UTF-8 truncation (`BUG-009`); `zstd:` `LIKE` (`BUG-010`) | ❌ Blockers |
| Duplicate Detection | `CheckDuplicate`, `GetDuplicates`, `phash` | Yes | Missing owner & vault filter (`SEC-016`) | ⚠️ Gaps |
| Auth / Sessions / 2FA | `handler_auth.go`, `internal/auth` | Yes | No session TTL (`SEC-011`); MFA/profile guards (`SEC-013`, `SEC-014`) | ❌ Blockers |
| OIDC / SSO | `handler_auth.go`, `internal/oidc` | Partial (`ai_oidc_test`) | **Account takeover (`SEC-001`)**; no PKCE (`SEC-036`) | ❌ Blockers |
| Cryptographic Vault | `handler_vault.go`, `internal/vault` | Yes (`vault_test`, `vault_duplicate_test`) | Rate-limit bypass (`SEC-004`); broken rotation recovery (`BUG-004`); global `IsUnlocked` (`SEC-003`) | ❌ Blockers |
| Mail (IMAPS / OAuth2 / SMTP) | `handler_mail.go`, `mail_fetcher.go`, `smtp.go` | Partial | **IDOR (`SEC-006`)**; STARTTLS downgrade (`SEC-031`) | ❌ Blockers |
| Workflows & Webhooks | `handler_workflows.go`, `internal/workflow` | Yes | SSRF (`SEC-029`); vault exfil (`SEC-030`); stale FTS title (`BUG-011`) | ❌ Blockers |
| eSCL Network Scanner | `handler_scan.go`, `internal/scanner` | Yes | Stray JS text (`BUG-002`); DOM XSS (`SEC-009`); SSRF (`SEC-029`) | ❌ Blockers |
| Share Links & Bundles | `handler_share_links.go` | Yes | Inline active MIME XSS (`SEC-007`) | ⚠️ Gaps |
| Backups & Restore | `backup/manager.go`, `SystemBackup` | Partial (`integrity_backup_test`) | **Missing media files (`BUG-006`, `BUG-017`)** | ❌ Blockers |
| UI (Angular SPA v3.3.2) | `web/static/frontend/` | Minimal (`ui_pages_test`) | **No Playwright E2E coverage** | ⚠️ Gaps |
