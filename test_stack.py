#!/usr/bin/env python3
"""Run read-only smoke checks against a running Verdant stack."""

import argparse
import json
import os
from urllib.error import URLError
from urllib.request import Request, urlopen


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--web-url", default="http://127.0.0.1:3000")
    parser.add_argument("--ml-url", default="http://127.0.0.1:8005")
    args = parser.parse_args()
    web = args.web_url.rstrip("/")
    ml = args.ml_url.rstrip("/")
    token = os.getenv("VERDANT_TEST_TOKEN")
    checks = [(web, path, None, None) for path in ("/login", "/manifest.webmanifest", "/sw.js")]
    checks.extend([
        (web, "/api/v1/health/ready", None, None),
        (ml, "/health", None, "model_loaded"),
    ])
    if token:
        checks.extend((web, f"/api/v1/{path}", token, None) for path in (
            "auth/me", "dashboard/summary", "dashboard/alerts",
            "irrigation/schedule", "analytics/water-usage",
        ))

    failed = False
    for base, path, bearer, expected_flag in checks:
        headers = {"Authorization": f"Bearer {bearer}"} if bearer else {}
        try:
            with urlopen(Request(base + path, headers=headers), timeout=12) as response:
                if expected_flag and json.load(response).get(expected_flag) is not True:
                    raise ValueError(f"{expected_flag} was false or absent")
                print(f"PASS {response.status} {base}{path}")
        except (URLError, TimeoutError, ValueError) as error:
            print(f"FAIL {base}{path} ({error})")
            failed = True

    if not token:
        print("Set VERDANT_TEST_TOKEN to include authenticated checks.")
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
