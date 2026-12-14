from __future__ import annotations

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    APP_NAME: str = "Verdant"
    APP_ENV: str = "development"
    ENABLE_DEMO_LOGIN: bool = False
    PORT: int = 8004

    # Primary relational DB: Supabase PostgreSQL
    DATABASE_URL: str = "postgresql+psycopg2://postgres:postgres@localhost:5432/postgres"
    # Dedicated time-series store: TimescaleDB in Docker
    TIMESCALE_URL: str = ""

    SUPABASE_URL: str = ""
    SUPABASE_ANON_KEY: str = ""
    SUPABASE_SERVICE_ROLE_KEY: str = ""
    SUPABASE_JWT_SECRET: str = ""

    OPENWEATHERMAP_API_KEY: str = ""
    OPENWEATHERMAP_BASE_URL: str = "https://api.openweathermap.org/data/2.5"
    TOMORROWIO_API_KEY: str = ""
    TOMORROWIO_BASE_URL: str = "https://api.tomorrow.io/v4"

    SARVAM_API_KEY: str = ""
    GEMINI_API_KEY: str = ""
    GEMINI_CHAT_MODEL: str = "gemini-3.1-flash-lite"
    OPENROUTER_API_KEY: str = ""
    ML_SERVICE_URL: str = "http://127.0.0.1:8005"
    ML_SERVICE_TOKEN: str = "demo-token"

    CORS_ORIGINS: str = "http://localhost:3000,http://127.0.0.1:3000,http://localhost:5173"

    # Web Push (VAPID)
    VAPID_PUBLIC_KEY: str = ""
    VAPID_PRIVATE_KEY: str = ""
    VAPID_SUBJECT: str = "mailto:alerts@verdant.local"

    # Telegram Bot
    TELEGRAM_BOT_TOKEN: str = ""
    TELEGRAM_BOT_USERNAME: str = ""
    TELEGRAM_WEBHOOK_SECRET: str = ""
    TELEGRAM_WEBHOOK_URL: str = ""
    TELEGRAM_POLLING_ENABLED: bool = False

    # Twilio SMS
    TWILIO_ACCOUNT_SID: str = ""
    TWILIO_API_KEY_SID: str = ""
    TWILIO_API_KEY_SECRET: str = ""
    TWILIO_AUTH_TOKEN: str = ""  # Callback signatures only
    TWILIO_SMS_TEST_MODE: bool = True
    TWILIO_SMS_TEST_MAX_SENDS: int = 2
    TWILIO_SMS_ALLOWED_RECIPIENT: str = ""
    TWILIO_FROM_NUMBER: str = ""
    TWILIO_MESSAGING_SERVICE_SID: str = ""
    TWILIO_STATUS_CALLBACK_URL: str = ""
    TWILIO_DLT_ENTITY_ID: str = ""
    TWILIO_DLT_TEMPLATE_ID: str = ""

    # SendGrid Email
    SENDGRID_API_KEY: str = ""
    SENDGRID_FROM_EMAIL: str = ""
    SENDGRID_FROM_NAME: str = "Verdant Alerts"
    SENDGRID_TEMPLATE_ID: str = ""
    SENDGRID_WEBHOOK_VERIFICATION_KEY: str = ""
    SENDGRID_EVENT_WEBHOOK_SECRET: str = ""

    # Email Provider Failover & Resend
    EMAIL_PRIMARY_PROVIDER: str = "resend"
    EMAIL_FALLBACK_PROVIDER: str = "sendgrid"
    EMAIL_FAILOVER_ENABLED: bool = False
    RESEND_API_KEY: str = ""
    RESEND_FROM_EMAIL: str = ""
    RESEND_FROM_NAME: str = "Verdant Alerts"
    RESEND_WEBHOOK_SECRET: str = ""

    # ML Alert Safety Gates
    ML_APPROVED_MODELS: str = "GradientBoosting,VerdantIrrigationEnsemble,FAO56WaterBalance"
    ML_APPROVED_MODEL_VERSIONS: str = "1.0.0,2.0.0,2.1.0"

    # App & Notification Worker
    APP_BASE_URL: str = "http://localhost:3000"
    NOTIFICATION_WORKER_ENABLED: bool = True
    NOTIFICATION_CHANNELS: str = "email,push,sms,telegram"
    NOTIFICATION_MAX_ATTEMPTS: int = 5
    NOTIFICATION_RETRY_BASE_SECONDS: int = 15
    NOTIFICATION_RETRY_MAX_SECONDS: int = 900

    class Config:
        env_file = ".env"
        env_file_encoding = "utf-8"
        extra = "ignore"

    @property
    def cors_origin_list(self) -> list[str]:
        if not self.CORS_ORIGINS or self.CORS_ORIGINS.strip() == "*":
            return ["*"]
        return [o.strip() for o in self.CORS_ORIGINS.split(",") if o.strip()]

    @property
    def notification_channels(self) -> set[str]:
        return {channel.strip().lower() for channel in self.NOTIFICATION_CHANNELS.split(",") if channel.strip()}

    @property
    def sendgrid_webhook_key(self) -> str:
        return (self.SENDGRID_WEBHOOK_VERIFICATION_KEY or self.SENDGRID_EVENT_WEBHOOK_SECRET or "").strip()

    @property
    def approved_ml_models(self) -> set[str]:
        return {m.strip() for m in self.ML_APPROVED_MODELS.split(",") if m.strip()}

    @property
    def approved_ml_versions(self) -> set[str]:
        return {v.strip() for v in self.ML_APPROVED_MODEL_VERSIONS.split(",") if v.strip()}


settings = Settings()
