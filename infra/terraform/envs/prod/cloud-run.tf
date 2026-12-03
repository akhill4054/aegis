variable "cloud_run" {
  description = "Leave null until the image, database and secret versions are ready."
  type = object({
    image_digest                     = string
    proxy_digest                     = optional(string)
    database_secret_version          = optional(string)
    wrapped_key_version              = string
    embedding_model                  = optional(string, "gemini-embedding-001")
    embedding_dimensions             = optional(number, 768)
    embedding_location               = optional(string)
    policy_max_distance              = optional(number)
    firebase_project_id              = optional(string)
    database_startup_timeout_seconds = optional(number, 0)
    audit_store_raw                  = optional(bool, true)
    adk_auto_migrate                 = optional(bool, true)
    invoker_service_accounts         = optional(set(string), [])
    gemini_model                     = string
    vertex_location                  = optional(string)
    max_instances                    = optional(number, 3)
  })
  default = null
}

module "cloud_run" {
  count  = var.cloud_run == null ? 0 : 1
  source = "../../modules/cloud-run"

  project_id         = var.project_id
  region             = var.region
  name_prefix        = local.name_prefix
  production         = local.environment == "prod"
  runtime_email      = module.iam.runtime_email
  deploy_email       = module.iam.deploy_email
  image_path         = module.registry.image_path
  secret_ids         = { for key, secret in google_secret_manager_secret.runtime : key => secret.secret_id }
  dlp_key_name       = var.dlp_key_name
  llm_provider       = var.llm_provider
  embedding_provider = var.embedding_provider
  vpc                = local.vpc
  cloud_sql = local.use_cloud_sql ? {
    connection_name = module.cloud_sql[0].connection_name
    database_name   = module.cloud_sql[0].database_name
    database_user   = module.cloud_sql[0].database_user
  } : null
  config = var.cloud_run

  depends_on = [module.iam, module.cloud_sql]
}

output "cloud_run" {
  description = "Internal Cloud Run service name and URI after bootstrap."
  value       = one(module.cloud_run[*].service)
}
