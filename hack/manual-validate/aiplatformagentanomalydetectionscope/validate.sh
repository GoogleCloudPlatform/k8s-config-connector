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

# Human-style validation of the AIPlatformAgentAnomalyDetectionScope controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformagentanomalydetectionscope/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformagentanomalydetectionscope-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformagentanomalydetectionscope/aiplatformagentanomalydetectionscope-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformAgentAnomalyDetectionScope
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

SCOPE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us')")"

# Multi-region endpoints in Vertex AI use aiplatform.<location>.rep.googleapis.com
AI_BASE="https://aiplatform.${LOCATION}.rep.googleapis.com/v1"
SCOPES_COLLECTION_URL="${AI_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agentAnomalyDetectionScopes"
SCOPE_URL="${SCOPES_COLLECTION_URL}/${SCOPE_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformagentanomalydetectionscope "${SCOPE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformAgentAnomalyDetectionScope "${SCOPE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order
      mv_kubectl get logginglogbucket "logginglogbucket-${MV_UNIQUE_ID}" >/dev/null 2>&1 && mv_delete cleanup LoggingLogBucket "logginglogbucket-${MV_UNIQUE_ID}" 300
      mv_kubectl get iampolicymember "iampolicymember-${MV_UNIQUE_ID}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "iampolicymember-${MV_UNIQUE_ID}" 300
      mv_kubectl get kmscryptokey "kmscryptokey-${MV_UNIQUE_ID}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "kmscryptokey-${MV_UNIQUE_ID}" 300
      mv_kubectl get kmskeyring "kmskeyring-${MV_UNIQUE_ID}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "kmskeyring-${MV_UNIQUE_ID}" 300
    fi
  fi

  # Leak check AgentAnomalyDetectionScope via REST
  local code
  code="$(mv_rest cleanup leakcheck-scope GET "${SCOPE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (agentAnomalyDetectionScope gone)" PASS cloud/cleanup-leakcheck-scope.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (agentAnomalyDetectionScope gone)" FAIL cloud/cleanup-leakcheck-scope.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${SCOPE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (agentAnomalyDetectionScope gone)" FAIL cloud/cleanup-leakcheck-scope.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${SCOPE_URL}"
  fi

  # Leak check LoggingLogBucket if dependencies were used
  if [[ -n "${DEPS}" ]]; then
    local bucket_url="https://logging.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/buckets/logginglogbucket-${MV_UNIQUE_ID}"
    local bcode
    bcode="$(mv_rest cleanup leakcheck-logbucket GET "${bucket_url}")"
    # LoggingLogBucket returns 200 with lifecycleState DELETE_REQUESTED after deletion
    if [[ "${bcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (logginglogbucket gone)" PASS cloud/cleanup-leakcheck-logbucket.json "HTTP 404"
    elif [[ "${bcode}" == "200" ]]; then
      local state
      state="$(jq -r '.lifecycleState // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-logbucket.json" 2>/dev/null || echo "")"
      if [[ "${state}" == "DELETE_REQUESTED" ]]; then
        mv_record cleanup "no leaked GCP resources (logginglogbucket marked DELETE_REQUESTED)" PASS cloud/cleanup-leakcheck-logbucket.json "lifecycleState: DELETE_REQUESTED"
      else
        mv_record cleanup "no leaked GCP resources (logginglogbucket still ACTIVE)" FAIL cloud/cleanup-leakcheck-logbucket.json "lifecycleState: ${state}"
      fi
    else
      mv_record cleanup "no leaked GCP resources (logginglogbucket check)" FAIL cloud/cleanup-leakcheck-logbucket.json "HTTP ${bcode}"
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
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com cloudkms.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for dependencies
  if grep -q "kind: KMSKeyRing" "${DEPS}"; then
    mv_wait_ready deps KMSKeyRing "kmskeyring-${MV_UNIQUE_ID}" 300
    mv_wait_ready deps KMSCryptoKey "kmscryptokey-${MV_UNIQUE_ID}" 300
    mv_wait_ready deps IAMPolicyMember "iampolicymember-${MV_UNIQUE_ID}" 300
    mv_wait_http deps kmskeyring "https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}" 200
    mv_wait_http deps kmscryptokey "https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-${MV_UNIQUE_ID}" 200
  fi
  if grep -q "kind: LoggingLogBucket" "${DEPS}"; then
    mv_wait_ready deps LoggingLogBucket "logginglogbucket-${MV_UNIQUE_ID}" 300
    mv_wait_http deps logbucket "https://logging.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/buckets/logginglogbucket-${MV_UNIQUE_ID}" 200
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformAgentAnomalyDetectionScope "${SCOPE_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformAgentAnomalyDetectionScope "${SCOPE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

# Verify GET on resource URL directly
mv_wait_http create scope "${SCOPE_URL}" 200
SCOPE_RESP="${MV_RUN_DIR}/cloud/create-scope.json"

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI AgentAnomalyDetectionScope
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI AgentAnomalyDetectionScope; validated via raw REST API"

# Functional check: ListAgentAnomalyDetectionScopes contains created scope
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest create list-scopes GET "${SCOPES_COLLECTION_URL}" >/dev/null
  if jq -e --arg id "${SCOPE_K8S}" '[.agentAnomalyDetectionScopes[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-scopes.json" >/dev/null; then
    mv_record create "functional check: ListAgentAnomalyDetectionScopes contains created scope" PASS cloud/create-list-scopes.json "found scope ${SCOPE_K8S} in list"
  else
    mv_record create "functional check: ListAgentAnomalyDetectionScopes contains created scope" FAIL cloud/create-list-scopes.json "scope ${SCOPE_K8S} not found in list"
  fi
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${SCOPE_RESP}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_AUTO_ENROLL="$(jq -r '(.spec.autoEnroll // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_AUTO_ENROLL}" ]]; then
  mv_expect_jq create "cloud autoEnroll matches spec" "${SCOPE_RESP}" '(.autoEnroll // empty) | tostring' "${WANT_AUTO_ENROLL}"
fi

# Compare logBuckets
WANT_LOG_BUCKET_COUNT="$(jq -r '.spec.logBucketRefs // [] | length' "${SNAP}")"
if [[ "${WANT_LOG_BUCKET_COUNT}" -gt 0 ]]; then
  mv_expect_jq create "cloud logBuckets count matches spec" "${SCOPE_RESP}" '(.logBuckets // []) | length' "${WANT_LOG_BUCKET_COUNT}"
  # Check first log bucket name matches
  EXPECTED_BUCKET_PREFIX="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/buckets/logginglogbucket-${MV_UNIQUE_ID}"
  CLOUD_BUCKET="$(jq -r '.logBuckets[0] // empty' "${SCOPE_RESP}")"
  if [[ "${CLOUD_BUCKET}" == "${EXPECTED_BUCKET_PREFIX}" ]]; then
    mv_record create "cloud logBucket matches expected reference" PASS "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_BUCKET}"
  else
    mv_record create "cloud logBucket matches expected reference" FAIL "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "want ${EXPECTED_BUCKET_PREFIX}, got ${CLOUD_BUCKET}"
  fi
fi

# Compare observabilityBuckets
WANT_OBS_COUNT="$(jq -r '.spec.observabilityBucketRefs // [] | length' "${SNAP}")"
if [[ "${WANT_OBS_COUNT}" -gt 0 ]]; then
  mv_expect_jq create "cloud observabilityBuckets count matches spec" "${SCOPE_RESP}" '(.observabilityBuckets // []) | length' "${WANT_OBS_COUNT}"
  EXPECTED_OBS_PREFIX="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/buckets/_Trace/datasets/Spans"
  CLOUD_OBS="$(jq -r '.observabilityBuckets[0] // empty' "${SCOPE_RESP}")"
  if [[ "${CLOUD_OBS}" == "${EXPECTED_OBS_PREFIX}" ]]; then
    mv_record create "cloud observabilityBucket matches expected reference" PASS "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_OBS}"
  else
    mv_record create "cloud observabilityBucket matches expected reference" FAIL "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "want ${EXPECTED_OBS_PREFIX}, got ${CLOUD_OBS}"
  fi
fi

# Compare encryptionSpec.kmsKey
WANT_KMS_REF="$(jq -r '.spec.encryptionSpec.kmsKeyRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_KMS_REF}" ]]; then
  CLOUD_KMS="$(jq -r '.encryptionSpec.kmsKeyName // empty' "${SCOPE_RESP}")"
  EXPECTED_KMS_SUBSTR="kmscryptokey-${MV_UNIQUE_ID}"
  if [[ "${CLOUD_KMS}" == *"${EXPECTED_KMS_SUBSTR}"* ]]; then
    mv_record create "cloud encryptionSpec.kmsKeyName matches spec" PASS "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_KMS}"
  else
    mv_record create "cloud encryptionSpec.kmsKeyName matches spec" FAIL "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "want contains ${EXPECTED_KMS_SUBSTR}, got ${CLOUD_KMS}"
  fi
fi

# Check cloud state
CLOUD_STATE="$(jq -r '.state // empty' "${SCOPE_RESP}")"
mv_record create "cloud state" INFO "${SCOPE_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_STATE:-<none>}"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformAgentAnomalyDetectionScope "${SCOPE_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (AgentAnomalyDetectionScope has no update method in GCP API); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AIPlatformAgentAnomalyDetectionScope "${SCOPE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformAgentAnomalyDetectionScope "${SCOPE_K8S}" 300
mv_wait_http delete scope-gone "${SCOPE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest delete list-scopes-after-delete GET "${SCOPES_COLLECTION_URL}" >/dev/null
  if jq -e --arg id "${SCOPE_K8S}" '[.agentAnomalyDetectionScopes[]? | select(.name | endswith("/" + $id))] | length == 0' "${MV_RUN_DIR}/cloud/delete-list-scopes-after-delete.json" >/dev/null; then
    mv_record delete "functional check: deleted scope no longer in ListAgentAnomalyDetectionScopes" PASS cloud/delete-list-scopes-after-delete.json ""
  else
    mv_record delete "functional check: deleted scope no longer in ListAgentAnomalyDetectionScopes" FAIL cloud/delete-list-scopes-after-delete.json "scope ${SCOPE_K8S} still present in list"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  if grep -q "kind: LoggingLogBucket" "${DEPS}"; then
    mv_delete teardown LoggingLogBucket "logginglogbucket-${MV_UNIQUE_ID}" 300
  fi
  if grep -q "kind: IAMPolicyMember" "${DEPS}"; then
    mv_delete teardown IAMPolicyMember "iampolicymember-${MV_UNIQUE_ID}" 300
  fi
  if grep -q "kind: KMSCryptoKey" "${DEPS}"; then
    # Destroy KMSCryptoKey version first
    destroy_url="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/kmskeyring-${MV_UNIQUE_ID}/cryptoKeys/kmscryptokey-${MV_UNIQUE_ID}/cryptoKeyVersions/1:destroy"
    mv_rest teardown destroy-crypto-key-version POST "${destroy_url}" '{}' >/dev/null 2>&1 || true
    mv_delete teardown KMSCryptoKey "kmscryptokey-${MV_UNIQUE_ID}" 300
  fi
  if grep -q "kind: KMSKeyRing" "${DEPS}"; then
    mv_delete teardown KMSKeyRing "kmskeyring-${MV_UNIQUE_ID}" 300
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
