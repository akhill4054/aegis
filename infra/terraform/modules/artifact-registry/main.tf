variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "name_prefix" {
  type = string
}

variable "retention" {
  description = "Preview cleanup for untagged images only. Immutable tags remain protected."
  type = object({
    untagged_days = optional(number, 30)
    keep_recent   = optional(number, 10)
  })
  default  = {}
  nullable = false

  validation {
    condition     = alltrue([for value in [var.retention.untagged_days, var.retention.keep_recent] : value >= 1 && floor(value) == value])
    error_message = "Set positive whole numbers for untagged_days and keep_recent."
  }
}

resource "google_artifact_registry_repository" "images" {
  project       = var.project_id
  location      = var.region
  repository_id = "${var.name_prefix}-images"
  format        = "DOCKER"

  docker_config {
    immutable_tags = true
  }

  # Preview only. Review untagged digests against rollback revisions before enforcement.
  cleanup_policy_dry_run = true

  cleanup_policies {
    id     = "stale-untagged"
    action = "DELETE"
    condition {
      tag_state  = "UNTAGGED"
      older_than = "${var.retention.untagged_days * 86400}s"
    }
  }

  # Protect recent server versions per package, including untagged builds.
  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = var.retention.keep_recent
    }
  }
}

output "repository_id" {
  value = google_artifact_registry_repository.images.repository_id
}

output "image_path" {
  value = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.images.repository_id}/server"
}
