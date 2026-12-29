"""Deterministic review signals. No external judge or network access."""
import re
from decimal import Decimal
from statistics import mean

from ..retrieval.comparison import latency
from ..retrieval.content_matching import match_expected_against_text

NUMBER = re.compile(
    r"(?<![\w.])(?:₹\s*|(?:rs\.?|inr|rupees?)\s*)?"
    r"(?P<number>\d+(?:,\d+)*(?:\.\d+)?)"
    r"(?:\s*(?P<unit>%|(?:per\s*cent|lakh[s]?|lac[s]?|crores?|thousand|million|years?|months?|days?|hours?)\b))?",
    re.I,
)
FACTORS = {"lakh": 100000, "lac": 100000, "crore": 10000000,
           "thousand": 1000, "million": 1000000}
CITATION = re.compile(
    r"\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b|"
    r"(?i:\b(?:pages?|pp?\.)\s*\d+(?:[-–]\d+)?|\[(?:\d+|[^\]\n]*?p\.\s*\d+)\])"
)


def normalized(text):
    numbers = set()

    def replace(match):
        value = Decimal(match["number"].replace(",", ""))
        unit = (match["unit"] or "").lower().rstrip("s")
        if unit in FACTORS:
            value *= FACTORS[unit]
            unit = ""
        elif unit == "year":
            value *= 12
            unit = "month"
        elif unit.startswith("per"):
            unit = "%"
        number = format(value, "f")
        if "." in number:
            number = number.rstrip("0").rstrip(".")
        label = f"{number} {unit}".strip()
        numbers.add(label)
        return label

    return NUMBER.sub(replace, text), sorted(numbers)


def score(question, row, threshold):
    result = {**question, **row}
    if row.get("error"):
        return result
    answer = row["answer"]
    expected, wanted = normalized(question["expected_answer"])
    citations = list(dict.fromkeys(CITATION.findall(answer)))
    actual, found = normalized(CITATION.sub(" ", answer))
    match = match_expected_against_text(expected, actual, threshold=threshold)
    missing = sorted(set(wanted) - set(found))
    extra = sorted(set(found) - set(wanted))
    doc = question.get("document_code")
    refs = question.get("relevant_source_references", [])
    def compact(s):
        return " ".join(s.casefold().split())

    matched_refs = [ref for ref in refs if compact(ref) in compact(answer)]
    facts = [{"fact": fact, "coverage": match_expected_against_text(
        normalized(fact)[0], actual, threshold=threshold)["term_coverage"]}
        for fact in question.get("expected_facts", [])]
    flags = []
    for issue, condition in (
        ("empty", not answer.strip()), ("fallback", row["validator_decision"] == "REJECTED"),
        ("low coverage", not match["is_match"]), ("missing numbers", missing),
        ("unexpected numbers", extra), ("negation", match["possible_negation_mismatch"]),
        ("document missing", doc and doc.casefold() not in answer.casefold()),
        ("fact gap", any(f["coverage"] < threshold for f in facts)),
    ):
        if condition:
            flags.append(issue)
    result.update(coverage=match["term_coverage"], matched_terms=match["matched_terms"],
                  missing_terms=match["missing_terms"], expected_numbers=wanted,
                  missing_numbers=missing, unexpected_numbers=extra, facts=facts,
                  citations=citations, matched_references=matched_refs,
                  reference_match=bool(matched_refs) if refs else None,
                  document_match=doc.casefold() in answer.casefold() if doc else None,
                  numeric_match=not missing and not extra if wanted else None,
                  flags=flags)
    return result


def rate(values):
    values = [v for v in values if v is not None]
    return round(mean(values), 4) if values else None


def summary(rows):
    ok = [r for r in rows if not r.get("error")]
    approved = [r for r in ok if r["validator_decision"] == "APPROVED"]
    revised = [r for r in ok if r["retry_count"]]
    stages = sorted({key for r in rows for key in (r.get("stage_latencies_ms") or {})})
    return {
        "attempted": len(rows), "completed": len(ok), "errors": len(rows) - len(ok),
        "mean_coverage": rate(r["coverage"] for r in ok),
        "numeric_questions": sum(r["numeric_match"] is not None for r in ok),
        "numeric_match_rate": rate(r["numeric_match"] for r in ok),
        "missing_numbers_rate": rate(bool(r["missing_numbers"]) for r in ok if r["expected_numbers"]),
        "unexpected_numbers_rate": rate(bool(r["unexpected_numbers"]) for r in ok),
        "negation_flag_rate": rate("negation" in r["flags"] for r in ok),
        "citation_rate": rate(bool(r["citations"]) for r in ok),
        "reference_match_rate": rate(r["reference_match"] for r in ok),
        "document_match_rate": rate(r["document_match"] for r in ok),
        "empty_rate": rate(not r["answer"].strip() for r in ok),
        "approval_rate": rate(r["validator_decision"] == "APPROVED" for r in ok),
        "first_pass_rate": rate(r["validator_decision"] == "APPROVED" and not r["retry_count"] for r in ok),
        "revision_rate": rate(bool(r["retry_count"]) for r in ok),
        "approval_after_revision": rate(r["validator_decision"] == "APPROVED" for r in revised),
        "fallback_rate": rate(r["validator_decision"] == "REJECTED" for r in ok),
        "approved_with_flags": [r["id"] for r in approved if r["flags"]],
        "latency": latency(r["latency_ms"] for r in rows),
        "stages": {k: latency((r.get("stage_latencies_ms") or {}).get(k) for r in rows)
                   for k in stages},
    }
