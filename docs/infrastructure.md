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
