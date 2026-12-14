# Verdant — Design System Specification

**Aesthetic Direction:** Botanical / Earth / Precision Instrument — calm, sunlight-legible, editorial agricultural SaaS inspired by field notebooks and precision hydrology instruments.

---

## 1. Color Palette (Light & Dark Tokens)

All colors are defined as CSS custom properties in `app/globals.css` and mapped cleanly for Tailwind utilities.

### Light Theme (Oat-Paper Daylight — Default)
| Token | Value | Usage |
| --- | --- | --- |
| `--bg-page` | `#F7F5EE` | Primary canvas (warm oat-paper, reduces glare outdoors) |
| `--bg-card` | `#FFFEFA` | Elevated card & panel surface |
| `--bg-raised` | `#EFECE3` | Inset wells, secondary rows, skeleton surfaces |
| `--bg-deep` | `#EBE7DC` | Sidebar / chrome backdrop |
| `--text-primary` | `#1E2421` | Primary ink (high contrast >= 12:1 on `--bg-card`) |
| `--text-secondary` | `#4E5A53` | Supporting copy, metadata |
| `--text-muted` | `#6E7B73` | Captions, axis labels, timestamps |
| `--accent` | `#184E3B` | Deep laurel green — primary actions, active nav, brand |
| `--accent-hover` | `#123D2E` | Hover state for primary CTA |
| `--accent-soft` | `#E3EFE9` | Soft laurel tint — active nav pill, target band |
| `--border-hairline` | `rgba(30, 36, 33, 0.10)` | Card & table dividers |
| `--border-strong` | `rgba(30, 36, 33, 0.20)` | Input borders & interactive outlines |

### Dark Theme (Night Field Mode)
| Token | Value | Usage |
| --- | --- | --- |
| `--bg-page` | `#151816` | Deep slate-loam background |
| `--bg-card` | `#1C211E` | Card surface |
| `--bg-raised` | `#242B27` | Inset surface |
| `--text-primary` | `#EEF2EE` | Crisp off-white ink |
| `--text-secondary` | `#B2BDB6` | Secondary copy |
| `--text-muted` | `#849189` | Muted metadata |
| `--accent` | `#7CC49E` | Bright sage-laurel for dark-mode legibility |
| `--accent-soft` | `rgba(124, 196, 158, 0.16)` | Active pill tint |

### Semantic Status Tokens
| Status | Light Bg / Text | Dark Bg / Text | Meaning |
| --- | --- | --- | --- |
| Healthy / OK | `#E5F2EA` / `#145339` | `rgba(34,197,94,0.16)` / `#86EFAC` | Moisture in target band, delivered |
| Warning / Attention | `#FEF3DC` / `#8A5300` | `rgba(245,158,11,0.16)` / `#FCD34D` | Stale reading, moderate stress, retrying |
| Critical / Danger | `#FCE8E6` / `#9E2118` | `rgba(239,68,68,0.16)` / `#FCA5A5` | Dry/critical moisture, failed delivery |
| Info / Rain / Water | `#E4F0FA` / `#15548A` | `rgba(59,130,246,0.16)` / `#93C5FD` | Rainfall, excess moisture, irrigation active |

---

## 2. Typography

- **Display / Editorial Serif**: `Source Serif 4` (`--font-serif`, `.font-editorial`) — used for page `h1` titles and brand wordmark.
- **UI Sans**: `Manrope` (`--font-sans`) — clean geometric-humanist sans for body, forms, buttons, and multilingual readability (with system Devanagari/Kannada/Tamil fallbacks).
- **Numeric / Telemetry Mono**: `JetBrains Mono` (`--font-mono`, `.mono`) — tabular numbers (`tabular-nums`) for percentages, liters, mm, pH, timestamps, and coordinates.

### Type Scale
| Role | Size / Line Height | Weight | Class |
| --- | --- | --- | --- |
| Page Title (`h1`) | `26px–30px` / `1.15` | `600` | `font-editorial tracking-[-0.02em]` |
| Section Title (`h2`) | `17px–18px` / `1.3` | `600` | `font-semibold` |
| Card Title (`h3`) | `15px` / `1.35` | `600` | `font-semibold` |
| Body | `14px` / `1.55` | `400–500` | `text-[14px]` |
| Caption / Meta | `12px–12.5px` / `1.4` | `500` | `text-[12.5px]` |
| KPI Value | `24px–28px` / `1.1` | `600` | `mono tabular-nums` |

---

## 3. Spacing, Radii, Elevation & Breakpoints

- **Base Grid**: `4px` unit (`4, 8, 12, 16, 20, 24, 32`).
- **Container Max Width**: `1240px` (`max-w-[1240px] mx-auto`).
- **Radii**: Cards `16px` (`rounded-2xl`), nested wells `12px` (`rounded-xl`), inputs & buttons `10px` (`rounded-lg`), pills `9999px`.
- **Touch Targets**: All interactive buttons, inputs, tabs, and nav links enforce `min-h-[44px]` on mobile for gloved/field usability.
- **Breakpoints**: Mobile-first `320px+` (single-column safe), `sm: 640px`, `md: 768px`, `lg: 1024px` (persistent desktop sidebar).

---

## 4. Accessibility & Multilingual Support

- **Contrast**: Minimum 4.5:1 for body text and 3:1 for large headings/UI icons in both Light and Dark modes.
- **Focus Ring**: Visible `2px solid var(--accent)` with `2px` offset on keyboard focus (`:focus-visible`).
- **Languages**: Shared `lib/i18n.ts` supporting `en` (English), `hi` (हिन्दी), and `kn` (ಕನ್ನಡ), persisted via user profile (`preferred_language`) and `localStorage` (`verdant_lang`) for instant switching without page reload.
