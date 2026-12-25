# UI Visual Design Audit — `paperless-go`

## 1. Visual Strengths
- Clean, modern Bootstrap 5 card aesthetic across Login, `/vault`, `/scan`, `/share/{slug}`, and 404 pages.
- Consistent brand green palette (`#17541f` light / `#1f7a2d` dark) with automatic `@media (prefers-color-scheme: dark)` support.
- Thoughtful touches on Login: password visibility toggle, Caps Lock warning, loading button state (`Verifying...`).
- Clear status hero card on `/vault` with distinct icons/badges for Unconfigured, Locked, and Unlocked.

## 2. Visual Inconsistencies & Defects
1. **Broken raw text on `/scan` (`UX-001` / `BUG-002`):** Raw JS code visible at bottom of viewport breaks layout polish.
2. **Dark mode mismatch with Angular SPA:** Custom portals rely strictly on OS `prefers-color-scheme: dark`, ignoring the user's explicit light/dark theme toggle stored in `ui_settings`.
3. **Duplicated inline CSS/SVG across 4 Go files:** Each custom HTML page (`handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`) and `router.go` copy-pastes nearly identical `<style>` blocks and logo SVGs instead of sharing a template.
4. **Hardcoded `height: 100vh` on 404/Expired Share cards:** Can clip vertically on short mobile viewports in landscape orientation; prefer `min-height: 100dvh`.
5. **`/share/{slug}` title truncation:** `.doc-title { max-width: 450px }` can overflow awkwardly on narrow screens (<480px); prefer `max-width: 100%` with flexbox `min-width: 0`.
6. **Hardcoded English badge/button labels** alongside localized Portuguese/international Angular UI.
