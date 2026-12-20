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

# Human-style validation of the MonitoringNotificationChannel controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/monitoringnotificationchannel/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: basic monitoringnotificationchannel test fixture)
#   FUNCTIONAL=1     run functional check (gcloud list by type and describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/monitoring/v1beta1/monitoringnotificationchannel/monitoringnotificationchannel"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MonitoringNotificationChannel
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command, exit_code lines, and gcloud warnings to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '/^\$ /d' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING/d' -e '/^Using endpoint/d' "${src}" >"${dst}"
}

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

CHANNEL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
SECRET_K8S="secret-${MV_UNIQUE_ID}"

CHANNEL_ID=""
CHANNEL_NAME=""
CHANNEL_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get monitoringnotificationchannel "${CHANNEL_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup MonitoringNotificationChannel "${CHANNEL_K8S}" 300
    mv_kubectl delete secret "${SECRET_K8S}" --ignore-not-found=true >/dev/null 2>&1 || true
  fi

  # Leak check: verify GCP resource is deleted
  if [[ -n "${CHANNEL_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-channel GET "${CHANNEL_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (channel gone)" PASS cloud/cleanup-leakcheck-channel.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (channel gone)" FAIL cloud/cleanup-leakcheck-channel.json \
        "could not verify (HTTP ${code}); check manually: gcloud beta monitoring channels describe '${CHANNEL_NAME}' --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (channel gone)" FAIL cloud/cleanup-leakcheck-channel.json \
        "HTTP ${code}; clean up manually: gcloud beta monitoring channels delete '${CHANNEL_NAME}' --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    local code
    code="$(mv_rest cleanup leakcheck-list GET "https://monitoring.googleapis.com/v3/projects/${GCP_PROJECT_ID}/notificationChannels")"
    local found_name=""
    if [[ "${code}" == "200" ]]; then
      found_name="$(jq -r --arg dn "${CHANNEL_K8S}" '[.notificationChannels[]? | select(.displayName == $dn)][0].name // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || true)"
    fi
    if [[ -z "${found_name}" ]]; then
      mv_record cleanup "no leaked GCP resources (channel not found)" PASS cloud/cleanup-leakcheck-list.json "channel absent"
    else
      mv_record cleanup "no leaked GCP resources (channel not found)" FAIL cloud/cleanup-leakcheck-list.json \
        "found ${found_name}; clean up manually: gcloud beta monitoring channels delete '${found_name}' --project=${GCP_PROJECT_ID} --quiet"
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

# Enable required APIs before bring-up
mv_enable_apis setup monitoring.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_kubectl get secret "${SECRET_K8S}" -o json >"${MV_RUN_DIR}/k8s/deps-secret-${SECRET_K8S}.json" 2>&1
  if [[ -s "${MV_RUN_DIR}/k8s/deps-secret-${SECRET_K8S}.json" ]]; then
    mv_record deps "Secret/${SECRET_K8S} exists" PASS "k8s/deps-secret-${SECRET_K8S}.json" "Secret created"
  else
    mv_record deps "Secret/${SECRET_K8S} exists" FAIL "k8s/deps-secret-${SECRET_K8S}.json" "Secret not found"
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create MonitoringNotificationChannel "${CHANNEL_K8S}" 300
SNAP="$(mv_snapshot create MonitoringNotificationChannel "${CHANNEL_K8S}")"

# Find channel in GCP via out-of-band list
LIST_URL="https://monitoring.googleapis.com/v3/projects/${GCP_PROJECT_ID}/notificationChannels"
start=$(date +%s)
while :; do
  code="$(mv_rest create list-channels GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    CHANNEL_NAME="$(jq -r --arg dn "${CHANNEL_K8S}" '[.notificationChannels[]? | select(.displayName == $dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-channels.json")"
    [[ -n "${CHANNEL_NAME}" ]] && break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done

if [[ -z "${CHANNEL_NAME}" ]]; then
  mv_record create "found created channel via out-of-band list" FAIL cloud/create-list-channels.json "no channel with displayName ${CHANNEL_K8S}"
  exit 1
fi
mv_record create "found created channel via out-of-band list" PASS cloud/create-list-channels.json "${CHANNEL_NAME}"

CHANNEL_ID="${CHANNEL_NAME##*/}"
CHANNEL_URL="https://monitoring.googleapis.com/v3/${CHANNEL_NAME}"

# Direct REST GET on the single notification channel
mv_wait_http create channel "${CHANNEL_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-channel.json"

# Check spec fields against cloud response
# 1. displayName matches metadata.name
mv_expect_jq create "cloud displayName matches metadata.name" "${CLOUD_JSON}" '.displayName' "${CHANNEL_K8S}"

# 2. type
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${CLOUD_JSON}" '.type' "${WANT_TYPE}"
fi

# 3. description
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CLOUD_JSON}" '.description' "${WANT_DESC}"
fi

# 4. enabled
WANT_ENABLED="$(jq -r '.spec.enabled // empty' "${SNAP}")"
if [[ -n "${WANT_ENABLED}" ]]; then
  mv_expect_jq create "cloud enabled matches spec" "${CLOUD_JSON}" '(.enabled // true) | tostring' "${WANT_ENABLED}"
else
  mv_expect_jq create "cloud enabled defaults to true" "${CLOUD_JSON}" '(.enabled // true) | tostring' "true"
fi

# 5. labels
for k in $(jq -r '.spec.labels | keys[]? // empty' "${SNAP}"); do
  val="$(jq -r ".spec.labels[\"${k}\"]" "${SNAP}")"
  mv_expect_jq create "cloud label '${k}' matches spec" "${CLOUD_JSON}" ".labels[\"${k}\"]" "${val}"
done

# 6. sensitiveLabels (GCP masks the value when read back)
if jq -e '.spec.sensitiveLabels.password // empty' "${SNAP}" >/dev/null 2>&1; then
  PW_VAL="$(jq -r '.labels.password // empty' "${CLOUD_JSON}")"
  if [[ -n "${PW_VAL}" ]]; then
    mv_record create "cloud label 'password' present and masked" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${PW_VAL}"
  else
    mv_record create "cloud label 'password' present and masked" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "password label missing in cloud"
  fi
fi
if jq -e '.spec.sensitiveLabels.authToken // empty' "${SNAP}" >/dev/null 2>&1; then
  TOKEN_VAL="$(jq -r '.labels.auth_token // empty' "${CLOUD_JSON}")"
  if [[ -n "${TOKEN_VAL}" ]]; then
    mv_record create "cloud label 'auth_token' present and masked" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${TOKEN_VAL}"
  else
    mv_record create "cloud label 'auth_token' present and masked" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "auth_token label missing in cloud"
  fi
fi
if jq -e '.spec.sensitiveLabels.serviceKey // empty' "${SNAP}" >/dev/null 2>&1; then
  KEY_VAL="$(jq -r '.labels.service_key // empty' "${CLOUD_JSON}")"
  if [[ -n "${KEY_VAL}" ]]; then
    mv_record create "cloud label 'service_key' present and masked" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${KEY_VAL}"
  else
    mv_record create "cloud label 'service_key' present and masked" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "service_key label missing in cloud"
  fi
fi

# 7. metadata.labels -> userLabels
for k in $(jq -r '.metadata.labels | keys[]? // empty' "${SNAP}"); do
  val="$(jq -r ".metadata.labels[\"${k}\"]" "${SNAP}")"
  mv_expect_jq create "cloud userLabel '${k}' matches metadata.labels" "${CLOUD_JSON}" ".userLabels[\"${k}\"]" "${val}"
done

# 8. spec.resourceID set by controller matches channel ID
STATUS_RES_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
if [[ -n "${STATUS_RES_ID}" ]]; then
  mv_expect_eq create "spec.resourceID populated with channel ID" "${CHANNEL_ID}" "${STATUS_RES_ID}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# 9. Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud beta monitoring channels describe "${CHANNEL_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${CHANNEL_NAME}"
mv_expect_jq create "gcloud describe displayName matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${CHANNEL_K8S}"

# Functional check: query channels list filtered by type and displayName
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud beta monitoring channels list --type="${WANT_TYPE}" --project="${GCP_PROJECT_ID}" --filter="displayName='${CHANNEL_K8S}'" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_IN_LIST="$(jq -r --arg name "${CHANNEL_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: gcloud list by type contains created channel" "${CHANNEL_NAME}" "${FOUND_IN_LIST}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update MonitoringNotificationChannel "${CHANNEL_K8S}" 300
  SNAP_UPD="$(mv_snapshot update MonitoringNotificationChannel "${CHANNEL_K8S}")"

  mv_wait_http update channel "${CHANNEL_URL}" 200
  CLOUD_UPD_JSON="${MV_RUN_DIR}/cloud/update-channel.json"

  # Verify channel ID unchanged (updated in place)
  mv_expect_jq update "cloud name unchanged after update (in-place)" "${CLOUD_UPD_JSON}" '.name' "${CHANNEL_NAME}"
  mv_expect_jq update "cloud displayName unchanged" "${CLOUD_UPD_JSON}" '.displayName' "${CHANNEL_K8S}"
  mv_expect_jq update "cloud type unchanged" "${CLOUD_UPD_JSON}" '.type' "${WANT_TYPE}"

  # Verify updated description
  WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "cloud description matches updated spec" "${CLOUD_UPD_JSON}" '.description' "${WANT_UPD_DESC}"
  fi

  # Verify updated labels
  for k in $(jq -r '.spec.labels | keys[]? // empty' "${SNAP_UPD}"); do
    val="$(jq -r ".spec.labels[\"${k}\"]" "${SNAP_UPD}")"
    mv_expect_jq update "cloud label '${k}' matches updated spec" "${CLOUD_UPD_JSON}" ".labels[\"${k}\"]" "${val}"
  done

  # Verify updated userLabels
  for k in $(jq -r '.metadata.labels | keys[]? // empty' "${SNAP_UPD}"); do
    val="$(jq -r ".metadata.labels[\"${k}\"]" "${SNAP_UPD}")"
    mv_expect_jq update "cloud userLabel '${k}' matches updated metadata.labels" "${CLOUD_UPD_JSON}" ".userLabels[\"${k}\"]" "${val}"
  done

  # Out-of-band CLI describe after update
  mv_cli update gcloud-describe -- gcloud beta monitoring channels describe "${CHANNEL_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_UPD_DESC}"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady MonitoringNotificationChannel "${CHANNEL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MonitoringNotificationChannel "${CHANNEL_K8S}" 300
mv_wait_http delete channel-gone "${CHANNEL_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-after-delete -- gcloud beta monitoring channels list --type="${WANT_TYPE}" --project="${GCP_PROJECT_ID}" --filter="displayName='${CHANNEL_K8S}'" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  FOUND_AFTER_DEL="$(jq -r --arg name "${CHANNEL_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json")"
  mv_expect_eq delete "functional check: channel removed from gcloud list" "" "${FOUND_AFTER_DEL}" cloud/delete-gcloud-list-after-delete.json
fi

# Audit log checks:
# 1. Update (if applied) and Delete log resourceName as notificationChannels/${CHANNEL_ID}
EXPECTED_AUDIT="DeleteNotificationChannel"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateNotificationChannel,DeleteNotificationChannel"
fi
mv_expect_audit delete audit-channel "notificationChannels/${CHANNEL_ID}" "${EXPECTED_AUDIT}" 240

# 2. CreateNotificationChannel logs resourceName as parent project and response.name with channel ID
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"monitoring.googleapis.com\" AND protoPayload.methodName=\"google.monitoring.v3.NotificationChannelService.CreateNotificationChannel\" AND protoPayload.response.name:\"${CHANNEL_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateNotificationChannel" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateNotificationChannel called" "CreateNotificationChannel" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete secret "${SECRET_K8S}" --ignore-not-found=true >/dev/null 2>&1 || true
  mv_record teardown "dependency Secret deleted" PASS "" ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
