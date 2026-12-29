#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
umask 077
if [[ -z "${PYTHON_BIN:-}" ]]; then
    PYTHON_BIN=python3
    if [[ -x .venv/bin/python ]]; then PYTHON_BIN=.venv/bin/python; fi
fi
exec "$PYTHON_BIN" -m scripts.evaluation.answers.evaluate "$@"
