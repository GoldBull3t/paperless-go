# UX Audit Report — `paperless-go`

**Audit Date:** 2026-12-25  
**Target:** Commit `f6cd0a8`  
**Scope:** Custom Go HTML portals (`/accounts/login/`, `/vault`, `/scan`, `/share/{slug}`, `404`) + integration with the bundled compiled Angular Paperless-ngx UI (`web/static/frontend/<37 locales>/`).

> [!NOTE]
> Live visual screenshots via browser/Playwright were not executed in this workspace; findings below are strictly objective, code-verified UX and accessibility defects.

## 1. Key Findings

| ID | Screen / Component | Severity | Type | Problem & Impact | Recommendation | Complexity |
| :--- | :--- | :---: | :--- | :--- | :--- | :---: |
| `UX-NEW-01` | `/accounts/login/`, `/vault`, `/scan`, `/share/{slug}`, `404` | **MEDIUM** | Objective | Hardcoded `<html lang="en">` and English-only copy while the main Angular app ships **37 locales** (including `pt-PT`, `pt-BR`). Non-English users hit an abrupt language switch on login, vault, scanner, and share links. | Move portals to Go `html/template` with `embed.FS` and localize using `django_language` cookie / `Accept-Language`. | Medium |
| `UX-NEW-02` | PDF edit actions (`Rotate`, `EditPDF`, `RemovePassword`) | **MEDIUM** | Objective | Backend returns HTTP 200 `{"result": "OK"}` even on failure (`BUG-NEW-06`), causing misleading success feedback in the UI when a wrong password or corrupt PDF occurs. | Return proper 4xx/5xx error messages so Angular displays real failure toasts. | Low |
| `UX-NEW-03` | `/share/{slug}` (`handler_share_links.go:538`) | **LOW** | Objective | "Copy Link" calls `navigator.clipboard.writeText(...)` with no `.catch()` handler; fails silently over plain HTTP or when clipboard permission is denied. | Add fallback textarea copy or display an error toast. | Low |
| `UX-NEW-04` | `/vault` (`handler_vault.go:400`) | **LOW** | Objective | Uses `min-height: 100vh;` instead of `100dvh` (mobile Safari dynamic address bar can clip bottom controls). | Switch to `min-height: 100dvh;`. | Low |
| `UX-NEW-05` | Custom portals | **LOW** | Suggestion | No explicit theme sync with Angular's user-chosen light/dark toggle (uses `prefers-color-scheme` only). | Read Paperless theme preference from cookie/localStorage where available. | Low |
| `UX-NEW-06` | `/vault` | **LOW** | Suggestion | Vault recovery kit flow is strong (checkbox + downloadable `.txt`), but key rotation could also show an explicit progress state for large archives. | Add disabled button + progress indicator during VMEK rotation. | Low |
