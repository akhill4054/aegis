#!/usr/bin/env bash
set -euo pipefail

# Read only the refreshed identity and generation from the reviewed service update.
snapshot=$(terraform show -json "$RUNNER_TEMP/plan.tfplan" | jq -cer '
  [.resource_changes[]? |
    select(.address == "module.cloud_run[0].google_cloud_run_v2_service.server"
      and .change.actions == ["update"]) |
    .change.before | {name, project, location, uid, generation}] |
  if length == 0 then "skip" elif length == 1 then .[0] else error("Ambiguous service") end')
[[ "$snapshot" != skip ]] || exit 0

region=$(jq -er --arg project "$PROJECT" --arg name "aegis-$STACK-server" '
  select(.project == $project and .name == $name and (.uid | strings | length > 0)
    and (.generation | tonumber) > 0) | .location | strings | select(length > 0)' <<< "$snapshot")

gcloud run services describe "aegis-$STACK-server" --project="$PROJECT" --region="$region" --format=json |
  jq -e --argjson saved "$snapshot" '
    .metadata.uid == $saved.uid and
    (.metadata.generation | tonumber) == ($saved.generation | tonumber) and
    (.status.observedGeneration | tonumber) == ($saved.generation | tonumber) and
    any(.status.conditions[]; .type == "Ready" and .status == "True")
  ' > /dev/null || {
    echo "::error::Cloud Run changed or is not ready. Review the service and create a new plan."
    exit 1
  }
