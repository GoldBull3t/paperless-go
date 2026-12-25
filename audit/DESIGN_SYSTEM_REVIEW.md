# Design System Review — `paperless-go`

**Audit Date:** 2026-12-25 (Commit `f6cd0a8`)

## 1. Current State
- **Main App (Angular):** Cohesive upstream Paperless-ngx Bootstrap/ng-bootstrap design system.
- **Custom Go Portals:** Ad-hoc inline HTML/CSS strings embedded inside Go handler files (`handler_auth.go`, `handler_vault.go`, `handler_scan.go`, `handler_share_links.go`, `router.go`). No shared template engine or design-token stylesheet exists for Go-rendered pages.

## 2. Token Drift Observed
- Card border radius varies (`12px` login/scan/404 vs `14px` vault).
- Shadows vary (`0 10px 25px` login/404 vs `0 4px 20px` vault vs `0 4px 15px` scan).
- Viewport height uses `100dvh` on login/share/404 vs `100vh` on vault.
- Brand logo `<svg>` duplicated in 4+ Go files.

## 3. Recommended Refactor
1. Create `internal/api/templates/` using Go `embed.FS` + `html/template`.
2. Extract a single `web/static/portals.css` holding `--bg-app`, `--bg-card`, `--primary-color`, `--warning-color`, focus rings, and `prefers-reduced-motion` rules.
3. Share a single header/footer/logo partial across `/accounts/login/`, `/vault`, `/scan`, `/share/{slug}`, and `404`.
