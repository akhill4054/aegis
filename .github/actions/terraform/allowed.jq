# Match the existing-resource update grants in bootstrap/permissions.tf.
length > 0 and all(.[];
  .actions == ["update"] and (
    .address == "module.registry.google_artifact_registry_repository.images" or
    .address == "module.cloud_run[0].google_cloud_run_v2_service.server" or
    .address == "module.cloud_sql[0].google_sql_database_instance.postgres"
  )
)
