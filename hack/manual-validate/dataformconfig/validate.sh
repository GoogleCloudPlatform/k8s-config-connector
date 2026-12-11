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

# Human-style validation of the DataformConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataformconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dataform/v1alpha1/dataformconfig/dataformconfig-maximal)
#   FUNCTIONAL=1     run functional check (verify newly created repository inherits default KMS key)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataform/v1alpha1/dataformconfig/dataformconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataformConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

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

get_k8s_name() {
  local file="$1" kind="$2" idx="${3:-0}"
  python3 -c "
import sys, re
content = open('$file').read()
docs = [d for d in content.split('---') if re.search(r'kind:\s*' + '$kind' + r'\b', d)]
if len(docs) > $idx:
    m = re.search(r'metadata:\s*\n\s*name:\s*(\S+)', docs[$idx])
    if m: print(m.group(1))
"
}

CONFIG_K8S="$(get_k8s_name "${CREATE}" "DataformConfig" 0)"
CONFIG_K8S="${CONFIG_K8S:-dataformconfig-maximal-${MV_UNIQUE_ID}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-east4}"

KEYRING_K8S=""
KEY1_K8S=""
KEY2_K8S=""
IAM1_K8S=""
IAM2_K8S=""
if [[ -n "${DEPS}" ]]; then
  KEYRING_K8S="$(get_k8s_name "${DEPS}" "KMSKeyRing" 0)"
  KEY1_K8S="$(get_k8s_name "${DEPS}" "KMSCryptoKey" 0)"
  KEY2_K8S="$(get_k8s_name "${DEPS}" "KMSCryptoKey" 1)"
  IAM1_K8S="$(get_k8s_name "${DEPS}" "IAMPolicyMember" 0)"
  IAM2_K8S="$(get_k8s_name "${DEPS}" "IAMPolicyMember" 1)"
fi

KMS_BASE="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
KEYRING_URL="${KMS_BASE}/keyRings/${KEYRING_K8S}"
KEY1_URL="${KEYRING_URL}/cryptoKeys/${KEY1_K8S}"
KEY2_URL="${KEYRING_URL}/cryptoKeys/${KEY2_K8S}"

DATAFORM_BASE="https://dataform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CONFIG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/config"
CONFIG_URL="${DATAFORM_BASE}/config"

EXPECTED_KEY1_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${KEY1_K8S}"
EXPECTED_KEY2_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${KEY2_K8S}"

FUNC_REPO_ID="dffunc${MV_UNIQUE_ID}"
FUNC_REPO_URL="${DATAFORM_BASE}/repositories/${FUNC_REPO_ID}"
FUNC_UPD_REPO_ID="dffuncupd${MV_UNIQUE_ID}"
FUNC_UPD_REPO_URL="${DATAFORM_BASE}/repositories/${FUNC_UPD_REPO_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataformconfig "${CONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataformConfig "${CONFIG_K8S}" 300
    if [[ -n "${IAM2_K8S:-}" ]]; then
      mv_kubectl get iampolicymember "${IAM2_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM2_K8S}" 300
    fi
    if [[ -n "${IAM1_K8S:-}" ]]; then
      mv_kubectl get iampolicymember "${IAM1_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM1_K8S}" 300
    fi
    if [[ -n "${KEY2_K8S:-}" ]]; then
      mv_kubectl get kmscryptokey "${KEY2_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY2_K8S}" 300
    fi
    if [[ -n "${KEY1_K8S:-}" ]]; then
      mv_kubectl get kmscryptokey "${KEY1_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY1_K8S}" 300
    fi
    if [[ -n "${KEYRING_K8S:-}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
  fi

  # Reset defaultKmsKeyName to empty so the singleton config leaves no test KMS key reference behind in GCP
  mv_rest cleanup reset-config PATCH "${CONFIG_URL}?updateMask=defaultKmsKeyName" "{\"name\":\"${CONFIG_NAME}\",\"defaultKmsKeyName\":\"\"}" >/dev/null 2>&1 || true

  # Leak-check: ensure defaultKmsKeyName is cleared on the singleton config
  local code
  code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leak_key
    leak_key="$(jq -r '.defaultKmsKeyName // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-config.json")"
    if [[ -z "${leak_key}" ]]; then
      mv_record cleanup "no leaked GCP resources (config defaultKmsKeyName cleared)" PASS cloud/cleanup-leakcheck-config.json "defaultKmsKeyName is empty"
    else
      mv_record cleanup "no leaked GCP resources (config defaultKmsKeyName cleared)" FAIL cloud/cleanup-leakcheck-config.json "defaultKmsKeyName still set: ${leak_key}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (config endpoint accessible)" FAIL cloud/cleanup-leakcheck-config.json "HTTP ${code}"
  fi

  # Clean up any test repositories if functional checks were run
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_rest cleanup del-func-repo-1 DELETE "${FUNC_REPO_URL}" >/dev/null 2>&1 || true
    mv_rest cleanup del-func-repo-2 DELETE "${FUNC_UPD_REPO_URL}" >/dev/null 2>&1 || true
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
mv_enable_apis setup dataform.googleapis.com cloudkms.googleapis.com logging.googleapis.com

# Ensure Dataform service identity exists for KMS IAM bindings
gcloud beta services identity create --service=dataform.googleapis.com --project="${GCP_PROJECT_ID}" >/dev/null 2>&1 || true

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
    mv_wait_http deps keyring "${KEYRING_URL}" 200
  fi
  if [[ -n "${KEY1_K8S}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${KEY1_K8S}" 300
    mv_wait_http deps key1 "${KEY1_URL}" 200
  fi
  if [[ -n "${KEY2_K8S}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${KEY2_K8S}" 300
    mv_wait_http deps key2 "${KEY2_URL}" 200
  fi
  if [[ -n "${IAM1_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAM1_K8S}" 300
    KEY1_IAM_CODE="$(mv_rest deps key1-iam GET "${KEY1_URL}:getIamPolicy")"
    mv_expect_http deps "REST GET key1 IAM policy returns 200" 200 "${KEY1_IAM_CODE}" "cloud/deps-key1-iam.json"
    KEY1_HAS_ROLE="$(jq -r --arg member "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-dataform.iam.gserviceaccount.com" '[.bindings[]? | select(.role=="roles/cloudkms.cryptoKeyEncrypterDecrypter") | .members[]? | select(.==$member)][0] // empty' "${MV_RUN_DIR}/cloud/deps-key1-iam.json")"
    mv_expect_eq deps "Dataform SA has encrypterDecrypter on key1" "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-dataform.iam.gserviceaccount.com" "${KEY1_HAS_ROLE}" cloud/deps-key1-iam.json
  fi
  if [[ -n "${IAM2_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAM2_K8S}" 300
    KEY2_IAM_CODE="$(mv_rest deps key2-iam GET "${KEY2_URL}:getIamPolicy")"
    mv_expect_http deps "REST GET key2 IAM policy returns 200" 200 "${KEY2_IAM_CODE}" "cloud/deps-key2-iam.json"
    KEY2_HAS_ROLE="$(jq -r --arg member "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-dataform.iam.gserviceaccount.com" '[.bindings[]? | select(.role=="roles/cloudkms.cryptoKeyEncrypterDecrypter") | .members[]? | select(.==$member)][0] // empty' "${MV_RUN_DIR}/cloud/deps-key2-iam.json")"
    mv_expect_eq deps "Dataform SA has encrypterDecrypter on key2" "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-dataform.iam.gserviceaccount.com" "${KEY2_HAS_ROLE}" cloud/deps-key2-iam.json
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataformConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create DataformConfig "${CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Verify out-of-band via REST GET
CONFIG_CODE="$(mv_rest create config GET "${CONFIG_URL}")"
mv_expect_http create "REST GET config returns 200" 200 "${CONFIG_CODE}" "cloud/create-config.json"

# Check cloud resource name
mv_expect_jq create "cloud config name matches expected format" "${MV_RUN_DIR}/cloud/create-config.json" '.name' "${CONFIG_NAME}"

# Compare spec fields
WANT_KEY="$(jq -r '.spec.defaultKMSKeyNameRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_KEY}" ]]; then
  mv_expect_jq create "cloud defaultKmsKeyName matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.defaultKmsKeyName' "${EXPECTED_KEY1_NAME}"
fi

# gcloud CLI note
mv_record create "gcloud CLI surface" INFO "${SNAP#"${MV_RUN_DIR}"/}" "no gcloud CLI command for dataform config; REST GET used out of band"

# Functional check: create a repository without specifying kmsKeyName; verify it inherits defaultKmsKeyName
if [[ "${FUNCTIONAL}" == "1" && -n "${WANT_KEY}" ]]; then
  FUNC_CREATE_CODE="$(mv_rest create func-repo-create POST "${DATAFORM_BASE}/repositories?repositoryId=${FUNC_REPO_ID}" "{}")"
  mv_expect_http create "REST POST create functional repository returns 200" 200 "${FUNC_CREATE_CODE}" "cloud/create-func-repo-create.json"

  FUNC_GET_CODE="$(mv_rest create func-repo-get GET "${FUNC_REPO_URL}")"
  mv_expect_http create "REST GET functional repository returns 200" 200 "${FUNC_GET_CODE}" "cloud/create-func-repo-get.json"
  mv_expect_jq create "functional check: new repository inherited defaultKmsKeyName" "${MV_RUN_DIR}/cloud/create-func-repo-get.json" '.kmsKeyName' "${EXPECTED_KEY1_NAME}"

  FUNC_DEL_CODE="$(mv_rest create func-repo-delete DELETE "${FUNC_REPO_URL}")"
  mv_expect_http create "REST DELETE functional repository returns 200" 200 "${FUNC_DEL_CODE}" "cloud/create-func-repo-delete.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  # Give the apiserver a moment to bump generation before polling for Ready
  sleep 2
  mv_wait_ready update DataformConfig "${CONFIG_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DataformConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  CONFIG_UPD_CODE="$(mv_rest update config GET "${CONFIG_URL}")"
  mv_expect_http update "REST GET config after update returns 200" 200 "${CONFIG_UPD_CODE}" "cloud/update-config.json"

  WANT_UPD_KEY="$(jq -r '.spec.defaultKMSKeyNameRef.name // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_KEY}" ]]; then
    mv_expect_jq update "cloud defaultKmsKeyName updated to new spec" "${MV_RUN_DIR}/cloud/update-config.json" '.defaultKmsKeyName' "${EXPECTED_KEY2_NAME}"
  fi

  if [[ "${FUNCTIONAL}" == "1" && -n "${WANT_UPD_KEY}" ]]; then
    FUNC_UPD_CREATE_CODE="$(mv_rest update func-repo-create POST "${DATAFORM_BASE}/repositories?repositoryId=${FUNC_UPD_REPO_ID}" "{}")"
    mv_expect_http update "REST POST create functional repository after update returns 200" 200 "${FUNC_UPD_CREATE_CODE}" "cloud/update-func-repo-create.json"

    FUNC_UPD_GET_CODE="$(mv_rest update func-repo-get GET "${FUNC_UPD_REPO_URL}")"
    mv_expect_http update "REST GET functional repository after update returns 200" 200 "${FUNC_UPD_GET_CODE}" "cloud/update-func-repo-get.json"
    mv_expect_jq update "functional check: new repository inherited updated defaultKmsKeyName" "${MV_RUN_DIR}/cloud/update-func-repo-get.json" '.kmsKeyName' "${EXPECTED_KEY2_NAME}"

    FUNC_UPD_DEL_CODE="$(mv_rest update func-repo-delete DELETE "${FUNC_UPD_REPO_URL}")"
    mv_expect_http update "REST DELETE functional repository after update returns 200" 200 "${FUNC_UPD_DEL_CODE}" "cloud/update-func-repo-delete.json"
  fi
else
  mv_record update "update" INFO "" "no update.yaml provided"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DataformConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataformConfig "${CONFIG_K8S}" 300
mv_record delete "DataformConfig deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Dataform API does not support deleting Config (singleton resource). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs note: Dataform does not emit Admin Activity audit logs for UpdateConfig
mv_record delete "Cloud Audit Logs surface" INFO env.yaml \
  "GCP Dataform API does not emit Admin Activity audit logs for UpdateConfig; verified via REST GET config"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${IAM2_K8S:-}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM2_K8S}" 300
fi
if [[ -n "${IAM1_K8S:-}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM1_K8S}" 300
fi
if [[ -n "${KEY2_K8S:-}" ]]; then
  mv_delete teardown KMSCryptoKey "${KEY2_K8S}" 300
fi
if [[ -n "${KEY1_K8S:-}" ]]; then
  mv_delete teardown KMSCryptoKey "${KEY1_K8S}" 300
fi
if [[ -n "${KEYRING_K8S:-}" ]]; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
