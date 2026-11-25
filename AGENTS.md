# Project Instructions

## Git Commits

- Use conventional commit messages (`feat:`, `fix:`, `refactor:`, `test:`, `chore:`).
- Keep commit messages concise.
- Do not commit unless explicitly asked.
- Preserve manually specified author and committer dates.
- When asked to commit, stage only files relevant to the requested changes.
- Never amend or rewrite existing commits unless explicitly requested.

## Development

- Prefer simple, readable implementations over unnecessary abstractions.
- Preserve existing behavior unless explicitly asked to change it.
- Do not add or run tests unless explicitly requested.
- Avoid unrelated changes.
- Explain important architectural decisions briefly.
- Follow standard Go conventions and formatting.
- Use the standard library where practical; avoid unnecessary dependencies.
- Propagate `context.Context` through operations involving I/O, external services, and potentially long-running execution.
- Keep configuration and secrets outside application code.

## Project Structure

The project follows a modular Go application structure.

```text
.
├── cmd/
│   └── server/
│       └── main.go
├── internal/
│   ├── api/
│   │   ├── handlers/
│   │   └── routes/
│   ├── agent/
│   ├── config/
│   └── middleware/
├── configs/
├── .env.example
├── .gitignore
├── go.mod
├── go.sum
└── README.md
```

### Directory Responsibilities

#### `cmd/server/`
Application entry point.

- Initialize application configuration and dependencies.
- Initialize and start the HTTP server.
- Handle OS signals and graceful shutdown.
- Keep business logic out of `main.go`.

#### `internal/api/`
HTTP API implementation.

- `handlers/`: HTTP request handlers, response serialization and status codes.
- `routes/`: Route registration and handler wiring.

Handlers should remain thin and delegate application logic to the appropriate internal package.

#### `internal/agent/`
Google ADK integration and agent orchestration.

- Agent initialization and configuration.
- Model configuration and ADK integration.
- Agent instructions and execution.
- Agent workflows and orchestration.
- Tool registration and integration.

Keep agent-specific logic here. Do not put HTTP routing or database implementation in this package.

#### `internal/config/`
Application configuration.

- Environment variable loading.
- Configuration structures.
- Defaults and validation.
- Centralized configuration access.

Do not scatter environment variable access throughout the application.

#### `internal/middleware/`
Reusable Gin HTTP middleware.

- Request logging.
- Recovery.
- Request context and correlation IDs.
- Authentication and authorization when introduced.

#### `configs/`
Non-secret application configuration files, if required.

Environment-specific secrets and credentials must not be committed.

## File Placement and Migration Guidelines

When translating functionality from the existing Python implementation:

1. Identify the responsibility of the original Python module before deciding where it belongs.
2. Place the implementation in the corresponding Go package based on responsibility, not merely the original filename.
3. Keep HTTP concerns in `api`, agent orchestration in `agent`, configuration in `config`, and HTTP middleware in `middleware`.
4. Avoid creating packages for individual files unless they represent a meaningful responsibility.
5. Do not place unrelated functionality into existing packages simply because they are convenient.
6. Introduce new packages under `internal/` when a distinct responsibility requires them.
7. Keep package dependencies explicit and avoid circular dependencies.
8. Define interfaces at the consumer boundary when they provide useful decoupling. Avoid interfaces without a concrete need.
9. Do not translate Python abstractions mechanically. Use idiomatic Go implementations while preserving required behavior.
10. Do not migrate unrelated functionality or introduce new features as part of a file translation.

## Architecture Boundaries

Keep the following responsibilities independently replaceable:

- **Evaluation:** Dataset management, evaluation execution, scoring and reporting.
- **Storage:** Document/chunk persistence, metadata and embedding storage.
- **Search:** Query embedding, retrieval, ranking and context assembly.
- **Agents:** Tool orchestration, model interaction and response generation.
- **Validation:** Answer correctness, grounding and response validation.
- **Security:** PII protection, input/output security and access controls.

These components should communicate through explicit contracts rather than depending on each other's internal implementations.

Do not introduce these packages prematurely. Add them as the corresponding functionality is migrated.

## Migration Guidelines

- Treat the existing Python implementation as the behavioral reference.
- Understand the existing implementation before translating it.
- Preserve externally observable behavior unless a redesign is explicitly agreed upon.
- Keep migration changes scoped to the requested component.
- Do not assume existing Python architecture must be reproduced exactly in Go.
- Discuss significant architectural changes before implementing them.
- Do not modify the existing Python implementation unless explicitly requested.

Dependency mapping (Python -> Go):
fastapi              -> Gin
uvicorn              -> net/http
google-adk[db]       -> google.golang.org/adk/v2
litellm              -> Google ADK model integration
google-cloud-dlp     -> cloud.google.com/go/dlp
firebase-admin       -> firebase.google.com/go/v4
psycopg              -> github.com/jackc/pgx/v5
asyncpg              -> github.com/jackc/pgx/v5
SQLAlchemy           -> GORM
structlog            -> log/slog
requests             -> net/http
python-dotenv        -> os
