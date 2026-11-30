"""Deterministic 384-dim semantic feature hashing embedder aligned bit-for-bit with Go RAG search."""

import math
import re
from typing import List

DIM = 384

_TOKEN_RE = re.compile(r"[a-z0-9\u0900-\u097f\u0b80-\u0bff\u0c80-\u0cff]+", re.UNICODE)

# Domain synonym clusters ensure query & document align even across farmer phrasings.
_SYNONYM_GROUPS = {
    "rice": "paddy rice_crop flooded",
    "paddy": "paddy rice_crop flooded",
    "tomato": "tomato solanaceae_crop",
    "cotton": "cotton_crop fibre_crop",
    "sugarcane": "sugarcane_crop",
    "ragi": "ragi finger_millet millet",
    "moisture": "soil_water moisture_content",
    "water": "irrigation soil_water moisture_content",
    "irrigation": "irrigation watering soil_water",
    "watering": "irrigation watering soil_water",
    "rain": "rainfall precipitation monsoon",
    "rainfall": "rainfall precipitation monsoon",
    "fertilizer": "fertilizer nutrient npk_dose",
    "urea": "nitrogen urea fertilizer nutrient",
    "dap": "phosphorus dap fertilizer nutrient",
    "potash": "potassium mop potash fertilizer",
    "mop": "potassium mop potash fertilizer",
    "disease": "pathology disease infection leaf_spot",
    "blight": "pathology disease blight fungal",
    "blast": "pathology disease blast rice_fungal",
    "pest": "insect pest infestation",
    "yellow": "chlorosis yellowing nutrient_deficiency",
    "yellowing": "chlorosis yellowing nutrient_deficiency",
    "rotation": "crop_rotation intercrop sequence",
    "scheme": "subsidy government_scheme insurance",
}


def fnv1a_32(data: bytes) -> int:
    h = 0x811C9DC5
    for b in data:
        h ^= b
        h = (h * 0x01000193) & 0xFFFFFFFF
    return h


def _add_feature(vec: List[float], feat: str, weight: float) -> None:
    b = feat.encode("utf-8")
    h1 = fnv1a_32(b)
    idx = h1 % DIM
    sign = 1.0 if ((h1 >> 31) & 1) == 0 else -1.0
    vec[idx] += sign * weight


def embed_text_384(text: str) -> List[float]:
    vec = [0.0] * DIM
    tokens = _TOKEN_RE.findall((text or "").lower())
    expanded: List[str] = []
    for tok in tokens:
        expanded.append(tok)
        syn = _SYNONYM_GROUPS.get(tok)
        if syn:
            expanded.extend(syn.split())

    for tok in expanded:
        _add_feature(vec, f"w:{tok}", 1.0)
        if len(tok) >= 4 and tok.isascii():
            for i in range(len(tok) - 2):
                _add_feature(vec, f"c3:{tok[i:i+3]}", 0.25)

    for i in range(len(tokens) - 1):
        _add_feature(vec, f"b:{tokens[i]}_{tokens[i+1]}", 0.75)

    norm = math.sqrt(sum(v * v for v in vec))
    if norm > 1e-9:
        vec = [round(v / norm, 6) for v in vec]
    return vec


def format_pgvector(vec: List[float]) -> str:
    return "[" + ",".join(f"{v:.6f}" for v in vec) + "]"
