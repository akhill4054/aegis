# Aegis

A zero-trust, AI-powered banking assistant built with Go and Google ADK. It uses Gemini on Vertex AI, PostgreSQL with pgvector for policy retrieval, Google Cloud DLP for PII protection, and Firebase Authentication to protect API endpoints with Bearer ID tokens.

The system retrieves relevant banking policies and uses a multi-agent loop to generate and validate responses. It maintains audit logs for traceability and supports buffered and SSE-based streaming responses.

See the [CI/CD runbook](docs/ci-cd.md) for GitHub setup, releases and rollback, and the [infrastructure guide](docs/infrastructure.md) for Terraform and Cloud Run configuration.

## Project Structure

```text
.
├── cmd/
│   ├── adk/                  # ADK web UI runner
│   └── server/               # HTTP server entrypoint
├── .github/                  # Pull request checks and manual releases
├── docs/                     # Infrastructure guide and CI/CD runbook
├── infra/terraform/          # Bootstrap, environment roots and modules
├── internal/
│   ├── agent/                # ADK agents, workflows, callbacks, and tools
│   ├── api/                  # HTTP handlers, routes, schemas, and SSE helpers
│   ├── audit/                # Audit logging models and repository
│   ├── auth/                 # Authentication helpers
│   ├── chat/                 # Chat orchestration service
│   ├── config/               # Environment loading and configuration
│   ├── middleware/           # Gin HTTP middleware
│   ├── platform/             # Database, logger, server, and usage helpers
│   ├── search/               # Embeddings and pgvector policy search
│   └── security/pii/         # Cloud DLP and mock PII protection
├── migrations/               # SQL schema migrations
├── scripts/
│   ├── evaluation/           # Retrieval and answer evaluation scripts and datasets
│   └── ingestion/            # Document preparation and seeding scripts
├── tools/                    # Local developer utilities (e.g., DB UI)
├── .env.example
├── Makefile
├── go.mod
└── go.sum
```

## Prerequisites

- Go `1.26.12` or later
- PostgreSQL with the `pgvector` extension
- Existing Firebase Authentication project for the HTTP server
- Ollama or Vertex AI for embeddings and chat
- Vertex AI for Gemini chat and Cloud DLP with an existing KMS key for cloud PII protection when selected
- Application Default Credentials (ADC) for Google integrations
- [`air`](https://github.com/air-verse/air) for live reload (`go install github.com/air-verse/air@latest`)

## Setup

1. Copy `.env.example` to an ignored `.env` if one does not already exist. Review [local development](docs/infrastructure.md#local-development) and [database bootstrap](docs/infrastructure.md#database-bootstrap) first.
2. Authenticate locally with Google Cloud:

   ```sh
   gcloud auth application-default login
   gcloud config set project YOUR_PROJECT_ID
   ```

3. Install dependencies:

   ```sh
   make install
   ```

## Makefile Commands

| Command | Description |
| --- | --- |
| `make install` | Download Go module dependencies (`go mod download`). |
| `make run` | Run the HTTP server (`./cmd/server`) with live reload via `air`. |
| `make adk` | Run the ADK web UI (`./cmd/adk`) with live reload via `air`. |
| `make test` | Run all Go tests (`go test ./...`). |
| `make db-ui` | Launch the database UI (`tools/db_ui.sh`). |
| `make ingest INPUT_DIR=<path>` | Ingest documents from `<path>` (`scripts/ingestion/ingest.sh`). |
| `make eval [DATASET=<path>] [TOP_K=<n>] [THRESHOLD=<f>] [FILTER_IDS_RAW=<ids>] [ARGS="..."]` | Run retrieval evaluation (`scripts/evaluation/evaluate.sh`). |
| `make eval-answers [LIMIT=3]` | Preview final answer evaluation for free. See [execution and cost controls](scripts/evaluation/README.md#final-answer-evaluation). |
| `make eval-answers-report RUN_DIR=<path>` | Rescore saved answers and regenerate the offline report. |

Without `air`, you can also start the server directly with `go run ./cmd/server`.

## License

This project is licensed under the Apache License 2.0. See [LICENSE](./LICENSE) for details.
