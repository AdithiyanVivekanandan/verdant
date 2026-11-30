#!/usr/bin/env python3
"""End-to-End Stack Verification Test for Verdant Platform."""

import urllib.request
import json
import sys

headers = {
    'Authorization': 'Bearer demo-token',
    'Content-Type': 'application/json'
}

endpoints = [
    ('GET', 'http://127.0.0.1:8004/health', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/auth/me', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/dashboard/summary', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/dashboard/fields', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/dashboard/alerts', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/fields/', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/weather/current/1', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/irrigation/schedule/today', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/analytics/water-usage', None),
    ('GET', 'http://127.0.0.1:8004/api/v1/ml/models/status', None),
    ('POST', 'http://127.0.0.1:8004/api/v1/ml/predict', json.dumps({
        'current_moisture': 35.0,
        'crop_type': 'Tomato',
        'soil_type': 'Clay Loam',
        'growth_stage': 'Vegetative',
        'area_acres': 2.0
    }).encode()),
    ('POST', 'http://127.0.0.1:8004/api/v1/copilot/chat', json.dumps({
        'message': 'Show irrigation status for North Tomato Field',
        'language': 'en'
    }).encode()),
    ('POST', 'http://127.0.0.1:5173/api/sarvam-chat', json.dumps({
        'message': 'ನನ್ನ ಹೊಲದಲ್ಲಿ ನೀರಿನ ಅಂಶ ಎಷ್ಟಿದೆ?',
        'language': 'kn'
    }).encode()),
]

failed = False
for method, url, data in endpoints:
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=12) as resp:
            print(f"[PASS] {method:4s} {url} -> {resp.status}")
    except Exception as e:
        print(f"[FAIL] {method:4s} {url} -> {e}")
        failed = True

if failed:
    sys.exit(1)
print("\nAll integration endpoints verified successfully.")
