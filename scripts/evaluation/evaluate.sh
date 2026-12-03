#!/usr/bin/env bash
set -euo pipefail

usage() {
    cat >&2 <<EOF
Usage: $(basename "$0") [dataset_jsonl] [options]

Options:
  --top-k <n>                  Positive cutoff or comma-separated list (default: 1,3,5,10)
  --threshold <float>          Fact-token coverage threshold in (0, 1] (default: 0.5)
  --mode <mode>                Retrieval mode: semantic, keyword, hybrid, or all (default: all)
  --compare                    Compare all three evaluation modes
  --min-term-coverage <float>  Minimum query term fraction for keyword and hybrid (default: 0.30)
  --filter-ids-raw <ids>       Comma-separated question IDs to evaluate
  --inspect-eval               Show detailed match retrieval log in Python evaluator
  --search-output <path>       Optional path for Go search results JSONL
  --output <path>              Optional path to write full JSON evaluation report
  -h, --help                   Show this help message
EOF
    exit "${1:-1}"
}

DATASET=""
TOP_K="1,3,5,10"
THRESHOLD=""
MODE="all"
MIN_COVERAGE=""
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
        --min-term-coverage)
            [[ $# -ge 2 ]] || usage
            MIN_COVERAGE="$2"
            shift 2
            ;;
        --mode)
            [[ $# -ge 2 ]] || { echo "Error: --mode requires a value." >&2; usage; }
            MODE="$2"
            shift 2
            ;;
        --compare)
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
            usage 0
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

RUN_ROOT="$SCRIPT_DIR/output/${DATASET_NAME%.*}"
mkdir -p "$RUN_ROOT"
RUN_DIR="$(mktemp -d "$RUN_ROOT/$(date +%Y%m%d_%H%M%S)_XXXXXX")"
if [[ -z "$SEARCH_OUTPUT" ]]; then
    SEARCH_OUTPUT="$RUN_DIR/search.jsonl"
fi

if [[ -n "${PYTHON_BIN:-}" ]]; then
    :
elif [[ -x "$REPO_ROOT/.venv/bin/python" ]]; then
    PYTHON_BIN="$REPO_ROOT/.venv/bin/python"
else
    PYTHON_BIN="python3"
fi

if [[ "$MODE" == "all" ]]; then
    SEARCH_DIR="$(dirname "$SEARCH_OUTPUT")"
    SEARCH_BASE="$(basename "$SEARCH_OUTPUT")"
    if [[ "$SEARCH_BASE" == *.* ]]; then
        SEARCH_STEM="${SEARCH_BASE%.*}"
        SEARCH_EXT=".${SEARCH_BASE##*.}"
    else
        SEARCH_STEM="$SEARCH_BASE"
        SEARCH_EXT=".jsonl"
    fi
fi

GO_ARGS=(
    "-dataset" "$DATASET_ABS"
    "-top-k" "$TOP_K"
    "-mode" "$MODE"
    "-embedding-cache" "$SCRIPT_DIR/output/.embeddings"
    "-output" "$SEARCH_OUTPUT"
)
if [[ -n "$MIN_COVERAGE" ]]; then
    GO_ARGS+=("-min-term-coverage" "$MIN_COVERAGE")
fi
PY_ARGS=("$DATASET_ABS" "--compare-results")
if [[ "$MODE" == "all" ]]; then
    for mode in semantic keyword hybrid; do
        PY_ARGS+=("$mode=$SEARCH_DIR/$SEARCH_STEM.$mode$SEARCH_EXT")
    done
else
    PY_ARGS+=("$MODE=$SEARCH_OUTPUT")
fi
PY_ARGS+=("--top-k" "$TOP_K")
PY_ARGS+=("--run-dir" "$RUN_DIR")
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
echo "    Run directory   : $RUN_DIR"
echo "    Keyword coverage: ${MIN_COVERAGE:-configured default}"
echo "    Top K           : $TOP_K"
echo "    Python runtime  : $PYTHON_BIN"
echo "    Repository root : $REPO_ROOT"

cd "$REPO_ROOT"

echo ""
echo "==> Step 1/2: Running Go retrieval search (scripts/evaluation/search)..."
go run "$SCRIPT_DIR/search" "${GO_ARGS[@]}"
echo "==> Step 1/2 complete: Search results saved."

echo ""
echo "==> Step 2/2: Running Python retrieval evaluation (scripts/evaluation/retrieval/evaluate.py)..."
"$PYTHON_BIN" -m scripts.evaluation.retrieval.evaluate "${PY_ARGS[@]}"
