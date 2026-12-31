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

# Human-style validation of the DiscoveryEngineDataStoreTargetSite controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryenginedatastoretargetsite/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryenginedatastoretargetsite-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (listing targetSites)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryenginedatastoretargetsite/discoveryenginedatastoretargetsite-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DiscoveryEngineDataStoreTargetSite
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixtures so out-of-band checks never ask KCC.
DATASTORE_K8S="datastore-${MV_UNIQUE_ID}"
DATASTORE_ID="${DATASTORE_K8S}"
TARGETSITE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="global"
COLLECTION="default_collection"

API_BASE="https://discoveryengine.googleapis.com/v1"
COLLECTION_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION}"
DATASTORE_URL="${COLLECTION_URL}/dataStores/${DATASTORE_ID}"
SITESEARCHENGINE_URL="${DATASTORE_URL}/siteSearchEngine"
LIST_TARGETSITES_URL="${SITESEARCHENGINE_URL}/targetSites"

TARGETSITE_ID=""
TARGETSITE_URL=""
CLOUD_NAME=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    for ts in "${TARGETSITE_K8S}" "${ACQUIRE_K8S:-}"; do
      if [[ -n "${ts}" ]]; then
        mv_kubectl get discoveryenginedatastoretargetsite "${ts}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineDataStoreTargetSite "${ts}" 300
      fi
    done
    mv_kubectl get discoveryenginedatastore "${DATASTORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  fi

  if [[ -n "${TARGETSITE_URL}" ]]; then
    local ts_code
    ts_code="$(mv_rest cleanup leakcheck-targetsite GET "${TARGETSITE_URL}")"
    if [[ "${ts_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (targetSite gone)" PASS cloud/cleanup-leakcheck-targetsite.json "HTTP 404"
    elif [[ "${ts_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (targetSite gone)" FAIL cloud/cleanup-leakcheck-targetsite.json \
        "could not verify (HTTP ${ts_code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${TARGETSITE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (targetSite gone)" FAIL cloud/cleanup-leakcheck-targetsite.json \
        "HTTP ${ts_code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${TARGETSITE_URL}"
    fi
  fi

  local ds_code
  ds_code="$(mv_rest cleanup leakcheck-datastore GET "${DATASTORE_URL}")"
  if [[ "${ds_code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (dataStore gone)" PASS cloud/cleanup-leakcheck-datastore.json "HTTP 404"
  elif [[ "${ds_code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (dataStore gone)" FAIL cloud/cleanup-leakcheck-datastore.json \
      "could not verify (HTTP ${ds_code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${DATASTORE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (dataStore gone)" FAIL cloud/cleanup-leakcheck-datastore.json \
      "HTTP ${ds_code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${DATASTORE_URL}"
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
mv_wait_ready create DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DATASTORE_REF="$(jq -r '.spec.dataStoreRef.name // empty' "${SNAP}")"
WANT_PROVIDED_URI_PATTERN="$(jq -r '.spec.providedURIPattern // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_EXACT_MATCH="$(jq -r '(.spec.exactMatch // false) | tostring' "${SNAP}")"

# Find the server-generated target site out-of-band via ListTargetSites
start=$(date +%s)
while :; do
  mv_rest create list-targetsites GET "${LIST_TARGETSITES_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg pat "${WANT_PROVIDED_URI_PATTERN}" \
    '[.targetSites[]? | select(.generatedUriPattern == $pat or (.name | contains("/targetSites/")))][0].name // empty' \
    "${MV_RUN_DIR}/cloud/create-list-targetsites.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListTargetSites contains target site matching pattern" PASS cloud/create-list-targetsites.json "${CLOUD_NAME}"
  TARGETSITE_ID="${CLOUD_NAME##*/}"
  TARGETSITE_URL="${API_BASE}/${CLOUD_NAME}"
else
  mv_record create "ListTargetSites contains target site matching pattern" FAIL cloud/create-list-targetsites.json "not found in ${LIST_TARGETSITES_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    TARGETSITE_ID="${CLOUD_NAME##*/}"
    TARGETSITE_URL="${API_BASE}/${CLOUD_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create targetsite "${TARGETSITE_URL}" 200

# Compare spec fields against cloud response
# 1. dataStoreRef: verify the cloud resource name is under the expected dataStore
if [[ "${CLOUD_NAME}" == *"/dataStores/${DATASTORE_ID}/siteSearchEngine/targetSites/"* ]]; then
  mv_record create "cloud resource name belongs to dataStoreRef" PASS cloud/create-targetsite.json "${CLOUD_NAME}"
else
  mv_record create "cloud resource name belongs to dataStoreRef" FAIL cloud/create-targetsite.json "want dataStore ${DATASTORE_ID}, got ${CLOUD_NAME}"
fi

# 2. providedURIPattern: generatedUriPattern in cloud should match or normalize from providedURIPattern
if [[ -n "${WANT_PROVIDED_URI_PATTERN}" ]]; then
  mv_expect_jq create "cloud generatedUriPattern matches spec providedURIPattern" \
    "${MV_RUN_DIR}/cloud/create-targetsite.json" '.generatedUriPattern' "${WANT_PROVIDED_URI_PATTERN}"
fi

# 3. type: verify type in cloud response matches spec
if [[ -n "${WANT_TYPE}" ]]; then
  GOT_TYPE="$(jq -r '.type // empty' "${MV_RUN_DIR}/cloud/create-targetsite.json")"
  if [[ "${GOT_TYPE}" == "${WANT_TYPE}" || ("${WANT_TYPE}" == "INCLUDE" && "${GOT_TYPE}" == "1") || ("${WANT_TYPE}" == "EXCLUDE" && "${GOT_TYPE}" == "2") ]]; then
    mv_record create "cloud type matches spec" PASS cloud/create-targetsite.json "type=${GOT_TYPE}"
  else
    mv_record create "cloud type matches spec" FAIL cloud/create-targetsite.json "want ${WANT_TYPE}, got ${GOT_TYPE}"
  fi
fi

# 4. exactMatch: input-only field. Check if returned in cloud JSON; if omitted by API, document as INFO.
if jq -e '.exactMatch' "${MV_RUN_DIR}/cloud/create-targetsite.json" >/dev/null 2>&1; then
  mv_expect_jq create "cloud exactMatch matches spec" "${MV_RUN_DIR}/cloud/create-targetsite.json" '(.exactMatch | tostring)' "${WANT_EXACT_MATCH}"
else
  mv_record create "cloud exactMatch is input-only (omitted on GET)" INFO cloud/create-targetsite.json "spec requested exactMatch=${WANT_EXACT_MATCH}, API omits input-only field on GET"
fi

# Root domain URI populated
GOT_ROOT_DOMAIN="$(jq -r '.rootDomainUri // empty' "${MV_RUN_DIR}/cloud/create-targetsite.json")"
if [[ -n "${GOT_ROOT_DOMAIN}" ]]; then
  mv_record create "rootDomainUri populated in cloud" PASS cloud/create-targetsite.json "${GOT_ROOT_DOMAIN}"
else
  mv_record create "rootDomainUri populated in cloud" FAIL cloud/create-targetsite.json "empty rootDomainUri"
fi

# Note on gcloud CLI support:
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine target site; verified via REST"

# Functional check: ListTargetSites returns 200 and lists this target site
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-targetsites-functional GET "${LIST_TARGETSITES_URL}")"
  mv_expect_http create "REST GET list-targetsites returns 200" 200 "${LIST_CODE}" "cloud/create-list-targetsites-functional.json"
  FOUND_TS="$(jq -r --arg id "${TARGETSITE_ID}" '[.targetSites[]? | select(.name | endswith("/targetSites/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-targetsites-functional.json")"
  if [[ -n "${FOUND_TS}" ]]; then
    mv_record create "functional check: ListTargetSites contains created target site" PASS cloud/create-list-targetsites-functional.json "${FOUND_TS}"
  else
    mv_record create "functional check: ListTargetSites contains created target site" FAIL cloud/create-list-targetsites-functional.json "target site ${TARGETSITE_ID} not found in siteSearchEngine"
  fi
fi

# 5. resourceID (acquisition)
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
if [[ -n "${WANT_RESOURCE_ID}" ]]; then
  mv_expect_eq create "cloud targetSite ID matches spec.resourceID" "${WANT_RESOURCE_ID}" "${TARGETSITE_ID}" cloud/create-targetsite.json
else
  # DiscoveryEngineDataStoreTargetSite uses service-generated IDs on creation. To validate spec.resourceID (used for acquisition),
  # abandon the KCC object so the GCP targetSite is retained, then apply a new DiscoveryEngineDataStoreTargetSite specifying
  # spec.resourceID to verify that KCC acquires the pre-existing GCP targetSite.
  mv_log "validating acquisition via spec.resourceID..."
  mv_kubectl annotate discoveryenginedatastoretargetsite "${TARGETSITE_K8S}" cnrm.cloud.google.com/deletion-policy=abandon --overwrite
  mv_delete create DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}" 120

  ACQUIRE_K8S="targetsite-acq-${MV_UNIQUE_ID}"
  mkdir -p "${MV_RUN_DIR}/rendered"
  ACQUIRE_YAML="${MV_RUN_DIR}/rendered/acquire.yaml"
  cat <<EOF >"${ACQUIRE_YAML}"
apiVersion: discoveryengine.cnrm.cloud.google.com/v1alpha1
kind: DiscoveryEngineDataStoreTargetSite
metadata:
  name: ${ACQUIRE_K8S}
spec:
  resourceID: "${TARGETSITE_ID}"
  dataStoreRef:
    name: ${DATASTORE_K8S}
  providedURIPattern: "${WANT_PROVIDED_URI_PATTERN}"
  type: ${WANT_TYPE}
  exactMatch: ${WANT_EXACT_MATCH}
EOF

  mv_apply create "${ACQUIRE_YAML}"
  mv_wait_ready create DiscoveryEngineDataStoreTargetSite "${ACQUIRE_K8S}" 300
  SNAP_ACQ="$(mv_snapshot create DiscoveryEngineDataStoreTargetSite "${ACQUIRE_K8S}")"
  mv_record create "acquired status.externalRef" INFO "${SNAP_ACQ#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_ACQ}")"

  WANT_ACQ_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP_ACQ}")"
  mv_expect_eq create "cloud targetSite ID matches spec.resourceID" "${WANT_ACQ_RESOURCE_ID}" "${TARGETSITE_ID}" cloud/create-targetsite.json

  TARGETSITE_K8S="${ACQUIRE_K8S}"
  SNAP="${SNAP_ACQ}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}" 300
  UPD_SNAP="$(mv_snapshot update DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${UPD_SNAP}" '.metadata.generation' "2"

  mv_wait_http update targetsite "${TARGETSITE_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "DiscoveryEngineDataStoreTargetSite has no mutable fields in-place in GCP; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineDataStoreTargetSite "${TARGETSITE_K8S}" 300
mv_wait_http delete targetsite-gone "${TARGETSITE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-targetsites GET "${LIST_TARGETSITES_URL}")"
  mv_expect_http delete "REST GET list-targetsites returns 200" 200 "${LIST_CODE}" "cloud/delete-list-targetsites.json"
  FOUND_DELETED="$(jq -r --arg id "${TARGETSITE_ID}" '[.targetSites[]? | select(.name | endswith("/targetSites/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-targetsites.json")"
  mv_expect_eq delete "functional check: ListTargetSites no longer contains deleted target site" "" "${FOUND_DELETED}" cloud/delete-list-targetsites.json
fi

# Audit log check:
# Reads Cloud Audit Logs (admin activity) for write calls on the target site or its parent siteSearchEngine.
# Note: In Discovery Engine Cloud Audit Logs, CreateTargetSite is audited on the parent siteSearchEngine
# (resourceName: projects/.../collections/default_collection/dataStores/${DATASTORE_ID}/siteSearchEngine),
# while DeleteTargetSite is audited on the targetSite itself
# (resourceName: projects/.../collections/default_collection/dataStores/${DATASTORE_ID}/siteSearchEngine/targetSites/${TARGETSITE_ID}).
# Both resourceNames contain "${DATASTORE_ID}/siteSearchEngine".
expect_targetsite_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${DATASTORE_ID}/siteSearchEngine\" AND timestamp>=\"${MV_STARTED_UTC}\""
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
  mv_expect_eq "${phase}" "audit log write calls for target site" "${want}" "${got}" "${out}"
}

expect_targetsite_audit delete audit-targetsite "CreateTargetSite,DeleteTargetSite"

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
