# Security Test Plan — `paperless-go`

## 1. Automated Security Regression Tests (Go / `go test -race`)

| Test Case | Target Finding | Assertion |
| :--- | :--- | :--- |
| `TestOIDCCallbackRejectsUnverifiedEmailLink` | SEC-001 | Local admin cannot be linked via OIDC UserInfo with matching email/username unless `oidc_sub` matches. |
| `TestOIDCAutoCreateDisabled` | SEC-001 | Returns 403 when `OIDCAutoCreate=false` and user does not exist. |
| `TestSearchAndAutocompleteHideLockedVault` | SEC-002 | Locked vault doc title/content/words never appear in `/api/search/` or `/api/search/autocomplete/`. |
| `TestVaultPerUserIsolation` | SEC-003 | After User A calls `Setup`/`Unlock`/`Recover`/`Rotate`, User B gets `423 Locked` on vault docs. |
| `TestVaultRateLimitIgnoresPort` | SEC-004 | 6 failed attempts from `1.2.3.4:1001`..`1.2.3.4:1006` return `429 Too Many Requests`. |
| `TestVaultRecoverAfterKeyRotation` | SEC-005 | Rotate VMEK, then recover with original Emergency Recovery Key; verify rotated doc decrypts cleanly. |
| `TestMailIDORRejected` | SEC-006 | User B gets `403` on `GetAccount`, `GetRule`, `UpdateRule`, `DeleteRule`, `ListProcessedMail` for User A's records. |
| `TestUploadRejectsHTMLAndSVGInlineXSS` | SEC-007 | Uploading `.html`/`.svg` rejected or served as `attachment` with `nosniff`. |
| `TestCORSPrefixBypassRejected` | SEC-008 | `Origin: http://localhost.evil.com` receives no `Access-Control-Allow-Origin`. |
| `TestBulkEditSetPermissionsRestricted` | SEC-010 | Non-superuser cannot reassign `owner_id` to another user via `/api/documents/bulk_edit/`. |
| `TestSessionExpirationEnforced` | SEC-011 | Expired `user_sessions` row returns `401 Unauthorized`. |
| `TestCSRFNotBypassedByBadAuthHeader` | SEC-020 | POST with valid `sessionid` cookie + invalid `Authorization: Token bad` + missing `X-CSRFToken` returns `403`. |
| `TestActivateTotpRequiresPendingSetup` | SEC-014 | `POST /api/profile/totp/` without prior `GET` returns `400`. |
| `TestSSRFBlocksPrivateAndEncodedIPs` | SEC-029 | Decimal/hex/IPv6-mapped loopback & metadata URLs blocked by `escl` and `workflow` dialer. |
| `TestDecompressionBombBounded` | SEC-026 | Crafted DOCX/PDF stream exceeding limit returns error cleanly without OOM. |
| `TestBulkDownloadNoZipSlip` | SEC-027 | Entry names containing `../` are rejected or stripped to safe relative paths. |

## 2. External & CI Tooling Matrix (Adapted for Go Stack)

| Requested Tool | Applicable? | Replacement / Action |
| :--- | :---: | :--- |
| Bandit | N/A (Python) | `gosec ./...` and `go vet ./...` |
| pip-audit | N/A (Python) | `govulncheck ./...` |
| Semgrep | Yes | `semgrep --config auto` (Go + JS rules) |
| Gitleaks | Yes | `gitleaks detect --source .` |
| Trivy | Yes | `trivy fs .` and `trivy image ghcr.io/goldbull3t/paperless-go:latest` |
| OWASP ZAP | Yes | Baseline + authenticated API scan against staging instance |
| pytest | N/A (Python) | `go test -race -count=1 ./...` |
| Playwright + axe-core | Yes | E2E UI + WCAG 2.2 AA audit on live server |

## 3. Manual Penetration Test Checklist
- Verify `curl http://localhost:8000/metrics` is restricted in production.
- Verify reverse proxy TLS 1.2+/1.3 termination, HSTS, and `PAPERLESS_TRUSTED_PROXIES`.
- Verify restore drill on a clean container using ONLY automated backup archive + documented key recovery procedure.
