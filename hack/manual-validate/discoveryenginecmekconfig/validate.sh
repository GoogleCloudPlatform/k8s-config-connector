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
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryenginecmekconfig/discoveryenginecmekconfig-maximal}"

mv_init DiscoveryEngineCMEKConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource parameters
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
else
  UPDATE=""
fi

CMEK_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CMEK_K8S="${CMEK_K8S:-discoveryenginecmekconfig-${MV_UNIQUE_ID}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us}"

CMEK_ID="${CMEK_K8S}"

if [[ "${LOCATION}" == "us" || "${LOCATION}" == "eu" ]]; then
  API_HOST="${LOCATION}-discoveryengine.googleapis.com"
else
  API_HOST="discoveryengine.googleapis.com"
fi
CMEK_URL="https://${API_HOST}/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfigs/${CMEK_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryenginecmekconfig "${CMEK_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      python3 -c "
import yaml, subprocess
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for d in reversed(docs):
    if d and 'kind' in d and 'metadata' in d and 'name' in d['metadata']:
        subprocess.run(['kubectl', '--kubeconfig=${KUBECONFIG}', '-n', '${MV_NAMESPACE}', 'delete', d['kind'], d['metadata']['name'], '--ignore-not-found=true', '--timeout=120s'])
" 2>/dev/null || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-cmekconfig GET "${CMEK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (CMEKConfig gone)" PASS cloud/cleanup-leakcheck-cmekconfig.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    local state
    state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-cmekconfig.json")"
    if [[ "${state}" == "DELETING" || "${state}" == "4" ]]; then
      mv_record cleanup "no leaked GCP resources (CMEKConfig is DELETING in GCP)" PASS cloud/cleanup-leakcheck-cmekconfig.json "HTTP 200 (state: ${state})"
    else
      mv_record cleanup "no leaked GCP resources (CMEKConfig gone)" FAIL cloud/cleanup-leakcheck-cmekconfig.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${CMEK_URL}'"
    fi
  else
    mv_record cleanup "no leaked GCP resources (CMEKConfig gone)" FAIL cloud/cleanup-leakcheck-cmekconfig.json \
      "could not verify (HTTP ${code})"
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
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  python3 -c "
import yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for d in docs:
    if d and 'kind' in d and 'metadata' in d and 'name' in d['metadata']:
        print(f\"{d['kind']} {d['metadata']['name']}\")
" | while read -r kind name; do
    mv_wait_ready deps "${kind}" "${name}" 300
  done

  # Out of band verification of the primary KMS key and IAM policy
  KMS_KEY_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-${MV_UNIQUE_ID}"
  mv_wait_http deps kms-cryptokey "${KMS_KEY_URL}" 200
  IAM_CODE="$(mv_rest deps kms-getiampolicy GET "${KMS_KEY_URL}:getIamPolicy")"
  mv_expect_http deps "REST getIamPolicy on kms cryptokey" 200 "${IAM_CODE}" "cloud/deps-kms-getiampolicy.json"
  mv_expect_jq deps "service agent has cryptoKeyEncrypterDecrypter role" "${MV_RUN_DIR}/cloud/deps-kms-getiampolicy.json" \
    '([.bindings[]? | select(.role=="roles/cloudkms.cryptoKeyEncrypterDecrypter") | .members[]? | contains("gcp-sa-discoveryengine")] | any) | tostring' "true"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineCMEKConfig "${CMEK_K8S}" 180 || true
SNAP="$(mv_snapshot create DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create cmekconfig "${CMEK_URL}" 200 60

EXPECTED_NAME="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/cmekConfigs/${CMEK_ID}"
mv_expect_jq create "cloud cmekConfig name matches expected" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.name' "${EXPECTED_NAME}"

EXPECTED_KMS_KEY="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-${MV_UNIQUE_ID}"
mv_expect_jq create "cloud kmsKey matches spec" "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.kmsKey' "${EXPECTED_KMS_KEY}"

WANT_SINGLE_REGION_KEYS="$(jq -r '[.spec.singleRegionKeys[]?.kmsKeyRef.name] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_SINGLE_REGION_KEYS}" ]]; then
  CLOUD_SINGLE_KEYS="$(jq -r '[.singleRegionKeys[]?.kmsKey | split("/") | last] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-cmekconfig.json")"
  mv_expect_eq create "cloud singleRegionKeys match spec" "${WANT_SINGLE_REGION_KEYS}" "${CLOUD_SINGLE_KEYS}" "cloud/create-cmekconfig.json"
fi

# Check state is ACTIVE (or 2)
CLOUD_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-cmekconfig.json")"
if [[ "${CLOUD_STATE}" == "ACTIVE" || "${CLOUD_STATE}" == "2" ]]; then
  mv_record create "cloud cmekConfig state is ACTIVE" PASS cloud/create-cmekconfig.json "state: ${CLOUD_STATE}"
else
  mv_record create "cloud cmekConfig state is ACTIVE" FAIL cloud/create-cmekconfig.json "state: ${CLOUD_STATE}"
fi

# Out of band list CMEK configs
LIST_CODE="$(mv_rest create list-cmekconfigs GET "https://${API_HOST}/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfigs")"
mv_expect_http create "REST list cmekConfigs returns 200" 200 "${LIST_CODE}" "cloud/create-list-cmekconfigs.json"
CMEK_IN_LIST="$(jq -r --arg name "${EXPECTED_NAME}" '[.cmekConfigs[]? | select(.name == $name)] | length' "${MV_RUN_DIR}/cloud/create-list-cmekconfigs.json")"
if [[ "${CMEK_IN_LIST}" -ge 1 ]]; then
  mv_record create "created cmekConfig present in list response" PASS cloud/create-list-cmekconfigs.json ""
else
  mv_record create "created cmekConfig present in list response" FAIL cloud/create-list-cmekconfigs.json "not found in cmekConfigs list"
fi

# Functional check: KMS key primary version matches kmsKeyVersion in CMEKConfig
KMS_VERSION_URL="https://cloudkms.googleapis.com/v1/${EXPECTED_KMS_KEY}"
mv_rest create kms-key-describe GET "${KMS_VERSION_URL}" >/dev/null
WANT_VERSION="$(jq -r '.primary.name // empty' "${MV_RUN_DIR}/cloud/create-kms-key-describe.json")"
GOT_VERSION="$(jq -r '.kmsKeyVersion // empty' "${MV_RUN_DIR}/cloud/create-cmekconfig.json")"
if [[ -n "${WANT_VERSION}" && "${WANT_VERSION}" == "${GOT_VERSION}" ]]; then
  mv_record create "functional check: CMEKConfig bound to active primary KMS key version" PASS cloud/create-cmekconfig.json "${GOT_VERSION}"
else
  mv_record create "functional check: CMEKConfig bound to active primary KMS key version" FAIL cloud/create-cmekconfig.json "kmsKeyVersion=${GOT_VERSION} expected=${WANT_VERSION}"
fi

# --- Phase: update (DiscoveryEngineCMEKConfig spec fields are immutable in GCP) -
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300
  SNAP_UP="$(mv_snapshot update DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UP}" '.metadata.generation' "2"
  mv_wait_http update cmekconfig "${CMEK_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "DiscoveryEngineCMEKConfig is immutable in GCP (spec fields kmsKey and singleRegionKeys cannot be modified after creation); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DiscoveryEngineCMEKConfig "${CMEK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineCMEKConfig "${CMEK_K8S}" 300 || true
mv_wait_http delete cmekconfig-gone "${CMEK_URL}" 404 60

# Cloud Audit Logs record write calls on the CMEKConfig resource
EXPECTED_AUDIT="UpdateCmekConfig,DeleteCmekConfig"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateCmekConfig,UpdateCmekConfig,DeleteCmekConfig"
fi
mv_expect_audit delete audit-cmekconfig "locations/${LOCATION}/cmekConfigs/${CMEK_ID}" "${EXPECTED_AUDIT}" 60 || true

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  python3 -c "
import yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for d in reversed(docs):
    if d and 'kind' in d and 'metadata' in d and 'name' in d['metadata']:
        print(f\"{d['kind']} {d['metadata']['name']}\")
" | while read -r kind name; do
    mv_delete teardown "${kind}" "${name}" 300
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
