# Retrieval evaluation

From the repository root, use the configured application database and embedding
provider with the existing Python environment (see requirements.txt).

```sh
make eval
make eval TOP_K=3,5 MIN_TERM_COVERAGE=0.4 THRESHOLD=0.6
make eval ARGS="--mode hybrid" TOP_K=3
./scripts/evaluation/evaluate.sh scripts/evaluation/datasets/002_banking_qa_sample.jsonl
```

The default dataset is 001_banking_qa_sample.jsonl. Default cutoffs are 1, 3, 5 and 10.

| Default mode | Retrieval |
| --- | --- |
| semantic | Cosine distance with the configured distance limit |
| keyword | Ranked OR matches with minimum query term coverage |
| hybrid | Production reciprocal rank fusion of semantic and keyword results |

Keyword evaluation and the keyword branch of hybrid search use the same
repository query as the app. Each chunk must match at least the configured
fraction of distinct English query lexemes. `POLICY_MIN_TERM_COVERAGE` defaults
to 0.30. Override it for both evaluation modes with `--min-term-coverage` or
`make eval MIN_TERM_COVERAGE=0.40`. The answer scoring threshold
(`--threshold`) applies independently to all three modes.

`--compare` and `--mode all` select the same modes. Use `--filter-ids-raw`
with comma-separated IDs to narrow the dataset. Use `--inspect-eval` for
detailed terminal output at the largest K.

The runner embeds each question once for semantic and hybrid search.
It caches vectors under `output/.embeddings/` using the provider, model,
dimensions and question text as the key. Clear this directory to force fresh
embeddings after model or preprocessing changes. Cached questions are excluded
from embedding latency, so a fully cached run reports N/A. Keyword-only runs
skip embedding. Each mode queries the database at each K
(12 retrievals per question by default). Hybrid's candidate limit depends on K,
so smaller cutoffs can return different rankings. Timings use nearest-rank
percentiles. Retrieval includes result mapping and excludes embedding.
The terminal reports timing and outcome comparisons at the largest K.

## Reading a run

Each run creates `output/<dataset>/<timestamp>_<suffix>/` under scripts/evaluation.
The terminal prints absolute report paths as OSC 8 links on interactive terminals.
Open report.html directly in a browser to change K, filter questions, or expand
a row to see retrieved chunks. It works offline with no external assets.
Treat the report and raw data as sensitive since they contain document text.

- `search.<mode>.jsonl` stores ranked chunks and timings for each question.
  Single-mode runs use `search.jsonl`. The largest K uses `search_result`
  and other cutoffs use `smaller_results`.
- `metrics.json` contains aggregates and comparison IDs by K.
- `metadata.json` records sources, settings, generation time and Git revision.
- `--output <path>` additionally exports full scored JSON with the largest K
  at the top level and all cutoffs under `by_k`. Explicit output paths can
  overwrite previous files. `--search-output` overrides the raw results path.

A hit means at least one chunk meets the expected answer's lexical coverage
threshold (default 0.5). Combined coverage pools the retrieved chunks.
A hybrid win means only hybrid hit in that pair, a loss means only the
baseline hit, and ties include shared misses. Deltas are percentage points.
Unique hits count questions hit by exactly one mode. Recall, MRR and nDCG
require expected_chunk_ids and show N/A when unavailable.

## Regenerate offline

Set RUN to a saved all-mode directory and use the original dataset and
recorded cutoffs. Repeat any ID filter used during retrieval.

```sh
.venv/bin/python -m scripts.evaluation.retrieval.evaluate \
  scripts/evaluation/datasets/001_banking_qa_sample.jsonl \
  --compare-results semantic="$RUN/search.semantic.jsonl" \
    keyword="$RUN/search.keyword.jsonl" hybrid="$RUN/search.hybrid.jsonl" \
  --top-k 1,3,5,10 --threshold 0.6 --run-dir "$RUN/rescored"
```

For legacy JSONL without cutoff metadata, specify only the original K.

## Final answer evaluation

This opt-in pipeline executes the final chat workflow. Standard `make eval`
continues to run retrieval only. Preview and offline scoring require Python
3.10+ with the existing environment. They never initialize the application,
access a provider or connect to PostgreSQL.

### Preview and select questions

```sh
make eval-answers
make eval-answers LIMIT=3
make eval-answers CATEGORY=conditional LIMIT=2
make eval-answers FILTER_IDS_RAW="SBI_DEPOSITORS_RIGHTS-001,RBI_KYC_MASTER-011"
```

Set `DATASET` to another JSONL path if needed. By default the runner uses
001_banking_qa_sample.jsonl. It filters by ID and category before taking the
first LIMIT matches in file order. Blank lines and lines starting with //
or # are ignored. Each row needs a question and expected_answer. Use stable
unique IDs. Optional fields include category, document_code,
relevant_source_references and expected_facts (both lists of strings).

### Paid execution

**These commands can incur charges.** A run requires an explicit `RUN=1`
on the Make command line and a selection, resume directory or `ALL=1`.
The separate shell entrypoint accepts `--run` with `--limit`, `--category`,
`--filter-ids-raw`, `--resume` or `--all`. A selection limits questions, not
the number of model calls or total spend.

```sh
make eval-answers RUN=1 LIMIT=3 TIMEOUT=180
make eval-answers RUN=1 CATEGORY=conditional
make eval-answers RUN=1 ALL=1
```

The Go runner uses the application's configured database, PII service, models,
tools, validator and revision policy, without needing a running HTTP server.
It sends only the question as user input. Each question gets a fresh in-memory
ADK session and a local audit recorder. The evaluator never stores evaluation
turns in the app's persistent chat or audit tables. A question can incur
generation, tool, embedding, validation, revision, revalidation and protection
costs. The runner is sequential, with a 180-second default context deadline
per question. There are no automatic evaluator retries.

### Resume and rescore

Use the directory printed at startup as RUN_DIR in the examples below.

```sh
make eval-answers RESUME="$RUN_DIR"
make eval-answers RUN=1 RESUME="$RUN_DIR"
make eval-answers RUN=1 RESUME="$RUN_DIR" RETRY_FAILED=1
make eval-answers-report RUN_DIR="$RUN_DIR"
make eval-answers-report RUN_DIR="$RUN_DIR" THRESHOLD=0.65
```

Resume uses the saved dataset selection and skips all recorded attempts.
RETRY_FAILED selects only the latest execution errors, including timeouts.
A rejected answer is a completed workflow result. Each attempt is appended
and synced before starting the next. A hard interruption before the checkpoint
may leave a billed question pending. Preview the selection before resuming.
Only one process can update a run at once. The runner checks recorded model
and retrieval settings on resume. Start a new run if prompts or policies change.

The report-only target always stays offline. It regenerates metrics and HTML
from saved answers, using the original scoring threshold unless overridden.
Scoring uses the latest attempt per question. Usage totals include every
attempt, including errors and retries. Counts depend on provider metadata and
exclude calls without reported usage. No dollar estimate or LLM judge is used.

### Files and interpretation

Runs are stored under `scripts/evaluation/output/answers/<dataset>/<run-id>/`.
Keep these files private. They can contain sensitive prompts, detokenized
answers, reference data and tool arguments.

| File | Contents |
| --- | --- |
| metadata.json | Selected dataset snapshot, original threshold, timeout, timestamp and Git revision |
| runtime.json | Model, embedding provider, retrieval thresholds and PII mode |
| answers.jsonl | One row per attempt with question, final answer, interaction ID, decision, retry count, stage timings, usage, error and ordered tool_calls |
| metrics.json | Offline diagnostics, category and workflow aggregates, pending IDs and usage |
| report.html | Self-contained dashboard and filterable question explorer |

Each tool call records the model-provided ID (sometimes empty), agent, tool
name, arguments, request offset and any observed response offset in milliseconds
from the start of the turn. Status is requested, responded or error. A response
indicates an observed tool event, not a guarantee that its content was correct.
The recorder excludes raw tool responses, intermediate drafts and model thoughts.
The HTML and metrics omit tool arguments.

Term coverage uses the retrieval scorer's lexical matching. The default review
threshold is 0.50. Numeric matching compares sets after normalizing common
Indian amounts, percentages and durations. It cannot detect swapped limits,
distinguish every unit or verify reasoning. Citation checks recognize document
codes and page markers. Reference matching looks for expected text in the answer.
These signals help prioritize manual review and do not establish grounding.
Quality and approval rates exclude execution errors. Numeric and reference
rates use only applicable questions. Approval after revision uses revised
turns only. Latency includes failed attempts in the latest results.
