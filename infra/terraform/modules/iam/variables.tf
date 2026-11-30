variable "project_id" {
  type = string
}

variable "region" {
  type = string
}

variable "name_prefix" {
  type = string
}

variable "environment" {
  type = string
}

variable "repository_id" {
  type = string
}

variable "secret_ids" {
  type = map(string)
}

variable "use_vertex_ai" {
  type = bool
}

variable "use_cloud_sql" {
  type = bool
}

variable "dlp_key_name" {
  type = string
}

variable "github" {
  type = object({
    owner_id      = string
    repository_id = string
  })
  default = null
}
