#!/usr/bin/env python3
"""Convert a supplied hymn DOCX into JSON suitable for the church admin/seed.

Usage:
    python3 scripts/convert_hymn_docx.py "HYMN - I AM SO GLAD....docx"
"""
from __future__ import annotations

import argparse
import html
import json
import re
import sys
import zipfile
from pathlib import Path


def extract_paragraphs(docx_path: Path) -> list[str]:
    with zipfile.ZipFile(docx_path) as archive:
        xml = archive.read("word/document.xml").decode("utf-8")
    paragraphs = re.findall(r"<w:p[ >].*?</w:p>", xml, re.S)
    result: list[str] = []
    for paragraph in paragraphs:
        text = "".join(re.findall(r"<w:t[^>]*>(.*?)</w:t>", paragraph, re.S))
        text = html.unescape(text).strip()
        if text:
            result.append(text)
    return result


def parse_hymn(paragraphs: list[str], number: int = 1) -> dict:
    title = paragraphs[0] if paragraphs else "Untitled hymn"
    groups: dict[str, list[str]] = {"verse": [], "refrain": []}
    current = "verse"
    current_block: list[str] = []
    mode = "verse"

    def flush() -> None:
        nonlocal current_block
        if current_block:
            groups[current].append("\n".join(current_block))
            current_block = []

    for line in paragraphs[1:]:
        lowered = line.lower().strip()
        if re.fullmatch(r"verse\s+\d+", lowered):
            flush()
            mode = "verse"
            current = "verse"
            continue
        if lowered == "refrain":
            flush()
            mode = "refrain"
            current = "refrain"
            continue
        if mode == "refrain":
            current_block.append(line)
        else:
            current_block.append(line)
    flush()

    verses = groups["verse"]
    refrain_blocks = groups["refrain"]
    refrain = "\n\n".join(dict.fromkeys(refrain_blocks))
    return {
        "number": number,
        "title": title.title() if title.isupper() else title,
        "verses": verses,
        "refrain": refrain,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("docx", type=Path)
    parser.add_argument("--number", type=int, default=1)
    args = parser.parse_args(argv)
    paragraphs = extract_paragraphs(args.docx)
    print(json.dumps(parse_hymn(paragraphs, args.number), ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
