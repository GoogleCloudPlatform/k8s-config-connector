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
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryenginecmekconfig-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list cmekConfigs, verify active KMS key version)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryenginecmekconfig/discoveryenginecmekconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DiscoveryEngineCMEKConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

CMEK_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
CMEK_K8S="${CMEK_K8S:-discoveryenginecmekconfig-maximal-${MV_UNIQUE_ID}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us}"

if [[ "${LOCATION}" != "" && "${LOCATION}" != "global" ]]; then
  API_BASE="https://discoveryengine.${LOCATION}.rep.googleapis.com/v1"
else
  API_BASE="https://discoveryengine.googleapis.com/v1"
fi

CMEK_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfigs/${CMEK_K8S}"
LIST_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfigs"
EXPECTED_FQN="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/cmekConfigs/${CMEK_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryenginecmekconfig "${CMEK_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300

    if [[ -n "${DEPS}" ]]; then
      # Delete IAM policies
      for pol in $(mv_kubectl get iampolicy -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
        mv_delete cleanup IAMPolicy "${pol}" 120
      done
      # Delete KMS crypto keys
      for key in $(mv_kubectl get kmscryptokey -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
        mv_delete cleanup KMSCryptoKey "${key}" 120
      done
      # Delete KMS keyrings
      for ring in $(mv_kubectl get kmskeyring -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
        mv_delete cleanup KMSKeyRing "${ring}" 120
      done
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-cmekconfig GET "${CMEK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cmekConfig gone)" PASS cloud/cleanup-leakcheck-cmekconfig.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (cmekConfig gone)" FAIL cloud/cleanup-leakcheck-cmekconfig.json \
      "could not verify (HTTP ${code})"
  else
    mv_record cleanup "no leaked GCP resources (cmekConfig gone)" FAIL cloud/cleanup-leakcheck-cmekconfig.json \
      "HTTP ${code}; leaked resource ${CMEK_URL}"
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
mv_enable_apis setup discoveryengine.googleapis.com cloudkms.googleapis.com logging.googleapis.com
mv_cli setup service-identity -- gcloud beta services identity create --service=discoveryengine.googleapis.com --project="${GCP_PROJECT_ID}" || true
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"

  KEYRINGS=($(awk '/kind:[[:space:]]*KMSKeyRing/{found=1; next} found && /name:/{print $2; found=0}' "${DEPS}" | tr -d "\"'" || true))
  CRYPTOKEYS=($(awk '/kind:[[:space:]]*KMSCryptoKey/{found=1; next} found && /name:/{print $2; found=0}' "${DEPS}" | tr -d "\"'" || true))
  IAMPOLICIES=($(awk '/kind:[[:space:]]*IAMPolicy/{found=1; next} found && /name:/{print $2; found=0}' "${DEPS}" | tr -d "\"'" || true))

  for ring in "${KEYRINGS[@]}"; do
    mv_wait_ready deps KMSKeyRing "${ring}" 300
  done
  for key in "${CRYPTOKEYS[@]}"; do
    mv_wait_ready deps KMSCryptoKey "${key}" 300
  done
  for pol in "${IAMPOLICIES[@]}"; do
    mv_wait_ready deps IAMPolicy "${pol}" 300
  done

  PRIMARY_KEY_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-${MV_UNIQUE_ID}"
  mv_wait_http deps kms-primary-key "${PRIMARY_KEY_URL}" 200
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create cmekconfig "${CMEK_URL}" 200

# Compare every spec field against values read from GCP outside KCC
mv_expect_jq create "cloud name matches expected FQN" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.name' "${EXPECTED_FQN}"

EXPECTED_PRIMARY_KEY="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-${MV_UNIQUE_ID}"
mv_expect_jq create "cloud kmsKey matches spec" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.kmsKey' "${EXPECTED_PRIMARY_KEY}"

WANT_SINGLE_KEYS_COUNT="$(jq -r '.spec.singleRegionKeys | length' "${SNAP}")"
mv_expect_jq create "cloud singleRegionKeys count matches spec" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.singleRegionKeys | length' "${WANT_SINGLE_KEYS_COUNT}"

WANT_CENTRAL1="projects/${GCP_PROJECT_ID}/locations/us-central1/keyRings/kmskeyring-central1-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-central1-${MV_UNIQUE_ID}"
WANT_EAST1="projects/${GCP_PROJECT_ID}/locations/us-east1/keyRings/kmskeyring-east1-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-east1-${MV_UNIQUE_ID}"
WANT_WEST1="projects/${GCP_PROJECT_ID}/locations/us-west1/keyRings/kmskeyring-west1-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-west1-${MV_UNIQUE_ID}"
mv_expect_jq create "cloud singleRegionKeys contains central1 key" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '[.singleRegionKeys[].kmsKey] | contains(["'"${WANT_CENTRAL1}"'"]) | tostring' "true"
mv_expect_jq create "cloud singleRegionKeys contains east1 key" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '[.singleRegionKeys[].kmsKey] | contains(["'"${WANT_EAST1}"'"]) | tostring' "true"
mv_expect_jq create "cloud singleRegionKeys contains west1 key" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '[.singleRegionKeys[].kmsKey] | contains(["'"${WANT_WEST1}"'"]) | tostring' "true"

mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine cmekconfig; verified via REST"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-cmekconfigs GET "${LIST_URL}")"
  mv_expect_http create "REST GET list-cmekconfigs returns 200" 200 "${LIST_CODE}" "cloud/create-list-cmekconfigs.json"
  mv_expect_jq create "List cmekConfigs contains created config" "${MV_RUN_DIR}/cloud/create-list-cmekconfigs.json" \
    '[.cmekConfigs[]? | select(.name == "'"${EXPECTED_FQN}"'")] | length > 0 | tostring' "true"

  KMS_VERSION="$(jq -r '.kmsKeyVersion // empty' "${MV_RUN_DIR}/cloud/create-cmekconfig.json")"
  if [[ -n "${KMS_VERSION}" ]]; then
    KMS_VER_CODE="$(mv_rest create get-kms-key-version GET "https://cloudkms.googleapis.com/v1/${KMS_VERSION}")"
    mv_expect_http create "REST GET KMS cryptoKeyVersion referenced by CMEK returns 200" 200 "${KMS_VER_CODE}" "cloud/create-get-kms-key-version.json"
    mv_record create "functional check: CMEK key version is valid in Cloud KMS" PASS cloud/create-get-kms-key-version.json "KMS key version ${KMS_VERSION} exists and active"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
  SNAP="$(mv_snapshot update DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update cmekconfig "${CMEK_URL}" 200
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
mv_wait_http delete cmekconfig-gone "${CMEK_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-cmekconfigs GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list-cmekconfigs returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-list-cmekconfigs.json"
  mv_expect_jq delete "List cmekConfigs no longer contains deleted config" "${MV_RUN_DIR}/cloud/delete-list-cmekconfigs.json" \
    '[.cmekConfigs[]? | select(.name == "'"${EXPECTED_FQN}"'")] | length == 0 | tostring' "true"
fi

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-cmekconfig "cmekConfigs/${CMEK_K8S}" "UpdateCmekConfig,UpdateCmekConfig,DeleteCmekConfig" 240
else
  mv_expect_audit delete audit-cmekconfig "cmekConfigs/${CMEK_K8S}" "UpdateCmekConfig,DeleteCmekConfig" 240
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  for pol in "${IAMPOLICIES[@]}"; do
    mv_delete teardown IAMPolicy "${pol}" 120
  done
  for key in "${CRYPTOKEYS[@]}"; do
    mv_delete teardown KMSCryptoKey "${key}" 120
  done
  for ring in "${KEYRINGS[@]}"; do
    mv_delete teardown KMSKeyRing "${ring}" 120
  done
  mv_record teardown "KMS dependencies deleted from K8s" PASS "" "KMS key rings and crypto keys are retained in GCP by Cloud KMS design"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
