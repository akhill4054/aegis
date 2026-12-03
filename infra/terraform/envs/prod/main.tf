locals {
  environment = "prod"
  name_prefix = "aegis-${local.environment}"
  labels = {
    application = "aegis"
    environment = local.environment
    managed_by  = "terraform"
  }
}

variable "registry_retention" {
  description = "Dry-run cleanup thresholds for untagged images."
  type = object({
    untagged_days = optional(number)
    keep_recent   = optional(number)
  })
  default = {}
}

module "registry" {
  source = "../../modules/artifact-registry"

  project_id  = var.project_id
  region      = var.region
  name_prefix = local.name_prefix
  retention   = var.registry_retention

  depends_on = [google_project_service.api]
}

# Only containers are managed here. Versions are supplied outside Terraform.
resource "google_secret_manager_secret" "runtime" {
  for_each = merge(
    { DLP_WRAPPED_KEY = "dlp-wrapped-key" },
    local.use_cloud_sql ? {} : { DATABASE_URL = "database-url" },
  )

  project   = var.project_id
  secret_id = "${local.name_prefix}-${each.value}"

  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }

  lifecycle {
    prevent_destroy = true
  }

  depends_on = [google_project_service.api]
}

module "iam" {
  source = "../../modules/iam"

  project_id    = var.project_id
  region        = var.region
  environment   = local.environment
  name_prefix   = local.name_prefix
  repository_id = module.registry.repository_id
  secret_ids    = { for key, secret in google_secret_manager_secret.runtime : key => secret.secret_id }
  use_vertex_ai = local.use_vertex_ai
  use_cloud_sql = local.use_cloud_sql
  dlp_key_name  = var.dlp_key_name
  github        = var.github

  depends_on = [google_project_service.api]
}
