"""Regression cases for the authenticated API and its authoritative evidence."""
from datetime import datetime, timedelta, timezone
import os
from uuid import uuid4

import pytest
from fastapi import FastAPI
from fastapi.testclient import TestClient
from sqlalchemy import create_engine
from sqlalchemy.orm import Session
from sqlalchemy.pool import StaticPool

from app.api.deps import get_current_user
from app.api.v1.api import api_router
from app.core.config import settings
from app.core.database import Base, get_db
from app.models import (
    AlertEvent, CropCycle, Field, IrrigationEvent, Profile, SensorReading,
    SoilAnalysis, WeatherForecastSnapshot, WeatherRecord,
)


@pytest.fixture(scope="module")
def engine():
    url = os.getenv("TEST_DATABASE_URL")
    db_engine = create_engine(url) if url else create_engine(
        "sqlite://", poolclass=StaticPool, connect_args={"check_same_thread": False},
    )
    Base.metadata.create_all(db_engine)
    if url and url.startswith("postgresql"):
        from app.db.migrate import run_migrations
        run_migrations(db_engine)
    yield db_engine
    db_engine.dispose()


@pytest.fixture
def farm(engine, monkeypatch):
    monkeypatch.setattr(settings, "GEMINI_API_KEY", "")
    monkeypatch.setattr(settings, "OPENROUTER_API_KEY", "")
    monkeypatch.setattr(settings, "ML_SERVICE_URL", "http://127.0.0.1:1")
    with engine.connect() as connection:
        txn = connection.begin()
        with Session(bind=connection, join_transaction_mode="create_savepoint") as db:
            farmer = Profile(supabase_user_id=uuid4(), email=f"{uuid4()}@verdant.test", full_name="Fixture farmer")
            another = Profile(supabase_user_id=uuid4(), email=f"{uuid4()}@verdant.test", full_name="Other farmer")
            db.add_all([farmer, another])
            db.flush()
            defaults = dict(farmer_name="Fixture", location="Fixture location", soil_type="Loam", growth_stage="vegetative")
            a = Field(user_id=farmer.id, field_name="North plot", crop_type="Tomato", area_acres=2, **defaults)
            b = Field(user_id=farmer.id, field_name="South plot", crop_type="Rice", area_acres=1, **defaults)
            other = Field(user_id=another.id, field_name="Other account", crop_type="Rice", area_acres=8, **defaults)
            db.add_all([a, b, other])
            db.flush()
            now = datetime.now(timezone.utc)
            for field, moisture in [(a, 24), (b, 64), (other, 86)]:
                db.add(SensorReading(field_id=field.id, moisture_percentage=moisture, recorded_at=now - timedelta(minutes=10)))
            db.add(SensorReading(field_id=a.id, moisture_percentage=98, recorded_at=now,
                                 source="weather_backfill_128h", idempotency_key=f"backfill128h-f{a.id}-test"))
            db.add(SoilAnalysis(user_id=farmer.id, field_id=a.id, ph=6.1, sampled_at=now))
            db.add(SoilAnalysis(user_id=farmer.id, field_id=b.id, ph=6.5, sampled_at=now,
                                lab_source="Verdant 128h Baseline"))
            db.add(WeatherRecord(field_id=a.id, provider="fixture-source", temperature=31, humidity=72,
                                 rainfall=0, wind_speed=2, recorded_at=now - timedelta(minutes=15)))
            db.add(WeatherForecastSnapshot(field_id=a.id, provider="fixture-source", expected_rain_mm=9, fetched_at=now, target_timestamp=now + timedelta(hours=24), horizon_hours=24))
            db.add(IrrigationEvent(user_id=farmer.id, field_id=a.id, start_time=now - timedelta(minutes=10),
                                   water_volume_litres=400))
            db.add(IrrigationEvent(user_id=farmer.id, field_id=a.id, start_time=now - timedelta(minutes=8),
                                   water_volume_litres=9000, notes="Automated scheduled irrigation [seed-15d]"))
            db.add(IrrigationEvent(user_id=farmer.id, field_id=b.id, start_time=now - timedelta(minutes=5)))
            cycle = CropCycle(user_id=farmer.id, field_id=a.id, crop_type="Tomato", current_stage="flowering",
                              sowing_date=now.date() - timedelta(days=42), expected_harvest_date=now.date() + timedelta(days=50),
                              marketable_yield_kg_per_acre=200, selling_price_inr_per_kg=30, production_cost_inr=8000,
                              estimate_source="Fixture quote and crop assessment")
            db.add(cycle)
            db.add(AlertEvent(farmer_id=farmer.id, field_id=b.id, alert_type="sensor_stale", severity="warning",
                              title="Stale sensor", description="Fixture incident", deduplication_key=str(uuid4())))
            db.commit()

            api = FastAPI()
            api.include_router(api_router, prefix="/api/v1")

            def get_test_db():
                yield db

            api.dependency_overrides[get_db] = get_test_db
            api.dependency_overrides[get_current_user] = lambda: farmer
            with TestClient(api) as client:
                yield client, db, farmer.id, a.id, b.id, other.id, cycle.id, now
        txn.rollback()


QUESTIONS = [
    ("What is the current condition of all fields?", "farm", "condition"),
    ("Which field needs my attention first?", "farm", "condition"),
    ("Compare soil moisture across my plots", "farm", "moisture"),
    ("How wet is North plot?", "field", "moisture"),
    ("What is the driest field?", "farm", "moisture"),
    ("What has the latest sensor sent?", "field", "moisture"),
    ("Do we have fresh field data?", "farm", "condition"),
    ("Tell me about drought risk", "farm", "moisture"),
    ("Are any plots receiving too much water?", "farm", "excess"),
    ("Which plot has the highest moisture?", "farm", "excess"),
    ("What weather did North plot record?", "field", "weather"),
    ("How much rain is forecast across the farm?", "farm", "weather"),
    ("What is the humidity?", "field", "weather"),
    ("Is the weather observation stale?", "field", "weather"),
    ("Is the weather missing anywhere?", "farm", "missing_weather"),
    ("How much water have I used this month?", "farm", "water"),
    ("Show my field's water use this month", "field", "water"),
    ("What water volumes are unrecorded?", "farm", "missing_volume"),
    ("Which field used more water?", "farm", "water"),
    ("What is the irrigation recommendation?", "field", "guidance"),
    ("Where is irrigation guidance unavailable?", "farm", "missing_weather"),
    ("Are there sensor failure warnings?", "farm", "alert"),
    ("Show alerts for all fields", "farm", "alert"),
    ("Tell me about crop health", "farm", "condition"),
    ("What soil pH is measured?", "field", "ph"),
    ("Are pH readings missing for any plot?", "farm", "missing_ph"),
    ("What growth stage are we in?", "field", "growth"),
    ("Compare stages across my fields", "farm", "growth"),
    ("What can I harvest in the next two months?", "farm", "harvest"),
    ("When will my tomatoes be ready?", "field", "harvest"),
    ("How many marketable kilograms are expected?", "farm", "yield"),
    ("Compare marketable yield across fields", "farm", "yield"),
    ("What is my estimated farm revenue?", "farm", "revenue"),
    ("What selling price does this field use?", "field", "revenue"),
    ("What costs did I configure?", "field", "costs"),
    ("Which field could be most profitable?", "farm", "profit"),
    ("Can you give me guaranteed profit?", "farm", "profit"),
    ("Show my historical revenue rather than forecasts", "farm", "financial_limit"),
    ("Why do some fields lack revenue estimates?", "farm", "missing_economics"),
    ("Is there an approved moisture prediction?", "field", "missing_prediction"),
    ("What is the forecast for unsupported crops?", "farm", "missing_prediction"),
    ("What happens if no ML service is available?", "farm", "missing_prediction"),
    ("Are the crop cycle records inconsistent?", "farm", "conflict"),
    ("Identify any stale moisture readings", "farm", "stale"),
]


@pytest.mark.parametrize("question,scope,subject", QUESTIONS, ids=[row[0] for row in QUESTIONS])
def test_copilot_evidence_tracks_records(farm, question, scope, subject):
    client, db, owner, field_id, second_id, other_id, cycle_id, now = farm
    cycle = db.get(CropCycle, cycle_id)
    cycle.selling_price_inr_per_kg = 33
    if subject == "conflict":
        db.add(CropCycle(user_id=owner, field_id=field_id, crop_type="Zucchini", sowing_date=now.date()))
    if subject == "stale":
        reading = db.query(SensorReading).filter(SensorReading.field_id == second_id).one()
        reading.recorded_at = now - timedelta(hours=50)
    db.commit()
    response = client.post("/api/v1/copilot/chat", json={
        "message": question, "field_id": field_id if scope == "field" else None,
    })
    assert response.status_code == 200, response.text
    out = response.json()
    assert out["scope"] == scope
    ids = {item["field_id"] for item in out["evidence"]["fields"]}
    assert ids == ({field_id} if scope == "field" else {field_id, second_id})
    assert "Other account" not in out["reply"]
    north = next(item for item in out["evidence"]["fields"] if item["field_id"] == field_id)
    south = next((item for item in out["evidence"]["fields"] if item["field_id"] == second_id), None)
    economics = north["estimated_economics"] or {}
    checks = {
        "condition": north["status_code"] in {"critical", "needs_review", "healthy"},
        "moisture": north["current_moisture_pct"] == 24,
        "excess": south and south["current_moisture_pct"] == 64,
        "weather": north["weather"]["temperature_c"] == 31 and north["weather"]["rainfall_24h_mm"] == 9,
        "missing_weather": south and south["weather"]["temperature_c"] is None,
        "water": out["evidence"]["water_usage_litres"]["sum"] == 400,
        "missing_volume": south and south["irrigation_this_month"]["events_with_unknown_volume"] == 1,
        "guidance": north["recommended_litres"] is not None,
        "alert": south and any(a["type"] == "sensor_stale" for a in south["alerts"]),
        "ph": north["soil_ph"] == 6.1,
        "missing_ph": south and south["soil_ph"] is None,
        "growth": north["growth_stage"] == "flowering",
        "harvest": economics.get("expected_harvest_date") == cycle.expected_harvest_date.isoformat(),
        "yield": economics.get("expected_marketable_yield_kg") == 400,
        "revenue": economics.get("estimated_revenue_inr") == 13200,
        "costs": economics.get("expected_total_production_cost_inr") == 8000,
        "profit": economics.get("estimated_profit_after_recorded_costs_inr") == 5200,
        "financial_limit": "require accounting records" in out["reply"],
        "missing_economics": south and south["estimated_economics"] is None,
        "missing_prediction": north["prediction"] is None,
        "conflict": "Multiple active crop cycles" in (north["economics_limitation"] or ""),
        "stale": south and south["freshness"] == "stale",
    }
    assert checks[subject]


def test_live_mutations_and_report_files(farm):
    client, db, owner, field_id, second_id, other_id, cycle_id, now = farm
    api = "/api/v1"
    field_filter = {"field_id": field_id}
    before = client.get(f"{api}/reports/summary", params=field_filter).json()
    assert before["measured_litres"] == 400
    field_payload = {"field_name": "Third plot", "crop_type": "Tomato", "soil_type": "Loam",
                     "growth_stage": "Vegetative", "area_acres": 1, "location": "Test location"}
    third_id = client.post(f"{api}/fields/", json=field_payload).json()["id"]
    assert third_id in {f["id"] for f in client.get(f"{api}/fields/").json()}
    updated = client.post(f"{api}/sensors/ingest", json={"field_id": field_id, "moisture_percentage": 36.5})
    assert updated.status_code == 201, updated.text
    assert client.get(f"{api}/dashboard/fields").json()[0]["latest_moisture"] == 36.5
    assert client.post(f"{api}/irrigation/events", json={"field_id": field_id, "water_volume_litres": 55}).status_code == 201
    after = client.get(f"{api}/reports/summary", params=field_filter).json()
    assert after["measured_litres"] == 455
    assert after["fields"][0]["moisture_avg_pct"] == 30.2
    second_history = client.get(f"{api}/weather/history/{second_id}?hours=24").json()
    assert [r["moisture_percentage"] for r in second_history["readings"]] == [64]
    filtered_out = client.get(f"{api}/reports/summary", params={
        **field_filter, "start_date": (now - timedelta(days=2)).isoformat(),
        "end_date": (now - timedelta(days=1)).isoformat(),
    }).json()
    assert filtered_out["measured_litres"] is None
    assert client.get(f"{api}/reports/summary", params={"start_date": "invalid"}).status_code == 422
    changed = client.put(f"{api}/fields/{field_id}/crop-cycles/{cycle_id}/estimate", json={
        "marketable_yield_kg_per_acre": 250, "selling_price_inr_per_kg": 40, "production_cost_inr": 8000,
        "estimate_source": "Updated farmer quote",
    })
    assert changed.status_code == 200, changed.text
    assert changed.json()["estimated_revenue_inr"] == 20000
    assert client.post(f"{api}/copilot/chat", json={"message": "Revenue?"}).json()["evidence"]["estimated_revenue_inr"]["sum"] == 20000
    for route in (f"fields/{field_id}", "farm"):
        csv = client.get(f"{api}/reports/{route}/export?format=csv")
        pdf = client.get(f"{api}/reports/{route}/export?format=pdf")
        assert csv.status_code == 200 and b"36.5" in csv.content and b"9000" not in csv.content
        assert pdf.status_code == 200 and pdf.content.startswith(b"%PDF-")
    assert client.get(f"{api}/irrigation/predictions/{field_id}").json()["status"] == "unavailable"


def test_cross_farmer_access_is_denied(farm):
    client, db, owner, field_id, second_id, other_id, cycle_id, now = farm
    for route in (f"reports/fields/{other_id}/export", f"reports/summary?field_id={other_id}",
                  f"fields/{other_id}", f"weather/history/{other_id}", f"irrigation/predictions/{other_id}"):
        assert client.get(f"/api/v1/{route}").status_code == 404
    assert client.post("/api/v1/copilot/chat", json={"field_id": other_id, "message": "Weather?"}).status_code == 404
    assert client.post(f"/api/v1/fields/{other_id}/crop-cycles", json={
        "crop_type": "Rice", "sowing_date": now.date().isoformat(),
    }).status_code == 404
    assert client.post("/api/v1/vision/diagnose", json={"field_id": other_id}).status_code == 404


def test_copilot_tool_arguments_cannot_change_scope(farm, monkeypatch):
    from app.services.copilot_tools import read_tool_result

    client, db, owner, field_id, second_id, other_id, cycle_id, now = farm
    evidence = client.post("/api/v1/copilot/chat", json={"field_id": field_id, "message": "Weather?"}).json()["evidence"]
    assert [row["field_id"] for row in read_tool_result("get_weather_forecast", "{}", evidence)["fields"]] == [field_id]
    with pytest.raises(ValueError):
        read_tool_result("get_weather_forecast", '{"field_id": 900}', evidence)
    with pytest.raises(ValueError):
        read_tool_result("get_farmer_profile", "{}", evidence)


@pytest.mark.parametrize("gemini_fails", [False, True])
def test_cloud_tool_transcript_contains_only_authorized_evidence(farm, monkeypatch, gemini_fails):
    from copy import deepcopy
    import json
    import httpx

    client, db, owner, field_id, second_id, other_id, cycle_id, now = farm
    call_log = []
    monkeypatch.setattr(settings, "GEMINI_API_KEY", "gemini-fixture")
    monkeypatch.setattr(settings, "OPENROUTER_API_KEY", "openrouter-fixture")

    class StubClient:
        def __init__(self, **kwargs):
            pass

        async def __aenter__(self):
            return self

        async def __aexit__(self, *args):
            return None

        async def post(self, url, headers, json):
            if "googleapis.com" in url and gemini_fails:
                assert headers["Authorization"] == "Bearer gemini-fixture"
                return httpx.Response(429, request=httpx.Request("POST", url))
            expected = "openrouter" if gemini_fails else "gemini"
            assert headers["Authorization"] == f"Bearer {expected}-fixture"
            if gemini_fails:
                assert json["model"] == "openrouter/free"
            call_log.append(deepcopy(json))
            if len(call_log) == 1:
                result = {"finish_reason": "tool_calls", "message": {"tool_calls": [
                    {"id": "weather-call", "type": "function",
                     "function": {"name": "get_weather_forecast", "arguments": "{}"}},
                ]}}
            else:
                result = {"finish_reason": "stop", "message": {"content": "The observed weather is available for North plot."}}
            return httpx.Response(200, request=httpx.Request("POST", url), json={"choices": [result]})

    monkeypatch.setattr("app.services.copilot_tools.httpx.AsyncClient", StubClient)
    response = client.post("/api/v1/copilot/chat", json={"field_id": field_id, "message": "Weather for the plot?"})
    assert response.json()["provider"] == ("openrouter" if gemini_fails else "gemini")
    assert call_log[0]["tool_choice"] == "required"
    selected = json.loads(call_log[1]["messages"][-1]["content"])
    assert [row["field_id"] for row in selected["fields"]] == [field_id]
    assert selected["fields"][0]["weather"]["temperature_c"] == 31


def test_farm_today_loads_with_an_existing_crop_cycle(farm):
    from sqlalchemy import inspect

    client, db, owner, field_id, second_id, other_id, cycle_id, now = farm
    inspector = inspect(db.connection())
    assert "crop_name" in {column["name"] for column in inspector.get_columns("crop_cycles")}
    assert {"issued_at", "target_timestamp", "horizon_hours"} <= {
        column["name"] for column in inspector.get_columns("weather_forecast_snapshots")
    }

    brief = client.get("/api/v1/brief/today")
    summary = client.get("/api/v1/dashboard/summary")
    schedule = client.get("/api/v1/irrigation/schedule/today")
    assert [response.status_code for response in (brief, summary, schedule)] == [200, 200, 200]
    field = next(row for row in brief.json()["fields"] if row["field_id"] == field_id)
    assert field["crop_type"] == "Tomato" and field["growth_stage"] == "flowering"
    assert summary.json()["total_fields"] == 2
    assert isinstance(schedule.json()["entries"], list)

    completed = client.patch(f"/api/v1/fields/{field_id}/crop-cycles/{cycle_id}", json={"status": "completed"})
    assert completed.status_code == 200
    assert completed.json()["status"] == "harvested"
