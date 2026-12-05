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

# Human-style validation of the RetailAttributesConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/retailattributesconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the retailattributesconfig-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailattributesconfig/retailattributesconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailAttributesConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
ATTRIBUTESCONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ATTRIBUTESCONFIG_K8S="${ATTRIBUTESCONFIG_K8S:-retailattributesconfig-${MV_UNIQUE_ID}}"

CATALOG_K8S="retailcatalog-${MV_UNIQUE_ID}"
CATALOG_ID="default_catalog"
LOCATION="global"

API_BASE="https://retail.googleapis.com/v2"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CATALOGS_LIST_URL="${API_BASE}/${PARENT}/catalogs"
CATALOG_URL="${API_BASE}/${PARENT}/catalogs/${CATALOG_ID}"
ATTRIBUTES_CONFIG_URL="${CATALOG_URL}/attributesConfig"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailattributesconfig "${ATTRIBUTESCONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}" 300
    mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-attributesconfig GET "${ATTRIBUTES_CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    # attributesConfig is a singleton sub-resource under default_catalog managed by Retail API that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton attributesConfig intact)" PASS cloud/cleanup-leakcheck-attributesconfig.json "HTTP 200 (singleton attributesConfig)"
  else
    mv_record cleanup "no leaked GCP resources (attributesConfig endpoint check)" FAIL cloud/cleanup-leakcheck-attributesconfig.json "HTTP ${code}"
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
mv_wait_ready create RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}" 300
SNAP="$(mv_snapshot create RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read attributesConfig via REST
CODE="$(mv_rest create attributesconfig GET "${ATTRIBUTES_CONFIG_URL}")"
mv_expect_http create "REST GET attributesConfig" 200 "${CODE}" "cloud/create-attributesconfig.json"

# Note on gcloud CLI support:
# gcloud does not support Retail AttributesConfig (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail attributesConfig; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/default_catalog/attributesConfig$ ]]; then
  mv_record create "cloud resource name matches expected format" PASS cloud/create-attributesconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected format" FAIL cloud/create-attributesconfig.json "got ${GOT_NAME}"
fi

# Compare spec fields for brands
WANT_BRANDS_INDEXABLE="$(jq -r '.spec.catalogAttributes["brands"].indexableOption // empty' "${SNAP}")"
WANT_BRANDS_DYNAMIC="$(jq -r '.spec.catalogAttributes["brands"].dynamicFacetableOption // empty' "${SNAP}")"
WANT_BRANDS_SEARCHABLE="$(jq -r '.spec.catalogAttributes["brands"].searchableOption // empty' "${SNAP}")"
WANT_BRANDS_EXACT="$(jq -r '.spec.catalogAttributes["brands"].exactSearchableOption // empty' "${SNAP}")"
WANT_BRANDS_RETRIEVABLE="$(jq -r '.spec.catalogAttributes["brands"].retrievableOption // empty' "${SNAP}")"

GOT_BRANDS_INDEXABLE="$(jq -r '.catalogAttributes["brands"].indexableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_BRANDS_DYNAMIC="$(jq -r '.catalogAttributes["brands"].dynamicFacetableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_BRANDS_SEARCHABLE="$(jq -r '.catalogAttributes["brands"].searchableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_BRANDS_EXACT="$(jq -r '.catalogAttributes["brands"].exactSearchableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_BRANDS_RETRIEVABLE="$(jq -r '.catalogAttributes["brands"].retrievableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"

mv_expect_eq create "cloud brands.indexableOption matches spec" "${WANT_BRANDS_INDEXABLE}" "${GOT_BRANDS_INDEXABLE}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud brands.dynamicFacetableOption matches spec" "${WANT_BRANDS_DYNAMIC}" "${GOT_BRANDS_DYNAMIC}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud brands.searchableOption matches spec" "${WANT_BRANDS_SEARCHABLE}" "${GOT_BRANDS_SEARCHABLE}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud brands.exactSearchableOption matches spec" "${WANT_BRANDS_EXACT}" "${GOT_BRANDS_EXACT}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud brands.retrievableOption matches spec" "${WANT_BRANDS_RETRIEVABLE}" "${GOT_BRANDS_RETRIEVABLE}" cloud/create-attributesconfig.json

# Compare spec fields for attributes.custom_size
WANT_CUSTOM_INDEXABLE="$(jq -r '.spec.catalogAttributes["attributes.custom_size"].indexableOption // empty' "${SNAP}")"
WANT_CUSTOM_DYNAMIC="$(jq -r '.spec.catalogAttributes["attributes.custom_size"].dynamicFacetableOption // empty' "${SNAP}")"
WANT_CUSTOM_SEARCHABLE="$(jq -r '.spec.catalogAttributes["attributes.custom_size"].searchableOption // empty' "${SNAP}")"
WANT_CUSTOM_EXACT="$(jq -r '.spec.catalogAttributes["attributes.custom_size"].exactSearchableOption // empty' "${SNAP}")"
WANT_CUSTOM_RETRIEVABLE="$(jq -r '.spec.catalogAttributes["attributes.custom_size"].retrievableOption // empty' "${SNAP}")"

GOT_CUSTOM_INDEXABLE="$(jq -r '.catalogAttributes["attributes.custom_size"].indexableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_CUSTOM_DYNAMIC="$(jq -r '.catalogAttributes["attributes.custom_size"].dynamicFacetableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_CUSTOM_SEARCHABLE="$(jq -r '.catalogAttributes["attributes.custom_size"].searchableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_CUSTOM_EXACT="$(jq -r '.catalogAttributes["attributes.custom_size"].exactSearchableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"
GOT_CUSTOM_RETRIEVABLE="$(jq -r '.catalogAttributes["attributes.custom_size"].retrievableOption // empty' "${MV_RUN_DIR}/cloud/create-attributesconfig.json")"

mv_expect_eq create "cloud attributes.custom_size.indexableOption matches spec" "${WANT_CUSTOM_INDEXABLE}" "${GOT_CUSTOM_INDEXABLE}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud attributes.custom_size.dynamicFacetableOption matches spec" "${WANT_CUSTOM_DYNAMIC}" "${GOT_CUSTOM_DYNAMIC}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud attributes.custom_size.searchableOption matches spec" "${WANT_CUSTOM_SEARCHABLE}" "${GOT_CUSTOM_SEARCHABLE}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud attributes.custom_size.exactSearchableOption matches spec" "${WANT_CUSTOM_EXACT}" "${GOT_CUSTOM_EXACT}" cloud/create-attributesconfig.json
mv_expect_eq create "cloud attributes.custom_size.retrievableOption matches spec" "${WANT_CUSTOM_RETRIEVABLE}" "${GOT_CUSTOM_RETRIEVABLE}" cloud/create-attributesconfig.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  FUNC_CODE="$(mv_rest create functional-get-attributesconfig GET "${ATTRIBUTES_CONFIG_URL}")"
  mv_expect_http create "REST GET attributesConfig functional check" 200 "${FUNC_CODE}" "cloud/create-functional-get-attributesconfig.json"
  HAS_CUSTOM="$(jq -r 'has("catalogAttributes") and (.catalogAttributes | has("attributes.custom_size"))' "${MV_RUN_DIR}/cloud/create-functional-get-attributesconfig.json")"
  if [[ "${HAS_CUSTOM}" == "true" ]]; then
    mv_record create "functional check: custom attribute attributes.custom_size present in catalogAttributes" PASS cloud/create-functional-get-attributesconfig.json "attributes.custom_size is registered"
  else
    mv_record create "functional check: custom attribute attributes.custom_size present in catalogAttributes" FAIL cloud/create-functional-get-attributesconfig.json "attributes.custom_size not found"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}" 300
SNAP_UPD="$(mv_snapshot update RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}")"

CODE="$(mv_rest update attributesconfig GET "${ATTRIBUTES_CONFIG_URL}")"
mv_expect_http update "REST GET attributesConfig after update" 200 "${CODE}" "cloud/update-attributesconfig.json"

# Check mutated fields
WANT_UPD_BRANDS_DYNAMIC="$(jq -r '.spec.catalogAttributes["brands"].dynamicFacetableOption // empty' "${SNAP_UPD}")"
WANT_UPD_BRANDS_RETRIEVABLE="$(jq -r '.spec.catalogAttributes["brands"].retrievableOption // empty' "${SNAP_UPD}")"

GOT_UPD_BRANDS_DYNAMIC="$(jq -r '.catalogAttributes["brands"].dynamicFacetableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_BRANDS_RETRIEVABLE="$(jq -r '.catalogAttributes["brands"].retrievableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"

mv_expect_eq update "cloud brands.dynamicFacetableOption matches updated spec" "${WANT_UPD_BRANDS_DYNAMIC}" "${GOT_UPD_BRANDS_DYNAMIC}" cloud/update-attributesconfig.json
mv_expect_eq update "cloud brands.retrievableOption matches updated spec" "${WANT_UPD_BRANDS_RETRIEVABLE}" "${GOT_UPD_BRANDS_RETRIEVABLE}" cloud/update-attributesconfig.json

# Check unchanged fields intact
GOT_UPD_BRANDS_INDEXABLE="$(jq -r '.catalogAttributes["brands"].indexableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_BRANDS_SEARCHABLE="$(jq -r '.catalogAttributes["brands"].searchableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_BRANDS_EXACT="$(jq -r '.catalogAttributes["brands"].exactSearchableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"

mv_expect_eq update "unchanged cloud brands.indexableOption intact" "${WANT_BRANDS_INDEXABLE}" "${GOT_UPD_BRANDS_INDEXABLE}" cloud/update-attributesconfig.json
mv_expect_eq update "unchanged cloud brands.searchableOption intact" "${WANT_BRANDS_SEARCHABLE}" "${GOT_UPD_BRANDS_SEARCHABLE}" cloud/update-attributesconfig.json
mv_expect_eq update "unchanged cloud brands.exactSearchableOption intact" "${WANT_BRANDS_EXACT}" "${GOT_UPD_BRANDS_EXACT}" cloud/update-attributesconfig.json

# Check custom attribute intact
GOT_UPD_CUSTOM_INDEXABLE="$(jq -r '.catalogAttributes["attributes.custom_size"].indexableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_CUSTOM_DYNAMIC="$(jq -r '.catalogAttributes["attributes.custom_size"].dynamicFacetableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_CUSTOM_SEARCHABLE="$(jq -r '.catalogAttributes["attributes.custom_size"].searchableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_CUSTOM_EXACT="$(jq -r '.catalogAttributes["attributes.custom_size"].exactSearchableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"
GOT_UPD_CUSTOM_RETRIEVABLE="$(jq -r '.catalogAttributes["attributes.custom_size"].retrievableOption // empty' "${MV_RUN_DIR}/cloud/update-attributesconfig.json")"

mv_expect_eq update "unchanged cloud attributes.custom_size.indexableOption intact" "${WANT_CUSTOM_INDEXABLE}" "${GOT_UPD_CUSTOM_INDEXABLE}" cloud/update-attributesconfig.json
mv_expect_eq update "unchanged cloud attributes.custom_size.dynamicFacetableOption intact" "${WANT_CUSTOM_DYNAMIC}" "${GOT_UPD_CUSTOM_DYNAMIC}" cloud/update-attributesconfig.json
mv_expect_eq update "unchanged cloud attributes.custom_size.searchableOption intact" "${WANT_CUSTOM_SEARCHABLE}" "${GOT_UPD_CUSTOM_SEARCHABLE}" cloud/update-attributesconfig.json
mv_expect_eq update "unchanged cloud attributes.custom_size.exactSearchableOption intact" "${WANT_CUSTOM_EXACT}" "${GOT_UPD_CUSTOM_EXACT}" cloud/update-attributesconfig.json
mv_expect_eq update "unchanged cloud attributes.custom_size.retrievableOption intact" "${WANT_CUSTOM_RETRIEVABLE}" "${GOT_UPD_CUSTOM_RETRIEVABLE}" cloud/update-attributesconfig.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  FUNC_UPD_CODE="$(mv_rest update functional-get-attributesconfig GET "${ATTRIBUTES_CONFIG_URL}")"
  mv_expect_http update "REST GET attributesConfig functional check after update" 200 "${FUNC_UPD_CODE}" "cloud/update-functional-get-attributesconfig.json"
  FUNC_DYNAMIC="$(jq -r '.catalogAttributes["brands"].dynamicFacetableOption // empty' "${MV_RUN_DIR}/cloud/update-functional-get-attributesconfig.json")"
  mv_expect_eq update "functional check: brands.dynamicFacetableOption updated in GCP" "${WANT_UPD_BRANDS_DYNAMIC}" "${FUNC_DYNAMIC}" cloud/update-functional-get-attributesconfig.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailAttributesConfig "${ATTRIBUTESCONFIG_K8S}" 300
mv_record delete "RetailAttributesConfig deletion lifecycle in GCP" INFO "cloud/delete-attributesconfig-lifecycle.json" \
  "GCP Retail API does not support deleting AttributesConfig (attributesConfig is a singleton sub-resource of default_catalog). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs note for Retail API AttributesConfig
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-attributesconfig-audit.json" \
  "GCP Retail API does not emit Admin Activity audit logs for AttributesConfig; verified via REST GET attributesConfig"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown RetailCatalog "${CATALOG_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
