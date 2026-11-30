# Aegis infrastructure

## Terraform foundation

Local application development needs no Terraform setup. The roots under
`infra/terraform/envs` now define billable cloud infrastructure. Do not apply
them without approval. Cloud Run, Cloud SQL and networking remain pending.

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
- Each stack defines single-region Secret Manager containers for `DATABASE_URL`
  and `DLP_WRAPPED_KEY`. An authorized operator must add versions separately
  before deployment. Keep [wrapped key material](https://docs.cloud.google.com/sensitive-data-protection/docs/create-wrapped-key)
  and connection strings out of Terraform. The containers have a destroy
  guard. Review retention and recovery requirements before removing the guard
  or the resource definitions during teardown.

### Access boundaries

The runtime gets [DLP User](https://docs.cloud.google.com/iam/docs/roles-permissions/dlp)
and access to its two secrets. It receives only the prediction permission for
Vertex AI when selected and Cloud SQL Client only for managed PostgreSQL.
Firebase remains external. The deployer can publish to the environment's
Docker repository and act as its runtime identity. Treat deployment access as
privileged. Cloud Run service-level deployment access follows in Phase 3C.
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
needs independent authorization in Phase 4. No JSON keys are needed.
