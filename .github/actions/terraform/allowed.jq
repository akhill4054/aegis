# Compare complete resource values. Only explicitly reviewed fields may vary.
# Unknown values are accepted only for provider-generated metadata.
def computed_paths:
  if .address == "module.cloud_run[0].google_cloud_run_v2_service.server" then
    ["generation","observed_generation","update_time","last_modifier","etag",
     "latest_created_revision","latest_ready_revision","conditions","terminal_condition",
     "reconciling","traffic_statuses","uri","urls"] | map([.])
  elif .address == "module.registry.google_artifact_registry_repository.images" then
    [["update_time"]]
  elif .address == "module.cloud_sql[0].google_sql_database_instance.postgres" then
    [["settings",0,"version"]]
  else [] end;

# Permit pinned secret rotation without changing secret names or bindings.
def stable_service:
  del(.scaling[0].max_instance_count) |
  (.template[0].containers[0].env[]?.value_source[]?.secret_key_ref[]? |
    select(.version | strings | test("^[1-9][0-9]*$")) | .version) = {pinned: true};

def permitted:
  if .address == "module.cloud_run[0].google_cloud_run_v2_service.server" then
    .change.after.ingress == "INGRESS_TRAFFIC_INTERNAL_ONLY" and
    .change.after.invoker_iam_disabled == false and
    (.change.before | stable_service) ==
    (.change.after | stable_service)
  elif .address == "module.cloud_sql[0].google_sql_database_instance.postgres" then
    (.change.before | del(.settings[0].disk_autoresize_limit)) ==
    (.change.after | del(.settings[0].disk_autoresize_limit))
  elif .address == "module.registry.google_artifact_registry_repository.images" then
    .change.after.cleanup_policy_dry_run == true and
    .change.after.docker_config[0].immutable_tags == true and
    (.change.before | del(.cleanup_policies)) == (.change.after | del(.cleanup_policies))
  else false end;

[.resource_changes[]? | select(.mode == "managed" and .change.actions != ["no-op"])] |
length > 0 and all(.[];
  computed_paths as $metadata |
  .change.actions == ["update"] and
  (.change.after_unknown | delpaths($metadata) | all(..; . != true)) and
  (.change.before |= delpaths($metadata) | .change.after |= delpaths($metadata) | permitted)
)
