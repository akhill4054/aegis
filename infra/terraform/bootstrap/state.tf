locals {
  state_paths = {
    for key, job in local.jobs : key => "projects/_/buckets/${job.state_bucket}/objects/aegis/${job.env}/default"
  }
}

# The GCS backend lists workspaces at bucket scope. Object reads are narrower.
resource "google_storage_bucket_iam_member" "read" {
  for_each = local.jobs

  bucket = each.value.state_bucket
  role   = "roles/storage.objectViewer"
  member = "serviceAccount:${google_service_account.job[each.key].email}"

  condition {
    title      = "aegis-${each.key}-read"
    expression = "resource.type == 'storage.googleapis.com/Bucket' || resource.name == '${local.state_paths[each.key]}.tfstate'"
  }
}

resource "google_storage_bucket_iam_member" "write" {
  for_each = local.jobs

  bucket = each.value.state_bucket
  role   = "roles/storage.objectUser"
  member = "serviceAccount:${google_service_account.job[each.key].email}"

  condition {
    title = "aegis-${each.key}-write"
    expression = join(" || ", concat(
      ["resource.name == '${local.state_paths[each.key]}.tflock'"],
      each.value.action == "apply" ? ["resource.name == '${local.state_paths[each.key]}.tfstate'"] : [],
    ))
  }
}

# Saved plans can contain state. Only the planner publishes and only apply retrieves.
resource "google_storage_bucket_iam_member" "plans" {
  for_each = local.jobs

  bucket = each.value.state_bucket
  role   = each.value.action == "plan" ? "roles/storage.objectCreator" : "roles/storage.objectViewer"
  member = "serviceAccount:${google_service_account.job[each.key].email}"

  condition {
    title      = "aegis-${each.key}-plans"
    expression = "resource.name.startsWith('projects/_/buckets/${each.value.state_bucket}/objects/aegis/${each.value.env}/plans/')"
  }
}
