locals {
  vertex_location = coalesce(var.config.vertex_location, var.region)

  environment = merge({
    APP_ENV               = var.production ? "prod" : "dev"
    HOST                  = "0.0.0.0"
    GOOGLE_CLOUD_PROJECT  = var.project_id
    GOOGLE_CLOUD_LOCATION = local.vertex_location
    GEMINI_MODEL          = var.config.gemini_model
    DLP_MODE              = "cloud"
    DLP_KEY_NAME          = var.dlp_key_name
    USE_LOCAL_MODEL       = tostring(var.llm_provider == "custom")
    OLLAMA_BASE_URL       = trimsuffix(var.config.ollama_base_url, "/")
    EMBEDDING_PROVIDER    = "ollama"
    EMBEDDING_MODEL       = "nomic-embed-text"
    EMBEDDING_DIMENSIONS  = "768"
    }, var.llm_provider == "custom" ? {
    LOCAL_MODEL       = var.config.local_model
    LOCAL_MODEL_THINK = tostring(var.config.local_model_think)
    } : {},
    var.config.firebase_project_id == null ? {} : { FIREBASE_PROJECT_ID = var.config.firebase_project_id },
    var.config.ollama_chat_base_url == null ? {} : { OLLAMA_CHAT_BASE_URL = trimsuffix(var.config.ollama_chat_base_url, "/") },
    var.config.database_startup_timeout_seconds == 0 ? {} : { DATABASE_STARTUP_TIMEOUT_SECONDS = tostring(var.config.database_startup_timeout_seconds) },
    var.config.audit_store_raw ? {} : { AUDIT_STORE_RAW = "false" },
    var.config.adk_auto_migrate ? {} : { ADK_AUTO_MIGRATE = "false" },
  )

  secret_versions = {
    DATABASE_URL    = var.config.database_secret_version
    DLP_WRAPPED_KEY = var.config.wrapped_key_version
  }
}

resource "google_cloud_run_v2_service" "server" {
  project              = var.project_id
  location             = var.region
  name                 = "${var.name_prefix}-server"
  ingress              = "INGRESS_TRAFFIC_INTERNAL_ONLY"
  invoker_iam_disabled = false
  deletion_protection  = var.production

  scaling {
    min_instance_count = 0
    max_instance_count = var.config.max_instances
  }

  template {
    service_account                  = var.runtime_email
    execution_environment            = "EXECUTION_ENVIRONMENT_GEN2"
    timeout                          = "900s"
    max_instance_request_concurrency = 8

    dynamic "vpc_access" {
      for_each = var.vpc[*]
      content {
        egress = "PRIVATE_RANGES_ONLY"
        network_interfaces {
          network    = vpc_access.value.network
          subnetwork = vpc_access.value.subnetwork
        }
      }
    }

    # Keep the ingress container first. CD owns only this image after bootstrap.
    containers {
      name       = "server"
      image      = "${var.image_path}@${var.config.image_digest}"
      depends_on = var.cloud_sql == null ? [] : ["cloud-sql-proxy"]

      ports {
        container_port = 8080
      }

      resources {
        limits   = { cpu = "1", memory = "512Mi" }
        cpu_idle = true
      }

      dynamic "env" {
        for_each = local.environment
        content {
          name  = env.key
          value = env.value
        }
      }

      dynamic "env" {
        for_each = local.secret_versions
        content {
          name = env.key
          value_source {
            secret_key_ref {
              secret  = var.secret_ids[env.key]
              version = env.value
            }
          }
        }
      }

      startup_probe {
        period_seconds    = 5
        timeout_seconds   = 3
        failure_threshold = 24
        http_get {
          path = "/health"
          port = 8080
        }
      }

      liveness_probe {
        period_seconds    = 30
        timeout_seconds   = 5
        failure_threshold = 3
        http_get {
          path = "/health"
          port = 8080
        }
      }
    }

    dynamic "containers" {
      for_each = var.cloud_sql[*]
      content {
        name  = "cloud-sql-proxy"
        image = var.config.proxy_digest == null ? null : "gcr.io/cloud-sql-connectors/cloud-sql-proxy@${var.config.proxy_digest}"
        args = [
          "--private-ip", "--address=127.0.0.1", "--port=5432",
          "--lazy-refresh", # CPU can be throttled between requests.
          "--health-check", "--http-address=0.0.0.0", "--http-port=9090",
          "--structured-logs", containers.value.connection_name,
        ]

        resources {
          limits   = { cpu = "1", memory = "512Mi" }
          cpu_idle = true
        }

        startup_probe {
          period_seconds    = 5
          timeout_seconds   = 3
          failure_threshold = 24
          http_get {
            path = "/readiness"
            port = 9090
          }
        }
      }
    }
  }

  lifecycle {
    # Release workflows own the server image and any explicit rollback routing.
    ignore_changes = [template[0].containers[0].image, traffic]

    precondition {
      condition     = var.embedding_provider == "custom"
      error_message = "The server currently supports only Ollama embeddings."
    }

    precondition {
      condition     = var.llm_provider != "custom" || trimspace(var.config.local_model) != ""
      error_message = "Set local_model for the Ollama chat provider."
    }

    precondition {
      condition = (
        var.llm_provider != "vertex_ai" ||
        var.config.gemini_model != "gemini-3.5-flash-lite" ||
        contains(["global", "us", "eu", "asia-south1"], local.vertex_location)
      )
      error_message = "Select a supported Gemini 3.5 Flash-Lite vertex_location for your billing mode and data residency requirements."
    }

    precondition {
      condition     = var.cloud_sql == null || (var.vpc != null && var.config.proxy_digest != null)
      error_message = "Cloud SQL requires private networking and a pinned Cloud SQL Auth Proxy v2 digest."
    }
  }
}

# Keep release permissions on this service. Creation, deletion and IAM stay with operators.
resource "google_project_iam_custom_role" "release" {
  project = var.project_id
  role_id = "${replace(var.name_prefix, "-", "_")}_release"
  title   = "${var.name_prefix} Cloud Run releases"
  permissions = [
    "run.operations.get",
    "run.revisions.get",
    "run.services.get",
    "run.services.update",
  ]
}

resource "google_cloud_run_v2_service_iam_member" "deployer" {
  project  = var.project_id
  location = google_cloud_run_v2_service.server.location
  name     = google_cloud_run_v2_service.server.name
  role     = google_project_iam_custom_role.release.name
  member   = "serviceAccount:${var.deploy_email}"
}

resource "google_cloud_run_v2_service_iam_member" "invoker" {
  for_each = var.config.invoker_service_accounts

  project  = var.project_id
  location = google_cloud_run_v2_service.server.location
  name     = google_cloud_run_v2_service.server.name
  role     = "roles/run.invoker"
  member   = "serviceAccount:${each.value}"
}
