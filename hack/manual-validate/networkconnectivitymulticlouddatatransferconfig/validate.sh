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

# Human-style validation of the NetworkConnectivityMulticloudDataTransferConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkconnectivitymulticlouddatatransferconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivitymulticlouddatatransferconfig/networkconnectivitymulticlouddatatransferconfig-maximal)
#   FUNCTIONAL=0     skip functional checks (listing configs, checking empty destinations list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivitymulticlouddatatransferconfig/networkconnectivitymulticlouddatatransferconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkConnectivityMulticloudDataTransferConfig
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
CONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CONFIG_ID="${RESOURCE_ID:-${CONFIG_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-europe-west1}"

CONFIG_BASE="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/multicloudDataTransferConfigs"
CONFIG_URL="${CONFIG_BASE}/${CONFIG_ID}"
EXPECTED_CONFIG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/multicloudDataTransferConfigs/${CONFIG_ID}"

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
    mv_kubectl get networkconnectivitymulticlouddatatransferconfig "${CONFIG_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      :
    fi
  fi

  local code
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
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABELS="$(jq -r '.spec.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"

mv_wait_http create config "${CONFIG_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-config.json" '.name' "${EXPECTED_CONFIG_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_LABELS}" ]]; then
  GOT_LABELS="$(jq -r '.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${MV_RUN_DIR}/cloud/create-config.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-config.json
fi

# Describe via gcloud CLI
mv_cli create gcloud-describe-config -- gcloud network-connectivity multicloud-data-transfer-configs describe "${CONFIG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-config.txt" "${MV_RUN_DIR}/cloud/create-gcloud-config.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-config.json" '.name' "${EXPECTED_CONFIG_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-config.json" '.description' "${WANT_DESCRIPTION}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list configs contains created config
  mv_cli create gcloud-list-configs -- gcloud network-connectivity multicloud-data-transfer-configs list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-configs.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_CONFIG="$(jq -r --arg name "${EXPECTED_CONFIG_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list configs contains created config" "${EXPECTED_CONFIG_NAME}" "${FOUND_CONFIG}" cloud/create-gcloud-list.json

  # Functional check 2: destinations list under this config has 0 destinations initially
  mv_cli create gcloud-list-destinations -- gcloud network-connectivity multicloud-data-transfer-configs destinations list --multicloud-data-transfer-config="${CONFIG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-destinations.txt" "${MV_RUN_DIR}/cloud/create-gcloud-destinations.json"
  mv_expect_jq create "no destinations initially configured" "${MV_RUN_DIR}/cloud/create-gcloud-destinations.json" 'length' "0"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
  SNAP="$(mv_snapshot update NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -r '.spec.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"

  mv_wait_http update config "${CONFIG_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-config.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_LABELS}" ]]; then
    GOT_UPDATED_LABELS="$(jq -r '.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${MV_RUN_DIR}/cloud/update-config.json")"
    mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-config.json
  fi
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-config.json" '.name' "${EXPECTED_CONFIG_NAME}"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkConnectivityMulticloudDataTransferConfig "${CONFIG_K8S}" 300
mv_wait_http delete config-gone "${CONFIG_URL}" 404
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateMulticloudDataTransferConfig,UpdateMulticloudDataTransferConfig,DeleteMulticloudDataTransferConfig"
else
  EXPECTED_AUDIT="CreateMulticloudDataTransferConfig,DeleteMulticloudDataTransferConfig"
fi
mv_expect_audit delete audit-config "multicloudDataTransferConfigs/${CONFIG_ID}" "${EXPECTED_AUDIT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-configs-deleted -- gcloud network-connectivity multicloud-data-transfer-configs list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-configs-deleted.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_DELETED="$(jq -r --arg name "${EXPECTED_CONFIG_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "gcloud list configs no longer contains deleted config" "" "${FOUND_DELETED}" cloud/delete-gcloud-list.json
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
