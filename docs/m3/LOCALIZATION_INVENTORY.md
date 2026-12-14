# Remaining farmer-interface localization inventory

Run `node infosys/frontend/checks/i18n-audit.cjs` from the repository root to regenerate this static inventory. The script lists candidate UI strings from JSX, common props, and literal feedback, including technical units, native language names, and brand names.

Dynamic copy needs a separate review. This includes FastAPI errors, crop and growth-stage display labels, ECharts series and tooltips, alert categories and provider statuses, generated agronomic advice, server-rendered exports, and speech fallback messages. Field names and machine identifiers are stored as entered. The locale parity test verifies declared keys in English, Hindi, and Kannada.

## `app/alerts/page.tsx`

- 21 — Alert Centre
- 22 — Active field alerts, ML forecasts, and delivery history
- 28 — No alerts match your filters.
- 32 — सक्रिय खेत अलर्ट, ML पूर्वानुमान और डिलीवरी स्थिति
- 42 — ಸಕ್ರಿಯ ಹೊಲದ ಎಚ್ಚರಿಕೆಗಳು ಮತ್ತು ML ಮುನ್ಸೂಚನೆ
- 169 — English

## `app/api/v1/[...path]/route.ts`

- 71 — The server took too long to respond. Try refreshing.
- 71 — Could not reach the Verdant API. Try again.

## `app/auth/register/page.tsx`

- 58 — Ravi Kumar
- 62 — you@farm.org
- 74 — +91 98765 43210 or 9876543210
- 85 — English
- 86 — हिन्दी (Hindi)
- 87 — ಕನ್ನಡ (Kannada)
- 88 — தமிழ் (Tamil)

## `app/fields/[id]/page.tsx`

- 422 — min
- 427 — m loss)
- 471 — pH

## `app/layout.tsx`

- 28 — Verdant — Farming Intelligence
- 29 — Explainable irrigation scheduling, soil pH, crop growth stage, and AI agronomy for smallholder farmers

## `app/login/page.tsx`

- 81 — English
- 105 — you@farm.org or 9876543210

## `app/page.tsx`

- 411 — pH

## `app/settings/page.tsx`

- 241 — English

## `components/CropCycleCard.tsx`

- 28 — cycle.harvest
- 29 — cycle.yield
- 30 — cycle.price
- 31 — cycle.costs
- 32 — cycle.source

## `components/VerdantLogo.tsx`

- 84 — Verdant
- 92 — Farming Intelligence
