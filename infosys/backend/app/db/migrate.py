"""Idempotent PostgreSQL migration runner for Verdant M3."""

from __future__ import annotations

from pathlib import Path
from sqlalchemy import text
from sqlalchemy.engine import Engine

MIGRATIONS_DIR = Path(__file__).resolve().parent / "migrations"


def run_migrations(engine: Engine) -> list[str]:
    """Apply pending .sql migrations in order on PostgreSQL."""
    if engine.dialect.name != "postgresql":
        return []

    applied: list[str] = []
    with engine.begin() as conn:
        conn.execute(
            text(
                """
                CREATE TABLE IF NOT EXISTS m3_schema_migrations (
                    filename VARCHAR(120) PRIMARY KEY,
                    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
                )
                """
            )
        )
        existing = {
            row[0]
            for row in conn.execute(text("SELECT filename FROM m3_schema_migrations")).fetchall()
        }
        for sql_file in sorted(MIGRATIONS_DIR.glob("*.sql")):
            if sql_file.name in existing:
                continue
            sql = sql_file.read_text(encoding="utf-8")
            conn.execute(text(sql))
            conn.execute(
                text("INSERT INTO m3_schema_migrations (filename) VALUES (:fn)"),
                {"fn": sql_file.name},
            )
            applied.append(sql_file.name)
    return applied
