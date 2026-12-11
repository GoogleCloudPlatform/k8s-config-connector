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

# Human-style validation of the DiscoveryEngineDataConnector controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryenginedataconnector/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryenginedataconnector-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (collection IAM policy check)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryenginedataconnector/discoveryenginedataconnector-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DiscoveryEngineDataConnector
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
DC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DC_K8S="${DC_K8S:-dataconnector-max-${MV_UNIQUE_ID}}"
COLLECTION_ID="$(grep -m1 '^[[:space:]]*collectionID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
COLLECTION_ID="${COLLECTION_ID:-${DC_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

API_BASE="https://discoveryengine.googleapis.com/v1"
COLLECTION_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION_ID}"
DATACONNECTOR_URL="${COLLECTION_URL}/dataConnector"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryenginedataconnector "${DC_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineDataConnector "${DC_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      # Delete dependencies in reverse order if any exist
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-dataconnector GET "${DATACONNECTOR_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (dataConnector gone)" PASS cloud/cleanup-leakcheck-dataconnector.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (dataConnector gone)" FAIL cloud/cleanup-leakcheck-dataconnector.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${DATACONNECTOR_URL}"
  else
    mv_record cleanup "no leaked GCP resources (dataConnector gone)" FAIL cloud/cleanup-leakcheck-dataconnector.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${COLLECTION_URL}"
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
mv_wait_ready create DiscoveryEngineDataConnector "${DC_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineDataConnector "${DC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create dataconnector "${DATACONNECTOR_URL}" 200

# Compare spec fields against cloud response
WANT_DATASOURCE="$(jq -r '.spec.dataConnector.dataSource // empty' "${SNAP}")"
WANT_REFRESH_INTERVAL="$(jq -r '.spec.dataConnector.refreshInterval // empty' "${SNAP}")"
WANT_INCR_REFRESH_INTERVAL="$(jq -r '.spec.dataConnector.incrementalRefreshInterval // empty' "${SNAP}")"
WANT_AUTORUN_DISABLED="$(jq -r '(.spec.dataConnector.autoRunDisabled // false) | tostring' "${SNAP}")"
WANT_INCR_SYNC_DISABLED="$(jq -r '(.spec.dataConnector.incrementalSyncDisabled // false) | tostring' "${SNAP}")"
WANT_TAG="$(jq -r '.spec.dataConnector.tag // empty' "${SNAP}")"
WANT_TENANT_ID="$(jq -r '.spec.dataConnector.params.tenant_id // empty' "${SNAP}")"
WANT_CONNECTOR_MODE="$(jq -r '.spec.dataConnector.connectorModes[0] // empty' "${SNAP}")"

if [[ -n "${WANT_DATASOURCE}" ]]; then
  mv_expect_jq create "cloud dataSource matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.dataSource' "${WANT_DATASOURCE}"
fi
if [[ -n "${WANT_REFRESH_INTERVAL}" ]]; then
  mv_expect_jq create "cloud refreshInterval matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.refreshInterval' "${WANT_REFRESH_INTERVAL}"
fi
if [[ -n "${WANT_INCR_REFRESH_INTERVAL}" ]]; then
  mv_expect_jq create "cloud incrementalRefreshInterval matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.incrementalRefreshInterval' "${WANT_INCR_REFRESH_INTERVAL}"
fi
mv_expect_jq create "cloud autoRunDisabled matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '(.autoRunDisabled // false) | tostring' "${WANT_AUTORUN_DISABLED}"
mv_expect_jq create "cloud incrementalSyncDisabled matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '(.incrementalSyncDisabled // false) | tostring' "${WANT_INCR_SYNC_DISABLED}"
if [[ -n "${WANT_TAG}" ]]; then
  mv_expect_jq create "cloud tag matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.tag' "${WANT_TAG}"
fi
if [[ -n "${WANT_TENANT_ID}" ]]; then
  mv_expect_jq create "cloud params.tenant_id matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.params.tenant_id' "${WANT_TENANT_ID}"
fi
if [[ -n "${WANT_CONNECTOR_MODE}" ]]; then
  mv_expect_jq create "cloud connectorModes matches spec" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.connectorModes[0]' "${WANT_CONNECTOR_MODE}"
fi
mv_expect_jq create "cloud state is ACTIVE" "${MV_RUN_DIR}/cloud/create-dataconnector.json" '.state' "ACTIVE"

EXPECTED_SUFFIX="collections/${COLLECTION_ID}/dataConnector"
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-dataconnector.json")"
if [[ "${GOT_NAME}" == *"${EXPECTED_SUFFIX}" ]]; then
  mv_record create "cloud resource name ends with expected collection/dataConnector ID" PASS cloud/create-dataconnector.json "${GOT_NAME}"
else
  mv_record create "cloud resource name ends with expected collection/dataConnector ID" FAIL cloud/create-dataconnector.json "want *${EXPECTED_SUFFIX}, got ${GOT_NAME}"
fi

# Note on gcloud CLI support:
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine data connector; verified via REST"

# Functional checks: Collection IAM policy access
if [[ "${FUNCTIONAL}" == "1" ]]; then
  IAM_CODE="$(mv_rest create get-iampolicy-collection GET "${COLLECTION_URL}:getIamPolicy")"
  mv_expect_http create "REST GET getIamPolicy on collection returns 200" 200 "${IAM_CODE}" "cloud/create-get-iampolicy-collection.json"
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DiscoveryEngineDataConnector "${DC_K8S}" 300
SNAP="$(mv_snapshot update DiscoveryEngineDataConnector "${DC_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update dataconnector "${DATACONNECTOR_URL}" 200

# Verify changed fields
WANT_UPDATED_REFRESH_INTERVAL="$(jq -r '.spec.dataConnector.refreshInterval // empty' "${SNAP}")"
if [[ -n "${WANT_UPDATED_REFRESH_INTERVAL}" ]]; then
  mv_expect_jq update "cloud refreshInterval updated to new spec" "${MV_RUN_DIR}/cloud/update-dataconnector.json" '.refreshInterval' "${WANT_UPDATED_REFRESH_INTERVAL}"
fi

# Verify unchanged fields
if [[ -n "${WANT_DATASOURCE}" ]]; then
  mv_expect_jq update "cloud dataSource unchanged" "${MV_RUN_DIR}/cloud/update-dataconnector.json" '.dataSource' "${WANT_DATASOURCE}"
fi
if [[ -n "${WANT_INCR_REFRESH_INTERVAL}" ]]; then
  mv_expect_jq update "cloud incrementalRefreshInterval unchanged" "${MV_RUN_DIR}/cloud/update-dataconnector.json" '.incrementalRefreshInterval' "${WANT_INCR_REFRESH_INTERVAL}"
fi

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-dataconnector.json")"
UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-dataconnector.json")"
mv_expect_eq update "createTime preserved across update (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-dataconnector.json

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineDataConnector "${DC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineDataConnector "${DC_K8S}" 300
mv_wait_http delete dataconnector-gone "${DATACONNECTOR_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  DEL_IAM_CODE="$(mv_rest delete get-iampolicy-collection GET "${COLLECTION_URL}:getIamPolicy")"
  mv_expect_http delete "REST GET getIamPolicy on deleted collection returns 404" 404 "${DEL_IAM_CODE}" "cloud/delete-get-iampolicy-collection.json"
fi

# Audit log check:
# Reads Cloud Audit Logs (admin activity) for write calls on the collection / dataConnector resource.
expect_dataconnector_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${COLLECTION_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(jq -r '[.[].protoPayload.methodName | split(".") | last] | join(",")' "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "${out}"
  mv_expect_eq "${phase}" "audit log write calls for ${COLLECTION_ID}" "${want}" "${got}" "${out}"
}

expect_dataconnector_audit delete audit-dataconnector "UpdateDataConnector,DeleteCollection"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  # Teardown dependencies in reverse order if any exist
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
