"""Authenticated callers use these helpers for Sarvam's short-form REST APIs."""

from base64 import b64decode, binascii

import httpx

from app.core.config import settings

LANGUAGE_CODES = {"en": "en-IN", "hi": "hi-IN", "kn": "kn-IN"}


class SpeechProviderError(Exception):
    def __init__(self, status: int, detail: str):
        self.status = status
        super().__init__(detail)


async def _post(path: str, **kwargs) -> dict:
    if not settings.SARVAM_API_KEY:
        raise SpeechProviderError(503, "Sarvam speech is not configured")
    try:
        async with httpx.AsyncClient(base_url="https://api.sarvam.ai", timeout=12) as client:
            response = await client.post(path, headers={"api-subscription-key": settings.SARVAM_API_KEY}, **kwargs)
        response.raise_for_status()
        data = response.json()
        if isinstance(data, dict):
            return data
    except httpx.TimeoutException as error:
        raise SpeechProviderError(504, "Sarvam timed out") from error
    except httpx.HTTPStatusError as error:
        if error.response.status_code == 429:
            raise SpeechProviderError(429, "Sarvam is busy. Try again shortly") from error
        if error.response.status_code in {401, 403}:
            raise SpeechProviderError(503, "Sarvam credentials are unavailable") from error
        raise SpeechProviderError(502, "Sarvam could not process this request") from error
    except (httpx.RequestError, ValueError) as error:
        raise SpeechProviderError(502, "Sarvam is unavailable") from error
    raise SpeechProviderError(502, "Sarvam returned an invalid response")


async def transcribe(audio: bytes, content_type: str, lang: str) -> str:
    data = await _post(
        "/speech-to-text",
        data={"model": "saaras:v4", "mode": "transcribe", "language_code": LANGUAGE_CODES[lang]},
        files={"file": (f"recording.{content_type.split('/', 1)[-1]}", audio, content_type)},
    )
    transcript = data.get("transcript")
    if not isinstance(transcript, str) or not transcript.strip():
        raise SpeechProviderError(422, "No speech was recognized")
    return transcript.strip()


async def translate(text: str, lang: str) -> str:
    data = await _post("/translate", json={
        "model": "sarvam-translate:v1",
        "input": text,
        "source_language_code": "en-IN",
        "target_language_code": LANGUAGE_CODES[lang],
    })
    translated = data.get("translated_text")
    if not isinstance(translated, str) or not translated.strip():
        raise SpeechProviderError(502, "Sarvam returned an empty translation")
    return translated


async def synthesize(text: str, lang: str) -> str:
    data = await _post("/text-to-speech", json={
        "model": "bulbul:v3", "speaker": "shubh",
        "text": text, "language_code": LANGUAGE_CODES[lang],
    })
    try:
        audio = data["audios"][0]
        wav = b64decode(audio, validate=True)
        if wav[:4] == b"RIFF" and wav[8:12] == b"WAVE":
            return audio
    except (KeyError, IndexError, TypeError, ValueError, binascii.Error):
        pass
    raise SpeechProviderError(502, "Sarvam returned invalid audio")
