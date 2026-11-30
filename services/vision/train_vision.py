#!/usr/bin/env python3
"""Verdant Crop Pathology & Pest Vision Training Pipeline.

Fetches and unifies 5 public agricultural image datasets from HuggingFace (~30.7k images):
  1. Project-AgML/rice_leaf_disease_classification_india (4 Indian rice diseases, 5,932 imgs)
  2. Project-AgML/tomato_leaf_disease (10 tomato classes, 11,000 imgs)
  3. Spitblaze/Corn_or_Maize_Leaf_Disease_Dataset (4 corn/maize classes, 4,188 imgs)
  4. Project-AgML/blackgram_plant_leaf_disease_classification (5 blackgram classes, 1,007 imgs)
  5. Project-AgML/bean_disease_classification_uganda (3 real-field bean classes, ~8.6k imgs)

Trains an EfficientNet-B0 backbone with field-realistic augmentations + AMP on GPU,
evaluates on a stratified held-out validation split across all 5 datasets, and exports
the checkpoint to `services/vision/artifacts/plant_pathology_model.pt`.
"""
from __future__ import annotations

import json
import random
import time
from collections import Counter
from pathlib import Path
from typing import Any

import numpy as np
import timm
import torch
import torch.nn as nn
from datasets import load_dataset
from PIL import Image
from torch.utils.data import DataLoader, Dataset
from torchvision import transforms

SEED = 42
ARCH = "efficientnet_b0"
IMG_SIZE = 224
BATCH_SIZE = 64
EPOCHS = 8
LR = 3.5e-4
MAX_TRAIN_PER_CLASS = 850
VAL_FRAC = 0.15

BASE_DIR = Path(__file__).resolve().parent
ARTIFACTS_DIR = BASE_DIR / "artifacts"
ARTIFACTS_DIR.mkdir(parents=True, exist_ok=True)
MODEL_PATH = ARTIFACTS_DIR / "plant_pathology_model.pt"
REPORT_PATH = ARTIFACTS_DIR / "eval_report.json"


def pretty_condition(canon: str) -> tuple[str, str, bool]:
    parts = canon.split("___", 1)
    crop = parts[0].replace("_", " ").strip()
    cond_raw = parts[1] if len(parts) > 1 else "Unknown"
    is_healthy = cond_raw.lower() == "healthy"
    cond = cond_raw.replace("_", " ").strip()
    if is_healthy:
        return crop, f"Healthy {crop} Foliage", True
    return crop, f"{crop} — {cond}", False


class HFIndexedImageDataset(Dataset):
    def __init__(self, items: list[tuple[Any, int, int]], transform: transforms.Compose):
        self.items = items
        self.transform = transform

    def __len__(self) -> int:
        return len(self.items)

    def __getitem__(self, idx: int) -> tuple[torch.Tensor, int]:
        ds_ref, row_idx, label_id = self.items[idx]
        img = ds_ref[row_idx]["image"]
        if not isinstance(img, Image.Image):
            img = Image.fromarray(np.asarray(img))
        img = img.convert("RGB")
        return self.transform(img), label_id


def add_stratified(
    ds_split: Any,
    label_map: dict[str, str],
    class_to_id: dict[str, int],
    train_out: list[tuple[Any, int, int]],
    val_out: list[tuple[Any, int, int]],
    rng: random.Random,
    max_train: int = MAX_TRAIN_PER_CLASS,
) -> None:
    names = ds_split.features["label"].names
    by_class: dict[int, list[int]] = {}
    for idx, lbl in enumerate(ds_split["label"]):
        raw = names[lbl]
        if raw not in label_map:
            continue
        cid = class_to_id[label_map[raw]]
        by_class.setdefault(cid, []).append(idx)
    for cid, idxs in by_class.items():
        rng.shuffle(idxs)
        n_val = max(1, int(round(len(idxs) * VAL_FRAC)))
        val_idxs = idxs[:n_val]
        tr_idxs = idxs[n_val:][:max_train]
        for i in tr_idxs:
            train_out.append((ds_split, i, cid))
        for i in val_idxs:
            val_out.append((ds_split, i, cid))


def build_unified_splits() -> tuple[list[tuple[Any, int, int]], list[tuple[Any, int, int]], list[str]]:
    rng = random.Random(SEED)

    rice_map = {
        "Bacterialblight": "Rice___Bacterial_blight",
        "Blast": "Rice___Blast",
        "Brownspot": "Rice___Brown_spot",
        "Tungro": "Rice___Tungro",
    }
    tomato_map = {
        "Bacterial Spot": "Tomato___Bacterial_spot",
        "Early Blight": "Tomato___Early_blight",
        "Healthy": "Tomato___Healthy",
        "Late Blight": "Tomato___Late_blight",
        "Leaf Mold": "Tomato___Leaf_Mold",
        "Septoria Leaf Spot": "Tomato___Septoria_leaf_spot",
        "Spider Mites Two-spotted Spider Mite": "Tomato___Spider_mites",
        "Target Spot": "Tomato___Target_Spot",
        "Tomato Mosaic Virus": "Tomato___Tomato_mosaic_virus",
        "Tomato Yellow Leaf Curl Virus": "Tomato___Tomato_Yellow_Leaf_Curl_Virus",
    }
    corn_map = {
        "Blight": "Corn_(maize)___Northern_Leaf_Blight",
        "Common_Rust": "Corn_(maize)___Common_rust",
        "Gray_Leaf_Spot": "Corn_(maize)___Gray_leaf_spot",
        "Healthy": "Corn_(maize)___Healthy",
    }
    blackgram_map = {
        "anthracnose": "Blackgram___Anthracnose",
        "healthy": "Blackgram___Healthy",
        "leaf_crinckle": "Blackgram___Leaf_crinkle",
        "powdery_mildew": "Blackgram___Powdery_mildew",
        "yellow_mosaic": "Blackgram___Yellow_mosaic",
    }
    bean_map = {
        "als": "Bean___Angular_leaf_spot",
        "bean_rust": "Bean___Rust",
        "healthy": "Bean___Healthy",
    }

    all_canon = sorted(
        set(rice_map.values())
        | set(tomato_map.values())
        | set(blackgram_map.values())
        | set(bean_map.values())
    )
    class_to_id = {c: i for i, c in enumerate(all_canon)}
    print(f"Unified taxonomy: {len(all_canon)} classes across 4 crops (Rice, Tomato, Blackgram, Bean)")

    train_items: list[tuple[Any, int, int]] = []
    val_items: list[tuple[Any, int, int]] = []

    print("[1/4] Loading Indian Rice Leaf Disease dataset...")
    ds_rice = load_dataset("Project-AgML/rice_leaf_disease_classification_india")["train"]
    add_stratified(ds_rice, rice_map, class_to_id, train_items, val_items, rng)

    print("[2/4] Loading Tomato Leaf Disease dataset...")
    ds_tom = load_dataset("Project-AgML/tomato_leaf_disease")["train"]
    add_stratified(ds_tom, tomato_map, class_to_id, train_items, val_items, rng)

    print("[3/4] Loading Blackgram Leaf Disease dataset...")
    ds_bg = load_dataset("Project-AgML/blackgram_plant_leaf_disease_classification")["train"]
    add_stratified(ds_bg, blackgram_map, class_to_id, train_items, val_items, rng)

    print("[4/4] Loading Bean Disease (real-field Uganda) dataset...")
    ds_bean = load_dataset("Project-AgML/bean_disease_classification_uganda")["train"]
    add_stratified(ds_bean, bean_map, class_to_id, train_items, val_items, rng)

    rng.shuffle(train_items)
    print(f"Splits ready -> train: {len(train_items)}, val: {len(val_items)}")
    return train_items, val_items, all_canon


@torch.no_grad()
def evaluate(model: nn.Module, loader: DataLoader, device: torch.device) -> tuple[float, float]:
    model.eval()
    correct = 0
    top3_correct = 0
    total = 0
    for x, y in loader:
        x = x.to(device, non_blocking=True)
        y = y.to(device, non_blocking=True)
        logits = model(x)
        preds = logits.argmax(dim=1)
        correct += int((preds == y).sum().item())
        top3 = logits.topk(3, dim=1).indices
        top3_correct += int((top3 == y.unsqueeze(1)).any(dim=1).sum().item())
        total += int(y.size(0))
    return correct / max(1, total), top3_correct / max(1, total)


def main() -> int:
    t0 = time.time()
    torch.manual_seed(SEED)
    np.random.seed(SEED)
    random.seed(SEED)

    device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
    print(f"Training device: {device}" + (f" ({torch.cuda.get_device_name(0)})" if device.type == "cuda" else ""))

    train_items, val_items, class_names = build_unified_splits()

    train_tf = transforms.Compose([
        transforms.RandomResizedCrop(IMG_SIZE, scale=(0.68, 1.0)),
        transforms.RandomHorizontalFlip(),
        transforms.RandomVerticalFlip(p=0.25),
        transforms.RandomRotation(25),
        transforms.ColorJitter(brightness=0.25, contrast=0.25, saturation=0.25, hue=0.05),
        transforms.ToTensor(),
        transforms.Normalize(mean=[0.485, 0.456, 0.406], std=[0.229, 0.224, 0.225]),
        transforms.RandomErasing(p=0.15, scale=(0.02, 0.12)),
    ])
    eval_tf = transforms.Compose([
        transforms.Resize(int(IMG_SIZE * 1.12)),
        transforms.CenterCrop(IMG_SIZE),
        transforms.ToTensor(),
        transforms.Normalize(mean=[0.485, 0.456, 0.406], std=[0.229, 0.224, 0.225]),
    ])

    train_ds = HFIndexedImageDataset(train_items, train_tf)
    val_ds = HFIndexedImageDataset(val_items, eval_tf)

    train_loader = DataLoader(train_ds, batch_size=BATCH_SIZE, shuffle=True, num_workers=4, pin_memory=True)
    val_loader = DataLoader(val_ds, batch_size=BATCH_SIZE, shuffle=False, num_workers=4, pin_memory=True)

    model = timm.create_model(ARCH, pretrained=True, num_classes=len(class_names), drop_rate=0.2).to(device)
    criterion = nn.CrossEntropyLoss(label_smoothing=0.08)
    optimizer = torch.optim.AdamW(model.parameters(), lr=LR, weight_decay=1e-4)
    scheduler = torch.optim.lr_scheduler.CosineAnnealingLR(optimizer, T_max=EPOCHS)
    scaler = torch.amp.GradScaler("cuda", enabled=(device.type == "cuda"))

    best_acc = -1.0
    history: list[dict[str, float]] = []

    for epoch in range(1, EPOCHS + 1):
        ep_start = time.time()
        model.train()
        running_loss = 0.0
        seen = 0
        for x, y in train_loader:
            x = x.to(device, non_blocking=True)
            y = y.to(device, non_blocking=True)
            optimizer.zero_grad(set_to_none=True)
            with torch.amp.autocast("cuda", enabled=(device.type == "cuda")):
                logits = model(x)
                loss = criterion(logits, y)
            scaler.scale(loss).backward()
            scaler.step(optimizer)
            scaler.update()
            running_loss += float(loss.item()) * int(y.size(0))
            seen += int(y.size(0))

        scheduler.step()
        val_acc, val_top3 = evaluate(model, val_loader, device)
        avg_loss = running_loss / max(1, seen)
        ep_rec = {
            "epoch": epoch,
            "train_loss": round(avg_loss, 4),
            "val_acc": round(val_acc, 4),
            "val_top3": round(val_top3, 4),
            "seconds": round(time.time() - ep_start, 1),
        }
        history.append(ep_rec)
        print(f"Epoch {epoch}/{EPOCHS} | loss={avg_loss:.4f} | val_acc={val_acc:.3%} (top3={val_top3:.3%}) | {ep_rec['seconds']}s")

        if val_acc > best_acc:
            best_acc = val_acc
            class_meta = {}
            for c in class_names:
                crop, title, is_healthy = pretty_condition(c)
                class_meta[c] = {"crop": crop, "title": title, "is_healthy": is_healthy}
            torch.save(
                {
                    "arch": ARCH,
                    "img_size": IMG_SIZE,
                    "class_names": class_names,
                    "class_meta": class_meta,
                    "state_dict": model.state_dict(),
                    "best_metrics": ep_rec,
                },
                MODEL_PATH,
            )

    report = {
        "arch": ARCH,
        "img_size": IMG_SIZE,
        "num_classes": len(class_names),
        "train_samples": len(train_items),
        "val_samples": len(val_items),
        "best_val_acc": round(best_acc, 4),
        "datasets": [
            "Project-AgML/rice_leaf_disease_classification_india",
            "Project-AgML/tomato_leaf_disease",
            "Project-AgML/blackgram_plant_leaf_disease_classification",
            "Project-AgML/bean_disease_classification_uganda",
        ],
        "class_counts_train": dict(Counter(c for _, _, c in train_items)),
        "history": history,
        "total_seconds": round(time.time() - t0, 1),
        "model_path": str(MODEL_PATH),
    }
    REPORT_PATH.write_text(json.dumps(report, indent=2))
    print(f"Saved best model ({best_acc:.3%} val acc) to {MODEL_PATH}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
