from __future__ import annotations

import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts"))

import convert_hymn_docx  # noqa: E402
import validate_site  # noqa: E402


def test_validate_site_passes_for_repository() -> None:
    assert validate_site.validate(ROOT) == []


def test_validate_site_reports_missing_public_files(tmp_path: Path) -> None:
    errors = validate_site.validate(tmp_path)
    assert any("web/index.html" in error for error in errors)
    assert any("admin/admin.js" in error for error in errors)


def test_parse_hymn_paragraphs() -> None:
    paragraphs = [
        "I AM SO GLAD THAT OUR FATHER IN HEAVEN",
        "Verse 1",
        "Line one,",
        "Line two.",
        "Refrain",
        "Refrain line one,",
        "Refrain line two.",
        "Verse 2",
        "Second verse line.",
        "Refrain",
        "Refrain line one,",
        "Refrain line two.",
    ]
    parsed = convert_hymn_docx.parse_hymn(paragraphs, 1)
    assert parsed["number"] == 1
    assert parsed["verses"] == ["Line one,\nLine two.", "Second verse line."]
    assert parsed["refrain"] == "Refrain line one,\nRefrain line two."


def test_extract_paragraphs_from_docx(tmp_path: Path) -> None:
    docx = tmp_path / "hymn.docx"
    xml = """<?xml version="1.0" encoding="UTF-8"?>
    <w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
      <w:body>
        <w:p><w:r><w:t>I AM SO GLAD</w:t></w:r></w:p>
        <w:p><w:r><w:t>Verse 1</w:t></w:r></w:p>
        <w:p><w:r><w:t>First line.</w:t></w:r></w:p>
      </w:body>
    </w:document>
    """
    with zipfile.ZipFile(docx, "w") as archive:
        archive.writestr("word/document.xml", xml)
    paragraphs = convert_hymn_docx.extract_paragraphs(docx)
    assert paragraphs == ["I AM SO GLAD", "Verse 1", "First line."]
