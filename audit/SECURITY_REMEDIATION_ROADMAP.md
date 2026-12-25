# Security Remediation Roadmap — `paperless-go`

## Sprint 1 (Immediate — P0 Blockers, 1–3 days)
1. **Fix OIDC Account Takeover (`SEC-001`):** Match existing users only by `oidc_sub` (or explicit admin-verified linking). Enforce `cfg.OIDCAutoCreate`.
2. **Fix Vault Leakage in Search & Autocomplete (`SEC-002`):** Add `is_vault = 0` guard when `!h.vm.IsUnlockedForUser(user.ID)` in `Search`, semantic vector search, and `Autocomplete`.
3. **Fix Cross-User Vault Isolation (`SEC-003`):** Replace all 19 global `h.vm.IsUnlocked()` calls with `IsUnlockedForUser(user.ID)`. Set `unlockedUserID` in `Setup`, `Recover`, and `RotateVaultKey`. Restrict `Lock` to unlock owner or superuser (`SEC-024`).
4. **Fix Vault Rate-Limit Bypass (`SEC-004`):** Strip port via `net.SplitHostPort` and honor `PAPERLESS_TRUSTED_PROXIES`. Add rate limits to `ChangePassword` and `RotateKey`.
5. **Fix Vault Key Rotation & Toggle Integrity (`SEC-005`, `BE-002`, `BE-003`):** Check encryption errors before shredding or committing DB; re-wrap `recovery_wrapped_key_hex` with `newVMEK`; shred pre-existing thumbnails when moving docs to vault.

## Sprint 2 (High Severity — P1, 1 week)
6. **Enforce Mail & User Authorization (`SEC-006`, `SEC-015`):** Add ownership checks to `GetAccount`, `GetRule`, `UpdateRule`, `DeleteRule`, `ListProcessedMail`. Override client-supplied `owner_id`. Require superuser for `UsersHandler.List/Get` and `Groups`.
7. **Fix Upload & Preview XSS (`SEC-007`, `SEC-009`):** Call `ValidateAttachment` in `PostDocument`. Serve dangerous MIME types as `attachment` in `Preview` and `PublicAccess`. Fix `innerHTML` XSS in `handler_scan.go` (and remove duplicate `</script>` tag).
8. **Fix CORS & CSRF Flaws (`SEC-008`, `SEC-018`, `SEC-020`):** Parse origin URL for exact host match; prevent cookie fallback when `Authorization` header is present; use `subtle.ConstantTimeCompare`; require POST+CSRF on logout.
9. **Harden Session & MFA Lifecycle (`SEC-011`, `SEC-012`, `SEC-013`, `SEC-014`, `SEC-021`, `SEC-022`):** Enforce `expires_at` TTL on `user_sessions`; separate API tokens from sessions; require current password on profile password/MFA changes; enforce pending setup secret on `ActivateTotp`; prune `mfaChallenges`; fail closed on CSPRNG errors.
10. **Fix `BulkEdit` `set_permissions` & Duplicate Metadata Leaks (`SEC-010`, `SEC-016`):** Restrict owner reassignment; filter `CheckDuplicate` (pHash) and `GetDuplicates` by owner and vault state.

## Sprint 3 (Defense-in-Depth — P2, 1–2 weeks)
11. **SSRF Dialer Control Hook (`SEC-029`, `SEC-030`):** Reject loopback, link-local, metadata, and RFC1918 targets after DNS resolution in `escl.go` and `workflow/engine.go`. Never send vault document content to webhooks.
12. **File Processing Hardening (`SEC-026`, `SEC-027`, `SEC-028`):** Bound decompression (`io.LimitReader`), sanitize ZIP entry names in `BulkDownload`, and stream uploads/emails/vault decryption (`PPLX:VAULT:2`).
13. **SMTP & Proxy Hardening (`SEC-019`, `SEC-031`, `SEC-023`, `SEC-033`):** Fail closed if `STARTTLS` missing when `UseTLS=true`; gate `X-Forwarded-*` on `TrustedProxies`; authenticate `/metrics`; chmod `data/` and `backups/` to `0700`.
14. **Complete Backup Coverage (`BE-001`):** Back up `paperless.db`, `originals/`, `archive/`, `thumbnails/`, and `.secret_key` (encrypted) with verified restore test.

## Sprint 4 (Hardening & CI — P3, ongoing)
15. Add PKCE + ID token verification (`SEC-036`), hash recovery codes (`SEC-037`), tighten CSP (`SEC-017`), upgrade `DeriveKey` (`SEC-032`), enable CI `govulncheck`, `gitleaks`, `trivy`, SBOM, and provenance (`SEC-035`).
