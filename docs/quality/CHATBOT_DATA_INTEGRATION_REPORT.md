# Copilot data integration

`POST /api/v1/copilot/chat` in `infosys/backend/app/api/v1/endpoints/brief_decision_copilot.py` accepts an optional field ID. Omitting it scopes retrieval to all owned fields. A field or conversation outside the authenticated profile receives 404. Conversation messages persist in `conversations` and `messages`.

`services/farm_evidence.py` reads field status and timestamps, active crop cycles, measured pH and moisture, stored forecasts, irrigation use, alerts, approved prediction rows, and crop estimate inputs. `services/copilot_tools.py` gives the configured Sarvam model four allowlisted read-only tool views. Call arguments are empty because field IDs and periods are resolved on the server. One conversation cannot ask the tool to switch owners or select an unauthorized field. An unavailable provider yields a deterministic evidence summary with missing values disclosed. English is the fallback language.

The configured model default is `sarvam-105b`. The legacy model was deprecated. The implementation uses the provider's Chat Completions API with function tools. [Sarvam Chat Completions documentation](https://docs.sarvam.ai/api/token-factory/chat-completions)

## Financial calculations

Crop estimates use an owned active crop cycle and its field area. Inputs include expected harvest date, marketable kilograms per acre, configured selling price in INR per kilogram, total production costs, and an entered source. All numeric inputs are finite and nonnegative.

- Expected marketable kilograms equal marketable kg per acre multiplied by field acres.
- Estimated revenue equals expected marketable kilograms multiplied by the configured INR price.
- Estimated profit after entered production costs equals estimated revenue less those costs.
- Farm sums disclose how many scoped fields contributed. Missing yield, price, costs, or conflicting active cycles prevent an affected estimate.
- Irrigation totals use measured event volumes from the current UTC calendar month. Events with unknown volumes are counted separately.

The field page writes these inputs via `PUT /api/v1/fields/{field_id}/crop-cycles/{cycle_id}/estimate`. No historical revenue, accounting, or market-price feed is configured. Gross margin and actual net profit require historical sales and cost classifications. No calibrated yield model or statistical interval is available for the configured crop estimates.

## Verification

| Check | Status and result |
| --- | --- |
| Field and whole-farm evidence | VERIFIED in PostgreSQL and through the Next.js API proxy |
| Dynamic revenue and cost inputs | VERIFIED. Regression changes selling price and verifies the total. Compose fixture generated 4,500 INR in revenue and 2,700 INR after entered costs |
| Weather, reading freshness, water amounts, crop stage, and alerts | VERIFIED as structured evidence across 44 scenario prompts |
| Tool authorization and provider conversation | VERIFIED with a simulated Sarvam response. A scope-changing tool argument and unknown tool are rejected |
| External reasoning, multilingual output, and relevance | BLOCKED. The running stack has no Sarvam API key. Prompt scenarios verify backend evidence and fallback only |
| Historical revenue and estimate uncertainty | MISSING historical accounting, calibrated yield model, and uncertainty intervals |
