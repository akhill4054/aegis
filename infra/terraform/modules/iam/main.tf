resource "google_service_account" "runtime" {
  project      = var.project_id
  account_id   = "${var.name_prefix}-runtime"
  display_name = "${var.name_prefix} Cloud Run runtime"
}

resource "google_service_account" "deploy" {
  project      = var.project_id
  account_id   = "${var.name_prefix}-deploy"
  display_name = "${var.name_prefix} image deployment"
}

locals {
  runtime_roles = toset(concat(
    ["roles/dlp.user"],
    var.use_cloud_sql ? ["roles/cloudsql.client", "roles/cloudsql.instanceUser"] : [],
  ))
}

resource "google_project_iam_custom_role" "predict" {
  count = var.use_vertex_ai ? 1 : 0

  project     = var.project_id
  role_id     = "aegis_${var.environment}_predict"
  title       = "${var.name_prefix} model inference"
  permissions = ["aiplatform.endpoints.predict"]
}

resource "google_project_iam_member" "predict" {
  count = var.use_vertex_ai ? 1 : 0

  project = var.project_id
  role    = google_project_iam_custom_role.predict[0].name
  member  = "serviceAccount:${google_service_account.runtime.email}"
}

resource "google_project_iam_member" "runtime" {
  for_each = local.runtime_roles

  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.runtime.email}"
}

resource "google_secret_manager_secret_iam_member" "runtime" {
  for_each = var.secret_ids

  project   = var.project_id
  secret_id = each.value
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.runtime.email}"
}

data "google_project" "current" {
  project_id = var.project_id
}

# DLP unwraps the key on behalf of the application.
resource "google_kms_crypto_key_iam_member" "dlp" {
  crypto_key_id = var.dlp_key_name
  role          = "roles/cloudkms.cryptoKeyDecrypter"
  member        = "serviceAccount:service-${data.google_project.current.number}@dlp-api.iam.gserviceaccount.com"
}

resource "google_artifact_registry_repository_iam_member" "publisher" {
  project    = var.project_id
  location   = var.region
  repository = var.repository_id
  role       = "roles/artifactregistry.writer"
  member     = "serviceAccount:${google_service_account.deploy.email}"
}

resource "google_service_account_iam_member" "act_as_runtime" {
  service_account_id = google_service_account.runtime.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:${google_service_account.deploy.email}"
}
