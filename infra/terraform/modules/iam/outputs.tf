output "project_number" {
  value = data.google_project.current.number
}

output "runtime_email" {
  value = google_service_account.runtime.email
}

output "deploy_email" {
  value = google_service_account.deploy.email
}

output "github_provider" {
  value = one(google_iam_workload_identity_pool_provider.github[*].name)
}
