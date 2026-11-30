# DATA PROVENANCE: Soil Moisture, Irrigation Actuator and Weather Dataset

## 1. Overview & Citation
* **Dataset Title:** Soil Moisture, Irrigation Actuator and Weather Dataset from a Multi-Sector Precision-Irrigation Field Trial (Arnesano, Apulia, Italy, 2025)
* **Authors:** F. Adamo, V. Colizzi, V. Dimauro, M. Guerriero, F. Lomonte
* **Publication Date:** 2026-08-07 (Mendeley Data, Version 2)
* **DOI:** `10.17632/c837v6p8ph.2`
* **License:** Creative Commons Attribution 4.0 International (CC BY 4.0)
* **Coordinates & Climate:** Arnesano, Lecce, Apulia, Italy ($40.349^\circ\text{N}, 18.082^\circ\text{E}$), Mediterranean (Csa), field trial period February–September 2025.

---

## 2. Sector Configurations
The trial monitored 5 independent agronomic sectors sharing the same meteorological boundary conditions:

| Sector | Cultivar | Substrate / Soil Context | PWP (%) | MADP (%) | FC (%) | Saturation Point (%) |
|:---:|:---|:---|:---:|:---:|:---:|:---:|
| **1** | Tomato (*Solanum lycopersicum*) | Open-field clay loam | 20.0 | 40.0 | 60.0 | 80.0 |
| **2** | Tomato (*Solanum lycopersicum*) | Open-field clay loam | 20.0 | 40.0 | 60.0 | 80.0 |
| **3** | Tomato (*Solanum lycopersicum*) | Potted coconut coir / perlite | 30.0 | 60.0 | 80.0 | 90.0 |
| **4** | Zucchini (*Cucurbita pepo*) | Raised bed sandy loam | 40.0 | 80.0 | 90.0 | 95.0 |
| **5** | Blueberry (*Vaccinium corymbosum*) | Acidic peat / potting soil | 35.0 | 70.0 | 90.0 | 95.0 |

---

## 3. Cryptographic Verification & Line Counts
All files processed from `02_processed_data` have been cryptographically verified:

| File Path | Total Lines | Verified SHA-256 Checksum |
|:---|:---:|:---|
| `irrigation_events/final_irrigation_events.csv` | 790 | `d178704cb38ea086e41dc1091c4bb87846bb316efa66ace70d35f5619a2a4381` |
| `irrigation_events/sector_statistics_report.csv` | 6 | `71e3e9856faaf1a9f458777c340147779056f507204bb6e9de7231a35c5c1fe0` |
| `merged/dataset_zone_1.csv` | 33,260 | `994ae706bf45d83bccfbc77c97977bccf44f7bef939d468d9c1458c680ed2bd3` |
| `merged/dataset_zone_2.csv` | 33,260 | `28cb63167aa3648a8b360fe33c8bcf2d54e42b33454557b4cb47ead541d0c4e5` |
| `merged/dataset_zone_3.csv` | 33,260 | `a8d198e01256660f8b43603d2df829382345c640a1d1da497f638a232c612372` |
| `merged/dataset_zone_4.csv` | 33,260 | `503952454fec2358eb99470ea74e3d7971ddb5d047b6257dbb16f96ad3d41cae` |
| `merged/dataset_zone_5.csv` | 33,260 | `c632e23027bee549e55b84d326cd27577ab92b0cf6265f3dfb5549f225e2c37c` |
| `preprocessed/dataset_zone_1_preprocessed.csv` | 9,532 | `e3c8ce709e89d1a7944bfbcfc0120a2f0166b4198cdf390efad659fd3acb9a89` |
| `preprocessed/dataset_zone_2_preprocessed.csv` | 11,930 | `7436f9d1b03da0dd4a76cf2005e9ded38881d88d6b85c7f20cf7a3dc561ee5ac` |
| `preprocessed/dataset_zone_3_preprocessed.csv` | 1,119 | `cc8b6e1e1609f5c749e0e3d05a4b5b237fc4cc79f38e1035d564ea3aabe09424` |
| `preprocessed/dataset_zone_4_preprocessed.csv` | 12,677 | `166d58fbf442a0656621923c5c47c8495a4a19ad362be9daa0b83ccbfaa3ebfe` |
| `preprocessed/dataset_zone_5_preprocessed.csv` | 11,815 | `305260f0d48a121a1f145fba772a2546df950af0aa8c74c87f526ecc3dc91f4e` |

---

## 4. Strict Column Exclusion Rules
In accordance with production parity and data hygiene standards:
1. **Unusable Probe Columns:**
   * `ec` (Electrical Conductivity) and `ph`: Excluded entirely. Probes in sectors 3 and 5 experienced electrical decoupling and sensor saturation, yielding non-physical readings ($>14$ pH, impossible conductivity spikes).
2. **Forward-Looking & Non-Time-Uniform Targets:**
   * `target_point_24h`, `target_mean_24h`, `water_vol_to_24h`, `real_moisture_delta`: Excluded. In the dataset's raw tables, these targets were constructed by shifting row indices rather than timestamps, leading to severe lookahead leakage across variable-interval dropouts.
   * Target is reconstructed strictly on the complete 10-minute uniform time grid ($144\times 10\text{ min} = 24\text{ h}$).
3. **Non-Production Atmospheric Variables:**
   * `weather_pressure`, `weather_radiation`, `soil_temperature_0-7cm`, `soil_temperature_7-18cm`: Excluded from the production inference pipeline. Smallholder Indian deployments provide temperature, humidity, rainfall, and manual/IoT moisture readings; unobservable ERA5 reanalysis fields are strictly purged to prevent distribution shifts.

---

## 5. Active Irrigation Management Window
* **Window Isolation:** Data points outside the active irrigation season (from 24 hours prior to the first actuator valve event to 24 hours after the final valve closure) are excluded from training and validation.
* **Agronomic Justification:** Once harvest is complete and irrigation ceases, soil moisture enters an uninformative, static flatline near wilting point where persistence error approaches zero artificially, skewing validation metrics and masking true dynamics.
