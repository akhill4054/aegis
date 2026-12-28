locals {
  use_vertex_ai  = var.llm_provider == "vertex_ai" || var.embedding_provider == "vertex_ai"
  use_cloud_sql  = var.database_provider == "cloud_sql"
  create_network = local.use_cloud_sql && var.existing_vpc == null

  required_apis = toset(concat(
    [
      "artifactregistry.googleapis.com",
      "cloudkms.googleapis.com",
      "cloudresourcemanager.googleapis.com",
      "dlp.googleapis.com",
      "iam.googleapis.com",
      "run.googleapis.com",
      "secretmanager.googleapis.com",
    ],
    local.use_vertex_ai ? ["aiplatform.googleapis.com"] : [],
    local.use_cloud_sql ? ["sqladmin.googleapis.com"] : [],
    local.use_cloud_sql || var.existing_vpc != null ? ["compute.googleapis.com"] : [],
    local.create_network ? ["servicenetworking.googleapis.com"] : [],
    var.budget != null ? ["billingbudgets.googleapis.com"] : [],
    var.github != null ? ["iamcredentials.googleapis.com", "sts.googleapis.com"] : [],
  ))
}

resource "google_project_service" "api" {
  for_each = var.manage_project_apis ? local.required_apis : toset([])

  project            = var.project_id
  service            = each.value
  disable_on_destroy = false
}
