import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from scripts.evaluation.retrieval import evaluate


class TestEvaluateHelpers(unittest.TestCase):
    def test_clean_optional_field(self):
        self.assertEqual(evaluate._clean_optional_field("  abc  "), "abc")
        self.assertIsNone(evaluate._clean_optional_field("   "))
        self.assertIsNone(evaluate._clean_optional_field(None))
        self.assertIsNone(evaluate._clean_optional_field(123))

    def test_parse_filter_ids(self):
        self.assertIsNone(evaluate._parse_filter_ids(None))
        self.assertIsNone(evaluate._parse_filter_ids(" , , "))
        self.assertEqual(evaluate._parse_filter_ids("q1, q2 ,q3"), {"q1", "q2", "q3"})

    def test_load_dataset_handles_comments_and_invalid_lines(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            path = Path(tmpdir) / "dataset.jsonl"
            path.write_text(
                "\n".join(
                    [
                        "",
                        "# comment",
                        "// another comment",
                        "{bad json",
                        json.dumps(["not", "a", "dict"]),
                        json.dumps({"question": "only question"}),
                        json.dumps(
                            {
                                "id": "q1",
                                "document_code": "DOC1",
                                "question": "What is KYC?",
                                "expected_answer": "Know Your Customer",
                                "category": "kyc",
                            }
                        ),
                    ]
                ),
                encoding="utf-8",
            )
            items, invalid = evaluate.load_dataset(path)
            self.assertEqual(invalid, 3)
            self.assertEqual(len(items), 1)
            self.assertEqual(items[0]["id"], "q1")
            self.assertEqual(items[0]["document_code"], "DOC1")

    def test_load_search_results(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            path = Path(tmpdir) / "results.jsonl"
            path.write_text(
                "\n".join(
                    [
                        "",
                        "{bad",
                        json.dumps(["list"]),
                        json.dumps({"id": "q1", "search_result": "not-a-list"}),
                        json.dumps(
                            {
                                "id": "q1",
                                "search_result": [{"title": "T", "content": "C"}],
                            }
                        ),
                    ]
                ),
                encoding="utf-8",
            )
            results, invalid = evaluate.load_search_results(path)
            self.assertEqual(invalid, 3)
            self.assertEqual(list(results.keys()), ["q1"])

    def test_main_happy_path_writes_report(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            dataset = tmp / "qa.jsonl"
            search = tmp / "search.jsonl"
            report = tmp / "report.json"

            dataset.write_text(
                json.dumps(
                    {
                        "id": "q1",
                        "question": "What is the minimum balance?",
                        "expected_answer": "Minimum balance is 50000",
                    }
                )
                + "\n",
                encoding="utf-8",
            )
            search.write_text(
                json.dumps(
                    {
                        "id": "q1",
                        "search_result": [
                            {
                                "title": "Balance Policy",
                                "content": "Minimum balance is 50000.",
                                "document_code": "DOC1",
                            }
                        ],
                    }
                )
                + "\n",
                encoding="utf-8",
            )

            argv = [
                "evaluate.py",
                str(dataset),
                "--search-results",
                str(search),
                "--output",
                str(report),
            ]
            with mock.patch.object(sys, "argv", argv):
                exit_code = evaluate.main()

            self.assertEqual(exit_code, 0)
            payload = json.loads(report.read_text(encoding="utf-8"))
            self.assertEqual(payload["metrics"]["total_questions"], 1)
            self.assertEqual(payload["metrics"]["content_hit_rate"], 1.0)

    def test_main_invalid_threshold_returns_2(self):
        with tempfile.TemporaryDirectory() as tmpdir:
            tmp = Path(tmpdir)
            dataset = tmp / "qa.jsonl"
            dataset.write_text("{}\n", encoding="utf-8")
            argv = ["evaluate.py", str(dataset), "--threshold", "1.5"]
            with mock.patch.object(sys, "argv", argv):
                self.assertEqual(evaluate.main(), 2)


if __name__ == "__main__":
    unittest.main()
