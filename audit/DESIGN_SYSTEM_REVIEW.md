# Design System Review — `paperless-go`

**Goal:** Evaluate design token consistency, component reuse, duplication across Go handlers, and alignment with the bundled Paperless-ngx Angular v3.3.2 / Bootstrap 5.3 design system.

---

## 1. Current State: Three Disconnected Style Layers

1. **Bundled Paperless-ngx Angular SPA tokens** (`web/static/frontend/en-US/index.html:12`):
   - Primary: `--pngx-primary: 128, 57%; --pngx-primary-lightness: 21%;` (light) / `31%` (dark)
   - Backgrounds: `--pngx-bg-alt: #fff / #242529`, `--pngx-bg-darker: #f4f6f5 / #121315`
   - Radius: `--bs-border-radius: 0.425rem`
   - Font size: `--pngx-body-font-size: 0.875rem`
   - Theme switching: `data-bs-theme="auto"` on `<html>` + `@media (prefers-color-scheme: dark)`

2. **Dead legacy Django stylesheet** (`web/static/base.css`, 95 lines):
   - Uses `--pngx-primary: #17541f`, `--bs-body-bg: #f5f5f5 / #161618`, `--bs-body-color: #abb2bf`.
   - **Never referenced** by any Go handler in `internal/api/`.

3. **Copy-pasted inline `<style>` blocks in 6 Go handlers**:
   - `internal/api/handler_auth.go:475-586` (~110 lines)
   - `internal/api/handler_vault.go:303-395` (~92 lines)
   - `internal/api/handler_scan.go:333-396` (~63 lines)
   - `internal/api/handler_share_links.go:417-422` & `531-657` (~132 lines)
   - `internal/api/router.go:583-615` (~32 lines)
   - `internal/api/handler_schema.go:176-181` & `220`

**Total duplicated inline CSS:** ~435+ lines across Go source strings, with zero single source of truth.

---

## 2. Token Drift Matrix

| Token Concept | Angular SPA | `handler_auth` / `vault` / `scan` / `share` / `404` | Dead `base.css` |
|---|---|---|---|
| Light app background | `#f4f6f5` | `#f4f6f8` | `#f5f5f5` |
| Dark app background | `#121315` | `#121315` | `#161618` |
| Dark card background | `#242529` | `#242529` | (unset) |
| Primary (light) | `#17541f` | `#17541f` | `#17541f` |
| Primary (dark) | `hsl(128,57%,31%)` (`#227c2e`) | `#1f7a2d` | (unset) |
| Muted text (dark) | `#6c757d` (`--bs-secondary-color`) | `--text-muted: #94a3b8` (not bound to BS5 `.text-muted`!) | `#abb2bf` |
| Border radius (card) | `0.425rem` | `12px` / `14px` | default |
| Body font size | `0.875rem` | `1rem` (BS5 default) | default |

---

## 3. Duplicated Code & Component Reuse Opportunities

| Repeated Pattern | Where Duplicated | Recommended Shared Unit |
|---|---|---|
| `:root` + dark `@media` tokens | `auth`, `vault`, `scan`, `share` (×2), `404` | `/static/paperless-go.css` |
| Bootstrap `data-bs-theme` sync script | Missing everywhere! | Inline 3-line `<head>` script in shared Go layout template |
| Paperless SVG brand logo | `auth`, `vault`, `scan`, `share` | Go template partial `{{template "logo" .}}` |
| Top navigation header (`.nav-header`) | `vault`, `scan`, `share` | Go template partial `{{template "header" .}}` |
| `getCSRFToken()` helper | `vault` (`handler_vault.go:623`), `scan` (`handler_scan.go:533`) | `/static/paperless-go.js` |
| Toast notification component | `vault` (`#toastNotice`), `share` (`#copyToast`) | Shared CSS class `.pg-toast` + JS `showToast(msg, type)` with `role="status"` |
| JSON error response writer | Ad-hoc `http.Error` vs `json.NewEncoder` | Go helper `writeJSONError(w, status, msg)` |
| Centered status card (Expired / 404 / Vault-locked share) | `share`, `404` | Go template partial `status_card.html` |

---

## 4. Recommended Canonical Design System Architecture

Extract a tiny `internal/api/templates/` directory (embedded with `//go:embed`) plus `/static/paperless-go.css` and `/static/paperless-go.js`:

1. **Align tokens with Paperless-ngx Angular v3.3.2**:
   ```css
   :root {
     --pg-bg-app: #f4f6f5;
     --pg-bg-card: #ffffff;
     --pg-text-main: #212529;
     --pg-text-muted: #596068;     /* >= 6.3:1 on #fff, >= 5.8:1 on #f4f6f5 */
     --pg-border: #dee2e6;
     --pg-primary: #17541f;
     --pg-primary-hover: #124018;
     --pg-primary-text: #17541f;   /* 9.03:1 on #fff */
     --pg-warning-text: #854d0e;   /* 6.5+:1 on #fff */
     --pg-radius-card: 0.75rem;
     --pg-radius-control: 0.425rem; /* matches Angular SPA */
   }

   [data-bs-theme="dark"] {
     --pg-bg-app: #121315;
     --pg-bg-card: #242529;
     --pg-text-main: #e2e8f0;
     --pg-text-muted: #94a3b8;     /* 5.97:1 on #242529 */
     --pg-border: #34373d;
     --pg-primary: #1f7a2d;
     --pg-primary-hover: #196926;  /* white text stays >= 6.3:1 */
     --pg-primary-text: #4ade80;   /* high contrast on dark cards */
     --pg-warning-text: #facc15;   /* 9.5+:1 on #242529 */
     --bs-body-bg: var(--pg-bg-app);
     --bs-body-color: var(--pg-text-main);
     --bs-secondary-color: var(--pg-text-muted);
     --bs-border-color: var(--pg-border);
   }

   @media (prefers-reduced-motion: reduce) {
     *, *::before, *::after {
       animation-duration: 0.01ms !important;
       animation-iteration-count: 1 !important;
       transition-duration: 0.01ms !important;
     }
   }
   ```
2. **Sync `data-bs-theme` automatically** in `<head>` before first paint so Bootstrap v5.3.8 native components (`.text-muted`, `.btn-close`, `.alert-*`, `.form-select`, `.progress`) automatically switch themes cleanly without flash of wrong theme.
3. **Remove dead `web/static/base.css`** (or replace it with the canonical stylesheet) and audit legacy Django static directories (`UX-021`).
