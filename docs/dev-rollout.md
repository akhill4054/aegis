# Deploy Aegis to dev

Use this checklist for a new environment. For an existing service, go straight to [routine releases](ci-cd.md#release-to-dev). Cloud provisioning and deployments require approval and can incur charges.

## 1. Prepare access and state

1. Follow [Prepare Google Cloud](infrastructure.md#prepare-google-cloud). Confirm the project, region, billing owner, spending limit and internal test client.
2. Protect `main` and create the [dev GitHub environments](ci-cd.md#configure-github). Record the numeric owner and repository IDs.
3. Prepare [private state](infrastructure.md#private-state-and-operator-changes). In the [bootstrap inputs](../infra/terraform/bootstrap/terraform.tfvars.example), include `stacks.dev`. Preserve any existing stacks. Leave apply and readiness flags off. Set `cloud_sql_iam = true` only for managed PostgreSQL.
4. Use the operator procedure to provision bootstrap. Copy `github_environments["terraform-plan-dev"]` into the matching GitHub environment.

## 2. Create the dev resources

1. Build the complete dev JSON input from the [dev example](../infra/terraform/envs/dev/terraform.tfvars.example). Set the project, region, API ownership and KMS key. Select `custom` for an existing PostgreSQL database or `cloud_sql` for managed PostgreSQL.
2. Set `llm_provider` and `embedding_provider` to `vertex_ai`. Replace `github = null` with an object containing `owner_id` and `repository_id` as numeric strings. Use the same IDs as bootstrap. Leave `cloud_run` null.
3. Use the [operator procedure](infrastructure.md#private-state-and-operator-changes) in `infra/terraform/envs/dev`. Verify the registry, network, identities and secret containers. Use the `deployment` output to [configure the dev environment](ci-cd.md#configure-github). Synchronize `TF_VARS_DEV_JSON`.
4. Complete [database bootstrap](infrastructure.md#database-bootstrap). Using `deployment.secret_ids`, add the DLP wrapped key version in Secret Manager and, for custom PostgreSQL only, the database URL version. Record only numeric version references.

## 3. Create the first revision

1. On `main`, run **Actions → Deploy development → Run workflow** with `publish-only`. Copy the full `sha256:…` image digest from the summary.
2. Add the `cloud_run` block to the existing dev JSON. Set `image_digest`, `wrapped_key_version` and either `database_secret_version` or `proxy_digest`. Keep `max_instances` at 1 for initial testing.
3. Set `gemini_model` and verify chat and embedding availability separately. Set `embedding_location` explicitly if it differs from `vertex_location`. Confirm the Firebase audience and the internal invoker account. Raw audit storage defaults to enabled. Prefer `audit_store_raw = false` for development.
4. Review and apply the complete dev input as operator. Confirm `aegis-dev-server` is ready. Synchronize `TF_VARS_DEV_JSON` again. Subsequent image updates use the release workflow.

## 4. Verify deployment and recovery

1. Run [Deploy development](ci-cd.md#release-to-dev) with `deploy`. Record the commit, run ID, new digest, ready revision and traffic allocation. The second build can produce a different digest.
2. From the authorized internal client, check `GET /health`. For `POST /chat`, send the Cloud Run identity token in `X-Serverless-Authorization` and the Firebase ID token in `Authorization`, both with the `Bearer` scheme. Keep tokens out of logs.
3. Use synthetic requests to verify buffered and streaming chat, policy retrieval, DLP handling and database writes. Confirm unauthorized requests fail. Health alone does not verify these dependencies.
4. If verification fails, stop releases and follow [dev recovery](ci-cd.md#release-to-dev). Confirm the previous revision still works with current data and secret versions.
5. Enable [automated infrastructure updates](ci-cd.md#change-infrastructure) only after reviewer protection is working. Check actual spend and record the owner and review date for remaining resources.
