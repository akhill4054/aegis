import sys
from statistics import median
import fitz  # PyMuPDF

doc = fitz.open(sys.argv[1])

# 1. Check embedded PDF bookmarks / Table of Contents
toc = doc.get_toc()
print(f"=== Embedded TOC entries: {len(toc)} ===")
for level, title, page in toc[:15]:
    print(f"  L{level} | p.{page:<3} | {title}")

# 2. Sample visual signals (bold, centered, larger font) on first 15 pages
sizes = []
candidates = []
for page_idx in range(min(15, len(doc))):
    page = doc[page_idx]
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
            x0, _, x1, _ = line["bbox"]
            is_centered = (
                abs(((x0 + x1) / 2) - (pw / 2)) < pw * 0.08 and (x1 - x0) < pw * 0.7
            )
            sizes.append(size)
            candidates.append((page_idx + 1, size, is_bold, is_centered, text))

body_size = median(sizes) if sizes else 0
print(f"\n=== Median body font size: {body_size} ===")
print("=== Candidate headings (bold, centered, or larger than body) ===")
for page, size, is_bold, is_centered, text in candidates:
    if len(text) <= 120 and (size > body_size + 0.5 or is_bold or is_centered):
        tags = [
            t
            for t, flag in [
                ("BIG", size > body_size + 0.5),
                ("BOLD", is_bold),
                ("CENTER", is_centered),
            ]
            if flag
        ]
        print(f"  p.{page:<3} | {size:<4} | {','.join(tags):<15} | {text}")
