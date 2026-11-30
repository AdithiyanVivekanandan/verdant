"""Multi-format agricultural document parsers (JSON, CSV, HTML with tables, PDF + OCR fallback)."""

import csv
import io
import json
import re
import shutil
import subprocess
import tempfile
from pathlib import Path
from typing import Any, Dict, List

from bs4 import BeautifulSoup


def clean_whitespace(text: str) -> str:
    text = re.sub(r"[ \t]+", " ", text or "")
    text = re.sub(r"\n{3,}", "\n\n", text)
    return text.strip()


def parse_html(html_text: str) -> str:
    soup = BeautifulSoup(html_text or "", "html.parser")
    for tag in soup(["script", "style", "nav", "footer", "header", "noscript"]):
        tag.decompose()

    blocks: List[str] = []
    # Extract HTML tables explicitly into clean pipe-delimited rows
    for table in soup.find_all("table"):
        rows_txt: List[str] = []
        for tr in table.find_all("tr"):
            cells = [clean_whitespace(c.get_text(" ", strip=True)) for c in tr.find_all(["th", "td"])]
            cells = [c for c in cells if c]
            if cells:
                rows_txt.append(" | ".join(cells))
        if rows_txt:
            blocks.append("Table:\n" + "\n".join(rows_txt))
        table.decompose()

    for el in soup.find_all(["h1", "h2", "h3", "h4", "p", "li"]):
        txt = clean_whitespace(el.get_text(" ", strip=True))
        if len(txt) >= 15:
            blocks.append(txt)

    if not blocks:
        blocks.append(clean_whitespace(soup.get_text("\n", strip=True)))
    return clean_whitespace("\n\n".join(blocks))


def parse_csv(csv_text: str) -> List[Dict[str, str]]:
    reader = csv.DictReader(io.StringIO(csv_text or ""))
    return [{k.strip(): clean_whitespace(v or "") for k, v in row.items() if k} for row in reader]


def parse_pdf(path: Path, enable_ocr: bool = True) -> str:
    pdftotext = shutil.which("pdftotext")
    text = ""
    if pdftotext:
        res = subprocess.run([pdftotext, "-layout", str(path), "-"], capture_output=True, text=True, check=False)
        if res.returncode == 0:
            text = clean_whitespace(res.stdout)

    if len(text) >= 80 or not enable_ocr:
        return text

    pdftoppm = shutil.which("pdftoppm")
    tesseract = shutil.which("tesseract")
    if not (pdftoppm and tesseract):
        return text

    ocr_pages: List[str] = []
    with tempfile.TemporaryDirectory() as tmpdir:
        prefix = str(Path(tmpdir) / "page")
        subprocess.run([pdftoppm, "-png", "-r", "200", str(path), prefix], capture_output=True, check=False)
        for img in sorted(Path(tmpdir).glob("page-*.png")):
            ocr_res = subprocess.run([tesseract, str(img), "stdout"], capture_output=True, text=True, check=False)
            if ocr_res.returncode == 0 and ocr_res.stdout.strip():
                ocr_pages.append(clean_whitespace(ocr_res.stdout))
    return clean_whitespace("\n\n".join(ocr_pages)) if ocr_pages else text


def parse_json_payload(raw_text: str) -> Any:
    return json.loads(raw_text)


def chunk_text(text: str, max_chars: int = 460, overlap: int = 60) -> List[str]:
    text = clean_whitespace(text)
    if not text:
        return []
    if len(text) <= max_chars:
        return [text]

    sentences = re.split(r"(?<=[.!?])\s+|\n+", text)
    chunks: List[str] = []
    current = ""

    for sent in sentences:
        sent = sent.strip()
        if not sent:
            continue
        if len(current) + len(sent) + 1 <= max_chars:
            current = f"{current} {sent}".strip() if current else sent
        else:
            if current:
                chunks.append(current)
                tail = current[-overlap:] if overlap > 0 and len(current) > overlap else ""
                current = f"{tail} {sent}".strip() if tail else sent
            else:
                # Single long segment split safely on word boundary
                for start in range(0, len(sent), max_chars - overlap):
                    chunks.append(sent[start : start + max_chars].strip())
                current = ""
    if current:
        chunks.append(current)
    return chunks
