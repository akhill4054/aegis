"""Plan runs locally. Only --run may enter the Go workflow."""

import argparse
import fcntl
import json
import os
import subprocess
import tempfile
from datetime import datetime
from pathlib import Path

from .report import render

BASE = Path(__file__).resolve().parents[1]


def read_jsonl(path, dataset=False):
    rows = []
    with path.open(encoding="utf-8-sig") as source:
        for n, line in enumerate(source, 1):
            line = line.strip()
            if not line or (dataset and line.startswith(("//", "#"))):
                continue
            try:
                row = json.loads(line)
            except ValueError as exc:
                raise ValueError(f"Invalid JSON in {path} line {n}") from exc
            if not isinstance(row, dict):
                raise ValueError(f"Expected an object in {path} line {n}")
            if dataset:
                row["id"] = str(row.get("id") or f"line-{n}").strip()
                for key in ("id", "question", "expected_answer"):
                    if not isinstance(row.get(key), str) or not row[key].strip():
                        raise ValueError(f"Missing {key} in {path} line {n}")
                for key in ("relevant_source_references", "expected_facts"):
                    values = row.get(key, [])
                    if not isinstance(values, list) or not all(
                        isinstance(v, str) for v in values
                    ):
                        raise ValueError(
                            f"Expected a string list for {key} on line {n}"
                        )
            rows.append(row)
    return rows


def select(args):
    items = read_jsonl(args.dataset, dataset=True)
    available = {q["id"] for q in items}
    if len(available) != len(items):
        raise ValueError("Duplicate dataset IDs")
    if args.ids:
        ids = {i.strip() for i in args.ids.split(",") if i.strip()}
        if not ids or ids - available:
            raise ValueError(f"Invalid question selection: {sorted(ids - available)}")
        items = [q for q in items if q["id"] in ids]
    if args.category:
        items = [q for q in items if q.get("category") == args.category]
    if args.limit:
        items = items[: args.limit]
    if not items:
        raise ValueError("No matching questions")
    return items


def arguments():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group()
    action.add_argument(
        "--run", action="store_true", help="allow paid workflow execution"
    )
    action.add_argument(
        "--report-only", action="store_true", help="offline scoring only"
    )
    env = os.getenv
    parser.add_argument("--dataset", type=Path, default=env("DATASET"))
    parser.add_argument("--limit", type=int, default=env("LIMIT"))
    parser.add_argument("--filter-ids-raw", dest="ids", default=env("FILTER_IDS_RAW"))
    parser.add_argument("--category", default=env("CATEGORY"))
    parser.add_argument("--all", action="store_true", default=env("ALL") == "1")
    parser.add_argument("--resume", type=Path, default=env("RESUME"))
    parser.add_argument(
        "--retry-failed", action="store_true", default=env("RETRY_FAILED") == "1"
    )
    parser.add_argument("--run-dir", type=Path, default=env("RUN_DIR"))
    parser.add_argument(
        "--timeout", type=int, default=env("TIMEOUT"), help="seconds per question"
    )
    parser.add_argument("--threshold", type=float, default=env("THRESHOLD"))
    args = parser.parse_args()
    if (args.threshold is not None and not 0 < args.threshold <= 1) or (
        args.timeout is not None and args.timeout <= 0
    ):
        parser.error("Threshold must be in (0,1] and timeout must be positive")
    if args.report_only:
        if not args.run_dir:
            parser.error("Set RUN_DIR for offline reporting")
        return args
    if args.run_dir:
        parser.error("Use RESUME to continue an existing run")
    if args.limit is not None and args.limit <= 0:
        parser.error("LIMIT must be positive")
    subset = args.limit or args.category or args.ids
    if args.all and subset:
        parser.error("Use ALL=1 or a subset, never both")
    if args.resume and (args.dataset or args.all or subset):
        parser.error("RESUME uses the saved selection")
    if args.retry_failed and not args.resume:
        parser.error("RETRY_FAILED=1 requires RESUME")
    if args.run and not (args.resume or args.all or subset):
        parser.error(
            "Paid execution requires LIMIT, CATEGORY, FILTER_IDS_RAW, ALL=1 or RESUME"
        )
    return args


def revision():
    try:
        return subprocess.check_output(
            ["git", "rev-parse", "HEAD"], text=True, stderr=subprocess.DEVNULL
        ).strip()
    except (OSError, subprocess.CalledProcessError):
        return None


def process(args, directory, meta):
    items = meta["questions"]
    path = directory / "answers.jsonl" if directory else None
    attempts = (
        read_jsonl(path) if (args.resume or args.report_only) and path.exists() else []  # type: ignore
    )
    latest = {r["id"]: r for r in attempts}
    if not latest.keys() <= {q["id"] for q in items}:
        raise ValueError("Checkpoint contains IDs outside the saved selection")
    if args.retry_failed:
        pending = [q for q in items if latest.get(q["id"], {}).get("error")]
    else:
        pending = [q for q in items if q["id"] not in latest]
    if not args.report_only:
        print(f"Dataset {meta['dataset']} · scoring threshold {args.threshold:g}")
        print(
            f"{'Paid run' if args.run else 'Preview only'} · {len(pending)} questions · "
            f"{args.timeout}s per question · sequential",
            flush=True,
        )
        for q in pending:
            print(f"  {q['id']}  {q.get('category', '')}  {q['question']}")
        if not args.run:
            print(
                "No workflow calls. Each question can involve generation, validation, "
                "a revision, revalidation and multiple tool calls."
            )
            return 0
    status = 0
    if args.run and pending:
        print(f"Run directory: {directory}", flush=True)
        # Never pass expected answers or source references into the agent.
        payload = [{"id": q["id"], "question": q["question"]} for q in pending]
        command = [
            "go",
            "run",
            "./scripts/evaluation/workflow",
            "-run",
            "-dir",
            str(directory),
            "-timeout",
            f"{args.timeout}s",
        ]
        status = subprocess.run(
            command, input=json.dumps(payload), text=True
        ).returncode
        attempts = read_jsonl(path) if path.exists() else []  # type: ignore
    if not attempts:
        raise ValueError("No saved attempts. No report generated.")
    render(directory, meta, attempts, args.threshold)
    latest = {r["id"]: r for r in attempts}
    if args.run and any(
        q["id"] not in latest or latest[q["id"]].get("error") for q in pending
    ):
        return 1
    return status


def main():
    args = arguments()
    if args.report_only or args.resume:
        directory = (args.run_dir or args.resume).resolve()
        meta = json.loads((directory / "metadata.json").read_text(encoding="utf-8"))
        args.threshold = args.threshold or meta["threshold"]
        args.timeout = args.timeout or meta["timeout_seconds"]
    else:
        args.timeout = args.timeout or 180
        args.threshold = args.threshold or 0.50
        args.dataset = args.dataset or BASE / "datasets/001_banking_qa_sample.jsonl"
        items = select(args)
        now = datetime.now().astimezone()
        meta = dict(
            dataset=str(args.dataset.resolve()),
            created_at=now.isoformat(),
            git_revision=revision(),
            timeout_seconds=args.timeout,
            threshold=args.threshold,
            questions=items,
        )
        if not args.run:
            # A preview requires neither an output directory nor an application config.
            return process(args, None, meta)
        root = BASE / "output/answers" / args.dataset.stem
        root.mkdir(parents=True, exist_ok=True)
        directory = Path(
            tempfile.mkdtemp(prefix=now.strftime("%Y%m%d_%H%M%S_"), dir=root)
        )
        (directory / "metadata.json").write_text(
            json.dumps(meta, indent=2, ensure_ascii=False), encoding="utf-8"
        )
    # Exclude simultaneous paid resumes of the same checkpoint.
    with (directory / "metadata.json").open() as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        return process(args, directory, meta)


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (ValueError, OSError, KeyError) as exc:
        raise SystemExit(f"Answer evaluation stopped: {exc}") from exc
