variable "budget" {
  description = "Optional project-wide monthly budget. Configure once per project in the billing account currency."
  type = object({
    billing_account_id = string
    monthly_units      = number
    actual_thresholds  = optional(set(number), [0.25, 0.5, 0.8, 1])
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

  all_updates_rule {
    disable_default_iam_recipients  = false
    enable_project_level_recipients = true
  }

  depends_on = [google_project_service.api]
}
