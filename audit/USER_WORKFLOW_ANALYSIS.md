# User Workflow Analysis — `paperless-go`

End-to-end UX analysis of the 6 primary user journeys across both custom Go-rendered pages and the bundled Paperless-ngx Angular v3.3.2 SPA.

---

## 1. Login, 2FA/TOTP & OIDC/SSO (`/accounts/login/`)

**Strengths:**
- Clean single-card flow supporting username/password, optional OIDC/SSO button, and server-side MFA challenge token (never embeds password in hidden fields).
- Password visibility toggle, Caps Lock warning, `autocomplete` hints (`username`, `current-password`, `one-time-code`), and submit button disabling (`"Verifying..."`).
- Clear rate-limit messaging (`429`) and safe `cleanNextURL()` redirect validation.

**Friction & Defects:**
- **Dark mode `.text-muted` is invisible (1.01:1)** (`UX-002`), hiding `"Remember me"`, footer links, and subtitle.
- **Caps Lock warning `#eab308` on white is 1.92:1** (`UX-005`).
- **Footer links to `/scan` and `/vault` bounce unauthenticated users right back to `/accounts/login/`** (`UX-019`).
- **2FA screen lacks resend/help context** (no link to recovery code format hint, no explanation of why session expires after 5 minutes).
- **Password toggle button lacks `aria-pressed` state** (`UX-008`).

---

## 2. Cryptographic Vault Lifecycle (`/vault`)

### Sub-flows: Setup → Unlock → Active/Auto-Lock → Change Password → Rotate Key (VMEK) → Emergency Recovery

**Strengths:**
- Dedicated, focused single-column workflow with clear status hero card (Unconfigured / Locked / Unlocked).
- Live auto-lock countdown timer and immediate Lock button.
- Masked inline forms for Change Password and Rotate Key (rather than `window.prompt`).
- Clear CSRF token forwarding (`X-CSRFToken`).

**Friction & Defects:**
- **Non-superusers see admin-only controls** and hit `403` after submitting (`UX-004`).
- **Silent error swallowing on `refreshStatus()` and `lockNowBtn`**: network error leaves the hero permanently stuck on `"Checking Vault Status..."` (`UX-007`).
- **One-time Emergency Recovery Key flow is fragile**:
  - Clipboard copy has no fallback for plain HTTP / non-secure LAN origins (`UX-007`).
  - No Download `.txt` or Print button, no confirmation checkbox before permanently dismissing the modal (`UX-015`).
  - Dark-mode recovery key text `#1f7a2d` / `.text-primary` fails contrast (`UX-006`).
  - Light-mode `.text-warning` header is **1.63:1** (`UX-005`).
- **Rotate Encryption Key (VMEK)** has no loading spinner, no disabled button during disk re-encryption, and no warning displaying how many documents will be re-encrypted (`UX-015`).
- **Discoverability gap**: once logged into the Angular SPA (`/`), there is no navigation link to `/vault` (`UX-010`).

---

## 3. Network Scanner Portal — eSCL (`/scan`)

**Strengths:**
- Thoughtful feature set: scanner selector, ADF feeder sensor badge, automatic source switch to Feeder when loaded, duplex toggle shown only for Feeder, resolution/color/format selectors, and live task polling with "View Document" success link.

**Friction & Defects:**
- **CRITICAL: Raw JavaScript dumped below the card** after `</script>` (`handler_scan.go:760-767`, `UX-001`).
- **CRITICAL: Unescaped `innerHTML` for error alerts** (`handler_scan.go:740-747, 758`, `UX-003`).
- **Misleading fake fallback scanner**: fresh installs with 0 scanners fall back to `/api/scan/scanners/` which returns a nonexistent `"http://localhost:8080/eSCL"` scanner (`UX-020`).
- **Missing empty state**: should show an onboarding card prompting users to click `+ Register Scanner`.
- **Blocking browser `alert()` dialogs** on registration error and no loading state while probing scanner capabilities (`UX-015`).
- **Unlabeled inputs** in Register Scanner panel (`placeholder` only) + `.border-dashed` nonexistent BS5 class + dark-mode black `.btn-close` (`UX-002`, `UX-008`).
- **Filename always defaults to `.pdf`** even when switching Format to `image/jpeg` (`UX-025`).

---

## 4. Public Share Links (`/share/{slug}`)

**Strengths:**
- Full-height inline PDF viewer (`<iframe src="?raw=1#toolbar=0">`) and image viewer, with clean metadata pills (extension, file size, expiration), Copy Link toast, Fullscreen, and Download actions.
- Branded HTML card for expired links (`410 Gone`).

**Friction & Defects:**
- **Vault-protected share link returns raw plain text** (`423 Locked`, `handler_share_links.go:398`) instead of a branded HTML card matching the expired page (`UX-018`).
- **Mobile overflow on `.doc-title { max-width: 450px }`** and compressed PDF height after wrapped header (`UX-014`).
- **Copy Link lacks HTTP clipboard fallback** and uses inline `onclick="copyLink()"` (`UX-024`).
- **No accessible live region** on `#copyToast` (`UX-008`).
- **Dark-mode `.text-muted` invisible** on expired page (`UX-002`).

---

## 5. Document Management via Bundled Angular SPA (`/{lang}/`)

**Strengths:**
- Official Paperless-ngx v3.3.2 UI across 37 locales (`pt-PT`, `en-US`, etc.), full keyboard shortcuts, PDF viewer, saved views, dark/light theme (`data-bs-theme="auto"`), tags, correspondents, workflows, and permissions (`handler_ui_settings.go`).

**Friction & Defects:**
- **`423 Locked` Vault API responses** (`handler_documents.go:616`, etc.) return JSON `detail` messages that the upstream Angular SPA has no specialized UI for — users get a generic error toast with no direct "Unlock Vault" action (`UX-017`).
- **No sidebar link to `/vault` or `/scan`** because `src-ui/` is not in the repository (`UX-010`).
- **Root language auto-detection ignores 35 of 37 locales** (`router.go:549-552`, `UX-012`).

---

## 6. First-Run Onboarding & Error States

- **First-run credentials:** README documents random 16-char admin password printed once to stdout logs — good for security, though new users visiting `/` with no instructions only see a standard login form.
- **404 Page (`router.go:575-626`):** Clean card with "Return to Dashboard", but suffers from dark-mode `.text-muted` collapse (`UX-002`), lacks `<main>`, and offers no links to `/scan` or `/vault` (`UX-023`).
- **API Docs (`/api/schema/swagger-ui/`, `/api/schema/redoc/`):** Swagger UI works locally; ReDoc is missing `lang="en"` and has Google Fonts blocked by CSP (`UX-009`).
