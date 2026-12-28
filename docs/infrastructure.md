# Aegis infrastructure

Start with the [dev deployment checklist](dev-rollout.md). Use this guide for resource setup and the [CI/CD runbook](ci-cd.md) for GitHub settings and releases.

The Go server runs on internal Cloud Run. It uses Firebase for user authentication, Vertex AI for chat and embeddings, Cloud DLP for sensitive data, and PostgreSQL with pgvector for storage and search. Terraform manages the service configuration. Release workflows manage the server image and traffic.

## Local development

1. Install the Go version in [go.mod](../go.mod). Prepare a local database using [Database bootstrap](#database-bootstrap).
2. Copy [.env.example](../.env.example) to an ignored `.env` if needed. Supply the database connection privately. Set the development Firebase project and credentials even when using local models.
3. For local inference, start Ollama with the configured chat and embedding models. Use mock DLP only with synthetic data. Run `go run ./cmd/server` and check `GET /health`.

## Prepare Google Cloud

1. Choose a billing-enabled dev project and region. Configure operator Application Default Credentials, Terraform 1.6.6 and the committed provider locks. Use separate projects and keys for dev and prod where possible.
2. Enable Service Usage, Resource Manager, IAM, IAM Credentials and Security Token Service before bootstrap. With `manage_project_apis = true` the stack enables its [remaining APIs](../infra/terraform/envs/dev/services.tf). For centrally managed APIs, enable them first and set the flag to false.
3. Prepare a Firebase project, an existing KMS CryptoKey and the DLP service agent. Set `dlp_key_name` to the full key resource name without a version. Terraform grants the DLP agent decrypt access on that key.
4. Prepare a caller on an internal network path to Cloud Run. Add its service account email to `cloud_run.invoker_service_accounts`. An empty list grants no callers through this module.

## Private state and operator changes

Create private, versioned GCS buckets with uniform bucket-level access and public access prevention. Keep bootstrap state operator-only. Use separate environment buckets and the default workspace.

| Terraform root | State prefix | Inputs |
| --- | --- | --- |
| [bootstrap](../infra/terraform/bootstrap/) | `aegis/automation` | [GitHub identities and permissions](../infra/terraform/bootstrap/terraform.tfvars.example) |
| [dev](../infra/terraform/envs/dev/) | `aegis/dev` | [Dev example](../infra/terraform/envs/dev/terraform.tfvars.example) |
| [prod](../infra/terraform/envs/prod/) | `aegis/prod` | [Production example](../infra/terraform/envs/prod/terraform.tfvars.example) |

For each authorized operator change, work from the selected root.

1. Copy `backend.hcl.example` to ignored `backend.hcl` once. Set the plain bucket name and verify the prefix. Stop if existing state points elsewhere.
2. Use ignored `terraform.tfvars` for bootstrap. For each environment, translate its example into one complete, ignored `terraform.tfvars.json`. Keep only one input file per root. Omitting an existing block can request deletion.
3. Initialize and review the proposed changes privately. The following commands contact GCP and can incur costs.

```sh
terraform init -backend-config=backend.hcl -lockfile=readonly
terraform plan -out=reviewed.tfplan
terraform show reviewed.tfplan
```

4. Verify the project, IAM changes, cost and any removal or replacement. After approval, run `terraform apply reviewed.tfplan`. Inspect `terraform output` and securely retire the saved plan. Keep state, plans and credentials out of Git and CI logs.

## Database bootstrap

Choose one `database_provider` before creating the service.

| Choice | Connection and prerequisites |
| --- | --- |
| `custom` (dev example) | Terraform skips Cloud SQL. Store the TLS PostgreSQL URI in the `DATABASE_URL` secret and pin `database_secret_version`. For a private endpoint, set `existing_vpc` with the network and regional subnet. Verify routing, DNS and firewall access. |
| `cloud_sql` (prod example) | Terraform creates private PostgreSQL 16 and an IAM database user. Supply a pinned Auth Proxy v2 `proxy_digest`. The proxy authenticates as the runtime account over private IP. The server uses a passwordless loopback URI. Omit `database_secret_version`. |

Cloud SQL creates networking unless `existing_vpc` is supplied. An existing network needs private services access. Administrators need their own authorized connector or proxy on a network with a private route to the instance.

1. Back up existing data. Use a migration role to enable `CREATE EXTENSION IF NOT EXISTS vector;` in the target database.
2. For a fresh database, run [001_audit.sql](../migrations/001_audit.sql), [002_feedback.sql](../migrations/002_feedback.sql) and [003_knowledge.sql](../migrations/003_knowledge.sql) in order with stop-on-error enabled. For older schemas, review [004_hybrid_search.sql](../migrations/004_hybrid_search.sql) for missing full-text and vector indexes. Record applied migrations.
3. Grant the runtime user database CONNECT, schema USAGE, and required table and sequence privileges. For Cloud SQL, quote the exact `cloud_sql.database_user` output as a PostgreSQL identifier. IAM login alone grants no table access.
4. ADK startup migrations default to enabled and require creation and ownership rights. To use a separate owner, prepare the matching ADK tables and grants before setting `adk_auto_migrate = false`. The SQL scripts above do not create ADK tables.
5. Load policies separately with Vertex AI `gemini-embedding-001` at 768 dimensions. Re-embed incompatible data and calibrate `policy_max_distance` before switching models. Equal vector lengths alone do not establish compatibility.

For provider or authentication changes, preserve backups, previous logins, secret versions and access bindings through rollback. Protected secrets can block removal. Review any state transfer separately before cutover.

## Operating limits

- Dev starts at zero instances and defaults to a maximum of one. Review database connection capacity before raising the limit.
- Managed SQL is zonal. Production enables deletion protection and point-in-time recovery. Verify restore procedures. `cloud_sql_disk_limit_gb = 0` leaves automatic growth uncapped. Monitor free space before imposing a limit.
- Optional project budgets send alerts. Include database storage, chat, corpus indexing and query embeddings in estimates. Registry cleanup previews untagged images only. Immutable tagged images continue to consume storage.
