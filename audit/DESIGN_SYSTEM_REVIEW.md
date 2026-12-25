# Design System Review — `paperless-go`

## 1. Current State
- **Primary UI:** Official Paperless-ngx Angular v3.3.2 SPA (Bootstrap 5 + ngx-bootstrap + custom Angular SCSS compiled into `web/static/frontend/`).
- **Custom Portals:** 5 inline HTML strings embedded directly inside Go handlers (`handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `router.go`).

## 2. Structural Debt
- **No shared template/layout layer:** CSS custom properties (`--bg-app`, `--bg-card`, `--primary-color`, etc.), header bars, SVG brand marks, and toast notifications are copy-pasted across 5 Go files.
- **No theme synchronization:** Custom portals read only OS `prefers-color-scheme`, disconnected from Paperless `ui_settings` theme preference.
- **No shared client JS helper:** `getCSRFToken()` is duplicated in `handler_vault.go` and `handler_scan.go`.

## 3. Recommended Consolidation
1. Extract shared `web/templates/` using Go `html/template` + `embed.FS` with a single `base.html` layout and shared `portal.css` / `portal.js`.
2. Reuse exact Bootstrap 5 tokens and CSS custom properties from Paperless-ngx.
3. Add a reusable accessible toast/alert component (`role="status"` / `role="alert"`).
4. Add lightweight i18n lookup helper matching the user's locale (`en-US`, `pt-PT`, `pt-BR`).
