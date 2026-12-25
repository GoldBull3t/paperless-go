# Accessibility Audit (WCAG 2.2 AA) — `paperless-go`

**Audit Date:** 2026-12-25 (Commit `f6cd0a8`)  
**Method:** Static source review of custom Go HTML portals (automated `axe-core` browser scan still required in staging).

## 1. Verified Accessibility Strengths (After `f6cd0a8`)
- `/accounts/login/`: `role="alert"` error banner, `aria-label="Toggle password visibility"`, `:focus-visible` ring, `@media (prefers-reduced-motion: reduce)`, `<main>` landmark.
- `/vault`: `role="region" aria-label="Emergency Recovery Key"`, `tabindex="-1"`, `role="status" aria-live="polite"` toast, `aria-hidden="true"` warning SVG, accessible warning color contrast variables (`#92400e` light / `#facc15` dark).
- `/scan`: `role="alert"` inline form error banner, `<label class="visually-hidden">` on scanner name input.

## 2. Confirmed Remaining Accessibility Defects

| ID | Location | WCAG Criterion | Issue | Fix |
| :--- | :--- | :--- | :--- | :--- |
| `A11Y-NEW-01` | `internal/api/handler_scan.go:453` | 4.1.2 Name, Role, Value | Close button `<button type="button" class="btn-close btn-sm" id="btnCloseAddScanner"></button>` has **no `aria-label="Close"`**. | Add `aria-label="Close"`. |
| `A11Y-NEW-02` | `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `router.go` | 2.3.3 Animation from Interactions | Missing `@media (prefers-reduced-motion: reduce)` rule (only present on login page). | Add reduced-motion CSS in shared portal stylesheet. |
| `A11Y-NEW-03` | All 4 custom portals | 3.1.1 Language of Page | Hardcoded `<html lang="en">` even when user locale is `pt-PT`, `fr-FR`, `de-DE`, etc. | Set `lang` dynamically from user language preference. |
| `A11Y-NEW-04` | All custom portals | 2.4.7 Focus Visible | Explicit `:focus-visible` styling is only defined for `.toggle-pwd` on login; verify Bootstrap focus ring contrast in dark mode across all portals. | Standardize focus-visible styles in shared CSS. |

## 3. Required Live Verification
Run **Playwright + `@axe-core/playwright`** on `/accounts/login/`, `/vault`, `/scan`, `/share/{slug}`, and core Angular screens (dashboard, document list, document viewer, upload, settings).
