variable "github_owner_id" {
  type     = string
  nullable = false

  validation {
    condition     = can(regex("^[1-9][0-9]*$", var.github_owner_id))
    error_message = "Supply the numeric GitHub owner ID."
  }
}

variable "github_repository_id" {
  type     = string
  nullable = false

  validation {
    condition     = can(regex("^[1-9][0-9]*$", var.github_repository_id))
    error_message = "Supply the numeric GitHub repository ID."
  }
}

variable "stacks" {
  description = "Environment targets. State buckets must have uniform bucket-level access."
  type = map(object({
    project_id      = string
    state_bucket    = string
    region          = string
    enable_apply    = optional(bool, false)
    registry_ready  = optional(bool, false)
    service_ready   = optional(bool, false)
    cloud_sql_ready = optional(bool, false)
    cloud_sql_iam   = optional(bool, false)
  }))
  nullable = false

  validation {
    condition     = alltrue([for stack in var.stacks : !stack.cloud_sql_ready || stack.cloud_sql_iam])
    error_message = "cloud_sql_ready requires cloud_sql_iam so Terraform can refresh the runtime database user."
  }

  validation {
    condition = length(var.stacks) > 0 && alltrue([
      for env, stack in var.stacks : contains(["dev", "prod"], env) &&
      can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", stack.project_id)) &&
      (!stack.service_ready || stack.registry_ready) &&
      (stack.enable_apply || !(stack.registry_ready || stack.service_ready || stack.cloud_sql_ready)) &&
      can(regex("^[a-z]+-[a-z]+[0-9]+$", stack.region)) &&
      can(regex("^[a-z0-9][a-z0-9._-]{1,61}[a-z0-9]$", stack.state_bucket))
    ])
    error_message = "Supply dev or prod project IDs, regions and plain bucket names. Ready flags require enable_apply, and service_ready requires registry_ready."
  }
}
