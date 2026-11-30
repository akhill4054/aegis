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
