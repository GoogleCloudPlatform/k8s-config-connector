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

# Human-style validation of the CCInsightsEncryptionSpec controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/ccinsightsencryptionspec/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the ccinsightsencryptionspec-maximal test fixture)
#   LOCATION         target GCP region (default: automatically finds an uninitialized region)
#   FUNCTIONAL=1     run functional check (create and delete a view in encrypted location)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/contactcenterinsights/v1alpha1/ccinsightsencryptionspec/ccinsightsencryptionspec-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CCInsightsEncryptionSpec
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Render dependencies and create manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

# Helper: find an available GCP region where Contact Center Insights CMEK has not yet been initialized.
# In GCP, InitializeEncryptionSpec is an irreversible operation per location per project.
find_free_location() {
  local token loc code kms
  token="$(${MV_REST_TOKEN_CMD})"
  for loc in asia-southeast2 northamerica-northeast2 me-west1 asia-south2 europe-west8 europe-west9 europe-west12; do
    code="$(curl -sS -o /dev/null -w '%{http_code}' \
      -H "Authorization: Bearer ${token}" -H "x-goog-user-project: ${GCP_PROJECT_ID}" \
      "https://${loc}-contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${loc}/encryptionSpec" 2>/dev/null || true)"
    if [[ "${code}" == "200" ]]; then
      kms="$(curl -sS -H "Authorization: Bearer ${token}" -H "x-goog-user-project: ${GCP_PROJECT_ID}" \
        "https://${loc}-contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${loc}/encryptionSpec" 2>/dev/null | jq -r '.kmsKey // empty')"
      if [[ -z "${kms}" ]]; then
        echo "${loc}"
        return 0
      fi
    fi
  done
  echo "asia-northeast1"
}

FIXTURE_LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
LOCATION="${LOCATION:-$(find_free_location)}"

if [[ -n "${LOCATION}" && -n "${FIXTURE_LOCATION}" && "${LOCATION}" != "${FIXTURE_LOCATION}" ]]; then
  mv_log "adjusting location from ${FIXTURE_LOCATION} to free location ${LOCATION}"
  sed -i -e "s|location: ${FIXTURE_LOCATION}|location: ${LOCATION}|g" "${CREATE}"
  if [[ -n "${DEPS}" ]]; then
    sed -i -e "s|location: ${FIXTURE_LOCATION}|location: ${LOCATION}|g" "${DEPS}"
  fi
fi

# Extract resource identifiers from rendered manifests
SPEC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
SPEC_K8S="${SPEC_K8S:-ccinsightsencryptionspec-maximal-${MV_UNIQUE_ID}}"

KEYRING_K8S="$(grep -A 5 'kind:[[:space:]]*KMSKeyRing' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"
KEYRING_K8S="${KEYRING_K8S:-kmskeyring-max-${MV_UNIQUE_ID}}"

CRYPTOKEY_K8S="$(grep -A 5 'kind:[[:space:]]*KMSCryptoKey' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"
CRYPTOKEY_K8S="${CRYPTOKEY_K8S:-kmscryptokey-max-${MV_UNIQUE_ID}}"

SVC_ID_K8S="$(grep -A 5 'kind:[[:space:]]*ServiceIdentity' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"
SVC_ID_K8S="${SVC_ID_K8S:-serviceidentity-max-${MV_UNIQUE_ID}}"

IAM_MEMBERS="$(grep -A 5 'kind:[[:space:]]*IAMPolicyMember' "${DEPS}" | grep '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"

SPEC_URL="https://${LOCATION}-contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/encryptionSpec"
KEYRING_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}"
KEY_URL="${KEYRING_URL}/cryptoKeys/${CRYPTOKEY_K8S}"

# Custom wait helper with periodic progress heartbeats for long-running CMEK operations (can take 5-8 minutes in GCP)
wait_ready_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}" start ready gen ogen reason msg elapsed last_heartbeat=0
  start=$(date +%s)
  while :; do
    ready="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)"
    gen="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.metadata.generation}' 2>/dev/null || true)"
    ogen="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.observedGeneration}' 2>/dev/null || true)"
    reason="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].reason}' 2>/dev/null || true)"
    msg="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].message}' 2>/dev/null || true)"
    if [[ "${ready}" == "True" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after $(($(date +%s) - start))s reason=${reason}"
      return 0
    fi
    if (($(date +%s) - start > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    elapsed=$(($(date +%s) - start))
    if (( elapsed - last_heartbeat >= 20 )); then
      mv_log "waiting for ${kind}/${name} Ready (${elapsed}s / ${timeout}s, ready=${ready:-False}, reason=${reason:-pending})..."
      last_heartbeat=${elapsed}
    fi
    sleep 2
  done
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get ccinsightsencryptionspec "${SPEC_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CCInsightsEncryptionSpec "${SPEC_K8S}" 300
    for iam in ${IAM_MEMBERS}; do
      mv_kubectl get iampolicymember "${iam}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${iam}" 300
    done
    mv_kubectl get kmscryptokey "${CRYPTOKEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    # ServiceIdentity has annotation cnrm.cloud.google.com/deletion-policy: "abandon"
    mv_kubectl get serviceidentity "${SVC_ID_K8S}" >/dev/null 2>&1 && mv_delete cleanup ServiceIdentity "${SVC_ID_K8S}" 300
  fi

  # Leak check:
  # 1. CCInsightsEncryptionSpec is a per-location singleton in GCP that cannot be deleted.
  local code
  code="$(mv_rest cleanup leakcheck-spec GET "${SPEC_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (singleton encryptionSpec intact)" PASS cloud/cleanup-leakcheck-spec.json "HTTP 200 (singleton resource)"
  else
    mv_record cleanup "no leaked GCP resources (singleton encryptionSpec check)" FAIL cloud/cleanup-leakcheck-spec.json "HTTP ${code}"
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
mv_enable_apis setup contactcenterinsights.googleapis.com cloudkms.googleapis.com serviceusage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ServiceIdentity "${SVC_ID_K8S}" 300
  mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
  mv_wait_ready deps KMSCryptoKey "${CRYPTOKEY_K8S}" 300
  for iam in ${IAM_MEMBERS}; do
    mv_wait_ready deps IAMPolicyMember "${iam}" 300
  done

  mv_wait_http deps keyring "${KEYRING_URL}" 200
  mv_wait_http deps cryptokey "${KEY_URL}" 200

  # Out-of-band check: verify IAM bindings on the crypto key
  code_iam="$(mv_rest deps cryptokey-iampolicy GET "${KEY_URL}:getIamPolicy")"
  mv_expect_http deps "REST getIamPolicy on cryptokey" 200 "${code_iam}" "cloud/deps-cryptokey-iampolicy.json"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
wait_ready_with_progress create CCInsightsEncryptionSpec "${SPEC_K8S}" 600
SNAP="$(mv_snapshot create CCInsightsEncryptionSpec "${SPEC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"

EXPECTED_KEY_FULL="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${CRYPTOKEY_K8S}"

# Cloud REST GET check with eventual consistency polling for kmsKey
wait_cloud_kms_key() {
  local url="$1" want="$2" timeout="${3:-120}" start kms code
  start=$(date +%s)
  while :; do
    code="$(mv_rest create encryptionSpec GET "${url}")"
    if [[ "${code}" == "200" ]]; then
      kms="$(jq -r '.kmsKey // empty' "${MV_RUN_DIR}/cloud/create-encryptionSpec.json" 2>/dev/null || true)"
      if [[ "${kms}" == "${want}" ]]; then
        return 0
      fi
    fi
    (($(date +%s) - start > timeout)) && return 1
    sleep 5
  done
}

wait_cloud_kms_key "${SPEC_URL}" "${EXPECTED_KEY_FULL}" 120 || true
mv_expect_jq create "cloud resource name matches project and location" \
  "${MV_RUN_DIR}/cloud/create-encryptionSpec.json" '.name' "projects/${GCP_PROJECT_ID}/locations/${WANT_LOCATION}/encryptionSpec"

mv_expect_jq create "cloud kmsKey matches spec.kmsKeyRef" \
  "${MV_RUN_DIR}/cloud/create-encryptionSpec.json" '.kmsKey' "${EXPECTED_KEY_FULL}"

mv_record create "gcloud CLI surface" INFO "cloud/create-encryptionSpec.json" \
  "no gcloud CLI command for contact center insights; REST GET used out of band"

# Functional check: Contact Center Insights CMEK encrypts customer data (views, conversations, etc.) in the region.
# Create and verify a view in the CMEK-encrypted location, then clean it up.
if [[ "${FUNCTIONAL}" == "1" ]]; then
  VIEW_CREATE_URL="https://${LOCATION}-contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/views"
  VIEW_BODY="{\"displayName\":\"mv-probe-${MV_UNIQUE_ID}\",\"value\":\"agent_id=\\\"mv-${MV_UNIQUE_ID}\\\"\"}"
  code_vcreate="$(mv_rest create create-view POST "${VIEW_CREATE_URL}" "${VIEW_BODY}")"
  mv_expect_http create "REST create view in encrypted location" 200 "${code_vcreate}" "cloud/create-create-view.json"

  VIEW_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-create-view.json" 2>/dev/null || true)"
  if [[ -n "${VIEW_NAME}" ]]; then
    VIEW_GET_URL="https://${LOCATION}-contactcenterinsights.googleapis.com/v1/${VIEW_NAME}"
    mv_wait_http create get-view "${VIEW_GET_URL}" 200
    mv_expect_jq create "created view in encrypted location is accessible" \
      "${MV_RUN_DIR}/cloud/create-get-view.json" '.displayName' "mv-probe-${MV_UNIQUE_ID}"

    # Clean up the test view
    mv_rest create delete-view DELETE "${VIEW_GET_URL}" >/dev/null 2>&1 || true
    mv_wait_http create view-deleted "${VIEW_GET_URL}" 404
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  if [[ -n "${LOCATION}" && -n "${FIXTURE_LOCATION}" && "${LOCATION}" != "${FIXTURE_LOCATION}" ]]; then
    sed -i -e "s|location: ${FIXTURE_LOCATION}|location: ${LOCATION}|g" "${UPDATE}"
  fi
  mv_apply update "${UPDATE}"
  sleep 2
  wait_ready_with_progress update CCInsightsEncryptionSpec "${SPEC_K8S}" 300
  SNAP_UPD="$(mv_snapshot update CCInsightsEncryptionSpec "${SPEC_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"
else
  mv_record update "update phase" INFO "" \
    "no update.yaml in fixture (CCInsightsEncryptionSpec is immutable in GCP; InitializeEncryptionSpec cannot be modified once set)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady CCInsightsEncryptionSpec "${SPEC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CCInsightsEncryptionSpec "${SPEC_K8S}" 300
mv_record delete "CCInsightsEncryptionSpec deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Contact Center Insights API does not support deleting EncryptionSpec (singleton resource per location). KCC removes finalizer without calling GCP Delete."

# In GCP, encryptionSpec remains accessible as a singleton
mv_wait_http delete encryptionspec-intact "${SPEC_URL}" 200
mv_expect_jq delete "singleton encryptionSpec still intact after KCC delete" \
  "${MV_RUN_DIR}/cloud/delete-encryptionspec-intact.json" '.name' "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/encryptionSpec"

# Cloud Audit Logs check
# Contact Center Insights API does not emit Admin Activity audit logs for EncryptionSpec operations.
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-encryptionspec-intact.json" \
  "Contact Center Insights API does not emit Cloud Audit Logs for EncryptionSpec; verified singleton lifecycle via out-of-band REST GET 200"

# --- Phase: dependency teardown ----------------------------------------------
for iam in ${IAM_MEMBERS}; do
  mv_delete teardown IAMPolicyMember "${iam}" 300
done
mv_delete teardown KMSCryptoKey "${CRYPTOKEY_K8S}" 300
mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
mv_delete teardown ServiceIdentity "${SVC_ID_K8S}" 300

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
