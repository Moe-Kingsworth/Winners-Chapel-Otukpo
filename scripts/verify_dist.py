#!/usr/bin/env python3
"""Verify the generated Vite `dist/` directory is complete and deployable.

Run after `npm run build`:
    python3 scripts/verify_dist.py
"""
from __future__ import annotations

import argparse
import re
import sys
from html.parser import HTMLParser
from pathlib import Path

REQUIRED_IMAGES = [
    "assets/images/branding/church-logo.png",
    "assets/images/hero/hall-sepia-wide.jpg",
    "assets/images/hero/screen-magenta-back.jpg",
    "assets/images/hero/congregation-red-stage.jpg",
    "assets/images/leadership/theme-bishop.jpg",
    "assets/images/services/hall-crowd-pulpit.jpg",
    "assets/images/services/ministering-red-clean.jpg",
    "assets/images/services/open-arms-blue.jpg",
    "assets/images/events/banquet-stage.jpg",
    "assets/images/events/shiloh-2026-top.webp",
    "assets/images/events/shiloh-2026-banner-3.webp",
    "assets/images/fellowship/portrait-blue.jpg",
    "assets/images/fellowship/portrait-magenta-walk.jpg",
    "assets/images/fellowship/ministering-red.jpg",
    "assets/images/gallery/gallery-04.jpg",
    "assets/images/gallery/global-network.png",
]

REQUIRED_CSS_TOKENS = [
    "--bg:#f4f1ea", "--card:#faf6f0", "--ink:#2a0c0a", "--muted:#7a5a55",
    "--line:#e6dccf", "--o:#ff7a2f", "--r:#d41f2b",
]


class AssetRefs(HTMLParser):
    def __init__(self) -> None:
        super().__init__()
        self.scripts: list[tuple[str, str]] = []
        self.links: list[str] = []
        self.images: list[str] = []

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        values = dict(attrs)
        if tag == "script" and values.get("src"):
            self.scripts.append((values.get("type") or "", values["src"] or ""))
        elif tag == "link" and values.get("rel") == "stylesheet" and values.get("href"):
            self.links.append(values["href"] or "")
        elif tag == "img" and values.get("src"):
            self.images.append(values["src"] or "")


def local_path(dist: Path, ref: str) -> Path | None:
    if not ref or ref.startswith(("http://", "https://", "//", "data:", "mailto:", "tel:", "#")):
        return None
    clean = ref.split("?", 1)[0].split("#", 1)[0]
    if not clean.startswith("/"):
        return None
    return dist / clean.lstrip("/")


def verify(dist: Path) -> list[str]:
    errors: list[str] = []
    index = dist / "index.html"
    if not index.is_file() or index.stat().st_size == 0:
        return [f"missing or empty built page: {index}"]
    html = index.read_text(encoding="utf-8")

    parser = AssetRefs()
    parser.feed(html)

    if f'id="welcome"' not in html:
        errors.append("built index.html is missing the hero section")
    slide_count = len(re.findall(r'<div class="sl s\d+', html))
    if slide_count < 3:
        errors.append(f"built index.html has {slide_count} hero slides, expected 3")
    for required_id in ["programme", "bulletin", "ann", "hymns", "track", "curve", "ug", "pg", "sls", "hl"]:
        if f'id="{required_id}"' not in html:
            errors.append(f"built index.html is missing #{required_id}")

    module_scripts = [(t, src) for t, src in parser.scripts if t == "module"]
    if not module_scripts:
        errors.append("built index.html has no type=module script tag")
    if not parser.scripts:
        errors.append("built index.html has no script tags")

    js_refs: list[Path] = []
    for script_type, src in parser.scripts:
        target = local_path(dist, src)
        if target is None:
            continue
        if not target.is_file() or target.stat().st_size == 0:
            errors.append(f"built script reference is missing: {src}")
        elif target.suffix == ".js":
            js_refs.append(target)
    if not js_refs:
        errors.append("built output has no local JavaScript bundle")

    css_refs: list[Path] = []
    for href in parser.links:
        target = local_path(dist, href)
        if target is None:
            continue
        if not target.is_file() or target.stat().st_size == 0:
            errors.append(f"built stylesheet reference is missing: {href}")
        elif target.suffix == ".css":
            css_refs.append(target)
    if not css_refs:
        errors.append("built output has no local CSS bundle")

    for _, src in parser.scripts:
        target = local_path(dist, src)
        if target is not None and target.suffix == ".js" and "app.js" in target.name:
            errors.append(f"built index.html still references unbundled script: {src}")
    for img in parser.images:
        target = local_path(dist, img)
        if target is not None and not target.is_file():
            errors.append(f"built image reference is missing: {img}")

    if js_refs:
        js = "\n".join(p.read_text(encoding="utf-8") for p in js_refs)
        if "api/v1/site" not in js:
            errors.append("bundled JavaScript does not call the public site API")
        if "Unable to load church content" not in js:
            errors.append("bundled JavaScript does not contain API-failure fallback handling")
        if "Pause slideshow" not in js:
            errors.append("bundled JavaScript does not contain hero slider controls")
        if "Covenant Hour of Prayers" not in js:
            errors.append("bundled JavaScript is missing programme/fallback content")

    if css_refs:
        css = "\n".join(p.read_text(encoding="utf-8") for p in css_refs)
        for token in REQUIRED_CSS_TOKENS:
            if token not in css:
                errors.append(f"built CSS is missing template token: {token}")

    admin_index = dist / "admin" / "index.html"
    if not admin_index.is_file():
        errors.append("missing built admin page: dist/admin/index.html")
    else:
        admin_html = admin_index.read_text(encoding="utf-8")
        admin_parser = AssetRefs()
        admin_parser.feed(admin_html)
        for ref in [src for _, src in admin_parser.scripts] + admin_parser.links + admin_parser.images:
            target = local_path(dist, ref)
            if target is not None and not target.is_file():
                errors.append(f"admin asset reference is missing from dist: {ref}")
        for required in ["dist/admin/admin.js", "dist/admin/admin.css"]:
            path = dist / required.split("/", 1)[1]
            if not path.is_file() or path.stat().st_size == 0:
                errors.append(f"missing built admin asset: {required}")

    for rel in REQUIRED_IMAGES:
        path = dist / rel
        if not path.is_file() or path.stat().st_size == 0:
            errors.append(f"missing copied public image in dist: {rel}")

    return errors


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dist", type=Path, default=Path("dist"))
    args = parser.parse_args(argv)
    errors = verify(args.dist)
    if errors:
        for error in errors:
            print(f"ERROR: {error}", file=sys.stderr)
        return 1
    print("Vite production build verification passed.")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
