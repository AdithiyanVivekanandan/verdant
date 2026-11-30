# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Primary: smallholder farmers in India working 1–5 acre plots. They use a
mid-range Android phone, usually on mobile data and sometimes with no
connectivity at all, and they are often standing in or beside the field while
using the product. Technical literacy is low; several users read Hindi or
Kannada more comfortably than English. A family member or advisor may operate
the app on the farmer's behalf, but the farmer is the account holder and the
decision-maker.

## Product Purpose

Verdant helps a farmer understand what is happening in their field and decide
when and how much to irrigate. It collects soil-moisture readings, weather, and
field records, then turns them into a per-field irrigation recommendation the
farmer can accept, edit, skip, or complete. Success means the farmer irrigates
with more confidence and less wasted water, and can see afterwards what they
actually applied.

## Positioning

Explainable irrigation scheduling. Verdant states the recommendation — when to
start, how much water, for how long — and shows the reasoning behind it in
farmer-readable terms: soil water balance, crop stage and water use, expected
rainfall, and the confidence and gaps in the underlying data. A neighboring
farm app can show a moisture number or an opaque "water now" score; it cannot
truthfully claim to explain the arithmetic behind its advice.

## Operating Context

- Work happens in and around the field, on a phone, often one-handed.
- Connectivity is unreliable; offline use and recovery are normal conditions,
  not error states.
- Irrigation is constrained by real-world limits: the farmer's available hours,
  a daily volume cap, the water source, and the application method and rate.
- Sensor readings are currently entered manually. No IoT or MQTT feed exists.
- Weather is live only when an OpenWeatherMap key is configured; otherwise the
  app runs in clearly labeled demo weather mode.
- Fields carry agronomic context the recommendation depends on: crop, soil
  type, growth stage, sowing date, area, and location.
- Language: English, Hindi, and Kannada are shipped; Tamil fonts are prepared
  but Tamil is not a supported language yet.

## Capabilities and Constraints

Confirmed and built: field registration and management, sensor registration and
manual moisture readings, weather current and forecast, threshold-based alerts,
explainable irrigation predictions, daily schedule generation with accept /
edit / complete / skip, measured irrigation events, water-usage analytics
(litres, depth, litres per acre, trends), and a transparent ML layer with a
baseline predictor and an optional trained model.

Constraints:

- Supabase is the identity provider; every field-scoped endpoint enforces
  ownership.
- The prediction layer must remain transparent: the shipped baseline works
  without a trained model, and any model must report its metrics, limitations,
  and data requirements.
- Missing inputs are recorded as missing, never zero-filled.
- A field may have at most one schedule per day.
- Sarvam AI (translation and voice) is architected for but not integrated in
  v1; no voice or auto-translation behavior may be claimed.
- PWA icons are SVG placeholders, not production assets.

## Brand Commitments

Working name: Verdant. Voice is plain, calm, and direct — a knowledgeable
neighbor, not a corporate agronomy service. Established design direction is
Botanical / Earth / Instrument: calm, professional, trustworthy, minimal,
agriculture-specific, and explicitly not generic AI-SaaS. Avoid gradients,
glassmorphism, decorative illustrations, oversized hero sections, fake AI
badges, and decorative charts. Existing brand tokens and the dark theme are
recorded in `docs/design-system.md`.

## Evidence on Hand

Demo and synthetic data only. The seeded demo farmer, generated sensor
readings, and sample schedules are placeholders for demonstration and testing.

Future work must not fabricate real farmers, named customers, testimonials,
pilot results, measured water savings, yield outcomes, press coverage, or
production deployment claims. Model metrics that are reported must come from
the recorded dataset and be labeled with their limitations.

## Product Principles

1. **Explain the advice, never just assert it.** Every recommendation carries
   its reasoning, confidence, and the inputs it lacked.
2. **Design for the field, not the office.** Phone-first, one-handed, readable
   in sunlight, usable when the network is gone.
3. **Never invent data.** Missing readings, demo weather, and untrained models
   are stated plainly rather than smoothed over.
4. **Water is the unit of truth.** Advice resolves to litres, depth, and
   duration the farmer can act on and later verify against what they applied.
5. **The farmer decides.** Recommendations are proposals with accept, edit,
   skip, and complete — never commands the system executes on its own.

## Accessibility & Inclusion

Users include low-literacy and non-English-first readers, so text must stay
plain, short, and translatable, and meaning must not depend on English alone.
Touch targets and type sizes must suit mid-range Android phones used outdoors.
Contrast must hold up in bright field light. No product-specific formal
accessibility standard (for example WCAG level) has been confirmed.
