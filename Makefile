
.PHONY: install adk run web dev test test-go test-py db-ui ingest eval

PYTHON_BIN := $(shell if [ -x .venv/bin/python ]; then echo .venv/bin/python; else echo python3; fi)

AIR_FLAGS := --build.include_ext "go,yaml,yml,json" \
	--build.exclude_dir "assets,tmp,vendor,testdata,scripts,bin,dist,.venv,venv,web" \
	--build.send_interrupt true \
	--build.kill_delay "500ms" \
	--misc.clean_on_exit true

# Install Go module and frontend dependencies.
# Usage: make install
install:
	go mod download
	npm --prefix web install

# Run the ADK web/API server with live reload via air.
# Usage: make adk
adk:
	@command -v air >/dev/null 2>&1 || { echo "air not found; install with: go install github.com/air-verse/air@latest"; exit 1; }
	air --build.cmd "go build -o ./tmp/adk ./cmd/adk" --build.bin "./tmp/adk" --build.args_bin "web -write-timeout 5m -read-timeout 5m api -sse-write-timeout 5m webui" $(AIR_FLAGS)

# Run the main HTTP server with live reload via air.
# Usage: make run
run:
	@command -v air >/dev/null 2>&1 || { echo "air not found; install with: go install github.com/air-verse/air@latest"; exit 1; }
	air --build.cmd "go build -o ./tmp/server ./cmd/server" --build.bin "./tmp/server" $(AIR_FLAGS)

# Run the frontend dev server with HMR / auto-restart on config and env changes.
# Usage: make web
web:
	npm --prefix web run dev

# Run the Go HTTP server and frontend dev server together.
# Usage: make dev
dev:
	@trap 'trap - INT TERM; kill -TERM $$api_pid $$web_pid 2>/dev/null; wait $$api_pid $$web_pid 2>/dev/null' INT TERM; \
	$(MAKE) run & api_pid=$$!; \
	$(MAKE) web & web_pid=$$!; \
	wait $$api_pid $$web_pid

# Run both Go and Python test suites with verbose output and unbuffered prints.
# Usage: make test
test: test-go test-py

# Run Go tests with verbose output, logs/prints enabled, and coverage summary.
# Usage: make test-go
# Example: make test-go GO_TEST_ARGS="-run TestPreprocess ./internal/embeddings/..."
test-go:
	go test -v -count=1 -cover ./... $(GO_TEST_ARGS)

# Run Python tests with verbose output and unbuffered stdout/prints (stdlib unittest).
# Usage: make test-py
# Example: make test-py PY_TEST_ARGS="-s scripts/evaluation -p 'test_*.py'"
test-py:
	PYTHONUNBUFFERED=1 $(PYTHON_BIN) -m unittest discover -v $(if $(PY_TEST_ARGS),$(PY_TEST_ARGS),-s scripts -p "test_*.py")

# Launch the local database UI helper script.
# Usage: make db-ui
db-ui:
	bash tools/db_ui.sh

# Run the PDF ingestion and knowledge-base seeding pipeline for a directory.
# Usage: make ingest INPUT_DIR=<path/to/dir>
# Example: make ingest INPUT_DIR=scripts/ingestion/input
ingest:
	@if [ -z "$(INPUT_DIR)" ]; then \
		echo "Usage: make ingest INPUT_DIR=<path/to/dir>"; \
		exit 1; \
	fi
	./scripts/ingestion/ingest.sh "$(INPUT_DIR)"

# Run the retrieval evaluation pipeline (Go search + Python scoring).
# Usage: make eval [MIN_TERM_COVERAGE=<float>] [DATASET=<path>] [TOP_K=<n>] [THRESHOLD=<float>] [FILTER_IDS_RAW=<ids>] [INSPECT_EVAL=1] [SEARCH_OUTPUT=<path>] [OUTPUT=<path>] [ARGS="..."]
# Example: make eval DATASET=scripts/evaluation/datasets/001_banking_qa_sample.jsonl TOP_K=5 THRESHOLD=0.6 INSPECT_EVAL=1
eval:
	./scripts/evaluation/evaluate.sh \
		$(if $(DATASET),"$(DATASET)") \
		$(if $(MIN_TERM_COVERAGE),--min-term-coverage "$(MIN_TERM_COVERAGE)") \
		$(if $(TOP_K),--top-k "$(TOP_K)") \
		$(if $(THRESHOLD),--threshold "$(THRESHOLD)") \
		$(if $(FILTER_IDS_RAW),--filter-ids-raw "$(FILTER_IDS_RAW)") \
		$(if $(filter 1 true yes on,$(INSPECT_EVAL)),--inspect-eval) \
		$(if $(SEARCH_OUTPUT),--search-output "$(SEARCH_OUTPUT)") \
		$(if $(OUTPUT),--output "$(OUTPUT)") \
		$(ARGS)

.PHONY: eval-answers eval-answers-report
# Paid execution requires RUN=1 on this make invocation and a question selection.
eval-answers:
	PYTHON_BIN="$(PYTHON_BIN)" ./scripts/evaluation/evaluate_answers.sh $(if $(and $(filter command,$(origin RUN)),$(filter 1,$(RUN))),--run)

eval-answers-report:
	PYTHON_BIN="$(PYTHON_BIN)" ./scripts/evaluation/evaluate_answers.sh --report-only
