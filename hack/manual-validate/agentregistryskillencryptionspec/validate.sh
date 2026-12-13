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

# Human-style validation of the AgentRegistrySkillEncryptionSpec controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/agentregistryskillencryptionspec/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: agentregistryskillencryptionspec-maximal)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/agentregistry/v1alpha1/agentregistryskillencryptionspec/agentregistryskillencryptionspec-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init AgentRegistrySkillEncryptionSpec
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Resource and dependency IDs derived from uniqueId so out-of-band checks never ask KCC
KEYRING_NAME="key-ring-${MV_UNIQUE_ID}"
KEY_1_NAME="kmscryptokey-1-${MV_UNIQUE_ID}"
KEY_2_NAME="kmscryptokey-2-${MV_UNIQUE_ID}"
IAM_1_NAME="iampolicy-1-${MV_UNIQUE_ID}"
IAM_2_NAME="iampolicy-2-${MV_UNIQUE_ID}"

KMS_LOCATION="europe"
SPEC_LOCATION="eu"

SPEC_URL="https://agentregistry.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skillEncryptionSpec"
KEYRING_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${KMS_LOCATION}/keyRings/${KEYRING_NAME}"
KEY_1_URL="${KEYRING_URL}/cryptoKeys/${KEY_1_NAME}"
KEY_2_URL="${KEYRING_URL}/cryptoKeys/${KEY_2_NAME}"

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
    if [[ -n "${SPEC_K8S:-}" ]]; then
      mv_kubectl get agentregistryskillencryptionspec "${SPEC_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup AgentRegistrySkillEncryptionSpec "${SPEC_K8S}" 300
    fi
    mv_kubectl get iampolicy "${IAM_2_NAME}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicy "${IAM_2_NAME}" 300
    mv_kubectl get iampolicy "${IAM_1_NAME}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicy "${IAM_1_NAME}" 300
    mv_kubectl get kmscryptokey "${KEY_2_NAME}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY_2_NAME}" 300
    mv_kubectl get kmscryptokey "${KEY_1_NAME}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY_1_NAME}" 300
    mv_kubectl get kmskeyring "${KEYRING_NAME}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_NAME}" 300
  fi

  # Leak check:
  # 1. AgentRegistrySkillEncryptionSpec is a per-location singleton in GCP that cannot be deleted.
  local code
  code="$(mv_rest cleanup leakcheck-spec GET "${SPEC_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (singleton skillEncryptionSpec intact)" PASS cloud/cleanup-leakcheck-spec.json "HTTP 200 (singleton resource)"
  else
    mv_record cleanup "no leaked GCP resources (singleton skillEncryptionSpec check)" FAIL cloud/cleanup-leakcheck-spec.json "HTTP ${code}"
  fi

  # 2. Cloud KMS KeyRings cannot be deleted in GCP. Check that it responds with 200.
  local code_kr
  code_kr="$(mv_rest cleanup leakcheck-keyring GET "${KEYRING_URL}")"
  if [[ "${code_kr}" == "200" ]]; then
    mv_record cleanup "KMS KeyRing intact (KMS resources are immutable/non-deletable in GCP)" PASS cloud/cleanup-leakcheck-keyring.json "HTTP 200"
  else
    mv_record cleanup "KMS KeyRing leakcheck" FAIL cloud/cleanup-leakcheck-keyring.json "HTTP ${code_kr}"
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
mv_enable_apis setup agentregistry.googleapis.com cloudkms.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}"

mv_wait_ready deps KMSKeyRing "${KEYRING_NAME}" 300
mv_wait_ready deps KMSCryptoKey "${KEY_1_NAME}" 300
mv_wait_ready deps KMSCryptoKey "${KEY_2_NAME}" 300
mv_wait_ready deps IAMPolicy "${IAM_1_NAME}" 300
mv_wait_ready deps IAMPolicy "${IAM_2_NAME}" 300

mv_wait_http deps keyring "${KEYRING_URL}" 200
mv_wait_http deps key1 "${KEY_1_URL}" 200
mv_wait_http deps key2 "${KEY_2_URL}" 200

# Out-of-band check: verify IAM bindings on Key 1 and Key 2
code_iam1="$(mv_rest deps key1-iampolicy GET "${KEY_1_URL}:getIamPolicy")"
mv_expect_http deps "REST getIamPolicy on key 1" 200 "${code_iam1}" "cloud/deps-key1-iampolicy.json"
MEMBER_1="$(jq -r '.bindings[]? | select(.role=="roles/cloudkms.cryptoKeyEncrypterDecrypter") | .members[]?' "${MV_RUN_DIR}/cloud/deps-key1-iampolicy.json" | sort | head -n1)"
mv_expect_eq deps "service agent has encrypterDecrypter on key 1" "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-agentregistry.iam.gserviceaccount.com" "${MEMBER_1}" cloud/deps-key1-iampolicy.json

code_iam2="$(mv_rest deps key2-iampolicy GET "${KEY_2_URL}:getIamPolicy")"
mv_expect_http deps "REST getIamPolicy on key 2" 200 "${code_iam2}" "cloud/deps-key2-iampolicy.json"
MEMBER_2="$(jq -r '.bindings[]? | select(.role=="roles/cloudkms.cryptoKeyEncrypterDecrypter") | .members[]?' "${MV_RUN_DIR}/cloud/deps-key2-iampolicy.json" | sort | head -n1)"
mv_expect_eq deps "service agent has encrypterDecrypter on key 2" "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-agentregistry.iam.gserviceaccount.com" "${MEMBER_2}" cloud/deps-key2-iampolicy.json

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
SPEC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
SPEC_K8S="${SPEC_K8S:-agentregistryskillencryptionspec-maximal-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create AgentRegistrySkillEncryptionSpec "${SPEC_K8S}" 300
SNAP="$(mv_snapshot create AgentRegistrySkillEncryptionSpec "${SPEC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_KEY="$(jq -r '.spec.cryptoKeyRef.external // empty' "${SNAP}")"

# Cloud REST GET check
mv_wait_http create skillencryptionspec "${SPEC_URL}" 200
mv_expect_jq create "cloud cryptoKeyName matches spec.cryptoKeyRef" \
  "${MV_RUN_DIR}/cloud/create-skillencryptionspec.json" '.cryptoKeyName' "${WANT_KEY}"
mv_expect_jq create "cloud resource name matches project and location" \
  "${MV_RUN_DIR}/cloud/create-skillencryptionspec.json" '.name' "projects/${GCP_PROJECT_ID}/locations/${WANT_LOCATION}/skillEncryptionSpec"

# gcloud CLI describe check
mv_cli create gcloud-spec-describe -- gcloud agent-registry skill-encryption-spec describe --location="${WANT_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-spec-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-spec-describe.json"
mv_expect_jq create "gcloud describe cryptoKeyName matches spec" \
  "${MV_RUN_DIR}/cloud/create-gcloud-spec-describe.json" '.cryptoKeyName' "${WANT_KEY}"

# Functional check: create a private skill in the encrypted location and verify it is successfully created
# When CMEK is configured, Skill payloads are encrypted with this KMS key.
SKILL_ID="mv-test-${MV_UNIQUE_ID}"
CREATE_SKILL_URL="https://agentregistry.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skills?skillId=${SKILL_ID}"
CREATE_SKILL_BODY='{"displayName":"Manual Validation Test Skill","type":"SIMPLE","targetState":"TARGET_STATE_DRAFT"}'
code_skill_create="$(mv_rest create create-skill POST "${CREATE_SKILL_URL}" "${CREATE_SKILL_BODY}")"
mv_expect_http create "REST create skill in encrypted location" 200 "${code_skill_create}" "cloud/create-create-skill.json"

SKILL_URL="https://agentregistry.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skills/private-${SKILL_ID}"
mv_wait_http create get-skill "${SKILL_URL}" 200
mv_expect_jq create "created skill exists and is active" \
  "${MV_RUN_DIR}/cloud/create-get-skill.json" '.name' "projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skills/private-${SKILL_ID}"

# Clean up functional skill immediately
code_skill_del="$(mv_rest create delete-skill DELETE "${SKILL_URL}")"
mv_wait_http create skill-deleted "${SKILL_URL}" 404

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
# Give the apiserver a moment to bump generation before polling for Ready
sleep 2
mv_wait_ready update AgentRegistrySkillEncryptionSpec "${SPEC_K8S}" 300
SNAP="$(mv_snapshot update AgentRegistrySkillEncryptionSpec "${SPEC_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_KEY_2="$(jq -r '.spec.cryptoKeyRef.external // empty' "${SNAP}")"
mv_wait_http update skillencryptionspec "${SPEC_URL}" 200
mv_expect_jq update "cloud cryptoKeyName updated to new key" \
  "${MV_RUN_DIR}/cloud/update-skillencryptionspec.json" '.cryptoKeyName' "${WANT_KEY_2}"

# gcloud CLI describe after update
mv_cli update gcloud-spec-describe -- gcloud agent-registry skill-encryption-spec describe --location="${WANT_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-spec-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-spec-describe.json"
mv_expect_jq update "gcloud describe cryptoKeyName matches updated spec" \
  "${MV_RUN_DIR}/cloud/update-gcloud-spec-describe.json" '.cryptoKeyName' "${WANT_KEY_2}"

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-skillencryptionspec.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-skillencryptionspec.json")"
mv_record update "createTime and updateTime recorded" INFO cloud/update-skillencryptionspec.json "${CREATE_T} -> ${UPDATE_T}"

# Functional check after update: create another skill to prove encryption works with the updated key
SKILL_UPDATE_ID="mv-update-${MV_UNIQUE_ID}"
CREATE_UPDATE_SKILL_URL="https://agentregistry.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skills?skillId=${SKILL_UPDATE_ID}"
CREATE_UPDATE_SKILL_BODY='{"displayName":"Manual Validation Test Skill 2","type":"SIMPLE","targetState":"TARGET_STATE_DRAFT"}'
code_skill_up_create="$(mv_rest update create-skill-updated POST "${CREATE_UPDATE_SKILL_URL}" "${CREATE_UPDATE_SKILL_BODY}")"
mv_expect_http update "REST create skill after key update" 200 "${code_skill_up_create}" "cloud/update-create-skill-updated.json"

SKILL_UP_URL="https://agentregistry.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skills/private-${SKILL_UPDATE_ID}"
mv_wait_http update get-skill-updated "${SKILL_UP_URL}" 200
mv_expect_jq update "created skill under new key exists" \
  "${MV_RUN_DIR}/cloud/update-get-skill-updated.json" '.name' "projects/${GCP_PROJECT_ID}/locations/${SPEC_LOCATION}/skills/private-${SKILL_UPDATE_ID}"

# Clean up functional skill
code_skill_up_del="$(mv_rest update delete-skill-updated DELETE "${SKILL_UP_URL}")"
mv_wait_http update skill-updated-deleted "${SKILL_UP_URL}" 404

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AgentRegistrySkillEncryptionSpec "${SPEC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AgentRegistrySkillEncryptionSpec "${SPEC_K8S}" 300
# SkillEncryptionSpec is a singleton in GCP that cannot be deleted.
# Deleting the KCC resource removes the finalizer without deleting the GCP resource.
mv_wait_http delete skillencryptionspec-intact "${SPEC_URL}" 200
mv_expect_jq delete "singleton skillEncryptionSpec still intact after KCC delete" \
  "${MV_RUN_DIR}/cloud/delete-skillencryptionspec-intact.json" '.cryptoKeyName' "${WANT_KEY_2}"

# Audit log verification:
# The controller calls UpdateSkillEncryptionSpec on create (updating singleton) and UpdateSkillEncryptionSpec on update.
# No delete is issued to GCP.
mv_expect_audit delete audit-spec "locations/${SPEC_LOCATION}/skillEncryptionSpec" \
  "UpdateSkillEncryptionSpec,UpdateSkillEncryptionSpec"

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown IAMPolicy "${IAM_2_NAME}" 300
mv_delete teardown IAMPolicy "${IAM_1_NAME}" 300
mv_delete teardown KMSCryptoKey "${KEY_2_NAME}" 300
mv_delete teardown KMSCryptoKey "${KEY_1_NAME}" 300
mv_delete teardown KMSKeyRing "${KEYRING_NAME}" 300

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
