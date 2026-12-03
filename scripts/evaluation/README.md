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
