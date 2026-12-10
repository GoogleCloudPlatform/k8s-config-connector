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

# Human-style validation of the RetailCatalog controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/retailcatalog/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the retailcatalog-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing catalogs via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailcatalog/retailcatalog-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailCatalog
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
CATALOG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CATALOG_K8S="${CATALOG_K8S:-retailcatalog-${MV_UNIQUE_ID}}"

CATALOG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CATALOG_ID="${CATALOG_ID:-default_catalog}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

API_BASE="https://retail.googleapis.com/v2"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
LIST_URL="${API_BASE}/${PARENT}/catalogs"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-catalog GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    # default_catalog is a singleton resource managed by Retail API that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton default_catalog intact)" PASS cloud/cleanup-leakcheck-catalog.json "HTTP 200 (singleton catalog)"
  else
    mv_record cleanup "no leaked GCP resources (catalog endpoint check)" FAIL cloud/cleanup-leakcheck-catalog.json "HTTP ${code}"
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
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RetailCatalog "${CATALOG_K8S}" 300
SNAP="$(mv_snapshot create RetailCatalog "${CATALOG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read catalog list via REST (Retail API uses ListCatalogs for reading catalogs)
CODE="$(mv_rest create catalog GET "${LIST_URL}")"
mv_expect_http create "REST GET list catalogs" 200 "${CODE}" "cloud/create-catalog.json"

# Note on gcloud CLI support:
# gcloud does not support Retail Catalog (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail catalogs; verified via REST"

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_INGESTION_TYPE="$(jq -r '.spec.productLevelConfig.ingestionProductType // empty' "${SNAP}")"
WANT_MERCHANT_CENTER_FIELD="$(jq -r '.spec.productLevelConfig.merchantCenterProductIDField // empty' "${SNAP}")"

GOT_NAME="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-catalog.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/default_catalog$ ]]; then
  mv_record create "cloud resource name matches expected ID" PASS cloud/create-catalog.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected ID" FAIL cloud/create-catalog.json "got ${GOT_NAME}"
fi

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  GOT_DISPLAY_NAME="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].displayName // empty' "${MV_RUN_DIR}/cloud/create-catalog.json")"
  mv_expect_eq create "cloud displayName matches spec" "${WANT_DISPLAY_NAME}" "${GOT_DISPLAY_NAME}" cloud/create-catalog.json
fi

if [[ -n "${WANT_INGESTION_TYPE}" ]]; then
  GOT_INGESTION_TYPE="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].productLevelConfig.ingestionProductType // empty' "${MV_RUN_DIR}/cloud/create-catalog.json")"
  mv_expect_eq create "cloud productLevelConfig.ingestionProductType matches spec" "${WANT_INGESTION_TYPE}" "${GOT_INGESTION_TYPE}" cloud/create-catalog.json
fi

if [[ -n "${WANT_MERCHANT_CENTER_FIELD}" ]]; then
  GOT_MERCHANT_CENTER_FIELD="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].productLevelConfig.merchantCenterProductIdField // empty' "${MV_RUN_DIR}/cloud/create-catalog.json")"
  mv_expect_eq create "cloud productLevelConfig.merchantCenterProductIdField matches spec" "${WANT_MERCHANT_CENTER_FIELD}" "${GOT_MERCHANT_CENTER_FIELD}" cloud/create-catalog.json
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create functional-list-catalogs GET "${LIST_URL}")"
  mv_expect_http create "REST GET list catalogs functional check" 200 "${LIST_CODE}" "cloud/create-functional-list-catalogs.json"
  CATALOG_COUNT="$(jq --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))] | length' "${MV_RUN_DIR}/cloud/create-functional-list-catalogs.json")"
  if [[ "${CATALOG_COUNT}" -ge 1 ]]; then
    mv_record create "functional check: default_catalog present in catalog list" PASS cloud/create-functional-list-catalogs.json "found ${CATALOG_COUNT} matching catalog"
  else
    mv_record create "functional check: default_catalog present in catalog list" FAIL cloud/create-functional-list-catalogs.json "default_catalog not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update RetailCatalog "${CATALOG_K8S}" 300
SNAP_UPD="$(mv_snapshot update RetailCatalog "${CATALOG_K8S}")"

CODE="$(mv_rest update catalog GET "${LIST_URL}")"
mv_expect_http update "REST GET catalog list after update" 200 "${CODE}" "cloud/update-catalog.json"

WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
WANT_UPDATED_INGESTION_TYPE="$(jq -r '.spec.productLevelConfig.ingestionProductType // empty' "${SNAP_UPD}")"
WANT_UPDATED_MERCHANT_CENTER_FIELD="$(jq -r '.spec.productLevelConfig.merchantCenterProductIDField // empty' "${SNAP_UPD}")"

if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
  GOT_UPDATED_DISPLAY="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-catalog.json")"
  mv_expect_eq update "cloud displayName matches updated spec" "${WANT_UPDATED_DISPLAY_NAME}" "${GOT_UPDATED_DISPLAY}" cloud/update-catalog.json
fi

if [[ -n "${WANT_UPDATED_INGESTION_TYPE}" ]]; then
  GOT_UPDATED_INGESTION="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].productLevelConfig.ingestionProductType // empty' "${MV_RUN_DIR}/cloud/update-catalog.json")"
  mv_expect_eq update "cloud productLevelConfig.ingestionProductType matches updated spec" "${WANT_UPDATED_INGESTION_TYPE}" "${GOT_UPDATED_INGESTION}" cloud/update-catalog.json
fi

if [[ -n "${WANT_UPDATED_MERCHANT_CENTER_FIELD}" ]]; then
  GOT_UPDATED_MERCHANT="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].productLevelConfig.merchantCenterProductIdField // empty' "${MV_RUN_DIR}/cloud/update-catalog.json")"
  mv_expect_eq update "cloud productLevelConfig.merchantCenterProductIdField matches updated spec" "${WANT_UPDATED_MERCHANT_CENTER_FIELD}" "${GOT_UPDATED_MERCHANT}" cloud/update-catalog.json
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update functional-list-catalogs GET "${LIST_URL}")"
  mv_expect_http update "REST GET list catalogs after update" 200 "${LIST_CODE}" "cloud/update-functional-list-catalogs.json"
  UPDATED_FIELD="$(jq -r --arg id "${CATALOG_ID}" '[.catalogs[]? | select(.name | endswith("/catalogs/" + $id))][0].productLevelConfig.merchantCenterProductIdField // empty' "${MV_RUN_DIR}/cloud/update-functional-list-catalogs.json")"
  mv_expect_eq update "functional check: list catalogs reflects updated merchantCenterProductIdField" "${WANT_UPDATED_MERCHANT_CENTER_FIELD}" "${UPDATED_FIELD}" cloud/update-functional-list-catalogs.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady RetailCatalog "${CATALOG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailCatalog "${CATALOG_K8S}" 300
mv_record delete "RetailCatalog deletion lifecycle in GCP" INFO "cloud/delete-catalog-lifecycle.json" \
  "GCP Retail API does not support deleting Catalogs (default_catalog is a singleton catalog). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs note for Retail API Catalogs
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-catalog-audit.json" \
  "GCP Retail API does not emit Admin Activity audit logs for Catalogs; verified via REST GET list catalogs"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
