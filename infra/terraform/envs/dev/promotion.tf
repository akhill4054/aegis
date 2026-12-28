variable "promotion_project_id" {
  description = "Production project whose deployer may read the dev image repository. Null disables promotion."
  type        = string
  default     = null

  validation {
    condition     = var.promotion_project_id == null || can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.promotion_project_id))
    error_message = "Use the production project ID, including when both stacks share a project."
  }
}

resource "google_artifact_registry_repository_iam_member" "promotion" {
  count = var.promotion_project_id == null ? 0 : 1

  project    = var.project_id
  location   = var.region
  repository = module.registry.repository_id
  role       = "roles/artifactregistry.reader"
  member     = "serviceAccount:aegis-prod-deploy@${var.promotion_project_id}.iam.gserviceaccount.com"
}
