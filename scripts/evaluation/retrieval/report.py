"""Render saved evaluation data without network access or chart libraries."""

import json
import os
import sys
from pathlib import Path


def print_summary(runs):
    modes = list(next(iter(runs.values()))["metrics"])
    print("\nContent hit rate".ljust(31) + "".join(f"{m:>14}" for m in modes))
    for k, run in runs.items():
        rates = [metrics["content_hit_rate"] for metrics in run["metrics"].values()]
        print(f"K = {k}".ljust(30) + "".join(f"{rate:>14.1%}" for rate in rates))
    k = max(runs)
    run = runs[k]
    for key, label in (("retrieval", "Retrieval"), ("embedding", "Embedding")):
        for p in ("p50_ms", "p95_ms"):
            values = [metrics[key][p] for metrics in run["metrics"].values()]
            cells = ["N/A" if v is None else f"{v:.2f}" for v in values]
            print(f"{label} {p} @ {k}".ljust(30) + "".join(c.rjust(14) for c in cells))
    cached = max(m.get("embedding_cache_hits", 0) for m in run["metrics"].values())
    if cached:
        print(f"Embeddings reused from cache  {cached}")
    comparisons = run["comparison"]
    for mode, pair in comparisons["hybrid_vs"].items():
        print(f"Hybrid vs {mode} @ {k} ({pair['delta_pp']:+.2f} pp)  "
              f"{len(pair['wins'])} wins  {len(pair['losses'])} losses  {len(pair['ties'])} ties")
    if len(modes) > 1:
        print("Unique hits  " + "  ".join(f"{m} {len(ids)}" for m, ids in comparisons["unique_hits"].items()))
    print("Missed by all  " + (", ".join(comparisons["all_missed"]) or "None"))


def link(path):
    path = path.resolve()
    if sys.stdout.isatty() and os.getenv("TERM") != "dumb":
        print(f"\033]8;;{path.as_uri()}\033\\{path}\033]8;;\033\\")
    else:
        print(path)


def write_reports(directory, config, runs):
    directory.mkdir(parents=True, exist_ok=True)
    metrics = {k: {"metrics": r["metrics"], "comparison": r["comparison"]}
               for k, r in runs.items()}
    for name, data in (("metadata", config), ("metrics", metrics)):
        path = directory / f"{name}.json"
        path.write_text(json.dumps(data, indent=2), encoding="utf-8")
        link(path)

    # Share repeated matches across cutoffs. Exclude raw database metadata.
    matches = {}
    rows = {}
    for k, run in runs.items():
        rows[k] = {}
        for mode, questions in run["questions"].items():
            rows[k][mode] = []
            for question in questions:
                refs = []
                for match in question["matches"]:
                    key = json.dumps(match, ensure_ascii=False)
                    refs.append(matches.setdefault(key, len(matches)))
                rows[k][mode].append(refs)
    questions = [{key: q[key] for key in ("id", "question", "category", "expected_answer",
                                          "expected_document_code", "expected_chunk_ids")}
                 for q in runs[config["top_k"]]["questions"][config["modes"][0]]]
    payload = dict(config=config, runs=metrics, rows=rows, questions=questions,
                   matches=[json.loads(key) for key in matches])
    template = Path(__file__).with_name("templates") / "report.html"
    data = json.dumps(payload, ensure_ascii=False, separators=(",", ":")).replace("<", "\\u003c")
    html = template.read_text(encoding="utf-8").replace("__REPORT_DATA__", data)
    path = directory / "report.html"
    path.write_text(html, encoding="utf-8")
    link(path)
