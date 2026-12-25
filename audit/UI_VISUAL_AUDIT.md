# UI Visual Audit — `paperless-go`

**Scope:** Visual design consistency, typography, color palette, spacing, elevation, dark/light theme parity, and mobile responsiveness across all **custom Go-rendered HTML/CSS pages** and their alignment with the **bundled Paperless-ngx Angular v3.3.2 SPA**.

> [!NOTE]
> This is a **source-level static visual audit** (no live browser screenshots were captured). All values are verified directly from CSS/HTML in the repository.

---

## 1. Visual System Inventory Across Pages

| Visual Property | Bundled Angular SPA (`en-US/index.html`) | Login (`handler_auth.go`) | Vault (`handler_vault.go`) | Scanner (`handler_scan.go`) | Share Landing (`handler_share_links.go`) | Share Expired (`handler_share_links.go`) | 404 (`router.go`) |
|---|---|---|---|---|---|---|---|
| **Bootstrap Theme Attr** | `data-bs-theme="auto"` | **Missing** | **Missing** | **Missing** | **Missing** | **Missing** | **Missing** |
| **Light App BG** | `#f4f6f5` (`--pngx-bg-darker`) | `#f4f6f8` | `#f4f6f8` | `#f4f6f8` | `#f4f6f8` | `#f4f6f8` | `#f4f6f8` |
| **Light Card BG** | `#ffffff` (`--pngx-bg-alt`) | `#ffffff` | `#ffffff` | `#ffffff` | `#ffffff` (nav) | `#fff` | `#ffffff` |
| **Dark App BG** | `#121315` (`--pngx-bg-darker`) | `#121315` | `#121315` | `#121315` | `#121315` | `#121315` | `#121315` |
| **Dark Card BG** | `#242529` (`--pngx-bg-alt`) | `#242529` | `#242529` | `#242529` | `#242529` (nav) | `#242529` | `#242529` |
| **Primary Brand (Light)** | `hsl(128, 57%, 21%)` (`#17541f`) | `#17541f` | `#17541f` | `#17541f` | `#17541f` | N/A | `#17541f` |
| **Primary Brand (Dark)** | `hsl(128, 57%, 31%)` (`#227c2e`) | `#1f7a2d` | `#1f7a2d` | `#1f7a2d` | `#1f7a2d` | N/A | `#1f7a2d` |
| **Card Border Radius** | `0.425rem` (`~6.8px`) | `12px` | `14px` | `12px` | `8px` (PDF) | `12px` | `12px` |
| **Card Padding** | Bootstrap default | `2.25rem` | `2.25rem` | `2rem` | `1rem` (content) | `2.5rem` | `2.75rem 2rem` |
| **Card Shadow** | Subtle BS5 shadow | `0 10px 25px -5px ...` | `0 4px 20px rgba(0,0,0,0.06)` | `0 4px 15px rgba(0,0,0,0.06)` | None on nav | `0 10px 25px rgba(0,0,0,0.1)` | `0 10px 25px rgba(0,0,0,0.08)` |
| **Header / Nav Bar** | Full Angular sidebar + topbar | None (centered card) | `.nav-header` (`0.85rem 1.5rem`) | `.nav-header` (`0.85rem 1.5rem`) | `.share-nav` (`0.75rem 1.25rem`) | None | None |
| **Max Container Width** | Full-bleed responsive | `400px` | `680px` | `680px` | `100%` | `440px` | `440px` |

---

## 2. Color Palette & Dark/Light Theme Consistency

### 2.1 Critical Theme Mismatch (`UX-002`)
Every custom Go page loads Bootstrap v5.3.8 (`web/static/bootstrap.min.css`), then overrides only a handful of custom variables inside `@media (prefers-color-scheme: dark)`. Because **`data-bs-theme="dark"` is never applied**, Bootstrap's built-in utility classes remain locked in **light mode**:
- `.text-muted` uses `rgba(33, 37, 41, 0.75)` → **1.01:1** on `#242529` card (invisible in dark mode!).
- `.btn-close` renders black SVG (`filter: none`) → **1.37:1** on `#242529` (`handler_scan.go:442`).
- `.alert-info` renders pale cyan `#cff4fc` box inside dark cards (`handler_auth.go:374`, `handler_vault.go:509`).
- `.alert-danger` renders pale pink `#f8d7da` box inside dark cards (`handler_auth.go:363`).
- `.border` / `.form-check-input` / `.progress` retain bright white/gray light-mode borders and tracks.
- `.card` (`#addScannerCard` in `handler_scan.go:439`) uses Bootstrap's `.card` white background (`#fff`) with inline `background:rgba(0,0,0,0.02)` — in dark mode it remains bright white or transparent dark mud!

### 2.2 Subtle Brand Color Drift
- Bundled Angular SPA uses `--pngx-bg-darker: #f4f6f5` (subtle green-tinted off-white) and `--bs-border-radius: 0.425rem`.
- Custom Go pages use `#f4f6f8` (cool blue-gray off-white) and `12px`/`14px` card radii.
- Dark-mode primary green differs slightly (`#227c2e` in SPA vs `#1f7a2d` in custom pages), and `base.css` (dead file) uses `#161618` / `#abb2bf`.

### 2.3 Warning & Accent Colors
- `#eab308` (Caps Lock warning) and `#ffc107` (`.text-warning` on Vault) look legible in dark mode (**7.98:1** / **9.39:1**), but **fail severely in light mode** (**1.92:1** / **1.63:1**).

---

## 3. Typography & Hierarchy

- **Font Stack:** `system-ui, -apple-system, "Segoe UI", Roboto, sans-serif` — clean, fast, zero network dependencies (matches Bootstrap 5 & bundled Angular SPA).
  - **Exception:** ReDoc (`handler_schema.go:219`) attempts to load Google Fonts (`Montserrat` + `Roboto`), which is **blocked by CSP** (`UX-009`).
- **Base Font Size:** Bundled Angular SPA explicitly sets `--pngx-body-font-size: 0.875rem` (14px) with `letter-spacing: -0.005em`. Custom Go pages inherit Bootstrap's default `1rem` (16px), causing a noticeable scale jump when navigating between `/` and `/vault` or `/scan`.
- **Heading Scale & Semantics:**
  - Login uses `<h1>` (`1.6rem`, bold) for brand name — visually strong, though semantically brand text shouldn't be the only heading without form context.
  - Vault & Scanner skip `<h1>` and jump directly to `<h2>` (`class="h4"`), pairing with a `<span>` wordmark in `.nav-header`.
  - Recovery Key box uses `font-family: monospace; font-size: 1.1rem; letter-spacing: 1.5px;` — good scannability, though dark-mode green text (`#1f7a2d`) reduces contrast (`UX-006`).
- **Visual Artifact Bug (`UX-001`):** Raw JavaScript text literally appears below the card on `/scan` (`handler_scan.go:760-767`), breaking visual polish completely.

---

## 4. Spacing, Layout & Elevation

- **Good:** Generous card padding (`2rem`–`2.25rem`), centered single-column reading width (`400px` login, `680px` vault/scanner), clean visual grouping with `mb-3`/`mb-4`.
- **Inconsistent:**
  - Card radii drift: `12px` (Login, Scan, 404, Share Expired) vs `14px` (Vault) vs `8px` (buttons/inputs/PDF frame) vs `0.425rem` (Angular SPA).
  - Button padding differs: Login `0.75rem 1rem` (`font-weight: 600`), Vault/Scan `py-2` (`0.5rem`), Share/404 Bootstrap default `btn-sm` / `px-4`.
  - Vault `.recovery-box` and Scanner `#addScannerCard` use `rgba(0,0,0,0.04)` / `rgba(0,0,0,0.02)` with `border: 1px dashed var(--border-color)` — note `.border-dashed` used in `handler_scan.go:439` is **NOT a real Bootstrap 5 utility class**! It silently renders with no dashed border.
  - Toast positioning drifts: Vault `.toast-notice` sits `bottom: 24px; right: 24px; border-radius: 8px; padding: 12px 20px;`, while Share `#copyToast` sits `bottom: 20px; right: 20px; border-radius: 6px; padding: 8px 16px;`.

---

## 5. Mobile Responsiveness

- **Viewport Meta:** All 6 custom pages include `<meta name="viewport" content="width=device-width, initial-scale=1">`.
- **Login & 404 & Share Expired:** Centered flexbox with `padding: 20px` and `width: 100%; max-width: 400px–440px` — generally clean on narrow viewports. Note: `404` and `Share Expired` use `height: 100vh` with no outer horizontal padding, so cards can touch screen edges on 320px devices!
- **Share Landing (`handler_share_links.go:591`):**
  - `.doc-title` has fixed `max-width: 450px` → overflows horizontally on phones (`< 480px`).
  - Wrapped `.share-nav` + `.content-area` `height: 100%` reduces vertical PDF height on mobile landscape/portrait screens.
- **Vault (`handler_vault.go:404, 509`):**
  - `.nav-header` has no `flex-wrap: wrap` — brand logo, "Security Vault" badge, and "← Back to Dashboard" button crowd on 320px–360px widths.
  - `#autoLockTimerBox` puts two spans side-by-side without `flex-wrap: wrap` or `gap-2`.
- **Scanner (`handler_scan.go:400, 413`):**
  - Header row (`h2` + subtitle + `+ Register Scanner` button) uses `d-flex justify-content-between` with no `flex-wrap`, squeezing text on mobile.

---

## 6. Logo & Iconography Consistency

- Inline SVG document logo appears across Login (`40×40`), Vault (`28×28`), Scanner (`28×28`), and Share Landing (`28×28`) with slightly different detail (Login includes 3 document lines; Vault/Scan/Share omit them).
- Missing `aria-hidden="true"` on decorative SVGs across all pages.
- All UI icons are inline Bootstrap Icons paths (good: zero external font/icon dependencies), except Share Expired uses Unicode hourglass `&#8987;` (`handler_share_links.go:428`) and Login Caps Lock uses `&#9888;` (`handler_auth.go:438`).
