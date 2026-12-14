from __future__ import annotations

from datetime import datetime, timezone
from uuid import uuid4

import pytest
from fastapi.testclient import TestClient
from sqlalchemy import create_engine
from sqlalchemy.orm import sessionmaker
from sqlalchemy.pool import StaticPool

from app.core.config import settings
from app.core.database import Base, get_db
from app.main import app


@pytest.fixture(scope="module")
def client():
    engine = create_engine("sqlite:///:memory:", connect_args={"check_same_thread": False}, poolclass=StaticPool)
    Base.metadata.create_all(engine)
    TestingSession = sessionmaker(bind=engine, autoflush=False, autocommit=False)
    db = TestingSession()

    def _override_db():
        yield db

    app.dependency_overrides[get_db] = _override_db
    with pytest.MonkeyPatch.context() as config:
        config.setattr(settings, "ENABLE_DEMO_LOGIN", True)
        config.setattr(settings, "SARVAM_API_KEY", "")
        with TestClient(app) as c:
            yield c
    app.dependency_overrides.clear()
    db.close()
    engine.dispose()


def test_1to1_full_workflow(client: TestClient):
    headers = {"Authorization": "Bearer demo-token"}

    assert client.get("/health").status_code == 200
    me = client.get("/api/v1/auth/me", headers=headers)
    assert me.status_code == 200
    assert me.json()["email"] == "demo@verdant.local"

    # Create field
    f_res = client.post(
        "/api/v1/fields/",
        headers=headers,
        json={
            "field_name": "North Tomato Field",
            "location": "Mandya",
            "area_acres": 2.0,
            "crop_type": "Tomato",
            "soil_type": "Clay Loam",
            "growth_stage": "Vegetative",
        },
    )
    assert f_res.status_code == 201
    field_id = f_res.json()["id"]

    # Record reading
    r_res = client.post(
        "/api/v1/sensors/ingest",
        headers=headers,
        json={"field_id": field_id, "moisture_percentage": 24.0},
    )
    assert r_res.status_code == 201

    # Dashboard, brief, decision, guidance, irrigation, ML, copilot
    assert client.get("/api/v1/dashboard/summary", headers=headers).status_code == 200
    assert client.get("/api/v1/dashboard/fields", headers=headers).status_code == 200
    assert client.get("/api/v1/dashboard/alerts", headers=headers).status_code == 200
    assert client.get("/api/v1/decision/farm", headers=headers).status_code == 200
    assert client.get("/api/v1/brief/today?lang=en", headers=headers).status_code == 200
    assert client.get(f"/api/v1/guidance/{field_id}", headers=headers).status_code == 200
    assert client.get("/api/v1/irrigation/schedule/today", headers=headers).status_code == 200
    assert client.get("/api/v1/analytics/water-usage", headers=headers).status_code == 200
    assert client.get("/api/v1/ml/models/status", headers=headers).status_code == 200

    pred = client.get(f"/api/v1/irrigation/predictions/{field_id}", headers=headers)
    assert pred.status_code == 200
    assert pred.json()["status"] == "unavailable"
    assert pred.json()["predicted_moisture"] is None

    chat = client.post(
        "/api/v1/copilot/chat",
        headers=headers,
        json={"message": "What needs water?", "language": "kn"},
    )
    assert chat.status_code == 200
    assert chat.json()["language"] == "kn"
