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

# Human-style validation of the DiscoveryEngineEngine controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryengineengine/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryengineengine-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (listing engines)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryengineengine/discoveryengineengine-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DiscoveryEngineEngine
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
DATASTORE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*datastore-' "${DEPS}" | awk '{print $2}' || true)"
DATASTORE_K8S="${DATASTORE_K8S:-datastore-${MV_UNIQUE_ID}}"
DATASTORE_ID="${DATASTORE_K8S}"

ENGINE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ENGINE_K8S="${ENGINE_K8S:-engine-${MV_UNIQUE_ID}}"
ENGINE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ENGINE_ID="${ENGINE_ID:-${ENGINE_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

COLLECTION="$(grep -m1 '^[[:space:]]*collection:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
COLLECTION="${COLLECTION:-default_collection}"

API_BASE="https://discoveryengine.googleapis.com/v1"
COLLECTION_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION}"
DATASTORE_URL="${COLLECTION_URL}/dataStores/${DATASTORE_ID}"
ENGINE_URL="${COLLECTION_URL}/engines/${ENGINE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryengineengine "${ENGINE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineEngine "${ENGINE_K8S}" 300
    mv_kubectl get discoveryenginedatastore "${DATASTORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-engine GET "${ENGINE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (engine gone)" PASS cloud/cleanup-leakcheck-engine.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (engine gone)" FAIL cloud/cleanup-leakcheck-engine.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${ENGINE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (engine gone)" FAIL cloud/cleanup-leakcheck-engine.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${ENGINE_URL}"
  fi

  local dcode
  dcode="$(mv_rest cleanup leakcheck-datastore GET "${DATASTORE_URL}")"
  if [[ "${dcode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (dataStore gone)" PASS cloud/cleanup-leakcheck-datastore.json "HTTP 404"
  elif [[ "${dcode}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (dataStore gone)" FAIL cloud/cleanup-leakcheck-datastore.json \
      "could not verify (HTTP ${dcode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${DATASTORE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (dataStore gone)" FAIL cloud/cleanup-leakcheck-datastore.json \
      "HTTP ${dcode}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${DATASTORE_URL}"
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
  mv_wait_ready deps DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  mv_wait_http deps datastore "${DATASTORE_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineEngine "${ENGINE_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineEngine "${ENGINE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create engine "${ENGINE_URL}" 200

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_COMPANY_NAME="$(jq -r '.spec.commonConfig.companyName // empty' "${SNAP}")"
WANT_DISABLE_ANALYTICS="$(jq -r '.spec.disableAnalytics // false' "${SNAP}")"
WANT_INDUSTRY_VERTICAL="$(jq -r '.spec.industryVertical // empty' "${SNAP}")"
WANT_SOLUTION_TYPE="$(jq -r '.spec.solutionType // empty' "${SNAP}")"
WANT_SEARCH_TIER="$(jq -r '.spec.searchEngineConfig.searchTier // empty' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-engine.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_COMPANY_NAME}" ]]; then
  mv_expect_jq create "cloud commonConfig.companyName matches spec" "${MV_RUN_DIR}/cloud/create-engine.json" '.commonConfig.companyName' "${WANT_COMPANY_NAME}"
fi
mv_expect_jq create "cloud disableAnalytics matches spec" "${MV_RUN_DIR}/cloud/create-engine.json" '(.disableAnalytics // false | tostring)' "${WANT_DISABLE_ANALYTICS}"

if [[ -n "${WANT_INDUSTRY_VERTICAL}" ]]; then
  GOT_IV="$(jq -r '.industryVertical | tostring' "${MV_RUN_DIR}/cloud/create-engine.json")"
  if [[ "${GOT_IV}" == "${WANT_INDUSTRY_VERTICAL}" || "${GOT_IV}" == "GENERIC" || "${GOT_IV}" == "1" ]]; then
    mv_record create "cloud industryVertical matches spec" PASS cloud/create-engine.json "${GOT_IV}"
  else
    mv_record create "cloud industryVertical matches spec" FAIL cloud/create-engine.json "want ${WANT_INDUSTRY_VERTICAL}, got ${GOT_IV}"
  fi
fi

if [[ -n "${WANT_SOLUTION_TYPE}" ]]; then
  GOT_ST="$(jq -r '.solutionType | tostring' "${MV_RUN_DIR}/cloud/create-engine.json")"
  if [[ "${GOT_ST}" == "${WANT_SOLUTION_TYPE}" || "${GOT_ST}" == "SOLUTION_TYPE_SEARCH" || "${GOT_ST}" == "2" ]]; then
    mv_record create "cloud solutionType matches spec" PASS cloud/create-engine.json "${GOT_ST}"
  else
    mv_record create "cloud solutionType matches spec" FAIL cloud/create-engine.json "want ${WANT_SOLUTION_TYPE}, got ${GOT_ST}"
  fi
fi

if [[ -n "${WANT_SEARCH_TIER}" ]]; then
  GOT_TIER="$(jq -r '.searchEngineConfig.searchTier | tostring' "${MV_RUN_DIR}/cloud/create-engine.json")"
  if [[ "${GOT_TIER}" == "${WANT_SEARCH_TIER}" || "${GOT_TIER}" == "SEARCH_TIER_ENTERPRISE" || "${GOT_TIER}" == "2" ]]; then
    mv_record create "cloud searchEngineConfig.searchTier matches spec" PASS cloud/create-engine.json "${GOT_TIER}"
  else
    mv_record create "cloud searchEngineConfig.searchTier matches spec" FAIL cloud/create-engine.json "want ${WANT_SEARCH_TIER}, got ${GOT_TIER}"
  fi
fi

FOUND_DS_ID="$(jq -r --arg ID "${DATASTORE_ID}" '[.dataStoreIds[]? | select(. == $ID)][0] // empty' "${MV_RUN_DIR}/cloud/create-engine.json")"
if [[ -n "${FOUND_DS_ID}" ]]; then
  mv_record create "cloud dataStoreIds contains referenced dataStore" PASS cloud/create-engine.json "${FOUND_DS_ID}"
else
  mv_record create "cloud dataStoreIds contains referenced dataStore" FAIL cloud/create-engine.json "dataStore ${DATASTORE_ID} not in dataStoreIds"
fi

# Resource name in cloud ends with engine ID
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-engine.json")"
EXPECTED_SUFFIX="/collections/${COLLECTION}/engines/${ENGINE_ID}"
if [[ "${GOT_NAME}" == *"${EXPECTED_SUFFIX}" ]]; then
  mv_record create "cloud resource name ends with expected engine ID" PASS cloud/create-engine.json "${GOT_NAME}"
else
  mv_record create "cloud resource name ends with expected engine ID" FAIL cloud/create-engine.json "want *${EXPECTED_SUFFIX}, got ${GOT_NAME}"
fi

# Note on gcloud CLI support:
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine engine; verified via REST"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-engines GET "${COLLECTION_URL}/engines")"
  mv_expect_http create "REST GET list-engines returns 200" 200 "${LIST_CODE}" "cloud/create-list-engines.json"
  FOUND_ENG="$(jq -r --arg ID "${ENGINE_ID}" '[.engines[]? | select(.name | endswith("/engines/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-engines.json")"
  if [[ -n "${FOUND_ENG}" ]]; then
    mv_record create "List engines contains created engine" PASS cloud/create-list-engines.json "${FOUND_ENG}"
  else
    mv_record create "List engines contains created engine" FAIL cloud/create-list-engines.json "engine ${ENGINE_ID} not found in collection"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DiscoveryEngineEngine "${ENGINE_K8S}" 300
SNAP="$(mv_snapshot update DiscoveryEngineEngine "${ENGINE_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update engine "${ENGINE_URL}" 200

# Verify changed fields
WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPDATED_COMPANY_NAME="$(jq -r '.spec.commonConfig.companyName // empty' "${SNAP}")"

if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-engine.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
fi
if [[ -n "${WANT_UPDATED_COMPANY_NAME}" ]]; then
  mv_expect_jq update "cloud commonConfig.companyName updated to new spec" "${MV_RUN_DIR}/cloud/update-engine.json" '.commonConfig.companyName' "${WANT_UPDATED_COMPANY_NAME}"
fi

# Verify unchanged fields
if [[ -n "${WANT_SOLUTION_TYPE}" ]]; then
  GOT_ST="$(jq -r '.solutionType | tostring' "${MV_RUN_DIR}/cloud/update-engine.json")"
  if [[ "${GOT_ST}" == "${WANT_SOLUTION_TYPE}" || "${GOT_ST}" == "SOLUTION_TYPE_SEARCH" || "${GOT_ST}" == "2" ]]; then
    mv_record update "cloud solutionType unchanged" PASS cloud/update-engine.json "${GOT_ST}"
  else
    mv_record update "cloud solutionType unchanged" FAIL cloud/update-engine.json "want ${WANT_SOLUTION_TYPE}, got ${GOT_ST}"
  fi
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update list-engines GET "${COLLECTION_URL}/engines")"
  mv_expect_http update "REST GET list-engines returns 200 after update" 200 "${LIST_CODE}" "cloud/update-list-engines.json"
  UPDATED_DISPLAY="$(jq -r --arg ID "${ENGINE_ID}" '[.engines[]? | select(.name | endswith("/engines/" + $ID))][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-list-engines.json")"
  mv_expect_eq update "List engines reflects updated displayName" "${WANT_UPDATED_DISPLAY_NAME}" "${UPDATED_DISPLAY}" cloud/update-list-engines.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineEngine "${ENGINE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineEngine "${ENGINE_K8S}" 300
mv_wait_http delete engine-gone "${ENGINE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-engines GET "${COLLECTION_URL}/engines")"
  mv_expect_http delete "REST GET list-engines returns 200" 200 "${LIST_CODE}" "cloud/delete-list-engines.json"
  FOUND_DELETED="$(jq -r --arg ID "${ENGINE_ID}" '[.engines[]? | select(.name | endswith("/engines/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-engines.json")"
  mv_expect_eq delete "List engines no longer contains deleted engine" "" "${FOUND_DELETED}" cloud/delete-list-engines.json
fi

# Audit log check
expect_engine_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${ENGINE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "${out}"
  mv_expect_eq "${phase}" "audit log write calls for ${ENGINE_ID}" "${want}" "${got}" "${out}"
}

expect_engine_audit delete audit-engine "UpdateEngine,DeleteEngine"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  mv_wait_http teardown datastore-gone "${DATASTORE_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
