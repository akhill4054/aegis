variable "budget" {
  description = "Optional project-wide monthly budget. Configure once per project in the billing account currency."
  type = object({
    billing_account_id               = string
    monthly_units                    = number
    actual_thresholds                = optional(set(number), [0.25, 0.5, 0.8, 1])
    monitoring_notification_channels = optional(set(string), [])
    pubsub_topic                     = optional(string)
  })
  default = null

  validation {
    condition = var.budget == null ? true : try(
      can(regex("^[A-Z0-9]{6}-[A-Z0-9]{6}-[A-Z0-9]{6}$", var.budget.billing_account_id)) &&
      var.budget.monthly_units > 0 &&
      floor(var.budget.monthly_units) == var.budget.monthly_units &&
      contains(var.budget.actual_thresholds, 1) &&
      alltrue([for fraction in var.budget.actual_thresholds : fraction > 0 && fraction <= 1]),
      false
    )
    error_message = "Supply a billing account ID, positive whole currency units and alert fractions in (0, 1] including 1."
  }

  validation {
    condition = var.budget == null ? true : (
      alltrue([for channel in var.budget.monitoring_notification_channels :
        can(regex("^projects/[^/[:space:]]+/notificationChannels/[^/[:space:]]+$", channel))
      ]) &&
      (var.budget.pubsub_topic == null || can(regex("^projects/[^/[:space:]]+/topics/[^/[:space:]]+$", var.budget.pubsub_topic)))
    )
    error_message = "Use full resource names for Monitoring notification channels and the Pub/Sub topic."
  }
}

resource "google_billing_budget" "project" {
  count = var.budget == null ? 0 : 1

  billing_account = var.budget.billing_account_id
  display_name    = "Aegis monthly spend - ${var.project_id}"

  # Include unlabelled usage such as model calls. Never default to the whole account.
  budget_filter {
    projects               = ["projects/${module.iam.project_number}"]
    calendar_period        = "MONTH"
    credit_types_treatment = "EXCLUDE_ALL_CREDITS"
  }

  amount {
    specified_amount {
      units = tostring(var.budget.monthly_units)
    }
  }

  dynamic "threshold_rules" {
    for_each = var.budget.actual_thresholds
    content {
      threshold_percent = threshold_rules.value
      spend_basis       = "CURRENT_SPEND"
    }
  }

  threshold_rules {
    threshold_percent = 1
    spend_basis       = "FORECASTED_SPEND"
  }

  dynamic "all_updates_rule" {
    for_each = length(var.budget.monitoring_notification_channels) > 0 || var.budget.pubsub_topic != null ? [var.budget] : []

    content {
      monitoring_notification_channels = length(all_updates_rule.value.monitoring_notification_channels) > 0 ? all_updates_rule.value.monitoring_notification_channels : null
      pubsub_topic                     = all_updates_rule.value.pubsub_topic
      schema_version                   = all_updates_rule.value.pubsub_topic != null ? "1.0" : null
      disable_default_iam_recipients   = false
      enable_project_level_recipients  = true
    }
  }

  depends_on = [google_project_service.api]
}
