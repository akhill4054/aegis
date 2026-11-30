locals {
  environment = "dev"
  name_prefix = "aegis-${local.environment}"
  labels = {
    application = "aegis"
    environment = local.environment
    managed_by  = "terraform"
  }
}
