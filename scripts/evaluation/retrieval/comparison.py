"""Compare lexical hits across modes on the same ordered dataset."""

from math import ceil


def latency(samples):
    """Nearest-rank percentiles, in milliseconds."""
    values = sorted(v for v in samples if v is not None)
    return {
        f"p{p}_ms": (
            round(values[ceil(len(values) * p / 100) - 1], 3) if values else None
        )
        for p in (50, 95)
    }


def compare(questions):
    modes = list(questions)
    unique = {mode: [] for mode in modes}
    missed = []
    pairs = {
        mode: {"wins": [], "losses": [], "ties": []}
        for mode in modes
        if mode != "hybrid" and "hybrid" in modes
    }
    for rows in zip(*questions.values(), strict=True):
        qid = rows[0]["id"]
        hits = [mode for mode, row in zip(modes, rows) if row["content_hit"]]
        if not hits:
            missed.append(qid)
        elif len(hits) == 1 and len(modes) > 1:
            unique[hits[0]].append(qid)
        for mode, pair in pairs.items():
            delta = int("hybrid" in hits) - int(mode in hits)
            pair[{1: "wins", -1: "losses", 0: "ties"}[delta]].append(qid)
    for pair in pairs.values():
        net = len(pair["wins"]) - len(pair["losses"])
        pair["delta_pp"] = round(100 * net / len(questions["hybrid"]), 2)  # type: ignore
    return {"all_missed": missed, "unique_hits": unique, "hybrid_vs": pairs}
