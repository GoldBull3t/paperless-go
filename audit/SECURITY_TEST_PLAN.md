# Security Test Plan — `paperless-go`

**Target:** Commit `f6cd0a8`  
**Note:** Automated unit/integration tests use Go's `testing` package (`go test -race ./...`), not `pytest`.

## 1. Automated Regression Tests to Add

| Test Case | Verifies | Finding |
| :--- | :--- | :--- |
| `TestVaultChangePasswordRequiresOldWhileUnlocked` | Calling `POST /api/vault/change_password/` while unlocked with wrong `old_master_password` returns `400`/`401` and does NOT change password. | `SEC-NEW-01` |
| `TestESCLSSRFBlocksHostnameLoopbackAndRedirect` | `http://localhost:8000`, `http://127.0.0.1.nip.io:8000`, and a `302` redirect to `169.254.169.254` are rejected at dial time. | `SEC-NEW-02` |
| `TestScanEndpointsRequireSuperuser` | Non-superuser gets `403` on `POST /api/scanners/`, `DELETE /api/scanners/{id}/`, `POST /api/scanners/test/`, `POST /api/scan/`. | `SEC-NEW-02` |
| `TestVaultRotateKeyAtomicOnMidLoopFailure` | Inject unreadable/missing error on doc #2; assert doc #1 remains decryptable with `oldVMEK` and `vault_config` is unchanged. | `SEC-NEW-03` |
| `TestBulkEditVaultDocsLockedReturns423` | `rotate`/`merge`/`reprocess` on locked vault doc returns `423` without touching disk files. | `SEC-NEW-04` |
| `TestMergeMultipleVaultEncryptedPDFs` | Merging 2 unlocked vault PDFs produces a valid merged PDF (decrypts both `target` and `source`). | `SEC-NEW-04` |
| `TestMailAccountRejectsPlaintextOnEncryptError` | Verify DB never stores plaintext IMAP/OAuth secrets on encryption failure. | `SEC-NEW-05` |
| `TestAuthMiddlewareDoesNotLeakAPITokenToCookie` | Request with `Authorization: Token <api>` and no cookie does NOT receive `Set-Cookie: sessionid=<api>`. | `SEC-NEW-06` |
| `TestBulkEditObjectsOwnershipAndCustomFields` | Non-superuser cannot reassign `owner_id IS NULL` objects or delete `custom_fields`; superuser deleting custom field succeeds without `no such column` error. | `SEC-NEW-07`, `BE-NEW-03` |
| `TestTrustedProxyGatingConsistent` | Spoofed `X-Forwarded-Proto: https` and `X-Forwarded-For` ignored when `PAPERLESS_TRUSTED_PROXIES` is unset. | `SEC-NEW-08` |
| `TestDeactivateTotpRequiresPassword` | `DELETE /api/profile/totp/` without valid password/TOTP returns `400`/`401`. | `SEC-NEW-09` |
| `TestAdminUserDeactivateRevokesSessions` | Setting `is_active=false` or resetting password in `UsersHandler.Update` deletes `user_sessions` and rotates `auth_token`. | `SEC-NEW-10` |
| `TestSemanticSearchFiltersByOwner` | Non-superuser semantic search never evaluates or returns another user's embeddings. | `SEC-NEW-11` |
| `TestThumbCacheControlPrivate` | `GET /api/documents/{id}/thumb/` returns `Cache-Control: private,...`. | `SEC-NEW-12` |
| `TestSystemStatusDoesNotRunQuickCheckForUser` | Non-superuser hammering `/api/system/status/` does not run `PRAGMA quick_check`. | `SEC-NEW-14` |
| `TestPostDocumentRejectsMagicByteMismatch` | Uploading a file named `fake.pdf` containing `MZ...` returns `400`. | `SEC-NEW-16` |

## 2. External Security Tooling Matrix (Go Stack)

| Tool | Purpose | Command / CI Step |
| :--- | :--- | :--- |
| `gosec` | Go SAST | `gosec ./...` |
| `govulncheck` | Go dependency CVEs | `govulncheck ./...` |
| `gitleaks` | Secret scanning | `gitleaks detect --source .` |
| `trivy` | Container & FS vuln scan | `trivy image <ghcr-image>` |
| `semgrep` | Multi-language SAST | `semgrep --config auto .` |
| **OWASP ZAP** | Live HTTP/API DAST | Baseline + API scan against staging container |
