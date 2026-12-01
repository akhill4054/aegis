#!/usr/bin/env bash
set -euo pipefail

flags=(--project="$PROJECT" --region="$REGION" --quiet)
runtime="aegis-prod-runtime@$PROJECT.iam.gserviceaccount.com"
target="$IMAGE@$DIGEST"

describe_service() {
  gcloud run services describe "$SERVICE" "${flags[@]}" --format=json
}

# Never silently collapse an operator-managed traffic split.
previous=$(describe_service | jq -er --arg runtime "$runtime" '
  select(.spec.template.spec.serviceAccountName == $runtime) |
  select(any(.spec.template.spec.containers[]; .name == "server")) |
  .status.traffic[] | select(.percent == 100) | .revisionName // empty')
echo "Previous production revision: $previous" >> "$GITHUB_STEP_SUMMARY"

case "$MODE" in
  deploy)
    gcloud run services update "$SERVICE" "${flags[@]}" --no-traffic \
      --container=server --image="$target"
    revision=$(describe_service | jq -er '
      select(.status.latestCreatedRevisionName == .status.latestReadyRevisionName) |
      .status.latestReadyRevisionName // empty')
    ;;
  rollback)
    revision="$REVISION"
    [[ "$revision" != "$previous" ]]
    ;;
  *) exit 1 ;;
esac

# Verify the immutable revision itself, including its parent service and server image.
gcloud run revisions describe "$revision" "${flags[@]}" --format=json |
  jq -e --arg service "$SERVICE" --arg runtime "$runtime" --arg target "$target" '
    .metadata.labels["serving.knative.dev/service"] == $service and
    .spec.serviceAccountName == $runtime and
    any(.spec.containers[]; .name == "server" and .image == $target) and
    any(.status.conditions[]; .type == "Ready" and .status == "True")
  ' > /dev/null

describe_service | jq -e --arg previous "$previous" '
  any(.status.traffic[]; .revisionName == $previous and .percent == 100)
' > /dev/null

gcloud run services update-traffic "$SERVICE" "${flags[@]}" --to-revisions="$revision=100"
describe_service | jq -e --arg revision "$revision" '
  any(.status.conditions[]; .type == "Ready" and .status == "True") and
  any(.status.traffic[]; .revisionName == $revision and .percent == 100)
' > /dev/null
printf 'Production %s: 100%% to `%s` at `%s`\n' "$MODE" "$revision" "$DIGEST" >> "$GITHUB_STEP_SUMMARY"
