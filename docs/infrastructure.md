# Aegis infrastructure

## Terraform foundation

Local application development needs no Terraform setup. The two Terraform roots
under `infra/terraform/envs` currently declare configuration and a non-secret
`stack` output only. The module directories reserve space for Phase 3.

Use Terraform 1.6 or later in the 1.x series. Keep each root's
`.terraform.lock.hcl` in version control. Review provider upgrades together.

| Root | Resource prefix | GCS state prefix | Example database |
| --- | --- | --- | --- |
| dev | aegis-dev | aegis/dev | custom |
| prod | aegis-prod | aegis/prod | cloud_sql |

Use the default Terraform workspace in each root. Each root fixes its environment
and supplies default labels for resources supporting them (`application`,
`environment`, `managed_by`). Use the same explicit project ID in both roots
for a shared project or distinct IDs for separate projects.

## Local validation

From the repository root, run the following with the GCS backend disabled.
Initialization downloads the Google provider. Validation checks the configuration
structure only. It does not verify input values, cloud access or runtime support.

```sh
terraform fmt -check -recursive infra/terraform
for stack in dev prod; do
  terraform -chdir="infra/terraform/envs/$stack" init -backend=false -input=false
  terraform -chdir="infra/terraform/envs/$stack" validate
done
```

## Environment inputs

Copy `terraform.tfvars.example` to `terraform.tfvars` inside each root. Replace
the project placeholder and review the region for data residency. All selections
are explicit and independent of the environment.

| Input | Values | Purpose |
| --- | --- | --- |
| database_provider | cloud_sql, custom | Managed PostgreSQL or an existing pgx-compatible database |
| llm_provider | vertex_ai, custom | Gemini or an external model endpoint |
| embedding_provider | vertex_ai, custom | Vertex AI embeddings or an external embedding endpoint |

These are infrastructure inputs only. They do not change Go environment variables.
The application currently supports Ollama embeddings only, with a 768-dimensional
database schema. Its custom chat path uses Ollama's OpenAI-compatible interface
and shares the Ollama base URL with embeddings. Keep the existing embedding model
until a coordinated re-embedding migration. Firebase remains external.

Keep credentials, database URLs and secret payloads out of Terraform, including
local variable files. Use secret references for future runtime configuration.

## Private GCS state bootstrap

Perform this once **after approval for cloud costs and resource creation**.
The bucket must exist before backend initialization and remain independent of
the application stacks.

1. Choose a state project and storage location. Prefer a separate globally unique
   bucket per environment. A shared bucket requires distinct prefixes and separate
   access controls. Prefixes alone do not isolate permissions.
2. Have the bootstrap administrator create a Standard Cloud Storage bucket in
   the selected project with uniform bucket-level access and public access
   prevention enforced. Enable object versioning. Set a lifecycle policy for
   older versions consistent with the recovery window and storage budget.
3. Restrict state and lock object access to the corresponding Terraform operators
   and automation identity. For dedicated buckets, grant Storage Object Admin
   at the bucket level to those identities. Keep application runtime identities
   out of state access. Check inherited access before use.
4. Authenticate locally using Application Default Credentials. In the chosen
   root copy `backend.hcl.example` to `backend.hcl`, supply the bucket name
   without `gs://`, and verify the environment prefix. Keep credentials out
   of this file. For a fresh checkout or after backend-disabled validation,
   run the following from that root.

```sh
terraform init -backend-config=backend.hcl
```

Stop if an existing state location differs. Review and back up the current
state before any migration. To recover an older version, suspend writers,
preserve the current object, review the selected generation and restore it
under the same object name. Review the resulting plan before resuming changes.
Never delete the bucket during application teardown.

## Server container

Build from the repository root with Docker BuildKit. Omit the platform flag for
a native local build on an ARM machine.

```sh
docker build --platform linux/amd64 -t aegis:local .
```

The builder compiles `./cmd/server` with CGO disabled. Go embeds the agent Skills
at build time. The distroless image runs the binary directly as UID/GID 65532.
It contains no migration scripts. Prepare the database before starting the server.
Startup can modify the ADK session schema.

For local execution, prepare an ignored `.env.docker` using the application
settings in `.env.example`. Supply real values at runtime, including a reachable
database and the existing Firebase configuration. Provide any required local
credentials through a read-only mount and set `GOOGLE_APPLICATION_CREDENTIALS`
to the path inside the container. Never copy credentials into the image.
On Docker Desktop, use `host.docker.internal` for host services such as Ollama.
Container localhost addresses the container itself.

```sh
docker run --rm --env-file .env.docker -e HOST=0.0.0.0 -e PORT=8080 \
  -p 127.0.0.1:8080:8080 aegis:local
```

The image defaults to Gin release mode and listens on all interfaces on port
8080. Keep the host binding above to override the loopback default in the
example environment file. On Cloud Run, use the injected `PORT`.

Use an external HTTP probe for `GET /health` on the configured port. The route
returns HTTP 200 once the server is listening. It checks process responsiveness
only. Cloud Run probe configuration belongs to Phase 3. The image has no shell
or in-container probe command.
