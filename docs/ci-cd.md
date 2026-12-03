# Aegis CI/CD runbook

Pull requests run [CI](../.github/workflows/ci.yml). Merging to main does
not deploy anything. The four release and infrastructure workflows require
manual dispatch. Use this guide to choose the workflow, prepare approvals
and collect evidence for the next step. For resource definitions, costs
and database preparation, see [Infrastructure](infrastructure.md).

## Choose an operation

| Goal | Workflow and inputs | Evidence to retain |
| --- | --- | --- |
| Review infrastructure | [Terraform plan](../.github/workflows/terraform-plan.yml) with stack dev or prod | Commit, run ID, private review path and plan SHA-256 |
| Apply the reviewed changes | [Terraform apply](../.github/workflows/terraform-apply.yml) with stack, plan_run and digest | Approval, apply outcome and resulting configuration |
| Create the first dev image | [Deploy development](../.github/workflows/deploy-dev.yml) with publish-only | Image digest for initial service creation |
| Release to dev | Deploy development with deploy | Successful run ID, commit, tag, image digest and ready revision |
| Copy the first production image | [Production release](../.github/workflows/deploy-prod.yml) with publish-only, dev_run and digest | Production image path and verified digest |
| Promote to production | Production release with deploy, dev_run and digest | Previous revision, new revision and traffic result |
| Restore production traffic | Production release with rollback, revision and digest | Previous and restored revisions and traffic result |

**Keep the two digest formats separate.** Terraform apply expects the 64
hexadecimal characters from the plan summary. Production expects the server
image digest including the `sha256:` prefix. Use the numeric GitHub run ID
from the run URL for plan_run or dev_run. Never substitute the display number.

## Configure GitHub before enabling federation

1. Protect main. Require review for changes to Terraform, workflows, local
   actions and release scripts. Require **PR checks** after its first run.
   Ensure Actions permits the pinned actions in the repository. The workflow
   files must be on the [default branch](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow).
2. In **Settings → Environments**, create the six environments below. Allow
   deployments from the main branch only. For every row marked **Required**,
   select trusted human reviewers, prevent self-review and disable bypass.
   The workflows check approval history before authenticating to Google.
3. Confirm [reviewer protection is available](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)
   for the repository's visibility and plan. If unavailable, keep affected
   apply identities disabled and production application federation unset.
   A manual dispatch alone does not satisfy the approval check.
4. Set variables on the matching environment. Avoid repository-wide defaults
   for identity or project selection. Never paste credentials, connection
   strings, wrapped keys or plan contents into GitHub variables or inputs.

| GitHub environment | Independent approval | Identity | Additional variables |
| --- | --- | --- | --- |
| dev | No | aegis-dev-deploy | GCP_REGION |
| prod | **Required** for all modes | aegis-prod-deploy | GCP_REGION, DEV_GCP_PROJECT_ID, DEV_GCP_REGION |
| terraform-plan-dev | No | aegis-dev-tf-plan | TF_STATE_BUCKET, TF_STATE_PREFIX |
| terraform-plan-prod | No | aegis-prod-tf-plan | TF_STATE_BUCKET, TF_STATE_PREFIX |
| terraform-apply-dev | **Required** | aegis-dev-tf-apply | TF_STATE_BUCKET, TF_STATE_PREFIX |
| terraform-apply-prod | **Required** | aegis-prod-tf-apply | TF_STATE_BUCKET, TF_STATE_PREFIX |

Every row also needs **GCP_PROJECT_ID**, **GCP_SERVICE_ACCOUNT** (full email)
and **GCP_WORKLOAD_IDENTITY_PROVIDER** (full provider resource name).

- For dev and prod, use the corresponding stack's project, region and
  deployment outputs. The two DEV_GCP variables in prod point back to the
  dev registry, even when both stacks share a project.
- For Terraform, use the bootstrap output `github_environments` keyed by
  the exact row name. Apply entries exist only after enabling apply.
  Check the state prefixes are `aegis/dev` and `aegis/prod`.
- Keep one approved non-secret JSON file per stack outside Git. Use it
  for operator work and copy its exact contents to the repository variable
  `TF_VARS_DEV_JSON` or `TF_VARS_PROD_JSON`. Replace the former plan-only
  `TF_VARS_JSON` and remove any environment overrides. Repository variables
  are visible to other workflows. Include only values approved for that
  audience. Convert the HCL examples to JSON and include all enabled blocks
  because omissions can request deletion.
- Compare the SHA-256 of the exact JSON bytes with the plan summary.
  Apply looks up the saved plan using the same hash. Even whitespace changes
  require a new plan. Cancel queued runs when editing variables because they
  may already have captured the old inputs.
- Before enabling federation, record the environment rules and confirm
  a reviewer other than the dispatcher is available. Check approval history
  access during the authorized rollout. Review inherited deployer grants.
  Service update permission can change runtime settings beyond the image
  and traffic. Restrict workflow edits and review template changes separately.

## First release in an empty project

For a dev-only rollout, use the [Phase 6E checklist](dev-rollout.md) and defer production steps.

These are operator steps for a separately approved rollout. The workflows
cannot provision their own trust, state buckets or initial services.

1. Prepare [private state](infrastructure.md#private-gcs-state-bootstrap)
   and the [bootstrap root](../infra/terraform/bootstrap/). Keep its state
   operator-only. Match numeric GitHub owner and repository IDs across
   bootstrap and application configuration. Leave apply disabled initially.
2. Prepare each environment with cloud_run omitted. Establish the registry,
   runtime and deployment identities, secrets metadata and database path.
   Application federation uses the stack's github input. Set up deployment
   environment variables after the provider outputs exist.
3. Complete [database bootstrap](infrastructure.md#database-bootstrap) and
   confirm private endpoint access. Supply the wrapped key outside Terraform.
   For custom PostgreSQL also supply the database URI through Secret Manager.
   For Cloud SQL grant the IAM database user access before starting Cloud Run
   and enable `cloud_sql_iam` in the bootstrap stack for automated refresh.
   Run dev **publish-only**. Use its digest for operator creation of the
   [first dev revision](infrastructure.md#first-revision).
4. Run dev **deploy**. This builds a new image. Record the digest from this
   successful deployment, even if the source commit is unchanged. Confirm
   application behavior through an authorized internal client before promotion.
   The workflow checks Cloud Run readiness and traffic only.
5. Have the operator set promotion_project_id in dev after the production
   deployer exists. This grants read access to the dev repository. Update the
   dev plan variables. Submit production **publish-only** using step 4's run
   ID and digest. After approval, use the verified production digest for
   operator creation of the first prod revision. Verify its serving revision
   and traffic. Subsequent promotions use **deploy** directly.
6. Enable individual Terraform apply identities only after reviewer protection
   is active. Set readiness flags for existing targets, review the bootstrap
   grants and configure [private plan retention and reviewer access](infrastructure.md#before-enabling-terraform-automation).
   Establish a successful dev review cycle before using production automation.

## Routine changes and recovery

Use **Actions → workflow → Run workflow** on main. Schedule one operation per
stack at a time. Plan, apply and application jobs share a concurrency group
within each stack. A new dispatch can displace a pending run.

### Infrastructure

Review the full private plan, its run ID, commit, target and digest before
approving. The [update policy](../.github/actions/terraform/allowed.jq) permits
only in-place changes to the registry, Cloud Run service and SQL instance.
Inspect the actual fields and cost impact. An allowed address alone does not
establish that a change is safe. Creation, replacement, deletion, IAM and
mixed changes require the operator process. Plans with no managed changes
produce no artifact. Dispatch a new plan after 24 hours, a main branch change,
stale state, a deployment, input changes or partial failure. Cloud Run
updates require a matching live UID and reconciled generation. Freeze
external changes through apply. Never retry an old apply run.

### Application

For routine releases, run dev deploy, review the successful deployment and
approve the same image for production. Production checks the dev workflow,
deployment step and immutable image tag. It copies the image without rebuilding.
Compare the source commit to the intended release, since the dev run can
predate the current main commit. Record the current production revision and
its image digest before switching traffic.

Production pins traffic to a revision. A Terraform change can create a ready
revision without moving traffic. Review the template and use production deploy
with the approved image to activate it. When the serving revision differs
from the latest created revision, review both configurations and supply
`expected_serving_revision` with the current 100% traffic target. This also
applies after rollback. Reconcile the template first if it is unsafe. Dev expects all traffic to follow
latest. Inspect pinned or split traffic before trying another deployment.

| Symptom | Operator response |
| --- | --- |
| Approval or OIDC rejected | Check environment name, reviewer history, main branch, repository IDs, workflow path and provider mapping. Keep the gate in place. |
| Plan missing or expired | Check the plan summary, project, state prefix and run ID. Dispatch a fresh plan and review it. |
| Dev release ineligible | Confirm deploy mode and the successful verification step on the latest attempt. Use that attempt's digest. |
| Production job failed after publishing | Inspect the registry, ready revision and actual traffic before retrying. A failed run may have changed serving traffic. |
| Production regression | Verify the retained revision's own digest, database compatibility, proxy and secret versions. Follow [traffic recovery](infrastructure.md#traffic-changes-and-recovery). Rollback does not reverse migrations. |

CI/CD does not run application tests, manage database migrations, populate
secrets or verify authenticated chat and streaming behavior. Treat live IAM,
state locking, approval enforcement and deployment behavior as unverified
until an authorized rollout confirms them.
