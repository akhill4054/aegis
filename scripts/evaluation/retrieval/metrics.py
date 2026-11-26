"""Content-matching evaluation logic and aggregate metrics for retrieval.

These metrics measure how many key facts from an expected answer show up in
the retrieved policy text. They are NOT conventional ID-based Recall@K or
Precision@K, because stable policy/chunk IDs and source references are not
currently used as evaluation ground truth in the database.
"""

from __future__ import annotations

import re
from collections import defaultdict
from typing import Any

# Common English filler words excluded from overlap checks.
# Negation words ("no", "not", "never", "cannot") are intentionally NOT here
# so "must not exceed" is not treated the same as "must exceed".
_STOPWORDS = frozenset(
    {
        "a",
        "an",
        "and",
        "any",
        "are",
        "as",
        "at",
        "be",
        "been",
        "before",
        "both",
        "but",
        "by",
        "can",
        "for",
        "from",
        "has",
        "have",
        "if",
        "in",
        "into",
        "is",
        "it",
        "its",
        "may",
        "more",
        "must",
        "of",
        "on",
        "or",
        "other",
        "over",
        "shall",
        "should",
        "such",
        "than",
        "that",
        "the",
        "their",
        "them",
        "then",
        "there",
        "these",
        "they",
        "this",
        "to",
        "under",
        "until",
        "up",
        "upon",
        "was",
        "were",
        "when",
        "where",
        "whether",
        "which",
        "while",
        "who",
        "whom",
        "whose",
        "will",
        "with",
        "within",
        "without",
        "would",
    }
)

_NEGATION_TOKENS = frozenset({"no", "not", "never", "cannot", "without"})
_NUMBER_COMMA_RE = re.compile(r"(?<=\d),(?=\d)")
_TOKEN_RE = re.compile(r"[a-z0-9]+")


# ---------------------------------------------------------------------------
# Content-matching logic (decoupled from metric aggregation)
# ---------------------------------------------------------------------------


def normalize_text(text: str) -> str:
    """Clean up text so small formatting differences do not break matching.

    We need this because banking text often formats the same value in slightly
    different ways (for example, "₹50,000" vs "50000", or extra spaces and
    capital letters). Lowercasing, removing commas inside numbers, and turning
    common contractions like "can't" into "cannot" makes comparisons fairer.

    Returns a single-spaced, lowercase string.
    """
    lowered = text.casefold()
    # Keep negations recognizable even when written as contractions.
    lowered = re.sub(r"\bcan't\b", "cannot", lowered)
    lowered = re.sub(r"\bmustn't\b", "must not", lowered)
    lowered = re.sub(r"\bdon't\b", "do not", lowered)
    lowered = re.sub(r"\bdoesn't\b", "does not", lowered)
    lowered = re.sub(r"\bshouldn't\b", "should not", lowered)
    without_commas = _NUMBER_COMMA_RE.sub("", lowered)
    return re.sub(r"\s+", " ", without_commas).strip()


def extract_fact_tokens(text: str) -> set[str]:
    """Pull out the important words and numbers from a piece of text.

    We skip filler words like "the", "and", and "is" so a match score reflects
    meaningful facts (numbers like "50000", acronyms like "kyc", key nouns,
    and negation words like "not" or "no") instead of everyday grammar.

    Returns a set of unique normalized tokens.
    """
    normalized = normalize_text(text)
    tokens: set[str] = set()
    for token in _TOKEN_RE.findall(normalized):
        if token in _STOPWORDS:
            continue
        if token.isdigit() or token in _NEGATION_TOKENS or len(token) >= 3:
            tokens.add(token)
    return tokens


def match_expected_against_text(
    expected_answer: str,
    retrieved_text: str,
    *,
    threshold: float = 0.5,
) -> dict[str, Any]:
    """Check how many facts from the expected answer appear in retrieved text.

    We use this to score a single policy chunk (or all top chunks combined)
    without needing an LLM judge or heavy NLP library. It also reports missing
    numbers and flags a possible negation mismatch so reviewers can spot
    risky false positives like "must exceed" matching "must not exceed".

    Returns a dictionary containing coverage counts, term_coverage (0.0 to 1.0),
    is_match (whether coverage meets threshold), missing_numbers, and
    possible_negation_mismatch.
    """
    expected_tokens = extract_fact_tokens(expected_answer)
    if not expected_tokens:
        return {
            "expected_terms_count": 0,
            "matched_terms_count": 0,
            "term_coverage": 0.0,
            "is_match": False,
            "missing_numbers": [],
            "possible_negation_mismatch": False,
        }

    retrieved_tokens = extract_fact_tokens(retrieved_text)
    matched_tokens = expected_tokens & retrieved_tokens
    coverage = len(matched_tokens) / len(expected_tokens)

    expected_numbers = {tok for tok in expected_tokens if tok.isdigit()}
    missing_numbers = sorted(expected_numbers - retrieved_tokens)

    # Simple warning flag: expected answer says "not"/"no"/etc., retrieved text does not.
    expected_has_negation = bool(expected_tokens & _NEGATION_TOKENS)
    retrieved_has_negation = bool(retrieved_tokens & _NEGATION_TOKENS)
    possible_negation_mismatch = expected_has_negation and not retrieved_has_negation

    return {
        "expected_terms_count": len(expected_tokens),
        "matched_terms_count": len(matched_tokens),
        "term_coverage": round(coverage, 4),
        "is_match": coverage >= threshold,
        "missing_numbers": missing_numbers,
        "possible_negation_mismatch": possible_negation_mismatch,
    }


def evaluate_question_results(
    *,
    expected_answer: str,
    results: list[dict[str, Any]],
    expected_document_code: str | None = None,
    threshold: float = 0.5,
) -> dict[str, Any]:
    """Score all retrieved policy chunks for one evaluation question.

    We score each chunk on its own AND all chunks combined because some
    questions (like comparisons) need facts split across two different
    policies. We also track both:
      - first_match_rank: the earliest rank that meets the match threshold
      - best_coverage_rank: the rank with the highest individual coverage

    These can differ (for example, rank 1 may barely pass while rank 2 covers
    far more of the answer). `policy_code` is kept as diagnostic info only and
    is never treated as ground truth.

    Returns a dictionary of per-question scores and per-chunk match details.
    """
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

        per_chunk_matches.append(
            {
                "rank": rank,
                "document_code": chunk_doc_code,
                "policy_code": result.get("policy_code"),
                "title": title,
                "content": result.get("content"),
                "chunk_index": result.get("chunk_index"),
                "distance": result.get("distance"),
                "matches_document_code": (
                    matches_doc if expected_document_code else None
                ),
                "term_coverage": score["term_coverage"],
                "matched_terms_count": score["matched_terms_count"],
                "expected_terms_count": score["expected_terms_count"],
                "is_match": score["is_match"],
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
        "matches": per_chunk_matches,
    }


# ---------------------------------------------------------------------------
# Aggregate metric calculation (separate from matching logic)
# ---------------------------------------------------------------------------


def _summarize_group(items: list[dict[str, Any]]) -> dict[str, Any]:
    """Turn a list of scored questions into summary numbers.

    We reuse this helper for overall metrics as well as per-document and
    per-category breakdowns so all groups are calculated the exact same way.

    Returns rates and averages rounded to 4 decimal places.
    """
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

    return {
        "count": count,
        "content_hit_rate": round(content_hits / count, 4),
        "combined_coverage_hit_rate": round(combined_hits / count, 4),
        "mean_best_term_coverage": round(best_cov_sum / count, 4),
        "mean_combined_term_coverage": round(combined_cov_sum / count, 4),
        "mean_reciprocal_first_match_rank": round(rr_sum / count, 4),
        "zero_result_rate": round(zero_results / count, 4),
    }


def compute_aggregate_metrics(question_results: list[dict[str, Any]]) -> dict[str, Any]:
    """Combine all per-question results into overall, document, and category metrics.

    We keep this separate from the matching functions so we can later swap out
    the matching strategy (for example, adding an LLM judge) without rewriting
    how overall scores are summarized.

    Returns a dictionary labeled as metric_kind="content_matching" so callers
    never confuse these scores with ID-based Recall@K or Precision@K.
    """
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

    return {
        "metric_kind": "content_matching",
        "total_questions": overall["count"],
        "content_hit_rate": overall["content_hit_rate"],
        "combined_coverage_hit_rate": overall["combined_coverage_hit_rate"],
        "mean_best_term_coverage": overall["mean_best_term_coverage"],
        "mean_combined_term_coverage": overall["mean_combined_term_coverage"],
        "mean_reciprocal_first_match_rank": overall["mean_reciprocal_first_match_rank"],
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
