# Accessibility Audit (WCAG 2.2 AA) — `paperless-go`

**Standard:** WCAG 2.2 Level AA  
**Scope:** All custom Go-rendered HTML/CSS/JS pages (`handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `handler_schema.go`, `router.go`). Note: The bundled Paperless-ngx Angular v3.3.2 SPA is precompiled upstream output; no editable source exists in this repo.

---

## 1. Exact Color Contrast Calculations (WCAG 2.2 SC 1.4.3 & 1.4.11)

All ratios computed directly from exact hex/rgba values using the W3C relative luminance formula. Thresholds: **4.5:1** normal text (`< 18pt` / `< 14pt` bold), **3.0:1** large text & UI components.

### Light Mode

| Foreground | Background | Ratio | Status | Where Used |
|---|---|---|---|---|
| `#212529` (body) | `#f4f6f8` (app bg) | **14.24:1** | PASS | All custom pages |
| `#212529` (body) | `#ffffff` (card bg) | **15.43:1** | PASS | All custom pages |
| `#585c5e` (`rgba(33,37,41,0.75)` on `#fff`) | `#ffffff` | **6.76:1** | PASS | Bootstrap v5.3.8 `.text-muted` |
| `#6c757d` (custom `--text-muted`) | `#ffffff` | **4.69:1** | PASS | Login checkbox label, floating labels |
| `#6c757d` (custom `--text-muted`) | `#f4f6f8` | **4.33:1** | **FAIL (normal)** | Muted text directly on app background |
| `#17541f` (primary) | `#ffffff` | **9.03:1** | PASS | Login logo title, recovery key |
| `#ffffff` | `#17541f` (btn-primary) | **9.03:1** | PASS | Primary buttons |
| `#ffffff` | `#124018` (btn-primary:hover) | **11.85:1** | PASS | Primary button hover |
| `#ffffff` | `#dc3545` (btn-danger) | **4.53:1** | PASS | Danger buttons / badges |
| `#ffffff` | `#198754` (success badge) | **4.53:1** | PASS | Success badges / toasts |
| `#212529` | `#ffc107` (warning badge) | **9.46:1** | PASS | "Feeder Empty" badge |
| `#055160` | `#cff4fc` (alert-info) | **7.65:1** | PASS | 2FA info alert, Vault timer |
| `#58151c` | `#f8d7da` (alert-danger) | **10.22:1** | PASS | Login error alert |
| **`#eab308`** | **`#ffffff`** | **1.92:1** | **FAIL (CRITICAL)** | Login `#capsLockWarning` (`handler_auth.go:580`) |
| **`#ffc107`** | **`#ffffff`** | **1.63:1** | **FAIL (CRITICAL)** | Vault `.text-warning` headings (`handler_vault.go:554,577`) |

### Dark Mode (`prefers-color-scheme: dark`, WITHOUT `data-bs-theme="dark"`)

| Foreground | Background | Ratio | Status | Where Used |
|---|---|---|---|---|
| `#e2e8f0` (body) | `#121315` (app bg) | **15.08:1** | PASS | All custom pages |
| `#e2e8f0` (body) | `#242529` (card bg) | **12.42:1** | PASS | All custom pages |
| `#94a3b8` (custom `--text-muted`) | `#242529` | **5.97:1** | PASS | Only where inline `var(--text-muted)` is explicitly used |
| `#94a3b8` (custom `--text-muted`) | `#1c1d21` | **6.57:1** | PASS | Input labels |
| **`#222529`** (`rgba(33,37,41,0.75)` composited) | **`#242529`** | **1.01:1** | **FAIL (CRITICAL)** | **ALL `.text-muted` elements on cards (`UX-002`)** |
| **`#1d2024`** (`rgba(33,37,41,0.75)` composited) | **`#121315`** | **1.14:1** | **FAIL (CRITICAL)** | **ALL `.text-muted` elements on app bg (`UX-002`)** |
| **`#000000`** (`.btn-close` icon) | **`#242529`** | **1.37:1** | **FAIL (CRITICAL)** | Scanner close button (`handler_scan.go:442`) |
| **`#1f7a2d`** (`--primary-color`) | **`#242529`** | **2.83:1** | **FAIL (HIGH)** | Login title, Vault recovery key (`UX-006`) |
| **`#6c757d`** (`.btn-outline-secondary`) | **`#242529`** | **3.26:1** | **FAIL (normal)** | Secondary outline buttons on Vault/Scan/Login |
| **`#0d6efd`** (`.text-primary`) | **`#242529`** | **3.40:1** | **FAIL (normal)** | Vault recovery key box (`handler_vault.go:584`) |
| **`#dc3545`** (`.text-danger`) | **`#242529`** | **3.38:1** | **FAIL (normal)** | Vault recovery heading / locked icon |
| `#ffffff` | `#1f7a2d` (btn-primary) | **5.41:1** | PASS | Primary buttons |
| **`#ffffff`** | **`#279939`** (btn-primary:hover) | **3.68:1** | **FAIL (normal)** | Primary button hover (`UX-006`) |
| `#eab308` | `#242529` | **7.98:1** | PASS | Login Caps Lock warning |
| `#ffc107` | `#242529` | **9.39:1** | PASS | Vault warning headings |

---

## 2. WCAG 2.2 AA Checklist by Criterion

| Criterion | Status | Evidence & Notes |
|---|---|---|
| **1.1.1 Non-text Content** | Partial | Decorative SVG logos lack `aria-hidden="true"`. Share page image preview has generic `alt="Document Preview"` (`handler_share_links.go:511`). |
| **1.3.1 Info & Relationships** | **FAIL** | Vault (`handler_vault.go:419`) & Scan (`handler_scan.go:415`) skip `<h1>`. Share Expired (`handler_share_links.go:427`) & 404 (`router.go:618`) lack `<main>`. Scan add-scanner inputs (`handler_scan.go:447,450`) lack `<label>`. |
| **1.4.3 Contrast (Minimum)** | **FAIL** | `.text-muted` dark mode **1.01:1** (`UX-002`); light warning text **1.63:1–1.92:1** (`UX-005`); dark primary text **2.83:1** (`UX-006`). |
| **1.4.10 Reflow (320px)** | Partial | Share Landing `.doc-title { max-width: 450px }` overflows narrow phones; Vault/Scan headers lack `flex-wrap` (`UX-014`). |
| **1.4.11 Non-text Contrast** | **FAIL** | `.btn-close` black icon on `#242529` = **1.37:1** (`handler_scan.go:442`); unstyled borders in dark mode. |
| **2.1.1 Keyboard** | Pass (mostly) | Native `<button>`, `<a>`, `<input>`, `<select>` used properly across custom pages. |
| **2.3.3 Animation from Interactions** | **FAIL** | No `@media (prefers-reduced-motion: reduce)` rule anywhere; `fadeIn`, CSS transitions, and `progress-bar-animated` always run (`UX-016`). |
| **2.4.1 Bypass Blocks** | Partial | Small single-card pages; no skip-to-content link needed on Login/404, minor value on Share/Vault/Scan. |
| **2.4.2 Page Titled** | Pass | Every custom page has a descriptive `<title>`. |
| **2.4.7 Focus Visible** | Pass (partial) | Bootstrap focus rings apply to `.form-control`/`.btn`; `.toggle-pwd` in `handler_auth.go:568` uses browser default outline which may vary across dark themes. |
| **2.5.8 Target Size (Minimum)** | Partial | `.toggle-pwd` (`padding: 4px`, 18px icon ≈ 26×26px) barely clears 24×24px minimum; below 44×44px touch guidance. |
| **3.1.1 Language of Page** | **FAIL** | ReDoc (`handler_schema.go:213`) omits `lang` completely. Other custom pages hardcode `lang="en"` even for non-English users (`UX-011`). |
| **3.3.1 Error Identification** | Partial | Login renders `role="alert"` (`handler_auth.go:363`). Vault swallows `refreshStatus()` / `lockNowBtn` errors silently (`UX-007`). |
| **3.3.2 Labels or Instructions** | **FAIL** | `#newScannerName` and `#newScannerUrl` (`handler_scan.go:447,450`) rely solely on `placeholder`. |
| **4.1.2 Name, Role, Value** | **FAIL** | `#btnCloseAddScanner` (`handler_scan.go:442`) has no accessible name; `#togglePasswordBtn` (`handler_auth.go:425`) lacks `aria-pressed` state update. |
| **4.1.3 Status Messages** | **FAIL** | `#toastNotice` (`handler_vault.go:593`), `#copyToast` (`handler_share_links.go:701`), `#capsLockWarning` (`handler_auth.go:437`), `#progressContainer` & `#resultContainer` (`handler_scan.go:508,518`) lack `role="status"` / `role="alert"` / `aria-live="polite"`. |

---

## 3. Priority Accessibility Remediation Order

1. **Fix `data-bs-theme` + `--bs-secondary-color` / `--bs-body-color` dark mode** (`UX-002`) — instantly resolves the worst 1.01:1 and 1.37:1 failures across all 6 pages.
2. **Delete stray JS after `</script>` on `/scan`** (`UX-001`) — stops screen readers from announcing raw code.
3. **Fix light-mode warning colors & dark-mode primary text/hover** (`UX-005`, `UX-006`).
4. **Add missing `<label>`, `aria-label`, `aria-live`, `role="status"`, `aria-pressed`, `<h1>`, `<main>`, and `lang` attributes** (`UX-008`).
5. **Add `@media (prefers-reduced-motion: reduce)`** (`UX-016`).
6. **Add `flex-wrap` and `40×40px` touch target sizing** (`UX-014`).
