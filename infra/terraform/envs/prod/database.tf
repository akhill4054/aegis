module "networking" {
  count  = local.create_network ? 1 : 0
  source = "../../modules/networking"

  project_id  = var.project_id
  region      = var.region
  name_prefix = local.name_prefix
  subnet_cidr = var.run_subnet_cidr

  depends_on = [google_project_service.api]
}

locals {
  # Cloud Run uses these IDs for Direct VPC egress when a private route is needed.
  existing_vpc = var.existing_vpc == null ? null : {
    network    = "projects/${var.project_id}/global/networks/${var.existing_vpc.network}"
    subnetwork = "projects/${var.project_id}/regions/${var.region}/subnetworks/${var.existing_vpc.subnetwork}"
  }

  vpc = local.create_network ? {
    network    = module.networking[0].network
    subnetwork = module.networking[0].subnetwork
  } : local.existing_vpc
}

module "cloud_sql" {
  count  = local.use_cloud_sql ? 1 : 0
  source = "../../modules/cloud-sql"

  project_id    = var.project_id
  region        = var.region
  name_prefix   = local.name_prefix
  production    = local.environment == "prod"
  network       = local.vpc.network
  runtime_email = module.iam.runtime_email

  depends_on = [google_project_service.api]
}
