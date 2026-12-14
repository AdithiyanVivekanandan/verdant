"""Lightweight SQLite + JSON Model Lifecycle Registry (MLflow-compatible metadata schema)."""
from __future__ import annotations

import json
import sqlite3
import uuid
from datetime import datetime, timezone
from pathlib import Path
from typing import Any


REGISTRY_DIR = Path(__file__).resolve().parent / "registry"


class ModelRegistry:
    def __init__(self, registry_dir: Path | None = None) -> None:
        self.dir = registry_dir or REGISTRY_DIR
        self.dir.mkdir(parents=True, exist_ok=True)
        self.db_path = self.dir / "registry.db"
        self.json_path = self.dir / "registry.json"
        self._init_db()

    def _init_db(self) -> None:
        # Cold Compose images ship the JSON registry because the local database is gitignored.
        with sqlite3.connect(self.db_path) as conn:
            conn.execute("""
                CREATE TABLE IF NOT EXISTS model_runs (
                    run_id TEXT PRIMARY KEY,
                    model_name TEXT NOT NULL,
                    model_family TEXT NOT NULL,
                    version TEXT NOT NULL,
                    stage TEXT NOT NULL DEFAULT 'staging',
                    dataset_hash TEXT NOT NULL,
                    feature_schema_version TEXT NOT NULL,
                    metrics_json TEXT NOT NULL,
                    params_json TEXT NOT NULL,
                    artifact_path TEXT NOT NULL,
                    created_at TEXT NOT NULL
                )
            """)
            conn.commit()

    def log_run(
        self,
        model_name: str,
        model_family: str,
        version: str,
        dataset_hash: str,
        feature_schema_version: str,
        metrics: dict[str, Any],
        params: dict[str, Any],
        artifact_path: str,
        stage: str = "staging",
    ) -> str:
        run_id = str(uuid.uuid4())[:12]
        now = datetime.now(timezone.utc).isoformat()
        with sqlite3.connect(self.db_path) as conn:
            if stage == "production":
                conn.execute(
                    "UPDATE model_runs SET stage = 'archived' WHERE model_name = ? AND stage = 'production'",
                    (model_name,),
                )
            conn.execute(
                """
                INSERT INTO model_runs (
                    run_id, model_name, model_family, version, stage,
                    dataset_hash, feature_schema_version, metrics_json, params_json, artifact_path, created_at
                ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
                """,
                (
                    run_id,
                    model_name,
                    model_family,
                    version,
                    stage,
                    dataset_hash,
                    feature_schema_version,
                    json.dumps(metrics),
                    json.dumps(params),
                    artifact_path,
                    now,
                ),
            )
            conn.commit()
        self.export_snapshot()
        return run_id

    def promote(self, run_id: str, target_stage: str = "production") -> None:
        with sqlite3.connect(self.db_path) as conn:
            row = conn.execute("SELECT model_name FROM model_runs WHERE run_id = ?", (run_id,)).fetchone()
            if not row:
                raise KeyError(f"Unknown run_id {run_id}")
            if target_stage == "production":
                conn.execute("UPDATE model_runs SET stage = 'archived' WHERE model_name = ? AND stage = 'production'", (row[0],))
            conn.execute("UPDATE model_runs SET stage = ? WHERE run_id = ?", (target_stage, run_id))
            conn.commit()
        self.export_snapshot()

    def list_runs(self) -> list[dict[str, Any]]:
        with sqlite3.connect(self.db_path) as conn:
            conn.row_factory = sqlite3.Row
            rows = conn.execute("SELECT * FROM model_runs ORDER BY created_at DESC").fetchall()
        out = []
        for r in rows:
            d = dict(r)
            d["metrics"] = json.loads(d.pop("metrics_json"))
            d["params"] = json.loads(d.pop("params_json"))
            out.append(d)
        if not out and self.json_path.is_file():
            return json.loads(self.json_path.read_text())["models"]
        return out

    def export_snapshot(self) -> None:
        self.json_path.write_text(json.dumps({"models": self.list_runs()}, indent=2))
