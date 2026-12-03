import unittest

from scripts.evaluation.retrieval.metrics import (
    compute_aggregate_metrics,
    evaluate_question_results,
    extract_fact_tokens,
    match_expected_against_text,
    normalize_text,
)


class TestMetrics(unittest.TestCase):
    def test_normalize_text(self):
        self.assertEqual(
            normalize_text("  Can't exceed ₹50,000\tand mustn't   fail  "),
            "cannot exceed ₹50000 and must not fail",
        )
        self.assertEqual(
            normalize_text("Don't, doesn't, shouldn't"),
            "do not, does not, should not",
        )

    def test_extract_fact_tokens(self):
        tokens = extract_fact_tokens("The KYC limit is no more than ₹50,000.")
        self.assertIn("kyc", tokens)
        self.assertIn("limit", tokens)
        self.assertIn("no", tokens)
        self.assertIn("50000", tokens)
        self.assertNotIn("the", tokens)
        self.assertNotIn("is", tokens)

    def test_match_expected_against_text_empty_expected(self):
        result = match_expected_against_text("the and is", "some text")
        self.assertEqual(result["expected_terms_count"], 0)
        self.assertFalse(result["is_match"])
        self.assertFalse(result["possible_negation_mismatch"])

    def test_match_expected_against_text_numbers_and_negation(self):
        result = match_expected_against_text(
            "Balance must not fall below 50,000",
            "Balance may fall below 10000",
            threshold=0.5,
        )
        self.assertEqual(result["missing_numbers"], ["50000"])
        self.assertTrue(result["possible_negation_mismatch"])

    def test_evaluate_question_results_empty(self):
        scored = evaluate_question_results(
            expected_answer="Minimum balance 50000",
            results=[],
            expected_document_code="DOC1",
        )
        self.assertEqual(scored["result_count"], 0)
        self.assertFalse(scored["content_hit"])
        self.assertFalse(scored["document_code_hit"])
        self.assertIsNone(scored["first_match_rank"])

    def test_evaluate_question_results_ranks_and_combined(self):
        results = [
            {"title": "Alpha", "content": "minimum balance", "document_code": "DOC2"},
            {
                "title": "Beta",
                "content": "minimum balance penalty 50000",
                "document_code": "DOC1",
            },
        ]
        scored = evaluate_question_results(
            expected_answer="minimum balance penalty 50000",
            results=results,
            expected_document_code="DOC1",
            threshold=0.5,
        )
        self.assertEqual(scored["first_match_rank"], 1)
        self.assertEqual(scored["best_coverage_rank"], 2)
        self.assertTrue(scored["content_hit"])
        self.assertTrue(scored["document_code_hit"])
        self.assertEqual(scored["combined_term_coverage"], 1.0)

    def test_compute_aggregate_metrics_empty(self):
        metrics = compute_aggregate_metrics([])
        self.assertEqual(metrics["metric_kind"], "content_matching")
        self.assertEqual(metrics["total_questions"], 0)
        self.assertIsNone(metrics["document_code_hit_rate"])

    def test_compute_aggregate_metrics_grouping(self):
        items = [
            {
                "content_hit": True,
                "combined_content_hit": True,
                "best_term_coverage": 1.0,
                "combined_term_coverage": 1.0,
                "first_match_rank": 1,
                "result_count": 2,
                "document_code_hit": True,
                "expected_document_code": "DOC1",
                "category": "kyc",
            },
            {
                "content_hit": False,
                "combined_content_hit": True,
                "best_term_coverage": 0.4,
                "combined_term_coverage": 0.8,
                "first_match_rank": None,
                "result_count": 0,
                "document_code_hit": False,
                "expected_document_code": None,
                "category": None,
            },
        ]
        metrics = compute_aggregate_metrics(items)
        self.assertEqual(metrics["total_questions"], 2)
        self.assertEqual(metrics["content_hit_rate"], 0.5)
        self.assertEqual(metrics["combined_coverage_hit_rate"], 1.0)
        self.assertEqual(metrics["mean_reciprocal_first_match_rank"], 0.5)
        self.assertEqual(metrics["document_code_hit_rate"], 0.5)
        self.assertEqual(metrics["zero_result_rate"], 0.5)
        self.assertIn("DOC1", metrics["by_document_code"])
        self.assertIn("unspecified", metrics["by_document_code"])
        self.assertIn("kyc", metrics["by_category"])
        self.assertIn("unspecified", metrics["by_category"])


if __name__ == "__main__":
    unittest.main()
