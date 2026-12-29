"""Render local reports from saved answers, without loading the application."""

import json
from collections import Counter
from pathlib import Path

from ..retrieval.report import link
from .metrics import score, summary


def percent(value):
    return f"{value:.1%}" if value is not None else "N/A"


def render(directory, meta, attempts, threshold):
    latest = {r["id"]: r for r in attempts}
    items = meta["questions"]
    rows = [score(q, latest[q["id"]], threshold) for q in items if q["id"] in latest]
    categories = sorted({r.get("category") or "uncategorized" for r in rows})
    groups = {
        key: summary([r for r in rows if (r.get("category") or "uncategorized") == key])
        for key in categories
    }
    total = summary(rows)
    usage = Counter()
    tools = Counter()
    for attempt in attempts:
        usage.update(attempt.get("usage") or {})
        tools.update(t["name"] for t in attempt["tool_calls"])
    runtime = directory / "runtime.json"
    config = {k: v for k, v in meta.items() if k != "questions"}
    config.update(json.loads(runtime.read_text()) if runtime.exists() else {})
    config["threshold"] = threshold
    data = dict(
        config=config,
        selected=len(items),
        attempts=len(attempts),
        overall=total,
        by_category=groups,
        usage=usage,
        tools=tools,
        usage_attempts=sum(bool(r.get("usage")) for r in attempts),
        pending=[q["id"] for q in items if q["id"] not in latest],
        questions=[{k: v for k, v in row.items() if k != "tool_calls"} for row in rows],
    )
    metrics = directory / "metrics.json"
    metrics.write_text(json.dumps(data, ensure_ascii=False, indent=2), encoding="utf-8")
    # Keep tool arguments in the private JSONL only.
    for row, display in zip(rows, data["questions"]):  # type: ignore
        display["tools"] = [
            f"{t['agent']} · {t['name']} · {t['status']}" for t in row["tool_calls"]
        ]
    template = Path(__file__).with_name("templates") / "report.html"
    payload = json.dumps(data, ensure_ascii=False, separators=(",", ":")).replace(
        "<", "\\u003c"
    )
    html = directory / "report.html"
    html.write_text(
        template.read_text(encoding="utf-8").replace("__DATA__", payload),
        encoding="utf-8",
    )
    print(
        f"\nFinal answers · {total['completed']}/{len(items)} completed · "
        f"{total['errors']} errors · {len(data['pending'])} pending"  # type: ignore
    )  # type: ignore
    print(
        f"Approval {percent(total['approval_rate'])}   Revision {percent(total['revision_rate'])}   "
        f"Mean term coverage {percent(total['mean_coverage'])}   "
        f"Numeric match {percent(total['numeric_match_rate'])}"
    )
    print(
        f"Latency p50 / p95   {total['latency']['p50_ms']} / {total['latency']['p95_ms']} ms"
    )
    print(
        f"All attempts · {len(attempts)} attempts · {sum(tools.values())} tool calls · "
        f"{usage.get('calls', 'N/A')} reported model calls · {usage.get('total', 'N/A')} reported tokens"
    )
    for path in (directory / "answers.jsonl", metrics, html):
        link(path)
