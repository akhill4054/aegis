"""Retrieval evaluation scoring and aggregate metric summarization.

Combines lexical content-matching (content_matching.py) and optional
ID-based ranking metrics (ranking.py). Public helper functions are
re-exported here to keep existing imports stable.
"""

from __future__ import annotations

from collections import defaultdict
from typing import Any

from scripts.evaluation.retrieval.content_matching import (
    extract_fact_tokens,
    match_expected_against_text,
    normalize_text,
)
from scripts.evaluation.retrieval.ranking import (
    compute_id_ranking_metrics,
    extract_result_chunk_id,
)

__all__ = [
    "compute_aggregate_metrics",
    "compute_id_ranking_metrics",
    "evaluate_question_results",
    "extract_fact_tokens",
    "extract_result_chunk_id",
    "match_expected_against_text",
    "normalize_text",
]


def evaluate_question_results(
    *,
    expected_answer: str,
    results: list[dict[str, Any]],
    expected_document_code: str | None = None,
    expected_chunk_ids: list[str] | set[str] | None = None,
    top_k: int | None = None,
    threshold: float = 0.5,
) -> dict[str, Any]:
    """Score all retrieved policy chunks for one evaluation question.

    Scores each chunk individually and all chunks combined for lexical coverage.
    When `expected_chunk_ids` is provided, also computes binary-relevance
    `recall_at_k`, `reciprocal_rank`, and `ndcg_at_k`.
    """
    id_metrics = compute_id_ranking_metrics(
        results,
        expected_chunk_ids,
        top_k=top_k,
    )
    relevant_set = set(id_metrics["expected_chunk_ids"])

    if not results:
        return {
            "result_count": 0,
            "document_code_hit": False if expected_document_code else None,
            "first_match_rank": None,
            "best_coverage_rank": None,
            "best_term_coverage": 0.0,
            "combined_term_coverage": 0.0,
            "content_hit": False,
            "combined_content_hit": False,
            "combined_missing_numbers": [],
            "expected_chunk_ids": id_metrics["expected_chunk_ids"],
            "recall_at_k": id_metrics["recall_at_k"],
            "reciprocal_rank": id_metrics["reciprocal_rank"],
            "ndcg_at_k": id_metrics["ndcg_at_k"],
            "matches": [],
        }

    per_chunk_matches: list[dict[str, Any]] = []
    combined_texts: list[str] = []
    first_match_rank: int | None = None
    best_coverage_rank: int | None = None
    best_coverage = -1.0
    doc_hit = False

    for rank, result in enumerate(results, start=1):
        title = result.get("title") or ""
        content = result.get("content") or ""
        text = f"{title}\n{content}".strip()
        combined_texts.append(text)

        score = match_expected_against_text(
            expected_answer,
            text,
            threshold=threshold,
        )
        chunk_doc_code = result.get("document_code")
        matches_doc = (
            expected_document_code is not None
            and chunk_doc_code == expected_document_code
        )
        if matches_doc:
            doc_hit = True

        if score["term_coverage"] > best_coverage:
            best_coverage = score["term_coverage"]
            best_coverage_rank = rank

        if score["is_match"] and first_match_rank is None:
            first_match_rank = rank

        resolved_chunk_id = extract_result_chunk_id(result)
        per_chunk_matches.append(
            {
                "rank": rank,
                "chunk_id": resolved_chunk_id,
                "document_code": chunk_doc_code,
                "policy_code": result.get("policy_code"),
                "title": title,
                "content": result.get("content"),
                "chunk_index": result.get("chunk_index"),
                "distance": result.get("distance"),
                "keyword_score": result.get("keyword_score"),
                "rrf_score": result.get("rrf_score"),
                "matches_document_code": (
                    matches_doc if expected_document_code else None
                ),
                "matches_expected_chunk_id": (
                    (resolved_chunk_id in relevant_set) if relevant_set else None
                ),
                "term_coverage": score["term_coverage"],
                "matched_terms_count": score["matched_terms_count"],
                "expected_terms_count": score["expected_terms_count"],
                "is_match": score["is_match"],
                "matched_terms": score["matched_terms"],
                "missing_terms": score["missing_terms"],
                "missing_numbers": score["missing_numbers"],
                "possible_negation_mismatch": score["possible_negation_mismatch"],
            }
        )

    combined_score = match_expected_against_text(
        expected_answer,
        "\n\n".join(combined_texts),
        threshold=threshold,
    )

    return {
        "result_count": len(results),
        "document_code_hit": doc_hit if expected_document_code else None,
        "first_match_rank": first_match_rank,
        "best_coverage_rank": best_coverage_rank,
        "best_term_coverage": round(max(best_coverage, 0.0), 4),
        "combined_term_coverage": combined_score["term_coverage"],
        "content_hit": first_match_rank is not None,
        "combined_content_hit": combined_score["is_match"],
        "combined_missing_numbers": combined_score["missing_numbers"],
        "expected_chunk_ids": id_metrics["expected_chunk_ids"],
        "recall_at_k": id_metrics["recall_at_k"],
        "reciprocal_rank": id_metrics["reciprocal_rank"],
        "ndcg_at_k": id_metrics["ndcg_at_k"],
        "matches": per_chunk_matches,
    }


def _summarize_group(items: list[dict[str, Any]]) -> dict[str, Any]:
    """Summarize per-question scores into overall or grouped metrics."""
    count = len(items)
    if count == 0:
        return {
            "count": 0,
            "content_hit_rate": 0.0,
            "combined_coverage_hit_rate": 0.0,
            "mean_best_term_coverage": 0.0,
            "mean_combined_term_coverage": 0.0,
            "mean_reciprocal_first_match_rank": 0.0,
            "zero_result_rate": 0.0,
            "id_eval_count": 0,
            "recall_at_k": None,
            "mrr": None,
            "ndcg_at_k": None,
        }

    content_hits = sum(1 for item in items if item["content_hit"])
    combined_hits = sum(1 for item in items if item["combined_content_hit"])
    best_cov_sum = sum(item["best_term_coverage"] for item in items)
    combined_cov_sum = sum(item["combined_term_coverage"] for item in items)
    rr_sum = sum(
        (1.0 / item["first_match_rank"]) if item["first_match_rank"] else 0.0
        for item in items
    )
    zero_results = sum(1 for item in items if item["result_count"] == 0)

    id_items = [item for item in items if item.get("recall_at_k") is not None]
    id_eval_count = len(id_items)
    recall_at_k = (
        round(sum(item["recall_at_k"] for item in id_items) / id_eval_count, 4)
        if id_eval_count
        else None
    )
    mrr = (
        round(sum(item["reciprocal_rank"] for item in id_items) / id_eval_count, 4)
        if id_eval_count
        else None
    )
    ndcg_at_k = (
        round(sum(item["ndcg_at_k"] for item in id_items) / id_eval_count, 4)
        if id_eval_count
        else None
    )

    return {
        "count": count,
        "content_hit_rate": round(content_hits / count, 4),
        "combined_coverage_hit_rate": round(combined_hits / count, 4),
        "mean_best_term_coverage": round(best_cov_sum / count, 4),
        "mean_combined_term_coverage": round(combined_cov_sum / count, 4),
        "mean_reciprocal_first_match_rank": round(rr_sum / count, 4),
        "zero_result_rate": round(zero_results / count, 4),
        "id_eval_count": id_eval_count,
        "recall_at_k": recall_at_k,
        "mrr": mrr,
        "ndcg_at_k": ndcg_at_k,
    }


def compute_aggregate_metrics(question_results: list[dict[str, Any]]) -> dict[str, Any]:
    """Aggregate per-question results into overall, document, and category metrics."""
    overall = _summarize_group(question_results)

    doc_eval_items = [
        item for item in question_results if item.get("document_code_hit") is not None
    ]
    doc_hit_rate = (
        round(
            sum(1 for item in doc_eval_items if item["document_code_hit"])
            / len(doc_eval_items),
            4,
        )
        if doc_eval_items
        else None
    )

    by_document_code: dict[str, list[dict[str, Any]]] = defaultdict(list)
    by_category: dict[str, list[dict[str, Any]]] = defaultdict(list)

    for item in question_results:
        doc_code = item.get("expected_document_code") or "unspecified"
        by_document_code[doc_code].append(item)
        category = item.get("category") or "unspecified"
        by_category[category].append(item)

    metric_kind = (
        "content_matching_and_id_ranking"
        if overall["id_eval_count"] > 0
        else "content_matching"
    )

    return {
        "metric_kind": metric_kind,
        "total_questions": overall["count"],
        "content_hit_rate": overall["content_hit_rate"],
        "combined_coverage_hit_rate": overall["combined_coverage_hit_rate"],
        "mean_best_term_coverage": overall["mean_best_term_coverage"],
        "mean_combined_term_coverage": overall["mean_combined_term_coverage"],
        "mean_reciprocal_first_match_rank": overall["mean_reciprocal_first_match_rank"],
        "id_eval_count": overall["id_eval_count"],
        "recall_at_k": overall["recall_at_k"],
        "mrr": overall["mrr"],
        "ndcg_at_k": overall["ndcg_at_k"],
        "document_code_hit_rate": doc_hit_rate,
        "zero_result_rate": overall["zero_result_rate"],
        "by_document_code": {
            key: _summarize_group(group)
            for key, group in sorted(by_document_code.items())
        },
        "by_category": {
            key: _summarize_group(group) for key, group in sorted(by_category.items())
        },
    }
