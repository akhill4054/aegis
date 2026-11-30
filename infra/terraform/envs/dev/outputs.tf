output "stack" {
  description = "Non-secret deployment target and requested infrastructure providers."
  value = {
    project_id         = var.project_id
    region             = var.region
    name_prefix        = local.name_prefix
    database_provider  = var.database_provider
    llm_provider       = var.llm_provider
    embedding_provider = var.embedding_provider
  }
}

output "required_apis" {
  description = "Project APIs needed by this stack, including externally managed APIs."
  value       = local.required_apis
}

output "deployment" {
  description = "Non-secret deployment identifiers for Cloud Run and GitHub Actions."
  value = {
    image_path              = module.registry.image_path
    runtime_service_account = module.iam.runtime_email
    deploy_service_account  = module.iam.deploy_email
    github_provider         = module.iam.github_provider
    secret_ids              = { for key, secret in google_secret_manager_secret.runtime : key => secret.secret_id }
  }
}
