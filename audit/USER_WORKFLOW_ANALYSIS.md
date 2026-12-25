# User Workflow Analysis — `paperless-go`

| Workflow | Current Friction / Breakage | Target Experience |
| :--- | :--- | :--- |
| **First-Time Login & 2FA** | Works cleanly; Caps Lock & eye toggle are great. Footer links on login page bounce unauthenticated users back. | Clean login card; hide internal links until signed in; enforce CSRF on login/logout. |
| **Document Upload & Inbox** | Works via Angular SPA; lacks clear error banner if upload fails MIME validation (once added). | Real-time progress via WebSocket scoped strictly to the uploading user. |
| **Global Search** | **Critical bug:** Leaks locked vault documents; corrupts UTF-8 snippets (`BUG-009`). | Hide locked vault items completely; rune-safe snippets; accurate BM25 ranking. |
| **Bulk Edit / Merge / Rotate** | **Critical bug:** `BulkEdit` `merge` drops source files without merging; `rotate`/`edit_pdf` are no-ops. | Real atomic PDF merge/rotate/edit or explicit "Not Supported" UI feedback. |
| **Cryptographic Vault Setup & Recovery** | Clean card flow, but easy to dismiss recovery key without saving; no progress during rotation; cross-user lock/unlock flaws. | Require checkbox confirmation + Emergency Kit download; clear rotation progress; strict per-user unlock isolation. |
| **Network Scanning (`/scan`)** | Broken stray JS text at bottom; `alert()` popups; cannot delete registered scanners; XSS in error messages. | Clean UI, accessible inline errors, scanner edit/delete list, safe `textContent` rendering. |
| **Public Document Sharing** | Nice dark/light landing page with copy link & fullscreen; lacks mobile PDF fallback; active MIME inline XSS risk. | Force download for non-PDF/raster types; add mobile-friendly open/download fallback. |
