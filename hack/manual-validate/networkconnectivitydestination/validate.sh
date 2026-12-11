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

# Human-style validation of the NetworkConnectivityDestination controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkconnectivitydestination/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/destination)
#   FUNCTIONAL=0     skip functional checks (listing destinations, verifying parent destinationsCount)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivitydestination/networkconnectivitydestination-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/destination"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkConnectivityDestination
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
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
DEST_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DEST_ID="${RESOURCE_ID:-${DEST_K8S}}"

CONFIG_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*mcdt-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
CONFIG_RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" 2>/dev/null | awk '{print $2}' || true)"
CONFIG_ID="${CONFIG_RESOURCE_ID:-${CONFIG_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${DEPS}" 2>/dev/null | awk '{print $2}' || true)"
LOCATION="${LOCATION:-europe-west1}"

CONFIG_BASE="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/multicloudDataTransferConfigs"
CONFIG_URL="${CONFIG_BASE}/${CONFIG_ID}"
DEST_BASE="${CONFIG_URL}/destinations"
DEST_URL="${DEST_BASE}/${DEST_ID}"
EXPECTED_CONFIG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/multicloudDataTransferConfigs/${CONFIG_ID}"
EXPECTED_DEST_NAME="${EXPECTED_CONFIG_NAME}/destinations/${DEST_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get networkconnectivitydestination "${DEST_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkConnectivityDestination "${DEST_K8S}" 300
    if [[ -n "${CONFIG_K8S}" ]]; then
      mv_kubectl get networkconnectivitymulticlouddatatransferconfig "${CONFIG_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-dest GET "${DEST_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (destination gone)" PASS cloud/cleanup-leakcheck-dest.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (destination gone)" FAIL cloud/cleanup-leakcheck-dest.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-connectivity multicloud-data-transfer-configs destinations describe ${DEST_ID} --multicloud-data-transfer-config=${CONFIG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (destination gone)" FAIL cloud/cleanup-leakcheck-dest.json \
      "HTTP ${code}; clean up manually: gcloud network-connectivity multicloud-data-transfer-configs destinations delete ${DEST_ID} --multicloud-data-transfer-config=${CONFIG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${CONFIG_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (multicloudDataTransferConfig gone)" PASS cloud/cleanup-leakcheck-config.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (multicloudDataTransferConfig gone)" FAIL cloud/cleanup-leakcheck-config.json \
        "could not verify (HTTP ${code}); check manually: gcloud network-connectivity multicloud-data-transfer-configs describe ${CONFIG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (multicloudDataTransferConfig gone)" FAIL cloud/cleanup-leakcheck-config.json \
        "HTTP ${code}; clean up manually: gcloud network-connectivity multicloud-data-transfer-configs delete ${CONFIG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup networkconnectivity.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
  mv_wait_http deps config "${CONFIG_URL}" 200
  mv_cli deps gcloud-describe-config -- gcloud network-connectivity multicloud-data-transfer-configs describe "${CONFIG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkConnectivityDestination "${DEST_K8S}" 300
SNAP="$(mv_snapshot create NetworkConnectivityDestination "${DEST_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_IP_PREFIX="$(jq -r '.spec.ipPrefix' "${SNAP}")"
WANT_ENDPOINTS="$(jq -c '[.spec.endpoints[] | {asn: .asn, csp: .csp}]' "${SNAP}")"

mv_wait_http create dest "${DEST_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-dest.json" '.name' "${EXPECTED_DEST_NAME}"
mv_expect_jq create "cloud ipPrefix matches spec" "${MV_RUN_DIR}/cloud/create-dest.json" '.ipPrefix' "${WANT_IP_PREFIX}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-dest.json" '.description' "${WANT_DESCRIPTION}"
fi

GOT_ENDPOINTS="$(jq -c '[.endpoints[]? | {asn: (.asn | tonumber), csp: .csp}]' "${MV_RUN_DIR}/cloud/create-dest.json")"
mv_expect_eq create "cloud endpoints match spec" "${WANT_ENDPOINTS}" "${GOT_ENDPOINTS}" cloud/create-dest.json

# Describe via gcloud CLI
mv_cli create gcloud-describe-dest -- gcloud network-connectivity multicloud-data-transfer-configs destinations describe "${DEST_ID}" --multicloud-data-transfer-config="${CONFIG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-dest.txt" "${MV_RUN_DIR}/cloud/create-gcloud-dest.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-dest.json" '.name' "${EXPECTED_DEST_NAME}"
mv_expect_jq create "gcloud describe ipPrefix matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-dest.json" '.ipPrefix' "${WANT_IP_PREFIX}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list destinations contains created destination
  mv_cli create gcloud-list-destinations -- gcloud network-connectivity multicloud-data-transfer-configs destinations list --multicloud-data-transfer-config="${CONFIG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-destinations.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_DEST="$(jq -r --arg name "${EXPECTED_DEST_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list destinations contains created destination" "${EXPECTED_DEST_NAME}" "${FOUND_DEST}" cloud/create-gcloud-list.json

  # Functional check 2: parent MulticloudDataTransferConfig destinationsCount is 1
  mv_wait_http create parent-config "${CONFIG_URL}" 200
  DEST_COUNT="$(jq -r '.destinationsCount // 0' "${MV_RUN_DIR}/cloud/create-parent-config.json")"
  mv_expect_eq create "parent config destinationsCount is 1" "1" "${DEST_COUNT}" cloud/create-parent-config.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkConnectivityDestination "${DEST_K8S}" 300
  SNAP="$(mv_snapshot update NetworkConnectivityDestination "${DEST_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_ENDPOINTS="$(jq -c '[.spec.endpoints[] | {asn: .asn, csp: .csp}]' "${SNAP}")"

  mv_wait_http update dest "${DEST_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-dest.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  GOT_UPDATED_ENDPOINTS="$(jq -c '[.endpoints[]? | {asn: (.asn | tonumber), csp: .csp}]' "${MV_RUN_DIR}/cloud/update-dest.json")"
  mv_expect_eq update "cloud endpoints updated to new spec" "${WANT_UPDATED_ENDPOINTS}" "${GOT_UPDATED_ENDPOINTS}" cloud/update-dest.json
  mv_expect_jq update "cloud ipPrefix unchanged" "${MV_RUN_DIR}/cloud/update-dest.json" '.ipPrefix' "${WANT_IP_PREFIX}"
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-dest.json" '.name' "${EXPECTED_DEST_NAME}"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkConnectivityDestination "${DEST_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkConnectivityDestination "${DEST_K8S}" 300
mv_wait_http delete dest-gone "${DEST_URL}" 404
mv_expect_audit delete audit-dest "destinations/${DEST_ID}" "CreateDestination,UpdateDestination,DeleteDestination"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list destinations no longer contains destination
  mv_cli delete gcloud-list-destinations -- gcloud network-connectivity multicloud-data-transfer-configs destinations list --multicloud-data-transfer-config="${CONFIG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-destinations.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_DEST="$(jq -r --arg name "${EXPECTED_DEST_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "destination removed from gcloud list" "" "${FOUND_DEST}" cloud/delete-gcloud-list.json

  # Functional check 2: parent MulticloudDataTransferConfig destinationsCount returns to 0
  mv_wait_http delete parent-config "${CONFIG_URL}" 200
  DEST_COUNT="$(jq -r '.destinationsCount // 0' "${MV_RUN_DIR}/cloud/delete-parent-config.json")"
  mv_expect_eq delete "parent config destinationsCount back to 0" "0" "${DEST_COUNT}" cloud/delete-parent-config.json
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${CONFIG_K8S}" ]]; then
  mv_delete teardown NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
  mv_wait_http teardown config-gone "${CONFIG_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
