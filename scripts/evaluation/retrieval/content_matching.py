"""Lexical fact-token normalization and coverage matching helpers."""

from __future__ import annotations

import re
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


def normalize_text(text: str) -> str:
    """Clean up text so small formatting differences do not break matching.

    Lowercases text, removes commas inside numbers (e.g. "50,000" -> "50000"),
    and expands common negation contractions so comparisons remain fair.
    """
    lowered = text.casefold()
    lowered = re.sub(r"\bcan't\b", "cannot", lowered)
    lowered = re.sub(r"\bmustn't\b", "must not", lowered)
    lowered = re.sub(r"\bdon't\b", "do not", lowered)
    lowered = re.sub(r"\bdoesn't\b", "does not", lowered)
    lowered = re.sub(r"\bshouldn't\b", "should not", lowered)
    without_commas = _NUMBER_COMMA_RE.sub("", lowered)
    return re.sub(r"\s+", " ", without_commas).strip()


def extract_fact_tokens(text: str) -> set[str]:
    """Pull out meaningful words, numbers, and negation tokens from text."""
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

    Also reports missing numbers and flags a possible negation mismatch so
    reviewers can spot risky false positives.
    """
    expected_tokens = extract_fact_tokens(expected_answer)
    if not expected_tokens:
        return {
            "expected_terms_count": 0,
            "matched_terms_count": 0,
            "matched_terms": [],
            "missing_terms": [],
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

    expected_has_negation = bool(expected_tokens & _NEGATION_TOKENS)
    retrieved_has_negation = bool(retrieved_tokens & _NEGATION_TOKENS)
    possible_negation_mismatch = expected_has_negation and not retrieved_has_negation

    return {
        "expected_terms_count": len(expected_tokens),
        "matched_terms_count": len(matched_tokens),
        "matched_terms": sorted(matched_tokens),
        "missing_terms": sorted(expected_tokens - retrieved_tokens),
        "term_coverage": round(coverage, 4),
        "is_match": coverage >= threshold,
        "missing_numbers": missing_numbers,
        "possible_negation_mismatch": possible_negation_mismatch,
    }
