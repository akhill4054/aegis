# Phase 6E — controlled development rollout

**Status — offline preparation only.** No spending authorization, live
configuration, deployment or recovery evidence is recorded here. Keep
production and cross-project promotion out of this rollout.

## Proposed development profile

Use a dedicated dev project, existing PostgreSQL with pgvector,
Vertex AI chat and embeddings, and cloud DLP. This assumes a reachable
private network, a suitable KMS key and a development Firebase project.
If any dependency is unavailable, pause for a revised design and estimate.
Do not provision Cloud SQL or expose private endpoints as a fallback.

The following is an illustrative first-stage input for a **new** dev stack.
The placeholders intentionally prevent deployment. Keep the complete
operator file outside Git. Never use this partial baseline to replace
an existing stack's inputs, since null or missing blocks can remove resources.

```json
{
  "project_id": "REPLACE_DEV_PROJECT",
  "region": "us-central1",
  "database_provider": "custom",
  "llm_provider": "vertex_ai",
  "embedding_provider": "vertex_ai",
  "manage_project_apis": true,
  "dlp_key_name": "projects/REPLACE_DEV_PROJECT/locations/REPLACE_LOCATION/keyRings/REPLACE_RING/cryptoKeys/REPLACE_KEY",
  "existing_vpc": {
    "network": "REPLACE_NETWORK",
    "subnetwork": "REPLACE_REGIONAL_SUBNET"
  },
  "budget": {
    "billing_account_id": "REPLACE_BILLING_ACCOUNT",
    "monthly_units": null,
    "actual_thresholds": [0.25, 0.5, 0.8, 1]
  },
  "github": null,
  "cloud_run": null
}
```

Replace the null amount with a positive whole number in the billing
account currency after approval. Confirm region and API ownership. Use
`manage_project_apis = false` for centrally managed APIs. Default billing
notifications require verified recipient coverage. Record any existing
budget coverage before creating another budget. Alerts do not cap spend.

## Live steps requiring separate approval

Stop at the first unmet condition. Record evidence privately using the
table below. Never record tokens, connection strings, wrapped keys, plan
contents, state, prompts or responses.

1. **Authorize scope and cost.** Record the project, billing owner, approved
   monthly amount, maximum rollout spend, review time, stop owner and
   teardown date. Confirm budget coverage before application traffic.
2. **Isolate state.** Follow [state bootstrap](infrastructure.md#private-gcs-state-bootstrap).
   Use a private state bucket and prefix `aegis/dev`. For a fresh
   [bootstrap configuration](../infra/terraform/bootstrap/terraform.tfvars.example)
   include only `stacks.dev`. Keep apply and readiness flags false. Preserve
   every previously managed stack if bootstrap state already exists.
3. **Prepare identities and dependencies.** Restrict GitHub deployment to
   protected main. Match numeric repository and owner IDs in bootstrap
   and the dev `github` object before enabling federation. Establish dev
   resources with `cloud_run` still null. Verify the registry, runtime
   account, DLP key access, secret containers and private routes. Map
   `deployment` to the dev GitHub environment and `github_environments`
   to terraform-plan-dev using the [CI/CD runbook](ci-cd.md). Keep apply
   disabled until independent review is available. Synchronize the exact
   approved non-secret JSON bytes with `TF_VARS_DEV_JSON` at each stage.
4. **Prepare data.** Follow [database bootstrap](infrastructure.md#database-bootstrap).
   Confirm a restorable backup, schema ownership, ADK migration decision,
   768-dimensional corpus compatibility and TLS connectivity. Supply
   secret versions through the approved private process outside Terraform.
   Use synthetic data only.
5. **Publish before creating the service.** Run dev **publish-only** after
   approval. Record its immutable digest. Replace the null `cloud_run`
   value in the complete operator file using the
   [dev example](../infra/terraform/envs/dev/terraform.tfvars.example).
   Use the published digest, numeric secret version references and approved
   Gemini chat and embedding locations. Verify the corpus uses
   `gemini-embedding-001` at 768 dimensions before startup. Confirm
   Firebase audience. Keep minimum zero and maximum one instance.
   For this rollout prefer `audit_store_raw = false`. Disable ADK startup
   migrations only after preparing its tables. Grant invocation only to
   an approved internal caller. Review the exact inputs before operator
   creation of the first revision.
6. **Verify and release.** Record the first ready revision and digest.
   Run dev **deploy** and record its separate build digest. Require a ready
   revision receiving 100% latest traffic. From an authorized internal
   client confirm health, Firebase-authenticated buffered and streaming
   chat, feedback and expected audit handling. Stop on unexpected access,
   sensitive logging, startup errors or excessive spend.
7. **Recover and close.** On failure halt releases, preserve the previous
   revision and verify its secret versions and schema compatibility before
   operator traffic recovery. If no healthy revision exists, keep callers
   blocked and correct the cause. Traffic changes do not restore data.
   Reconcile the service template and restore 100% latest routing only
   after verification before resuming dev deployment. Document recovery
   evidence and review actual costs again after billing data settles.
   Follow the agreed teardown decision before considering Phase 6F.

## Evidence record

| Checkpoint | Required evidence | Status |
| --- | --- | --- |
| Authorization | Approver, scope, spend limit, stop owner, expiry | Pending |
| Billing | Budget owner, recipients, coverage and review date | Pending |
| State and access | Isolation, locking, identities and environment rules | Pending |
| Dependencies | Private connectivity, database recovery, corpus and DLP readiness | Pending |
| Release | Input hash, source commit, both run IDs, digests, revisions and traffic | Pending |
| Application | Synthetic request outcomes and audit review | Pending |
| Recovery and cost | Recovery outcome, actual spend, residual resources and disposition | Pending |
