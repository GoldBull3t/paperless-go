# UX Audit — `paperless-go`

**Auditor Role:** Principal Product Designer, Senior UX Engineer & Frontend Architect  
**Repository:** `C:\Users\Bernas\.gemini\antigravity\scratch\paperless-go`  
**Audit Scope:** Source-level UX, UI, accessibility, workflow, and architecture audit (no source files modified; no live screenshots claimed).

---

## 1. Executive Summary

`paperless-go` is a Go 1.26 single-binary reimplementation of Paperless-ngx designed to eliminate the heavy multi-container Python/Django/Redis/Celery/PostgreSQL stack. From a product engineering standpoint, the backend delivers impressive capabilities (cryptographic vault, eSCL network scanning, streaming AEAD encryption, public share links, OIDC/SSO, 2FA/TOTP, OpenAPI docs).

However, **the user interface is split across two architecturally distinct layers**:

1. **Bundled Paperless-ngx Angular v3.3.2 SPA** (`web/static/frontend/`, **7,253 prebuilt files across 37 locales**). No editable `src-ui/` Angular source exists in this repository.
2. **Custom Go-rendered HTML/CSS/JS pages** embedded as raw string literals inside Go handlers:
   - Login / 2FA page — `internal/api/handler_auth.go:358-655`
   - Cryptographic Vault portal — `internal/api/handler_vault.go:291-874`
   - eSCL Network Scanner portal — `internal/api/handler_scan.go:320-771`
   - Public Share Link landing & expired pages — `internal/api/handler_share_links.go:408-721`
   - OpenAPI Docs (Swagger UI & ReDoc) — `internal/api/handler_schema.go:167-228`
   - Custom 404 page — `internal/api/router.go:572-629`

While the bundled Angular SPA provides a mature, familiar document management experience, the **custom Go-rendered pages contain multiple objective CRITICAL and HIGH defects** — including literal stray JavaScript rendered as visible text on `/scan`, a broken Bootstrap v5.3.8 dark-mode setup that collapses `.text-muted` contrast to **1.01:1**, DOM XSS sinks, silent error states that trap users on loading screens, a fake fallback scanner returned when none are registered, and zero i18n despite 37 bundled locales.

### Findings Summary

| Severity | Count | Key IDs |
|---|---|---|
| **CRITICAL** | 4 | `UX-001`, `UX-002`, `UX-003`, `UX-004` |
| **HIGH** | 6 | `UX-005`, `UX-006`, `UX-007`, `UX-008`, `UX-009`, `UX-010` |
| **MEDIUM** | 10 | `UX-011`–`UX-020` |
| **LOW** | 5 | `UX-021`–`UX-025` |
| **Total** | **25** | |

---

## 2. Architectural Reality: Bundled SPA vs Custom Go Pages

| Aspect | Bundled Angular v3.3.2 SPA | Custom Go-Rendered Pages |
|---|---|---|
| **Location** | `web/static/frontend/{locale}/` | Embedded string literals in `internal/api/*.go` |
| **Editable Source?** | **No** (`src-ui/` not in repo) | **Yes** (Go raw strings) |
| **Files / Locales** | 7,253 files across 37 locales | 7 HTML templates, English-only |
| **CSS Framework** | Compiled Angular + Bootstrap 5.3 + ng-select | `/static/bootstrap.min.css` (v5.3.8) + duplicated inline `<style>` |
| **Dark Mode Mechanism** | `data-bs-theme="auto"` on `<html>` (`en-US/index.html:2`) | `@media (prefers-color-scheme: dark)` only — **missing `data-bs-theme`** |
| **CSP Impact** | Uses `index.html` inline script for Beasties CSS swap | Relies on `'unsafe-inline'`; ReDoc Google Fonts blocked |
| **Upgradeability** | Easy to swap compiled tarball, hard to customize | Easy to edit, high duplication across handlers |
| **Feature Integration** | Core docs, tags, search, settings, workflows | Vault (`/vault`), Scanner (`/scan`), Login, Share Links, 404, API Docs |

> [!NOTE]
> `web/static/base.css` (95 lines, leftover from Django templates) is **never linked** by any Go handler. Legacy Django static directories (`account/`, `admin/`, `django_extensions/`, `guardian/`, `mfa/`, `rest_framework/`, `treenode/`) remain in `web/static/` unused.

---

## 3. Master Findings Catalog

### `UX-001` — Stray Broken JavaScript Rendered as Visible Text on `/scan`
- **Severity:** CRITICAL (Objective defect)
- **Screen / Component:** Network Scanner Portal (`internal/api/handler_scan.go:759-767`)
- **Problem:** After the closing `</script>` tag at line 759, duplicate/orphaned lines of a `catch` block and a second `</script>` tag remain inside the HTML template:
  ```html
  	</script>
  				startText.textContent = 'Start Scan & Ingest';
  				progressContainer.style.display = 'none';
  				resultContainer.style.display = 'block';
  				resultContainer.innerHTML = '<div class="alert alert-danger p-3">Failed to trigger scan: ' + err.message + '</div>';
  			}
  		});
  	</script>
  ```
- **Why Problematic:** HTML parsers render everything after `</script>` as raw text nodes inside `<body>`.
- **User Impact:** Every authenticated user visiting `/scan` sees raw JavaScript source code dumped below the scanner card, destroying trust and visual polish.
- **Recommendation:** Delete lines 760–767 immediately. Add a UI smoke test in `internal/api/ui_pages_test.go` asserting `strings.Count(body, "</script>") == 1` and checking for balanced tags / absence of stray code.
- **Complexity:** Low (5 min)
- **Accessibility Impact:** High — screen readers announce raw JS punctuation and code to users navigating past `<main>`.

---

### `UX-002` — Dark-Mode `.text-muted` Contrast Collapse (1.01:1) Across All Custom Pages
- **Severity:** CRITICAL (Objective WCAG 2.2 AA failure)
- **Screen / Component:** Login (`handler_auth.go:468`), Vault (`handler_vault.go:296`), Scanner (`handler_scan.go:326`), Share Expired (`handler_share_links.go:410`), Share Landing (`handler_share_links.go:524`), 404 (`router.go:576`)
- **Problem:** All 6 pages load **Bootstrap v5.3.8** (`web/static/bootstrap.min.css`), which defines `.text-muted` as `color: var(--bs-secondary-color) !important;` where `--bs-secondary-color` defaults to `rgba(33, 37, 41, 0.75)` unless `[data-bs-theme="dark"]` is set. None of the custom Go pages set `data-bs-theme="dark"` (or `"auto"` with JS sync) nor override `--bs-secondary-color` inside `@media (prefers-color-scheme: dark)`.
- **Why Problematic:** On the custom dark card background `#242529`, `rgba(33, 37, 41, 0.75)` composites to `#222529`, yielding a **1.01:1 contrast ratio** (virtually invisible text). On `#121315`, it composites to `#1d2024` (**1.14:1**). Additionally, `.btn-close` renders black on `#242529` (**1.37:1**), `.btn-outline-secondary` renders `#6c757d` (**3.26:1**), and `.alert-info`/`.alert-danger` remain bright pastel light-mode boxes.
- **User Impact:** Every user in OS dark mode cannot read subtitles, helper text, footer links, timestamps, or descriptions on Login, Vault, Scanner, Share Expired, and 404 pages.
- **Recommendation:** Set `--bs-secondary-color: var(--text-muted);` and `--bs-body-color: var(--text-main);` in `:root` dark block AND/OR apply `data-bs-theme` dynamically matching `prefers-color-scheme: dark` (via a tiny `<head>` inline script + `matchMedia` listener) inside a shared HTML layout template.
- **Complexity:** Low–Medium
- **Accessibility Impact:** Critical — fails WCAG 2.2 SC 1.4.3 (Contrast Minimum) severely across all custom screens.

---

### `UX-003` — Unescaped `innerHTML` DOM XSS & Broken Error Rendering on `/scan`
- **Severity:** CRITICAL (Objective security + UX defect)
- **Screen / Component:** Network Scanner Portal (`internal/api/handler_scan.go:740-747, 758`)
- **Problem:** Server/scanner error strings (`t.result`, `err.message`) are concatenated directly into `resultContainer.innerHTML` without HTML escaping.
- **Why Problematic:** Enables DOM-based XSS if a scanner response or task result contains HTML/JS. From a pure UX perspective, any `<`/`>` characters in XML/eSCL/proxy error messages break the alert box layout and render garbled markup.
- **User Impact:** Security exposure plus unreadable error alerts when scanners return XML faults or reverse proxies return HTML error pages.
- **Recommendation:** Replace `innerHTML` string concatenation with `document.createElement()` and `.textContent`.
- **Complexity:** Low
- **Accessibility Impact:** Medium — malformed HTML inside dynamic alerts confuses screen readers.

---

### `UX-004` — Vault Portal Exposes Admin-Only Controls Without Role Feedback & Inconsistent API Errors
- **Severity:** CRITICAL (Objective workflow/UX defect)
- **Screen / Component:** Cryptographic Vault (`internal/api/handler_vault.go:33-36, 140-143, 169-171, 217-220, 291-874`)
- **Problem:** Non-superuser accounts can open `/vault` and see full configuration/rotation/password-change/recovery forms with no visual indication that those actions are superuser-only. Worse, `Setup`, `ChangePassword`, and `RotateKey` write forbidden errors via `http.Error(...)` (which forces `Content-Type: text/plain; charset=utf-8` even when the body is JSON) and return raw `err.Error()` strings.
- **Why Problematic:** Users complete multi-field forms only to hit an unexpected `403 Forbidden` or raw Go error message.
- **User Impact:** Frustration, confusion about permissions, and broken error presentation.
- **Recommendation:** Pass user role (`is_superuser`) in `/api/vault/status/` (or render server-side), hide or disable admin-only controls with a clear explanation badge for standard users, and standardize all JSON error responses via a shared `writeJSONError(w, status, msg)` helper.
- **Complexity:** Low–Medium
- **Accessibility Impact:** Low–Medium — prevents unnecessary failed form submissions and confusing error alerts.

---

### `UX-005` — Light-Mode Warning Text Contrast Failures (1.92:1 & 1.63:1)
- **Severity:** HIGH (Objective WCAG 2.2 AA failure)
- **Screen / Component:** Login Caps Lock warning (`handler_auth.go:580`), Vault Rotate Key & Recovery Key headers (`handler_vault.go:554, 577`)
- **Problem:** `#eab308` on `#ffffff` = **1.92:1**. Bootstrap `.text-warning` (`#ffc107`) on `#ffffff` = **1.63:1**.
- **Why Problematic:** Fails WCAG 2.2 SC 1.4.3 (4.5:1 for normal text, 3.0:1 for large text) by more than 2×.
- **User Impact:** Light-mode users can barely read the Caps Lock security warning or the critical "Emergency Recovery Key Created!" heading.
- **Recommendation:** Define `--warning-text` token: `#854d0e` (6.5+:1 on `#fff`) for light mode and `#facc15` for dark mode.
- **Complexity:** Low
- **Accessibility Impact:** High — fails WCAG 2.2 SC 1.4.3.

---

### `UX-006` — Dark-Mode Primary Green Text & Hover Contrast Failures
- **Severity:** HIGH (Objective WCAG 2.2 AA failure)
- **Screen / Component:** Login logo title (`handler_auth.go:520`), Vault recovery key display (`handler_vault.go:584`), primary button hover across custom pages
- **Problem:** In dark mode, `--primary-color: #1f7a2d` on `#242529` card = **2.83:1** (fails even large-text 3.0:1!). White `#ffffff` on `--primary-hover: #279939` = **3.68:1** (fails normal-text 4.5:1).
- **Why Problematic:** Brand wordmark and recovery key text become hard to read in dark mode; hovered primary buttons drop below AA contrast.
- **User Impact:** Reduced legibility of critical identifiers (including the one-time recovery key).
- **Recommendation:** Use a lighter tint (e.g., `#4ade80` or `#6ee7b7`) for `--primary-text` on dark backgrounds, and darken hover background or use `#196926` for button hover so white text stays ≥ 4.5:1.
- **Complexity:** Low
- **Accessibility Impact:** High — fails WCAG 2.2 SC 1.4.3.

---

### `UX-007` — Silent Failures & Stuck Loading States in Vault Portal
- **Severity:** HIGH (Objective usability defect)
- **Screen / Component:** Cryptographic Vault (`internal/api/handler_vault.go:678-680, 708-713, 741-743`)
- **Problem:**
  - `refreshStatus()` swallows errors with `console.error(e)` only, leaving the hero permanently stuck on **"Checking Vault Status..."** / **"Loading..."** if the network or API fails.
  - `lockNowBtn` swallows errors with `console.error(e)` and never informs the user if locking failed!
  - `btnCopyRecKey` calls `navigator.clipboard.writeText(key)` with **no `.catch()` fallback** — on plain HTTP (`http://localhost` or LAN IP without TLS), `navigator.clipboard` is `undefined` or rejects silently, breaking copy of the one-time recovery key!
- **Why Problematic:** Especially dangerous for a security vault where users assume "Lock Immediately" succeeded or assume their recovery key was copied to clipboard.
- **User Impact:** Potential data loss (un-copied recovery key) or security misconception (vault still unlocked after failed request).
- **Recommendation:** Show an explicit error banner + "Retry" button on `refreshStatus()` failure; show error toast if `lockNowBtn` fails; add a `document.execCommand('copy')` / selectable `<textarea>` fallback and `.catch()` error feedback for clipboard copy.
- **Complexity:** Low
- **Accessibility Impact:** Medium — users relying on assistive tech get no feedback on failure.

---

### `UX-008` — Missing Semantic Structure, Form Labels, ARIA States & Live Regions
- **Severity:** HIGH (Objective WCAG 2.2 AA failure)
- **Screen / Component:** All custom Go-rendered pages
- **Problem:** Multiple structural a11y gaps:
  - Missing `<h1>` on `/vault` (`handler_vault.go:419` starts at `<h2>`) and `/scan` (`handler_scan.go:415` starts at `<h2>`).
  - Missing `lang` attribute on ReDoc `<html>` (`handler_schema.go:213`).
  - Missing `<main>` landmark on Share Expired (`handler_share_links.go:427`) and 404 (`router.go:618`).
  - Unlabeled inputs `#newScannerName` and `#newScannerUrl` (`handler_scan.go:447, 450`) rely solely on `placeholder` text.
  - Close button `#btnCloseAddScanner` (`handler_scan.go:442`) has no `aria-label="Close"`.
  - Password toggle button (`handler_auth.go:425`) does not toggle `aria-pressed` or announce visibility change.
  - Dynamic notifications (`#capsLockWarning`, `#toastNotice`, `#copyToast`, `#progressContainer`, `#resultContainer`) lack `role="status"` / `role="alert"` / `aria-live`.
- **Why Problematic:** Fails WCAG 2.2 SC 1.3.1, 2.4.6, 3.1.1, 3.3.2, and 4.1.2/4.1.3.
- **User Impact:** Screen reader and keyboard-only users miss warnings, errors, toast confirmations, form field purposes, and page hierarchy.
- **Recommendation:** Fix HTML landmarks, headings, `lang="en"`, explicit `<label for="...">` elements, `aria-label`, `aria-pressed`, and `role="status"`/`aria-live="polite"` across all templates.
- **Complexity:** Low–Medium
- **Accessibility Impact:** High.

---

### `UX-009` — Content Security Policy Blocks Google Fonts in ReDoc
- **Severity:** HIGH (Objective defect)
- **Screen / Component:** OpenAPI ReDoc (`internal/api/handler_schema.go:219`) vs Middleware (`internal/api/middleware.go:25`)
- **Problem:** `Redoc()` links `https://fonts.googleapis.com/css?family=Montserrat:300,400,700|Roboto:300,400,700`, while `SecurityHeadersMiddleware` strictly sets `style-src 'self' 'unsafe-inline'; font-src 'self' data:;`.
- **Why Problematic:** The browser blocks the external stylesheet, emits CSP violation errors in console, and fails to load Montserrat/Roboto. It also breaks offline/air-gapped deployments (contradicting Paperless-go's self-hosted ethos).
- **User Impact:** Console CSP errors and inconsistent typography on `/api/schema/redoc/`.
- **Recommendation:** Remove the external Google Fonts `<link>` and use system fonts (matching the rest of the app), or self-host fonts under `/static/`.
- **Complexity:** Low
- **Accessibility Impact:** Low.

---

### `UX-010` — Fragmented Two-UI Architecture (No Editable Angular Source)
- **Severity:** HIGH (Strategic / Architectural UX constraint)
- **Screen / Component:** Entire product (`web/static/frontend/` vs custom Go pages)
- **Problem:** Only precompiled Angular v3.3.2 artifacts are committed. Custom `paperless-go` features (`/vault`, `/scan`) live outside the Angular SPA with no entry point in the main sidebar navigation, no shared state/theme toggle, and no shared notifications.
- **Why Problematic:** Users who log into Paperless-go cannot discover `/vault` or `/scan` from inside the main application after login — they are only linked in the **unauthenticated login footer**!
- **User Impact:** Severe feature discoverability problem for the repository's flagship differentiators.
- **Recommendation:** Document the integration strategy clearly: either (a) maintain a lightweight fork/patch of Paperless-ngx `src-ui` adding sidebar links & vault unlock modal, or (b) serve a thin reverse-proxy/script injection layer for custom navigation links while keeping upstream Angular upgrades clean.
- **Complexity:** High
- **Accessibility Impact:** Medium — consistent navigation landmarks improve predictability (SC 3.2.3).

---

### `UX-011` — Zero Internationalization on Custom Go Pages (English-Only)
- **Severity:** MEDIUM (Objective UX gap)
- **Screen / Component:** All custom Go pages (`handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `router.go`)
- **Problem:** Every string is hardcoded in English and `<html lang="en">` is hardcoded, even though the app defaults to locale routing (`/{lang}/`) and the README itself is written in Portuguese (`pt-PT`).
- **Recommendation:** Introduce a small Go `i18n` message map (`embed.FS` JSON files) covering at least `en-US`, `pt-PT`, `pt-BR`, and match `<html lang="...">` to the active locale.
- **Complexity:** Medium
- **Accessibility Impact:** Medium — SC 3.1.1 (Language of Page).

---

### `UX-012` — Root Language Detection Only Recognizes Portuguese
- **Severity:** MEDIUM (Objective defect)
- **Screen / Component:** Root redirect (`internal/api/router.go:549-552`)
- **Problem:** `Accept-Language` parsing only checks `strings.Contains(strings.ToLower(accept), "pt")` → `"pt-PT"`, ignoring all 35 other bundled locales (`pt-BR`, `es-ES`, `fr-FR`, `de-DE`, etc.).
- **Recommendation:** Use `golang.org/x/text/language` matcher against available subdirectories in `web/static/frontend/`.
- **Complexity:** Low
- **Accessibility Impact:** Low.

---

### `UX-013` — Massive CSS/SVG/JS Duplication & Dead `base.css`
- **Severity:** MEDIUM (Maintainability & consistency defect)
- **Screen / Component:** All custom Go handlers + `web/static/base.css`
- **Problem:** `:root` tokens, dark-mode overrides, logo SVG, `getCSRFToken()`, button styles, and toast widgets are copy-pasted across 6 handler files. Meanwhile `web/static/base.css` is completely unused dead code.
- **Recommendation:** Extract a shared Go `html/template` layout + `/static/paperless-go.css` and `/static/paperless-go.js`, and remove or repurpose `base.css`.
- **Complexity:** Medium
- **Accessibility Impact:** Positive indirect impact — fixing contrast/ARIA once fixes every page.

---

### `UX-014` — Mobile Responsiveness & Touch Target Deficiencies
- **Severity:** MEDIUM (Objective UX defect)
- **Screen / Component:** Share Landing (`handler_share_links.go:591, 613`), Login (`handler_auth.go:568`), Vault (`handler_vault.go:509`)
- **Problem:**
  - `.doc-title { max-width: 450px; }` overflows narrow mobile screens (320px–390px) and forces horizontal clipping.
  - `.content-area` PDF iframe shrinks dramatically on mobile when the `.share-nav` wraps into 2–3 rows.
  - `.toggle-pwd` button has `padding: 4px` with an `18×18px` SVG = ~26×26px hit area (passes bare 24px AA minimum but uncomfortable on mobile touchscreens; below 44px best practice).
  - `#autoLockTimerBox` places two text spans on one flex row with no `flex-wrap: wrap` or responsive stacking.
- **Recommendation:** Use `max-width: min(450px, 70vw)` / `min-width: 0`, `flex-wrap: wrap`, and `min-width: 40px; min-height: 40px;` touch targets for icon buttons.
- **Complexity:** Low
- **Accessibility Impact:** Medium — WCAG 2.2 SC 2.5.8 (Target Size Minimum) & SC 1.4.10 (Reflow).

---

### `UX-015` — High-Stakes Flows Lack Loading States, Confirmation Context, & Replace `alert()`
- **Severity:** MEDIUM (Usability defect)
- **Screen / Component:** Vault (`handler_vault.go:545-589`), Scanner (`handler_scan.go:678, 694`)
- **Problem:**
  - Rotating VMEK (`handler_vault.go:545-558`) re-encrypts all vault documents atomically on disk with **no disabled button/spinner**, no warning showing how many documents will be re-encrypted, and no recovery-key reminder.
  - Recovery Key modal (`handler_vault.go:575-589`) shows literal placeholder `XXXX-XXXX-XXXX` in the markup, offers no Download `.txt`/Print button, and dismisses permanently on a single click without confirmation checkbox.
  - Scanner registration uses blocking browser `alert()` dialogs (`handler_scan.go:678, 694`) and provides no loading indicator during the live eSCL capability probe (`Test & Save Scanner`).
- **Recommendation:** Add inline alert banners, disabled loading states with spinners during async POSTs, document count in rotation confirmation, and a download/checkbox guard on the one-time recovery key screen.
- **Complexity:** Low–Medium
- **Accessibility Impact:** Medium.

---

### `UX-016` — Missing `@media (prefers-reduced-motion: reduce)` Support
- **Severity:** MEDIUM (Objective WCAG 2.2 AA / best-practice gap)
- **Screen / Component:** All custom Go pages (`handler_auth.go:504-508`, `handler_scan.go:514`)
- **Problem:** Login card uses `fadeIn` keyframe animation and CSS transitions; Scanner uses Bootstrap `progress-bar-animated`; no custom page includes a `@media (prefers-reduced-motion: reduce)` override.
- **Recommendation:** Add a global reduced-motion rule inside the shared stylesheet disabling animations and transitions when requested by the OS.
- **Complexity:** Low
- **Accessibility Impact:** Medium — WCAG 2.2 SC 2.3.3.

---

### `UX-017` — Poor `423 Locked` Vault Error Experience Inside Bundled Angular SPA
- **Severity:** MEDIUM (Integration UX defect)
- **Screen / Component:** Document API (`handler_documents.go:616`, etc.) → Bundled Angular SPA
- **Problem:** 16+ document endpoints return HTTP `423 Locked` when a document is vault-protected and the vault is locked. Because the bundled Angular v3.3.2 SPA has no custom handler for `423`, users see only a raw error toast with no "Unlock Vault" button or link to `/vault`.
- **Recommendation:** Clearly indicate vault status in document metadata/title prefix or custom UI workflow documentation; long-term, add a lightweight Angular HTTP interceptor (or wrapper) redirecting/offering a link to `/vault?next=...`.
- **Complexity:** Medium–High
- **Accessibility Impact:** Low–Medium.

---

### `UX-018` — Vault-Protected Public Share Link Returns Raw Plain Text
- **Severity:** MEDIUM (Visual/UX inconsistency)
- **Screen / Component:** `internal/api/handler_share_links.go:398`
- **Problem:** Accessing a share link for a vault-protected document calls `http.Error(..., http.StatusLocked)`, returning unstyled plain text instead of matching the styled HTML card used for expired links (`handler_share_links.go:409-431`).
- **Recommendation:** Render a styled HTML page (matching expired link aesthetics) when `isHtmlClient` is true.
- **Complexity:** Low
- **Accessibility Impact:** Low.

---

### `UX-019` — Unauthenticated Login Footer Links Bounce Users Back to Login
- **Severity:** MEDIUM (Navigation UX defect)
- **Screen / Component:** `internal/api/handler_auth.go:602-607`
- **Problem:** The login page footer links to `/scan` and `/vault`, both of which are wrapped in `requireWebLogin` (`router.go:440-448`) and immediately redirect unauthenticated users right back to `/accounts/login/?next=/scan` (or `/vault`).
- **Recommendation:** Either remove `/scan` and `/vault` from the unauthenticated login footer or label them as shortcuts ("Sign in to eSCL Scanner" / "Sign in to Security Vault") linking to `/accounts/login/?next=/scan` and `?next=/vault`. Better yet, move those links into an authenticated navigation bar.
- **Complexity:** Low
- **Accessibility Impact:** Low.

---

### `UX-020` — Misleading Hardcoded Dummy Scanner Returned When None Are Registered
- **Severity:** MEDIUM (Objective UX defect)
- **Screen / Component:** `internal/api/handler_scan.go:75-89, 569-572`
- **Problem:** When `/api/scanners/` returns `[]`, `loadScanners()` falls back to legacy `/api/scan/scanners/`, which fabricates a fake `"Network eSCL Scanner"` at `"http://localhost:8080/eSCL"`. Users on a fresh install see a pre-selected scanner that does not exist and fail confusingly when clicking "Start Scan".
- **Recommendation:** Remove the fake fallback in `/scan` UI and render a clear **empty state** with an onboarding call-to-action ("No scanners registered yet — click **+ Register Scanner** to connect your network printer.").
- **Complexity:** Low
- **Accessibility Impact:** Low.

---

### `UX-021` — Unused Legacy Django Static Assets Shipped in `web/static/`
- **Severity:** LOW (Hygiene / footprint)
- **Screen / Component:** `web/static/{account,admin,django_extensions,guardian,mfa,rest_framework,treenode}/`
- **Recommendation:** Audit and remove unused Django assets to reduce binary/container size and avoid confusion.
- **Complexity:** Low

---

### `UX-022` — Inconsistent Product Branding Across Entry Points
- **Severity:** LOW (Subjective/Brand consistency)
- **Screen / Component:** Login (`handler_auth.go:593-594`), Vault (`handler_vault.go:404`), Scanner (`handler_scan.go:400`), README (`README.md:1`)
- **Problem:** README titles the project `paperless-go`, while custom pages show `Paperless-ngx` with `"High-Performance Go Backend"` on Login and no subtitle on Vault/Scanner.
- **Recommendation:** Standardize branding (e.g., `Paperless-ngx` logo with subtle `Go` badge or user-configurable `app_title` from settings).
- **Complexity:** Low

---

### `UX-023` — Sparse Custom 404 Page
- **Severity:** LOW (Enhancement)
- **Screen / Component:** `internal/api/router.go:575-626`
- **Recommendation:** Wrap content in `<main>`, add `prefers-reduced-motion`, and offer secondary links (e.g., Network Scanner, Security Vault) or "Go Back" button.
- **Complexity:** Low

---

### `UX-024` — Inline `onclick` Handler in Public Share Page
- **Severity:** LOW (Code hygiene / CSP readiness)
- **Screen / Component:** `internal/api/handler_share_links.go:678`
- **Problem:** Uses `onclick="copyLink()"` instead of `addEventListener`, blocking future removal of `'unsafe-inline'` from `script-src` CSP.
- **Recommendation:** Attach listener via `document.getElementById('copyLinkBtn').addEventListener(...)`.
- **Complexity:** Low

---

### `UX-025` — Default Scan Filename Extension Always `.pdf` Even for JPEG
- **Severity:** LOW (Objective minor UX bug)
- **Screen / Component:** `internal/api/handler_scan.go:530-531, 494-497`
- **Problem:** Default filename is initialized to `Scan_<timestamp>.pdf` and does not update to `.jpg` when the user changes Format to `image/jpeg`.
- **Recommendation:** Add a `change` listener on `#scanFormat` that swaps `.pdf` ↔ `.jpg` if the user hasn't manually changed the extension.
- **Complexity:** Low
