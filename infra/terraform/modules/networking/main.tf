variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "name_prefix" {
  type = string
}

variable "subnet_cidr" {
  type = string
}

resource "google_compute_network" "private" {
  project                 = var.project_id
  name                    = "${var.name_prefix}-vpc"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "run" {
  project                  = var.project_id
  name                     = "${var.name_prefix}-run"
  region                   = var.region
  network                  = google_compute_network.private.id
  ip_cidr_range            = var.subnet_cidr
  private_ip_google_access = true
}

# Reserve a separate service producer range outside the Cloud Run subnet.
resource "google_compute_global_address" "services" {
  project       = var.project_id
  name          = "${var.name_prefix}-services"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 24
  network       = google_compute_network.private.id

  depends_on = [google_compute_subnetwork.run]
}

resource "google_service_networking_connection" "sql" {
  network                 = google_compute_network.private.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.services.name]
}

output "network" {
  value      = google_compute_network.private.id
  depends_on = [google_service_networking_connection.sql]
}

output "subnetwork" {
  value = google_compute_subnetwork.run.id
}
