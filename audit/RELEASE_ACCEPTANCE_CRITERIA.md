# RELEASE ACCEPTANCE CRITERIA — `paperless-go`

Every box below **must** be checked with reproducible CI or staging evidence before deploying `paperless-go` for confidential or multi-user production workloads.

## 1. Security & Authorization Gate
- [ ] Zero open **CRITICAL** or **HIGH** findings in `MASTER_ISSUE_REGISTER.md` (re-verified independently).
- [ ] Automated AuthZ matrix passes for anonymous, standard user A, standard user B, and superuser across **every** REST endpoint, WebSocket, thumbnail, preview, download, bulk op, share link, mail, scan, and vault route.
- [ ] OIDC login rejects unverified emails, enforces PKCE + `nonce`, and validates ID-token signatures.
- [ ] SSRF tests confirm eSCL scanner and workflow webhooks block loopback, RFC1918, link-local (`169.254.169.254`), IPv6 mapped addresses, and DNS rebinding/redirects.
- [ ] Uploaded HTML/SVG/XML/executable payloads cannot execute script on the app origin.
- [ ] `gosec`, `govulncheck`, `gitleaks`, and `trivy` run in CI with zero unaccepted CRITICAL/HIGH findings.

## 2. Data Integrity, Crypto & Backup Gate
- [ ] Vault multi-user isolation verified: User A unlocking the Vault never grants User B access.
- [ ] Vault thumbnails are confirmed shredded on disk after enclosing/locking; crypto failures return HTTP 5xx and never mutate `is_vault`.
- [ ] Encryption-at-rest full pipeline tested (ingest → OCR → thumbnail → preview → rotate → merge → export → restore).
- [ ] `bulk_edit` `merge`, `rotate`, `edit_pdf`, `delete_pages`, `remove_password` either execute accurately with verified PDF output or return explicit `501` without deleting data.
- [ ] Real backup-and-restore drill succeeds on a clean container/volume (DB + `originals` + `archive` + `thumbnails` + `.secret_key`), verified with SHA-256 checksums.
- [ ] Persistent ingestion queue survives `SIGKILL` / restart without dropping pending documents.

## 3. QA, Reliability & Performance Gate
- [ ] `go test -race -count=1 ./...` passes in CI (both Linux container and target OS).
- [ ] Core packages (`cmd/server`, `internal/api`, `internal/consumer`, `internal/auth`, `internal/crypto`, `internal/exporter`) meet agreed minimum coverage (target ≥75% for security/data paths).
- [ ] Search and statistics benchmarked with ≥10,000 documents (latency p95, RAM, SQLite lock contention recorded).
- [ ] No fake `SUCCESS` or hardcoded `"OK"` responses remain; `AUDITORIA_PARIDADE.md` matches actual implementation.
- [ ] Logs verified free of passwords, tokens, session IDs, API keys, and document contents.

## 4. UI/UX, Accessibility & Operations Gate
- [ ] Playwright E2E covers Login/2FA, Upload, Search, Viewer, Bulk Ops, Vault Lifecycle, Scan, Share Links.
- [ ] `@axe-core/playwright` reports zero CRITICAL/SERIOUS WCAG 2.2 AA violations on all custom Go pages in both **light and OS dark mode**.
- [ ] Responsive layout verified at 375px, 768px, 1280px, and 1920px with zero horizontal overflow.
- [ ] Upgrade, SQLite migration rollback, and emergency Vault recovery procedures documented and dry-run tested.
- [ ] `/metrics` protected by auth/network allowlist in production deployment docs.
