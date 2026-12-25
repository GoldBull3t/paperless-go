# UX Improvement Roadmap — `paperless-go`

**Audit Date:** 2026-12-25 (Commit `f6cd0a8`)

## Quick Wins (< 1 day)
1. Add `aria-label="Close"` to `#btnCloseAddScanner` (`internal/api/handler_scan.go:453`). (`A11Y-NEW-01`)
2. Change `min-height: 100vh` to `100dvh` in `/vault` (`handler_vault.go:400`). (`UX-NEW-04`)
3. Add `.catch()` fallback on `navigator.clipboard.writeText` in `/share/{slug}` (`handler_share_links.go:538`). (`UX-NEW-03`)
4. Return real HTTP 4xx/5xx errors from `Rotate`, `EditPDF`, and `RemovePassword` so the UI never displays false "OK" feedback (`BUG-NEW-06` / `UX-NEW-02`).

## Medium-Term (1–2 weeks)
5. Extract custom Go HTML portals into shared `embed.FS` templates + `portals.css` design tokens (including `prefers-reduced-motion` and consistent `:focus-visible`). (`A11Y-NEW-02`, `A11Y-NEW-04`)
6. Add dynamic `<html lang="...">` and i18n dictionary (`en-US`, `pt-PT`, `pt-BR`) to Go portals (`UX-NEW-01`, `A11Y-NEW-03`).
7. Sync portal dark/light theme preference with Angular user settings (`UX-NEW-05`).

## Validation Gate
8. Run **Playwright + `axe-core`** across desktop (`1440×900`), tablet (`768×1024`), and mobile (`390×844`) viewports in both light and dark modes.
