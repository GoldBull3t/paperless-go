# UX Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Scope:**
- **Official Paperless-ngx Angular SPA (`v3.3.2`):** Static bundle served from `web/static/frontend/{lang}/` (unmodified upstream UI).
- **Custom Go-Rendered Portals:** Login (`/accounts/login/`), Cryptographic Vault (`/vault`), eSCL Scanner (`/scan`), Public Share Landing Page (`/share/{slug}`), and 404 Page.

> **Important Scope Note:** Because `web/static/frontend/` contains the pre-built minified official Paperless-ngx Angular v3.3.2 SPA (not custom `src-ui` source), the UX findings below focus on the **custom portals built by `paperless-go`**, **UI/backend integration mismatches**, and **enterprise product maturity gaps**.

## Key Findings

| ID | Screen / Component | Severity | Type | Problem | User Impact | Recommended Improvement |
| :--- | :--- | :---: | :--- | :--- | :--- | :--- |
| **UX-001** | `/scan` Portal (`handler_scan.go:760-767`) | HIGH | Objective Defect | Orphaned JavaScript code appears as literal visible text below the card. | Broken, untrustworthy appearance. | Remove stray JS lines outside `<script>`. |
| **UX-002** | Angular SPA ↔ `ui_settings` (`handler_ui_settings.go:241-244`) | HIGH | Objective Defect | `email_enabled` and `ai_enabled` hardcoded to `true` even when unconfigured. | Users click Email/AI buttons only to receive HTTP 501/503 errors. | Reflect real `cfg.SMTPHost != ""` and `cfg.AIEnabled` flags. |
| **UX-003** | Angular Bulk Actions ↔ `BulkEdit` (`handler_documents_bulk.go:357-405`) | HIGH | Objective Defect | `rotate`, `merge`, `delete_pages`, `edit_pdf`, `remove_password` report `"OK"` while doing nothing (or deleting originals on `merge`). | Severe confusion and accidental data loss. | Implement real PDF operations or disable/return explicit error. |
| **UX-004** | `/vault` Recovery Key Flow (`handler_vault.go:630-650`) | MEDIUM | UX Improvement | Clicking "I Have Stored It Safely" dismisses the only copy of the Emergency Recovery Key with no confirmation checkbox. | Users risk permanently losing recovery access. | Require acknowledgment checkbox + offer downloadable `.txt` Emergency Kit. |
| **UX-005** | `/vault` Rotate Key (`handler_vault.go:530-545`) | MEDIUM | UX Improvement | No progress indicator or document count shown during disk re-encryption. | Looks frozen on large vaults; users may refresh mid-rotation. | Show spinner, disabled buttons, and count of rotated documents. |
| **UX-006** | `/scan` Registration (`handler_scan.go:625-645`) | MEDIUM | UX Improvement | Uses native browser `alert()` for errors and provides no delete button for registered scanners. | Abrupt UX; users cannot manage/remove old scanners from the portal. | Use inline Bootstrap alerts/toasts and add remove/test controls. |
| **UX-007** | Custom Portals Navigation (`handler_auth.go`, `handler_scan.go`, `handler_vault.go`) | MEDIUM | UX Improvement | Custom portals are hardcoded in English (`lang="en"`), ignoring the user's `PAPERLESS_DEFAULT_LANGUAGE` / `django_language` cookie (e.g., `pt-PT`). | Language mismatch with the localized Angular SPA. | Add lightweight i18n dictionary (`en`, `pt-PT`, `pt-BR`) for custom portals. |
| **UX-008** | `/accounts/login/` Footer (`handler_auth.go:620-628`) | LOW | Design Suggestion | Footer links to `/scan`, `/vault`, and `/api/schema/swagger-ui/` on the unauthenticated login page. | Confusing for non-admin users who click them and get redirected right back to login. | Hide or gate internal tool links until after authentication. |
| **UX-009** | `/share/{slug}` Public Viewer (`handler_share_links.go:470-690`) | LOW | Design Suggestion | No mobile-friendly PDF fallback message (many mobile browsers do not render `<iframe>` PDFs inline). | Blank preview frame on iOS/Android. | Show a clear "Open / Download PDF" button above or inside fallback. |
| **UX-010** | Vault Documents in Angular SPA | MEDIUM | UX Improvement | When locked, vault documents still appear in list views with placeholder text `"[VAULT PROTECTED - UNLOCK TO VIEW]"`, with no direct "Unlock Vault" link in the card. | Users must manually discover `/vault`. | Provide clear link/action or hide locked items by preference. |
