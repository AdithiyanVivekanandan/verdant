#!/usr/bin/env python3
"""Verdant Agricultural Knowledge Ingestion Pipeline CLI and library."""

import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Dict, Iterable, List, Optional, Tuple

CURRENT_DIR = Path(__file__).resolve().parent
if str(CURRENT_DIR) not in sys.path:
    sys.path.insert(0, str(CURRENT_DIR))

from embedder import embed_text_384, format_pgvector  # noqa: E402
from parsers import chunk_text, parse_csv, parse_html, parse_json_payload, parse_pdf  # noqa: E402
from schemas import KnowledgeRecord, KnowledgeSource  # noqa: E402


def _sql_literal(value: Optional[str]) -> str:
    if value is None:
        return "NULL"
    return "'" + str(value).replace("'", "''") + "'"


def _load_database_url(explicit_dsn: Optional[str] = None) -> str:
    if explicit_dsn:
        return explicit_dsn
    if os.environ.get("DATABASE_URL"):
        return os.environ["DATABASE_URL"]
    env_path = CURRENT_DIR.parent.parent / "infosys" / "api" / ".env"
    if env_path.exists():
        for line in env_path.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            k, v = line.split("=", 1)
            if k.strip() == "DATABASE_URL":
                return v.strip().strip('"').strip("'")
    raise RuntimeError("DATABASE_URL is not configured in environment or infosys/api/.env")


def load_records_from_file(path: Path, default_meta: Optional[Dict[str, str]] = None) -> List[KnowledgeRecord]:
    ext = path.suffix.lower()
    default_meta = default_meta or {}

    if ext == ".json":
        raw = parse_json_payload(path.read_text(encoding="utf-8"))
        items = raw.get("records", raw) if isinstance(raw, dict) else raw
        sources_map: Dict[str, dict] = {}
        if isinstance(raw, dict) and isinstance(raw.get("sources"), list):
            for s in raw["sources"]:
                sources_map[s["source_org"]] = s

        records: List[KnowledgeRecord] = []
        for item in items:
            src_meta = sources_map.get(item.get("source_org", ""), {})
            rec = KnowledgeRecord(
                record_slug=item["record_slug"],
                domain=item["domain"],
                crop=item.get("crop", ""),
                variety=item.get("variety", ""),
                region=item.get("region", src_meta.get("region", "India")),
                soil_type=item.get("soil_type", ""),
                climate=item.get("climate", ""),
                growth_stage=item.get("growth_stage", ""),
                recommended_practices=item.get("recommended_practices", []),
                limitations=item.get("limitations", []),
                supporting_evidence=item.get("supporting_evidence", ""),
                source_org=item.get("source_org", src_meta.get("source_org", "")),
                source_url=item.get("source_url", src_meta.get("url", "")),
                source_title=item.get("source_title", src_meta.get("title", "")),
                license_status=item.get("license_status", src_meta.get("license_status", "")),
                publication_date=item.get("publication_date", src_meta.get("published_at")),
                last_verified_at=item.get("last_verified_at", src_meta.get("verified_at")),
                confidence_quality=item.get("confidence_quality", "extension_manual"),
                version=int(item.get("version", 1)),
                extra=item.get("extra", {}),
            )
            rec.validate()
            records.append(rec)
        return records

    if ext == ".csv":
        rows = parse_csv(path.read_text(encoding="utf-8"))
        out: List[KnowledgeRecord] = []
        for idx, row in enumerate(rows):
            practices = [p.strip() for p in row.get("recommended_practices", "").split(";") if p.strip()]
            limitations = [l.strip() for l in row.get("limitations", "").split(";") if l.strip()]
            rec = KnowledgeRecord(
                record_slug=row.get("record_slug") or f"{path.stem}-{idx+1}",
                domain=row["domain"],
                crop=row.get("crop", ""),
                variety=row.get("variety", ""),
                region=row.get("region", default_meta.get("region", "India")),
                soil_type=row.get("soil_type", ""),
                climate=row.get("climate", ""),
                growth_stage=row.get("growth_stage", ""),
                recommended_practices=practices,
                limitations=limitations,
                supporting_evidence=row.get("supporting_evidence", ""),
                source_org=row.get("source_org", default_meta.get("source_org", "")),
                source_url=row.get("source_url", default_meta.get("source_url", "")),
                source_title=row.get("source_title", default_meta.get("source_title", path.stem)),
                license_status=row.get("license_status", default_meta.get("license_status", "")),
                publication_date=row.get("publication_date") or None,
                last_verified_at=row.get("last_verified_at") or default_meta.get("last_verified_at"),
                confidence_quality=row.get("confidence_quality", "extension_manual"),
            )
            rec.validate()
            out.append(rec)
        return out

    if ext in {".html", ".htm", ".pdf"}:
        body = parse_html(path.read_text(encoding="utf-8")) if ext in {".html", ".htm"} else parse_pdf(path)
        if not body:
            raise ValueError(f"No extractable text found in {path}")
        rec = KnowledgeRecord(
            record_slug=default_meta.get("record_slug", path.stem.lower().replace(" ", "-")),
            domain=default_meta["domain"],
            crop=default_meta.get("crop", ""),
            region=default_meta.get("region", "India"),
            source_org=default_meta["source_org"],
            source_url=default_meta["source_url"],
            source_title=default_meta.get("source_title", path.stem),
            license_status=default_meta["license_status"],
            supporting_evidence=body,
            last_verified_at=default_meta["last_verified_at"],
            confidence_quality=default_meta.get("confidence_quality", "extension_manual"),
        )
        rec.validate()
        return [rec]

    raise ValueError(f"Unsupported knowledge file extension: {ext}")


def prepare_chunks(records: Iterable[KnowledgeRecord]) -> Tuple[List[KnowledgeSource], List[KnowledgeRecord], List[dict]]:
    sources_by_key: Dict[Tuple[str, str], KnowledgeSource] = {}
    valid_records: List[KnowledgeRecord] = []
    seen_hashes = set()
    chunks_out: List[dict] = []

    for rec in records:
        rec.validate()
        src = KnowledgeSource(
            source_org=rec.source_org,
            title=rec.source_title or rec.source_org,
            license_status=rec.license_status,
            region=rec.region,
            url=rec.source_url,
            published_at=rec.publication_date,
            verified_at=rec.last_verified_at,
        )
        src.validate()
        sources_by_key[(src.source_org, src.url)] = src
        valid_records.append(rec)

        full_text = rec.to_searchable_text()
        pieces = chunk_text(full_text)
        for idx, chunk in enumerate(pieces):
            digest = hashlib.sha256(f"{rec.record_slug}|{idx}|{chunk}".encode("utf-8")).hexdigest()
            if digest in seen_hashes:
                continue
            seen_hashes.add(digest)
            vec = embed_text_384(f"{rec.crop} {rec.domain} {rec.region} {rec.growth_stage} {chunk}")
            chunks_out.append(
                {
                    "record_slug": rec.record_slug,
                    "chunk_index": idx,
                    "domain": rec.domain,
                    "crop": rec.crop,
                    "region": rec.region,
                    "soil_type": rec.soil_type,
                    "growth_stage": rec.growth_stage,
                    "chunk_text": chunk,
                    "metadata": {
                        "source_org": rec.source_org,
                        "source_title": rec.source_title,
                        "source_url": rec.source_url,
                        "license_status": rec.license_status,
                        "confidence_quality": rec.confidence_quality,
                        "last_verified_at": rec.last_verified_at,
                    },
                    "content_sha256": digest,
                    "embedding": format_pgvector(vec),
                }
            )
    return list(sources_by_key.values()), valid_records, chunks_out


def build_upsert_sql(sources: List[KnowledgeSource], records: List[KnowledgeRecord], chunks: List[dict]) -> str:
    lines: List[str] = ["BEGIN;"]

    for s in sources:
        lines.append(
            f"""INSERT INTO knowledge_sources (source_org, title, license_status, region, url, published_at, verified_at, active)
VALUES ({_sql_literal(s.source_org)}, {_sql_literal(s.title)}, {_sql_literal(s.license_status)}, {_sql_literal(s.region)}, {_sql_literal(s.url)}, {_sql_literal(s.published_at)}::date, {_sql_literal(s.verified_at)}::timestamptz, TRUE)
ON CONFLICT (source_org, url) DO UPDATE SET
  title = EXCLUDED.title,
  license_status = EXCLUDED.license_status,
  region = EXCLUDED.region,
  verified_at = EXCLUDED.verified_at,
  active = TRUE;"""
        )

    for r in records:
        record_json = json.dumps(
            {
                "record_slug": r.record_slug,
                "domain": r.domain,
                "crop": r.crop,
                "variety": r.variety,
                "region": r.region,
                "soil_type": r.soil_type,
                "climate": r.climate,
                "growth_stage": r.growth_stage,
                "recommended_practices": r.recommended_practices,
                "limitations": r.limitations,
                "supporting_evidence": r.supporting_evidence,
                "source_url": r.source_url,
                "source_org": r.source_org,
                "last_verified_at": r.last_verified_at,
                "confidence_quality": r.confidence_quality,
                "extra": r.extra,
            },
            ensure_ascii=False,
        )
        lines.append(
            f"""INSERT INTO knowledge_records (
  source_id, record_slug, domain, crop, variety, region, soil_type, climate,
  growth_stage, confidence_quality, record_json, version, last_verified_at, updated_at
)
SELECT s.id, {_sql_literal(r.record_slug)}, {_sql_literal(r.domain)}, {_sql_literal(r.crop)}, {_sql_literal(r.variety)},
  {_sql_literal(r.region)}, {_sql_literal(r.soil_type)}, {_sql_literal(r.climate)}, {_sql_literal(r.growth_stage)},
  {_sql_literal(r.confidence_quality)}, {_sql_literal(record_json)}::jsonb, {r.version}, {_sql_literal(r.last_verified_at)}::timestamptz, NOW()
FROM knowledge_sources s
WHERE s.source_org = {_sql_literal(r.source_org)} AND s.url = {_sql_literal(r.source_url)}
ON CONFLICT (record_slug) DO UPDATE SET
  source_id = EXCLUDED.source_id,
  domain = EXCLUDED.domain,
  crop = EXCLUDED.crop,
  variety = EXCLUDED.variety,
  region = EXCLUDED.region,
  soil_type = EXCLUDED.soil_type,
  climate = EXCLUDED.climate,
  growth_stage = EXCLUDED.growth_stage,
  confidence_quality = EXCLUDED.confidence_quality,
  record_json = EXCLUDED.record_json,
  version = EXCLUDED.version,
  last_verified_at = EXCLUDED.last_verified_at,
  updated_at = NOW();"""
        )

    for c in chunks:
        meta_json = json.dumps(c["metadata"], ensure_ascii=False)
        lines.append(
            f"""INSERT INTO knowledge_chunks (
  record_id, chunk_index, domain, crop, region, soil_type, growth_stage,
  chunk_text, metadata, content_sha256, embedding
)
SELECT kr.id, {int(c['chunk_index'])}, {_sql_literal(c['domain'])}, {_sql_literal(c['crop'])}, {_sql_literal(c['region'])},
  {_sql_literal(c['soil_type'])}, {_sql_literal(c['growth_stage'])}, {_sql_literal(c['chunk_text'])},
  {_sql_literal(meta_json)}::jsonb, {_sql_literal(c['content_sha256'])}, {_sql_literal(c['embedding'])}::vector
FROM knowledge_records kr
WHERE kr.record_slug = {_sql_literal(c['record_slug'])}
ON CONFLICT (content_sha256) DO UPDATE SET
  embedding = EXCLUDED.embedding,
  metadata = EXCLUDED.metadata;"""
        )

    lines.append("COMMIT;")
    return "\n".join(lines)


def execute_sql_via_psql(sql: str, dsn: str) -> str:
    with tempfile.NamedTemporaryFile("w", suffix=".sql", encoding="utf-8", delete=False) as tf:
        tf.write(sql)
        sql_file = tf.name
    try:
        res = subprocess.run(
            ["psql", dsn, "-v", "ON_ERROR_STOP=1", "-q", "-f", sql_file],
            capture_output=True,
            text=True,
            check=False,
        )
        if res.returncode != 0:
            raise RuntimeError(f"psql ingestion failed: {res.stderr.strip()}")
        return res.stdout.strip()
    finally:
        try:
            os.remove(sql_file)
        except OSError:
            pass


def main() -> int:
    parser = argparse.ArgumentParser(description="Verdant Agricultural Knowledge ETL")
    parser.add_argument("--input", required=True, help="Path to JSON/CSV/HTML/PDF input file")
    parser.add_argument("--dry-run", action="store_true", help="Validate and prepare chunks without DB write")
    parser.add_argument("--dsn", default=None, help="Optional PostgreSQL DSN")
    args = parser.parse_args()

    src_path = Path(args.input).resolve()
    records = load_records_from_file(src_path)
    sources, valid_records, chunks = prepare_chunks(records)
    print(f"Validated {len(sources)} sources, {len(valid_records)} records, {len(chunks)} deduplicated chunks.")

    if args.dry_run:
        return 0

    sql = build_upsert_sql(sources, valid_records, chunks)
    dsn = _load_database_url(args.dsn)
    execute_sql_via_psql(sql, dsn)
    print("Knowledge base upsert completed cleanly.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
