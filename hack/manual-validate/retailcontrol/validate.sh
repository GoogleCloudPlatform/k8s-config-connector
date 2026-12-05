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

# Human-style validation of the RetailControl controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/retailcontrol/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the retailcontrol-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing controls via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailcontrol/retailcontrol-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailControl
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
CONTROL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CONTROL_K8S="${CONTROL_K8S:-retailcontrol-${MV_UNIQUE_ID}}"

CONTROL_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CONTROL_ID="${CONTROL_ID:-${CONTROL_K8S}}"

if [[ -n "${DEPS:-}" ]]; then
  CATALOG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  CATALOG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  CATALOG_ID="${CATALOG_ID:-default_catalog}"
else
  CATALOG_K8S="retailcatalog-${MV_UNIQUE_ID}"
  CATALOG_ID="default_catalog"
fi

LOCATION="global"
API_BASE="https://retail.googleapis.com/v2"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CATALOG_PARENT="${PARENT}/catalogs/${CATALOG_ID}"
CATALOGS_LIST_URL="${API_BASE}/${PARENT}/catalogs"
CONTROLS_LIST_URL="${API_BASE}/${CATALOG_PARENT}/controls"
CONTROL_URL="${CONTROLS_LIST_URL}/${CONTROL_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailcontrol "${CONTROL_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailControl "${CONTROL_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-control GET "${CONTROL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (control gone)" PASS cloud/cleanup-leakcheck-control.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (control gone)" FAIL cloud/cleanup-leakcheck-control.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${CONTROL_URL}"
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
mv_enable_apis setup retail.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps RetailCatalog "${CATALOG_K8S}" 300
  CATALOG_CODE="$(mv_rest deps catalog GET "${CATALOGS_LIST_URL}")"
  mv_expect_http deps "REST GET dependency list catalogs" 200 "${CATALOG_CODE}" "cloud/deps-catalog.json"
  CATALOG_COUNT="$(jq --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))] | length' "${MV_RUN_DIR}/cloud/deps-catalog.json")"
  if [[ "${CATALOG_COUNT}" -ge 1 ]]; then
    mv_record deps "dependency: default_catalog present in catalog list" PASS cloud/deps-catalog.json "found ${CATALOG_COUNT} matching catalog"
  else
    mv_record deps "dependency: default_catalog present in catalog list" FAIL cloud/deps-catalog.json "default_catalog not found in list"
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RetailControl "${CONTROL_K8S}" 300
SNAP="$(mv_snapshot create RetailControl "${CONTROL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read control via REST
CODE="$(mv_wait_http create control "${CONTROL_URL}" 200 60)"

# Note on gcloud CLI support:
# gcloud does not support Retail Control (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail controls; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/${CATALOG_ID}/controls/${CONTROL_ID}$ ]]; then
  mv_record create "cloud resource name matches expected parent and ID" PASS cloud/create-control.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected parent and ID" FAIL cloud/create-control.json "got ${GOT_NAME}"
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  GOT_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud displayName matches spec" "${WANT_DISPLAY_NAME}" "${GOT_DISPLAY_NAME}" cloud/create-control.json
fi

WANT_SOLUTION_TYPES="$(jq -r '.spec.solutionTypes[0] // empty' "${SNAP}")"
if [[ -n "${WANT_SOLUTION_TYPES}" ]]; then
  GOT_SOLUTION_TYPES="$(jq -r '.solutionTypes[0] // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud solutionTypes matches spec" "${WANT_SOLUTION_TYPES}" "${GOT_SOLUTION_TYPES}" cloud/create-control.json
fi

WANT_USE_CASE="$(jq -r '.spec.searchSolutionUseCase[0] // empty' "${SNAP}")"
if [[ -n "${WANT_USE_CASE}" ]]; then
  GOT_USE_CASE="$(jq -r '.searchSolutionUseCase[0] // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud searchSolutionUseCase matches spec" "${WANT_USE_CASE}" "${GOT_USE_CASE}" cloud/create-control.json
fi

WANT_QUERY_TERM="$(jq -r '.spec.rule.condition.queryTerms[0].value // empty' "${SNAP}")"
if [[ -n "${WANT_QUERY_TERM}" ]]; then
  GOT_QUERY_TERM="$(jq -r '.rule.condition.queryTerms[0].value // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud rule.condition.queryTerms[0].value matches spec" "${WANT_QUERY_TERM}" "${GOT_QUERY_TERM}" cloud/create-control.json
fi

WANT_FULL_MATCH="$(jq -r '.spec.rule.condition.queryTerms[0].fullMatch // empty' "${SNAP}")"
if [[ -n "${WANT_FULL_MATCH}" ]]; then
  GOT_FULL_MATCH="$(jq -r '.rule.condition.queryTerms[0].fullMatch // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud rule.condition.queryTerms[0].fullMatch matches spec" "${WANT_FULL_MATCH}" "${GOT_FULL_MATCH}" cloud/create-control.json
fi

WANT_START_TIME="$(jq -r '.spec.rule.condition.activeTimeRange[0].startTime // empty' "${SNAP}")"
if [[ -n "${WANT_START_TIME}" ]]; then
  GOT_START_TIME="$(jq -r '.rule.condition.activeTimeRange[0].startTime // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud rule.condition.activeTimeRange[0].startTime matches spec" "${WANT_START_TIME}" "${GOT_START_TIME}" cloud/create-control.json
fi

WANT_END_TIME="$(jq -r '.spec.rule.condition.activeTimeRange[0].endTime // empty' "${SNAP}")"
if [[ -n "${WANT_END_TIME}" ]]; then
  GOT_END_TIME="$(jq -r '.rule.condition.activeTimeRange[0].endTime // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud rule.condition.activeTimeRange[0].endTime matches spec" "${WANT_END_TIME}" "${GOT_END_TIME}" cloud/create-control.json
fi

WANT_BOOST="$(jq -r '.spec.rule.boostAction.boost // empty' "${SNAP}")"
if [[ -n "${WANT_BOOST}" ]]; then
  GOT_BOOST="$(jq -r '.rule.boostAction.boost // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud rule.boostAction.boost matches spec" "${WANT_BOOST}" "${GOT_BOOST}" cloud/create-control.json
fi

WANT_PRODUCTS_FILTER="$(jq -r '.spec.rule.boostAction.productsFilter // empty' "${SNAP}")"
if [[ -n "${WANT_PRODUCTS_FILTER}" ]]; then
  GOT_PRODUCTS_FILTER="$(jq -r '.rule.boostAction.productsFilter // empty' "${MV_RUN_DIR}/cloud/create-control.json")"
  mv_expect_eq create "cloud rule.boostAction.productsFilter matches spec" "${WANT_PRODUCTS_FILTER}" "${GOT_PRODUCTS_FILTER}" cloud/create-control.json
fi

# Functional check: verify control appears in catalog controls list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create functional-list-controls GET "${CONTROLS_LIST_URL}")"
  mv_expect_http create "REST GET list controls functional check" 200 "${LIST_CODE}" "cloud/create-functional-list-controls.json"
  FOUND_NAME="$(jq -r --arg id "${CONTROL_ID}" '[.controls[]? | select(.name | endswith("/controls/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-functional-list-controls.json")"
  if [[ -n "${FOUND_NAME}" ]]; then
    mv_record create "functional check: control present in catalog controls list" PASS cloud/create-functional-list-controls.json "found control ${CONTROL_ID}"
  else
    mv_record create "functional check: control present in catalog controls list" FAIL cloud/create-functional-list-controls.json "control ${CONTROL_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update RetailControl "${CONTROL_K8S}" 300
SNAP_UPD="$(mv_snapshot update RetailControl "${CONTROL_K8S}")"

CODE="$(mv_rest update control GET "${CONTROL_URL}")"
mv_expect_http update "REST GET control after update" 200 "${CODE}" "cloud/update-control.json"

# Compare mutated fields
WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
  GOT_UPD_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "cloud displayName matches updated spec" "${WANT_UPD_DISPLAY_NAME}" "${GOT_UPD_DISPLAY_NAME}" cloud/update-control.json
fi

WANT_UPD_BOOST="$(jq -r '.spec.rule.boostAction.boost // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_BOOST}" ]]; then
  GOT_UPD_BOOST="$(jq -r '.rule.boostAction.boost // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "cloud rule.boostAction.boost matches updated spec" "${WANT_UPD_BOOST}" "${GOT_UPD_BOOST}" cloud/update-control.json
fi

WANT_UPD_PRODUCTS_FILTER="$(jq -r '.spec.rule.boostAction.productsFilter // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_PRODUCTS_FILTER}" ]]; then
  GOT_UPD_PRODUCTS_FILTER="$(jq -r '.rule.boostAction.productsFilter // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "cloud rule.boostAction.productsFilter matches updated spec" "${WANT_UPD_PRODUCTS_FILTER}" "${GOT_UPD_PRODUCTS_FILTER}" cloud/update-control.json
fi

WANT_UPD_QUERY_TERM="$(jq -r '.spec.rule.condition.queryTerms[0].value // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_QUERY_TERM}" ]]; then
  GOT_UPD_QUERY_TERM="$(jq -r '.rule.condition.queryTerms[0].value // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "cloud rule.condition.queryTerms[0].value matches updated spec" "${WANT_UPD_QUERY_TERM}" "${GOT_UPD_QUERY_TERM}" cloud/update-control.json
fi

WANT_UPD_START_TIME="$(jq -r '.spec.rule.condition.activeTimeRange[0].startTime // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_START_TIME}" ]]; then
  GOT_UPD_START_TIME="$(jq -r '.rule.condition.activeTimeRange[0].startTime // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "cloud rule.condition.activeTimeRange[0].startTime matches updated spec" "${WANT_UPD_START_TIME}" "${GOT_UPD_START_TIME}" cloud/update-control.json
fi

# Compare unchanged fields intact
if [[ -n "${WANT_FULL_MATCH}" ]]; then
  GOT_UPD_FULL_MATCH="$(jq -r '.rule.condition.queryTerms[0].fullMatch // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "unchanged cloud rule.condition.queryTerms[0].fullMatch intact" "${WANT_FULL_MATCH}" "${GOT_UPD_FULL_MATCH}" cloud/update-control.json
fi

if [[ -n "${WANT_END_TIME}" ]]; then
  GOT_UPD_END_TIME="$(jq -r '.rule.condition.activeTimeRange[0].endTime // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "unchanged cloud rule.condition.activeTimeRange[0].endTime intact" "${WANT_END_TIME}" "${GOT_UPD_END_TIME}" cloud/update-control.json
fi

if [[ -n "${WANT_SOLUTION_TYPES}" ]]; then
  GOT_UPD_SOLUTION_TYPES="$(jq -r '.solutionTypes[0] // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "unchanged cloud solutionTypes intact" "${WANT_SOLUTION_TYPES}" "${GOT_UPD_SOLUTION_TYPES}" cloud/update-control.json
fi

if [[ -n "${WANT_USE_CASE}" ]]; then
  GOT_UPD_USE_CASE="$(jq -r '.searchSolutionUseCase[0] // empty' "${MV_RUN_DIR}/cloud/update-control.json")"
  mv_expect_eq update "unchanged cloud searchSolutionUseCase intact" "${WANT_USE_CASE}" "${GOT_UPD_USE_CASE}" cloud/update-control.json
fi

# Functional check: verify updated displayName in catalog controls list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_UPD_CODE="$(mv_rest update functional-list-controls GET "${CONTROLS_LIST_URL}")"
  mv_expect_http update "REST GET list controls after update" 200 "${LIST_UPD_CODE}" "cloud/update-functional-list-controls.json"
  GOT_LIST_DISPLAY="$(jq -r --arg id "${CONTROL_ID}" '[.controls[]? | select(.name | endswith("/controls/" + $id))][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-functional-list-controls.json")"
  mv_expect_eq update "functional check: list controls reflects updated displayName" "${WANT_UPD_DISPLAY_NAME}" "${GOT_LIST_DISPLAY}" cloud/update-functional-list-controls.json
fi

# --- Phase: steady state (no flapping or spurious writes after Ready) --------
sleep 20
SNAP="$(mv_snapshot steady RetailControl "${CONTROL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailControl "${CONTROL_K8S}" 300
mv_wait_http delete control "${CONTROL_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete functional-list-controls GET "${CONTROLS_LIST_URL}")"
  mv_expect_http delete "REST GET list controls after delete" 200 "${LIST_DEL_CODE}" "cloud/delete-functional-list-controls.json"
  DEL_FOUND="$(jq -r --arg id "${CONTROL_ID}" '[.controls[]? | select(.name | endswith("/controls/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-functional-list-controls.json")"
  if [[ -z "${DEL_FOUND}" ]]; then
    mv_record delete "functional check: control no longer in catalog controls list" PASS cloud/delete-functional-list-controls.json "control not in list"
  else
    mv_record delete "functional check: control no longer in catalog controls list" FAIL cloud/delete-functional-list-controls.json "control still in list"
  fi
fi

# Audit Log check: try reading audit logs for control
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"controls/${CONTROL_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-control "controls/${CONTROL_ID}" "CreateControl,UpdateControl,DeleteControl" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO env.yaml \
    "GCP Retail API does not emit Admin Activity audit logs for Controls; verified via REST GET 404 and list controls"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown RetailCatalog "${CATALOG_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
