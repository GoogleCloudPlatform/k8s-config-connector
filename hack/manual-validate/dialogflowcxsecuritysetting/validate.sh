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

# Human-style validation of the DialogflowCXSecuritySetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxsecuritysetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the dialogflowcxsecuritysetting-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing security settings)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxsecuritysetting/dialogflowcxsecuritysetting-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXSecuritySetting
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
SETTING_K8S="$(sed -n 's/^[[:space:]]*name:[[:space:]]*//p' "${CREATE}" | head -1 | tr -d '"'\''\r')"
LOCATION="$(sed -n 's/^[[:space:]]*location:[[:space:]]*//p' "${CREATE}" | head -1 | tr -d '"'\''\r')"
LOCATION="${LOCATION:-us-central1}"

LIST_URL="https://${LOCATION}-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securitySettings"
SETTING_URL=""
CLOUD_NAME=""
SETTING_ID=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get dialogflowcxsecuritysetting "${SETTING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup DialogflowCXSecuritySetting "${SETTING_K8S}" 300
    fi
  fi

  if [[ -n "${SETTING_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-setting GET "${SETTING_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (security setting gone)" PASS cloud/cleanup-leakcheck-setting.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (security setting gone)" FAIL cloud/cleanup-leakcheck-setting.json \
        "could not verify (HTTP ${code}); check manually: ${SETTING_URL}"
    else
      mv_record cleanup "no leaked GCP resources (security setting gone)" FAIL cloud/cleanup-leakcheck-setting.json \
        "HTTP ${code}; clean up manually: DELETE ${SETTING_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (no security setting created)" PASS "" "security setting was not created"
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

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup dialogflow.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for DialogflowCXSecuritySetting"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXSecuritySetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXSecuritySetting "${SETTING_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_REDACTION_STRATEGY="$(jq -r '.spec.redactionStrategy // empty' "${SNAP}")"
WANT_REDACTION_SCOPE="$(jq -r '.spec.redactionScope // empty' "${SNAP}")"
WANT_RETENTION_WINDOW_DAYS="$(jq -r '.spec.retentionWindowDays // empty' "${SNAP}")"
WANT_RETENTION_STRATEGY="$(jq -r '.spec.retentionStrategy // empty' "${SNAP}")"
WANT_PURGE_DATA_TYPES="$(jq -r '[.spec.purgeDataTypes[]?] | sort | join(",")' "${SNAP}")"
WANT_INSIGHTS_EXPORT="$(jq -r '.spec.insightsExportSettings.enableInsightsExport // empty' "${SNAP}")"
WANT_AUDIO_GCS_BUCKET="$(jq -r '.spec.audioExportSettings.gcsBucket // empty' "${SNAP}")"
WANT_AUDIO_EXPORT_PATTERN="$(jq -r '.spec.audioExportSettings.audioExportPattern // empty' "${SNAP}")"
WANT_AUDIO_REDACTION="$(jq -r '.spec.audioExportSettings.enableAudioRedaction // empty' "${SNAP}")"
WANT_INSPECT_TEMPLATE="$(jq -r '.spec.inspectTemplate // empty' "${SNAP}")"
WANT_DEIDENTIFY_TEMPLATE="$(jq -r '.spec.deidentifyTemplate // empty' "${SNAP}")"

# Find the server-generated security setting out-of-band via ListSecuritySettings
start=$(date +%s)
while :; do
  mv_rest create list-settings GET "${LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.securitySettings[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-settings.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListSecuritySettings contains setting matching displayName" PASS cloud/create-list-settings.json "${CLOUD_NAME}"
  SETTING_ID="${CLOUD_NAME##*/}"
  SETTING_URL="https://${LOCATION}-dialogflow.googleapis.com/v3/${CLOUD_NAME}"
else
  mv_record create "ListSecuritySettings contains setting matching displayName" FAIL cloud/create-list-settings.json "not found in ${LIST_URL}"
  # Fall back to status.externalRef if listing didn't find it yet
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF#*dialogflow.googleapis.com/}"
    CLOUD_NAME="${CLOUD_NAME#/}"
    SETTING_ID="${CLOUD_NAME##*/}"
    SETTING_URL="https://${LOCATION}-dialogflow.googleapis.com/v3/${CLOUD_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  STATUS_CLEAN="${STATUS_REF#*dialogflow.googleapis.com/}"
  STATUS_CLEAN="${STATUS_CLEAN#/}"
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_CLEAN}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create setting "${SETTING_URL}" 200

mv_record create "gcloud CLI surface" INFO "cloud/create-setting.json" \
  "no gcloud CLI command for dialogflow cx security settings; REST GET and ListSecuritySettings used out of band"

# Compare spec fields against cloud response
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.displayName' "${WANT_DISPLAY_NAME}"

if [[ -n "${WANT_REDACTION_STRATEGY}" ]]; then
  mv_expect_jq create "cloud redactionStrategy matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.redactionStrategy // empty' "${WANT_REDACTION_STRATEGY}"
fi

if [[ -n "${WANT_REDACTION_SCOPE}" ]]; then
  mv_expect_jq create "cloud redactionScope matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.redactionScope // empty' "${WANT_REDACTION_SCOPE}"
fi

if [[ -n "${WANT_RETENTION_WINDOW_DAYS}" ]]; then
  mv_expect_jq create "cloud retentionWindowDays matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '(.retentionWindowDays // empty | tostring)' "${WANT_RETENTION_WINDOW_DAYS}"
fi

if [[ -n "${WANT_RETENTION_STRATEGY}" ]]; then
  mv_expect_jq create "cloud retentionStrategy matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.retentionStrategy // empty' "${WANT_RETENTION_STRATEGY}"
fi

if [[ -n "${WANT_PURGE_DATA_TYPES}" ]]; then
  GOT_PURGE_TYPES="$(jq -r '[.purgeDataTypes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-setting.json")"
  mv_expect_eq create "cloud purgeDataTypes matches spec" "${WANT_PURGE_DATA_TYPES}" "${GOT_PURGE_TYPES}" "cloud/create-setting.json"
fi

if [[ -n "${WANT_INSIGHTS_EXPORT}" ]]; then
  mv_expect_jq create "cloud insightsExportSettings.enableInsightsExport matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '(.insightsExportSettings.enableInsightsExport // false | tostring)' "${WANT_INSIGHTS_EXPORT}"
fi

if [[ -n "${WANT_AUDIO_GCS_BUCKET}" ]]; then
  mv_expect_jq create "cloud audioExportSettings.gcsBucket matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.audioExportSettings.gcsBucket // empty' "${WANT_AUDIO_GCS_BUCKET}"
fi

if [[ -n "${WANT_AUDIO_EXPORT_PATTERN}" ]]; then
  mv_expect_jq create "cloud audioExportSettings.audioExportPattern matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.audioExportSettings.audioExportPattern // empty' "${WANT_AUDIO_EXPORT_PATTERN}"
fi

if [[ -n "${WANT_AUDIO_REDACTION}" ]]; then
  mv_expect_jq create "cloud audioExportSettings.enableAudioRedaction matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '(.audioExportSettings.enableAudioRedaction // false | tostring)' "${WANT_AUDIO_REDACTION}"
fi

if [[ -n "${WANT_INSPECT_TEMPLATE}" ]]; then
  mv_expect_jq create "cloud inspectTemplate matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.inspectTemplate // empty' "${WANT_INSPECT_TEMPLATE}"
fi

if [[ -n "${WANT_DEIDENTIFY_TEMPLATE}" ]]; then
  mv_expect_jq create "cloud deidentifyTemplate matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.deidentifyTemplate // empty' "${WANT_DEIDENTIFY_TEMPLATE}"
fi

# Functional check: ListSecuritySettings returns the created resource
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-settings GET "${LIST_URL}")"
  mv_expect_http create "REST GET verify-list-settings returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-settings.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.securitySettings[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-settings.json")"
  mv_expect_eq create "ListSecuritySettings returns created security setting" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-settings.json
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowCXSecuritySetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot update DialogflowCXSecuritySetting "${SETTING_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPD_RETENTION_WINDOW_DAYS="$(jq -r '.spec.retentionWindowDays // empty' "${SNAP}")"
WANT_UPD_RETENTION_STRATEGY="$(jq -r '.spec.retentionStrategy // empty' "${SNAP}")"
WANT_UPD_REDACTION_STRATEGY="$(jq -r '.spec.redactionStrategy // empty' "${SNAP}")"
WANT_UPD_REDACTION_SCOPE="$(jq -r '.spec.redactionScope // empty' "${SNAP}")"
WANT_UPD_INSIGHTS_EXPORT="$(jq -r '.spec.insightsExportSettings.enableInsightsExport // empty' "${SNAP}")"

mv_wait_http update setting "${SETTING_URL}" 200

# Compare updated spec fields against cloud response
if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-setting.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
fi

if [[ -n "${WANT_UPD_RETENTION_WINDOW_DAYS}" ]]; then
  mv_expect_jq update "cloud retentionWindowDays updated to new spec" "${MV_RUN_DIR}/cloud/update-setting.json" '(.retentionWindowDays // empty | tostring)' "${WANT_UPD_RETENTION_WINDOW_DAYS}"
fi

if [[ -n "${WANT_UPD_RETENTION_STRATEGY}" ]]; then
  mv_expect_jq update "cloud retentionStrategy updated to new spec" "${MV_RUN_DIR}/cloud/update-setting.json" '.retentionStrategy // empty' "${WANT_UPD_RETENTION_STRATEGY}"
fi

if [[ -n "${WANT_UPD_REDACTION_STRATEGY}" ]]; then
  mv_expect_jq update "cloud redactionStrategy updated to new spec" "${MV_RUN_DIR}/cloud/update-setting.json" '.redactionStrategy // empty' "${WANT_UPD_REDACTION_STRATEGY}"
fi

if [[ -n "${WANT_UPD_REDACTION_SCOPE}" ]]; then
  mv_expect_jq update "cloud redactionScope updated to new spec" "${MV_RUN_DIR}/cloud/update-setting.json" '.redactionScope // empty' "${WANT_UPD_REDACTION_SCOPE}"
fi

if [[ -n "${WANT_UPD_INSIGHTS_EXPORT}" ]]; then
  mv_expect_jq update "cloud insightsExportSettings.enableInsightsExport updated to new spec" "${MV_RUN_DIR}/cloud/update-setting.json" '(.insightsExportSettings.enableInsightsExport // false | tostring)' "${WANT_UPD_INSIGHTS_EXPORT}"
fi

# Functional check: ListSecuritySettings reflects updated values
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-settings GET "${LIST_URL}")"
  mv_expect_http update "REST GET verify-list-settings returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-settings.json"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    UPD_NAME="$(jq -r --arg dn "${WANT_UPD_DISPLAY_NAME}" '[.securitySettings[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-settings.json")"
    mv_expect_eq update "ListSecuritySettings reflects updated displayName" "${CLOUD_NAME}" "${UPD_NAME}" cloud/update-verify-list-settings.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXSecuritySetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXSecuritySetting "${SETTING_K8S}" 300
mv_wait_http delete setting-gone "${SETTING_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-settings GET "${LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-settings returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-settings.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.securitySettings[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-settings.json")"
  mv_expect_eq delete "ListSecuritySettings no longer contains deleted setting" "" "${FOUND_DELETED}" cloud/delete-verify-list-settings.json
fi

# Check Cloud Audit Logs: prove what GCP actually received over the resource's whole life:
# exactly CreateSecuritySettings, UpdateSecuritySettings, DeleteSecuritySettings.
# For server-generated IDs, Create logs the resource name in protoPayload.response.name,
# while Update/Delete log it in protoPayload.resourceName.
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"dialogflow.googleapis.com\" AND (protoPayload.resourceName:\"securitySettings/${SETTING_ID}\" OR protoPayload.response.name:\"securitySettings/${SETTING_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES='[]'
AUDIT_CALLS=""
start=$(date +%s)
while :; do
  AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
  echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
  AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
  [[ "${AUDIT_CALLS}" == "CreateSecuritySettings,UpdateSecuritySettings,DeleteSecuritySettings" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 10
done

mv_trace "gcloud logging read '${AUDIT_FILTER}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
  "$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || echo 0) entries: ${AUDIT_CALLS:-none}" "cloud/delete-audit.json"
mv_expect_eq delete "audit log write calls on securitySettings/${SETTING_ID}" \
  "CreateSecuritySettings,UpdateSecuritySettings,DeleteSecuritySettings" "${AUDIT_CALLS}" "cloud/delete-audit.json"

# --- Phase: teardown ---------------------------------------------------------
mv_record teardown "dependencies" INFO "" "no dependencies to teardown"

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
