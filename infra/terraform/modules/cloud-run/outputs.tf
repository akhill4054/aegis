output "service" {
  value = {
    name = google_cloud_run_v2_service.server.name
    uri  = google_cloud_run_v2_service.server.uri
  }
}
