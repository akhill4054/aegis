import argparse
import hashlib
import json
import logging
import os
import re
from concurrent.futures import ProcessPoolExecutor, as_completed
from io import BytesIO
from pathlib import Path
from typing import Any

import pymupdf
from statistics import median
from docling_core.transforms.chunker.hybrid_chunker import HybridChunker
from docling.datamodel.base_models import DocumentStream
from docling.document_converter import DocumentConverter
from docling.datamodel.base_models import DocumentStream, InputFormat
from docling.datamodel.pipeline_options import (
    OcrMacOptions,
    PdfPipelineOptions,
    RapidOcrOptions,
    TableFormerMode,
    TableStructureOptions,
)

from docling.document_converter import DocumentConverter, PdfFormatOption

OUT_INPUT_DIR = Path(__file__).resolve().parent / "output"

# Heuristic patterns for extracting policy/clause/circular codes from headings or text
_POLICY_CODE_PATTERNS = [
    re.compile(
        r"\b(?:RBI|SEBI|IRDAI|Master\s+Direction|Circular)[\s/\-:]*[A-Z0-9./\-]{4,}\b",
        re.IGNORECASE,
    ),
    re.compile(
        r"\b(?:Policy|Clause|Section|Sec\.|Rule|Para|Paragraph|Chapter)\s+[A-Z0-9]+(?:\.[A-Z0-9]+)*(?:\([a-z0-9]+\))*\b",
        re.IGNORECASE,
    ),
    re.compile(r"^\s*(\d+(?:\.\d+)+(?:\([a-z0-9]+\))?)\b"),  # e.g. "2.1.4" or "14.2(a)"
]

_LEADING_CLAUSE_RE = re.compile(
    r"^\s*(\d+[A-Z]?(?:\.\d+)*(?:\([a-z0-9]+\))?)\s*[\.\):]?\s+",
    re.IGNORECASE,
)

# Lazily initialized per process so spawning workers does not load models in the parent process.
_converter: DocumentConverter | None = None
_chunker: HybridChunker | None = None


def _get_converter() -> DocumentConverter:
    global _converter
    if _converter is None:
        pipeline_options = PdfPipelineOptions(
            do_ocr=True,
            # Option A (macOS native - requires `pip install ocrmac`):
            ocr_options=OcrMacOptions(),
            # Option B (cross-platform - requires `pip install onnxruntime`):
            # ocr_options=RapidOcrOptions(backend="onnxruntime"),
            do_table_structure=True,
            table_structure_options=TableStructureOptions(
                mode=TableFormerMode.ACCURATE,
                do_cell_matching=True,
            ),
        )
        _converter = DocumentConverter(
            format_options={
                InputFormat.PDF: PdfFormatOption(pipeline_options=pipeline_options)
            }
        )
    return _converter


def _get_chunker() -> HybridChunker:
    global _chunker
    if _chunker is None:
        _chunker = HybridChunker(merge_peers=True)
    return _chunker


def is_junk_text(content: str) -> bool:
    """Guard from the blog: reject binary-as-text (>2% control chars or null bytes)."""
    if "\x00" in content:
        return True
    control = sum(1 for c in content if ord(c) < 32 and c not in "\n\r\t")
    return len(content) > 0 and (control / len(content)) > 0.02


def extract_policy_code(
    section: str | None,
    subsection: str | None,
    text: str,
    headings: list[str] | None = None,
) -> str | None:
    """
    Build a structured policy/clause code from section, subsection, and leading clause number
    (e.g., 'Chapter VII > 46' or 'Chapter VI > 45').
    """
    parts: list[str] = []

    if section:
        parts.append(section.strip())

    # Pull a compact code from subsection (e.g. "45. Simplified KYC..." -> "45", "A. Enhanced..." -> "A")
    sub_clause = None
    if subsection:
        m = _LEADING_CLAUSE_RE.match(subsection)
        if m:
            sub_clause = m.group(1)
            parts.append(sub_clause)
        else:
            parts.append(subsection.strip())

    # Check if the chunk text itself starts with a clause/para number (e.g. "46." or "(a)")
    # Strip the section header line if it was prepended at the start of the chunk
    body_start = (
        text.split("\n", 1)[-1] if section and text.startswith(section) else text
    )
    m_text = _LEADING_CLAUSE_RE.match(body_start)
    if m_text:
        clause = m_text.group(1)
        if clause != sub_clause:
            parts.append(clause)

    if parts:
        return " > ".join(parts)

    # Fallback: regex search on headings / opening text if no hierarchy was found
    for target in list(reversed(headings or [])) + [text[:200]]:
        for pattern in _POLICY_CODE_PATTERNS:
            match = pattern.search(target)
            if match:
                return match.group(0).strip()
    return None


def extract_visual_headings(file_bytes: bytes) -> dict[int, list[dict[str, Any]]]:
    """
    Extract a layout-agnostic heading map {page_no: [{level, text, subtitle}]} using PyMuPDF.
    Level 1 = BIG or (BOLD + CENTER) at >= body_size (consecutive lines merged into section + subtitle).
    Level 2 = BOLD (left-aligned) at >= body_size.
    """
    pdf = pymupdf.open(stream=file_bytes, filetype="pdf")
    raw_lines: list[tuple[int, float, float, bool, bool, str]] = []
    sizes: list[float] = []

    for page_idx, page in enumerate(pdf):  # type: ignore
        pw = page.rect.width
        for block in page.get_text("dict")["blocks"]:
            for line in block.get("lines", []):
                spans = [s for s in line["spans"] if s["text"].strip()]
                if not spans:
                    continue
                text = " ".join(s["text"].strip() for s in spans)
                size = round(max(s["size"] for s in spans), 1)
                is_bold = any(
                    (s["flags"] & 16) or "bold" in s["font"].lower() for s in spans
                )
                x0, y0, x1, _ = line["bbox"]
                is_centered = (
                    abs(((x0 + x1) / 2) - (pw / 2)) < pw * 0.08
                    and (x1 - x0) < pw * 0.75
                )
                sizes.append(size)
                raw_lines.append((page_idx + 1, y0, size, is_bold, is_centered, text))

    pdf.close()
    if not sizes:
        return {}

    body_size = median(sizes)
    by_page: dict[int, list[dict[str, Any]]] = {}

    for page_no, y0, size, is_bold, is_centered, text in raw_lines:
        # Filter out footnotes/web chrome (< body_size) and long body paragraphs
        if size < body_size - 0.1 or len(text) > 140:
            continue
        # Skip standalone numbers (e.g. "24.", "40.")
        if re.fullmatch(r"\d+[A-Z]?\.?", text):
            continue

        is_l1 = (size > body_size + 0.5) or (is_bold and is_centered)
        is_l2 = is_bold and not is_centered

        if not (is_l1 or is_l2):
            continue

        page_list = by_page.setdefault(page_no, [])

        # Merge consecutive L1 lines that are vertically close (e.g. "Chapter VII" + "Record Management")
        if (
            is_l1
            and page_list
            and page_list[-1]["level"] == 1
            and (y0 - page_list[-1]["y0"]) < size * 2.5
        ):
            prev = page_list[-1]
            prev["subtitle"] = (
                f"{prev['subtitle']} {text}".strip() if prev["subtitle"] else text
            )
            prev["full_text"] = f"{prev['text']} {prev['subtitle']}"
            prev["y0"] = y0
        elif is_l1:
            page_list.append(
                {
                    "level": 1,
                    "text": text,
                    "subtitle": None,
                    "full_text": text,
                    "y0": y0,
                }
            )
        elif is_l2:
            page_list.append(
                {
                    "level": 2,
                    "text": text,
                    "subtitle": None,
                    "full_text": text,
                    "y0": y0,
                }
            )

    return by_page


def extract_pages(chunk: Any) -> list[int]:
    """Extract sorted unique 1-indexed page numbers from Docling provenance metadata."""
    pages: set[int] = set()
    doc_items = getattr(chunk.meta, "doc_items", None) or []
    for item in doc_items:
        for prov in getattr(item, "prov", None) or []:
            page_no = getattr(prov, "page_no", None)
            if page_no is not None:
                pages.add(int(page_no))
    return sorted(pages)


def parse_hierarchy(headings: list[str]) -> dict[str, str | None]:
    """
    Map Docling's heading breadcrumb list into section, subsection, and title.
    - 1 heading:  title = h[0]
    - 2 headings: section = h[0], title = h[1]
    - 3+ headings: section = h[0], subsection = h[1:-1], title = h[-1]
    """
    clean = [h.strip() for h in headings if h and h.strip()]
    if not clean:
        return {"section": None, "subsection": None, "title": None}
    if len(clean) == 1:
        return {"section": None, "subsection": None, "title": clean[0]}
    if len(clean) == 2:
        return {"section": clean[0], "subsection": None, "title": clean[1]}

    return {
        "section": clean[0],
        "subsection": " > ".join(clean[1:-1]),
        "title": clean[-1],
    }


def parse_and_chunk_pdf(pdf_path: str | Path, output_dir: str | Path) -> dict[str, Any]:
    """
    Parse a PDF with Docling, use PyMuPDF visual headings to split merged section
    boundaries and assign accurate page/title/section/subtitle/subsection metadata.
    """
    pdf_path = Path(pdf_path).resolve()
    out_dir = Path(output_dir).resolve()
    out_dir.mkdir(parents=True, exist_ok=True)

    file_bytes = pdf_path.read_bytes()
    content_sha256 = hashlib.sha256(file_bytes).hexdigest()
    document_code = pdf_path.stem

    # 1. Extract visual heading map via PyMuPDF + parse via Docling
    visual_headings = extract_visual_headings(file_bytes)
    stream = DocumentStream(name=document_code, stream=BytesIO(file_bytes))
    doc = _get_converter().convert(stream).document

    # 1b. Write parsed document to Markdown in the same output directory
    md_path = out_dir / f"{pdf_path.stem}.md"
    md_path.write_text(doc.export_to_markdown(), encoding="utf-8")

    # 2. Extract document-level metadata
    origin = getattr(doc, "origin", None)
    pages_dict = getattr(doc, "pages", None) or {}
    doc_title = getattr(doc, "name", None) or pdf_path.stem

    doc_metadata = {
        "document_code": document_code,
        "title": doc_title,
        "file_path": str(pdf_path),
        "file_size_bytes": len(file_bytes),
        "content_sha256": content_sha256,
        "mimetype": (
            getattr(origin, "mimetype", "application/pdf")
            if origin
            else "application/pdf"
        ),
        "total_pages": len(pages_dict),
    }

    # 3. Chunk & contextualize with visual-heading boundary splitting
    chunker = _get_chunker()
    chunks: list[dict[str, Any]] = []

    current_section: str | None = None
    current_subtitle: str | None = None
    current_subsection: str | None = None

    pending_prefix: str = ""
    pending_l1: dict[str, Any] | None = None

    for chunk in chunker.chunk(dl_doc=doc):
        text = chunker.contextualize(chunk=chunk)
        if not text.strip() or is_junk_text(text):
            continue

        if pending_l1 is not None:
            current_section = pending_l1["text"]
            current_subtitle = pending_l1["subtitle"]
            current_subsection = None
            pending_l1 = None
        if pending_prefix:
            text = f"{pending_prefix}\n{text}"
            pending_prefix = ""

        headings = [
            h.strip()
            for h in (getattr(chunk.meta, "headings", None) or [])
            if h and h.strip()
        ]
        pages = extract_pages(chunk)

        # Gather visual headings on this chunk's page(s)
        page_candidates = [h for p in pages for h in visual_headings.get(p, [])]

        # Check if any Level 1 visual heading appears inside this chunk's text
        matched_l1 = None
        split_pos = -1
        for h in page_candidates:
            if h["level"] != 1:
                continue
            # Match either the combined "Chapter VII Record Management" or just "Chapter VII"
            for probe in (h["full_text"], h["text"]):
                pos = text.find(probe)
                if pos != -1:
                    matched_l1 = h
                    split_pos = pos
                    break
            if matched_l1:
                break

        if matched_l1 is not None:
            before = text[:split_pos].strip()
            after = text[split_pos:].strip()
            if before:
                # Section header was merged onto the end of the previous section's chunk
                text = before
                pending_prefix = after
                pending_l1 = matched_l1
            else:
                # Section header is at the start of this chunk
                current_section = matched_l1["text"]
                current_subtitle = matched_l1["subtitle"]
                current_subsection = None

        # Update subsection from any Level 2 visual heading present in the kept `text`
        for h in page_candidates:
            if h["level"] == 2 and h["text"] in text:
                current_subsection = h["text"]

        title = (
            f"{current_section} - {current_subtitle}"
            if current_section and current_subtitle
            else (current_section or doc_title)
        )
        policy_code = extract_policy_code(
            section=current_section,
            subsection=current_subsection,
            text=text,
            headings=headings,
        )
        doc_items = getattr(chunk.meta, "doc_items", None) or []
        item_labels = sorted(
            {
                str(getattr(it, "label", ""))
                for it in doc_items
                if getattr(it, "label", None)
            }
        )

        chunk_idx = len(chunks)
        chunk_record = {
            "content": text,
            "metadata": {
                "chunk_id": f"{document_code}#chunk{chunk_idx:04d}",
                "chunk_index": chunk_idx,
                "document_code": document_code,
                "policy_code": policy_code,
                "page": pages[0] if len(pages) == 1 else pages,
                "pages": pages,
                "title": title,
                "section": current_section,
                "subtitle": current_subtitle,
                "subsection": current_subsection,
                "headings": headings,
                "element_types": item_labels,
            },
        }
        chunks.append(chunk_record)

    doc_metadata["total_chunks"] = len(chunks)

    # 4. Write JSON and JSONL output in the output directory
    save_chunks_as_text(chunks, out_dir, pdf_path.stem)
    json_path = out_dir / "docs" / f"{pdf_path.stem}.json"
    json_path.parent.mkdir(parents=True, exist_ok=True)
    with json_path.open("w", encoding="utf-8") as f:
        record = {"document_code": document_code, "metadata": doc_metadata}
        f.write(json.dumps(record, ensure_ascii=False) + "\n")

    jsonl_path = out_dir / "chunks" / f"{pdf_path.stem}.jsonl"
    jsonl_path.parent.mkdir(parents=True, exist_ok=True)
    with jsonl_path.open("w", encoding="utf-8") as f:
        for record in chunks:
            f.write(json.dumps(record, ensure_ascii=False) + "\n")

    return {
        "document_code": document_code,
        "metadata": doc_metadata,
        "output_jsonl": str(jsonl_path),
        "chunks": chunks,
    }


def save_chunks_as_text(
    chunks: list[dict[str, Any]],
    output_dir: str | Path,
    document_code: str,
) -> Path:
    """Save chunks to a human-readable .txt file in output_dir/chunks/."""
    txt_path = Path(output_dir).resolve() / f"{document_code}.txt"
    txt_path.parent.mkdir(parents=True, exist_ok=True)

    divider = "=" * 80
    sub_divider = "-" * 80

    with txt_path.open("w", encoding="utf-8") as f:
        f.write(f"Document: {document_code} | Total Chunks: {len(chunks)}\n\n")
        for record in chunks:
            meta = record.get("metadata", {})
            content = record.get("content", "").strip()

            f.write(f"{divider}\n")
            f.write(
                f"Chunk ID    : {meta.get('chunk_id')} (index {meta.get('chunk_index')})\n"
            )
            f.write(f"Page(s)     : {meta.get('pages')}\n")
            f.write(f"Policy Code : {meta.get('policy_code')}\n")
            f.write(f"Title       : {meta.get('title')}\n")
            f.write(f"Section     : {meta.get('section')}\n")
            f.write(f"Subtitle    : {meta.get('subtitle')}\n")
            f.write(f"Subsection  : {meta.get('subsection')}\n")
            f.write(f"Elements    : {', '.join(meta.get('element_types') or [])}\n")
            f.write(f"{sub_divider}\n")
            f.write(f"{content}\n\n")

    return txt_path


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Parse and chunk PDF documents in parallel using Docling."
    )
    parser.add_argument(
        "input_dir",
        type=Path,
        help="Directory containing PDF files to process.",
    )
    parser.add_argument(
        "--output-dir",
        type=Path,
        default=OUT_INPUT_DIR,
        help=f"Output directory for parsed docs and chunks (default: {OUT_INPUT_DIR}).",
    )
    return parser.parse_args()


log = logging.getLogger(__name__)


def _configure_logging() -> None:
    level_name = os.getenv("LOG_LEVEL", "INFO").strip().upper() or "INFO"
    level = getattr(logging, level_name, logging.INFO)
    logging.basicConfig(
        level=level,
        format="%(asctime)s %(levelname)s %(name)s %(message)s",
    )


def main() -> int:
    _configure_logging()
    args = parse_args()
    input_dir = args.input_dir.resolve()
    output_dir = args.output_dir.resolve()

    if not input_dir.exists() or not input_dir.is_dir():
        log.error("Input directory does not exist or is not a directory: %s", input_dir)
        return 1

    pdf_files = sorted(
        path
        for path in input_dir.iterdir()
        if path.is_file() and path.suffix.lower() == ".pdf"
    )

    log.info(
        "Starting document preparation input_dir=%s output_dir=%s",
        input_dir,
        output_dir,
    )

    if not pdf_files:
        log.warning("No PDF files found in %s", input_dir)
        return 0

    cpu_cores = os.cpu_count() or 1
    max_workers = min(len(pdf_files), cpu_cores)
    log.info(
        "Discovered %d PDF file(s); processing with %d worker process(es) (cpu_cores=%d)",
        len(pdf_files),
        max_workers,
        cpu_cores,
    )

    succeeded = 0
    failed = 0
    with ProcessPoolExecutor(max_workers=max_workers) as executor:
        future_to_path = {
            executor.submit(parse_and_chunk_pdf, path, output_dir): path
            for path in pdf_files
        }
        for future in as_completed(future_to_path):
            path = future_to_path[future]
            try:
                result = future.result()
            except Exception:
                failed += 1
                log.exception("Failed processing %s", path.name)
                continue

            succeeded += 1
            log.info(
                "Finished processing %s document_code=%s chunks=%d output_jsonl=%s",
                path.name,
                result["document_code"],
                len(result["chunks"]),
                result["output_jsonl"],
            )
            log.debug(
                "Document metadata for %s: %s",
                path.name,
                json.dumps(result["metadata"]),
            )

    log.info("Document preparation complete: succeeded=%d failed=%d", succeeded, failed)
    return 1 if failed > 0 else 0


if __name__ == "__main__":
    raise SystemExit(main())
