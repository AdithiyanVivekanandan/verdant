#!/usr/bin/env python3
"""Verdant Crop Vision Quality Gate, Trained Pathology Classifier & Lesion/Hole Analyzer.

Combines:
1. Magic-byte / image decode verification + EXIF-stripped sanitized JPEG output.
2. Resolution, brightness/exposure, and Laplacian focus-variance blur checks.
3. Trained 22-class EfficientNet-B0 plant pathology model (Rice, Tomato, Blackgram, Bean)
   with 2x Test-Time Augmentation (TTA) when `artifacts/plant_pathology_model.pt` exists.
4. Local morphological lesion, chlorosis, powdery-mildew, and pest chewing-hole detector
   so localized spots or insect holes on ANY crop species are never misclassified as healthy.
"""
from __future__ import annotations

import io
import json
import sys
from pathlib import Path
from typing import Any

import numpy as np
from PIL import Image, ImageOps

CONFIDENCE_THRESHOLD = 0.55
MIN_DIMENSION_PX = 160
MIN_BLUR_LAPLACIAN_VAR = 22.0
MIN_BRIGHTNESS = 35.0
MAX_BRIGHTNESS = 240.0

BASE_DIR = Path(__file__).resolve().parent
MODEL_PATH = BASE_DIR / "artifacts" / "plant_pathology_model.pt"

_MODEL_CACHE: dict[str, Any] | None = None

DISEASE_ADVISORIES: dict[str, str] = {
    "bacterial": "Water-soaked or dark bacterial lesions detected. Avoid overhead irrigation, sanitize tools, remove severely affected leaves, and consult your local KVK/agronomist on copper-based bactericide timing.",
    "blight": "Fungal/oomycete blight pattern detected. Improve canopy airflow, avoid late-evening irrigation, remove lower infected foliage, and confirm targeted fungicide with your local agronomist.",
    "blast": "Rice blast lesion pattern detected. Avoid excess nitrogen top-dressing, maintain proper field drainage/water depth, and consult ICAR/TNAU blast management guidelines.",
    "brown_spot": "Brown spot / necrotic lesion pattern detected. Check soil potassium & silicon status and moisture stress; confirm targeted management with your local KVK.",
    "tungro": "Viral Tungro yellowing/stunting pattern detected. Inspect for green leafhoppers (vectors), rogue severely infected hills, and manage vector population per TNAU advisory.",
    "leaf_mold": "Leaf mold pattern detected. Reduce canopy humidity, increase spacing/ventilation, and avoid wetting foliage during irrigation.",
    "septoria": "Septoria leaf spot pattern detected. Remove lower spotted leaves, mulch to prevent soil splash, and avoid overhead watering.",
    "spider_mites": "Two-spotted spider mite stippling/damage pattern detected. Inspect leaf undersides with a hand lens; avoid broad-spectrum sprays that kill predatory mites.",
    "target_spot": "Target spot concentric lesion pattern detected. Improve airflow, remove badly affected foliage, and confirm fungicide rotation with an agronomist.",
    "mosaic": "Viral mosaic mottling pattern detected. Sanitize hands/tools between plants, control sap-sucking vectors (aphids/whiteflies), and rogue heavily infected plants.",
    "yellow_leaf_curl": "Yellow leaf curl viral stress pattern detected. Check for whitefly vectors on young shoots, use yellow sticky traps, and follow local IPM vector control.",
    "rust": "Fungal rust pustule pattern detected. Inspect leaf undersides for orange/brown uredinia, remove heavily infected leaves, and consult local KVK advisory.",
    "anthracnose": "Anthracnose sunken/dark lesion pattern detected. Avoid working in wet foliage, remove infected pods/leaves, and ensure good drainage.",
    "leaf_crinkle": "Leaf crinkle viral/stress pattern detected. Inspect for vector insects (aphids/whiteflies), avoid saving seed from infected plants, and rogue severe hills.",
    "powdery_mildew": "Powdery mildew white mycelial patches detected. Improve sunlight/airflow through canopy and consult local KVK on sulfur/fungicide options.",
    "angular_leaf_spot": "Angular leaf spot pattern detected. Avoid overhead irrigation and movement through wet foliage; rotate away from host legumes next season.",
}


def _advisory_for_label(canon: str) -> str:
    low = canon.lower()
    if low.endswith("___healthy"):
        return "Foliage appears healthy with minimal visible chlorosis, necrosis, or pest perforations. Continue routine field scouting."
    for key, msg in DISEASE_ADVISORIES.items():
        if key in low:
            return msg
    return "Pathology symptoms detected. Inspect upper and lower leaf surfaces closely and confirm exact treatment with your local KVK or agronomist."


def _severity_from_morphology(necrotic: float, local_nec: float, holes: float, chlorosis: float) -> str:
    if necrotic >= 0.18 or local_nec >= 0.45 or holes >= 0.08 or chlorosis >= 0.35:
        return "high"
    if necrotic >= 0.04 or local_nec >= 0.16 or holes >= 0.015 or chlorosis >= 0.14:
        return "moderate"
    return "low"


def laplacian_variance(gray: np.ndarray) -> float:
    """Compute discrete 2D Laplacian variance using NumPy (no OpenCV required)."""
    if gray.shape[0] < 3 or gray.shape[1] < 3:
        return 0.0
    lap = (
        -4.0 * gray[1:-1, 1:-1]
        + gray[:-2, 1:-1]
        + gray[2:, 1:-1]
        + gray[1:-1, :-2]
        + gray[1:-1, 2:]
    )
    return float(np.var(lap))


def _box_mean(mask: np.ndarray, radius: int) -> np.ndarray:
    """Fast 2D box-filter mean via integral image in pure NumPy."""
    h, w = mask.shape
    m = mask.astype(np.float32)
    padded = np.pad(m, ((radius, radius), (radius, radius)), mode="edge")
    cs = np.pad(padded, ((1, 0), (1, 0)), mode="constant").cumsum(axis=0).cumsum(axis=1)
    k = 2 * radius + 1
    total = cs[k:, k:] - cs[:-k, k:] - cs[k:, :-k] + cs[:-k, :-k]
    return total[:h, :w] / float(k * k)


def _load_trained_model() -> dict[str, Any] | None:
    global _MODEL_CACHE
    if _MODEL_CACHE is not None:
        return _MODEL_CACHE
    if not MODEL_PATH.exists():
        return None
    try:
        import timm
        import torch
        from torchvision import transforms

        device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
        ckpt = torch.load(MODEL_PATH, map_location=device, weights_only=True)
        arch = ckpt["arch"]
        class_names = ckpt["class_names"]
        class_meta = ckpt["class_meta"]
        img_size = int(ckpt.get("img_size", 224))

        model = timm.create_model(arch, pretrained=False, num_classes=len(class_names))
        model.load_state_dict(ckpt["state_dict"])
        model.to(device)
        model.eval()

        tf = transforms.Compose([
            transforms.Resize(int(img_size * 1.12)),
            transforms.CenterCrop(img_size),
            transforms.ToTensor(),
            transforms.Normalize(mean=[0.485, 0.456, 0.406], std=[0.229, 0.224, 0.225]),
        ])
        _MODEL_CACHE = {
            "model": model,
            "device": device,
            "class_names": class_names,
            "class_meta": class_meta,
            "tf": tf,
            "torch": torch,
        }
        return _MODEL_CACHE
    except Exception:
        return None


def _predict_neural(rgb_img: Image.Image, crop_hint: str) -> list[dict[str, Any]]:
    bundle = _load_trained_model()
    if bundle is None:
        return []
    torch = bundle["torch"]
    model = bundle["model"]
    device = bundle["device"]
    tf = bundle["tf"]
    class_names = bundle["class_names"]
    class_meta = bundle["class_meta"]

    x1 = tf(rgb_img)
    x2 = tf(rgb_img.transpose(Image.FLIP_LEFT_RIGHT))
    batch = torch.stack([x1, x2], dim=0).to(device)

    with torch.no_grad():
        logits = model(batch)
        probs = torch.softmax(logits, dim=1).mean(dim=0).cpu().numpy()

    hint = crop_hint.strip().lower()
    if hint:
        weights = np.ones_like(probs)
        for i, cname in enumerate(class_names):
            crop_name = class_meta[cname]["crop"].lower()
            if hint in crop_name or crop_name in hint:
                weights[i] = 1.35
        probs = probs * weights
        probs = probs / np.maximum(1e-8, probs.sum())

    top_idx = np.argsort(probs)[::-1][:4]
    out: list[dict[str, Any]] = []
    for idx in top_idx:
        cname = class_names[int(idx)]
        meta = class_meta[cname]
        out.append({
            "canon": cname,
            "crop": meta["crop"],
            "title": meta["title"],
            "is_healthy": bool(meta["is_healthy"]),
            "prob": float(probs[int(idx)]),
        })
    return out


def analyze_image(image_path: str | bytes, sanitized_out: str | None = None, crop_hint: str = "") -> dict[str, Any]:
    source = io.BytesIO(image_path) if isinstance(image_path, bytes) else Path(image_path)
    if isinstance(source, Path) and not source.exists():
        return {"error": "image file missing"}

    try:
        with Image.open(source) as raw_img:
            img_format = (raw_img.format or "").upper()
            if img_format not in {"JPEG", "PNG", "WEBP"}:
                return {"error": f"unsupported image format: {img_format or 'unknown'}"}
            if raw_img.width * raw_img.height > 25_000_000:
                return {"error": "Image exceeds 25 megapixels"}
            rgb_img = ImageOps.exif_transpose(raw_img).convert("RGB")
    except Exception as exc:
        return {"error": f"invalid or corrupted image: {exc}"}

    w, h = rgb_img.size

    if sanitized_out:
        out_p = Path(sanitized_out)
        out_p.parent.mkdir(parents=True, exist_ok=True)
        rgb_img.save(out_p, format="JPEG", quality=88)

    eval_img = rgb_img.copy()
    eval_img.thumbnail((480, 480))
    arr = np.asarray(eval_img, dtype=np.float32)
    r, g, b = arr[:, :, 0], arr[:, :, 1], arr[:, :, 2]

    gray = 0.299 * r + 0.587 * g + 0.114 * b
    brightness = float(np.mean(gray))
    blur_var = laplacian_variance(gray)

    quality_issues: list[str] = []
    if w < MIN_DIMENSION_PX or h < MIN_DIMENSION_PX:
        quality_issues.append("too_low_resolution")
    if brightness < MIN_BRIGHTNESS:
        quality_issues.append("too_dark")
    elif brightness > MAX_BRIGHTNESS:
        quality_issues.append("too_bright")
    if blur_var < MIN_BLUR_LAPLACIAN_VAR:
        quality_issues.append("too_blurry")

    quality_passed = len(quality_issues) == 0

    # Spectral plant, lesion, chlorosis, mildew & pest-hole morphology
    denom = np.maximum(1.0, r + g + b)
    rn, gn, bn = r / denom, g / denom, b / denom
    exg = 2.0 * gn - rn - bn

    green_mask = (exg > 0.08) & (g > r) & (g > b)
    chlorotic_mask = (r > 120) & (g > 115) & (b < 95) & ((r - b) > 35) & (np.abs(r - g) < 42)
    necrotic_mask = (
        ((r > 65) & (r > g * 1.12) & (g > b * 1.02) & (gray < 170))
        | ((gray < 52) & (exg < 0.03) & (_box_mean(green_mask, 8) >= 0.30))
    )
    powdery_mask = (r > 195) & (g > 195) & (b > 190) & (np.max(arr, axis=2) - np.min(arr, axis=2) < 24)

    healthy_green = float(np.mean(green_mask))
    chlorotic_yellow = float(np.mean(chlorotic_mask))
    necrotic_brown = float(np.mean(necrotic_mask))
    powdery_white = float(np.mean(powdery_mask))
    foliage_total = healthy_green + chlorotic_yellow + necrotic_brown

    # Pest chewing holes / perforations: non-foliage gaps (not brown lesions) surrounded by green foliage (or brown wound rim + green leaf)
    local_green_ring = _box_mean(green_mask, 10)
    local_nec_ring = _box_mean(necrotic_mask, 10)
    local_green_far = _box_mean(green_mask, 24)
    hole_mask = (
        (~green_mask)
        & (~chlorotic_mask)
        & (~necrotic_mask)
        & (local_green_far >= 0.40)
        & ((local_green_ring + local_nec_ring) >= 0.42)
    )
    hole_ratio = float(np.mean(hole_mask))

    # Local block peak necrosis (10x10 grid) so small 2%-7% lesions are caught reliably
    bh = max(1, necrotic_mask.shape[0] // 10)
    bw = max(1, necrotic_mask.shape[1] // 10)
    local_nec_peak = 0.0
    for yi in range(0, necrotic_mask.shape[0] - bh + 1, bh):
        for xi in range(0, necrotic_mask.shape[1] - bw + 1, bw):
            patch_val = float(np.mean(necrotic_mask[yi:yi + bh, xi:xi + bw]))
            if patch_val > local_nec_peak:
                local_nec_peak = patch_val

    result: dict[str, Any] = {
        "width_px": int(w),
        "height_px": int(h),
        "blur_score": round(blur_var, 2),
        "brightness_score": round(brightness, 2),
        "quality_passed": quality_passed,
        "quality_issues": quality_issues,
        "detected_crop": crop_hint.strip() if crop_hint.strip() else "Foliage / Crop Canopy",
        "primary_issue": "",
        "alternatives": [],
        "confidence": 0.0,
        "severity": "unknown",
        "insufficient_evidence": True,
        "assessment_source": None,
        "model_evaluated": False,
        "advisory_summary": "",
        "telemetry": {
            "healthy_green_ratio": round(healthy_green, 3),
            "chlorosis_ratio": round(chlorotic_yellow, 3),
            "necrosis_spot_ratio": round(necrotic_brown, 3),
            "local_necrosis_peak": round(local_nec_peak, 3),
            "pest_hole_ratio": round(hole_ratio, 3),
            "powdery_ratio": round(powdery_white, 3),
        },
    }

    if not quality_passed:
        reasons = []
        if "too_blurry" in quality_issues:
            reasons.append("image is blurry or out of focus")
        if "too_dark" in quality_issues:
            reasons.append("lighting is too dark")
        if "too_bright" in quality_issues:
            reasons.append("image is overexposed")
        if "too_low_resolution" in quality_issues:
            reasons.append(f"resolution ({w}x{h}) is too small")
        result["primary_issue"] = "Insufficient evidence — retake clearer photo"
        result["advisory_summary"] = (
            "Photo quality check failed (" + ", ".join(reasons) + "). "
            "Please retake a sharp, well-lit close-up photo of the affected leaves against a plain background."
        )
        return result

    if foliage_total < 0.08:
        result["primary_issue"] = "Insufficient evidence — no clear plant foliage detected"
        result["confidence"] = round(foliage_total, 2)
        result["advisory_summary"] = (
            "Could not detect clear plant leaves or crop canopy in this frame. "
            "Fill most of the frame with the affected leaf or plant stem and try again."
        )
        return result

    # Run trained 22-class EfficientNet-B0 classifier (if checkpoint exists)
    bundle = _load_trained_model()
    supported_crops = {entry["crop"].strip().lower() for entry in bundle["class_meta"].values()} if bundle else set()
    hint = crop_hint.strip().lower()
    neural_preds = _predict_neural(rgb_img, crop_hint) if bundle and (not hint or hint in supported_crops) else []
    result["model_evaluated"] = bool(neural_preds)
    has_localized_damage = (
        hole_ratio >= 0.004
        or necrotic_brown >= 0.020
        or local_nec_peak >= 0.16
        or chlorotic_yellow >= 0.14
        or powdery_white >= 0.12
    )
    sev = _severity_from_morphology(necrotic_brown, local_nec_peak, hole_ratio, chlorotic_yellow)

    if neural_preds:
        top = neural_preds[0]
        # 1. Trained model confidently identifies a specific disease
        if (not top["is_healthy"]) and top["prob"] >= CONFIDENCE_THRESHOLD:
            alts = [
                {
                    "issue": c["title"],
                    "confidence": round(c["prob"], 2),
                    "severity": "low" if c["is_healthy"] else sev,
                }
                for c in neural_preds[1:3]
            ]
            result.update({
                "detected_crop": crop_hint.strip() if crop_hint.strip() else top["crop"],
                "primary_issue": top["title"],
                "alternatives": alts,
                "confidence": round(top["prob"], 2),
                "severity": sev if sev != "low" else "moderate",
                "insufficient_evidence": False,
                "assessment_source": "efficientnet_b0",
                "advisory_summary": _advisory_for_label(top["canon"]),
            })
            return result

        # 2. Neural model says Healthy (or uncertain), and morphology ALSO confirms clean foliage
        if top["is_healthy"] and top["prob"] >= CONFIDENCE_THRESHOLD and not has_localized_damage:
            alts = [
                {
                    "issue": c["title"],
                    "confidence": round(c["prob"], 2),
                    "severity": "low" if c["is_healthy"] else "moderate",
                }
                for c in neural_preds[1:3]
            ]
            result.update({
                "detected_crop": crop_hint.strip() if crop_hint.strip() else top["crop"],
                "primary_issue": top["title"],
                "alternatives": alts,
                "confidence": round(top["prob"], 2),
                "severity": "low",
                "insufficient_evidence": False,
                "assessment_source": "efficientnet_b0",
                "advisory_summary": _advisory_for_label(top["canon"]),
            })
            return result

    # Morphological lesion / pest-hole / chlorosis / mildew fallback & override
    candidates: list[tuple[str, float, str, str]] = []
    if hole_ratio >= 0.004 and (necrotic_brown >= 0.010 or local_nec_peak >= 0.10):
        conf = min(0.89, 0.64 + hole_ratio * 4.5 + necrotic_brown * 1.4)
        candidates.append((
            "Pest Chewing Damage / Shot-Hole & Necrotic Lesions",
            conf,
            sev if sev != "low" else "moderate",
            "Perforated leaf holes with brown necrotic margins detected (typical of leaf-feeding beetles, caterpillars, or shot-hole disease). Inspect leaf undersides for larvae/beetles, remove badly damaged leaves, and apply neem-based or KVK-recommended IPM.",
        ))
    elif hole_ratio >= 0.006:
        conf = min(0.84, 0.59 + hole_ratio * 4.0)
        candidates.append((
            "Pest Chewing / Leaf Perforation Damage",
            conf,
            sev if sev != "low" else "moderate",
            "Distinct leaf holes and chewed margins detected within green foliage. Scout during early morning/dusk for defoliating pests (beetles, caterpillars, grasshoppers) and use targeted IPM.",
        ))

    if necrotic_brown >= 0.022 or local_nec_peak >= 0.16:
        conf = min(0.88, 0.58 + max(necrotic_brown * 1.5, local_nec_peak * 0.45))
        candidates.append((
            "Leaf Spot / Early Blight / Fungal Lesion Pattern",
            conf,
            sev if sev != "low" else "moderate",
            "Distinct brown/necrotic leaf lesions detected alongside green tissue. Isolate badly infected leaves, avoid overhead irrigation, and confirm exact pathogen with local KVK/agronomist before spraying.",
        ))

    if chlorotic_yellow >= 0.14:
        conf = min(0.84, 0.55 + chlorotic_yellow * 0.95)
        candidates.append((
            "Leaf Chlorosis (Nitrogen / Iron Deficiency or Viral Stress)",
            conf,
            "high" if chlorotic_yellow >= 0.35 else "moderate",
            "Significant leaf yellowing observed. Check recent soil Nitrogen / pH and root-zone drainage before applying foliar nutrients.",
        ))

    if powdery_white >= 0.12 and healthy_green >= 0.10:
        conf = min(0.79, 0.54 + powdery_white * 0.85)
        candidates.append((
            "Possible Powdery Mildew / Surface Residue",
            conf,
            "moderate",
            "Whitish surface patches visible on foliage. Inspect leaf undersides with a lens; improve canopy airflow and confirm before fungicide use.",
        ))

    if healthy_green >= 0.45 and not has_localized_damage:
        conf = min(0.88, 0.62 + healthy_green * 0.35)
        candidates.append((
            "Healthy Foliage Appearance",
            conf,
            "low",
            "Dominant uniform green canopy with minimal visible chlorosis, necrosis, or pest holes. Continue routine field scouting.",
        ))

    candidates.sort(key=lambda x: x[1], reverse=True)
    if not candidates or candidates[0][1] < CONFIDENCE_THRESHOLD:
        top_c = round(candidates[0][1], 2) if candidates else 0.35
        result["confidence"] = top_c
        result["primary_issue"] = "Insufficient evidence — visual symptoms unclear"
        result["advisory_summary"] = (
            "Symptoms in this photo are ambiguous (confidence below 55%). "
            "Capture a closer, well-lit image of both the upper and lower leaf surfaces."
        )
        return result

    top_issue, top_conf, top_sev, top_adv = candidates[0]
    alts = [
        {"issue": c[0], "confidence": round(c[1], 2), "severity": c[2]}
        for c in candidates[1:3]
    ]
    if neural_preds and not neural_preds[0]["is_healthy"] and len(alts) < 2:
        alts.append({
            "issue": neural_preds[0]["title"],
            "confidence": round(neural_preds[0]["prob"], 2),
            "severity": "moderate",
        })

    result.update({
        "primary_issue": top_issue,
        "alternatives": alts[:2],
        "confidence": round(top_conf, 2),
        "severity": top_sev,
        "insufficient_evidence": False,
        "assessment_source": "leaf_morphology",
        "advisory_summary": top_adv,
    })
    return result


def main() -> int:
    if len(sys.argv) < 2:
        print(json.dumps({"error": "usage: analyze.py <image_path> [sanitized_out] [crop_hint]"}))
        return 1
    img_path = sys.argv[1]
    sanitized = sys.argv[2] if len(sys.argv) > 2 and sys.argv[2] else None
    crop_hint = sys.argv[3] if len(sys.argv) > 3 else ""
    out = analyze_image(img_path, sanitized, crop_hint)
    print(json.dumps(out))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
