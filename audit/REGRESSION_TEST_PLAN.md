# Regression Test Plan — `paperless-go`

1. **Data Integrity Regression Tests:**
   - `TestBulkEditMergeMergesOrRejects`: Ensure `merge` with `delete_originals: true` never loses secondary documents.
   - `TestMergeCompressedZstdContent`: Merge two docs with `zstd:` content; assert merged content decompresses cleanly and contains both texts.
   - `TestMergeFailurePreservesOriginals`: Trigger PDF merge failure; assert source docs remain non-deleted.
   - `TestPDFOperationsOnEncryptedAndVaultDocs`: Test `Rotate`, `Merge`, `EditPDF`, `RemovePassword` with `EncryptionAtRest=true` and `is_vault=1`.
   - `TestWorkflowRenameUpdatesFTSSearch`: Rename a `zstd:`-compressed doc via workflow; assert FTS5 search finds the new title.
   - `TestBackupAndFullRestoreRoundTrip`: Create automated backup + restore into clean temp directory; assert DB, `originals/`, `archive/`, `thumbnails/`, and decrypted bytes match checksums.
2. **UI & E2E Regression Tests (Playwright):**
   - Login, 2FA login, logout, session revocation.
   - Upload PDF, verify OCR task completion via WebSocket, preview, edit metadata, download.
   - `/scan` portal: assert zero raw JavaScript text rendered outside `<script>` and zero console errors.
   - `/vault` portal: setup, unlock, toggle document into vault, verify lock hides doc from Search/Autocomplete/Preview/Thumb, rotate key, emergency recover.
   - Multi-user isolation: User A vs User B across Documents, Search, Mail, Share Links, Vault.
3. **Failure-Injection Tests:**
   - Simulated `SQLITE_BUSY` concurrent writers (50 goroutines).
   - Server `SIGTERM` mid-OCR consumption → restart → verify `RecoverInterruptedTasks` completes without duplicate/corrupt document.
   - Corrupted PDF, truncated ZIP, invalid `.docx` bomb → verify graceful task failure and worker pool stays healthy.
