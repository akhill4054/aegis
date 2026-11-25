
.PHONY: install adk run test db-ui

install:
	go mod download

adk:
	@echo "ADK web launcher is not configured for this Go project yet. Use 'make run' to start the server."

run:
	go run ./cmd/server

test:
	go test ./...

db-ui:
	bash tools/db_ui.sh
