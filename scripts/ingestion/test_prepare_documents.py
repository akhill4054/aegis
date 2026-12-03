import tempfile
import unittest
from pathlib import Path
from types import SimpleNamespace

from scripts.ingestion import prepare_documents


class TestPrepareDocumentsHelpers(unittest.TestCase):
    def test_is_junk_text(self):
        self.assertFalse(prepare_documents.is_junk_text(""))
        self.assertFalse(
            prepare_documents.is_junk_text("Normal policy text.\nNew line.")
        )
        self.assertTrue(prepare_documents.is_junk_text("bad\x00binary"))
        self.assertTrue(prepare_documents.is_junk_text("\x01\x02\x03abc"))

    def test_parse_hierarchy(self):
        self.assertEqual(
            prepare_documents.parse_hierarchy([]),
            {"section": None, "subsection": None, "title": None},
        )
        self.assertEqual(
            prepare_documents.parse_hierarchy(["Chapter I"]),
            {"section": None, "subsection": None, "title": "Chapter I"},
        )
        self.assertEqual(
            prepare_documents.parse_hierarchy(["Chapter I", "Scope"]),
            {"section": "Chapter I", "subsection": None, "title": "Scope"},
        )
        self.assertEqual(
            prepare_documents.parse_hierarchy(["Chapter I", "Part A", "Sub", "Detail"]),
            {"section": "Chapter I", "subsection": "Part A > Sub", "title": "Detail"},
        )

    def test_extract_policy_code(self):
        self.assertEqual(
            prepare_documents.extract_policy_code(
                section="Chapter VII",
                subsection="45. Simplified KYC",
                text="Chapter VII\n46. Record keeping details",
            ),
            "Chapter VII > 45 > 46",
        )
        self.assertEqual(
            prepare_documents.extract_policy_code(
                section="Chapter VI",
                subsection="45. Simplified KYC",
                text="45. Repeated clause number",
            ),
            "Chapter VI > 45",
        )
        self.assertEqual(
            prepare_documents.extract_policy_code(
                section=None,
                subsection=None,
                text="See RBI/2025/001 for details.",
            ),
            "RBI/2025/001",
        )

    def test_extract_pages(self):
        chunk = SimpleNamespace(
            meta=SimpleNamespace(
                doc_items=[
                    SimpleNamespace(
                        prov=[
                            SimpleNamespace(page_no=3),
                            SimpleNamespace(page_no=1),
                            SimpleNamespace(page_no=3),
                        ]
                    ),
                    SimpleNamespace(prov=[SimpleNamespace(page_no=None)]),
                ]
            )
        )
        self.assertEqual(prepare_documents.extract_pages(chunk), [1, 3])

    def test_save_chunks_as_text(self):
        chunks = [
            {
                "content": "Policy clause body.",
                "metadata": {
                    "chunk_id": "DOC#chunk0000",
                    "chunk_index": 0,
                    "pages": [1],
                    "policy_code": "Chapter I > 1",
                    "title": "Chapter I",
                    "section": "Chapter I",
                    "subtitle": None,
                    "subsection": None,
                    "element_types": ["text"],
                },
            }
        ]
        with tempfile.TemporaryDirectory() as tmpdir:
            txt_path = prepare_documents.save_chunks_as_text(chunks, tmpdir, "DOC")
            self.assertTrue(Path(txt_path).is_file())
            content = Path(txt_path).read_text(encoding="utf-8")
            self.assertIn("DOC#chunk0000", content)
            self.assertIn("Policy clause body.", content)


if __name__ == "__main__":
    unittest.main()
