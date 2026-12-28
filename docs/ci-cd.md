# Aegis CI/CD

Start with [Deploy Aegis to dev](dev-rollout.md) for a new project. Merging to `main` does not deploy. Run workflows manually from **Actions → Run workflow** on `main`. Use one operation per environment at a time.

## Pull requests

Require **PR checks** on protected `main`. The [CI workflow](../.github/workflows/ci.yml) runs these checks according to the changed paths.

| Changes | Checks |
| --- | --- |
| Every PR | Changed-line whitespace, Actionlint, Bash syntax and ShellCheck |
| Application, scripts or build inputs | Go formatting, vet, unit tests and coverage for `cmd` and `internal`, Go build and Linux AMD64 image build. Python runs all tracked `test_*.py` files with unittest and checks formatting with Ruff. |
| Terraform | Recursive formatting and backend-disabled validation of bootstrap, dev and prod with locked providers |
| Workflows, local actions or deployment scripts | Both application and Terraform checks |

CI uses no deployment credentials. Migrations and live service checks remain operator tasks.

## Configure GitHub

1. Require review for workflow, infrastructure and deployment script changes. Keep workflow files on the default branch. Allow the pinned actions.
2. In **Settings → Environments**, create the first three rows for dev. Restrict all environments to `main`. Where approval is required, select independent reviewers, prevent self-review and disable bypass. Leave privileged identities disabled if these protections are unavailable.
3. Set `GCP_PROJECT_ID`, `GCP_SERVICE_ACCOUNT` (full email) and `GCP_WORKLOAD_IDENTITY_PROVIDER` (full provider name) on each environment. Authentication uses GitHub OIDC.

| Environment | Independent approval | Additional variables |
| --- | --- | --- |
| `dev` | No | `GCP_REGION` |
| `terraform-plan-dev` | No | `TF_STATE_BUCKET`, `TF_STATE_PREFIX` |
| `terraform-apply-dev` | Required | `TF_STATE_BUCKET`, `TF_STATE_PREFIX` |
| `prod` | Required for every mode | `GCP_REGION`, `DEV_GCP_PROJECT_ID`, `DEV_GCP_REGION` |
| `terraform-plan-prod` | No | `TF_STATE_BUCKET`, `TF_STATE_PREFIX` |
| `terraform-apply-prod` | Required | `TF_STATE_BUCKET`, `TF_STATE_PREFIX` |

4. For application releases, use the stack project and region plus `deployment.deploy_service_account` and `deployment.github_provider`. For Terraform, copy the matching entry from bootstrap's `github_environments` output. Apply entries appear after enabling apply.
5. Set the **repository variable** `TF_VARS_DEV_JSON` to the exact contents of the complete dev input file. Use `TF_VARS_PROD_JSON` for prod. Avoid environment overrides. Keep credentials, URLs containing credentials, key material, state and plans out of GitHub inputs and variables.

## Release to dev

1. Choose [Deploy development](../.github/workflows/deploy-dev.yml). Use `publish-only` to build and push the first image before service creation. Use `deploy` for an existing service with 100% traffic following latest.
2. Confirm the summary shows the intended commit, immutable image digest and ready revision receiving all traffic. Complete the [internal checks](dev-rollout.md#4-verify-deployment-and-recovery). Retain the successful deployment run ID for promotion.
3. **Recovery** — inspect actual traffic first. An operator can pin traffic to a known-good compatible revision. Fix the template or image, verify the corrected revision and restore 100% latest routing before resuming dev deployments. Traffic changes leave database migrations in place.

## Change infrastructure

Use the [operator procedure](infrastructure.md#private-state-and-operator-changes) for initial provisioning, IAM, creation, replacement, deletion and changes outside the [update policy](../.github/actions/terraform/allowed.jq).

1. In bootstrap, set `enable_apply` only after approval protection is active. Enable `registry_ready` for an existing repository, `service_ready` with `registry_ready` for an existing service, and `cloud_sql_ready` with `cloud_sql_iam` for managed SQL updates. Apply bootstrap as operator and set the resulting GitHub variables.
2. Grant reviewers private read access to `review.txt`. Limit plan cleanup to `aegis/<stack>/plans/` in the state bucket. Protect state and lock files separately. Plan expiry does not delete stored objects.
3. Run [Terraform plan](../.github/workflows/terraform-plan.yml) with `stack=dev`. Eligible updates include scaling limits, pinned secret rotations, SQL disk growth limits and registry cleanup previews. No managed changes means no saved plan.
4. Review the private report, target, commit, input hash and review checksum. Run [Terraform apply](../.github/workflows/terraform-apply.yml) with the same stack, numeric `plan_run` from the run URL and the **plan** SHA-256 digest (64 hex characters, no prefix). A second person must approve.
5. Apply verifies the saved plan, rendered review and permitted changes. Create a fresh plan after 24 hours, a change to `main`, inputs, state or service, or a failed apply. Even JSON whitespace affects the input hash.

## Production promotion and rollback

1. Prepare the [prod stack](../infra/terraform/envs/prod/terraform.tfvars.example) separately using the same operator sequence. Keep `cloud_run` null initially. Configure production approvals, state, database grants, backups, secrets and the dev registry project and region.
2. Once the production deployer exists, set `promotion_project_id` in dev through an operator change. Update `TF_VARS_DEV_JSON`. This grants the production deployer read access to dev images.
3. Run [Production release](../.github/workflows/deploy-prod.yml) with `publish-only`, the successful dev `deploy` run ID as `dev_run` and its `sha256:…` digest. The workflow checks that attempt's release artifact and registry tag, then copies the image without rebuilding. Use the verified digest for operator creation of the first prod service.
4. For later releases use `deploy` with the approved dev run and digest. Record the previous serving revision and digest. The workflow verifies a ready revision before switching all traffic. Repeat the internal application checks.
5. To recover, choose `rollback` with the retained production `revision` and its own `digest`. Leave `dev_run` empty. After rollback or a staged template change, review the latest and serving revisions before supplying `expected_serving_revision` on the next deploy.
