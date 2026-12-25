# Security Test Plan — `paperless-go`

This test plan maps requested Python/Django tooling concepts to the actual **Go 1.26 / SQLite** architecture of `paperless-go` and defines concrete regression test cases for all major findings.

---

## 1. Security Tooling Mapping (Python/Django → Go)

| Requested (Paperless-ngx / Python) | Actual Equivalent (`paperless-go` / Go) | Recommended CI Command |
| :--- | :--- | :--- |
| `bandit` (SAST) | `gosec` + `go vet` | `go vet ./...` and `gosec -exclude-generated ./...` |
| `pip-audit` / `safety` (SCA) | `govulncheck` | `govulncheck ./...` |
| `pytest` (Unit/Integration) | `go test` with race detector | `go test -race -count=1 ./...` |
| Container Scan | `trivy` / `grype` | `trivy image --severity HIGH,CRITICAL paperless-go:test` |
| Secret Scan | `gitleaks` / `trufflehog` | `gitleaks detect --source . --no-banner` |
| Static Frontend Bundle | `npm audit` (if Angular source present) | N/A in this repo (prebuilt `web/static/frontend/` only) |

---

## 2. Authorization & Multi-User Isolation Matrix (`SEC-001`, `SEC-004`, `SEC-009`, `SEC-011`)

Test with 3 identities: **Unauthenticated**, **Standard User A**, **Standard User B**, and **Superuser**.

| Endpoint / Action | Unauth | User B (non-owner) | User A (owner) | Superuser |
| :--- | :---: | :---: | :---: | :---: |
| `GET /api/documents/{A_doc}/` | `401` | `403` | `200` | `200` |
| `GET /api/documents/{vault_doc}/download/` (Superuser unlocked vault) | `401` | `423 Locked` | `423 Locked` | `200` |
| `GET /api/documents/check_duplicate/?phash={A_phash}` | `401` | `{"duplicate":false}` | `200` (`true`) | `200` (`true`) |
| `GET /api/documents/{B_doc}/duplicates/` (same checksum as A) | `401` | Does not list `A_doc` | `200` | `200` |
| `GET /api/mail_accounts/{A_id}/` | `401` | `403` | `200` | `200` |
| `GET/PATCH/DELETE /api/mail_rules/{A_id}/` | `401` | `403` | `200`/`204` | `200`/`204` |
| `GET /api/processed_mail/` | `401` | Only own/shared | Only own/shared | All |
| `GET /api/users/` & `/api/users/{id}/` | `401` | `403` (or minimal self) | `403` (or self) | `200` |
| `POST/PATCH/DELETE /api/custom_fields/` | `401` | `403` | `403` | `200`/`201`/`204` |
| `POST /api/bulk_edit_objects/` (`delete` `custom_fields`) | `401` | `403` | `403` | `200` (and DB clean) |
| `POST /api/bulk_edit_objects/` (`set_permissions` on `owner_id IS NULL`) | `401` | `403` | `403` | `200` |

---

## 3. Authentication, OIDC & Session Tests (`SEC-003`, `SEC-010`, `SEC-012`, `SEC-016`)

1. **OIDC Account Linking:** Mock OIDC UserInfo returning `email: "admin@paperless.local", email_verified: false` and `preferred_username: "admin"`. Assert callback does **not** authenticate as admin or overwrite `users.oidc_sub`.
2. **OIDC State & PKCE:** Assert mismatched/missing `state` returns `400`, and verify authorization URL includes `code_challenge_method=S256` and `nonce` once implemented.
3. **TrustedProxies Spoofing:** With `PAPERLESS_TRUSTED_PROXIES=10.0.0.0/8`, send 6 failed logins from `r.RemoteAddr=192.0.2.50` with varying `X-Forwarded-For` headers. Assert rate limiter still triggers `429 Too Many Requests` on the 6th attempt.
4. **Password Change & Session Revocation:** Change password via `PATCH /api/profile/`. Assert missing/wrong `current_password` fails; after valid change, assert previously issued `sessionid` cookies return `401`.
5. **TOTP Deactivation & Replay:** Verify `DELETE /api/profile/totp/` fails without password/OTP; verify submitting the exact same 6-digit TOTP code twice within 30s is rejected on the second use.

---

## 4. File Upload, Preview XSS & Path Traversal Tests (`SEC-007`, `SEC-013`, `SEC-021`)

1. Upload `evil.html` (`<script>alert(1)</script>`) and `evil.svg` via `POST /api/documents/post_document/` → assert `400 Bad Request`.
2. Upload double-extension files (`invoice.pdf.exe`, `doc.exe.txt.pdf`) via both `PostDocument` and `PostDocumentWebhook` → assert rejected.
3. Upload fake PDF (`%PDF` missing) via `PostDocument` → assert rejected.
4. Verify `GET /api/documents/{id}/preview/` serves non-PDF/non-image files with `Content-Disposition: attachment` and `X-Content-Type-Options: nosniff`.
5. Mock scanner returning `<img src=x onerror=alert(1)>` on `/scan` → verify rendered as plain text (no DOM script execution).
6. Call `BulkDownload` with `follow_formatting: true` and storage path containing `../../etc/passwd` → verify all ZIP entry names stay relative and contain zero `..` segments.

---

## 5. SSRF Tests (`SEC-002`, `SEC-008`)

Test both **eSCL Scanner** (`GET /api/scanners/?url=`, `POST /api/scanners/test/`, `POST /api/scanners/`, `POST /api/scan/scan/`) and **Workflow Webhooks** (`ActionWebhook`) against:
- `http://127.0.0.1:8000/metrics`
- `http://localhost:8000/accounts/login/`
- `http://[::1]:8000/`
- `http://169.254.169.254/latest/meta-data/`
- `http://0xa9fea9fe/latest/meta-data/` and `http://2852039166/`
- `http://[::ffff:169.254.169.254]/`
- Local test server returning `302 Found` with `Location: http://169.254.169.254/`
- eSCL `POST /ScanJobs` returning `201 Created` with `Location: http://127.0.0.1:8000/metrics`

Assert all attempts are blocked before connecting.

---

## 6. Vault & Cryptography Tests (`SEC-001`, `SEC-005`, `SEC-006`, `BE-002`)

1. **Setup Overwrite Protection:** Call `Setup()` twice → assert second call returns error and existing VMEK/documents remain intact.
2. **ChangeMasterPassword When Unlocked:** Unlock vault, call `ChangeMasterPassword("WRONG", "NewStrongPass123!")` → assert error.
3. **Key Rotation + Recovery:** Vault a document, call `RotateVaultKey()`, lock vault, then call `Recover(originalRecoveryKey, "RecoveredPass123!")` → assert decryption of the rotated document succeeds!
4. **Thumbnail Shredding:** Create document with thumbnail PNG in `documents/thumbnails/`, toggle into Vault → assert PNG no longer exists on disk.
5. **Simulated Crypto I/O Failure:** Make destination directory read-only and call `ToggleDocument()` → assert DB `is_vault` remains unchanged (`0`) when encryption fails.

---

## 7. Backup, Restore & Queue Recovery Tests (`BE-001`, `BE-003`, `BE-004`, `BE-006`, `BE-009`)

1. **Bulk Custom Field Delete:** Create custom field + assign to document, call `POST /api/bulk_edit_objects/` (`object_type: "custom_fields"`, `operation: "delete"`) → assert `200 OK` and rows deleted from both tables.
2. **Queue Restart Recovery:** Enqueue task via `POST /api/documents/post_document/`, simulate crash/restart before completion, call `RecoverInterruptedTasks()` → assert task is retried and succeeds.
3. **Backup Completeness:** Create a document with original + archive file, run `GET /api/system/backup/` and scheduled snapshot → verify ZIP/backup includes `paperless.db`, `documents/originals/`, and `documents/archive/`. Restore into fresh directories with matching `.secret_key` and verify `/api/system/integrity/` reports `healthy: true`.
4. **Metrics Auth:** Set `PAPERLESS_METRICS_TOKEN=secret-test-token` → assert unauthenticated `GET /metrics` returns `401` and `Authorization: Bearer secret-test-token` returns `200`.
