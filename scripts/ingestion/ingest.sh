#!/usr/bin/env bash
set -euo pipefail

usage() {
    echo "Usage: $(basename "$0") <input_dir>" >&2
    exit 1
}

if [[ $# -lt 1 || -z "${1:-}" ]]; then
    echo "Error: input directory argument is required." >&2
    usage
fi

if [[ ! -d "$1" ]]; then
    echo "Error: input directory does not exist or is not a directory: $1" >&2
    exit 1
fi

INPUT_DIR="$(cd "$1" && pwd)"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

if [[ -n "${PYTHON_BIN:-}" ]]; then
    :
elif [[ -x "$REPO_ROOT/.venv/bin/python" ]]; then
    PYTHON_BIN="$REPO_ROOT/.venv/bin/python"
else
    PYTHON_BIN="python3"
fi

echo "==> Starting document ingestion pipeline"
echo "    Input directory : $INPUT_DIR"
echo "    Python runtime  : $PYTHON_BIN"
echo "    Repository root : $REPO_ROOT"

echo ""
echo "==> Step 1/2: Parsing and chunking documents (prepare_documents.py)..."
"$PYTHON_BIN" "$SCRIPT_DIR/prepare_documents.py" "$INPUT_DIR"
echo "==> Step 1/2 complete: Documents prepared successfully."

echo ""
echo "==> Step 2/2: Seeding documents and policy chunks (scripts/ingestion/seed)..."
cd "$REPO_ROOT"
go run "$SCRIPT_DIR/seed/main.go"
echo "==> Step 2/2 complete: Knowledge base seeded successfully."

echo ""
echo "==> Ingestion pipeline finished successfully."
