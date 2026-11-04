# Aegis Go Backend

A minimal Go/Gin backend bootstrap for migrating the existing Python-based banking GenAI assistant. The Python implementation is not modified. The Go service currently exposes a health check and initializes an ADK Gemini agent boundary; banking tools and model requests are not implemented.

## Prerequisites

- Go 1.26.12 or later (required by the selected Google ADK Go v2.11.0 release)
- Google Cloud project with Vertex AI API enabled
- Google Cloud CLI for local Application Default Credentials (ADC)

The Go toolchain can automatically download a newer Go toolchain when `GOTOOLCHAIN=auto` (the default) is enabled.

## Dependencies

Dependencies are declared in `go.mod` and checksummed in `go.sum`. Download them with:

```sh
go mod download
```

The direct dependencies are Gin for HTTP routing and middleware, and Google ADK Go v2 for agent initialization.

## Local development

Copy `.env.example` to `.env`, update the Google Cloud project if needed, and export the values before starting the server. For example:

```sh
cp .env.example .env
set -a
source .env
set +a
go run ./cmd/server
```

The server listens on `HOST:PORT` (defaults to `127.0.0.1:8080`). Check it with:

```sh
curl http://127.0.0.1:8080/health
```

The health endpoint returns `{"status":"ok"}`. Press Ctrl-C or send SIGTERM for graceful shutdown.

## Vertex AI authentication

Configure a Google Cloud project and location using `GOOGLE_CLOUD_PROJECT` and `GOOGLE_CLOUD_LOCATION`, set `GOOGLE_GENAI_USE_VERTEXAI=true`, and choose `GEMINI_MODEL`. The application uses Vertex AI and ADC; it does not read or include service-account key files.

For local development, authenticate using:

```sh
gcloud auth application-default login
gcloud config set project YOUR_PROJECT_ID
```

Ensure the authenticated identity has permission to use Vertex AI in the selected project and that the Vertex AI API is enabled. No credentials are committed to this repository.

## Tests

Run all unit tests with:

```sh
go test ./...
```

Build the server with:

```sh
go build ./cmd/server
```
