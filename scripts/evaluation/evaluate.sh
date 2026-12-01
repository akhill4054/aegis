#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat >&2 <<EOF
Usage: $(basename "$0") [dataset_jsonl] [options]

Options:
  --top-k <n>                  Number of top policy chunks to retrieve (default: 3)
  --threshold <float>          Fact-token coverage threshold in (0, 1] (default: 0.5)
  --mode <mode>                Retrieval mode: semantic, keyword, hybrid, or all (default: hybrid)
  --compare                    Run semantic, keyword, and hybrid together and print side-by-side comparison
  --filter-ids-raw <ids>       Comma-separated question IDs to evaluate
  --inspect-eval               Show detailed match retrieval log in Python evaluator
  --search-output <path>       Optional path for Go search results JSONL
  --output <path>              Optional path to write full JSON evaluation report
  -h, --help                   Show this help message
EOF
    exit 1
}

DATASET=""
TOP_K="3"
THRESHOLD=""
MODE="hybrid"
COMPARE=false
FILTER_IDS_RAW=""
INSPECT_EVAL=false
SEARCH_OUTPUT=""
REPORT_OUTPUT=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --top-k)
            [[ $# -ge 2 ]] || { echo "Error: --top-k requires a value." >&2; usage; }
            TOP_K="$2"
            shift 2
            ;;
        --threshold)
            [[ $# -ge 2 ]] || { echo "Error: --threshold requires a value." >&2; usage; }
            THRESHOLD="$2"
            shift 2
            ;;
        --mode)
            [[ $# -ge 2 ]] || { echo "Error: --mode requires a value." >&2; usage; }
            MODE="$2"
            shift 2
            ;;
        --compare)
            COMPARE=true
            MODE="all"
            shift
            ;;
        --filter-ids-raw)
            [[ $# -ge 2 ]] || { echo "Error: --filter-ids-raw requires a value." >&2; usage; }
            FILTER_IDS_RAW="$2"
            shift 2
            ;;
        --inspect-eval)
            INSPECT_EVAL=true
            shift
            ;;
        --search-output)
            [[ $# -ge 2 ]] || { echo "Error: --search-output requires a value." >&2; usage; }
            SEARCH_OUTPUT="$2"
            shift 2
            ;;
        --output)
            [[ $# -ge 2 ]] || { echo "Error: --output requires a value." >&2; usage; }
            REPORT_OUTPUT="$2"
            shift 2
            ;;
        -h|--help)
            usage
            ;;
        -*)
            echo "Error: unknown option: $1" >&2
            usage
            ;;
        *)
            if [[ -n "$DATASET" ]]; then
                echo "Error: unexpected extra argument: $1" >&2
                usage
            fi
            DATASET="$1"
            shift
            ;;
    esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
DEFAULT_DATASET="$SCRIPT_DIR/datasets/001_banking_qa_sample.jsonl"

if [[ -z "$DATASET" ]]; then
    DATASET="$DEFAULT_DATASET"
fi

if [[ ! -f "$DATASET" ]]; then
    echo "Error: dataset file does not exist: $DATASET" >&2
    exit 1
fi

DATASET_ABS="$(cd "$(dirname "$DATASET")" && pwd)/$(basename "$DATASET")"
DATASET_NAME="$(basename "$DATASET_ABS")"

if [[ -z "$SEARCH_OUTPUT" ]]; then
    SEARCH_OUTPUT="$SCRIPT_DIR/output/$DATASET_NAME"
fi

if [[ -n "${PYTHON_BIN:-}" ]]; then
    :
elif [[ -x "$REPO_ROOT/.venv/bin/python" ]]; then
    PYTHON_BIN="$REPO_ROOT/.venv/bin/python"
else
    PYTHON_BIN="python3"
fi

if [[ "$MODE" == "all" ]]; then
    COMPARE=true
fi

if [[ "$COMPARE" == true ]]; then
    SEARCH_DIR="$(dirname "$SEARCH_OUTPUT")"
    SEARCH_BASE="$(basename "$SEARCH_OUTPUT")"
    if [[ "$SEARCH_BASE" == *.* ]]; then
        SEARCH_STEM="${SEARCH_BASE%.*}"
        SEARCH_EXT=".${SEARCH_BASE##*.}"
    else
        SEARCH_STEM="$SEARCH_BASE"
        SEARCH_EXT=".jsonl"
    fi
    SEMANTIC_OUTPUT="$SEARCH_DIR/${SEARCH_STEM}.semantic${SEARCH_EXT}"
    KEYWORD_OUTPUT="$SEARCH_DIR/${SEARCH_STEM}.keyword${SEARCH_EXT}"
    HYBRID_OUTPUT="$SEARCH_DIR/${SEARCH_STEM}.hybrid${SEARCH_EXT}"
fi

GO_ARGS=(
    "-dataset" "$DATASET_ABS"
    "-top-k" "$TOP_K"
    "-mode" "$MODE"
    "-output" "$SEARCH_OUTPUT"
)
if [[ "$COMPARE" == true ]]; then
    PY_ARGS=(
        "$DATASET_ABS"
        "--compare-results"
        "semantic=$SEMANTIC_OUTPUT"
        "keyword=$KEYWORD_OUTPUT"
        "hybrid=$HYBRID_OUTPUT"
        "--top-k" "$TOP_K"
    )
else
    PY_ARGS=(
        "$DATASET_ABS"
        "--search-results" "$SEARCH_OUTPUT"
        "--top-k" "$TOP_K"
    )
fi

if [[ -n "$FILTER_IDS_RAW" ]]; then
    GO_ARGS+=("-filter-ids-raw" "$FILTER_IDS_RAW")
    PY_ARGS+=("--filter-ids-raw" "$FILTER_IDS_RAW")
fi
if [[ -n "$THRESHOLD" ]]; then
    PY_ARGS+=("--threshold" "$THRESHOLD")
fi
if [[ "$INSPECT_EVAL" == true ]]; then
    PY_ARGS+=("--inspect-eval")
fi
if [[ -n "$REPORT_OUTPUT" ]]; then
    PY_ARGS+=("--output" "$REPORT_OUTPUT")
fi

echo "==> Starting retrieval evaluation pipeline"
echo "    Dataset         : $DATASET_ABS"
echo "    Mode            : $MODE"
echo "    Search output   : $SEARCH_OUTPUT"
echo "    Top K           : $TOP_K"
echo "    Python runtime  : $PYTHON_BIN"
echo "    Repository root : $REPO_ROOT"

cd "$REPO_ROOT"

echo ""
echo "==> Step 1/2: Running Go retrieval search (scripts/evaluation/search)..."
go run "$SCRIPT_DIR/search" "${GO_ARGS[@]}"
echo "==> Step 1/2 complete: Search results written to $SEARCH_OUTPUT"

echo ""
echo "==> Step 2/2: Running Python retrieval evaluation (scripts/evaluation/retrieval/evaluate.py)..."
"$PYTHON_BIN" -m scripts.evaluation.retrieval.evaluate "${PY_ARGS[@]}"
echo "==> Step 2/2 complete: Evaluation finished successfully."

echo ""
echo "==> Retrieval evaluation pipeline finished successfully."
