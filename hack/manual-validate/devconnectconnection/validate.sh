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

# Human-style validation of the DevConnectConnection controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/devconnectconnection/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: devconnectconnection-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/developerconnect/v1alpha1/devconnectconnection/devconnectconnection-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init DevConnectConnection
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
CONN_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
CONN_K8S="${CONN_K8S:-devconnectconnection-${MV_UNIQUE_ID}}"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"
CONN_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
CONN_ID="${CONN_ID:-${CONN_K8S}}"

CONN_URL="https://developerconnect.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONN_ID}"

# Helper to extract clean JSON from mv_cli output
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get devconnectconnection "${CONN_K8S}" >/dev/null 2>&1 && mv_delete cleanup DevConnectConnection "${CONN_K8S}" 300
  fi

  if [[ -n "${CONN_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-connection GET "${CONN_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (connection gone)" PASS cloud/cleanup-leakcheck-connection.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (connection gone)" FAIL cloud/cleanup-leakcheck-connection.json \
        "could not verify (HTTP ${code}); check manually: gcloud developer-connect connections describe ${CONN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (connection gone)" FAIL cloud/cleanup-leakcheck-connection.json \
        "HTTP ${code}; clean up manually: gcloud developer-connect connections delete ${CONN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (connection never created)" PASS "" "CONN_URL unset"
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
mv_enable_apis setup developerconnect.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create DevConnectConnection "${CONN_K8S}" 300
SNAP="$(mv_snapshot create DevConnectConnection "${CONN_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

mv_wait_http create connection-rest "${CONN_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-connection-rest.json"

# Compare every spec field to cloud response
WANT_APP="$(jq -r '.spec.githubConfig.githubApp // empty' "${SNAP}")"
if [[ -n "${WANT_APP}" ]]; then
  mv_expect_jq create "githubConfig.githubApp matches spec" "${CREATE_RESP}" '.githubConfig.githubApp' "${WANT_APP}"
fi

WANT_GIT_PROXY="$(jq -r 'if .spec.gitProxyConfig.enabled != null then (.spec.gitProxyConfig.enabled | tostring) else "" end' "${SNAP}")"
if [[ -n "${WANT_GIT_PROXY}" ]]; then
  mv_expect_jq create "gitProxyConfig.enabled matches spec" "${CREATE_RESP}" '(.gitProxyConfig.enabled // false | tostring)' "${WANT_GIT_PROXY}"
fi

WANT_DISABLED="$(jq -r 'if .spec.disabled != null then (.spec.disabled | tostring) else "" end' "${SNAP}")"
if [[ -n "${WANT_DISABLED}" ]]; then
  mv_expect_jq create "disabled matches spec" "${CREATE_RESP}" '(.disabled // false | tostring)' "${WANT_DISABLED}"
fi

WANT_LABEL="$(jq -r '.spec.labels["label-one"] // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL}" ]]; then
  mv_expect_jq create "labels matches spec" "${CREATE_RESP}" '.labels["label-one"]' "${WANT_LABEL}"
fi

WANT_ANNOTATION="$(jq -r '.spec.annotations["annotation-one"] // empty' "${SNAP}")"
if [[ -n "${WANT_ANNOTATION}" ]]; then
  mv_expect_jq create "annotations matches spec" "${CREATE_RESP}" '.annotations["annotation-one"]' "${WANT_ANNOTATION}"
fi

# Functional checks: gcloud describe and list
mv_cli create gcloud-describe -- gcloud developer-connect connections describe "${CONN_ID}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
DESC_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" 2>/dev/null || true)"
if [[ "${DESC_NAME}" == *"connections/${CONN_ID}"* ]]; then
  mv_record create "gcloud developer-connect connections describe succeeded" PASS cloud/create-gcloud-describe.json "${DESC_NAME}"
else
  mv_record create "gcloud developer-connect connections describe succeeded" FAIL cloud/create-gcloud-describe.txt "connection not described: ${DESC_NAME}"
fi

mv_cli create gcloud-list -- gcloud developer-connect connections list \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
LIST_CONNS="$(jq -r '[.[].name] | join(",")' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" 2>/dev/null || true)"
if [[ "${LIST_CONNS}" == *"connections/${CONN_ID}"* ]]; then
  mv_record create "gcloud developer-connect connections list contains connection" PASS cloud/create-gcloud-list.json "${CONN_ID}"
else
  mv_record create "gcloud developer-connect connections list contains connection" FAIL cloud/create-gcloud-list.txt "connection not in list"
fi

# Verify OAuth installation state initialized
mv_expect_jq create "installationState.stage is PENDING_USER_OAUTH" "${CREATE_RESP}" '.installationState.stage' "PENDING_USER_OAUTH"
ACTION_URI="$(jq -r '.installationState.actionUri // empty' "${CREATE_RESP}")"
if [[ "${ACTION_URI}" == *"${CONN_ID}"* ]]; then
  mv_record create "installationState.actionUri contains connection ID" PASS cloud/create-connection-rest.json "${ACTION_URI}"
else
  mv_record create "installationState.actionUri contains connection ID" FAIL cloud/create-connection-rest.json "unexpected actionUri: ${ACTION_URI}"
fi

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DevConnectConnection "${CONN_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DevConnectConnection "${CONN_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update connection-rest "${CONN_URL}" 200 60
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-connection-rest.json"

  UPD_GIT_PROXY="$(jq -r 'if .spec.gitProxyConfig.enabled != null then (.spec.gitProxyConfig.enabled | tostring) else "" end' "${SNAP_UPD}")"
  if [[ -n "${UPD_GIT_PROXY}" ]]; then
    mv_expect_jq update "gitProxyConfig.enabled updated" "${UPDATE_RESP}" '(.gitProxyConfig.enabled // false | tostring)' "${UPD_GIT_PROXY}"
  fi

  UPD_DISABLED="$(jq -r 'if .spec.disabled != null then (.spec.disabled | tostring) else "" end' "${SNAP_UPD}")"
  if [[ -n "${UPD_DISABLED}" ]]; then
    mv_expect_jq update "disabled updated" "${UPDATE_RESP}" '(.disabled // false | tostring)' "${UPD_DISABLED}"
  fi

  UPD_LABEL="$(jq -r '.spec.labels["label-one"] // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_LABEL}" ]]; then
    mv_expect_jq update "labels updated" "${UPDATE_RESP}" '.labels["label-one"]' "${UPD_LABEL}"
  fi

  UPD_ANNOTATION="$(jq -r '.spec.annotations["annotation-one"] // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_ANNOTATION}" ]]; then
    mv_expect_jq update "annotations updated" "${UPDATE_RESP}" '.annotations["annotation-one"]' "${UPD_ANNOTATION}"
  fi

  if [[ -n "${WANT_APP}" ]]; then
    mv_expect_jq update "githubConfig.githubApp unchanged" "${UPDATE_RESP}" '.githubConfig.githubApp' "${WANT_APP}"
  fi

  # Check in-place update (createTime unchanged)
  CREATE_T="$(jq -r '.createTime // empty' "${CREATE_RESP}")"
  UPDATE_T="$(jq -r '.createTime // empty' "${UPDATE_RESP}")"
  mv_expect_eq update "createTime unchanged on update (updated in place)" "${CREATE_T}" "${UPDATE_T}" cloud/update-connection-rest.json

  mv_cli update gcloud-describe -- gcloud developer-connect connections describe "${CONN_ID}" \
    --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  UPD_DESC_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" 2>/dev/null || true)"
  if [[ "${UPD_DESC_NAME}" == *"connections/${CONN_ID}"* ]]; then
    mv_record update "gcloud developer-connect connections describe succeeded after update" PASS cloud/update-gcloud-describe.json "${UPD_DESC_NAME}"
  else
    mv_record update "gcloud developer-connect connections describe succeeded after update" FAIL cloud/update-gcloud-describe.txt "connection not described: ${UPD_DESC_NAME}"
  fi
else
  mv_record update "update" INFO "" "no update.yaml provided"
fi

# --- Phase: steady state ---
sleep 20
SNAP_STEADY="$(mv_snapshot steady DevConnectConnection "${CONN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete ---
mv_delete delete DevConnectConnection "${CONN_K8S}" 300
mv_wait_http delete conn-gone "${CONN_URL}" 404 120

mv_cli delete gcloud-list -- gcloud developer-connect connections list \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
DEL_CONNS="$(jq -r '[.[].name] | join(",")' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" 2>/dev/null || true)"
if [[ "${DEL_CONNS}" == *"connections/${CONN_ID}"* ]]; then
  mv_record delete "gcloud developer-connect connections list no longer contains connection" FAIL cloud/delete-gcloud-list.json "connection still present in list"
else
  mv_record delete "gcloud developer-connect connections list no longer contains connection" PASS cloud/delete-gcloud-list.json ""
fi

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-conn "connections/${CONN_ID}" "CreateConnection,UpdateConnection,DeleteConnection"
else
  mv_expect_audit delete audit-conn "connections/${CONN_ID}" "CreateConnection,DeleteConnection"
fi

# --- Phase: teardown ---
if [[ -n "${DEPS}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
