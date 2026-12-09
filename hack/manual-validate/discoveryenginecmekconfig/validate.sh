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

# Human-style validation of the DiscoveryEngineCMEKConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryenginecmekconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml
#                    (default: the discoveryenginecmekconfig-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryenginecmekconfig/discoveryenginecmekconfig-maximal}"

if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init DiscoveryEngineCMEKConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Periodic heartbeat to keep CLI tools from timing out during long GCP operations
(
  while true; do
    sleep 45
    echo "[heartbeat $(date -u +%Y-%m-%dT%H:%M:%SZ)] waiting for operation to complete..."
  done
) &
HEARTBEAT_PID=$!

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

# Names derived from the fixture so out-of-band checks never ask KCC.
CMEK_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CMEK_K8S="${CMEK_K8S:-discoveryenginecmekconfig-maximal-${MV_UNIQUE_ID}}"
CMEK_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CMEK_ID="${CMEK_ID:-${CMEK_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us}"

if [[ "${LOCATION}" != "" && "${LOCATION}" != "global" ]]; then
  API_BASE="https://discoveryengine.${LOCATION}.rep.googleapis.com/v1"
else
  API_BASE="https://discoveryengine.googleapis.com/v1"
fi

CMEK_CONFIG_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfigs/${CMEK_ID}"
LIST_CMEK_CONFIGS_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfigs"

KEYRING_US="kmskeyring-${MV_UNIQUE_ID}"
KEY_US="kmscryptokey-${MV_UNIQUE_ID}"
IAM_US="iampolicy-${MV_UNIQUE_ID}"

KEYRING_CENTRAL1="kmskeyring-central1-${MV_UNIQUE_ID}"
KEY_CENTRAL1="kmscryptokey-central1-${MV_UNIQUE_ID}"
IAM_CENTRAL1="iampolicy-central1-${MV_UNIQUE_ID}"

KEYRING_EAST1="kmskeyring-east1-${MV_UNIQUE_ID}"
KEY_EAST1="kmscryptokey-east1-${MV_UNIQUE_ID}"
IAM_EAST1="iampolicy-east1-${MV_UNIQUE_ID}"

KEYRING_WEST1="kmskeyring-west1-${MV_UNIQUE_ID}"
KEY_WEST1="kmscryptokey-west1-${MV_UNIQUE_ID}"
IAM_WEST1="iampolicy-west1-${MV_UNIQUE_ID}"

KMS_US_KEY_NAME="projects/${GCP_PROJECT_ID}/locations/us/keyRings/${KEYRING_US}/cryptoKeys/${KEY_US}"
KMS_CENTRAL1_KEY_NAME="projects/${GCP_PROJECT_ID}/locations/us-central1/keyRings/${KEYRING_CENTRAL1}/cryptoKeys/${KEY_CENTRAL1}"
KMS_EAST1_KEY_NAME="projects/${GCP_PROJECT_ID}/locations/us-east1/keyRings/${KEYRING_EAST1}/cryptoKeys/${KEY_EAST1}"
KMS_WEST1_KEY_NAME="projects/${GCP_PROJECT_ID}/locations/us-west1/keyRings/${KEYRING_WEST1}/cryptoKeys/${KEY_WEST1}"

HAS_REGIONAL_DEPS="0"
if [[ -n "${DEPS:-}" ]] && grep -q "kmskeyring-central1-" "${DEPS}" 2>/dev/null; then
  HAS_REGIONAL_DEPS="1"
fi

cleanup() {
  local rc=$?
  set +e
  kill "${HEARTBEAT_PID:-0}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryenginecmekconfig "${CMEK_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
    if [[ "${HAS_REGIONAL_DEPS}" == "1" ]]; then
      for iam in "${IAM_WEST1}" "${IAM_EAST1}" "${IAM_CENTRAL1}"; do
        mv_kubectl get iampolicy "${iam}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicy "${iam}" 300
      done
      for key in "${KEY_WEST1}" "${KEY_EAST1}" "${KEY_CENTRAL1}"; do
        mv_kubectl get kmscryptokey "${key}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${key}" 300
      done
      for ring in "${KEYRING_WEST1}" "${KEYRING_EAST1}" "${KEYRING_CENTRAL1}"; do
        mv_kubectl get kmskeyring "${ring}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${ring}" 300
      done
    fi
    mv_kubectl get iampolicy "${IAM_US}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicy "${IAM_US}" 300
    mv_kubectl get kmscryptokey "${KEY_US}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY_US}" 300
    mv_kubectl get kmskeyring "${KEYRING_US}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_US}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-cmekconfig GET "${CMEK_CONFIG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cmekConfig gone)" PASS cloud/cleanup-leakcheck-cmekconfig.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (cmekConfig gone)" FAIL cloud/cleanup-leakcheck-cmekconfig.json \
      "could not verify (HTTP ${code}); check manually via GET ${CMEK_CONFIG_URL}"
  else
    mv_record cleanup "no leaked GCP resources (cmekConfig gone)" FAIL cloud/cleanup-leakcheck-cmekconfig.json \
      "HTTP ${code}; resource still exists; delete via REST DELETE ${CMEK_CONFIG_URL}"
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
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup discoveryengine.googleapis.com cloudkms.googleapis.com logging.googleapis.com

# Ensure Discovery Engine service identity exists for KMS IAM bindings
gcloud beta services identity create --service=discoveryengine.googleapis.com --project="${GCP_PROJECT_ID}" >/dev/null 2>&1 || true

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps KMSKeyRing "${KEYRING_US}" 300
  mv_wait_ready deps KMSCryptoKey "${KEY_US}" 300
  mv_wait_ready deps IAMPolicy "${IAM_US}" 300
  if [[ "${HAS_REGIONAL_DEPS}" == "1" ]]; then
    for ring in "${KEYRING_CENTRAL1}" "${KEYRING_EAST1}" "${KEYRING_WEST1}"; do
      mv_wait_ready deps KMSKeyRing "${ring}" 300
    done
    for key in "${KEY_CENTRAL1}" "${KEY_EAST1}" "${KEY_WEST1}"; do
      mv_wait_ready deps KMSCryptoKey "${key}" 300
    done
    for iam in "${IAM_CENTRAL1}" "${IAM_EAST1}" "${IAM_WEST1}"; do
      mv_wait_ready deps IAMPolicy "${iam}" 300
    done
  fi

  KEY_US_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/us/keyRings/${KEYRING_US}/cryptoKeys/${KEY_US}"
  mv_wait_http deps key-us "${KEY_US_URL}" 200
  if [[ "${HAS_REGIONAL_DEPS}" == "1" ]]; then
    KEY_CENTRAL1_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/us-central1/keyRings/${KEYRING_CENTRAL1}/cryptoKeys/${KEY_CENTRAL1}"
    KEY_EAST1_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/us-east1/keyRings/${KEYRING_EAST1}/cryptoKeys/${KEY_EAST1}"
    KEY_WEST1_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/us-west1/keyRings/${KEYRING_WEST1}/cryptoKeys/${KEY_WEST1}"
    mv_wait_http deps key-central1 "${KEY_CENTRAL1_URL}" 200
    mv_wait_http deps key-east1 "${KEY_EAST1_URL}" 200
    mv_wait_http deps key-west1 "${KEY_WEST1_URL}" 200
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineCMEKConfig "${CMEK_K8S}" 180
SNAP="$(mv_snapshot create DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create cmekconfig "${CMEK_CONFIG_URL}" 200

# Compare spec fields against cloud response
WANT_KMS_KEY="${KMS_US_KEY_NAME}"
mv_expect_jq create "cloud kmsKey matches spec" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.kmsKey' "${WANT_KMS_KEY}"

HAS_SINGLE_REGION_KEYS="$(jq -r '(.spec.singleRegionKeys // []) | length' "${SNAP}")"
if [[ "${HAS_SINGLE_REGION_KEYS}" -gt 0 ]]; then
  WANT_SINGLE_REGION_KEYS="${KMS_CENTRAL1_KEY_NAME},${KMS_EAST1_KEY_NAME},${KMS_WEST1_KEY_NAME}"
  GOT_SINGLE_REGION_KEYS="$(jq -r '[.singleRegionKeys[]?.kmsKey] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-cmekconfig.json")"
  mv_expect_eq create "cloud singleRegionKeys match spec" "${WANT_SINGLE_REGION_KEYS}" "${GOT_SINGLE_REGION_KEYS}" cloud/create-cmekconfig.json
fi

EXPECTED_NAME_SUFFIX="/locations/${LOCATION}/cmekConfigs/${CMEK_ID}"
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-cmekconfig.json")"
if [[ "${GOT_NAME}" == *"${EXPECTED_NAME_SUFFIX}" ]]; then
  mv_record create "cloud resource name ends with ${EXPECTED_NAME_SUFFIX}" PASS cloud/create-cmekconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name ends with ${EXPECTED_NAME_SUFFIX}" FAIL cloud/create-cmekconfig.json "want *${EXPECTED_NAME_SUFFIX}, got ${GOT_NAME}"
fi

# Note on gcloud CLI support:
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine cmekConfigs; verified via REST"

# Functional check: ListCmekConfigs returns created cmekConfig
LIST_CODE="$(mv_rest create list-cmek-configs GET "${LIST_CMEK_CONFIGS_URL}")"
mv_expect_http create "REST GET list-cmek-configs returns 200" 200 "${LIST_CODE}" "cloud/create-list-cmek-configs.json"
FOUND_IN_LIST="$(jq -r --arg id "${CMEK_ID}" '[.cmekConfigs[]? | select(.name | endswith("/cmekConfigs/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-cmek-configs.json")"
mv_expect_eq create "ListCmekConfigs contains created cmekConfig" "${GOT_NAME}" "${FOUND_IN_LIST}" cloud/create-list-cmek-configs.json

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DiscoveryEngineCMEKConfig "${CMEK_K8S}" 180
  SNAP_UPD="$(mv_snapshot update DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"
  mv_wait_http update cmekconfig "${CMEK_CONFIG_URL}" 200
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
mv_wait_http delete cmekconfig-gone "${CMEK_CONFIG_URL}" 404

# Functional check: ListCmekConfigs confirms cmekConfig is gone
LIST_DEL_CODE="$(mv_rest delete list-cmek-configs-after-delete GET "${LIST_CMEK_CONFIGS_URL}")"
mv_expect_http delete "REST GET list-cmek-configs after delete returns 200" 200 "${LIST_DEL_CODE}" "cloud/delete-list-cmek-configs-after-delete.json"
FOUND_DEL="$(jq -r --arg id "${CMEK_ID}" '[.cmekConfigs[]? | select(.name | endswith("/cmekConfigs/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-cmek-configs-after-delete.json")"
mv_expect_eq delete "ListCmekConfigs confirms cmekConfig is gone" "" "${FOUND_DEL}" "cloud/delete-list-cmek-configs-after-delete.json"

# Cloud Audit Logs check:
EXPECTED_AUDIT="UpdateCmekConfig,DeleteCmekConfig"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateCmekConfig,UpdateCmekConfig,DeleteCmekConfig"
fi
mv_expect_audit delete audit-cmekconfig "cmekConfigs/${CMEK_ID}" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ "${HAS_REGIONAL_DEPS}" == "1" ]]; then
  for iam in "${IAM_WEST1}" "${IAM_EAST1}" "${IAM_CENTRAL1}"; do
    mv_delete teardown IAMPolicy "${iam}" 300
  done
  for key in "${KEY_WEST1}" "${KEY_EAST1}" "${KEY_CENTRAL1}"; do
    mv_delete teardown KMSCryptoKey "${key}" 300
  done
  for ring in "${KEYRING_WEST1}" "${KEYRING_EAST1}" "${KEYRING_CENTRAL1}"; do
    mv_delete teardown KMSKeyRing "${ring}" 300
  done
fi
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown IAMPolicy "${IAM_US}" 300
  mv_delete teardown KMSCryptoKey "${KEY_US}" 300
  mv_delete teardown KMSKeyRing "${KEYRING_US}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
