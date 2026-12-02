variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "name_prefix" {
  type = string
}

variable "production" {
  type = bool
}

variable "runtime_email" {
  type = string
}

variable "deploy_email" {
  type = string
}

variable "image_path" {
  type = string
}

variable "secret_ids" {
  type = map(string)
}

variable "dlp_key_name" {
  type = string
}

variable "llm_provider" {
  type = string
}

variable "embedding_provider" {
  type = string
}

variable "vpc" {
  type = object({
    network    = string
    subnetwork = string
  })
  default = null
}

variable "cloud_sql" {
  type = object({
    connection_name = string
  })
  default = null
}

variable "config" {
  type = object({
    image_digest                     = string
    proxy_digest                     = optional(string)
    database_secret_version          = string
    wrapped_key_version              = string
    ollama_base_url                  = string
    ollama_chat_base_url             = optional(string)
    firebase_project_id              = optional(string)
    database_startup_timeout_seconds = optional(number, 0)
    audit_store_raw                  = optional(bool, true)
    adk_auto_migrate                 = optional(bool, true)
    invoker_service_accounts         = optional(set(string), [])
    gemini_model                     = string
    vertex_location                  = optional(string)
    local_model                      = optional(string, "")
    local_model_think                = optional(bool, true)
    max_instances                    = number
  })
  nullable = false

  validation {
    condition = (
      can(regex("^sha256:[0-9a-f]{64}$", var.config.image_digest)) &&
      (var.config.proxy_digest == null || can(regex("^sha256:[0-9a-f]{64}$", var.config.proxy_digest)))
    )
    error_message = "Supply immutable sha256 digests for the server and any proxy image."
  }

  validation {
    condition = alltrue([
      for version in [var.config.database_secret_version, var.config.wrapped_key_version] :
      can(regex("^[1-9][0-9]*$", version))
    ])
    error_message = "Pin both Secret Manager references to positive numeric versions."
  }

  validation {
    condition = (
      can(regex("^https://[a-zA-Z0-9.-]+(:[0-9]{1,5})?/?$", var.config.ollama_base_url)) &&
      (var.config.ollama_chat_base_url == null || can(regex("^https://[a-zA-Z0-9.-]+(:[0-9]{1,5})?/?$", var.config.ollama_chat_base_url))) &&
      try(trimspace(var.config.gemini_model) != "", false)
    )
    error_message = "Provide credential-free HTTPS Ollama origins and the Gemini model required by the Go configuration."
  }

  validation {
    condition     = try(var.config.max_instances >= 1 && floor(var.config.max_instances) == var.config.max_instances, false)
    error_message = "The instance limit must be a positive integer."
  }

  validation {
    condition     = var.config.firebase_project_id == null || can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.config.firebase_project_id))
    error_message = "Supply an existing Firebase project ID or omit it to use the stack project."
  }

  validation {
    condition = (
      var.config.database_startup_timeout_seconds >= 0 &&
      var.config.database_startup_timeout_seconds <= 90 &&
      floor(var.config.database_startup_timeout_seconds) == var.config.database_startup_timeout_seconds
    )
    error_message = "Database startup timeout must be a whole number of seconds from 0 to 90."
  }

  validation {
    condition = alltrue([
      for email in var.config.invoker_service_accounts :
      can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]@[a-z][a-z0-9-]{4,28}[a-z0-9][.]iam[.]gserviceaccount[.]com$", email))
    ])
    error_message = "List only individual user-managed service account emails."
  }
}
