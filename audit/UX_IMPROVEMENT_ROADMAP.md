# UX Improvement Roadmap — `paperless-go`

Prioritized, actionable plan to remediate critical defects, unify the custom Go-rendered UI with the bundled Paperless-ngx Angular v3.3.2 SPA, and bring all custom pages to **WCAG 2.2 AA** compliance.

---

## 1. Core Design Principles for `paperless-go`

1. **Zero Surprise Security UI:** Security-critical actions (vault lock, recovery key copy, VMEK rotation, permission checks) must always confirm real state explicitly — never fail silently or hide irreversible consequences.
2. **One Cohesive Visual Language:** Custom Go pages (`/login`, `/vault`, `/scan`, `/share`, `404`) must feel native to Paperless-ngx v3.3.2 — sharing `data-bs-theme`, color tokens, radius, and typography.
3. **Self-Hosted & Offline-First:** Never depend on external CDNs (like Google Fonts in ReDoc) or assume HTTPS-only browser APIs (`navigator.clipboard`) without local fallbacks.
4. **Accessible by Default:** Every custom page ships with semantic landmarks, verified light/dark WCAG 2.2 AA contrast, labeled inputs, live regions, and `prefers-reduced-motion`.
5. **Single Source of Truth:** Eliminate duplicated inline HTML/CSS/JS across Go handlers via embedded `html/template` layouts and shared static assets.

---

## 2. Phase 1 — Critical Bug & Accessibility Fixes (Quick Wins, 1–2 days)

| Priority | Action | Resolves | Effort |
|---|---|---|---|
| **P0** | Delete stray broken JS lines after `</script>` in `handler_scan.go:760-767`; add automated HTML sanity assertions in `ui_pages_test.go`. | `UX-001` | 15 min |
| **P0** | Replace unescaped `innerHTML` concatenations in `handler_scan.go:740-758` with DOM `.textContent`. | `UX-003` | 30 min |
| **P0** | Fix dark-mode Bootstrap v5.3.8 integration: sync `data-bs-theme` with `prefers-color-scheme` and set `--bs-secondary-color`, `--bs-body-color`, `--bs-border-color`. | `UX-002` | 2 hrs |
| **P0** | Fix contrast tokens: light warning `#854d0e`, dark primary text `#4ade80`, dark button hover `#196926`. | `UX-005`, `UX-006` | 1 hr |
| **P1** | Surface errors explicitly on Vault `refreshStatus()`, `lockNowBtn`, and add HTTP clipboard fallback + Download `.txt` on recovery key screen. | `UX-007`, `UX-015` | 2 hrs |
| **P1** | Remove fake fallback scanner from `/scan` and render a clear onboarding empty state. | `UX-020` | 1 hr |
| **P1** | Pass `is_superuser` from `/api/vault/status/`; hide/disable admin-only controls for standard users; standardize JSON errors with `writeJSONError`. | `UX-004` | 2 hrs |
| **P1** | Remove blocked Google Fonts `<link>` in ReDoc and add `lang="en"`. | `UX-009`, `UX-008` | 15 min |

---

## 3. Phase 2 — Design System Consolidation & WCAG 2.2 AA Polish (3–5 days)

| Priority | Action | Resolves | Effort |
|---|---|---|---|
| **P1** | Create `internal/api/templates/` (`//go:embed`) shared base layout + `/static/paperless-go.css` + `/static/paperless-go.js`. Remove dead `web/static/base.css`. | `UX-013` | 1–2 days |
| **P1** | Complete WCAG 2.2 AA markup fixes: `<h1>` on `/vault` & `/scan`, `<main>` on Share Expired & 404, `<label>` on scanner registration inputs, `aria-label` on close button, `aria-pressed` on password toggle, `role="status"` / `aria-live` on toasts/warnings/progress. | `UX-008` | 4 hrs |
| **P2** | Add global `@media (prefers-reduced-motion: reduce)` rule in shared stylesheet. | `UX-016` | 15 min |
| **P2** | Fix mobile reflow (`flex-wrap`, `min-width: 0`, `.doc-title` width cap) and enlarge icon button touch targets to ≥ 40×40px. | `UX-014` | 2 hrs |
| **P2** | Render branded HTML card for vault-protected share links (`423 Locked`). Replace `onclick="copyLink()"` with `addEventListener`. | `UX-018`, `UX-024` | 1 hr |
| **P2** | Replace browser `alert()` in `/scan` with inline alert banners, add loading spinners on async actions (Test & Save Scanner, Rotate VMEK), and auto-update `.pdf` ↔ `.jpg` extension. | `UX-015`, `UX-025` | 2 hrs |
| **P2** | Fix unauthenticated login footer links to `/scan` and `/vault` (clarify or move behind auth). | `UX-019` | 30 min |
| **P3** | Prune unused legacy Django static directories in `web/static/` and unify branding copy. | `UX-021`, `UX-022`, `UX-023` | 1 hr |

---

## 4. Phase 3 — Localization & Angular SPA Integration (1–3 weeks)

| Priority | Action | Resolves | Effort |
|---|---|---|---|
| **P2** | Upgrade root `Accept-Language` matcher (`router.go:549-552`) to support all 37 bundled locales. | `UX-012` | 2 hrs |
| **P2** | Add Go `embed.FS` i18n message catalog for custom Go pages (initial pass: `en-US`, `pt-PT`, `pt-BR`) and bind `<html lang="{{.Lang}}">`. | `UX-011` | 1–2 days |
| **P3** | **Major Architectural Improvement:** Decide on SPA integration strategy for `/vault`, `/scan`, and `423 Locked` handling: | `UX-010`, `UX-017` | 1–2 weeks |
| | *Option A (Low-maintenance):* Inject a tiny, theme-matched floating/topbar quick-nav bar script only on `index.html` serve (no Angular fork needed) providing links to Vault & Scanner. | | |
| | *Option B (Best UX):* Maintain a minimal patchset over upstream Paperless-ngx `src-ui` adding native sidebar items and a `423 Locked` HTTP interceptor modal that unlocks the vault inline. | | |

---

## 5. Verification Checklist After Remediation

- Run automated HTML tests verifying zero stray text outside `<script>`/`<style>`, valid heading order, balanced tags, and presence of `data-bs-theme` + `lang`.
- Manually test all 6 custom pages in **both OS Light Mode and OS Dark Mode** at `375px` mobile and `1440px` desktop widths.
- Test `/vault` recovery key copy and `/share/{slug}` copy on plain `http://` (LAN IP) to confirm clipboard fallback works.
- Test `/scan` with zero registered scanners to confirm onboarding empty state renders (no fake scanner).
- Verify browser DevTools Console shows **0 CSP violations** on `/api/schema/redoc/`.
