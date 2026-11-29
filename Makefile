
.PHONY: install adk run test db-ui ingest eval

AIR_FLAGS := --build.include_ext "go,yaml,yml,json" \
	--build.exclude_dir "assets,tmp,vendor,testdata,scripts,bin,dist,.venv,venv" \
	--build.send_interrupt true \
	--build.kill_delay "500ms" \
	--misc.clean_on_exit true

install:
	go mod download

adk:
	@command -v air >/dev/null 2>&1 || { echo "air not found; install with: go install github.com/air-verse/air@latest"; exit 1; }
	air --build.cmd "go build -o ./tmp/adk ./cmd/adk" --build.bin "./tmp/adk" --build.args_bin "web -write-timeout 3m -read-timeout 3m api -sse-write-timeout 3m webui" $(AIR_FLAGS)

run:
	@command -v air >/dev/null 2>&1 || { echo "air not found; install with: go install github.com/air-verse/air@latest"; exit 1; }
	air --build.cmd "go build -o ./tmp/server ./cmd/server" --build.bin "./tmp/server" $(AIR_FLAGS)

test:
	go test ./...

db-ui:
	bash tools/db_ui.sh

ingest:
	@if [ -z "$(INPUT_DIR)" ]; then \
		echo "Usage: make ingest INPUT_DIR=<path/to/dir>"; \
		exit 1; \
	fi
	./scripts/ingestion/ingest.sh "$(INPUT_DIR)"

eval:
	./scripts/evaluation/evaluate.sh $(if $(DATASET),"$(DATASET)") $(if $(TOP_K),--top-k $(TOP_K)) $(if $(THRESHOLD),--threshold $(THRESHOLD)) $(if $(FILTER_IDS_RAW),--filter-ids-raw $(FILTER_IDS_RAW)) $(ARGS)
