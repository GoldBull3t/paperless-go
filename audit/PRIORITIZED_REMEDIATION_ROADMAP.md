# Prioritized Remediation Roadmap — `paperless-go`

## PHASE 1 — Critical Security & Data Integrity (P0)
- **P1.1 (`M-001`):** Fix OIDC account linking & enforce `OIDCAutoCreate`.
- **P1.2 (`M-002`):** Filter `is_vault = 0` in global Search, vector search, and Autocomplete.
- **P1.3 (`M-003`):** Fix `BulkEdit` `merge` (no deleting originals without actual PDF merge).
- **P1.4 (`M-004`):** Replace all 19 global `h.vm.IsUnlocked()` checks with `IsUnlockedForUser(user.ID)`; scope `Setup`/`Recover`/`Rotate` and `Lock`.
- **P1.5 (`M-005`):** Fix `r.RemoteAddr` port rate-limit bypass on `/vault/unlock/` & `/recover/`.
- **P1.6 (`M-006`):** Re-wrap `recovery_wrapped_key_hex` in `RotateVaultKey()` and fail before shredding on crypto error.
- **P1.7 (`M-007`):** Include full `media/documents/` tree in automated and on-demand backups; document key backup.

## PHASE 2 — High-Priority Security & Functional Fixes (P1)
- **P2.1 (`M-008`):** Enforce ownership checks across all `handler_mail.go` endpoints.
- **P2.2 (`M-009`):** Enforce `ValidateAttachment` in `PostDocument` and safe `Content-Disposition: attachment` for active MIME types.
- **P2.3 (`M-010`):** Fix CORS `localhost` prefix bypass.
- **P2.4 (`M-011`):** Remove stray JS text & fix `innerHTML` DOM XSS in `handler_scan.go`.
- **P2.5 (`M-012`):** Restrict `BulkEdit` `set_permissions` owner reassignment.
- **P2.6 (`M-013`, `M-014`):** Enforce session TTL; separate API tokens from sessions; require re-auth on password/email/MFA changes; enforce pending setup secret on `ActivateTotp`.
- **P2.7 (`M-015`, `M-016`, `M-017`):** Fix `Merge` zstd corruption & error gate; implement or disable `BulkEdit` PDF stubs; decrypt/re-encrypt in PDF operations.
- **P2.8 (`M-018`, `M-019`):** Bound decompression (`io.LimitReader`); add post-DNS SSRF dialer control hook; block vault content in workflow webhooks.

## PHASE 3 — Backend Reliability & Performance (P2)
- **P3.1 (`M-020`):** Check crypto errors and shred thumbnails in `ToggleDocument()`.
- **P3.2 (`M-023`, `M-024`):** Fix ZIP Slip in `BulkDownload`, stream vault decryption (`PPLX:VAULT:2`), optimize `DocumentsHandler.List` pagination.
- **P3.3 (`M-025`, `M-026`, `M-027`):** Authenticate `/metrics`, fail closed on missing SMTP `STARTTLS`, chmod `0700` data/backup dirs, fix UTF-8 slicing, FTS title trigger, `content__icontains`, real `ui_settings` flags, and `TrashAction` vault guard.
- **P3.4 (`M-021`, `M-022`, `M-028`):** Restrict user directory listing, duplicate leaks, WS pre-doc leaks, CSRF/proxy header flaws, `mfaChallenges` pruning, CSPRNG fail-closed, PKCE, and CSP hardening.

## PHASE 4 — UI/UX & Accessibility Improvements (P3)
- **P4.1 (`M-029`):** Emergency Kit checkbox/download, `/scan` inline alerts/delete/labels, contrast fixes, `prefers-reduced-motion`, mobile PDF share fallback.

## PHASE 5 — Architectural Improvements & CI/CD
- **P5.1:** Consolidate custom Go HTML portals into shared `embed.FS` templates with i18n (`en-US`, `pt-PT`, `pt-BR`) and theme sync.
- **P5.2:** Enable Linux CI `-race` tests, `govulncheck`, `gosec`, `gitleaks`, `trivy`, SBOM/provenance, and Playwright + `axe-core` E2E tests.

## PHASE 6 — Final Production Validation
- Execute full [RELEASE_ACCEPTANCE_CRITERIA.md](file:///c:/Users/Bernas/Downloads/paperless-go-main/audit/RELEASE_ACCEPTANCE_CRITERIA.md) and real backup/restore drill before go-live.
