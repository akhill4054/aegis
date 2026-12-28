# Refresh infrastructure metadata without granting data-plane or policy write access.
resource "google_project_iam_custom_role" "refresh" {
  for_each = var.stacks

  project = each.value.project_id
  role_id = "aegis_${each.key}_tf_refresh"
  title   = "Aegis ${each.key} Terraform refresh"
  permissions = concat([
    "artifactregistry.repositories.get",
    "artifactregistry.repositories.getIamPolicy",
    "cloudkms.cryptoKeys.getIamPolicy",
    "cloudsql.databases.get",
    "cloudsql.instances.get",
    "compute.globalAddresses.get",
    "compute.networks.get",
    "compute.subnetworks.get",
    "iam.roles.get",
    "iam.serviceAccounts.get",
    "iam.serviceAccounts.getIamPolicy",
    "iam.workloadIdentityPoolProviders.get",
    "iam.workloadIdentityPools.get",
    "resourcemanager.projects.get",
    "resourcemanager.projects.getIamPolicy",
    "run.operations.get",
    "run.services.get",
    "run.services.getIamPolicy",
    "secretmanager.secrets.get",
    "secretmanager.secrets.getIamPolicy",
    "servicenetworking.services.get",
    "serviceusage.services.get",
    "serviceusage.services.list",
    "serviceusage.services.use",
  ], each.value.cloud_sql_iam ? ["cloudsql.users.list"] : [])
}

resource "google_project_iam_member" "refresh" {
  for_each = local.jobs

  project = each.value.project_id
  role    = google_project_iam_custom_role.refresh[each.value.env].name
  member  = "serviceAccount:${google_service_account.job[each.key].email}"
}

# Enable scoped update access only after an operator has created the targets.
locals {
  registries = { for env, stack in var.stacks : env => stack if stack.registry_ready }
  services   = { for env, stack in var.stacks : env => stack if stack.service_ready }
  databases  = { for env, stack in var.stacks : env => stack if stack.cloud_sql_ready }
  appliers   = { for env, stack in var.stacks : env => "serviceAccount:${google_service_account.job["${env}-apply"].email}" if stack.enable_apply }
}

resource "google_project_iam_custom_role" "registry" {
  for_each = local.registries

  project     = each.value.project_id
  role_id     = "aegis_${each.key}_tf_registry"
  title       = "Aegis ${each.key} registry updates"
  permissions = ["artifactregistry.repositories.update", "artifactregistry.repositories.downloadArtifacts"]
}

resource "google_artifact_registry_repository_iam_member" "apply" {
  for_each = local.registries

  project    = each.value.project_id
  location   = each.value.region
  repository = "aegis-${each.key}-images"
  role       = google_project_iam_custom_role.registry[each.key].name
  member     = local.appliers[each.key]
}

resource "google_project_iam_custom_role" "service" {
  for_each = local.services

  project     = each.value.project_id
  role_id     = "aegis_${each.key}_tf_service"
  title       = "Aegis ${each.key} service updates"
  permissions = ["run.services.update"]
}

resource "google_cloud_run_v2_service_iam_member" "apply" {
  for_each = local.services

  project  = each.value.project_id
  location = each.value.region
  name     = "aegis-${each.key}-server"
  role     = google_project_iam_custom_role.service[each.key].name
  member   = local.appliers[each.key]
}

resource "google_service_account_iam_member" "runtime" {
  for_each = local.services

  service_account_id = "projects/${each.value.project_id}/serviceAccounts/aegis-${each.key}-runtime@${each.value.project_id}.iam.gserviceaccount.com"
  role               = "roles/iam.serviceAccountUser"
  member             = local.appliers[each.key]
}

resource "google_project_iam_custom_role" "sql" {
  for_each = local.databases

  project     = each.value.project_id
  role_id     = "aegis_${each.key}_tf_sql"
  title       = "Aegis ${each.key} SQL instance updates"
  permissions = ["cloudsql.instances.update"]
}

resource "google_project_iam_member" "sql" {
  for_each = local.databases

  project = each.value.project_id
  role    = google_project_iam_custom_role.sql[each.key].name
  member  = local.appliers[each.key]

  condition {
    title      = "aegis-${each.key}-postgres"
    expression = "resource.type == 'sqladmin.googleapis.com/Instance' && resource.name == 'projects/${each.value.project_id}/instances/aegis-${each.key}-postgres'"
  }
}
