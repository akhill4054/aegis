
.PHONY: install adk run test db-ui ingest eval

install:
	go mod download

adk:
	go run ./cmd/adk web api webui

run:
	go run ./cmd/server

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
