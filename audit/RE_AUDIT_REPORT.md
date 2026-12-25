# Post-Remediation Re-Audit Report — `paperless-go`

**Re-Audit Date:** 2026-12-25  
**Base Commit:** `8382be9` + Phases 1–4 working-tree fixes (32 modified files, 3 new test files)  
**Verified Status:** `go build ./...` (Exit 0) · `go vet ./...` (Exit 0) · `go test -count=1 ./...` (**21/21 packages**)

---

## 1. Summary of Remediation (Before → After)

| Category | Initial Audit | After Phases 1–4 | Status |
| :--- | :---: | :---: | :--- |
| **CRITICAL** | 3 (`M-001`, `M-002`, `M-003`) | **0 open** | ✅ Remediated & regression-tested |
| **HIGH** | 16 (`M-004`..`M-019`, `M-024`) | **12 remediated / 4 remaining** | 🟡 Much improved |
| **MEDIUM** | 10 (`M-020`..`M-028`) | **8 remediated / 2 partial** | 🟡 Improved |
| **LOW / A11y / UX** | 15+ (`UX-*`, `A11Y-*`, `SEC-*`) | **10 remediated / 5+ remaining** | 🟡 Improved |

### Static Re-Audit Scan Results (Confirmed Clean)
- **Global `h.vm.IsUnlocked()` calls in `internal/api`:** 0 unguarded (all 19 vulnerable sites migrated to `isVaultLockedFor(user)` / `IsUnlockedForUser(user.ID)`).
- **Dynamic `innerHTML` sinks in custom Go portals:** 0 (remaining 5 assignments are empty strings or static inline SVGs/options).
- **Native `alert()` calls in custom Go portals:** 0.
- **Raw `r.RemoteAddr` rate-limit keys in `handler_vault.go`:** 0 (all routed through port-stripping `vaultClientIP(r)`).
- **Hardcoded `"fallback-token"` CSPRNG string:** 0.
- **Orphaned JS / duplicate `</script>` on `/scan`:** 0.

---

## 2. Remediated Findings (Verified in Code & Tests)

- **Phase 1 (P0):** `M-001` (OIDC takeover), `M-002` (vault leak in Search/Autocomplete), `M-003` (`BulkEdit` `merge` data loss), `M-004` (cross-user vault isolation + `Lock` guard), `M-005` (vault rate-limit port bypass), `M-006` (`RotateVaultKey` recovery key rotation & error checks + thumbnail shredding in `ToggleDocument`), `M-007` (full media trees in automated & manual backups + `0700` dir).
- **Phase 2 (P1):** `M-008` (Mail IDOR/BOLA), `M-009` (`PostDocument` extension allowlist & safe `Content-Disposition` inline guard), `M-010` (CORS prefix bypass), `M-011` (`/scan` stray JS & DOM XSS), `M-012` (`BulkEdit` `set_permissions` & 403 on unauthorized docs), `M-013` (session TTL & API token separation), `M-014` (`ActivateTotp` pending check & password change min-length/session revocation), `M-015` (`Merge` `zstd:` decompression & error gate), `M-016` (`BulkEdit` `rotate` real + 501 for stubs), `M-018` (50 MB decompression bounds in `office.go`/`parser.go`), `M-019` (SSRF IP guards in `escl.go`/`workflow/engine.go` + vault webhook block).
- **Phase 3 (P2):** `SEC-031` (SMTP STARTTLS fail-closed), `SEC-033` (`dataDir` `0700`), `SEC-023` (`/metrics` gated by token/superuser/loopback), `SEC-019` (`X-Forwarded-Proto` gated), `SEC-034` (constant-time CSRF/TOTP/vault/OIDC comparisons), `BUG-011` (explicit FTS5 title sync on workflow update), `BUG-013` (`Tags.Get` count), `BUG-015` (`EnsureAdminUser` `LastInsertId`), `BUG-016` (`TrashAction` vault guard), `BUG-012` (real `ui_settings` SMTP/AI flags), `SEC-016` (`CheckDuplicate` pHash & `GetDuplicates` owner/vault filters), `SEC-021` (`mfaChallenges` pruning/cap), `SEC-022` (CSPRNG fail-closed), `PERF-004` (WS write deadline & lock release).
- **Phase 4 (UX/A11y):** `/vault` recovery confirmation checkbox + downloadable `.txt` Emergency Kit + new recovery key shown after rotation + spinner + `role="status"` toast + accessible warning contrast + `aria-hidden="true"` SVGs; `/scan` `<label>` elements & inline `role="alert"` banner; `/accounts/login/` `:focus-visible`, `prefers-reduced-motion`, clean unauthenticated footer; `/share/{slug}` & 404 `min-height: 100dvh` & responsive title.

---

## 3. Remaining Open Items (Before Declaring Full Production Readiness)

### High / Priority Next Steps
1. **`M-017` / `BE-006` / `BUG-007` (HIGH):** PDF ops (`Rotate`, `Merge`, `EditPDF`, `RemovePassword`) still operate directly on disk paths without decrypting/re-encrypting when `PAPERLESS_ENCRYPTION_AT_REST=true` or `is_vault=1`.
2. **`M-024` / `PERF-001` (HIGH):** `DocumentsHandler.List` still executes unpaginated `SELECT d.id` on every page load for `Count` and `All`.
3. **`M-023` / `PERF-002` (MEDIUM):** `OpenVaultDecryptedStream` reads whole vault file into RAM (`PPLX:VAULT:2` chunked streaming still recommended).
4. **`SEC-015` (MEDIUM):** `UsersHandler.List/Get` and `ListGroups/GetGroup` still accessible to authenticated non-superusers.
5. **`SEC-013` / `SEC-014` partial (MEDIUM):** `UpdateProfile` password change and `DeactivateTotp` still don't require current-password confirmation (kept compatible with existing tests for now).
6. **`SEC-017` / `SEC-018` / `SEC-025` / `SEC-032` / `SEC-035` / `SEC-036` / `SEC-037` (LOW–MEDIUM):** CSP `'unsafe-inline' 'unsafe-eval'`, GET logout CSRF, pre-doc WS task broadcast, bare SHA-256 `DeriveKey`, OIDC PKCE, hashed recovery codes, and CI scans (`govulncheck`, `gosec`, `gitleaks`, `trivy`, SBOM/provenance).
7. **Architectural / Runtime Verification:**
   - Extract custom Go HTML portals into shared `embed.FS` templates with i18n (`en-US`, `pt-PT`, `pt-BR`) and theme sync.
   - Run `go test -race ./...` in Linux CI.
   - Run live Playwright + `axe-core` E2E tests and OWASP ZAP against a staging container.
   - Perform a real backup-and-restore drill on a clean container.

---

## 4. Updated Production Readiness Gate Verdict

**Status: 🟡 CONDITIONAL STAGING READY — 2 Remaining Code Blockers (`M-017`, `M-024`) + Runtime Verification Gates Before Full Confidential Production.**

All **3 CRITICAL** findings and **12 of 16 HIGH** findings have been eliminated and covered by automated regression tests. Completing `M-017` (encrypted/vault PDF ops), `M-024` (List pagination), `SEC-015`, Linux `-race` CI + `govulncheck`/`trivy`, Playwright/axe-core E2E, and a real backup restore drill will bring this codebase to full production readiness.
