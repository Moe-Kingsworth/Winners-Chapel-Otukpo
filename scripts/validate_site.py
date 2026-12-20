#!/usr/bin/env python3
"""Static checks for the public website and administration assets.

Run from the repository root:
    python3 scripts/validate_site.py
"""
from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path
from urllib.parse import urlparse

REQUIRED_CSS_TOKENS = [
    "--bg:#f4f1ea",
    "--card:#faf6f0",
    "--ink:#2a0c0a",
    "--muted:#7a5a55",
    "--line:#e6dccf",
    "--o:#ff7a2f",
    "--r:#d41f2b",
    '--bg:#160c0a',
    '--card:#241512',
    '--ink:#fbeee4',
    '--muted:#c4a9a0',
    '--line:#3a2520',
    "Anton",
    "Plus Jakarta Sans",
    "Space Mono",
    "Kaushan Script",
]

REQUIRED_IDS = [
    "top", "welcome", "connect", "programme", "join", "find", "prayer",
    "resources", "media", "bulletin", "ann", "hymns", "ug", "pg", "sls",
    "hl", "mode", "burger", "lang",
]

LOCAL_ATTR_RE = re.compile(r'(?:src|href)="([^"]+)"')
HREF_RE = re.compile(r'href="([^"]*)"')


def validate(root: Path) -> list[str]:
    errors: list[str] = []
    web = root / "web"
    admin = root / "admin"
    for rel in ["index.html", "styles.css", "app.js"]:
        if not (web / rel).is_file():
            errors.append(f"missing public file: web/{rel}")
    for rel in ["index.html", "admin.css", "admin.js"]:
        if not (admin / rel).is_file():
            errors.append(f"missing admin file: admin/{rel}")
    if errors:
        return errors

    html = (web / "index.html").read_text(encoding="utf-8")
    css = (web / "styles.css").read_text(encoding="utf-8")
    app_js = (web / "app.js").read_text(encoding="utf-8")

    for token in REQUIRED_CSS_TOKENS:
        if token not in css:
            errors.append(f"missing template token in web/styles.css: {token}")

    for section_id in REQUIRED_IDS:
        if f'id="{section_id}"' not in html:
            errors.append(f"missing required HTML id: {section_id}")

    if 'href="#"' in html:
        errors.append('public HTML still contains a dead href="#" link')
    if "tel:+234XXXXXXXXXX" in html:
        errors.append("placeholder telephone number remains in public HTML")
    if "<script>" in html:
        errors.append("inline script block remains in public HTML")
    if '<script type="module" src="/app.js"></script>' not in html:
        errors.append('public HTML must load /app.js as a Vite module script')
    if 'href="/styles.css"' not in html:
        errors.append("public HTML must load /styles.css")

    for match in LOCAL_ATTR_RE.finditer(html):
        target = match.group(1).strip()
        if not target or target.startswith(("#", "http://", "https://", "mailto:", "tel:", "data:", "/api/")):
            continue
        if target == "/":
            continue
        path = target.split("?", 1)[0].split("#", 1)[0]
        if path.startswith("/"):
            candidate = web / path.lstrip("/")
        else:
            candidate = web / path
        if not candidate.exists():
            errors.append(f"local asset/link target not found: {target}")

    for match in HREF_RE.finditer(html):
        target = match.group(1)
        if target.startswith("javascript:"):
            errors.append("javascript: URL found in public HTML")

    for required in ["/api/v1/site", "/api/v1/prayer-requests", "/api/v1/testimonies",
                     "/api/v1/service-unit-interests", "/api/v1/fellowship-interests"]:
        if required not in app_js:
            errors.append(f"public app.js does not reference {required}")

    admin_html = (admin / "index.html").read_text(encoding="utf-8")
    if 'src="/admin/admin.js"' not in admin_html:
        errors.append("admin HTML must load /admin/admin.js")
    if 'href="/admin/admin.css"' not in admin_html:
        errors.append("admin HTML must load /admin/admin.css")

    # Referenced image folders requested for supplied church assets.
    for folder in ["branding", "hero", "leadership", "services", "events", "fellowship", "gallery"]:
        directory = web / "assets" / "images" / folder
        if not directory.is_dir() or not any(p.is_file() for p in directory.iterdir()):
            errors.append(f"asset directory is missing images: web/assets/images/{folder}")

    return errors


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent)
    args = parser.parse_args(argv)
    errors = validate(args.root)
    if errors:
        for error in errors:
            print(f"ERROR: {error}", file=sys.stderr)
        return 1
    print("Website asset and template-preservation checks passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
