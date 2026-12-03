"""ID-based binary-relevance ranking metrics (Recall@K, MRR, nDCG@K)."""

from __future__ import annotations

import math
from typing import Any


def extract_result_chunk_id(result: dict[str, Any]) -> str | None:
    """Return the stable logical chunk ID when available, else the DB chunk_id."""
    metadata = result.get("metadata")
    if isinstance(metadata, dict):
        meta_chunk_id = metadata.get("chunk_id")
        if isinstance(meta_chunk_id, str) and meta_chunk_id.strip():
            return meta_chunk_id.strip()
    raw_id = result.get("chunk_id")
    if raw_id is None:
        return None
    cleaned = str(raw_id).strip()
    return cleaned or None


def compute_id_ranking_metrics(
    results: list[dict[str, Any]],
    expected_chunk_ids: list[str] | set[str] | None,
    *,
    top_k: int | None = None,
) -> dict[str, Any]:
    """Compute binary-relevance Recall@K, MRR (single-query RR), and nDCG@K.

    Matches retrieved chunks against expected_chunk_ids using stable
    ``metadata.chunk_id`` when present, falling back to ``chunk_id``.
    Duplicate IDs in the retrieved list only earn credit at their first rank.

    Returns ``None`` values when ``expected_chunk_ids`` is missing or empty.
    """
    relevant = {
        str(cid).strip()
        for cid in (expected_chunk_ids or [])
        if str(cid).strip()
    }
    if not relevant:
        return {
            "expected_chunk_ids": [],
            "recall_at_k": None,
            "reciprocal_rank": None,
            "ndcg_at_k": None,
        }

    cutoff = len(results) if top_k is None else top_k
    ranked = results[:cutoff]

    seen: set[str] = set()
    hits = 0
    first_hit_rank: int | None = None
    dcg = 0.0

    for rank, result in enumerate(ranked, start=1):
        cid = extract_result_chunk_id(result)
        if cid is None or cid in seen:
            continue
        seen.add(cid)
        if cid in relevant:
            hits += 1
            if first_hit_rank is None:
                first_hit_rank = rank
            dcg += 1.0 / math.log2(rank + 1)

    recall = hits / len(relevant)
    rr = (1.0 / first_hit_rank) if first_hit_rank is not None else 0.0
    ideal_hits = min(cutoff, len(relevant))
    idcg = sum(1.0 / math.log2(rank + 1) for rank in range(1, ideal_hits + 1))
    ndcg = (dcg / idcg) if idcg > 0 else 0.0

    return {
        "expected_chunk_ids": sorted(relevant),
        "recall_at_k": round(recall, 4),
        "reciprocal_rank": round(rr, 4),
        "ndcg_at_k": round(ndcg, 4),
    }
