
.PHONY: install adk run test db-ui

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
