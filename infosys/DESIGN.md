---
name: Verdant
description: A calm field instrument — warm paper, laurel green, and plain reasoning for smallholder irrigation
colors:
  laurel: "#386B55"
  laurel-deep: "#294F40"
  laurel-wash: "#E5EEE9"
  laurel-lifted: "#8BBDA3"
  weathered-slate: "#647F9B"
  weathered-slate-deep: "#4C657E"
  weathered-slate-wash: "#E8EEF3"
  oat-paper: "#F5F5F2"
  white-surface: "#FFFFFF"
  hairline: "#E6E7E2"
  ink: "#252B29"
  ink-soft: "#707873"
  healthy-green: "#43866A"
  healthy-wash: "#E3F0E8"
  caution-ochre: "#A66F24"
  caution-wash: "#F6EBDD"
  critical-clay: "#C65B4E"
  critical-wash: "#F7E7E4"
  info-slate: "#5485B4"
  info-wash: "#E5EFF7"
  night-canvas: "#171B19"
  night-surface: "#222825"
  night-hairline: "#3A423D"
  night-ink: "#E7ECE9"
  night-ink-soft: "#AAB4AF"
typography:
  display:
    fontFamily: "Source Serif 4, Georgia, 'Times New Roman', serif"
    fontSize: "1.5rem"
    fontWeight: 700
    lineHeight: 1.3
    letterSpacing: "-0.02em"
  headline:
    fontFamily: "Manrope, Inter, system-ui, sans-serif"
    fontSize: "1.125rem"
    fontWeight: 650
    lineHeight: 1.4
  title:
    fontFamily: "Manrope, Inter, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 650
    lineHeight: 1.4
  body:
    fontFamily: "Manrope, Inter, system-ui, sans-serif"
    fontSize: "0.9375rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Manrope, Inter, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 600
    lineHeight: 1.45
  readout:
    fontFamily: "Manrope, Inter, system-ui, sans-serif"
    fontSize: "1.5rem"
    fontWeight: 700
    lineHeight: 1.1
    fontFeature: "tnum"
rounded:
  xs: "6px"
  sm: "8px"
  md: "10px"
  lg: "14px"
  sheet: "18px"
  pill: "9999px"
spacing:
  xxs: "4px"
  xs: "8px"
  sm: "12px"
  md: "16px"
  lg: "24px"
  xl: "32px"
  xxl: "48px"
components:
  button-primary:
    backgroundColor: "{colors.laurel}"
    textColor: "#FFFFFF"
    rounded: "{rounded.md}"
    padding: "0 16px"
    height: "44px"
    typography: "{typography.label}"
  button-primary-hover:
    backgroundColor: "{colors.laurel-deep}"
  button-outline:
    backgroundColor: "transparent"
    textColor: "{colors.laurel}"
    rounded: "{rounded.md}"
    height: "44px"
  button-ghost:
    backgroundColor: "transparent"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    height: "44px"
  button-destructive:
    backgroundColor: "{colors.critical-clay}"
    textColor: "#FFFFFF"
    rounded: "{rounded.md}"
    height: "44px"
  input:
    backgroundColor: "{colors.white-surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.md}"
    height: "46px"
    padding: "0 14px"
  card:
    backgroundColor: "{colors.white-surface}"
    textColor: "{colors.ink}"
    rounded: "{rounded.lg}"
    padding: "20px"
  card-interactive-hover:
    backgroundColor: "{colors.white-surface}"
    rounded: "{rounded.lg}"
  status-chip:
    backgroundColor: "{colors.healthy-wash}"
    textColor: "{colors.healthy-green}"
    rounded: "{rounded.sm}"
    padding: "0 10px"
    height: "24px"
    typography: "{typography.label}"
  nav-item:
    backgroundColor: "transparent"
    textColor: "{colors.ink-soft}"
    rounded: "{rounded.sm}"
    padding: "8px 12px"
    height: "44px"
  nav-item-active:
    backgroundColor: "{colors.laurel-wash}"
    textColor: "{colors.laurel-deep}"
---

# Design System: Verdant

## Overview

**Creative North Star: "The Farm Almanac"**

Verdant reads like a well-kept almanac: warm paper rather than clinical white, a
single laurel green that marks what matters, and reasoning written out in plain
sentences beside the measurement. The surface is quiet so the advice can be
loud. Nothing glows, nothing floats, nothing decorates.

The system is dense but not crowded. It carries real agronomic data — moisture
percentages, target bands, litres, dates, confidence levels — and earns that
density by keeping one type family for interface text, tabular figures for every
number a farmer acts on, and generous 44px targets so a phone works one-handed
in sunlight. Depth is structural: hairline borders define surfaces, and lift is
reserved for the moment something is touched.

The confirmed anti-reference is the generic AI-SaaS dashboard — gradient hero
cards, glass panels, glowing badges, purple accents, oversized vanity metrics.
Verdant must never drift there. It also rejects decorative charts, fake AI
badges, and ornamental illustration.

**Key Characteristics:**
- Warm oat-paper canvas with pure white reserved for raised surfaces
- One laurel green accent, used sparingly, for action and live state
- Hairline borders; flat at rest, lift only on interaction
- Plain-language reasoning set beside every recommendation
- Tabular figures and ≥44px targets, sized for a phone in the field
- Dual light and dark themes, each deliberately designed

## Colors

A restrained botanical palette: warm paper, one green, one weathered blue-grey,
and four status colors that carry meaning rather than decoration.

### Primary
- **Laurel** (#386B55): Primary actions, the active navigation state, the brand
  mark tile, focus rings, and the live/accepted status. In dark mode it lifts to
  **Laurel Lifted** (#8BBDA3) so it stays legible on night surfaces.
- **Laurel Deep** (#294F40): Hover and pressed state for laurel actions, and the
  text color of an active navigation item.
- **Laurel Wash** (#E5EEE9): The selected-navigation fill and other low-emphasis
  brand tints.

### Secondary
- **Weathered Slate** (#647F9B): The account avatar, secondary buttons, and
  informational emphasis that must not read as a primary action.
- **Weathered Slate Deep** (#4C657E) and **Weathered Slate Wash** (#E8EEF3):
  Hover and tint companions for the same role.

### Neutral
- **Oat Paper** (#F5F5F2): Page canvas, the sticky top bar, and the app shell.
- **White Surface** (#FFFFFF): Cards, inputs, and the sidebar — anything that
  sits above the canvas.
- **Hairline** (#E6E7E2): Every 1px border and divider; the system's main
  structural device.
- **Ink** (#252B29): Headings, field values, and primary body text.
- **Ink Soft** (#707873): Helper text, timestamps, units, and inactive
  navigation.
- **Night Canvas** (#171B19), **Night Surface** (#222825), **Night Hairline**
  (#3A423D), **Night Ink** (#E7ECE9), **Night Ink Soft** (#AAB4AF): The dark
  theme, designed independently rather than inverted from light.

### Status
- **Healthy Green** (#43866A) on **Healthy Wash** (#E3F0E8): adequate moisture,
  completed work, high confidence.
- **Caution Ochre** (#A66F24) on **Caution Wash** (#F6EBDD): needs review, low
  moisture, delayed readings, medium confidence.
- **Critical Clay** (#C65B4E) on **Critical Wash** (#F7E7E4): critical
  depletion, failed readings, destructive actions.
- **Info Slate** (#5485B4) on **Info Wash** (#E5EFF7): neutral notices and
  stale-but-not-alarming context.

### Named Rules

**The One Green Rule.** Laurel appears on at most one action and one live state
per view. Its scarcity is what makes it read as "this is the thing to do."

**The Paper Rule.** The canvas is oat paper, never pure white. White is reserved
for surfaces that sit above the page. If a screen is mostly white, the hierarchy
has collapsed.

## Typography

**Display Font:** Source Serif 4 (with Georgia, serif fallback)
**Body Font:** Manrope (with Inter, system-ui fallback)
**Readout Font:** Manrope, tabular figures

**Character:** A single humanist sans carries every interface role, so the
screen never competes with itself; a transitional serif is used for page titles
to give the product the calm, printed authority of an almanac. Hierarchy comes
from weight and size, not from many families.

Two implementation notes that future work must not misread:

- The approved direction is **serif headings over sans body**, and it ships:
  `frontend/app/layout.tsx` loads Source Serif 4 as `--font-display` and Manrope
  as `--font-sans`; `frontend/app/globals.css` sets the serif on `h1`. Georgia
  remains the honest fallback if the font fails to load — do not fake a serif
  with letter-spacing or weight.
- Serif is reserved for `h1`. Section headings, card titles, and sheet titles
  stay sans: serif below 1.25rem is harder to read on a phone in sunlight.
- `docs/design-system.md` is the shipped token reference. This file is
  normative; if the two disagree, this file and the MUI theme win.

### Hierarchy
- **Display** (700, 1.5rem/1.3, −0.02em, serif): `h1` page titles in
  `PageHeader` and the auth screens.
- **Headline** (650, 1.125rem/1.4): Card titles and section headers.
- **Title** (650, 1rem/1.4): Sub-sections, list-item titles, sheet headings.
- **Body** (400, 0.9375rem/1.5): Explanations, field values, table cells. Cap
  prose at roughly 70 characters; the reasoning blocks read long if unbounded.
- **Label** (600, 0.875rem/1.45): Buttons, navigation, chips, form labels.
  Sentence case, never uppercase except the collapsed-sidebar language code.
- **Readout** (700, 1.5rem/1.1, tabular): The moisture percentage and any other
  number the farmer acts on.

### Named Rules

**The Readout Rule.** A measurement a farmer acts on is set at 1.5rem or larger
with tabular figures and a unit beside it. Never shrink a number to fit a layout;
reflow the layout.

**The No-Uppercase Rule.** Labels are sentence case. Uppercase is reserved for
the two-letter language code shown when the sidebar is collapsed.

## Layout

A two-pane app shell. A permanent sidebar (248px expanded, 76px collapsed) sits
left of a content column that holds a 64px sticky top bar, an optional offline
banner, and the page container. The sidebar auto-collapses below 1280px and is
hidden below 768px, where a fixed 64px bottom navigation bar with a "More"
bottom sheet takes over. Content is capped at 1440px and centered, with
horizontal padding stepping 16 → 24 → 32px.

Vertical rhythm is 8px-based with a 4px half-step: 4, 8, 12, 16, 24, 32, 48. Page
headers use a 32px bottom margin; cards stack at 16–24px. Pages carry 36px of top
padding on desktop and a 96px bottom pad on mobile so the fixed navigation never
covers the last row. Breakpoints: 0, 600, 768, 1280, 1536.

Density is deliberate: information-dense cards, generous hit areas. The two are
not in conflict because padding lives inside the card and targets live on the
control.

## Elevation & Depth

Hairlines carry structure; shadows only confirm that something can be touched.
Cards are flat at rest with a 1px hairline and a whisper shadow
(`0 1px 3px rgba(37,43,41,.045)` light, `0 1px 3px rgba(0,0,0,.18)` dark). On
hover an interactive card lifts 2px and deepens to the theme's level-3 shadow
while its border turns laurel. The bottom navigation uses one upward shadow
(`0 -3px 16px rgba(37,43,41,.06)`) to separate it from scrolling content.

There is no atmospheric depth: no glows, no gradients, no blurred layers.

### Shadow Vocabulary
- **Whisper** (`0 1px 3px rgba(37, 43, 41, 0.045)`): Resting cards in light mode.
- **Whisper Dark** (`0 1px 3px rgba(0, 0, 0, 0.18)`): Resting cards in dark mode.
- **Lift** (MUI `boxShadow: 3`): Interactive cards on hover only.
- **Bottom Bar** (`0 -3px 16px rgba(37, 43, 41, 0.06)`): The fixed mobile
  navigation.

### Named Rules

**The Flat-At-Rest Rule.** Surfaces are flat until touched. A card that lifts
must be a card that navigates or acts; a static card never moves.

**The No-Glow Rule.** No colored glows, gradient washes, or blurred halos.
Emphasis is a border, a weight, or a fill — never light.

## Shapes

Soft and approachable, but never pill-shaped except where a pill is the point.
Radii are 6px for small callouts and inset panels, 8px for chips and empty
states, 10px for buttons and inputs, 14px for cards, 18px on the top corners of
the mobile sheet, and full round only for icon buttons and the avatar.

Borders are always 1px hairline. Dashed hairlines mean "empty" — the empty state
and nothing else. Form language is a soft rectangle: no clipping, no notches, no
overlapping shapes. The one organic mark is the leaf glyph in the brand tile and
the top bar, drawn as a 2px-stroke outline at 20px.

### Named Rules

**The Thumb Rule.** Every interactive target is at least 44×44px, including
icon-only buttons and navigation rows. If a design needs a smaller control, the
target grows invisibly around it.

## Components

### Buttons
- **Shape:** Soft rectangle, 10px radius, 44px minimum height, 16px inline
  padding. No elevation at any state.
- **Primary:** Laurel fill, white label, 600 weight, sentence case.
- **Hover / Focus:** Darken to laurel deep on hover; a 3px translucent laurel
  outline at 2px offset on `:focus-visible`. The outline is the system-wide focus
  treatment, not a per-component choice.
- **Outline:** Transparent fill, laurel text and border; for the secondary
  action beside a primary.
- **Ghost:** Transparent with ink text; used for icon-only top-bar controls
  (theme toggle) and inline actions. Icon-only ghost buttons are fully round.
- **Destructive:** Critical clay fill, white label. Reserved for irreversible
  actions such as deleting a field.
- **Status variants:** `caution`, `healthy`, and `info` map to the matching
  status palette and are used for domain actions, not generic UI.
- **Disabled / Loading:** Reduce opacity; loading keeps the label space so the
  layout does not jump.

### Chips
- **Style:** 8px radius, 24px height, 600 weight, 10px horizontal padding,
  sentence case.
- **Default:** Outlined hairline on `action.hover`, ink text.
- **Status:** Filled wash background with the matching dark text and 1px border
  in the status color, preceded by a 7px status dot. Status chips are the only
  filled chips.
- **State:** Chips are labels, not filters. Do not add a selected state to a chip
  that reports a condition.

### Cards / Containers
- **Corner Style:** 14px radius.
- **Background:** White surface on oat canvas; night surface on night canvas.
- **Shadow Strategy:** Whisper at rest; Lift only when interactive (see
  Elevation).
- **Border:** 1px hairline, always.
- **Internal Padding:** 20px header, 20px content, 20px footer; 16px on the
  compact field card.
- **Header pattern:** Title at headline weight, optional description in ink soft,
  optional single action aligned right.

### Inputs / Fields
- **Style:** Outlined MUI text field, 10px radius, 46px minimum height, white
  fill, hairline border, medium density.
- **Focus:** Laurel border plus the system focus ring; the label floats and stays
  at label size.
- **Error / Disabled:** Error uses critical clay for border and helper text;
  disabled reduces opacity and keeps the value readable.
- **Numerics:** Moisture and volume inputs use `inputMode="decimal"` and show
  units in the helper line, never inside the value.

### Navigation
- **Desktop sidebar:** White surface, 1px right hairline, 248px wide or 76px
  collapsed. Items are 44px rows with a 20px Lucide outline icon and 14px label.
  Inactive is ink soft at 500 weight; active is laurel deep at 650 on a laurel
  wash fill. The brand tile is a 36px laurel square with the leaf glyph.
- **Top bar:** 64px, sticky, oat paper, bottom hairline. Page title at 14px/600
  with an optional 12px breadcrumb beneath. Right side: language select, round
  ghost theme toggle, and an account pill with a 24px slate avatar.
- **Mobile:** Fixed bottom bar with four destinations plus "More", 20px icons and
  12px labels, respecting the safe-area inset. "More" opens a bottom sheet with
  an 18px top radius listing the remaining destinations, the language select, and
  sign out.
- **Active state is one color shift, never an underline or a second indicator.**

### Signature Components

**Guidance panel.** The product's core artifact: a status icon, a headline
sentence, a confidence chip, a "Why" callout on a tinted inset with a 6px radius,
a "What to do" list, and the measured evidence below. The callout is the only
place a wash background is used behind prose. It must stay readable at 14px and
never collapse into a single opaque score.

**Field card.** A compact card carrying name, crop and area, location and growth
stage, a status chip, the moisture readout with its unit, the target band, sensor
identifier, and last-updated age. It lifts 2px and turns its border laurel on
hover, and the whole card is one link.

**Status badge.** A 7px dot plus a translated label in a wash-filled chip. The
dot is the color carrier; the text is always the localized word, never a color
name.

**Empty state.** Dashed hairline, 8px radius, centered icon, 500-weight title, a
14px explanation, and one action. Used wherever data is absent — which, for this
product, is a normal state, not an error.

## Do's and Don'ts

### Do:
- **Do** keep the canvas at oat paper and reserve white for surfaces above it.
- **Do** use laurel for exactly one primary action and one live state per view.
- **Do** set every actionable number at 1.5rem or larger in tabular figures with
  its unit adjacent.
- **Do** keep all interactive targets at 44×44px or larger.
- **Do** express status as a dot plus a localized word plus a wash fill, never as
  color alone.
- **Do** write the reasoning next to the recommendation, in a plain sentence at
  14px or larger.
- **Do** treat missing data as a designed state — dashed empty state, explicit
  "no reading", labeled demo weather.
- **Do** mirror every choice into the dark theme rather than inverting it.
- **Do** run translated strings through the real layout in Hindi and Kannada;
  text expansion is expected, not an exception.

### Don't:
- **Don't** introduce gradients, glass panels, glows, or blurred halos.
- **Don't** add a second accent color, purple included, or a "brand gradient."
- **Don't** use decorative charts, sparkline decoration, or charts without a
  labeled axis and unit.
- **Don't** add fake AI badges, confidence sparkles, or "smart" labels that do
  not correspond to a real model output.
- **Don't** shrink type below 0.75rem, and never below 0.875rem for anything a
  user must act on.
- **Don't** uppercase labels or use letter-spacing as a substitute for a serif
  or for hierarchy.
- **Don't** lift a card that does not act, or animate anything beyond a 160–180ms
  color, border, or 2px transform shift.
- **Don't** put units inside input values, or round a measurement so far that the
  farmer cannot act on it.
- **Don't** invent agronomic figures, testimonials, or savings claims to fill a
  layout; label demo data as demo data.
- **Don't** carry values forward from `docs/design-system.md`; it is stale. This
  file and `frontend/components/layout/mui-provider.tsx` are the source of truth.
