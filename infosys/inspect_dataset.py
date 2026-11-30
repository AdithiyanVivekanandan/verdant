"""Print the structure of the Arnesano Mendeley dataset so it can be pasted into chat.

Usage:
    pip install pandas
    python inspect_dataset.py "C:\\path\\to\\unzipped\\dataset" > dataset_report.txt
"""
import sys
from pathlib import Path

import pandas as pd

root = Path(sys.argv[1] if len(sys.argv) > 1 else ".")
BIG = 50 * 1024 * 1024  # files above 50 MB are only sampled

print("=== FOLDER TREE ===")
for p in sorted(root.rglob("*")):
    if p.is_file():
        print(f"{p.relative_to(root)}  ({p.stat().st_size / 1024 / 1024:.1f} MB)")

print("\n=== CSV FILES ===")
for p in sorted(root.rglob("*.csv")):
    size = p.stat().st_size
    print(f"\n--- {p.relative_to(root)} ---")
    try:
        df = pd.read_csv(p, nrows=3000 if size > BIG else None, low_memory=False)
    except Exception as exc:
        print("could not read:", exc)
        continue
    note = " (first 3000 rows only)" if size > BIG else ""
    print(f"shape: {df.shape}{note}")
    print("columns / dtype / nulls:")
    for c in df.columns:
        print(f"  {c:40s} {str(df[c].dtype):10s} nulls={int(df[c].isna().sum())}")
    print("head:")
    print(df.head(3).to_string(max_colwidth=30))
    for c in df.columns:
        if any(k in c.lower() for k in ("time", "date", "stamp")):
            t = pd.to_datetime(df[c], errors="coerce", utc=True)
            print(f"time range in '{c}': {t.min()} -> {t.max()}")
            break
    num = df.select_dtypes("number")
    if not num.empty:
        print("numeric min/max:")
        print(num.agg(["min", "max"]).T.head(25).to_string())
