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
