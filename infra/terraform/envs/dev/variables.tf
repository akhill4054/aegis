variable "project_id" {
  description = "Explicit Google Cloud project ID for this stack."
  type        = string
  nullable    = false

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "Use a 6–30 character project ID starting with a lowercase letter, containing lowercase letters, digits or hyphens and ending with a letter or digit."
  }
}

variable "region" {
  description = "Google Cloud region for regional resources."
  type        = string
  nullable    = false

  validation {
    condition     = can(regex("^[a-z]+-[a-z]+[0-9]+$", var.region))
    error_message = "Specify a region such as us-central1."
  }
}

variable "database_provider" {
  description = "Infrastructure selection for the database provider."
  type        = string
  nullable    = false

  validation {
    condition     = contains(["cloud_sql", "custom"], var.database_provider)
    error_message = "Choose cloud_sql or custom."
  }
}

variable "llm_provider" {
  description = "Infrastructure selection for the llm provider."
  type        = string
  nullable    = false

  validation {
    condition     = contains(["vertex_ai", "custom"], var.llm_provider)
    error_message = "Choose vertex_ai or custom."
  }
}

variable "embedding_provider" {
  description = "Infrastructure selection for the embedding provider."
  type        = string
  nullable    = false

  validation {
    condition     = contains(["vertex_ai", "custom"], var.embedding_provider)
    error_message = "Choose vertex_ai or custom."
  }
}

variable "manage_project_apis" {
  description = "Disable when project-wide API enablement is managed externally."
  type        = bool
  nullable    = false
}

variable "dlp_key_name" {
  description = "Resource name of an existing DLP wrapping key. Never supply key material."
  type        = string
  nullable    = false

  validation {
    condition     = can(regex("^projects/[^/]+/locations/[^/]+/keyRings/[^/]+/cryptoKeys/[^/]+$", var.dlp_key_name))
    error_message = "Provide the full Cloud KMS CryptoKey name without a version."
  }
}

variable "github" {
  description = "Numeric GitHub IDs for deployment federation. Null disables federation."
  type = object({
    owner_id      = string
    repository_id = string
  })
  default = null

  validation {
    condition = var.github == null ? true : alltrue([
      can(regex("^[1-9][0-9]*$", var.github.owner_id)),
      can(regex("^[1-9][0-9]*$", var.github.repository_id)),
    ])
    error_message = "Use numeric GitHub owner and repository IDs."
  }
}
