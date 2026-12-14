import os
from pathlib import Path

from dotenv import load_dotenv
from sarvamai import SarvamAI
from sarvamai.core.api_error import ApiError

load_dotenv(Path(__file__).resolve().parents[1] / ".env")
try:
    client = SarvamAI(api_subscription_key=os.environ["SARVAM_API_KEY"], timeout=30)
    response = client.chat.completions_v2(
        model="sarvam-105b",
        messages=[{"role": "user", "content": "What is the capital of India? Reply with only the city name."}],
        max_tokens=256,
        reasoning_effort=None,
        request_options={"max_retries": 0},
    )
except ApiError as error:
    raise SystemExit(f"Sarvam API call failed (HTTP {error.status_code}).") from None
reply = response.choices[0].message.content
if not reply or not reply.strip():
    raise SystemExit("Sarvam returned an empty reply.")
print(reply.strip())
