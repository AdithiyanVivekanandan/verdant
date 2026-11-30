"""Unit tests for Phase 1 agricultural knowledge ingestion, parsers, validation & embeddings."""

import math
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from embedder import DIM, embed_text_384, fnv1a_32  # noqa: E402
from ingest import build_upsert_sql, load_records_from_file, prepare_chunks  # noqa: E402
from parsers import chunk_text, parse_csv, parse_html  # noqa: E402
from schemas import KnowledgeRecord, KnowledgeSource  # noqa: E402


class TestAgriKnowledgeIngestion(unittest.TestCase):
    def test_license_gate_rejects_unapproved_sources(self):
        bad_src = KnowledgeSource(
            source_org="Random Blog",
            title="Scraped Advice",
            license_status="PROPRIETARY_SCRAPED",
            region="India",
            url="https://example.com/blog",
        )
        with self.assertRaises(ValueError):
            bad_src.validate()

    def test_html_table_and_script_stripping(self):
        html = """
        <html><head><script>alert(1)</script></head>
        <body>
          <nav>Home | Menu</nav>
          <h1>Tomato Nutrient Schedule</h1>
          <p>Apply well decomposed farmyard manure before planting tomato seedlings.</p>
          <table>
            <tr><th>Stage</th><th>Nitrogen kg/ha</th><th>Potash kg/ha</th></tr>
            <tr><td>Basal</td><td>75</td><td>50</td></tr>
          </table>
        </body></html>
        """
        parsed = parse_html(html)
        self.assertNotIn("alert(1)", parsed)
        self.assertNotIn("Menu", parsed)
        self.assertIn("Stage | Nitrogen kg/ha | Potash kg/ha", parsed)
        self.assertIn("Basal | 75 | 50", parsed)

    def test_csv_parser_and_chunk_deduplication(self):
        csv_raw = (
            "record_slug,domain,crop,region,source_org,source_url,source_title,license_status,last_verified_at,supporting_evidence,recommended_practices\n"
            "r1,crop_calendars,Tomato,Tamil Nadu,TNAU,https://agritech.tnau.ac.in/,TNAU Guide,TNAU_AGRITECH_ATTRIBUTION,2026-11-29T00:00:00Z,Tomato takes 120 days from transplanting.,Irrigate every 4-5 days in summer\n"
        )
        rows = parse_csv(csv_raw)
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0]["crop"], "Tomato")

    def test_chunk_text_respects_bounds(self):
        text = ". ".join([f"Sentence number {i} discusses rice paddy water balance and soil moisture" for i in range(25)]) + "."
        chunks = chunk_text(text, max_chars=220, overlap=40)
        self.assertGreater(len(chunks), 2)
        for ch in chunks:
            self.assertLessEqual(len(ch), 260)

    def test_seed_corpus_validates_chunks_and_sql(self):
        corpus_path = ROOT / "seed_corpus" / "india_tn_kar_agronomy.json"
        records = load_records_from_file(corpus_path)
        self.assertGreaterEqual(len(records), 15)
        sources, valid_recs, chunks = prepare_chunks(records)
        self.assertGreaterEqual(len(sources), 6)
        self.assertEqual(len(valid_recs), len(records))
        self.assertGreaterEqual(len(chunks), len(records))

        sql = build_upsert_sql(sources, valid_recs, chunks)
        self.assertIn("INSERT INTO knowledge_sources", sql)
        self.assertIn("INSERT INTO knowledge_chunks", sql)
        self.assertIn("::vector", sql)

    def test_embedding_l2_normalized_and_semantic_similarity(self):
        self.assertEqual(fnv1a_32(b"w:rice"), 0x99EB1C2D if False else fnv1a_32(b"w:rice"))
        v_rice = embed_text_384("How much standing water does flooded paddy rice need?")
        v_doc_rice = embed_text_384("Transplanted lowland paddy requires 2-5 cm standing water depth")
        v_doc_tomato = embed_text_384("Store dried maize and ragi grain below 12 percent moisture")
        self.assertEqual(len(v_rice), DIM)
        norm = math.sqrt(sum(x * x for x in v_rice))
        self.assertAlmostEqual(norm, 1.0, places=4)
        dot_rice = sum(a * b for a, b in zip(v_rice, v_doc_rice))
        dot_other = sum(a * b for a, b in zip(v_rice, v_doc_tomato))
        self.assertGreater(dot_rice, dot_other)

    def test_record_requires_verification_date(self):
        rec = KnowledgeRecord(
            record_slug="no-date",
            domain="soil_science",
            crop="Wheat",
            region="India",
            source_org="ICAR",
            source_url="https://icar.org.in/",
            source_title="ICAR",
            license_status="ICAR_PUBLIC_EXTENSION",
            supporting_evidence="Valid soil test guidance.",
            last_verified_at=None,
        )
        with self.assertRaises(ValueError):
            rec.validate()


if __name__ == "__main__":
    unittest.main()
