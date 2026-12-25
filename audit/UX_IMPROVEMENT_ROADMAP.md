# UX Improvement Roadmap — `paperless-go`

## Quick Wins (1–2 days)
1. Remove orphaned JS lines in `handler_scan.go:760-767` (`UX-001`) and switch `innerHTML` to `textContent` (`SEC-009`).
2. Reflect real SMTP/AI configuration flags in `handler_ui_settings.go` (`UX-002`).
3. Add `role="status"` / `aria-live="polite"` to `/vault` toast (`A11Y-002`) and proper `<label>` elements on `/scan` (`A11Y-003`).
4. Fix low-contrast warning text on `/vault` light mode (`A11Y-005`) and add `prefers-reduced-motion` guard (`A11Y-006`).
5. Hide unauthenticated footer links on `/accounts/login/` (`UX-008`) and add `min-height: 100dvh` on centered cards.

## Medium-Term Improvements (1–2 weeks)
6. Extract custom HTML portals into shared `html/template` files with unified CSS/JS (`DESIGN_SYSTEM_REVIEW.md`).
7. Add confirmation checkbox + downloadable `.txt` Emergency Kit in `/vault` setup flow (`UX-004`).
8. Replace `alert()` with inline alerts and add delete/re-test actions for scanners on `/scan` (`UX-006`).
9. Add mobile-friendly PDF fallback on `/share/{slug}` (`UX-009`).
10. Add progress feedback on Vault Key Rotation (`UX-005`).

## Strategic Enhancements (1 month+)
11. Localize custom portals (`en-US`, `pt-PT`, `pt-BR`) using the user's Paperless language cookie (`UX-007`).
12. Sync custom portal light/dark theme with `ui_settings` theme preference.
13. Run automated Playwright + `axe-core` E2E/accessibility suite in CI across desktop and mobile viewports.
