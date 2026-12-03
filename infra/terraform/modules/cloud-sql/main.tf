variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "name_prefix" {
  type = string
}

variable "network" {
  type = string
}

variable "runtime_email" {
  type = string
}

variable "production" {
  type = bool
}

variable "disk_autoresize_limit" {
  type    = number
  default = 0
}

resource "google_sql_database_instance" "postgres" {
  project             = var.project_id
  name                = "${var.name_prefix}-postgres"
  region              = var.region
  database_version    = "POSTGRES_16"
  deletion_protection = var.production

  settings {
    edition                     = "ENTERPRISE"
    tier                        = var.production ? "db-custom-1-3840" : "db-f1-micro"
    availability_type           = "ZONAL"
    deletion_protection_enabled = var.production
    connector_enforcement       = "REQUIRED"
    disk_type                   = "PD_SSD"
    disk_autoresize             = true
    disk_autoresize_limit       = var.disk_autoresize_limit

    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }

    ip_configuration {
      ipv4_enabled    = false
      private_network = var.network
      ssl_mode        = "ENCRYPTED_ONLY"
    }

    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = var.production
      transaction_log_retention_days = var.production ? 7 : null

      backup_retention_settings {
        retained_backups = var.production ? 14 : 3
        retention_unit   = "COUNT"
      }
    }
  }
}

resource "google_sql_database" "aegis" {
  project         = var.project_id
  instance        = google_sql_database_instance.postgres.name
  name            = "aegis"
  deletion_policy = var.production ? "PREVENT" : "DELETE"
}

# PostgreSQL IAM service account usernames omit the final domain suffix.
resource "google_sql_user" "runtime" {
  project  = var.project_id
  instance = google_sql_database_instance.postgres.name
  name     = trimsuffix(var.runtime_email, ".gserviceaccount.com")
  type     = "CLOUD_IAM_SERVICE_ACCOUNT"
}

output "database_user" {
  value = google_sql_user.runtime.name
}

output "connection_name" {
  value = google_sql_database_instance.postgres.connection_name
}

output "database_name" {
  value = google_sql_database.aegis.name
}
