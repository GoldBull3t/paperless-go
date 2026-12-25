# UI Visual Audit — `paperless-go`

**Audit Date:** 2026-12-25 (Commit `f6cd0a8`)

## 1. Visual Consistency Assessment
- **Main Angular App:** Uses the upstream compiled Paperless-ngx Angular bundle across 37 locales (`web/static/frontend/`), inheriting mature Bootstrap-based visual hierarchy, document viewer, and responsive tables.
- **Custom Go HTML Portals (`/accounts/login/`, `/vault`, `/scan`, `/share/{slug}`, `404`):**
  - Clean, cohesive green Paperless brand accent (`#17541f` light / `#1f7a2d` dark), rounded cards, subtle borders, and dark-mode CSS custom properties.
  - **Strengths:** Consistent inline SVG document logo mark, accessible dark-mode warning override (`.text-warning-accessible`) on `/vault`, clean `404` and expired share-link states.
  - **Inconsistencies Verified in Code:**
    1. CSS `:root` tokens and `<svg>` logos are copy-pasted inline across 5 separate Go files (`handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `router.go`).
    2. `/scan` uses `border-dashed` and `border-radius: 12px` while `/vault` uses `14px` and `box-shadow: 0 4px 20px`.
    3. `/vault` uses `100vh` while login, share, and 404 use `100dvh`.

## 2. Live Screenshot Verification Required
Run Playwright visual regression snapshots at `1440×900`, `1024×768`, `768×1024`, and `390×844` (light & dark mode) before final release sign-off.
