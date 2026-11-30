# Verdant Agricultural Knowledge & ETL Pipeline (`services/agri-knowledge`)

## Purpose
Discovers, validates, parses, chunks, embeds, deduplicates, and indexes authoritative agricultural science and Indian extension records into Supabase PostgreSQL (`knowledge_sources`, `knowledge_records`, `knowledge_chunks`).

## Supported Formats
- **Structured JSON** (`KnowledgeSource` + `KnowledgeRecord` taxonomy matching `schemas.py`)
- **CSV** (Tabular crop calendars, regional recommendations, soil/fertilizer references)
- **HTML** (Extension portals with `<table>` extraction and navigation stripping via `BeautifulSoup`)
- **PDF** (Digital PDF text extraction via `/usr/bin/pdftotext` with `/usr/bin/tesseract` OCR fallback when pages yield sparse text)

## Licensing & Provenance Policy
Every source must carry an explicit `license_status` in `ALLOWED_LICENSES`:
- `FAO_OPEN`
- `ICAR_PUBLIC_EXTENSION`
- `TNAU_AGRITECH_ATTRIBUTION`
- `IMD_PUBLIC`
- `NASA_POWER_OPEN`
- `ISRIC_SOILGRIDS_CC_BY`
- `CABI_OPEN_ACCESS`
- `GOVT_INDIA_PUBLIC_PORTAL`
- `STATE_AG_UNIV_EXTENSION`

Unlicensed, scraped commercial blogs, or sources with `UNKNOWN` / `PROPRIETARY` status are rejected before chunking or database upsert.

## Running Ingestion & Verification
```bash
# Run ETL + parser unit tests
python3 -m unittest discover -s services/agri-knowledge/tests -v

# Dry-run validate & print stats on curated seed corpus
python3 services/agri-knowledge/ingest.py --input services/agri-knowledge/seed_corpus/india_tn_kar_agronomy.json --dry-run

# Upsert into configured DATABASE_URL (reads infosys/api/.env)
python3 services/agri-knowledge/ingest.py --input services/agri-knowledge/seed_corpus/india_tn_kar_agronomy.json
```
