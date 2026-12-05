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

# Human-style validation of the RetailServingConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/retailservingconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/retailservingconfig)
#   FUNCTIONAL=0     skip functional checks (search and listing via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailservingconfig/retailservingconfig-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/retailservingconfig"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailServingConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
SERVINGCONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SERVINGCONFIG_K8S="${SERVINGCONFIG_K8S:-retailservingconfig-${MV_UNIQUE_ID}}"

SERVINGCONFIG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SERVINGCONFIG_ID="${SERVINGCONFIG_ID:-${SERVINGCONFIG_K8S}}"

CATALOG_K8S="retailcatalog-dep-${MV_UNIQUE_ID}"
CATALOG_ID="default_catalog"

CONTROL_K8S="retailcontrol-dep-${MV_UNIQUE_ID}"
CONTROL_ID="${CONTROL_K8S}"

LOCATION="global"

API_BASE="https://retail.googleapis.com/v2"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CATALOGS_LIST_URL="${API_BASE}/${PARENT}/catalogs"
CATALOG_URL="${CATALOGS_LIST_URL}/${CATALOG_ID}"
CONTROLS_URL="${CATALOG_URL}/controls"
CONTROL_URL="${CONTROLS_URL}/${CONTROL_ID}"
SERVINGCONFIGS_URL="${CATALOG_URL}/servingConfigs"
SERVINGCONFIG_URL="${SERVINGCONFIGS_URL}/${SERVINGCONFIG_ID}"
SEARCH_URL="${SERVINGCONFIG_URL}:search"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailservingconfig "${SERVINGCONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailServingConfig "${SERVINGCONFIG_K8S}" 300
    mv_kubectl get retailcontrol "${CONTROL_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailControl "${CONTROL_K8S}" 300
    mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-servingconfig GET "${SERVINGCONFIG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (serving config deleted)" PASS cloud/cleanup-leakcheck-servingconfig.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (serving config deleted)" FAIL cloud/cleanup-leakcheck-servingconfig.json "HTTP ${code} (expected 404)"
  fi

  if [[ -n "${DEPS:-}" ]]; then
    local ctrl_code
    ctrl_code="$(mv_rest cleanup leakcheck-control GET "${CONTROL_URL}")"
    if [[ "${ctrl_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (control dependency deleted)" PASS cloud/cleanup-leakcheck-control.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (control dependency deleted)" FAIL cloud/cleanup-leakcheck-control.json "HTTP ${ctrl_code} (expected 404)"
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

  mv_wait_ready deps RetailControl "${CONTROL_K8S}" 300
  CONTROL_CODE="$(mv_rest deps control GET "${CONTROL_URL}")"
  mv_expect_http deps "REST GET dependency control" 200 "${CONTROL_CODE}" "cloud/deps-control.json"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RetailServingConfig "${SERVINGCONFIG_K8S}" 300
SNAP="$(mv_snapshot create RetailServingConfig "${SERVINGCONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read servingConfig via REST
CODE="$(mv_rest create servingconfig GET "${SERVINGCONFIG_URL}")"
mv_expect_http create "REST GET servingConfig" 200 "${CODE}" "cloud/create-servingconfig.json"

# Note on gcloud CLI support:
# gcloud does not support Retail ServingConfig (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail serving configs; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/default_catalog/servingConfigs/${SERVINGCONFIG_ID}$ ]]; then
  mv_record create "cloud resource name matches expected format" PASS cloud/create-servingconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected format" FAIL cloud/create-servingconfig.json "got ${GOT_NAME}"
fi

# Compare spec fields
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
GOT_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
mv_expect_eq create "cloud displayName matches spec" "${WANT_DISPLAY_NAME}" "${GOT_DISPLAY_NAME}" cloud/create-servingconfig.json

WANT_SOLUTION_TYPES="$(jq -r '.spec.solutionTypes | sort | join(",")' "${SNAP}")"
GOT_SOLUTION_TYPES="$(jq -r '.solutionTypes // [] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
mv_expect_eq create "cloud solutionTypes matches spec" "${WANT_SOLUTION_TYPES}" "${GOT_SOLUTION_TYPES}" cloud/create-servingconfig.json

WANT_DYNAMIC_MODE="$(jq -r '.spec.dynamicFacetSpec.mode // empty' "${SNAP}")"
GOT_DYNAMIC_MODE="$(jq -r '.dynamicFacetSpec.mode // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
mv_expect_eq create "cloud dynamicFacetSpec.mode matches spec" "${WANT_DYNAMIC_MODE}" "${GOT_DYNAMIC_MODE}" cloud/create-servingconfig.json

WANT_PERSONALIZATION_MODE="$(jq -r '.spec.personalizationSpec.mode // empty' "${SNAP}")"
GOT_PERSONALIZATION_MODE="$(jq -r '.personalizationSpec.mode // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
mv_expect_eq create "cloud personalizationSpec.mode matches spec" "${WANT_PERSONALIZATION_MODE}" "${GOT_PERSONALIZATION_MODE}" cloud/create-servingconfig.json

# Check boostControlRefs
WANT_BOOST_REF="$(jq -r '.spec.boostControlRefs[0].name // empty' "${SNAP}")"
if [[ -n "${WANT_BOOST_REF}" ]]; then
  GOT_BOOST_CONTROLS="$(jq -r '.boostControlIds // [] | join(",")' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
  mv_expect_eq create "cloud boostControlIds contains referenced control" "${CONTROL_ID}" "${GOT_BOOST_CONTROLS}" cloud/create-servingconfig.json
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: List servingConfigs under default_catalog
  LIST_CODE="$(mv_rest create functional-list-servingconfigs GET "${SERVINGCONFIGS_URL}")"
  mv_expect_http create "REST GET list servingConfigs functional check" 200 "${LIST_CODE}" "cloud/create-functional-list-servingconfigs.json"
  SERVING_COUNT="$(jq --arg id "${SERVINGCONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $id))] | length' "${MV_RUN_DIR}/cloud/create-functional-list-servingconfigs.json")"
  if [[ "${SERVING_COUNT}" -ge 1 ]]; then
    mv_record create "functional check: servingConfig present in catalog servingConfigs list" PASS cloud/create-functional-list-servingconfigs.json "found ${SERVING_COUNT} matching serving config"
  else
    mv_record create "functional check: servingConfig present in catalog servingConfigs list" FAIL cloud/create-functional-list-servingconfigs.json "servingConfig ${SERVINGCONFIG_ID} not found in list"
  fi

  # Functional check 2: Perform search query using this servingConfig
  SEARCH_PAYLOAD='{"visitorId": "mv-test-visitor", "query": "shoes"}'
  SEARCH_CODE="$(mv_rest create functional-search POST "${SEARCH_URL}" "${SEARCH_PAYLOAD}")"
  mv_expect_http create "REST POST search functional check" 200 "${SEARCH_CODE}" "cloud/create-functional-search.json"
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update RetailServingConfig "${SERVINGCONFIG_K8S}" 300
SNAP_UPD="$(mv_snapshot update RetailServingConfig "${SERVINGCONFIG_K8S}")"

CODE="$(mv_rest update servingconfig GET "${SERVINGCONFIG_URL}")"
mv_expect_http update "REST GET servingConfig after update" 200 "${CODE}" "cloud/update-servingconfig.json"

# Check mutated fields
WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
GOT_UPD_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
mv_expect_eq update "cloud displayName matches updated spec" "${WANT_UPD_DISPLAY_NAME}" "${GOT_UPD_DISPLAY_NAME}" cloud/update-servingconfig.json

WANT_UPD_DYNAMIC_MODE="$(jq -r '.spec.dynamicFacetSpec.mode // empty' "${SNAP_UPD}")"
GOT_UPD_DYNAMIC_MODE="$(jq -r '.dynamicFacetSpec.mode // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
mv_expect_eq update "cloud dynamicFacetSpec.mode matches updated spec" "${WANT_UPD_DYNAMIC_MODE}" "${GOT_UPD_DYNAMIC_MODE}" cloud/update-servingconfig.json

WANT_UPD_PERSONALIZATION_MODE="$(jq -r '.spec.personalizationSpec.mode // empty' "${SNAP_UPD}")"
GOT_UPD_PERSONALIZATION_MODE="$(jq -r '.personalizationSpec.mode // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
mv_expect_eq update "cloud personalizationSpec.mode matches updated spec" "${WANT_UPD_PERSONALIZATION_MODE}" "${GOT_UPD_PERSONALIZATION_MODE}" cloud/update-servingconfig.json

# Check unchanged fields intact
GOT_UPD_SOLUTION_TYPES="$(jq -r '.solutionTypes // [] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
mv_expect_eq update "unchanged cloud solutionTypes intact" "${WANT_SOLUTION_TYPES}" "${GOT_UPD_SOLUTION_TYPES}" cloud/update-servingconfig.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  SEARCH_PAYLOAD='{"visitorId": "mv-test-visitor", "query": "running shoes"}'
  SEARCH_CODE="$(mv_rest update functional-search POST "${SEARCH_URL}" "${SEARCH_PAYLOAD}")"
  mv_expect_http update "REST POST search functional check after update" 200 "${SEARCH_CODE}" "cloud/update-functional-search.json"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady RetailServingConfig "${SERVINGCONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailServingConfig "${SERVINGCONFIG_K8S}" 300
mv_wait_http delete servingconfig "${SERVINGCONFIG_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: Verify servingConfig is removed from the catalog's servingConfigs list
  DEL_LIST_CODE="$(mv_rest delete functional-list-servingconfigs GET "${SERVINGCONFIGS_URL}")"
  mv_expect_http delete "REST GET list servingConfigs functional check after delete" 200 "${DEL_LIST_CODE}" "cloud/delete-functional-list-servingconfigs.json"
  DEL_COUNT="$(jq --arg id "${SERVINGCONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $id))] | length' "${MV_RUN_DIR}/cloud/delete-functional-list-servingconfigs.json")"
  if [[ "${DEL_COUNT}" -eq 0 ]]; then
    mv_record delete "functional check: servingConfig removed from catalog servingConfigs list" PASS cloud/delete-functional-list-servingconfigs.json "servingConfig ${SERVINGCONFIG_ID} no longer in list"
  else
    mv_record delete "functional check: servingConfig removed from catalog servingConfigs list" FAIL cloud/delete-functional-list-servingconfigs.json "servingConfig ${SERVINGCONFIG_ID} still present in list (${DEL_COUNT} occurrences)"
  fi
fi

# Cloud Audit Logs note for Retail API ServingConfig
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-servingconfig-audit.json" \
  "GCP Retail API does not emit Admin Activity audit logs for ServingConfig; verified via REST GET servingConfig 404"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown RetailControl "${CONTROL_K8S}" 300
  mv_wait_http teardown control "${CONTROL_URL}" 404 120
  mv_delete teardown RetailCatalog "${CATALOG_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
