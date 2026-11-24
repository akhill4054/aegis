import argparse
import hashlib
import json
import os
import re
from concurrent.futures import ProcessPoolExecutor, as_completed
from io import BytesIO
from pathlib import Path
from typing import Any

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


def is_junk_text(content: str) -> bool:
    """Guard from the blog: reject binary-as-text (>2% control chars or null bytes)."""
    if "\x00" in content:
        return True
    control = sum(1 for c in content if ord(c) < 32 and c not in "\n\r\t")
    return len(content) > 0 and (control / len(content)) > 0.02


def extract_policy_code(headings: list[str], text: str) -> str | None:
    """Best-effort extraction of a policy/clause code from headings first, then chunk text."""
    search_targets = list(reversed(headings)) + [text[:300]]
    for target in search_targets:
        for pattern in _POLICY_CODE_PATTERNS:
            match = pattern.search(target)
            if match:
                return match.group(0).strip()
    return None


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
    Parse a PDF with Docling, chunk with HybridChunker, write a .jsonl file,
    and return document-level metadata + chunk records.
    """
    pdf_path = Path(pdf_path).resolve()
    out_dir = Path(output_dir).resolve()
    out_dir.mkdir(parents=True, exist_ok=True)

    file_bytes = pdf_path.read_bytes()
    content_sha256 = hashlib.sha256(file_bytes).hexdigest()
    document_code = pdf_path.stem

    # 1. Parse via Docling DocumentStream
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

    # 3. Chunk & contextualize
    chunker = _get_chunker()
    chunks: list[dict[str, Any]] = []
    for idx, chunk in enumerate(chunker.chunk(dl_doc=doc)):
        text = chunker.contextualize(chunk=chunk)
        if not text.strip() or is_junk_text(text):
            continue

        headings = list(getattr(chunk.meta, "headings", None) or [])
        pages = extract_pages(chunk)
        hierarchy = parse_hierarchy(headings)
        policy_code = extract_policy_code(headings, text)

        # Collect Docling element types present in this chunk (e.g., text, table, list_item)
        doc_items = getattr(chunk.meta, "doc_items", None) or []
        item_labels = sorted(
            {
                str(getattr(it, "label", ""))
                for it in doc_items
                if getattr(it, "label", None)
            }
        )

        chunk_record = {
            "content": text,
            "metadata": {
                "chunk_id": f"{document_code}#chunk{idx:04d}",
                "chunk_index": idx,
                "document_code": document_code,
                "policy_code": policy_code,
                "page": pages[0] if len(pages) == 1 else pages,
                "pages": pages,
                "title": hierarchy["title"],
                "section": hierarchy["section"],
                "subsection": hierarchy["subsection"],
                "headings": headings,
                "element_types": item_labels,
            },
        }
        chunks.append(chunk_record)

    doc_metadata["total_chunks"] = len(chunks)

    # 4. Write JSON and JSONL output in the output directory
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


def main() -> int:
    args = parse_args()
    input_dir = args.input_dir.resolve()
    output_dir = args.output_dir.resolve()

    if not input_dir.exists() or not input_dir.is_dir():
        print(
            f"Error: input directory does not exist or is not a directory: {input_dir}"
        )
        return 1

    pdf_files = sorted(
        path
        for path in input_dir.iterdir()
        if path.is_file() and path.suffix.lower() == ".pdf"
    )

    print(f"Input dir: {input_dir}")
    print(f"Output dir: {output_dir}")

    if not pdf_files:
        print(f"No PDF files found in {input_dir}")
        return 0

    cpu_cores = os.cpu_count() or 1
    max_workers = min(len(pdf_files), cpu_cores)
    print(
        f"Found {len(pdf_files)} PDF file(s). Processing with {max_workers} worker process(es) (CPU cores: {cpu_cores})."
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
            except Exception as exc:
                failed += 1
                print(f"Failed processing {path.name}: {exc}")
                continue

            succeeded += 1
            print(f"Finished processing {path.name}")
            print(
                json.dumps(
                    {
                        "document_code": result["document_code"],
                        "metadata": result["metadata"],
                    },
                    indent=2,
                )
            )
            print(f"Wrote {len(result['chunks'])} chunks to {result['output_jsonl']}")

    print(f"Document preparation complete: {succeeded} succeeded, {failed} failed.")
    return 1 if failed > 0 else 0


if __name__ == "__main__":
    raise SystemExit(main())
