# Master Issue Register (Deduplicated) — `paperless-go`

Consolidates Security (`SEC-*`), Backend (`BE-*`), QA (`BUG-*`), Performance (`PERF-*`), UX (`UX-*`), and Accessibility (`A11Y-*`) findings with duplicates merged.

| Priority | Master ID | Linked IDs | Severity | Domain | Summary | Location |
| :---: | :--- | :--- | :---: | :--- | :--- | :--- |
| P0 | **M-001** | SEC-001 | CRITICAL | Security / Auth | OIDC account takeover via unverified email/username linking & ignored `OIDCAutoCreate` | `internal/api/handler_auth.go:1074-1097` |
| P0 | **M-002** | SEC-002 | CRITICAL | Security / Vault | Global Search & Autocomplete leak locked vault documents | `internal/api/handler_search.go:104-125, 532` |
| P0 | **M-003** | BUG-001 | CRITICAL | Data Integrity | `BulkEdit` `merge` deletes source docs without merging PDFs | `internal/api/handler_documents_bulk.go:375-395` |
| P0 | **M-004** | SEC-003, SEC-024 | HIGH | Security / Vault | Cross-user vault bypass (19 global `IsUnlocked()` checks + `unlockedUserID=0` + unguarded `Lock`) | `handler_documents.go`, `handler_documents_bulk.go`, `handler_documents_pdf.go`, `vault.go` |
| P0 | **M-005** | SEC-004 | HIGH | Security / Vault | Rate-limit bypass via `r.RemoteAddr` ephemeral port on `/vault/unlock/` & `/recover/` | `internal/api/handler_vault.go:65, 179` |
| P0 | **M-006** | SEC-005, BE-002, BUG-004 | HIGH | Security / Data | `RotateVaultKey()` breaks recovery key & ignores encrypt errors before shredding | `internal/vault/vault.go:635-668` |
| P0 | **M-007** | BE-001, BUG-006, BUG-017 | HIGH | Data Integrity | Automated backups omit all media; `SystemBackup` omits `archive/` & `thumbnails/` | `internal/backup/manager.go:25-45`; `handler_documents.go:2705-2745` |
| P1 | **M-008** | SEC-006 | HIGH | Security / AuthZ | IDOR/BOLA on mail accounts, mail rules, and processed mail | `internal/api/handler_mail.go` |
| P1 | **M-009** | SEC-007 | HIGH | Security / XSS | Missing upload validation on `PostDocument`; inline serving of active MIME types | `handler_documents.go:1330, 1762`; `handler_share_links.go:461` |
| P1 | **M-010** | SEC-008 | HIGH | Security / CORS | `localhost` prefix CORS bypass with credentials | `internal/api/router.go:53` |
| P1 | **M-011** | SEC-009, BUG-002, UX-001 | HIGH | Security / UI | `/scan` stray JS rendered as raw text + DOM XSS via `innerHTML` | `internal/api/handler_scan.go:741-767` |
| P1 | **M-012** | SEC-010 | HIGH | Security / AuthZ | Non-superuser can reassign doc `owner_id` via `BulkEdit` `set_permissions` | `internal/api/handler_documents_bulk.go:330-350` |
| P1 | **M-013** | SEC-011, SEC-012 | HIGH | Security / Auth | No session TTL enforcement; permanent API tokens mixed with `user_sessions` | `internal/auth/auth.go:183-206` |
| P1 | **M-014** | SEC-013, SEC-014 | HIGH | Security / Auth | Profile password/email & MFA changes lack re-auth; `ActivateTotp` accepts arbitrary secret | `internal/api/handler_auth.go:695-865` |
| P1 | **M-015** | BE-004, BUG-003 | HIGH | Data Integrity | `Merge()` corrupts `zstd:` text blobs & deletes originals on failed merge | `internal/api/handler_documents_pdf.go:115-142` |
| P1 | **M-016** | BE-005, BUG-005, UX-003 | HIGH | Functional / QA | `BulkEdit` `rotate`/`delete_pages`/`edit_pdf`/`remove_password` are fake no-ops | `internal/api/handler_documents_bulk.go:357-405` |
| P1 | **M-017** | BE-006, BUG-007 | HIGH | Data Integrity | PDF ops fail silently on encrypted/vault documents | `internal/api/handler_documents_pdf.go:60-270` |
| P1 | **M-018** | SEC-026 | HIGH | Security / DoS | Unbounded zip/zlib decompression in `office.go` & `parser.go` | `internal/consumer/office.go:108`; `parser.go:397` |
| P1 | **M-019** | SEC-029, SEC-030 | HIGH | Security / SSRF | Bypassable SSRF checks in eSCL & webhooks; webhook posts vault content | `internal/scanner/escl.go:79`; `internal/workflow/engine.go:456, 465` |
| P2 | **M-020** | BE-003, BUG-008 | MEDIUM | Vault Integrity | `ToggleDocument()` ignores crypto errors & leaves plaintext thumbnails | `internal/vault/vault.go:718-765` |
| P2 | **M-021** | SEC-015, SEC-016, SEC-025 | MEDIUM | Security / Privacy | User enumeration; duplicate endpoints & WS broadcasts leak metadata | `handler_users.go`, `handler_documents.go`, `handler_websocket.go` |
| P2 | **M-022** | SEC-018, SEC-019, SEC-020 | MEDIUM | Security / Web | GET logout CSRF, unconditional `X-Forwarded-*`, bad-Auth-header CSRF bypass | `middleware.go`, `router.go`, `sessions.go` |
| P2 | **M-023** | SEC-027, SEC-028, PERF-002, PERF-003 | MEDIUM | Security / Perf | ZIP Slip in `BulkDownload`; unbounded in-memory reads; non-streaming vault | `handler_documents_bulk.go`, `encryption.go`, `handler_documents.go` |
| P2 | **M-024** | PERF-001 | HIGH | Performance | Full unpaginated `SELECT d.id` on every `DocumentsHandler.List` call | `internal/api/handler_documents.go:425-445` |
| P2 | **M-025** | SEC-023, SEC-031, SEC-033 | MEDIUM | Infra / Crypto | Unauthenticated `/metrics`; SMTP STARTTLS downgrade; `0755` data/backup dirs | `router.go`, `smtp.go`, `config.go`, `backup/manager.go` |
| P2 | **M-026** | BE-007, BUG-009, BUG-010, BUG-011 | MEDIUM | Search / QA | Stale FTS title on `zstd:` rename; UTF-8 byte slicing; broken `content__icontains` | `workflow/engine.go`, `handler_search.go`, `handler_documents.go` |
| P2 | **M-027** | BE-009, BUG-012, BUG-014, BUG-016, UX-002 | MEDIUM | Functional / UX | Hardcoded `email_enabled`/`ai_enabled`; `BulkEdit` 200 on forbidden; `TrashAction` vault check | `handler_ui_settings.go`, `handler_documents_bulk.go`, `handler_documents_trash.go` |
| P2 | **M-028** | SEC-017, SEC-021, SEC-022, SEC-036 | MEDIUM | Hardening | Weak CSP, unpruned `mfaChallenges`, static CSPRNG fallback, no OIDC PKCE | `middleware.go`, `handler_auth.go`, `auth.go`, `oidc.go` |
| P3 | **M-029** | UX-004..UX-010, A11Y-001..A11Y-009 | LOW–MED | UX / A11y | Recovery Kit UX, `/scan` labels & alerts, contrast, i18n, shared templates | Custom Go HTML portals |
| P3 | **M-030** | SEC-032, SEC-034, SEC-035, SEC-037, BUG-013, BUG-015 | LOW | Debt / CI | Timing comparisons, plaintext recovery codes, SHA-256 KDF, CI scans, SBOM | Multiple |
