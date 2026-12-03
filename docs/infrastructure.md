# Aegis infrastructure

Start with the [CI/CD runbook](ci-cd.md) for the GitHub environment matrix, first rollout and recovery procedures.

## Architecture and readiness

This repository defines a deployment baseline. No live rollout is implied.
For a release decision, use the [handover checklist](#operational-handover).
For local work, start with [local development](#local-development).
For cloud inputs, see [configuration profiles](#configuration-profiles).
For retirement, follow [teardown](#infrastructure-teardown).

```mermaid
flowchart LR
  Client[Authorized internal caller] -->|Cloud Run IAM| Run[Cloud Run server]
  Run -->|Verify chat and feedback tokens| Firebase[Existing Firebase Auth]
  Run -->|Secret references| Secrets[Secret Manager]
  Run --> DLP[Cloud DLP]
  DLP --> KMS[Existing KMS key]
  Run -->|Managed database| Proxy[Cloud SQL Auth Proxy]
  Proxy -->|Private IP| SQL[(Cloud SQL PostgreSQL 16)]
  Run -->|Custom database| DB[(External PostgreSQL)]
  Run -->|Chat or embeddings| Vertex[Vertex AI]
```

The diagram shows alternatives. Each environment selects one PostgreSQL
backend and one chat model. Cloud Run uses Vertex AI for both model operations.
Cloud Run hosts one server per enabled environment. Its proxy sidecar exists
only with managed SQL. PostgreSQL stores ADK sessions, audit and feedback
records, policy documents and vectors. The ingestion and evaluation tools
run separately from the server image.

The [operator bootstrap](../infra/terraform/bootstrap/) manages Terraform
automation identities. The [environment roots](../infra/terraform/envs/)
manage services and runtime configuration. GitHub Actions publishes images
and controls releases through short-lived identities. Operators retain
ownership of database initialization, secret versions, existing keys, Firebase,
external endpoints and approvals. The [CI/CD runbook](ci-cd.md) covers the
first release and the separate application and infrastructure rollback paths.

**Data handling matters before rollout.** The [chat service](../internal/chat/chat.go)
passes raw prompts and responses to the [audit repository](../internal/audit/repository/audit.go).
By default the repository stores both raw fields. Set `audit_store_raw = false`
(`AUDIT_STORE_RAW=false`) to omit new raw prompt and response values on
success and failure. This leaves existing rows, backups, sanitized fields,
feedback, error details and ADK session data unchanged. Verify the deployed
image supports this flag before relying on it, including during rollback. The embedding client can
also log query text at debug level. Restrict database, log and backup access,
review retention and deletion requirements, and use synthetic inputs until
the data owner approves the complete path.

## Local development

Local PostgreSQL, Ollama chat and Ollama embeddings require no Terraform stack.
The [server entry point](../cmd/server/main.go) still initializes Firebase.
Use an existing development Firebase project and suitable local credentials.
Fully offline authenticated operation is unsupported. Firebase defaults to the
Google Cloud project. Set `firebase_project_id` (`FIREBASE_PROJECT_ID`)
to verify tokens issued by a different Firebase project. Confirm the intended
token audience for each environment. Vertex AI and DLP keep the stack project.

1. Install the Go version from [go.mod](../go.mod). Prepare a local pgvector
   database using [database bootstrap](#database-bootstrap). Ensure the
   selected chat and embedding models are available on the local Ollama host.
2. Start with [.env.example](../.env.example) in an ignored local .env. The
   example below selects local inference and mock DLP. Supply DATABASE_URL
   privately before startup. Set GOOGLE_CLOUD_PROJECT and override
   FIREBASE_PROJECT_ID if needed. Only Vertex AI chat requires
   GOOGLE_CLOUD_LOCATION and GEMINI_MODEL in the application.
3. Start with `go run ./cmd/server` or `make run` with air installed.
   Startup pings PostgreSQL and can migrate ADK tables. Use only a local
   development database. See [server container](#server-container) for Docker.

```dotenv
APP_ENV=dev
HOST=127.0.0.1
PORT=8080
LOG_LEVEL=info
GOOGLE_CLOUD_PROJECT=YOUR_DEV_FIREBASE_PROJECT
GOOGLE_CLOUD_LOCATION=us
GEMINI_MODEL=gemini-3.5-flash-lite
DLP_MODE=mock
USE_LOCAL_MODEL=true
LOCAL_MODEL=qwen3.5:9b
LOCAL_MODEL_THINK=true
OLLAMA_BASE_URL=http://127.0.0.1:11434
EMBEDDING_PROVIDER=ollama
EMBEDDING_MODEL=nomic-embed-text
EMBEDDING_DIMENSIONS=768
POLICY_MAX_DISTANCE=0.50
```

Mock DLP is for synthetic development data only. Production rejects it.
Cloud mode additionally needs DLP_KEY_NAME and DLP_WRAPPED_KEY. The latter
is a sensitive base64 value supplied outside source control. Model calls
can incur charges.

### Application provider settings

| Variable | Behavior |
| --- | --- |
| `LLM_PROVIDER` | Explicit `vertex_ai` or `ollama` takes precedence. When blank, `USE_LOCAL_MODEL=true` selects Ollama and the default is Vertex AI. |
| `OLLAMA_CHAT_BASE_URL` | Optional Ollama chat endpoint. Defaults to `OLLAMA_BASE_URL`. Ollama chat still requires `LOCAL_MODEL_THINK`. |
| `OLLAMA_EMBEDDING_BASE_URL` | Optional embedding endpoint. Defaults independently to `OLLAMA_BASE_URL`. |
| `EMBEDDING_PROVIDER` | Defaults to `ollama`. Set `vertex_ai` (alias `vertex-ai`) for Gemini embeddings. |
| `EMBEDDING_MODEL` and `EMBEDDING_DIMENSIONS` | Supply the existing corpus model. Dimensions default to 768. |
| `EMBEDDING_LOCATION` | Defaults to `GOOGLE_CLOUD_LOCATION`. Ollama ignores this setting. |

Supply HTTP(S) base URLs without credentials, query strings or fragments.
The shared URL can be omitted when each active Ollama client has its own
override. Ingestion and evaluation load embedding settings without requiring
chat settings. Cloud DLP still needs its project and key configuration during
ingestion. Changing endpoints does not migrate stored vectors. Verify that
the target serves the same model and preprocessing profile.

The application exposes GET /health without Firebase authentication. POST
/chat supports buffered JSON and SSE with `stream=true`. PUT
/chat/:interaction_id/feedback records feedback. Chat and feedback require
a Firebase bearer token. Cloud Run adds its own ingress and IAM checks.

## Terraform foundation

Local application development needs no Terraform setup. The roots under
`infra/terraform/envs` now define billable cloud infrastructure. Do not apply
them without approval. Cloud Run is optional during infrastructure bootstrap.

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
for root in infra/terraform/bootstrap infra/terraform/envs/dev infra/terraform/envs/prod; do
  terraform -chdir="$root" init -backend=false -input=false
  terraform -chdir="$root" validate
done
```

## Environment inputs

Copy `terraform.tfvars.example` to `terraform.tfvars` inside each root. Replace
the project placeholder and review the region for data residency. All selections
are explicit and independent of the environment.

| Input | Values | Purpose |
| --- | --- | --- |
| database_provider | cloud_sql, custom | Managed PostgreSQL or an existing pgx-compatible database |
| llm_provider | vertex_ai | Gemini chat |
| embedding_provider | vertex_ai | Gemini embeddings at 768 dimensions |

The cloud stacks accept only Vertex AI for chat and embeddings. Local
application provider options remain independent. Keep credentials, database
URLs and secret payloads out of Terraform. Use numeric Secret Manager versions.

## Configuration profiles

Both database options use the same Vertex AI prediction grant and Cloud Run
secret references. If APIs are managed centrally, confirm the platform owner
has enabled `aiplatform.googleapis.com`.

| Database selection | Connectivity |
| --- | --- |
| `custom` | Direct pgx connection to an already reachable PostgreSQL server |
| `cloud_sql` | Private IP through the Cloud SQL Auth Proxy sidecar |

### Vertex AI location and model

The examples use [Gemini 3.5 Flash-Lite](https://docs.cloud.google.com/gemini/platform/models/gemini/3-5-flash-lite)
with the US multi-region endpoint. Google lists it as a
[replacement for the retired Gemini 2.5 Flash](https://docs.cloud.google.com/vertex-ai/generative-ai/docs/learn/model-versions).
Set `vertex_location = "us"` inside the `cloud_run` object in each stack.
Locally set
`GOOGLE_CLOUD_LOCATION=us`. Keep the hosting region separate, for example
`region = "us-central1"`. A US multi-region endpoint does not guarantee
processing in Iowa. Confirm the approved data boundary before use.

If vertex_location is omitted, the existing region fallback remains in
effect. For this model the module checks the documented location list.
Standard PayGo supports global, us and eu. Confirm access and billing mode
before selecting asia-south1. Other models need their own availability check.
Existing local settings and the GitHub stack variable must be updated separately.
Review function calling, response validation and SSE behavior in dev before
promoting a new model. Changing a model is independent of image promotion.

### Development cloud

Start with the [dev example](../infra/terraform/envs/dev/terraform.tfvars.example).
A cost-conscious profile uses custom PostgreSQL, Vertex AI chat and embeddings
and a maximum of one server instance. For private dependencies, the following
excerpt selects an existing VPC. Omit existing_vpc only if all dependencies
are reachable without it.

```hcl
database_provider  = "custom"
llm_provider       = "vertex_ai"
embedding_provider = "vertex_ai"
existing_vpc       = { network = "app-vpc", subnetwork = "app-run" }
```

### Production cloud

Start with the [prod example](../infra/terraform/envs/prod/terraform.tfvars.example).
The baseline uses private Cloud SQL, Vertex AI chat and embeddings and up to
three instances.

```hcl
database_provider  = "cloud_sql"
llm_provider       = "vertex_ai"
embedding_provider = "vertex_ai"
run_subnet_cidr    = "10.41.0.0/24"
```

Both excerpts supplement the full example files. Set project_id, region,
manage_project_apis and dlp_key_name for each stack. Keep cloud_run omitted
until the image, data and secret versions exist. The commented service blocks
show exactly where to put image digests, endpoint and version identifiers.
The examples leave federation, alerts and repository promotion access off.
Review those choices before rollout. A custom database still needs a runtime
DATABASE_URL secret in Cloud Run.

### Vertex embedding adapter

The [Vertex adapter](../internal/embeddings/vertex.go) targets
`gemini-embedding-001` at 768 dimensions with Application Default Credentials,
`GOOGLE_CLOUD_PROJECT` and `EMBEDDING_LOCATION` (defaults to
`GOOGLE_CLOUD_LOCATION`). Set `EMBEDDING_PROVIDER=vertex_ai` and
`EMBEDDING_MODEL=gemini-embedding-001` in the application environment.
Ollama endpoints are only required for clients that use Ollama.
Keep the current Ollama settings until the corpus and retrieval threshold
have been verified for the new model. There is no cross-provider fallback.

Queries use `RETRIEVAL_QUERY` and chunks use `RETRIEVAL_DOCUMENT`.
Each request carries one preprocessed input. The adapter requests no
truncation and rejects truncated responses. Review oversized chunks before
re-ingesting. A failed batch returns no partial vectors. Queries and document
workers share four concurrent request slots per adapter, with up to three
SDK attempts per input, a 60-second request deadline and a 120-second
batch deadline. These limits do not cap total usage across instances.

### Changing embedding models

The [knowledge schema](../migrations/003_knowledge.sql) stores VECTOR(768).
The client checks vector length, but a different model can produce incompatible
vectors of the same length. The schema does not enforce model identity.

1. Record the existing model artifact, dimension, [preprocessing](../internal/embeddings/preprocess/preprocess.go)
   revision and retrieval threshold with the corpus release. Confirm the
   ingestion, evaluation and serving configurations agree. Stop if provenance
   is unknown. An Ollama model name alone cannot identify a mutable artifact.
2. Treat a provider, model or dimension change as a separate application and
   data migration. A new dimension requires a schema change. Preserve the
   existing document and query preprocessing paths and review the distance
   threshold for the new model.
3. Re-embed the full corpus into an isolated target. Never append incompatible
   vectors to the serving corpus. Review retrieval quality before moving query
   generation and the corpus together. Preserve the previous endpoint and
   corpus for rollback. Rolling back just the image can leave queries and
   stored vectors incompatible.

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
3. Restrict state and lock object access to authorized operators. Use the
   Phase 4B bootstrap grants for automation. Do not grant bucket-wide object
   administration to workflow identities. Keep application runtime identities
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
only. Cloud Run configures both startup and liveness probes. The image has no shell
or in-container probe command.

## Phase 3A — project services and identities

These definitions have not been applied. Keep the deployment identity separate
from the operator responsible for infrastructure and state. The initial operator
needs project lookup, Service Usage and project IAM management, identity and
custom role administration, repository and secret metadata management, plus
permission to update IAM on the existing KMS key. Use a separately authorized
bootstrap identity. Never give the deployer project IAM administration.

### Before provisioning

- Enable Service Usage and ensure project lookup is available to the bootstrap
  identity. For dedicated projects set `manage_project_apis = true`. For a
  shared project set it to false in both roots and centrally enable the union
  of APIs in both `services.tf` files. Removing a managed API from the stack
  leaves it enabled to avoid interrupting other workloads.
- The baseline uses Artifact Registry, Cloud KMS, Resource Manager, Sensitive
  Data Protection, IAM, Cloud Run and Secret Manager. Either Vertex selection
  adds the Vertex AI API. Managed PostgreSQL adds SQL Admin. GitHub federation
  adds IAM Credentials and Security Token Service.
- Both cloud stacks assume cloud DLP. Supply the existing CryptoKey resource
  name as `dlp_key_name`. Use distinct keys for each environment. Ensure the
  [DLP service agent](https://docs.cloud.google.com/iam/docs/service-agents)
  exists before binding key access. If the key is in another project, its
  administrator must authorize the binding there. The DLP agent receives
  decrypt access on that key only. Shared projects share a DLP service agent
  and project-level permissions. Prefer separate projects for isolation.
- Each stack defines a single-region Secret Manager container for
  `DLP_WRAPPED_KEY`. Only custom PostgreSQL adds `DATABASE_URL`.
  An authorized operator must add versions separately
  before deployment. Keep [wrapped key material](https://docs.cloud.google.com/sensitive-data-protection/docs/create-wrapped-key)
  and connection strings out of Terraform. The containers have a destroy
  guard. Review retention and recovery requirements before removing the guard
  or the resource definitions during teardown.

### Access boundaries

The runtime gets [DLP User](https://docs.cloud.google.com/iam/docs/roles-permissions/dlp)
and access to the selected stack's runtime secrets. It receives the prediction
permission for Vertex AI. Only managed PostgreSQL adds the project-level
Cloud SQL Client and Cloud SQL Instance User roles. Review shared-project
access and restrict database membership to the intended instance.
Firebase remains external. The deployer can publish to the environment's
Docker repository and act as its runtime identity. Treat deployment access as
privileged. The Cloud Run module creates an environment-specific custom
[release role](https://docs.cloud.google.com/run/docs/reference/iam/roles)
and binds it only to that service. It grants run.services.get,
run.services.update, run.revisions.get and run.operations.get. Service
updates include traffic and template changes. The role grants no creation,
deletion or IAM administration. Check inherited access separately.

An operator must review role creation and binding changes, including removal
of any prior Run Developer binding managed by the stack. The automated plan
policy excludes IAM changes. Confirm revision reads, operation polling and
traffic updates with the deployment account during the first dev rollout.
Use unique commit tags for immutable images and deploy by digest.

### GitHub federation

Leave `github = null` until the repository and protected environments are ready.
Then supply an object containing the numeric GitHub `owner_id` and
`repository_id` as strings. Each stack has its own optional pool. Its
[OIDC trust condition](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)
requires a manual dispatch from main, the matching dev or prod GitHub environment
and the corresponding deploy-dev.yml or deploy-prod.yml workflow under
`.github/workflows/`. Protect main and require approval for prod in GitHub.
Only the deployment account accepts this federation. Terraform automation
uses the independent Phase 4B trust configuration. No JSON keys are needed.

## Phase 3B — PostgreSQL and private networking

| Database | Existing VPC | Managed resources |
| --- | --- | --- |
| custom | omitted | No database or network resources |
| custom | supplied | No database or network resources. Cloud Run uses the existing subnet |
| cloud_sql | omitted | Dedicated VPC, regional subnet, private services access, instance, database and IAM user |
| cloud_sql | supplied | Instance, database and IAM user on a preconfigured network |

Local development needs only the application's existing PostgreSQL configuration.
Dev defaults to custom in the example. Select the provider independently in each
stack. Changing away from managed SQL removes resources from the desired state.
Back up and migrate data before changing providers or replacing a network.

### Networking

A new network uses a configurable Cloud Run subnet (dev 10.40.0.0/24, prod
10.41.0.0/24) and a separate automatically allocated /24 for private services
access in one region. Check address space against planned routes before use.
The stack adds Compute Engine API for VPC use and Service Networking API when
creating the private connection. The bootstrap operator needs network, range,
peering and Cloud SQL administration permissions where applicable.

For an existing network set `existing_vpc` to the network and subnet names
in the same project. Verify regional subnet capacity, DNS, firewall rules and
routes to any private custom endpoints. For managed SQL, the network owner
must already have configured private services access with available address
space and enabled Service Networking. Terraform does not modify that peering.
Use this option for an existing private PostgreSQL endpoint.
A newly created VPC does not provide a route to a developer machine.

The Cloud Run module attaches [Direct VPC egress](https://docs.cloud.google.com/run/docs/configuring/vpc-direct-vpc)
when the vpc output is present. Use private range routing for internal endpoints.
No paid connector or NAT gateway is defined. Public endpoints requiring a fixed
egress IP need a separate design.

### Connections

- **Custom PostgreSQL** — supply a complete PostgreSQL URI as DATABASE_URL
  in a version of `aegis-dev-database-url` or `aegis-prod-database-url`
  outside Terraform. Set `cloud_run.database_secret_version` to the numeric
  version string. Cloud Run resolves the reference as `DATABASE_URL` using
  the runtime identity. No SQL proxy is created. Use verified TLS for remote connections, including
  `sslmode=verify-full`, matching DNS and a trusted CA. The application's
  key-value converter drops TLS query parameters. A local database must be
  reachable from the runtime network.
- **Cloud SQL** — PostgreSQL 16 Enterprise uses private IP only and requires
  a connector. Cloud Run starts a pinned [Cloud SQL Auth Proxy v2](https://docs.cloud.google.com/sql/docs/postgres/connect-auth-proxy)
  sidecar with `--private-ip`, the cloud_sql connection name and a loopback
  listener on 127.0.0.1 port 5432. Pin a v2 build that supports
  [lazy refresh](https://github.com/GoogleCloudPlatform/cloud-sql-proxy/blob/main/cmd/root.go).
  The module sets `--lazy-refresh` so connection information can refresh on
  demand when CPU is throttled between requests. Wait for proxy readiness before starting
  Aegis because it pings PostgreSQL immediately. Allow outbound API access on
  TCP 443 and private database connectivity on TCP 3307. The proxy uses
  [automatic IAM database authentication](https://docs.cloud.google.com/sql/docs/postgres/iam-logins)
  with `--auto-iam-authn` and the Cloud Run runtime identity. The server gets
  a passwordless `DATABASE_URL` environment value with the URL-encoded IAM
  username, loopback port 5432 and database name. Only the local proxy hop
  uses `sslmode=disable`. The proxy encrypts the remote connection and renews
  credentials. Omit `database_secret_version` for Cloud SQL.

### Existing password-based Cloud SQL deployments

Use a separate operator change window. This transition includes user and IAM
changes outside the automated apply policy. Back up the database and state,
plan for a possible instance restart and preserve the old database login.
The existing database secret has `prevent_destroy`. Removing its key from
Terraform management can block the transition.

1. With the old revision and secret access intact, stage the instance flag,
   runtime IAM roles and IAM database user. Arrange the database grants below.
2. Before adopting the final stack, transfer management of the old secret
   and its runtime accessor binding to a retained operator-managed configuration
   without deleting either resource. Review the state transition independently.
   Stop if the proposed change destroys the secret or revokes rollback access.
3. Remove `database_secret_version`, update the pinned proxy if needed and
   verify IAM connectivity on a new revision before completing cutover.
   Retire the legacy login, secret and binding separately only after rollback
   revisions and other clients no longer depend on them.

### Database bootstrap

1. Keep migration and application roles separate. For custom PostgreSQL,
   provision the application credentials outside Terraform. For Cloud SQL,
   Terraform enables `cloudsql.iam_authentication` and registers the runtime
   service account as a [PostgreSQL IAM user](https://docs.cloud.google.com/sql/docs/postgres/add-manage-iam-users).
   Use the unescaped `cloud_sql.database_user` output for SQL grants, quoted
   as a PostgreSQL identifier. The name omits `.gserviceaccount.com`.
   Administrators and ingestion jobs need their own authorized connection paths.
2. In the target database enable [pgvector](https://docs.cloud.google.com/sql/docs/postgres/extensions)
   with `CREATE EXTENSION IF NOT EXISTS vector;` using an authorized role.
3. On a fresh database run migrations/001_audit.sql, 002_feedback.sql and
   003_knowledge.sql in order with stop-on-error enabled. Record completed
   migrations externally. These scripts are not safe to replay blindly.
4. IAM login alone grants no application table privileges. Before creating
   the service, grant the runtime database user CONNECT on the target database,
   schema USAGE, required table permissions and required sequence access.
   By default ADK migrates session tables at startup and needs schema creation
   privileges and table ownership. To separate ownership, prepare the ADK
   schema with the matching ADK version under the migration role before
   setting `adk_auto_migrate = false` (`ADK_AUTO_MIGRATE=false`). Repeat
   before upgrades. The numbered SQL scripts do not create these tables.
   Preserve the search path and grant runtime access to the ADK tables.
5. Load policy data separately using the existing embedding model and 768
   dimensions. The extension and schema alone do not populate retrieval data.

The server and ADK launcher ping PostgreSQL once by default. Set
`database_startup_timeout_seconds` (`DATABASE_STARTUP_TIMEOUT_SECONDS`)
to 1–90 for transient connection retries with up to five seconds per ping.
Zero restores the single ping. The window excludes migrations and other
initialization. Leave room within the 120-second server startup probe budget.

### Cost and recovery

Both instances are zonal and **not highly available**. Cloud SQL incurs ongoing
compute, SSD and backup costs even if Cloud Run scales to zero. Disk automatic
growth is enabled. The optional dev instance uses db-f1-micro and retains three
automated backups. Production starts at db-custom-1-3840 with 14 automated
backups and seven days of transaction logs for point-in-time recovery. Review
capacity, regional availability, backup location and recovery requirements
before approval.

Production enables [Terraform and API deletion protection](https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance)
and protects the logical database from Terraform deletion. For approved
teardown first verify a restorable independent backup. Remove the database and
instance guards in a separately reviewed change while the resources still exist.
Then remove the database and instance before releasing private services access.
Never remove externally managed networking as part of stack teardown.

## Phase 3C — Cloud Run

### First revision

1. Leave `cloud_run` unset while preparing the registry, IAM, database and
   secret versions. This skips only the service and its deployment binding.
   Other selected resources, including managed SQL, can still incur costs.
2. Before enabling the service, publish the Linux AMD64 server to the stack's
   image path. Confirm database migrations, ADK permissions, Firebase project,
   KMS key, model availability and database reachability. For Cloud SQL also
   select a reviewed v2 proxy digest from the official proxy repository.
3. Use the commented `cloud_run` block in the environment example. Supply
   sha256 digests and numeric Secret Manager version IDs. Never put payloads
   in these fields. Pin `wrapped_key_version` for both providers and
   `database_secret_version` only for custom PostgreSQL. For Cloud SQL,
   confirm the runtime database grants first. Update version IDs for rotation and retain
   old versions while rollback revisions depend on them.
4. Review and approve the infrastructure change separately. A new revision
   starts the application and can trigger ADK migrations. The deployer receives
   service-level update access only after initial creation. Production has
   Terraform deletion protection. Removing the block requests service deletion.

### Runtime and access

The server listens on the injected PORT (8080) and uses cloud DLP. Both
startup and liveness use GET /health. For managed SQL the server waits for
the proxy's HTTP /readiness on 9090. Only the server is configured for ingress.
Custom PostgreSQL omits the proxy and uses the supplied database URI directly.

| Setting | Dev | Prod |
| --- | --- | --- |
| Service name | aegis-dev-server | aegis-prod-server |
| Minimum instances | 0 | 0 |
| Default maximum instances | 1 | 3 |
| Concurrent requests per instance | 8 | 8 |
| Request timeout including SSE | 900 seconds | 900 seconds |

The server and optional proxy each have 1 vCPU and 512 MiB, following the
[Gen2 memory minimum](https://docs.cloud.google.com/run/docs/configuring/services/memory-limits).
Budget for long-lived streams occupying concurrency slots. The instance limits
do not cap model spend. Review database connection limits before increasing them.

Ingress is internal and IAM checks remain enabled. By default the module
grants no invocation access. Operators can list user-managed service account
emails in `cloud_run.invoker_service_accounts` to grant `roles/run.invoker`
on this service. Review inherited access separately. Each caller still needs
an internal network path. For protected chat
requests use [Cloud Run service authentication](https://docs.cloud.google.com/run/docs/authenticating/service-to-service)
with a Google ID token for the service URI in X-Serverless-Authorization and
the Firebase bearer token in Authorization. Direct public clients cannot use
this baseline. The service URI output does not grant access.

### Model compatibility and releases

Set both `llm_provider` and `embedding_provider` to `"vertex_ai"`. Previous
custom model selections fail validation. Remove obsolete endpoint and local
model fields. Keep model settings inside the existing `cloud_run` object
and synchronize the approved inputs with `TF_VARS_DEV_JSON` or
`TF_VARS_PROD_JSON`. Verify model availability in each location.

```hcl
embedding_model      = "gemini-embedding-001"
embedding_dimensions = 768
embedding_location   = "us-central1"
```

The embedding model and dimensions above are the only supported values.
If omitted, the embedding location inherits `vertex_location`, then the
stack region. The optional `policy_max_distance` overrides the application
default of 0.50. Calibrate it for the selected corpus.

Before changing providers, deploy a compatible server image and verify the
[corpus migration](#changing-embedding-models) and rollback target. Terraform
does not re-embed data or inspect the corpus. Coordinate dev traffic with the
database switch because a new revision can immediately serve requests.
Discard pending plans after updating stack inputs. IAM changes or API
enablement require the operator path under the existing CI update policy.

Terraform owns the initial server image, proxy digest, environment and runtime
settings. Subsequent releases update only the container named server by digest.
Terraform ignores the first container's image and service traffic routing.
Keep server first and update the bootstrap digest before any service recreation.
Rollback can route traffic to a known good revision while its secrets and
database schema remain compatible. Review traffic settings before the next
infrastructure change. Production releases pin traffic to a verified revision.

## Phase 3D — cost controls

### Monthly alerts

Budgets are off until an operator sets the optional `budget` object shown in
each stack's terraform.tfvars.example. Use the billing account ID attached to
the project and an approved positive whole amount in that account's currency.
The example value is illustrative. The ID and budget settings enter Terraform
state. No billing credentials belong in these inputs.

- **Two projects** — configure one budget per project with independent amounts.
- **Shared project** — choose one stack to own the combined budget. Leave the
  other unset. A project filter covers both environments, unrelated workloads
  in that project and unlabelled charges such as model calls. It excludes
  services billed to other projects. Keep the owning stack until alerts are
  no longer needed or transfer ownership before teardown.
- Enable `billingbudgets.googleapis.com` in the API consumer project if APIs
  are managed centrally. The Terraform operator needs permission to manage
  budgets on the billing account and use the API. Neither the server nor the
  image deployment identity receives billing access.

The calendar-month budget tracks spending before credits. The default actual
alerts are 25%, 50%, 80% and 100%. Custom fractions must include 1. A separate
forecast alert triggers at 100%. Without a destination, Terraform omits
`all_updates_rule` and uses default billing notifications. To include project
owners, set `budget.monitoring_notification_channels` to existing email channel
resource names, set `budget.pubsub_topic` to an existing topic, or provide both.
The rule keeps default billing recipients enabled. Verify recipient coverage
and destination permissions before deployment.
[Budget notifications](https://docs.cloud.google.com/billing/docs/how-to/budgets)
can lag usage and do not stop requests or impose a spending cap.

At an unexpected alert, review billing by project, service and SKU. Pause
optional evaluations, ingestion and model traffic at their source. Check for
retries, long prompts, large retrieved contexts and repeated agent calls.
Review production impact before interrupting live traffic. Cloud Run scaling
limits cannot constrain token consumption or local clients using Vertex AI.

### Monthly planning examples

Illustrative USD list prices for 730 hours in us-central1 with US multi-region
inference. Recheck the linked rates and billing currency before provisioning. These estimates omit discounts,
taxes and free tiers unless stated. They are component estimates, not a quote.

| Component | Assumption | Estimated monthly cost |
| --- | --- | ---: |
| Custom PostgreSQL | No managed instance, external hosting priced separately | $0 Cloud SQL |
| [Dev Cloud SQL](https://cloud.google.com/sql/pricing) | Optional db-f1-micro at $0.0105/hour plus 10 GiB SSD | $9.37 |
| [Prod Cloud SQL](https://cloud.google.com/sql/pricing) | Zonal Enterprise, 1 vCPU at $0.0413/hour, 3.75 GiB at $0.007/GiB-hour and 10 GiB SSD | $51.01 |
| [Cloud Run](https://cloud.google.com/run/pricing) | 10 active instance-hours of request-based CPU and memory, server alone | $0.91 |
| Cloud Run with SQL proxy | 10 active instance-hours at 2 vCPU and 1 GiB combined | $1.82 |
| [Artifact Registry](https://cloud.google.com/artifact-registry/pricing) | 5 GiB-month of billable storage at about $0.10/GiB-month | $0.50 |
| [Vertex AI](https://cloud.google.com/model-garden/pricing) | Gemini 3.5 Flash-Lite, standard non-global rate for 10M uncached text input tokens at $0.33/M and 2M output tokens including reasoning at $2.75/M | $8.80 |

Under these sample workloads, dev with custom PostgreSQL totals about $10.21
and prod with managed SQL about $62.13 for the listed components. Each assumes
its own 5 GiB of billable images and the same model usage. Sum tokens across
every agent call, including retries. A single chat can make several calls.

Both stacks allow zero idle Cloud Run instances. The default service maximum
is one in dev and three in prod. SQL continues billing while idle. The SSD
assumption uses about $0.17/GiB-month and storage may grow automatically.
Add actual backup and recovery storage, requests, networking, logs, DLP, KMS,
Secret Manager, state storage and any external hosting separately. The estimates above exclude embedding charges.
Account for embedding requests during initial ingestion, re-embedding,
evaluation and live queries. Review project quotas before a bulk load.
Cloud Run instance limits do not constrain separately run ingestion jobs.

### Image retention

[Artifact Registry cleanup](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy)
is configured in preview mode only. The policy selects untagged images older
than 30 days and protects the ten newest versions per package. It deletes
nothing in preview mode. Immutable tagged releases continue to accumulate.
Publish release candidates selectively and monitor total repository storage.

Before any separate approval to enforce cleanup, review dry-run audit logs
against active revisions, rollback digests and the bootstrap image. Preserve
required images regardless of age. Keep immutable release tags enabled.

## Phase 4A — pull request CI

[CI](../.github/workflows/ci.yml) runs on pull requests with read-only repository
access. After its first run, require **PR checks** in the branch rules for main.
This single check verifies change detection and all applicable jobs. It accepts
skipped jobs only when their paths were unaffected. New runs cancel superseded
runs for the same pull request.

| Changed paths | Checks |
| --- | --- |
| Go files, cmd, internal, scripts, go.mod, go.sum, Dockerfile, .dockerignore, migrations, tools, Makefile or .env.example | Repository-wide gofmt, go vet, Go build and Linux AMD64 Docker build |
| infra/terraform | Recursive Terraform formatting and validation of bootstrap, dev and prod with remote backends disabled and read-only provider locks |
| .github/workflows, .github/actions or .github/scripts | Both jobs |
| Every PR including documentation | Change detection, actionlint, Bash syntax, ShellCheck and PR checks |

Migration changes trigger application checks without running SQL.

The workflow uses the Go version in go.mod and Terraform 1.6.6. Runners need
network access for public dependencies and images. CI requires no cloud identity,
application secrets or state bucket access. It does not run application tests,
start the server, publish images, plan infrastructure or deploy changes.

## Phase 4B — Terraform automation identities

The [bootstrap root](../infra/terraform/bootstrap/) is managed separately by
an authorized operator. Its backend and credentials must stay outside both
application stacks and all GitHub jobs. Phase 4C covers the manual workflows.
The existing application deployment pools remain independent.

| GitHub environment | Workflow under .github/workflows | Service account ID |
| --- | --- | --- |
| terraform-plan-dev | terraform-plan.yml | aegis-dev-tf-plan |
| terraform-apply-dev | terraform-apply.yml | aegis-dev-tf-apply |
| terraform-plan-prod | terraform-plan.yml | aegis-prod-tf-plan |
| terraform-apply-prod | terraform-apply.yml | aegis-prod-tf-apply |

Each job gets its own [Workload Identity Federation](https://docs.cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)
pool and GitHub provider. Trust requires the numeric owner and repository IDs,
the matching environment and workflow path, and manual dispatch on main.
Protect main and require review of workflow and infrastructure changes.
Restrict the four environments to main. Configure required reviewers and
prevent self-approval for both apply environments before enabling trust.
OIDC checks the environment name. GitHub must enforce the actual approval.
Each stack defaults to plan only. Set `enable_apply = true` only after
verifying reviewer protection. Otherwise leave apply operator-only.

### Operator sequence after approval

1. Prepare private versioned GCS buckets with uniform bucket-level access.
   Use a separate operator-only bootstrap bucket and the existing environment
   state buckets. Enable IAM, IAM Service Account Credentials, Security Token
   Service, Cloud Resource Manager and Service Usage in each target project.
   Keep these prerequisites enabled even when application deployment
   federation is disabled. The operator needs management access for the
   relevant service accounts, pools, custom roles, project IAM and target
   resource policies, including bucket IAM.
2. Copy the bootstrap backend and variable examples to ignored backend.hcl
   and terraform.tfvars files in that directory. Use the full set of stacks
   on every operation. Omitting a previously managed stack requests removal
   of its automation identities. Project IDs and regions must match the
   application roots. Use the default workspace. The two stacks may share
   a project, but then both jobs can read project-wide infrastructure
   metadata. Separate projects provide stronger isolation.
3. Use the operator identity for initial environment provisioning, including
   creation of remote state, project policies and services. Never give CI
   the operator's credentials. Review the bootstrap plan independently.
   Set the readiness flags only for existing resources, then review the
   resulting grants before enabling the workflows.
4. Map each entry of the bootstrap output `github_environments` to variables
   of the same names in its GitHub environment. The output contains the
   project ID, account email, provider name, state bucket and prefix. No
   service account key or secret payload is required. Before teardown remove
   scoped grants while their targets still exist and keep bootstrap state
   available until all identities have been retired.

### Authorization boundaries

Both jobs can refresh project infrastructure metadata, read their
`aegis/<env>/default.tfstate` object and manage the matching `default.tflock`.
Only apply can write that state. The planner can create private plan objects
and apply can read them under the same stack’s plans prefix. [GCS listing](https://docs.cloud.google.com/storage/docs/access-control/iam)
is bucket-wide, so object names in a shared bucket are visible to both jobs.
Use dedicated state buckets to isolate names. Review inherited grants because
conditional bindings cannot narrow permissions granted elsewhere.

For managed PostgreSQL set `stacks.<env>.cloud_sql_iam = true` in bootstrap
before enabling automated refresh. This independent flag adds project-level
`cloudsql.users.list` to the refresh role for plan and apply so the Google
provider can read the IAM user. It defaults to false. Leave it off for custom
PostgreSQL. User creation and database grants stay with operators.

The following flags default to false. They add permissions only to apply.

| Flag | Existing target and allowed operations |
| --- | --- |
| registry_ready | Update the environment repository and download its artifacts |
| service_ready | Update the Cloud Run service and act as its runtime identity. Requires registry_ready |
| cloud_sql_ready | Update the named managed SQL instance only |

Treat apply as privileged. Service updates can change the running workload
and indirectly use runtime permissions. Neither identity receives direct
secret payload access or permission to edit its own IAM policy. Keep creation,
deletion, IAM, API, networking, billing and other unsupported changes with
the operator. Do not submit a mixed plan for partial automated application.
For optional budgets or a KMS key in another project, arrange separate
read access to the budget or key policy for refresh, or keep those stacks
operator-managed. Verify provider permissions and state locking in dev
before relying on this configuration for production.

## Phase 4C — manual Terraform changes

The [plan workflow](../.github/workflows/terraform-plan.yml) and
[apply workflow](../.github/workflows/terraform-apply.yml) accept only fresh
manual dispatches on main. They target dev or prod, never bootstrap. No merge,
pull request or scheduled event starts either workflow.

### Before enabling Terraform automation

1. Review the Phase 4B environment protections and bootstrap grants, including
   the plan storage bindings in state.tf. Seed each environment's state with
   the operator identity first. Enable only the update permissions needed.
   Protect main and require review of workflows, local actions and Terraform.
2. Configure the five bootstrap output variables for each GitHub environment.
   Set repository variables **TF_VARS_DEV_JSON** and **TF_VARS_PROD_JSON**
   from the approved operator JSON files. Each object contains
   the full non-secret stack configuration corresponding to its tfvars example.
   Include the actual project ID, region, provider selections, API management
   flag, KMS resource name and all enabled optional blocks. Omitted blocks
   can propose removals. Supply secret version numbers only. Plan and apply use
   the same input hash. Follow the [variable migration steps](ci-cd.md)
   before dispatching. Discard old plans.
3. Treat [saved plans](https://developer.hashicorp.com/terraform/cli/commands/plan)
   and their rendered text as sensitive. The [shared action](../.github/actions/terraform/action.yml)
   validates the account and backend identifiers, authenticates via OIDC and
   initializes Terraform with the committed provider lock. Plans go under
   `aegis/<stack>/plans/<project>/<input-sha256>/<run-id>/<sha256>/` in the private state bucket.
   The planner gets create-only access there and apply gets read access.
   Grant designated reviewers read access to the review.txt objects using
   the environment prefix and filename suffix. Restrict other writers.
4. Configure short retention for plan objects separately from state. Scope
   lifecycle deletion to the exact prefixes `aegis/dev/plans/` and
   `aegis/prod/plans/` as applicable. Include noncurrent versions and review
   soft-delete retention. Keep state and lock files outside those rules.
   The workflow's 24-hour eligibility window does not erase stored objects.

### Review and apply

1. Dispatch Terraform plan on main for one stack. The summary shows managed
   resource addresses and actions. No managed changes produce no artifact.
   Only in-place updates to the existing registry, Cloud Run service and
   SQL instance can proceed. A create, replacement, deletion or other managed
   change blocks the entire automation path. Use the operator process for
   those changes. Check the matching readiness flags before applying.
2. Review the private text from the plan summary. Verify the target, exact
   changes, image, access boundaries, cost impact and database implications.
   Never paste plans into logs or PR comments. Record the run ID and full
   SHA-256 from the successful summary.
3. Dispatch Terraform apply with the same stack, run ID and digest. A separate
   human reviewer must compare the requested run and digest with the plan
   summary before approving the matching GitHub environment. The workflow
   checks [approval history](https://docs.github.com/en/rest/actions/workflow-runs#get-the-review-history-for-a-workflow-run)
   and rejects absent or self-only approval.
4. Apply checks repository, workflow path, event, attempt, successful conclusion,
   commit and current main head. It rejects plans aged 24 hours or more,
   verifies the downloaded digest, repeats the update policy and checks Cloud Run
   updates against the live service UID, generation, observed generation
   and readiness before applying the saved binary with state locking.
   External changes between this check and apply remain possible. Both workflows share a concurrency group
   per stack. GitHub can replace a pending run with a newer queued run.
5. Dispatch a fresh plan after configuration changes, stale state, expired
   approval windows or partial failure. Do not rerun old jobs. For rollback,
   review a corrective change and generate a new plan. Never restore an old
   state file as a routine rollback.

## Phase 4D — development releases

[Deploy development](../.github/workflows/deploy-dev.yml) is a manual GitHub
Actions workflow for main. Set up the dev registry and Phase 3A application
deployment identity first. Protect main and restrict the GitHub environment
named dev to main. Configure these GitHub environment variables from the
development stack outputs.

| Variable | Terraform output |
| --- | --- |
| GCP_PROJECT_ID | stack.project_id |
| GCP_REGION | stack.region |
| GCP_SERVICE_ACCOUNT | deployment.deploy_service_account |
| GCP_WORKLOAD_IDENTITY_PROVIDER | deployment.github_provider |

The provider output requires the application stack's github input. Use the
dev deployment pool and account, separate from the Terraform identities.
Authentication uses OIDC. No runtime secrets or service account key belong
in GitHub. The repository and service names follow the dev naming convention.

### First image

1. Select Deploy development, choose main and keep the default publish-only
   mode. The job checks Go formatting, runs vet, compiles the packages and
   builds a Linux AMD64 image before Google authentication. It checks that the
   commit is still the head of main before publishing.
2. Read the image reference in the run summary. Tags include the full commit
   SHA, run ID and attempt number. Each run publishes a new immutable tag.
   Copy only the sha256 digest including its prefix after the @ character
   into the dev cloud_run.image_digest input.
3. Complete the Phase 3C prerequisites and use the operator process for service
   creation. Keep TF_VARS_DEV_JSON in sync. Publish-only skips Cloud Run entirely
   and incurs registry storage costs when run.

### Subsequent releases

Choose deploy to build, publish and update the existing aegis-dev-server.
The workflow first checks the runtime identity, server container and 100%
latest-revision traffic policy. A pinned rollback or split traffic requires
operator review. The job shares the terraform-dev concurrency group with
infrastructure jobs. Coordinate dispatches because a newer pending run can
replace an older pending run.

The [service update](https://docs.cloud.google.com/sdk/gcloud/reference/run/services/update)
targets only the server container by digest. The workflow checks that the
requested image is in the service template, the latest created revision is
ready and it receives 100% of traffic. This is a control-plane check. It does
not exercise Firebase, chat, SSE or inference. If verification fails, inspect
the live revision and traffic before retrying. A failed job can leave a
published image or a changed service. Rollback is a separate operator action.
Record the successful dev run, commit, image digest and revision for promotion.

## Phase 4E — production promotion and rollback

[Production release](../.github/workflows/deploy-prod.yml) runs by manual
dispatch on main. It shares the terraform-prod concurrency group with
production infrastructure changes. Use a fresh dispatch for every operation.
No mode builds an image or migrates the database.

### Before enabling production releases

1. Protect main and restrict the prod GitHub environment to main. Require
   independent reviewers, prevent self-review and disable bypass. Confirm
   that the repository supports these protections. Leave production federation
   disabled if they are unavailable. The workflow checks GitHub approval
   history for a human approver other than the dispatcher before cloud login.
2. Configure the same four variables as dev in the prod environment using
   the **production** stack outputs. Add DEV_GCP_PROJECT_ID and DEV_GCP_REGION
   from the development stack for promotion. Use the deployment identity
   aegis-prod-deploy. Keep runtime secrets in Secret Manager.
3. Once that identity exists, set promotion_project_id in the **dev** stack
   to the production project ID, even for a shared project. Have the operator
   review and provision this repository-level Artifact Registry Reader grant.
   Keep the repository's TF_VARS_DEV_JSON consistent. Leaving the
   setting null grants no promotion access through this resource.
4. Confirm the production registry exists. For deploy and rollback, also
   confirm the service exists with its service-level deployment binding.
   Review any infrastructure changes and database compatibility before approval.

### Manual inputs

| Mode | Required inputs in addition to mode | Result |
| --- | --- | --- |
| publish-only (default) | dev_run and digest | Copies the approved image without contacting Cloud Run |
| deploy | dev_run and digest | Copies the approved image, checks the new revision and routes traffic |
| rollback | revision and digest | Routes traffic to a retained production revision without copying images |

Supply the full sha256 digest including its prefix. Leave unused inputs blank.
For promotion, open the successful **dev deploy** run and compare its summary
with the requested digest. Use the numeric run ID from the URL. A dev
publish-only run is ineligible. The workflow checks the source workflow, run
title, main branch, deployment step and immutable tag for the latest attempt.
Keep the dev run title and verification step name synchronized with these checks.

The workflow checks the source tag against the requested digest, uses
[Buildx imagetools](https://docs.docker.com/reference/cli/docker/buildx/imagetools/create/)
to copy by digest, then verifies the production tag resolves to the same
digest. Each promotion uses a unique release tag. For initial setup use
publish-only, then supply that digest to the operator creating Cloud Run.

### Traffic changes and recovery

The [traffic script](../.github/scripts/production-traffic.sh) records the
currently serving revision and refuses split traffic. Deploy stages the server
image with no traffic. Both modes verify the target belongs to the production
service, uses its runtime identity, matches the approved server digest and
reports Ready. The script checks the previous target again before switching
100% of traffic and verifies the resulting service status.

Traffic stays pinned to the selected revision. Terraform ignores traffic
routing and the server image. After a Terraform change creates a revision,
review the new configuration and use deploy with an approved dev image to
activate it. If the latest created revision differs from the serving one,
compare both revisions, including runtime identity, secrets, proxy and
migration settings. Correct the latest template before deploying if needed.
Supply the serving revision as `expected_serving_revision` for deploy only.
The new image inherits the latest template. Coordinate console changes separately. Readiness checks do not
exercise authenticated requests, SSE or model output.

For rollback, select the previous known-good production revision and verify
its **own** digest, secret versions, proxy configuration and schema compatibility.
Rollback restores that revision's configuration and leaves the database and
Terraform template unchanged. If the revision was removed or is no longer
ready, use the operator recovery process. A failed run can leave a copied
image, a staged revision or changed traffic. Inspect actual routing before
any retry. No automatic rollback or cleanup runs on failure.

## Operational handover

**Release status:** infrastructure and workflow definitions are available for
review. Local Go and container builds and static checks do not establish
provider compatibility or production readiness. The current end-to-end
Terraform configuration, cloud permissions, GitHub approvals, private network
paths, migrations, recovery and live releases still need authorized verification.

### API inventory

Use the environment's [service selection](../infra/terraform/envs/dev/services.tf)
and [bootstrap requirements](#operator-sequence-after-approval) together.
For centrally managed projects enable the union required by both stacks.
Keep the bootstrap operator separate from the runtime and release identities.

| Scope | API service names |
| --- | --- |
| Operator prerequisites | `serviceusage.googleapis.com`, `cloudresourcemanager.googleapis.com` |
| Cloud baseline | `iam.googleapis.com`, `artifactregistry.googleapis.com`, `run.googleapis.com`, `secretmanager.googleapis.com`, `cloudkms.googleapis.com`, `dlp.googleapis.com` |
| GitHub federation for either automation or deployment | `iamcredentials.googleapis.com`, `sts.googleapis.com` |
| Either Vertex selection | `aiplatform.googleapis.com` |
| Managed SQL | `sqladmin.googleapis.com` |
| Managed SQL or existing VPC | `compute.googleapis.com` |
| Private services access | `servicenetworking.googleapis.com` managed for a new VPC or prepared by the existing network owner |
| Optional budget | `billingbudgets.googleapis.com` |
| State storage | `storage.googleapis.com` in the state project |

### Release checklist

Record evidence in the approved operations system. Keep secret values,
raw customer data, state contents and saved plans out of tickets and logs.

| Owner | Before enabling a release | Evidence to retain |
| --- | --- | --- |
| Platform | Confirm stack, billing account, region, ownership of APIs, network ranges and private state isolation. Review cost and availability assumptions. | Project and region, state prefix, budget owner, approved estimate and recovery targets |
| Identity | Confirm Firebase project, DLP agent key access, approved internal callers and GitHub reviewer protections. Review inherited privileges. | Identity names, key resource name, reviewer groups and approval record |
| Database | Confirm extension, application schema, ADK permissions, corpus compatibility and a recoverable backup. | Migration and corpus revisions, restore evidence and recovery owner |
| Application | Confirm database TLS and reachability, model availability, secret versions and runtime limits. | Server and proxy digests, model artifact identifiers and secret version numbers |
| Release | Follow the [initial rollout](ci-cd.md#first-release-in-an-empty-project) in dev first. Validate IAM, state locking, plan access, approval enforcement and actual traffic before production. | Workflow run IDs, approved commit, service revision and previous rollback target |
| Operations | Review readiness, authenticated buffered and streaming behavior, audit retention, log access, costs and rollback results with synthetic data during an approved rollout. | Deployment decision, on-call contact, incident path and outstanding risks |

The production example is zonal. Budgets send alerts and cannot guarantee
a spend ceiling. Registry cleanup is preview-only. The baseline does not
configure service-level alerting, enforce a data retention schedule or
provide automated database failover. Resolve those needs against the approved
availability and data handling requirements before serving real traffic.

### Recovery decisions

- **Bad release:** use [production traffic recovery](ci-cd.md#application).
  Check secret versions, database schema and corpus compatibility first.
- **Configuration regression:** review a corrective infrastructure change.
  Check actual traffic after the new revision becomes ready. A pinned
  production revision continues serving its prior configuration.
- **Database loss:** stop writes, preserve the affected instance and restore
  to an isolated target under the database owner's recovery procedure. Confirm
  schema, extension, sessions, audits and vectors before approving cutover.
  For custom PostgreSQL update the connection secret version. For Cloud SQL
  verify the proxy target, IAM user and database grants on the restored instance.
  A replacement instance outside the stack needs operator reconciliation.
- **State or lock incident:** suspend writers and confirm no operation is
  active before operator intervention. Follow [state recovery](#private-gcs-state-bootstrap).
  Reconcile actual resources before permitting another apply.

## Infrastructure teardown

Teardown is an operator-only procedure. The automated apply policy blocks
deletions. Obtain explicit approval for the named stack, data disposition,
backup retention, cost impact and any shared dependencies. Review each
destructive change separately. Do not use a blanket project deletion.

1. **Freeze changes.** Stop dispatches and reconcile running or pending jobs.
   Verify project ID, backend bucket, prefix and default workspace. Inventory
   shared IAM, external services, state, image references and dependencies.
   Retiring dev can interrupt production promotion from its registry.
2. **Preserve recovery options.** Drain traffic and writers, including ingestion.
   Preserve an independently recoverable database backup, required images,
   secret versions, DLP key access and state generations under the agreed
   retention policy. Confirm recovery ownership before proceeding.
3. **Detach automation.** Remove only the retiring stack's scoped readiness
   grants while their targets exist. Disable its GitHub trust and revoke
   cross-project registry access where no longer needed. In shared bootstrap
   state keep all surviving stack entries. Retain operator access throughout.
4. **Retire the service.** Review production Cloud Run deletion protection
   while the resource is still configured. Change the guard only for the
   approved target before removing the service and its deployment binding.
   Confirm that no remaining revisions or operators need the secret versions.
5. **Retire managed data and networking.** Follow [SQL protection removal](#cost-and-recovery).
   Reassign owned objects and revoke grants before dropping the IAM database
   user. Remove managed SQL before private services access, the reserved range,
   subnet and dedicated network. Stop if any other service uses the connection.
   Leave custom databases, existing networks, Firebase and KMS intact.
6. **Reconcile retained resources.** Decide whether to retain or separately
   retire the registry and protected secret containers. The shared secret
   definitions use prevent_destroy. Review any change to that guard before
   removal. Preserve required audit material and avoid removing another
   stack's IAM grants, especially shared DLP service-agent bindings.
7. **Close out.** Review remaining charges for storage, backups, images and
   independent services. Keep budget coverage until costs settle. Transfer
   a shared budget before removing its owning stack. Check for residual
   access and resources, archive the final inventory and preserve state
   buckets separately. Project APIs intentionally remain enabled on removal.
