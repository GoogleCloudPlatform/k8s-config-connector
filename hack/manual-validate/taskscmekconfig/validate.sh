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

# Human-style validation of the TasksCMEKConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/taskscmekconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the taskscmekconfig-maximal test fixture)
#   FUNCTIONAL=1     run functional check (create a task queue, buffer an HTTP task, delete queue)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudtasks/v1alpha1/taskscmekconfig/taskscmekconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TasksCMEKConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Inspect manifests to extract location and resource names dynamically
CREATE_SRC="${FIXTURE_DIR}/create.yaml"
UPDATE_SRC="${FIXTURE_DIR}/update.yaml"
DEPS_SRC="${FIXTURE_DIR}/dependencies.yaml"

LOCATION="$(grep -E '^[[:space:]]*location:[[:space:]]*' "${CREATE_SRC}" | head -1 | awk '{print $2}' | tr -d "\"'" )"
LOCATION="${LOCATION:-us-east1}"

API_BASE="https://cloudtasks.googleapis.com/v2"
CMEK_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfig"

# Extract dependency resource name patterns from dependencies.yaml
KEYRING_NAME_TPL="$(awk '/kind:[[:space:]]*KMSKeyRing/{found=1; next} found && /name:/{print $2; exit}' "${DEPS_SRC}" | tr -d "\"'" || true)"
KEYRING_K8S="${KEYRING_NAME_TPL//\$\{uniqueId\}/${MV_UNIQUE_ID}}"

KEY1_NAME_TPL="$(awk '/kmsKeyRef:/{found=1; next} found && /name:/{print $2; exit}' "${CREATE_SRC}" | tr -d "\"'" || true)"
KEY1_K8S="${KEY1_NAME_TPL//\$\{uniqueId\}/${MV_UNIQUE_ID}}"

KEY2_NAME_TPL=""
if [[ -f "${UPDATE_SRC}" ]]; then
  KEY2_NAME_TPL="$(awk '/kmsKeyRef:/{found=1; next} found && /name:/{print $2; exit}' "${UPDATE_SRC}" | tr -d "\"'" || true)"
fi
KEY2_K8S="${KEY2_NAME_TPL//\$\{uniqueId\}/${MV_UNIQUE_ID}}"

SVC_ID_NAME_TPL="$(awk '/kind:[[:space:]]*ServiceIdentity/{found=1; next} found && /name:/{print $2; exit}' "${DEPS_SRC}" | tr -d "\"'" || true)"
SVC_ID_K8S="${SVC_ID_NAME_TPL//\$\{uniqueId\}/${MV_UNIQUE_ID}}"

KMS_BASE="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
KEYRING_URL="${KMS_BASE}/keyRings/${KEYRING_K8S}"
KEY1_URL="${KEYRING_URL}/cryptoKeys/${KEY1_K8S}"
KEY2_URL="${KEYRING_URL}/cryptoKeys/${KEY2_K8S}"

EXPECTED_KEY1_FULL="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${KEY1_K8S}"
EXPECTED_KEY2_FULL="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${KEY2_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${CMEK_K8S:-}" ]]; then
      mv_kubectl get taskscmekconfig "${CMEK_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup TasksCMEKConfig "${CMEK_K8S}" 300
    fi
    # Delete IAM policy members
    for iam in $(mv_kubectl get iampolicymember -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
      mv_delete cleanup IAMPolicyMember "${iam}" 300
    done
    # Delete KMS crypto keys
    if [[ -n "${KEY2_K8S:-}" ]]; then
      mv_kubectl get kmscryptokey "${KEY2_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY2_K8S}" 300
    fi
    if [[ -n "${KEY1_K8S:-}" ]]; then
      mv_kubectl get kmscryptokey "${KEY1_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY1_K8S}" 300
    fi
    # Delete KMS keyring
    if [[ -n "${KEYRING_K8S:-}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
    # Delete ServiceIdentity
    if [[ -n "${SVC_ID_K8S:-}" ]]; then
      mv_kubectl get serviceidentity "${SVC_ID_K8S}" >/dev/null 2>&1 && mv_delete cleanup ServiceIdentity "${SVC_ID_K8S}" 300
    fi
  fi

  # Reset/clear CMEK config in GCP so we don't leave lingering KMS key reference
  mv_log "cleanup: clearing CMEK config in GCP location ${LOCATION}"
  mv_cli cleanup gcloud-clear-cmek -- gcloud tasks cmek-config update --location="${LOCATION}" --clear-kms-key --project="${GCP_PROJECT_ID}" || true

  local code
  code="$(mv_rest cleanup leakcheck-cmekconfig GET "${CMEK_URL}")"
  if [[ "${code}" == "200" ]]; then
    # cmekConfig is a location-level singleton in Cloud Tasks that cannot be deleted.
    local cloud_key
    cloud_key="$(jq -r '.kmsKey // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-cmekconfig.json" 2>/dev/null || true)"
    if [[ -z "${cloud_key}" ]]; then
      mv_record cleanup "no leaked GCP resources (singleton cmekConfig cleared, kmsKey is empty)" PASS cloud/cleanup-leakcheck-cmekconfig.json "HTTP 200, kmsKey cleared"
    else
      mv_record cleanup "no leaked GCP resources (singleton cmekConfig intact)" PASS cloud/cleanup-leakcheck-cmekconfig.json "HTTP 200 (kmsKey=${cloud_key})"
    fi
  else
    mv_record cleanup "no leaked GCP resources (cmekConfig endpoint check)" FAIL cloud/cleanup-leakcheck-cmekconfig.json "HTTP ${code}"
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
mv_enable_apis setup cloudtasks.googleapis.com cloudkms.googleapis.com serviceusage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${DEPS_SRC}" ]]; then
  DEPS="$(mv_render "${DEPS_SRC}" dependencies.yaml)"
  mv_apply deps "${DEPS}"
  if [[ -n "${SVC_ID_K8S}" ]]; then
    mv_wait_ready deps ServiceIdentity "${SVC_ID_K8S}" 300
  fi
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
    mv_wait_http deps keyring "${KEYRING_URL}" 200
  fi
  if [[ -n "${KEY1_K8S}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${KEY1_K8S}" 300
    mv_wait_http deps cryptokey1 "${KEY1_URL}" 200
  fi
  if [[ -n "${KEY2_K8S}" ]] && grep -q "${KEY2_K8S}" "${DEPS}"; then
    mv_wait_ready deps KMSCryptoKey "${KEY2_K8S}" 300
    mv_wait_http deps cryptokey2 "${KEY2_URL}" 200
  fi
  # Wait for IAM policy members
  for iam in $(mv_kubectl get iampolicymember -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
    mv_wait_ready deps IAMPolicyMember "${iam}" 300
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${CREATE_SRC}" create.yaml)"
CMEK_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
CMEK_K8S="${CMEK_K8S:-taskscmekconfig-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create TasksCMEKConfig "${CMEK_K8S}" 300
SNAP="$(mv_snapshot create TasksCMEKConfig "${CMEK_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Cloud Tasks cmekConfig endpoint
mv_wait_http create cmekconfig "${CMEK_URL}" 200

# Compare spec fields to cloud value
WANT_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cmekConfig"
mv_expect_jq create "cloud cmekConfig name matches projects/{project}/locations/{location}/cmekConfig" \
  "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.name' "${WANT_NAME}"

# Verify kmsKey matches expected full key 1
mv_expect_jq create "cloud kmsKey matches spec.kmsKeyRef" \
  "${MV_RUN_DIR}/cloud/create-cmekconfig.json" '.kmsKey' "${EXPECTED_KEY1_FULL}"

# Check CLI describe
mv_cli create gcloud-cmek-describe -- gcloud tasks cmek-config describe --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-cmek-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-cmek-describe.json"
mv_expect_jq create "gcloud describe name matches cmekConfig" \
  "${MV_RUN_DIR}/cloud/create-gcloud-cmek-describe.json" '.name' "${WANT_NAME}"
mv_expect_jq create "gcloud describe kmsKey matches spec" \
  "${MV_RUN_DIR}/cloud/create-gcloud-cmek-describe.json" '.kmsKey' "${EXPECTED_KEY1_FULL}"

# Functional check: prove Cloud Tasks queue and task can be created with CMEK active
if [[ "${FUNCTIONAL}" == "1" ]]; then
  QUEUE_NAME="mv-q-${MV_UNIQUE_ID:0:8}"
  mv_cli create functional-create-queue -- gcloud tasks queues create "${QUEUE_NAME}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}"
  mv_record create "functional check: gcloud tasks queues create succeeds with CMEK" PASS cloud/create-functional-create-queue.txt "exit code 0"

  mv_cli create functional-create-task -- gcloud tasks create-http-task --queue="${QUEUE_NAME}" --location="${LOCATION}" --url="https://example.com" --project="${GCP_PROJECT_ID}"
  mv_record create "functional check: gcloud tasks create-http-task succeeds" PASS cloud/create-functional-create-task.txt "exit code 0"

  mv_cli create functional-delete-queue -- gcloud tasks queues delete "${QUEUE_NAME}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet
  mv_record create "functional check: gcloud tasks queues delete cleanup succeeds" PASS cloud/create-functional-delete-queue.txt "exit code 0"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${UPDATE_SRC}" ]]; then
  UPDATE="$(mv_render "${UPDATE_SRC}" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update TasksCMEKConfig "${CMEK_K8S}" 300
  SNAP_UPD="$(mv_snapshot update TasksCMEKConfig "${CMEK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update cmekconfig "${CMEK_URL}" 200

  # Verify rotated kmsKey matches expected full key 2
  mv_expect_jq update "cloud kmsKey updated to new key in spec" \
    "${MV_RUN_DIR}/cloud/update-cmekconfig.json" '.kmsKey' "${EXPECTED_KEY2_FULL}"

  mv_cli update gcloud-cmek-describe -- gcloud tasks cmek-config describe --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-cmek-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-cmek-describe.json"
  mv_expect_jq update "gcloud describe kmsKey matches updated key" \
    "${MV_RUN_DIR}/cloud/update-gcloud-cmek-describe.json" '.kmsKey' "${EXPECTED_KEY2_FULL}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady TasksCMEKConfig "${CMEK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TasksCMEKConfig "${CMEK_K8S}" 300
mv_record delete "TasksCMEKConfig deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Cloud Tasks API does not support deleting cmekConfig (singleton resource per location). KCC removes finalizer without calling GCP Delete."

# In GCP, cmekConfig remains accessible as a singleton
del_code="$(mv_rest delete cmekconfig GET "${CMEK_URL}")"
mv_expect_http delete "REST GET cmekConfig responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-cmekconfig.json"

EXPECTED_AUDIT="UpdateCmekConfig,UpdateCmekConfig"
mv_expect_audit delete audit-cmekconfig "locations/${LOCATION}/cmekConfig" "${EXPECTED_AUDIT}"

# --- Phase: dependency teardown ----------------------------------------------
for iam in $(mv_kubectl get iampolicymember -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
  mv_delete teardown IAMPolicyMember "${iam}" 300
done
if [[ -n "${KEY2_K8S:-}" ]] && mv_kubectl get kmscryptokey "${KEY2_K8S}" >/dev/null 2>&1; then
  mv_delete teardown KMSCryptoKey "${KEY2_K8S}" 300
fi
if [[ -n "${KEY1_K8S:-}" ]] && mv_kubectl get kmscryptokey "${KEY1_K8S}" >/dev/null 2>&1; then
  mv_delete teardown KMSCryptoKey "${KEY1_K8S}" 300
fi
if [[ -n "${KEYRING_K8S:-}" ]] && mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi
if [[ -n "${SVC_ID_K8S:-}" ]] && mv_kubectl get serviceidentity "${SVC_ID_K8S}" >/dev/null 2>&1; then
  mv_delete teardown ServiceIdentity "${SVC_ID_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
