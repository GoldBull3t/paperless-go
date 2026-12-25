# User Workflow Analysis — `paperless-go`

**Audit Date:** 2026-12-25 (Commit `f6cd0a8`)

| Workflow | Entry Point | UX Strengths | Friction / Risk |
| :--- | :--- | :--- | :--- |
| Sign in + 2FA | `/accounts/login/` | Clean card, Caps Lock warning, password toggle, dark mode, SSO button when OIDC enabled. | English-only (`UX-NEW-01`); GET logout (`SEC-NEW-23`). |
| Cryptographic Vault Setup & Recovery | `/vault` | Clear status hero, recovery key confirmation checkbox, downloadable `.txt` kit, countdown timer. | Non-atomic key rotation risk (`BUG-NEW-01`); `oldPassword` bypass when unlocked (`SEC-NEW-01`); `100vh` (`UX-NEW-04`). |
| eSCL Network Scanning | `/scan` | Inline add-scanner panel, accessible error alert. | Missing `aria-label` on close button (`A11Y-NEW-01`); non-superusers can hit API mutations (`SEC-NEW-02`). |
| Public Document Share | `/share/{slug}` | Responsive PDF iframe & image preview, expired-link screen, fullscreen & download buttons. | Clipboard API lacks fallback (`UX-NEW-03`); English-only (`UX-NEW-01`). |
| PDF Editing / Unlock | Angular Document Viewer -> `/api/documents/*` | Rich Paperless-ngx viewer. | Backend swallows errors on `Rotate`/`EditPDF`/`RemovePassword` (`BUG-NEW-06`), misleading users. |
| Custom Fields Bulk Delete | Angular Settings -> `/api/bulk_edit_objects/` | Standard Paperless-ngx UI. | Always fails due to `custom_field_id` typo (`BUG-NEW-02`). |
