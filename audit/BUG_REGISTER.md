# Bug Register — `paperless-go`

> **Target Repository:** `C:\Users\Bernas\.gemini\antigravity\scratch\paperless-go`  
> **Architecture Note:** `paperless-go` is a Go 1.26 single-binary reimplementation of Paperless-ngx using SQLite WAL + FTS5 (`modernc.org/sqlite`), `go-chi/chi/v5`, `gorilla/websocket`, `pdfcpu`, `tesseract-ocr`, `poppler-utils`, and the bundled Angular v3.3.2 frontend. It is **not** Django/Python/Celery/Redis/PostgreSQL.  
> **Audit Policy:** Evidence-based static code inspection + real `go test` execution. No bugs, timings, or metrics are fabricated. Each item is explicitly marked **Confirmed bug** or **Potential problem**.

---

## Summary Table

| ID | Severity | Status | Area | File:Line | Title |
| :--- | :--- | :--- | :--- | :--- | :--- |
| QA-001 | CRITICAL | Confirmed bug | Bulk Objects / DB | `internal/api/handler_bulk.go:164` | Bulk delete of custom fields references non-existent column `custom_field_id` |
| QA-002 | CRITICAL | Confirmed bug | Exporter / Import | `internal/exporter/exporter.go:472` | Importer inserts `customfieldinstance` using non-existent columns |
| QA-003 | CRITICAL | Confirmed bug | Bulk Edit / Data Loss | `internal/api/handler_documents_bulk.go:354-370` | `bulk_edit` `merge` is a no-op stub that soft-deletes originals without merging PDFs |
| QA-004 | CRITICAL | Confirmed bug | Auth / OIDC | `internal/api/handler_auth.go:1089` | OIDC account linking matches unverified email/username (account takeover risk) |
| QA-005 | HIGH | Confirmed bug | Bulk Edit / PDF | `internal/api/handler_documents_bulk.go:336-352, 373-379` | `bulk_edit` `rotate`, `delete_pages`, `edit_pdf`, `remove_password` are no-op stubs |
| QA-006 | HIGH | Confirmed bug | PDF / Encryption | `internal/api/handler_documents_pdf.go:70,134,217,224,257` | PDF operations ignore encryption-at-rest and silently report HTTP 200 OK on failure |
| QA-007 | HIGH | Confirmed bug | PDF Merge / Search | `internal/api/handler_documents_pdf.go:118` | `Merge` concatenates raw zstd-compressed `content` strings with `\n\n` |
| QA-008 | HIGH | Confirmed bug | Consumer / Encryption | `internal/consumer/consumer.go:489-504` | OCR archive, Office conversion, and thumbnail generation run on encrypted file on disk |
| QA-009 | HIGH | Confirmed bug | Search / Autocomplete | `internal/api/handler_search.go:117,552` | `Search` fallback and `Autocomplete` run SQL `LIKE` on zstd-compressed `content` |
| QA-010 | HIGH | Confirmed bug | Documents / Search | `internal/api/handler_documents.go:349-355` | `content__icontains` filter fails on zstd-compressed `documents.content` |
| QA-011 | HIGH | Confirmed bug | Security / Access Control | `internal/api/handler_users.go:199,243,435,468` | `users` and `groups` List/Get endpoints lack `requireSuperuser` check |
| QA-012 | HIGH | Confirmed bug | Security / Auth | `internal/api/middleware.go:57-67` | Token-authenticated requests copy static `auth_token` into `sessionid` cookie |
| QA-013 | HIGH | Confirmed bug | Security / Mail | `internal/api/handler_mail.go:97,460,336` | `GetAccount`/`GetRule` lack ownership checks; `UpdateAccount` allows arbitrary owner reassignment |
| QA-014 | HIGH | Confirmed bug | Tasks / Parity | `internal/api/handler_tasks.go:239-260` | `POST /api/tasks/run/` is a stub that inserts fake `SUCCESS` rows without running work |
| QA-015 | HIGH | Confirmed bug | Share Links / Parity | `internal/api/handler_share_links.go:751-929` | Share link bundles have no public access/download endpoint despite parity claim |
| QA-016 | HIGH | Confirmed bug | Status / Parity | `internal/api/handler_statistics.go:154-166` | `GET /api/status/` returns hardcoded fake task/index/classifier/sanity timestamps |
| QA-017 | HIGH | Confirmed bug | Search / Parity | `internal/api/handler_search.go:417-419` | Global search hardcodes empty `groups`, `mail_rules`, and `mail_accounts` facets |
| QA-018 | HIGH | Confirmed bug | Backup / DR | `internal/api/handler_documents.go:2559` | `SystemBackup` omits `documents/archive` and `documents/thumbnails` |
| QA-019 | MEDIUM | Confirmed bug | Search / Ranking | `internal/api/handler_search.go:104` | `ORDER BY bm25(...) ASC` ranks non-FTS fallback matches (NULL) ahead of best FTS matches |
| QA-020 | MEDIUM | Confirmed bug | Documents / Search | `internal/api/handler_documents.go:100` | Punctuation-only `query` produces empty `safeFTS`, silently returning all documents |
| QA-021 | MEDIUM | Confirmed bug | Mail / Defaults | `internal/database/schema.go:63` | `mail_accounts` defaults `imap_port=993` with `imap_security=2` (StartTLS instead of SSL/TLS mode 3) |
| QA-022 | MEDIUM | Confirmed bug | Mail Fetcher | `internal/consumer/mail_fetcher.go:257-285` | Unbounded `io.ReadAll` on IMAP body; ignores `rule.action` and metadata assignment fields |
| QA-023 | MEDIUM | Confirmed bug | Mail Fetcher | `internal/consumer/mail_fetcher.go:383` | Failed attachment ingestion still logs `IGNORED_NO_ATTACHMENTS` and skips UID forever |
| QA-024 | MEDIUM | Confirmed bug | Mail Fetcher | `internal/consumer/mail_fetcher.go:196` | Unchecked `mf.cfg.SecretKey` dereference on OAuth2 path (nil-pointer panic risk) |
| QA-025 | MEDIUM | Confirmed bug | Scanner / eSCL | `internal/scanner/escl.go:142,400,438` | HTTPS fallback leaks `altResp.Body`; unbounded page reads; merge error drops pages 2..N |
| QA-026 | MEDIUM | Confirmed bug | AI Providers | `internal/ai/provider.go:180-210,415-450` | `defer resp.Body.Close()` inside loop leaks HTTP connections on batch embeddings |
| QA-027 | MEDIUM | Confirmed bug | Workflow Engine | `internal/workflow/engine.go:343-348,370` | `ActionEmail` sends no attachments; `ActionWebhook` logs success before request runs |
| QA-028 | MEDIUM | Confirmed bug | Similarity / FTS5 | `internal/consumer/similarity.go:133-140` | Unquoted `NEAR` (len 4 English word) can trigger FTS5 syntax error in `FindFuzzyDuplicates` |
| QA-029 | MEDIUM | Confirmed bug | Queue / Recovery | `internal/queue/queue.go:116-126,183` | Recovery drops tasks beyond channel cap (100); `EnqueuePersistent` blocks caller if full |
| QA-030 | MEDIUM | Confirmed bug | Consumer / Trash | `internal/consumer/consumer.go:167` | Duplicate checksum check omits `AND deleted_at IS NULL` (conflicts with `PostDocument`) |
| QA-031 | MEDIUM | Confirmed bug | Security / MFA | `internal/api/handler_auth.go:845` | `DeactivateTotp` disables 2FA with no password or TOTP confirmation |
| QA-032 | MEDIUM | Confirmed bug | Exporter / Import | `internal/exporter/exporter.go:62-240,564` | `Export` skips custom field values/notes/users/workflows; `Import` swallows errors and writes raw zstd to FTS |
| QA-033 | MEDIUM | Confirmed bug | Metadata / Memory | `internal/api/handler_documents.go:1966` | `extractMetadataForFile` calls `os.ReadFile` on full document (up to 500MB) |
| QA-034 | MEDIUM | Confirmed bug | Email / Memory | `internal/api/handler_documents.go:2784` | `sendDocumentsEmail` loads all full attachments into RAM via `io.ReadAll` |
| QA-035 | MEDIUM | Confirmed bug | Statistics / Perf | `internal/api/handler_statistics.go:71-83` | Full-table OCR decompression on every `GET /api/statistics/` call |
| QA-036 | MEDIUM | Confirmed bug | Security / SSRF | `internal/workflow/engine.go:370`; `internal/scanner/escl.go:75` | SSRF blocklist only checks 3 cloud metadata hostnames (no RFC1918/loopback/redirect checks) |
| QA-037 | MEDIUM | Confirmed bug | Metadata Counts | `internal/api/handler_tags.go:154`; `internal/api/handler_correspondents.go:35,134` | `document_count` includes soft-deleted and other users' documents |
| QA-038 | LOW | Confirmed bug | Permissions / Bulk | `internal/api/handler_documents_bulk.go:315-334`; `internal/api/handler_bulk.go:40-75` | `set_permissions` ignores view/change user/group lists; only sets `owner_id` |
| QA-039 | LOW | Confirmed bug | Security / Auth | `internal/api/handler_mail.go:167` | Stores IMAP password/OAuth tokens in plaintext if `SecretKey` is empty or encryption fails |
| QA-040 | LOW | Confirmed bug | UI Settings | `internal/api/handler_ui_settings.go:230-238` | Hardcodes `email_enabled: true` and `ai_enabled: true` regardless of server config |
| QA-041 | LOW | Confirmed bug | Tasks / AuthZ | `internal/api/handler_tasks.go:175` | `Acknowledge` lacks `requireSuperuser` check |
| QA-042 | LOW | Confirmed bug | Queue / Events | `internal/queue/queue.go:253,300,340,368` | WebSocket task updates hardcode `Type: "file_handling"` |
| QA-043 | LOW | Confirmed bug | Config / REST | `internal/api/handler_config.go:47-50` | `GET /api/config/` performs DB `INSERT` side effect when table is empty |
| QA-044 | LOW | Potential problem | Queue / Goroutines | `internal/queue/queue.go:268-290` | Timed-out task goroutine is not joined if handler ignores `ctx` cancellation |
| QA-045 | LOW | Potential problem | Consumer / Concurrency | `internal/consumer/consumer.go:446` | Unbounded `go c.clf.Train()` spawned per consumed document with no debounce/mutex |
| QA-046 | LOW | Potential problem | Mail / Memory | `internal/consumer/mail_fetcher.go:404` | `IngestEmailFile` reads entire `.eml` into memory and discards (`_ = data`) |
| QA-047 | LOW | Potential problem | CSRF / Timing | `internal/api/middleware.go:159` | CSRF cookie/header comparison uses `!=` instead of `subtle.ConstantTimeCompare` |
| QA-048 | LOW | Potential problem | Preview / HTTP | `internal/api/handler_documents.go:1808` | `Preview` omits `Content-Length`, `Range` support, and Bit-Rot integrity check |
| QA-049 | LOW | Potential problem | Security / AuthZ | `internal/api/handler_bulk.go:160` | Bulk delete of `custom_fields` lacks `requireSuperuser` check (currently masked by QA-001) |
| QA-050 | LOW | Potential problem | Search / Perf | `internal/api/handler_search.go:45` | Hybrid semantic search scans & JSON-decodes every row in `document_embeddings` per query |

---

## Detailed Defect Entries

### QA-001 — Bulk delete of custom fields fails due to wrong column name
- **Severity:** CRITICAL | **Type:** Confirmed bug
- **Affected Feature:** Bulk object deletion (`POST /api/bulk_edit_objects/`)
- **Location:** `internal/api/handler_bulk.go:164` (schema at `internal/database/schema.go:177-182`)
- **Repro Steps:** Call `POST /api/bulk_edit_objects/` with `{"object_type":"custom_fields","operation":"delete","objects":[1]}`.
- **Expected:** Custom field and its `document_custom_fields` rows are deleted atomically; HTTP 200.
- **Actual:** SQL fails with `no such column: custom_field_id`, rolls back the transaction, and returns HTTP 500.
- **Root Cause:** Query uses `WHERE custom_field_id = ?`, while schema defines `field_id`.
- **Business Impact:** Bulk deletion of custom fields is 100% broken for all users.
- **Fix:** Change `custom_field_id` to `field_id` and add `requireSuperuser(w, r)` check (see QA-049).
- **Regression Test:** `TestBulkEditObjects_DeleteCustomFields` in `internal/api/audit_fixes_test.go`.

### QA-002 — Exporter importer references non-existent `document_custom_fields` columns
- **Severity:** CRITICAL | **Type:** Confirmed bug
- **Affected Feature:** Document import (`paperless-go import`)
- **Location:** `internal/exporter/exporter.go:472` (schema at `internal/database/schema.go:177-182`)
- **Repro Steps:** Import a `manifest.json` containing a `documents.customfieldinstance` entry.
- **Expected:** Custom field value is inserted into `document_custom_fields`.
- **Actual:** `INSERT` fails silently (`_, _ = db.Exec(...)`) because columns `custom_field_id`, `value_bool`, `value_date`, and `value_number` do not exist.
- **Root Cause:** Schema drift between `exporter.go` and `schema.go` (table only has `document_id`, `field_id`, `value_text`).
- **Business Impact:** Silent loss of all custom field values during migrations from Paperless-ngx.
- **Fix:** Serialize typed values to JSON in `value_text` using column `field_id`, and propagate DB errors instead of ignoring them.
- **Regression Test:** `TestImporter_CustomFieldInstance` in `internal/exporter/exporter_test.go`.

### QA-003 — `bulk_edit` `merge` deletes originals without merging PDFs
- **Severity:** CRITICAL | **Type:** Confirmed bug
- **Affected Feature:** Bulk document edit (`POST /api/documents/bulk_edit/`)
- **Location:** `internal/api/handler_documents_bulk.go:354-370`
- **Repro Steps:** Call `POST /api/documents/bulk_edit/` with `{"documents":[1,2],"method":"merge","parameters":{"delete_originals":true}}`.
- **Expected:** Document 2's PDF pages and OCR text are merged into Document 1; Document 2 is soft-deleted.
- **Actual:** Only `modified` timestamp on Document 1 is updated; Document 2 is soft-deleted with zero PDF or text merge.
- **Root Cause:** Stub implementation inside `BulkEdit` switch statement (separate from `/api/documents/merge/`).
- **Business Impact:** Silent data loss if any client or script uses the `bulk_edit` merge method.
- **Fix:** Delegate `BulkEdit` `merge` to the shared PDF merge helper used by `handler_documents_pdf.go`.
- **Regression Test:** `TestBulkEdit_MergeActuallyMergesPDF` verifying page count and extracted text.

### QA-004 — OIDC account linking via unverified email/username
- **Severity:** CRITICAL | **Type:** Confirmed bug
- **Affected Feature:** OIDC / SSO login callback (`GET /api/auth/oidc/callback`)
- **Location:** `internal/api/handler_auth.go:1089`
- **Repro Steps:** Authenticate via an OIDC provider returning `email` or `preferred_username` equal to an existing local admin account without verified ownership.
- **Expected:** Account linking requires `email_verified: true` (or explicit prior linking) and non-empty `sub`.
- **Actual:** SQL matches `oidc_sub = ? OR (email != '' AND email = ?) OR username = ?`, overwrites `oidc_sub`, and logs the caller into the existing account.
- **Root Cause:** Overly permissive auto-linking query without `email_verified` or `sub` presence validation.
- **Business Impact:** Account takeover / privilege escalation if multi-tenant or external IdP allows arbitrary email/username claims.
- **Fix:** Require non-empty `userInfo.Sub`; match by `oidc_sub` first; only link by email when `email_verified == true` and never auto-link to superusers by unverified claim.
- **Regression Test:** `TestOIDCCallback_NoUnverifiedAccountTakeover` in `internal/api/ai_oidc_test.go`.

### QA-005 — `bulk_edit` PDF operations are no-op stubs
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Bulk document edit (`rotate`, `delete_pages`, `edit_pdf`, `remove_password`)
- **Location:** `internal/api/handler_documents_bulk.go:336-352, 373-379`
- **Repro Steps:** Invoke `POST /api/documents/bulk_edit/` with `method: "rotate"` (or `delete_pages`, `edit_pdf`, `remove_password`).
- **Expected:** PDF file is modified and checksum/thumbnail/page count are updated.
- **Actual:** `rotate` discards `degrees` (`_ = degrees`) and only regenerates the thumbnail from the unmodified file; `delete_pages`, `edit_pdf`, and `remove_password` only update `modified = CURRENT_TIMESTAMP` and return `"OK"`.
- **Root Cause:** Incomplete implementation duplicating the dedicated endpoints in `handler_documents_pdf.go`.
- **Business Impact:** Users receive false success responses while PDFs remain unchanged.
- **Fix:** Extract shared PDF service functions and call them from both `bulk_edit` and dedicated endpoints.
- **Regression Test:** Table-driven test asserting PDF content/rotation/page count actually change via `bulk_edit`.

### QA-006 — PDF mutation endpoints break with encryption at rest and ignore errors
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** `/api/documents/rotate/`, `merge/`, `edit_pdf/`, `remove_password/`
- **Location:** `internal/api/handler_documents_pdf.go:70,134,217,224,257`
- **Repro Steps:** Enable `EncryptionAtRest=true` (or pass a corrupt PDF / wrong password to `remove_password`), call any PDF mutation endpoint.
- **Expected:** File is decrypted to temp, modified, re-encrypted atomically; errors return HTTP 4xx/5xx and do not write success history.
- **Actual:** `pdfcpu` runs directly against encrypted/raw `filePath`; failures are ignored; history entries (`rotate`, `edit_pdf`, `remove_password: unlocked`) are logged unconditionally and HTTP 200 `{"result":"OK"}` is returned.
- **Root Cause:** Missing decrypt/re-encrypt wrapper and missing error propagation before `logHistory`.
- **Business Impact:** PDF operations silently fail when encryption at rest is enabled; false audit trail records.
- **Fix:** Wrap PDF operations in a decrypt-temp → transform → atomic re-encrypt helper; only log history and return 200 on success.
- **Regression Test:** `TestPDFEndpoints_WithEncryptionAtRest` and wrong-password negative test.

### QA-007 — `Merge` corrupts zstd-compressed document content
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** `POST /api/documents/merge/`
- **Location:** `internal/api/handler_documents_pdf.go:118`
- **Repro Steps:** Merge two documents whose `content` column is compressed (`zstd:...`).
- **Expected:** Both texts are decompressed, concatenated, recompressed, and re-indexed in `documents_fts`.
- **Actual:** SQL executes `SET content = content || '\n\n' || ?`, producing malformed `zstd:<A>\n\nzstd:<B>`.
- **Root Cause:** Raw SQL concatenation unaware of Zstandard compression prefix.
- **Business Impact:** Corrupted searchable text and broken FTS5 results for merged documents.
- **Fix:** Decompress both in Go, concatenate with `\n\n`, recompress with `compress.CompressText`, and update `documents_fts` inside `WithTx`.
- **Regression Test:** `TestMerge_DecompressesAndRecompressesContent`.

### QA-008 — Consumer runs OCR/archive/thumbnail generation on encrypted files
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Document ingestion pipeline with `EncryptionAtRest=true`
- **Location:** `internal/consumer/consumer.go:489-504`
- **Repro Steps:** Ingest a PDF or Office document with `PAPERLESS_ENCRYPTION_AT_REST=true`.
- **Expected:** Archive PDF/A and thumbnail are generated from plaintext `srcPath` (or decrypted temp file) and encrypted if required.
- **Actual:** `GenerateArchivePDFWithContext`, `ConvertOfficeToPDF`, and `GenerateThumbnail` are called on `destPath`, which was already AES-256-GCM encrypted at line 412.
- **Root Cause:** Ordering bug — file encryption happens before derivative generation.
- **Business Impact:** No thumbnails, no PDF/A archive, and no pHash generated for any document when encryption at rest is active.
- **Fix:** Generate archive and thumbnail from `srcPath` before encrypting `destPath` (and encrypt archive if policy requires).
- **Regression Test:** `TestConsumeFile_EncryptionAtRestGeneratesThumbAndArchive`.

### QA-009 — Global Search fallback and Autocomplete fail on zstd-compressed content
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/search/`, `GET /api/search/autocomplete/`
- **Location:** `internal/api/handler_search.go:117, 552`
- **Repro Steps:** Store a document with compressed content (`zstd:...`) and call `/api/search/autocomplete/?term=<word>` or `/api/search/?query=<punctuation-free-fallback>`.
- **Expected:** Matching plaintext words from document content are searched/suggested.
- **Actual:** SQL executes `content LIKE ?` against compressed base64/binary blob; Autocomplete returns zero content matches or compressed tokens.
- **Root Cause:** Missing `compress.DecompressText` / FTS5 usage.
- **Business Impact:** Broken content autocomplete and fallback search for all compressed documents.
- **Fix:** Query `documents_fts` for content matches and decompress `content` before tokenizing in `Autocomplete`.
- **Regression Test:** `TestAutocomplete_ZstdCompressedContent`.

### QA-010 — `content__icontains` filter fails on zstd-compressed documents
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/documents/?content__icontains=...`
- **Location:** `internal/api/handler_documents.go:349-355`
- **Repro Steps:** Filter documents with `content__icontains=invoice` when `documents.content` starts with `zstd:`.
- **Expected:** Returns matching documents.
- **Actual:** `d.content LIKE '%invoice%'` fails to match compressed blobs.
- **Root Cause:** Direct SQL `LIKE` on compressed column.
- **Business Impact:** Document list content filter silently misses compressed documents.
- **Fix:** Route `content__icontains` through `documents_fts` (or decompress candidate rows for substring matching).
- **Regression Test:** `TestDocumentList_ContentIcontainsWithZstd`.

### QA-011 — `users` and `groups` read endpoints lack superuser enforcement
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/users/`, `/api/users/{id}/`, `/api/groups/`, `/api/groups/{id}/`
- **Location:** `internal/api/handler_users.go:199,243,435,468`
- **Repro Steps:** Authenticate as a standard non-admin user and call `GET /api/users/` or `GET /api/groups/`.
- **Expected:** HTTP 403 Forbidden (or scoped to self / authorized permission).
- **Actual:** Returns full list of all users (username, email, `is_superuser`, `is_mfa_enabled`, groups, permissions).
- **Root Cause:** `requireSuperuser` is applied to `Create`/`Update`/`Delete`, but omitted from `List`/`Get`.
- **Business Impact:** Information disclosure enabling targeted attacks against admin/non-MFA accounts.
- **Fix:** Add `requireSuperuser` check or `view_user`/`view_group` RBAC enforcement (allowing users to read their own profile via `/api/profile/`).
- **Regression Test:** `TestUsersAndGroups_NonAdminCannotEnumerate`.

### QA-012 — Token auth writes static `auth_token` into `sessionid` cookie
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Authentication middleware
- **Location:** `internal/api/middleware.go:57-67`
- **Repro Steps:** Send any HTTP request with `Authorization: Token <user_token>` and no `sessionid` cookie.
- **Expected:** Request is authenticated statelessly; no session cookie is minted containing the long-lived API token.
- **Actual:** Server sets `Set-Cookie: sessionid=<user.AuthToken>`.
- **Root Cause:** Legacy auto-cookie convenience code conflicts with isolated per-session revocation design.
- **Business Impact:** Long-lived API token leaks into browser cookie jars and bypasses per-device session revocation.
- **Fix:** Remove the `Set-Cookie` side effect on `Authorization: Token` requests.
- **Regression Test:** `TestAuthMiddleware_TokenDoesNotSetStaticSessionCookie`.

### QA-013 — Missing ownership checks in `handler_mail.go`
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/mail_accounts/{id}/`, `GET /api/mail_rules/{id}/`, `PATCH /api/mail_accounts/{id}/`
- **Location:** `internal/api/handler_mail.go:97, 336, 460`
- **Repro Steps:** As User B, call `GET /api/mail_accounts/<userA_id>/` or `GET /api/mail_rules/<userA_id>/`. Or update own mail account with `{"owner": <admin_id>}`.
- **Expected:** HTTP 403 Forbidden.
- **Actual:** Returns User A's mail account/rule details; allows arbitrary `owner_id` reassignment.
- **Root Cause:** `canModifyMailRow` is checked on `Update`/`Delete`, but omitted on `GetAccount`, `GetRule`, and owner reassignment.
- **Business Impact:** Horizontal privilege escalation / cross-user mail configuration leakage.
- **Fix:** Enforce ownership check in `GetAccount` and `GetRule`, and restrict `input.Owner` changes in `CreateAccount`/`UpdateAccount` to superusers.
- **Regression Test:** `TestMailAPI_CrossUserIsolation`.

### QA-014 — `POST /api/tasks/run/` is a stub returning fake success
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Manual task execution (`POST /api/tasks/run/`)
- **Location:** `internal/api/handler_tasks.go:239-260`
- **Repro Steps:** Call `POST /api/tasks/run/` with `{"task_type":"sanity_check"}` or `{"task_type":"train_classifier"}`.
- **Expected:** Task is queued and actually executed; status transitions `PENDING` → `STARTED` → `SUCCESS`/`FAILURE`.
- **Actual:** Immediately inserts a row with `status='SUCCESS'`, `result='Success'`, without executing any task.
- **Root Cause:** Stubbed handler; contradicts `AUDITORIA_PARIDADE.md` REQ-TSK-01.
- **Business Impact:** Admins believe sanity checks / classifier retraining ran when nothing happened.
- **Fix:** Wire `Run` to `queue.Enqueue` with real handlers for `train_classifier`, `sanity_check`, and `index_optimize`, and enforce `requireSuperuser`.
- **Regression Test:** `TestTasksRun_ExecutesRealTask`.

### QA-015 — Share link bundles have no public access or download endpoint
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Share link bundles (`share_link_bundles`)
- **Location:** `internal/api/handler_share_links.go:751-929`; `internal/api/router.go`
- **Repro Steps:** Create a bundle via `POST /api/share_link_bundles/` and attempt to open or download it via its `slug`.
- **Expected:** Public URL serves a bundle page / ZIP download (as claimed by `AUDITORIA_PARIDADE.md` REQ-SHR-02).
- **Actual:** No route exists for bundle slugs; only single-document `/share/{slug}` is routed.
- **Root Cause:** Incomplete implementation (CRUD only).
- **Business Impact:** Feature parity gap; created bundles cannot be shared publicly.
- **Fix:** Implement `PublicBundleAccess` (HTML landing + ZIP stream) and register route in `router.go`.
- **Regression Test:** `TestShareLinkBundle_PublicDownload`.

### QA-016 — `GET /api/status/` returns hardcoded fake subsystem health
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** System status (`GET /api/status/`)
- **Location:** `internal/api/handler_statistics.go:154-166`
- **Repro Steps:** Call `GET /api/status/`.
- **Expected:** Real index/classifier/sanity status and timestamps.
- **Actual:** Hardcoded `"OK"` and `"2026-10-28T12:00:00Z"` for `index_last_modified`, `classifier_last_trained`, `sanity_check_last_run`.
- **Root Cause:** Static placeholder JSON; contradicts `AUDITORIA_PARIDADE.md` REQ-CFG-04.
- **Business Impact:** Monitoring alerts will never fire for stale/broken index or classifier.
- **Fix:** Track last run timestamps and errors in runtime state / `app_config` and report live values.
- **Regression Test:** `TestSystemStatus_ReflectsRealState`.

### QA-017 — Global search hardcodes empty facets for groups and mail
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Global search (`GET /api/search/`)
- **Location:** `internal/api/handler_search.go:417-419`
- **Repro Steps:** Create a group, mail account, and mail rule, then search their names via `GET /api/search/?query=...`.
- **Expected:** Matching `groups`, `mail_rules`, and `mail_accounts` returned in facets.
- **Actual:** Always returns `"groups": []`, `"mail_rules": []`, `"mail_accounts": []`.
- **Root Cause:** Hardcoded empty slices; directly contradicts `AUDITORIA_PARIDADE.md` REQ-SRC-01.
- **Business Impact:** Global search cannot find groups or mail settings.
- **Fix:** Query `groups`, `mail_rules`, and `mail_accounts` with proper owner/superuser scoping.
- **Regression Test:** `TestGlobalSearch_IncludesGroupsAndMailFacets`.

### QA-018 — `SystemBackup` omits `archive` and `thumbnails` directories
- **Severity:** HIGH | **Type:** Confirmed bug
- **Affected Feature:** Online ZIP backup (`GET /api/system/backup/`)
- **Location:** `internal/api/handler_documents.go:2559`
- **Repro Steps:** Call `GET /api/system/backup/` and inspect ZIP contents.
- **Expected:** Backup contains DB snapshot, `originals`, `archive`, and `thumbnails`.
- **Actual:** Only `paperless.db` and `documents/originals` are archived.
- **Root Cause:** Walk only targets `originalsDir`.
- **Business Impact:** Restored instances lose all PDF/A archive files and thumbnails (and Office previews).
- **Fix:** Also walk `documents/archive` and `documents/thumbnails`, and propagate walk/read errors.
- **Regression Test:** `TestSystemBackup_ContainsOriginalsArchiveThumbnails`.

### QA-019 — Hybrid search `ORDER BY bm25(...) ASC` sorts NULLs before best matches
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/search/`
- **Location:** `internal/api/handler_search.go:104`
- **Repro Steps:** Search a query that matches doc A via FTS5 (`bm25 = -5.2`) and doc B only via `title LIKE` or semantic vector (`bm25` subquery returns `NULL`).
- **Expected:** Exact FTS5 match ranks above fallback match.
- **Actual:** SQLite sorts `NULL` before negative numbers in `ASC` order, placing fallback doc B first.
- **Root Cause:** Missing `COALESCE(..., 999999)` or `NULLS LAST` handling on `bm25()` subquery.
- **Fix:** Use `ORDER BY CASE WHEN score IS NULL THEN 1 ELSE 0 END, score ASC` or `COALESCE((SELECT bm25(...)), 0) ASC`.

### QA-020 — Punctuation-only `query` returns all documents
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/documents/?query=...`
- **Location:** `internal/api/handler_documents.go:100`
- **Repro Steps:** Call `GET /api/documents/?query=---` or `?query=!@#`.
- **Expected:** Empty result set (`count: 0`).
- **Actual:** `sanitizeFTSQuery` returns `""`, so no `WHERE` clause is added and **all** documents are returned.
- **Fix:** When `searchQuery != ""` and `safeFTS == ""`, either return 0 rows (`1 = 0`) or fall back to literal `title LIKE`.

### QA-021 — Default `mail_accounts` IMAP port/security mismatch
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Mail accounts schema default
- **Location:** `internal/database/schema.go:63`
- **Root Cause:** `imap_port DEFAULT 993` paired with `imap_security DEFAULT 2` (StartTLS). Port 993 uses implicit SSL/TLS (`imap_security = 3`).
- **Fix:** Change default `imap_security` to `3` in `schema.go` and new migration.

### QA-022 — `MailFetcher` unbounded email body read and ignored rule actions/assignments
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** IMAP polling (`internal/consumer/mail_fetcher.go`)
- **Location:** `internal/consumer/mail_fetcher.go:257-285`
- **Actual:** `io.ReadAll(item.Literal)` has no size limit (OOM risk); `rule.action` (MarkRead/Flag/Move/Delete), `assign_tags_json`, `assign_correspondent_id`, `assign_document_type_id`, `filter_to`, `filter_body`, `maximum_age`, and `stop_processing` are never executed.
- **Fix:** Cap raw email read with `io.LimitReader`, add dial timeout, and implement rule actions + metadata assignments.

### QA-023 — `MailFetcher` marks failed ingestions as processed forever
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** IMAP email processing
- **Location:** `internal/consumer/mail_fetcher.go:383-399`
- **Actual:** When `ConsumeFileWithContext` fails (e.g., disk full, transient DB lock), error is silently ignored, status is recorded as `IGNORED_NO_ATTACHMENTS`, and the UID is skipped permanently on future polls.
- **Fix:** Record `FAILURE` with error details on consumption failure and do not swallow errors.

### QA-024 — Unchecked `mf.cfg.SecretKey` dereference in `MailFetcher` OAuth2 path
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** IMAP OAuth2 / XOAUTH2
- **Location:** `internal/consumer/mail_fetcher.go:196`
- **Actual:** Line 141 guards `if mf.cfg != nil`, but line 196 reads `mf.cfg.SecretKey` directly.
- **Fix:** Reuse the `secret` variable safely extracted at line 140-143.

### QA-025 — eSCL scanner response leak, unbounded reads, and silent page loss
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Network scanner eSCL client
- **Location:** `internal/scanner/escl.go:142, 400, 438`
- **Actual:**
  1. Line 142: if HTTPS fallback returns non-200, `altResp.Body` is never closed.
  2. Line 400: `io.ReadAll(docResp.Body)` in loop up to 100 pages has no byte cap.
  3. Line 438: if `mergePDFPages` fails, error is ignored and only `pages[0]` is returned (pages 2..N silently lost).
- **Fix:** Close `altResp.Body`, apply `io.LimitReader`, and return error when multi-page PDF merge fails.

### QA-026 — `defer resp.Body.Close()` inside loop in AI Embed providers
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Ollama and Gemini batch embeddings
- **Location:** `internal/ai/provider.go:180-210, 415-450`
- **Actual:** Response bodies stay open until the entire `Embed()` call finishes; error reads also use unbounded `io.ReadAll`.
- **Fix:** Wrap each iteration body in a helper function or call `resp.Body.Close()` explicitly before next iteration.

### QA-027 — Workflow `ActionEmail` drops attachments; `ActionWebhook` logs false success
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Workflow automation engine
- **Location:** `internal/workflow/engine.go:343-348, 370-405`
- **Actual:** `ActionEmail` passes `nil` attachments and reads `os.Getenv("PAPERLESS_SMTP_*")` directly instead of app config; `ActionWebhook` records `appliedChanges["webhook_called"]` before spawning an untracked goroutine that might fail. Also `ActionRemoteOcr` and `ActionApplyAiSuggestion` constants have no handler branch, and title updates do not update `documents_fts`.
- **Fix:** Attach document file when configured, log webhook result asynchronously after HTTP response, and update `documents_fts` on title change.

### QA-028 — Unquoted FTS5 reserved word `NEAR` in `FindFuzzyDuplicates`
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Fuzzy duplicate detection
- **Location:** `internal/consumer/similarity.go:133-140`
- **Actual:** Picks up to 5 words with `len >= 4` and joins with `" OR "`. The English word `"near"` has length 4 and is an FTS5 operator.
- **Fix:** Quote each search term (`"` + term + `"`) or reuse `search.SanitizeFTS5Query`.

### QA-029 — Queue recovery drops tasks past channel capacity (100); `EnqueuePersistent` blocks
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Background task queue
- **Location:** `internal/queue/queue.go:116-126, 183`
- **Actual:** On restart with >100 pending/started tasks, tasks past 100 hit `default:` and stay `PENDING` in DB forever. `EnqueuePersistent` blocks caller indefinitely when channel buffer (100) is full.
- **Fix:** Use a DB-polling dispatcher goroutine instead of stuffing all recovered tasks into a fixed-size channel at startup.

### QA-030 — Consumer duplicate check rejects files matching soft-deleted documents
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Document ingestion vs `PostDocument?check_duplicate=true`
- **Location:** `internal/consumer/consumer.go:167`
- **Actual:** `SELECT id, title FROM documents WHERE checksum = ?` lacks `AND deleted_at IS NULL`, contradicting `handler_documents.go:1265`.
- **Fix:** Add `AND deleted_at IS NULL` or make behavior explicit via config flag.

### QA-031 — `DeactivateTotp` requires no password or OTP confirmation
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** MFA / TOTP deactivation (`DELETE /api/profile/totp/`)
- **Location:** `internal/api/handler_auth.go:845`
- **Actual:** Any authenticated request disables 2FA immediately with no re-authentication.
- **Fix:** Require current password or valid TOTP/recovery code.

### QA-032 — Exporter gaps and silent error swallowing
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** CLI `export` / `import`
- **Location:** `internal/exporter/exporter.go:62-240, 564`
- **Actual:** `Export` omits `document_custom_fields`, `document_notes`, `users`, `groups`, `workflows`, `mail_accounts`, and `share_links`; ignores `copyFile` errors. `Import` swallows DB errors and writes raw (possibly zstd-compressed) `content` directly into `documents_fts`.
- **Fix:** Export missing entities, decompress before FTS insert, and return aggregated errors.

### QA-033 — Unbounded `os.ReadFile` in document metadata extraction
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/documents/{id}/metadata/`
- **Location:** `internal/api/handler_documents.go:1966`
- **Actual:** Reads entire file (up to 500MB allowed by upload) into RAM and scans raw bytes for `/Title (`. Fails on encrypted-at-rest files.
- **Fix:** Use `pdfcpu` metadata API on a bounded/streamed reader or decrypted temp file.

### QA-034 — Unbounded `io.ReadAll` on bulk email attachments
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** `POST /api/documents/email/`
- **Location:** `internal/api/handler_documents.go:2784`
- **Actual:** Reads every full attachment into memory simultaneously with no size limit.
- **Fix:** Enforce max total attachment size (e.g., 25MB) and stream attachments.

### QA-035 — Full-table OCR decompression on `GET /api/statistics/`
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** Dashboard statistics
- **Location:** `internal/api/handler_statistics.go:71-83`
- **Actual:** Queries and zstd-decompresses every non-deleted document's full text on every request solely to count characters.
- **Fix:** Store `character_count` column on `documents` at ingestion/reprocess time and use `SUM(character_count)`.

### QA-036 — Incomplete SSRF protection in workflow webhooks and eSCL client
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** `ActionWebhook` and eSCL scanner URL validation
- **Location:** `internal/workflow/engine.go:370`; `internal/scanner/escl.go:75`
- **Actual:** Blocks only 3 cloud metadata hostnames (`169.254.169.254`, `metadata.google.internal`, `100.100.100.200`). Does not block loopback, link-local, or RFC1918 private IPs (for webhooks) or validate resolved IPs on redirect.
- **Fix:** Use custom `net.Dialer` `Control` hook checking resolved IP ranges (configurable allowlist for LAN eSCL scanners).

### QA-037 — Metadata `document_count` includes trashed and other users' documents
- **Severity:** MEDIUM | **Type:** Confirmed bug
- **Affected Feature:** `GET /api/tags/{id}/`, `GET /api/correspondents/`, `GET /api/correspondents/{id}/`
- **Location:** `internal/api/handler_tags.go:154`; `internal/api/handler_correspondents.go:35,134`
- **Actual:** Missing `AND d.deleted_at IS NULL` and owner scoping in `doc_count` subqueries.
- **Fix:** Reuse the same filtered subquery pattern already present in `TagsHandler.List`.

### QA-038 — `set_permissions` ignores view/change user and group arrays
- **Severity:** LOW | **Type:** Confirmed bug
- **Location:** `internal/api/handler_documents_bulk.go:315-334`; `internal/api/handler_bulk.go:40-75`
- **Actual:** Only updates `owner_id`; `view`/`change` users and groups are ignored.

### QA-039 — Plaintext credential fallback in `handler_mail.go`
- **Severity:** LOW | **Type:** Confirmed bug
- **Location:** `internal/api/handler_mail.go:167`
- **Actual:** If `SecretKey` is empty or `EncryptString` fails, password/OAuth tokens are stored unencrypted.

### QA-040 — Hardcoded feature flags in `ui_settings`
- **Severity:** LOW | **Type:** Confirmed bug
- **Location:** `internal/api/handler_ui_settings.go:230-238`
- **Actual:** Always returns `"email_enabled": true` and `"ai_enabled": true` even when disabled/unconfigured.

### QA-041 — `POST /api/tasks/acknowledge/` lacks superuser check
- **Severity:** LOW | **Type:** Confirmed bug
- **Location:** `internal/api/handler_tasks.go:175`
- **Actual:** Any authenticated user can acknowledge all system tasks (`all: true`).

### QA-042 — Hardcoded WebSocket task type
- **Severity:** LOW | **Type:** Confirmed bug
- **Location:** `internal/queue/queue.go:253,300,340,368`
- **Actual:** Always broadcasts `Type: "file_handling"` even for other task types.

### QA-043 — `GET /api/config/` performs DB write side effect
- **Severity:** LOW | **Type:** Confirmed bug
- **Location:** `internal/api/handler_config.go:47-50`
- **Actual:** Executes `INSERT INTO app_config` on GET when table is empty.

### QA-044 — Potential goroutine leak on task timeout
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/queue/queue.go:268-290`
- **Actual:** If `taskCtx` expires and the handler ignores `ctx` (e.g., stuck CGO/exec call), the worker returns while the spawned goroutine remains blocked.

### QA-045 — Unbounded background classifier retraining goroutines
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/consumer/consumer.go:446`
- **Actual:** Spawns `go c.clf.Train()` on every single consumed document without debouncing or singleflight protection.

### QA-046 — Redundant full-file read in `IngestEmailFile`
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/consumer/mail_fetcher.go:404`
- **Actual:** Reads entire `.eml` file into `data` and discards it (`_ = data`).

### QA-047 — Non-constant-time CSRF comparison
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/api/middleware.go:159`
- **Actual:** Uses `csrfCookie.Value != csrfHeader` instead of `subtle.ConstantTimeCompare`.

### QA-048 — `Preview` lacks `Content-Length`, `Range`, and integrity check
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/api/handler_documents.go:1808`
- **Actual:** Unlike `Download`, `Preview` does not verify SHA-256 bit-rot checksum, and lacks HTTP Range support for large PDFs.

### QA-049 — Bulk custom field delete lacks `requireSuperuser` check
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/api/handler_bulk.go:160`
- **Actual:** No superuser check on `custom_fields` delete (currently masked because QA-001 rolls back the query).

### QA-050 — Full-table embedding scan on every search query
- **Severity:** LOW | **Type:** Potential problem
- **Location:** `internal/api/handler_search.go:45`
- **Actual:** Loads and JSON-decodes every row in `document_embeddings` per search request when AI is enabled, without filtering by `deleted_at` or `owner_id` first.
