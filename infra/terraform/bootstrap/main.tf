# The bootstrap operator supplies ADC. Every project resource has an explicit target.
provider "google" {}

locals {
  jobs = merge([
    for env, stack in var.stacks : {
      for action in ["plan", "apply"] : "${env}-${action}" => {
        env          = env
        action       = action
        project_id   = stack.project_id
        state_bucket = stack.state_bucket
        environment  = "terraform-${action}-${env}"
        workflow     = ".github/workflows/terraform-${action}.yml"
      } if action == "plan" || stack.enable_apply
    }
  ]...)
}

resource "google_service_account" "job" {
  for_each = local.jobs

  project      = each.value.project_id
  account_id   = "aegis-${each.value.env}-tf-${each.value.action}"
  display_name = "Aegis ${each.value.environment}"
}

# Separate pools prevent a different provider in another job from matching the same repository.
resource "google_iam_workload_identity_pool" "job" {
  for_each = local.jobs

  project                   = each.value.project_id
  workload_identity_pool_id = "aegis-${each.value.env}-tf-${each.value.action}"
}

resource "google_iam_workload_identity_pool_provider" "github" {
  for_each = local.jobs

  project                            = each.value.project_id
  workload_identity_pool_id          = google_iam_workload_identity_pool.job[each.key].workload_identity_pool_id
  workload_identity_pool_provider_id = "github-actions"

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }

  attribute_mapping = {
    "google.subject"          = "assertion.sub"
    "attribute.repository_id" = "assertion.repository_id"
  }

  attribute_condition = join(" && ", [
    "assertion.repository_owner_id == '${var.github_owner_id}'",
    "assertion.repository_id == '${var.github_repository_id}'",
    "assertion.environment == '${each.value.environment}'",
    "assertion.ref == 'refs/heads/main'",
    "assertion.event_name == 'workflow_dispatch'",
    "assertion.workflow_ref == assertion.repository + '/${each.value.workflow}@refs/heads/main'",
  ])
}

resource "google_service_account_iam_member" "github" {
  for_each = local.jobs

  service_account_id = google_service_account.job[each.key].name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.job[each.key].name}/attribute.repository_id/${var.github_repository_id}"
}

output "github_environments" {
  description = "Non-secret GitHub environment variables for manual Terraform workflows."
  value = {
    for key, job in local.jobs : job.environment => {
      GCP_PROJECT_ID                 = job.project_id
      GCP_SERVICE_ACCOUNT            = google_service_account.job[key].email
      GCP_WORKLOAD_IDENTITY_PROVIDER = google_iam_workload_identity_pool_provider.github[key].name
      TF_STATE_BUCKET                = job.state_bucket
      TF_STATE_PREFIX                = "aegis/${job.env}"
    }
  }
}
