from __future__ import annotations

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    APP_NAME: str = "Verdant"
    APP_ENV: str = "development"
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
    OLLAMA_BASE_URL: str = "http://127.0.0.1:11434"
    ML_SERVICE_URL: str = "http://127.0.0.1:8005"
    ML_SERVICE_TOKEN: str = "demo-token"

    CORS_ORIGINS: str = "http://localhost:3000,http://127.0.0.1:3000,http://localhost:5173"

    # Web Push (VAPID)
    VAPID_PUBLIC_KEY: str = ""
    VAPID_PRIVATE_KEY: str = ""
    VAPID_SUBJECT: str = "mailto:alerts@verdant.local"

    # Twilio SMS
    TWILIO_ACCOUNT_SID: str = ""
    TWILIO_AUTH_TOKEN: str = ""
    TWILIO_FROM_NUMBER: str = ""
    TWILIO_MESSAGING_SERVICE_SID: str = ""
    TWILIO_STATUS_CALLBACK_URL: str = ""
    TWILIO_DLT_ENTITY_ID: str = ""
    TWILIO_DLT_TEMPLATE_ID: str = ""

    # SendGrid Email
    SENDGRID_API_KEY: str = ""
    SENDGRID_FROM_EMAIL: str = ""
    SENDGRID_FROM_NAME: str = "Verdant Alerts"
    SENDGRID_EVENT_WEBHOOK_SECRET: str = ""

    # App & Notification Worker
    APP_BASE_URL: str = "http://localhost:3000"
    NOTIFICATION_WORKER_ENABLED: bool = True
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


settings = Settings()
