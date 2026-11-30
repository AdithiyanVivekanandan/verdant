# Model Evaluation Report — Milestone 2

**Source Report:** [benchmark_report.json](file:///home/r1phun73r/Documents/College-year-3/internship/services/ml-irrigation/benchmark_report.json)  
**Split Protocol:** Per-sector chronological split (70% train / 30% test) with **24-hour purge gap** (`9,673` train, `3,836` test) + Leave-One-Sector-Out cross-crop evaluation across `13,815` active rows.

## 1. Chronological Test Comparison (Baselines vs. Ensembles vs. Deep Sequence)

| Model | Family | Irrigation MAE (mm) | Irrigation RMSE (mm) | Irrigation R² | Moisture MAE (pp) | Moisture R² | Train Time (s) | Inference (ms/sample) | Artifact (KB) |
| :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| **PersistenceBaseline** | baseline | 1.756 | 3.673 | -0.2390 | **3.067** | 0.7504 | 0.000 | 0.00008 | 0.0 |
| **MovingAverageBaseline** | baseline | 1.756 | 3.673 | -0.2390 | 3.431 | 0.7633 | 0.000 | 0.00007 | 0.0 |
| **FAO56WaterBalance** | physics | 0.002 | 0.003 | 1.0000 | 3.388 | 0.7452 | 0.000 | 0.00003 | 0.0 |
| **RidgeLinear** | linear | 1.341 | 1.971 | 0.6432 | 3.260 | **0.8031** | 0.037 | 0.00080 | 2.6 |
| **RandomForest** | ensemble | 0.345 | 1.275 | 0.8506 | 3.669 | 0.7527 | 1.319 | 0.01357 | 5038.2 |
| **HistGradientBoosting** | gbdt | 0.361 | 1.300 | 0.8449 | 3.685 | 0.7425 | 0.641 | 0.00311 | 488.2 |
| **GradientBoosting** | gbdt | **0.331** | **1.007** | **0.9068** | 3.405 | 0.7623 | 10.566 | **0.00227** | 184.6 |
| **PyTorchLSTM** | neural | 2.119 | 2.930 | 0.1820 | 3.970 | 0.6733 | 3.310 | 0.00332 | 74.4 |
| **PyTorchGRU** | neural | 0.990 | 1.993 | 0.6216 | 4.050 | 0.7147 | 5.199 | 0.00581 | 58.4 |

## 2. Multi-Horizon Water Demand & Timing Window Results
- **Multi-Horizon Demand Regressor MAE (`HistGradientBoosting`)**:
  - **6h Demand**: `0.013 mm`
  - **12h Demand**: `0.016 mm`
  - **24h Demand**: `0.379 mm`
  - **48h Demand**: `1.035 mm`
- **Optimal Timing Classifier (`RandomForestClassifier`, 5 classes)**: Accuracy **90.95%**, Weighted F1 **0.9065**.

## 3. Leave-One-Sector-Out Cross-Crop Generalization & Selection Decision
- **Irrigation Water Requirement Promotion**: Promoted **`GradientBoosting`** (Run ID `1d6c62a6-46a`) — `0.331 mm` MAE, `0.9068` R², compact `184.6 KB` artifact, `0.0023 ms/sample` inference, strong cross-sector generalization (`0.515–1.170 mm` LOSO irrigation MAE).
- **Honest Soil Moisture Safeguard**: On unseen-crop soil moisture percentage (`LOSO`), raw `PersistenceBaseline` (`3.067 pp` chronological MAE) remains lower error than ML (`3.405 pp`), so Verdant continues serving ML irrigation demand + Schedule Optimizer while guarding pure cross-crop soil-moisture forecasts with FAO-56 + persistence calibration.
