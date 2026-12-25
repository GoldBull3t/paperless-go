# MASTER ISSUE REGISTER (Deduplicated & Reconciled)

Consolidates and deduplicates overlapping findings from **Security/Backend (`SEC-*`, `BE-*`)**, **QA/Reliability (`QA-*`)**, and **UI/UX (`UX-*`)**. Verified against source code at commit `bf24422`.

## Cross-Domain Critical & High Issues

| Master ID | Original IDs | Domain(s) | Severity | Status | File : Line (Verified) | Title / Summary |
|---|---|---|---|---|---|---|
| **MAS-001** | `SEC-001` | Sec, BE, UX | **CRITICAL** | Confirmed | `internal/api/handler_documents.go:104` (+18 sites); `internal/vault/vault.go:265,568` | Cross-user Vault unlock bypass (global `IsUnlocked()` instead of `IsUnlockedForUser`) |
| **MAS-002** | `SEC-003`, `QA-004` | Sec, QA | **CRITICAL** | Confirmed | `internal/api/handler_auth.go:1087-1122`; `internal/oidc/oidc.go:126-225` | OIDC unverified `email`/`preferred_username` auto-linking enables account takeover; missing PKCE/`nonce`/ID-token validation |
| **MAS-003** | `QA-003` | QA, Data Integrity | **CRITICAL** | Confirmed | `internal/api/handler_documents_bulk.go:400-418` | `bulk_edit` `merge` is a no-op stub that soft-deletes originals without merging PDFs (silent data loss) |
| **MAS-004** | `BE-001`, `QA-001` | BE, QA | **CRITICAL** | Confirmed | `internal/api/handler_bulk.go:169` vs `schema.go:175` | Bulk delete of `custom_fields` queries non-existent `custom_field_id` (schema uses `field_id`); always HTTP 500 |
| **MAS-005** | `QA-002` | QA, Data Integrity | **CRITICAL** | Confirmed | `internal/exporter/exporter.go:472` | Importer inserts `customfieldinstance` with non-existent columns and swallows errors |
| **MAS-006** | `UX-001` | UX, QA | **CRITICAL** | Confirmed | `internal/api/handler_scan.go:759-767` | Stray broken JS/HTML outside `</script>` renders visibly inside `/scan` page body |
| **MAS-007** | `UX-002` | UX, A11y | **CRITICAL** | Confirmed | `handler_auth.go:468`, `handler_vault.go:296`, `handler_scan.go:326`, `handler_share_links.go:410,524`, `router.go:576` | Bootstrap v5.3.8 without `data-bs-theme="dark"` → `.text-muted` is **1.01:1** contrast in OS dark mode |
| **MAS-008** | `SEC-013`, `UX-003` | Sec, UX | **CRITICAL** | Confirmed | `internal/api/handler_scan.go:740-747,753` | Unescaped `innerHTML` DOM XSS on `/scan` (`t.result`, `err.message`) |
| **MAS-009** | `SEC-002` | Sec, QA | **HIGH** | Confirmed | `internal/scanner/escl.go:86-88,145,389-401`; `handler_scan.go:36-218` | eSCL scanner SSRF (bypassable 3-host blocklist, follows redirects) + missing `requireSuperuser` |
| **MAS-010** | `SEC-004`, `QA-013` | Sec, QA | **HIGH** | Confirmed | `internal/api/handler_mail.go:93,97,336,460,478,631,766,777` | IDOR/BOLA on mail accounts, rules, and processed mail; arbitrary owner reassignment |
| **MAS-011** | `SEC-005` | Sec | **HIGH** | Confirmed | `internal/vault/vault.go:195-270,449-495,577-695` | Vault key management flaws (`Setup` overwrites config, `ChangeMasterPassword` skips old password check when unlocked, `RotateVaultKey` skips re-wrapping recovery key) |
| **MAS-012** | `SEC-006`, `BE-002` | Sec, BE | **HIGH** | Confirmed | `internal/vault/vault.go:647-663,730-764` | Vault thumbnails never shredded (contradicts `VAULT_SECURITY_MODEL.md:82`) and crypto errors swallowed (`_ =`) |
| **MAS-013** | `SEC-007` | Sec | **HIGH** | Confirmed | `internal/api/handler_documents.go:1299-1326,1762-1763` | Stored XSS via unvalidated Web UI uploads + same-origin inline preview |
| **MAS-014** | `QA-006`, `QA-008` | QA, Crypto | **HIGH** | Confirmed | `handler_documents_pdf.go:70,134,217,224,257`; `consumer.go:489-504` | OCR, Office conversion, thumbnailing, and PDF mutation endpoints run directly on encrypted-at-rest files and return 200 OK |
| **MAS-015** | `QA-007` | QA, Data Integrity | **HIGH** | Confirmed | `internal/api/handler_documents_pdf.go:118` | `Merge` concatenates raw zstd-compressed `content` strings with `\n\n` |
| **MAS-016** | `QA-009`, `QA-010` | QA, Search | **HIGH** | Confirmed | `handler_search.go:117,552`; `handler_documents.go:349-355` | SQL `LIKE` executed against zstd-compressed `content` |
| **MAS-017** | `BE-003` | BE, Reliability | **HIGH** | Confirmed | `internal/queue/queue.go:180`; `handler_documents.go:1388,1558`; `handler_scan.go:265` | HTTP ingestion uses non-persistent `q.Enqueue()`, losing jobs on restart |
| **MAS-018** | `BE-004`, `QA-018` | BE, QA, DR | **HIGH** | Confirmed | `internal/backup/manager.go:25-44`; `handler_documents.go:2559,2690-2716` | Incomplete backups: scheduled omits `media/`; manual omits `archive/` & `thumbnails/`; neither backs up `.secret_key` |
| **MAS-019** | `QA-005`, `QA-014`, `QA-015`, `QA-016`, `QA-017` | QA, Parity | **HIGH** | Confirmed | `handler_documents_bulk.go:382-425`; `handler_tasks.go:239-260`; `handler_share_links.go:751-929`; `handler_statistics.go:154-166`; `handler_search.go:417-419` | Stubbed / hardcoded endpoints contradicting `AUDITORIA_PARIDADE.md`'s 100% claim |
| **MAS-020** | `SEC-009`, `QA-011` | Sec, QA | **HIGH** | Confirmed | `handler_users.go:199,243,435,468` | `users` and `groups` List/Get lack `requireSuperuser` check |
| **MAS-021** | `UX-004` | UX, Sec | **HIGH** | Confirmed | `internal/api/handler_vault.go:33-36,140-143,169-171,217-220` | `/vault` exposes superuser-only controls to standard users without role gating or proper JSON errors |
| **MAS-022** | `UX-005`, `UX-006` | UX, A11y | **HIGH** | Confirmed | `handler_auth.go:520,580`; `handler_vault.go:554,577,584` | Severe contrast failures: `#eab308` (1.92:1), `#ffc107` (1.63:1), `#1f7a2d` dark-mode text (2.83:1) |
| **MAS-023** | `UX-007`, `UX-008`, `UX-009`, `UX-010` | UX, A11y | **HIGH** | Confirmed | `handler_vault.go:678-743`; `handler_schema.go:213,219`; `middleware.go:25` | Silent failures in `/vault`, missing `<h1>`/`<main>`/`<label>`/`aria-live`, ReDoc Google Fonts blocked by CSP, no nav link from Angular SPA to `/vault`/`/scan` |

## Additional Medium & Low Issues
See the complete line-by-line registers for all remaining MEDIUM and LOW findings:
- Security & Backend: [VULNERABILITY_REGISTER.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/VULNERABILITY_REGISTER.md) (`SEC-008`, `SEC-010`–`SEC-019`, `BE-005`–`BE-012`)
- QA & Reliability: [BUG_REGISTER.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/BUG_REGISTER.md) (`QA-012`, `QA-019`–`QA-050`)
- UI/UX & Accessibility: [UX_AUDIT.md](file:///C:/Users/Bernas/.gemini/antigravity/scratch/paperless-go/audit/UX_AUDIT.md) (`UX-011`–`UX-025`)

## Verified False Positives / Mitigated Items
- `SEC-020`: `docker-compose.yml:11` placeholder key is actively rejected in `internal/config/config.go:216`.
- `SEC-021`: `FormatStoragePath` strips `..` traversal sequences.
- `SEC-022`: Audited `fmt.Sprintf` SQL constructions use static identifiers/placeholders, not raw user strings.
