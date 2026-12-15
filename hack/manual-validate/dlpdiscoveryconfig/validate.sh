#!/usr/bin/env bash
# Copyright 2026 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Human-style validation of the DLPDiscoveryConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dlpdiscoveryconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dlpdiscoveryconfig-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list discovery configs via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dlp/v1alpha1/dlpdiscoveryconfig/dlpdiscoveryconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DLPDiscoveryConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
DEPS=""
HAS_DEPS=0
HAS_TOPIC=0
HAS_TEMPLATE=0
TEMPLATE_K8S="dlpinspecttemplate-${MV_UNIQUE_ID}"
TOPIC_K8S="pubsubtopic-${MV_UNIQUE_ID}"

if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  HAS_DEPS=1
  if grep -q "kind: PubSubTopic" "${DEPS}"; then
    HAS_TOPIC=1
  fi
  if grep -q "kind: DLPInspectTemplate" "${DEPS}"; then
    HAS_TEMPLATE=1
  fi
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

CONFIG_K8S="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc["metadata"]["name"])' "${CREATE}")"
LOCATION="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("location", "us-central1"))' "${CREATE}")"

WANT_CONFIG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/discoveryConfigs/${CONFIG_K8S}"
CONFIG_URL="https://dlp.googleapis.com/v2/${WANT_CONFIG_NAME}"
TOPIC_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC_K8S}"
TEMPLATE_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dlpdiscoveryconfig "${CONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DLPDiscoveryConfig "${CONFIG_K8S}" 300
    if [[ "${HAS_TOPIC}" == "1" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
    fi
    if [[ "${HAS_TEMPLATE}" == "1" ]]; then
      mv_kubectl get dlpinspecttemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DLPInspectTemplate "${TEMPLATE_K8S}" 300
    fi
  fi

  if [[ -n "${CONFIG_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (discovery config gone)" PASS cloud/cleanup-leakcheck-config.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (discovery config gone)" FAIL cloud/cleanup-leakcheck-config.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${CONFIG_URL}"
    else
      mv_record cleanup "no leaked GCP resources (discovery config gone)" FAIL cloud/cleanup-leakcheck-config.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${CONFIG_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (discovery config never created)" PASS "" "CONFIG_URL unset"
  fi

  if [[ "${HAS_TOPIC}" == "1" ]]; then
    local code_top
    code_top="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
    if [[ "${code_top}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (topic gone)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
    fi
  fi

  if [[ -n "${TEMPLATE_URL}" ]]; then
    local code_tmpl
    code_tmpl="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
    if [[ "${code_tmpl}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (inspect template gone)" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
    fi
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || rc=1
  exit ${rc}
}
trap cleanup EXIT

# Enable required APIs
mv_enable_apis setup dlp.googleapis.com pubsub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ "${HAS_DEPS}" == "1" ]]; then
  mv_apply deps "${DEPS}"
  if [[ "${HAS_TEMPLATE}" == "1" ]]; then
    mv_wait_ready deps DLPInspectTemplate "${TEMPLATE_K8S}" 300
    mv_record deps "DLPInspectTemplate ready" PASS "" "${TEMPLATE_K8S}"
  fi
  if [[ "${HAS_TOPIC}" == "1" ]]; then
    mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
    mv_wait_http deps topic-rest "${TOPIC_URL}" 200 60
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create DLPDiscoveryConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create DLPDiscoveryConfig "${CONFIG_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
[[ -n "${STATUS_REF}" ]] || mv_die "status.externalRef was not populated on create"

# Cross-check status.externalRef against expected GCP resource name
mv_expect_eq create "status.externalRef matches expected GCP resource name" "${WANT_CONFIG_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Out-of-band raw REST GET
mv_wait_http create config-rest "${CONFIG_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-config-rest.json"

# Spec assertions out-of-band via raw REST API
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "displayName matches spec" "${CREATE_RESP}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_STATUS="$(jq -r '.spec.status // empty' "${SNAP}")"
if [[ -n "${WANT_STATUS}" ]]; then
  mv_expect_jq create "status matches spec" "${CREATE_RESP}" 'if .status == 1 then "RUNNING" elif .status == 2 then "PAUSED" else (.status // empty) end' "${WANT_STATUS}"
fi

# actions
HAS_ACTIONS="$(jq '.spec.actions | length // 0' "${SNAP}")"
if [[ "${HAS_ACTIONS}" -gt 0 ]]; then
  if jq -e '.spec.actions[] | has("publishToScc")' "${SNAP}" >/dev/null 2>&1; then
    mv_expect_jq create "actions publishToScc configured" "${CREATE_RESP}" 'any(.actions[]; has("publishToScc")) | tostring' "true"
  fi
  WANT_EVENT="$(jq -r '[.spec.actions[]?.pubSubNotification | select(. != null) | .event][0] // empty' "${SNAP}")"
  if [[ -n "${WANT_EVENT}" ]]; then
    WANT_TOPIC_REF="projects/${GCP_PROJECT_ID}/topics/${TOPIC_K8S}"
    mv_expect_jq create "actions pubsub topic matches" "${CREATE_RESP}" '[.actions[].pubSubNotification | select(. != null) | .topic][0]' "${WANT_TOPIC_REF}"
    mv_expect_jq create "actions pubsub event matches" "${CREATE_RESP}" '[.actions[].pubSubNotification | select(. != null) | if .event == 1 then "NEW_PROFILE" elif .event == 2 then "CHANGED_PROFILE" else (.event // empty) end][0]' "${WANT_EVENT}"
    WANT_DETAIL="$(jq -r '[.spec.actions[]?.pubSubNotification | select(. != null) | .detailOfMessage][0] // empty' "${SNAP}")"
    if [[ -n "${WANT_DETAIL}" ]]; then
      mv_expect_jq create "actions pubsub detailOfMessage matches" "${CREATE_RESP}" '[.actions[].pubSubNotification | select(. != null) | if .detailOfMessage == 1 then "TABLE_PROFILE" elif .detailOfMessage == 2 then "RESOURCE_NAME" else (.detailOfMessage // empty) end][0]' "${WANT_DETAIL}"
    fi
  fi
fi

# targets
HAS_TARGETS="$(jq '.spec.targets | length // 0' "${SNAP}")"
if [[ "${HAS_TARGETS}" -gt 0 ]]; then
  mv_expect_jq create "targets bigqueryTarget filter otherTables matches" "${CREATE_RESP}" '[.targets[].bigQueryTarget | select(. != null) | has("filter") and (.filter | has("otherTables"))][0] | tostring' "true"
  WANT_CREATED_AFTER="$(jq -r '[.spec.targets[]?.bigQueryTarget | select(. != null) | .conditions.createdAfter][0] // empty' "${SNAP}")"
  if [[ -n "${WANT_CREATED_AFTER}" ]]; then
    mv_expect_jq create "targets bigqueryTarget conditions createdAfter matches" "${CREATE_RESP}" '[.targets[].bigQueryTarget | select(. != null) | .conditions.createdAfter][0]' "${WANT_CREATED_AFTER}"
  fi
  WANT_REFRESH_FREQ="$(jq -r '[.spec.targets[]?.bigQueryTarget | select(. != null) | .cadence.refreshFrequency][0] // empty' "${SNAP}")"
  if [[ -n "${WANT_REFRESH_FREQ}" ]]; then
    mv_expect_jq create "targets bigqueryTarget cadence refreshFrequency matches" "${CREATE_RESP}" '[.targets[].bigQueryTarget | select(. != null) | if .cadence.refreshFrequency == 1 then "UPDATE_FREQUENCY_NEVER" elif .cadence.refreshFrequency == 4 then "UPDATE_FREQUENCY_MONTHLY" else (.cadence.refreshFrequency // empty) end][0]' "${WANT_REFRESH_FREQ}"
  fi
fi

# processingLocation
if jq -e '.spec.processingLocation?.imageFallbackLocation?.multiRegionProcessing != null' "${SNAP}" >/dev/null 2>&1; then
  mv_expect_jq create "processingLocation imageFallbackLocation multiRegionProcessing matches" "${CREATE_RESP}" '(.processingLocation.imageFallbackLocation | has("multiRegionProcessing")) | tostring' "true"
fi

# inspectTemplateRefs
HAS_TEMPLATES="$(jq '.spec.inspectTemplateRefs | length // 0' "${SNAP}")"
if [[ "${HAS_TEMPLATES}" -gt 0 ]]; then
  mv_expect_jq create "inspectTemplates count matches" "${CREATE_RESP}" '(.inspectTemplates | length) | tostring' "${HAS_TEMPLATES}"
  TEMPLATE_NAME="$(jq -r '.inspectTemplates[0] // empty' "${CREATE_RESP}")"
  if [[ -n "${TEMPLATE_NAME}" ]]; then
    TEMPLATE_URL="https://dlp.googleapis.com/v2/${TEMPLATE_NAME}"
    mv_wait_http create template-rest "${TEMPLATE_URL}" 200 60
    mv_record create "referenced inspectTemplate verified in GCP" PASS cloud/create-template-rest.json "${TEMPLATE_NAME}"
  fi
fi

mv_record create "out-of-band CLI describe" INFO "" "gcloud has no stable 'gcloud dlp discovery-configs' CLI group; validated via raw REST API"

# Functional check
LIST_URL="https://dlp.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/discoveryConfigs"
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create functional-list-configs GET "${LIST_URL}")"
  mv_expect_http create "REST GET discoveryConfigs list" 200 "${LIST_CODE}" "cloud/create-functional-list-configs.json"
  if jq -e --arg name "${WANT_CONFIG_NAME}" '[.discoveryConfigs[]?.name] | index($name) != null' "${MV_RUN_DIR}/cloud/create-functional-list-configs.json" >/dev/null 2>&1; then
    mv_record create "functional check: discovery config listed in discoveryConfigs" PASS cloud/create-functional-list-configs.json "${WANT_CONFIG_NAME}"
  else
    mv_record create "functional check: discovery config listed in discoveryConfigs" FAIL cloud/create-functional-list-configs.json "config not in list"
  fi
fi

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DLPDiscoveryConfig "${CONFIG_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DLPDiscoveryConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update config-rest "${CONFIG_URL}" 200 60
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-config-rest.json"

  # Updated fields
  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "displayName updated" "${UPDATE_RESP}" '.displayName // empty' "${WANT_UPD_DISPLAY_NAME}"
  fi

  WANT_UPD_STATUS="$(jq -r '.spec.status // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_STATUS}" ]]; then
    mv_expect_jq update "status updated" "${UPDATE_RESP}" 'if .status == 1 then "RUNNING" elif .status == 2 then "PAUSED" else (.status // empty) end' "${WANT_UPD_STATUS}"
  fi

  WANT_UPD_EVENT="$(jq -r '[.spec.actions[]?.pubSubNotification | select(. != null) | .event][0] // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_EVENT}" ]]; then
    mv_expect_jq update "actions pubsub event updated" "${UPDATE_RESP}" '[.actions[].pubSubNotification | select(. != null) | if .event == 1 then "NEW_PROFILE" elif .event == 2 then "CHANGED_PROFILE" else (.event // empty) end][0]' "${WANT_UPD_EVENT}"
  fi

  WANT_UPD_DETAIL="$(jq -r '[.spec.actions[]?.pubSubNotification | select(. != null) | .detailOfMessage][0] // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DETAIL}" ]]; then
    mv_expect_jq update "actions pubsub detailOfMessage updated" "${UPDATE_RESP}" '[.actions[].pubSubNotification | select(. != null) | if .detailOfMessage == 1 then "TABLE_PROFILE" elif .detailOfMessage == 2 then "RESOURCE_NAME" else (.detailOfMessage // empty) end][0]' "${WANT_UPD_DETAIL}"
  fi

  WANT_UPD_REFRESH_FREQ="$(jq -r '[.spec.targets[]?.bigQueryTarget | select(. != null) | .cadence.refreshFrequency][0] // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_REFRESH_FREQ}" ]]; then
    mv_expect_jq update "targets bigqueryTarget cadence refreshFrequency updated" "${UPDATE_RESP}" '[.targets[].bigQueryTarget | select(. != null) | if .cadence.refreshFrequency == 1 then "UPDATE_FREQUENCY_NEVER" elif .cadence.refreshFrequency == 4 then "UPDATE_FREQUENCY_MONTHLY" else (.cadence.refreshFrequency // empty) end][0]' "${WANT_UPD_REFRESH_FREQ}"
  fi

  # Unchanged fields
  if jq -e '.spec.actions[] | has("publishToScc")' "${SNAP_UPD}" >/dev/null 2>&1; then
    mv_expect_jq update "actions publishToScc unchanged" "${UPDATE_RESP}" 'any(.actions[]; has("publishToScc")) | tostring' "true"
  fi
  if [[ -n "${WANT_EVENT}" ]]; then
    mv_expect_jq update "actions pubsub topic unchanged" "${UPDATE_RESP}" '[.actions[].pubSubNotification | select(. != null) | .topic][0]' "${WANT_TOPIC_REF}"
  fi
  if [[ "${HAS_TARGETS}" -gt 0 ]]; then
    mv_expect_jq update "targets bigqueryTarget filter otherTables unchanged" "${UPDATE_RESP}" '[.targets[].bigQueryTarget | select(. != null) | has("filter") and (.filter | has("otherTables"))][0] | tostring' "true"
    if [[ -n "${WANT_CREATED_AFTER}" ]]; then
      mv_expect_jq update "targets bigqueryTarget conditions createdAfter unchanged" "${UPDATE_RESP}" '[.targets[].bigQueryTarget | select(. != null) | .conditions.createdAfter][0]' "${WANT_CREATED_AFTER}"
    fi
  fi
  if jq -e '.spec.processingLocation?.imageFallbackLocation?.multiRegionProcessing != null' "${SNAP_UPD}" >/dev/null 2>&1; then
    mv_expect_jq update "processingLocation imageFallbackLocation multiRegionProcessing unchanged" "${UPDATE_RESP}" '(.processingLocation.imageFallbackLocation | has("multiRegionProcessing")) | tostring' "true"
  fi
  if [[ -n "${TEMPLATE_NAME}" ]]; then
    mv_expect_jq update "inspectTemplates unchanged" "${UPDATE_RESP}" '.inspectTemplates[0]' "${TEMPLATE_NAME}"
  fi

  CREATE_UPD_TIME="$(jq -r '.updateTime // empty' "${CREATE_RESP}")"
  NEW_UPD_TIME="$(jq -r '.updateTime // empty' "${UPDATE_RESP}")"
  mv_record update "updateTime before/after update" INFO cloud/update-config-rest.json "${CREATE_UPD_TIME} -> ${NEW_UPD_TIME}"
fi

# --- Phase: steady state ---
sleep 20
mv_wait_ready steady DLPDiscoveryConfig "${CONFIG_K8S}" 60
SNAP_STEADY="$(mv_snapshot steady DLPDiscoveryConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete ---
mv_delete delete DLPDiscoveryConfig "${CONFIG_K8S}" 300
mv_wait_http delete config-rest-404 "${CONFIG_URL}" 404 60

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete functional-list-configs GET "${LIST_URL}")"
  if jq -e --arg name "${WANT_CONFIG_NAME}" '[.discoveryConfigs[]?.name] | index($name) != null' "${MV_RUN_DIR}/cloud/delete-functional-list-configs.json" >/dev/null 2>&1; then
    mv_record delete "functional check: discovery config no longer in discoveryConfigs" FAIL cloud/delete-functional-list-configs.json "config still in list"
  else
    mv_record delete "functional check: discovery config no longer in discoveryConfigs" PASS cloud/delete-functional-list-configs.json "config removed"
  fi
fi

# Cloud Audit logs check
# CreateDiscoveryConfig sets protoPayload.resourceName to the parent location and the resource name in protoPayload.response.name.
CREATE_AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.methodName=\"google.privacy.dlp.v2.DlpService.CreateDiscoveryConfig\" AND protoPayload.response.name:\"${CONFIG_K8S}\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${CREATE_AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --limit=1 --format=json >"${MV_RUN_DIR}/cloud/delete-audit-create.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-create.json"
if jq -e 'length > 0' "${MV_RUN_DIR}/cloud/delete-audit-create.json" >/dev/null 2>&1; then
  mv_record delete "audit log write call CreateDiscoveryConfig" PASS cloud/delete-audit-create.json "CreateDiscoveryConfig"
else
  mv_record delete "audit log write call CreateDiscoveryConfig" FAIL cloud/delete-audit-create.json "not found in audit logs"
fi

WANT_AUDIT="UpdateDiscoveryConfig,DeleteDiscoveryConfig"
if [[ -z "${UPDATE}" ]]; then
  WANT_AUDIT="DeleteDiscoveryConfig"
fi
mv_expect_audit delete audit-config "${CONFIG_K8S}" "${WANT_AUDIT}"

# --- Phase: teardown ---
if [[ "${HAS_TOPIC}" == "1" ]]; then
  mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http teardown topic-rest-404 "${TOPIC_URL}" 404 60
fi
if [[ "${HAS_TEMPLATE}" == "1" ]]; then
  mv_delete teardown DLPInspectTemplate "${TEMPLATE_K8S}" 300
  if [[ -n "${TEMPLATE_URL}" ]]; then
    mv_wait_http teardown template-rest-404 "${TEMPLATE_URL}" 404 60
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
