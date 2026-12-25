# Accessibility Audit (WCAG 2.2 AA Review) — `paperless-go`

> **Note:** Automated `axe-core` + Playwright runtime verification was not executed on this host (no browser binary/Playwright installed). Findings below are based on static HTML/CSS/JS review of custom portals.

| ID | Criterion | Severity | Location | Issue | Fix |
| :--- | :--- | :---: | :--- | :--- | :--- |
| **A11Y-001** | 4.1.2 Name, Role, Value | HIGH | `handler_scan.go:500` | `alert()` used instead of accessible inline status region (`role="alert"` / `aria-live="polite"`). | Replace `alert()` with ARIA live region banner. |
| **A11Y-002** | 4.1.3 Status Messages | MEDIUM | `handler_vault.go:580` | Toast notification `#toastNotice` lacks `role="status"` and `aria-live="polite"`. | Add `role="status" aria-live="polite"`. |
| **A11Y-003** | 1.3.1 Info and Relationships | MEDIUM | `handler_scan.go:420` | Scanner registration inputs (`#newScannerName`, `#newScannerUrl`) lack `<label>` elements (rely solely on `placeholder`). | Add visible or `visually-hidden` `<label for="...">`. |
| **A11Y-004** | 2.4.7 Focus Visible | LOW | `handler_auth.go:440` | `.toggle-pwd` button has no distinct `:focus-visible` outline styling. | Add clear `:focus-visible` ring. |
| **A11Y-005** | 1.4.3 Contrast (Minimum) | MEDIUM | `handler_vault.go:565` | Warning text (`text-warning` `#ffc107`) on white light-mode card background has low contrast ratio (~1.6:1). | Use darker amber/brown (`#854d0e` / `text-warning-emphasis`) on light backgrounds. |
| **A11Y-006** | 2.3.3 Animation / Reduced Motion | LOW | `handler_auth.go:395` | `fadeIn` CSS animation ignores `@media (prefers-reduced-motion: reduce)`. | Wrap animations with `prefers-reduced-motion` guard. |
| **A11Y-007** | 3.1.1 Language of Page | LOW | All custom portals | `<html lang="en">` hardcoded even for `pt-PT` / `pt-BR` users. | Set `lang` attribute dynamically from cookie/config. |
| **A11Y-008** | 2.4.11 Focus / Keyboard in Recovery Modal | LOW | `handler_vault.go:555` | Recovery key panel displays without moving keyboard focus to the heading or copy button. | Call `.focus()` on reveal. |
| **A11Y-009** | 1.1.1 Non-text Content | LOW | `handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go` | Decorative inline SVGs lack `aria-hidden="true"`. | Add `aria-hidden="true"` to decorative icons. |

**Recommended Runtime Verification:** Run Playwright + `@axe-core/playwright` against `/accounts/login/`, `/vault`, `/scan`, `/share/{slug}`, and main Angular SPA views (light + dark modes, desktop + mobile viewports).
