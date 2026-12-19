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

# Human-style validation of the DiscoveryEngineIdentityMappingStore controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryengineidentitymappingstore/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryengineidentitymappingstore-minimal test fixture)
#   FUNCTIONAL=0     skip the functional checks (listing identityMappingStores)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryengineidentitymappingstore/discoveryengineidentitymappingstore-minimal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DiscoveryEngineIdentityMappingStore
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource parameters
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixtures so out-of-band checks never ask KCC.
STORE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
STORE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
STORE_ID="${STORE_ID:-${STORE_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-global}"

API_BASE="https://discoveryengine.googleapis.com/v1"
STORE_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/identityMappingStores/${STORE_ID}"
LIST_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/identityMappingStores"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryengineidentitymappingstore "${STORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineIdentityMappingStore "${STORE_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      # Delete dependencies in reverse order if any exist
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-store GET "${STORE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (store gone)" PASS cloud/cleanup-leakcheck-store.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (store gone)" FAIL cloud/cleanup-leakcheck-store.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${STORE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (store gone)" FAIL cloud/cleanup-leakcheck-store.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${STORE_URL}"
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
mv_enable_apis setup discoveryengine.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineIdentityMappingStore "${STORE_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineIdentityMappingStore "${STORE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create store "${STORE_URL}" 200

# Compare spec fields against cloud response
WANT_STORE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
WANT_STORE_ID="${WANT_STORE_ID:-${STORE_K8S}}"
EXPECTED_NAME="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/identityMappingStores/${WANT_STORE_ID}"
mv_expect_jq create "cloud name matches expected resource path" "${MV_RUN_DIR}/cloud/create-store.json" '.name' "${EXPECTED_NAME}"

WANT_KMS_KEY="$(jq -r '.spec.kmsKeyRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_KMS_KEY}" ]]; then
  mv_expect_jq create "cloud cmekConfig.kmsKey matches spec" "${MV_RUN_DIR}/cloud/create-store.json" '.cmekConfig.kmsKey' "${WANT_KMS_KEY}"
fi

mv_record create "gcloud discovery-engine CLI surface" INFO "" "gcloud CLI has no discovery-engine command group; out-of-band verification is performed via REST and Cloud Audit Logs"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  code="$(mv_rest create list-stores GET "${LIST_URL}")"
  mv_expect_http create "REST list identity mapping stores returns 200" 200 "${code}" "cloud/create-list-stores.json"
  if jq -e --arg name "${EXPECTED_NAME}" '.identityMappingStores[]? | select(.name == $name)' "${MV_RUN_DIR}/cloud/create-list-stores.json" >/dev/null; then
    mv_record create "functional check: list identityMappingStores contains store" PASS "cloud/create-list-stores.json" "${EXPECTED_NAME} present in list"
  else
    mv_record create "functional check: list identityMappingStores contains store" FAIL "cloud/create-list-stores.json" "${EXPECTED_NAME} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DiscoveryEngineIdentityMappingStore "${STORE_K8S}" 300
  SNAP="$(mv_snapshot update DiscoveryEngineIdentityMappingStore "${STORE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update store "${STORE_URL}" 200
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (DiscoveryEngineIdentityMappingStore has no mutable spec fields and updating is not supported by GCP API / KCC controller); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineIdentityMappingStore "${STORE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineIdentityMappingStore "${STORE_K8S}" 300
mv_wait_http delete store-gone "${STORE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  code="$(mv_rest delete list-stores GET "${LIST_URL}")"
  mv_expect_http delete "REST list identity mapping stores returns 200" 200 "${code}" "cloud/delete-list-stores.json"
  if jq -e --arg name "${EXPECTED_NAME}" '.identityMappingStores[]? | select(.name == $name)' "${MV_RUN_DIR}/cloud/delete-list-stores.json" >/dev/null; then
    mv_record delete "functional check: list identityMappingStores does not contain deleted store" FAIL "cloud/delete-list-stores.json" "${EXPECTED_NAME} still present in list"
  else
    mv_record delete "functional check: list identityMappingStores does not contain deleted store" PASS "cloud/delete-list-stores.json" "${EXPECTED_NAME} absent from list"
  fi
fi

# Cloud Audit Logs: prove what GCP actually received for the store over its whole life:
# exactly CreateIdentityMappingStore, DeleteIdentityMappingStore.
# In GCP Discovery Engine, CreateIdentityMappingStore logs protoPayload.resourceName as the parent
# location and the store name in protoPayload.response.name, while DeleteIdentityMappingStore logs
# the store name in protoPayload.resourceName.
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"discoveryengine.googleapis.com\" AND (protoPayload.resourceName:\"identityMappingStores/${STORE_ID}\" OR protoPayload.response.name:\"identityMappingStores/${STORE_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
EXPECTED_AUDIT="CreateIdentityMappingStore,DeleteIdentityMappingStore"
AUDIT_ENTRIES='[]'
AUDIT_CALLS=""
start=$(date +%s)
while :; do
  gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/cloud/delete-audit-store.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-store.json"
  AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit-store.json" 2>/dev/null || true)"
  [[ "${AUDIT_CALLS}" == "${EXPECTED_AUDIT}" ]] && break
  (($(date +%s) - start > 240)) && break
  sleep 10
done

echo "filter: ${AUDIT_FILTER}" >"${MV_RUN_DIR}/cloud/delete-audit-store.filter.txt"
jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
  "${MV_RUN_DIR}/cloud/delete-audit-store.json" >"${MV_RUN_DIR}/cloud/delete-audit-store.summary.txt" 2>/dev/null || true
mv_trace "gcloud logging read '${AUDIT_FILTER}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
  "$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-store.json" 2>/dev/null || echo 0) entries: ${AUDIT_CALLS:-none}" "cloud/delete-audit-store.summary.txt"
mv_expect_eq delete "audit log write calls on identityMappingStores/${STORE_ID}" \
  "${EXPECTED_AUDIT}" "${AUDIT_CALLS}" "cloud/delete-audit-store.json"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  # Delete dependencies if any exist
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
