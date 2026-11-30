#!/usr/bin/env python3
import tempfile
import unittest
from pathlib import Path

import numpy as np
from PIL import Image

from analyze import analyze_image


class VisionQualityAndPathologyTests(unittest.TestCase):
    def test_rejects_blurry_flat_image(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "blur.jpg"
            arr = np.full((320, 320, 3), [70, 140, 60], dtype=np.uint8)
            Image.fromarray(arr).save(p)
            res = analyze_image(str(p))
            self.assertFalse(res["quality_passed"])
            self.assertIn("too_blurry", res["quality_issues"])
            self.assertTrue(res["insufficient_evidence"])

    def test_rejects_dark_underexposed_image(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "dark.jpg"
            rng = np.random.default_rng(1)
            arr = rng.integers(5, 22, size=(320, 320, 3), dtype=np.uint8)
            Image.fromarray(arr).save(p)
            res = analyze_image(str(p))
            self.assertFalse(res["quality_passed"])
            self.assertIn("too_dark", res["quality_issues"])
            self.assertTrue(res["insufficient_evidence"])

    def test_rejects_non_plant_scene(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "gray.png"
            rng = np.random.default_rng(2)
            # Crisp textured neutral gray wall (passes blur/brightness, fails foliage check)
            base = rng.integers(90, 160, size=(320, 320, 1), dtype=np.uint8)
            arr = np.repeat(base, 3, axis=2)
            Image.fromarray(arr).save(p)
            res = analyze_image(str(p))
            self.assertTrue(res["quality_passed"])
            self.assertTrue(res["insufficient_evidence"])
            self.assertIn("no clear plant", res["primary_issue"].lower())

    def test_detects_healthy_and_lesion_textured_leaves(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "leaf_spot.jpg"
            rng = np.random.default_rng(42)
            arr = np.zeros((320, 320, 3), dtype=np.uint8)
            # Textured green leaf background
            arr[:, :, 0] = rng.integers(25, 55, size=(320, 320))
            arr[:, :, 1] = rng.integers(110, 175, size=(320, 320))
            arr[:, :, 2] = rng.integers(20, 50, size=(320, 320))
            # Brown necrotic spot patches (~20% area)
            arr[60:200, 60:200, 0] = rng.integers(120, 155, size=(140, 140))
            arr[60:200, 60:200, 1] = rng.integers(65, 90, size=(140, 140))
            arr[60:200, 60:200, 2] = rng.integers(25, 45, size=(140, 140))
            Image.fromarray(arr).save(p)

            sanitized = Path(tmp) / "clean.jpg"
            res = analyze_image(str(p), sanitized_out=str(sanitized), crop_hint="Tomato")
            self.assertTrue(res["quality_passed"])
            self.assertFalse(res["insufficient_evidence"])
            self.assertGreaterEqual(res["confidence"], 0.55)
            self.assertIn("Spot", res["primary_issue"])
            self.assertTrue(sanitized.exists())

    def test_detects_pest_holes_and_small_spots_on_green_leaf(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "chewed_leaf.jpg"
            rng = np.random.default_rng(99)
            arr = np.zeros((320, 320, 3), dtype=np.uint8)
            # Mostly healthy green leaf (>85% green)
            arr[:, :, 0] = rng.integers(25, 50, size=(320, 320))
            arr[:, :, 1] = rng.integers(115, 175, size=(320, 320))
            arr[:, :, 2] = rng.integers(20, 45, size=(320, 320))
            # Add small localized brown necrotic spots + bright/dark pest chewing holes (~4% total)
            for (cy, cx) in [(90, 120), (140, 160), (200, 130), (170, 210)]:
                arr[cy - 12:cy + 12, cx - 12:cx + 12, 0] = rng.integers(125, 160, size=(24, 24))
                arr[cy - 12:cy + 12, cx - 12:cx + 12, 1] = rng.integers(68, 92, size=(24, 24))
                arr[cy - 12:cy + 12, cx - 12:cx + 12, 2] = rng.integers(25, 45, size=(24, 24))
                arr[cy - 6:cy + 6, cx - 6:cx + 6] = rng.integers(205, 235, size=(12, 12, 3))
            Image.fromarray(arr).save(p)

            res = analyze_image(str(p))
            self.assertTrue(res["quality_passed"])
            self.assertFalse(res["insufficient_evidence"])
            self.assertNotIn("healthy", res["primary_issue"].lower())
            self.assertGreaterEqual(res["confidence"], 0.55)
            self.assertGreater(res["telemetry"]["pest_hole_ratio"], 0.003)


if __name__ == "__main__":
    unittest.main()
