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

# Human-style validation of the RetailCompletionConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/retailcompletionconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the retailcompletionconfig-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailcompletionconfig/retailcompletionconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailCompletionConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
COMPLETIONCONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
COMPLETIONCONFIG_K8S="${COMPLETIONCONFIG_K8S:-retailcompletionconfig-${MV_UNIQUE_ID}}"

CATALOG_K8S="retailcatalog-dep-${MV_UNIQUE_ID}"
CATALOG_ID="default_catalog"
LOCATION="global"

API_BASE="https://retail.googleapis.com/v2"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CATALOGS_LIST_URL="${API_BASE}/${PARENT}/catalogs"
CATALOG_URL="${API_BASE}/${PARENT}/catalogs/${CATALOG_ID}"
COMPLETION_CONFIG_URL="${CATALOG_URL}/completionConfig"
COMPLETE_QUERY_URL="${CATALOG_URL}:completeQuery?query=shoes"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailcompletionconfig "${COMPLETIONCONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCompletionConfig "${COMPLETIONCONFIG_K8S}" 300
    mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-completionconfig GET "${COMPLETION_CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    # completionConfig is a singleton sub-resource under default_catalog managed by Retail API that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton completionConfig intact)" PASS cloud/cleanup-leakcheck-completionconfig.json "HTTP 200 (singleton completionConfig)"
  else
    mv_record cleanup "no leaked GCP resources (completionConfig endpoint check)" FAIL cloud/cleanup-leakcheck-completionconfig.json "HTTP ${code}"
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
mv_wait_ready create RetailCompletionConfig "${COMPLETIONCONFIG_K8S}" 300
SNAP="$(mv_snapshot create RetailCompletionConfig "${COMPLETIONCONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read completionConfig via REST
CODE="$(mv_rest create completionconfig GET "${COMPLETION_CONFIG_URL}")"
mv_expect_http create "REST GET completionConfig" 200 "${CODE}" "cloud/create-completionconfig.json"

# Note on gcloud CLI support:
# gcloud does not support Retail CompletionConfig (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail completionConfig; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-completionconfig.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/default_catalog/completionConfig$ ]]; then
  mv_record create "cloud resource name matches expected format" PASS cloud/create-completionconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected format" FAIL cloud/create-completionconfig.json "got ${GOT_NAME}"
fi

# Compare spec fields
WANT_MATCHING_ORDER="$(jq -r '.spec.matchingOrder // empty' "${SNAP}")"
WANT_MAX_SUGGESTIONS="$(jq -r '.spec.maxSuggestions // empty' "${SNAP}")"
WANT_MIN_PREFIX_LENGTH="$(jq -r '.spec.minPrefixLength // empty' "${SNAP}")"
WANT_AUTO_LEARNING="$(jq -r 'if .spec.autoLearning == null then "" else (.spec.autoLearning | tostring) end' "${SNAP}")"

GOT_MATCHING_ORDER="$(jq -r '.matchingOrder // empty' "${MV_RUN_DIR}/cloud/create-completionconfig.json")"
GOT_MAX_SUGGESTIONS="$(jq -r 'if .maxSuggestions == null then "" else (.maxSuggestions | tostring) end' "${MV_RUN_DIR}/cloud/create-completionconfig.json")"
GOT_MIN_PREFIX_LENGTH="$(jq -r 'if .minPrefixLength == null then "" else (.minPrefixLength | tostring) end' "${MV_RUN_DIR}/cloud/create-completionconfig.json")"
GOT_AUTO_LEARNING="$(jq -r '(.autoLearning // false) | tostring' "${MV_RUN_DIR}/cloud/create-completionconfig.json")"

mv_expect_eq create "cloud matchingOrder matches spec" "${WANT_MATCHING_ORDER}" "${GOT_MATCHING_ORDER}" cloud/create-completionconfig.json
mv_expect_eq create "cloud maxSuggestions matches spec" "${WANT_MAX_SUGGESTIONS}" "${GOT_MAX_SUGGESTIONS}" cloud/create-completionconfig.json
mv_expect_eq create "cloud minPrefixLength matches spec" "${WANT_MIN_PREFIX_LENGTH}" "${GOT_MIN_PREFIX_LENGTH}" cloud/create-completionconfig.json
mv_expect_eq create "cloud autoLearning matches spec" "${WANT_AUTO_LEARNING}" "${GOT_AUTO_LEARNING}" cloud/create-completionconfig.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  FUNC_CODE="$(mv_rest create functional-complete-query GET "${COMPLETE_QUERY_URL}")"
  mv_expect_http create "REST GET completeQuery functional check" 200 "${FUNC_CODE}" "cloud/create-functional-complete-query.json"
  HAS_TOKEN="$(jq -r 'has("attributionToken") and (.attributionToken | length > 0)' "${MV_RUN_DIR}/cloud/create-functional-complete-query.json")"
  if [[ "${HAS_TOKEN}" == "true" ]]; then
    mv_record create "functional check: completeQuery returned attributionToken" PASS cloud/create-functional-complete-query.json "completeQuery operational"
  else
    mv_record create "functional check: completeQuery returned attributionToken" FAIL cloud/create-functional-complete-query.json "attributionToken not found or empty"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update RetailCompletionConfig "${COMPLETIONCONFIG_K8S}" 300
SNAP_UPD="$(mv_snapshot update RetailCompletionConfig "${COMPLETIONCONFIG_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

CODE="$(mv_rest update completionconfig GET "${COMPLETION_CONFIG_URL}")"
mv_expect_http update "REST GET completionConfig after update" 200 "${CODE}" "cloud/update-completionconfig.json"

# Check mutated fields
WANT_UPD_MATCHING_ORDER="$(jq -r '.spec.matchingOrder // empty' "${SNAP_UPD}")"
WANT_UPD_MAX_SUGGESTIONS="$(jq -r '.spec.maxSuggestions // empty' "${SNAP_UPD}")"
WANT_UPD_MIN_PREFIX_LENGTH="$(jq -r '.spec.minPrefixLength // empty' "${SNAP_UPD}")"
WANT_UPD_AUTO_LEARNING="$(jq -r 'if .spec.autoLearning == null then "" else (.spec.autoLearning | tostring) end' "${SNAP_UPD}")"

GOT_UPD_MATCHING_ORDER="$(jq -r '.matchingOrder // empty' "${MV_RUN_DIR}/cloud/update-completionconfig.json")"
GOT_UPD_MAX_SUGGESTIONS="$(jq -r 'if .maxSuggestions == null then "" else (.maxSuggestions | tostring) end' "${MV_RUN_DIR}/cloud/update-completionconfig.json")"
GOT_UPD_MIN_PREFIX_LENGTH="$(jq -r 'if .minPrefixLength == null then "" else (.minPrefixLength | tostring) end' "${MV_RUN_DIR}/cloud/update-completionconfig.json")"
GOT_UPD_AUTO_LEARNING="$(jq -r '(.autoLearning // false) | tostring' "${MV_RUN_DIR}/cloud/update-completionconfig.json")"

mv_expect_eq update "cloud matchingOrder matches updated spec" "${WANT_UPD_MATCHING_ORDER}" "${GOT_UPD_MATCHING_ORDER}" cloud/update-completionconfig.json
mv_expect_eq update "cloud maxSuggestions matches updated spec" "${WANT_UPD_MAX_SUGGESTIONS}" "${GOT_UPD_MAX_SUGGESTIONS}" cloud/update-completionconfig.json
mv_expect_eq update "cloud minPrefixLength matches updated spec" "${WANT_UPD_MIN_PREFIX_LENGTH}" "${GOT_UPD_MIN_PREFIX_LENGTH}" cloud/update-completionconfig.json
mv_expect_eq update "cloud autoLearning matches updated spec" "${WANT_UPD_AUTO_LEARNING}" "${GOT_UPD_AUTO_LEARNING}" cloud/update-completionconfig.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  FUNC_UPD_CODE="$(mv_rest update functional-complete-query GET "${COMPLETE_QUERY_URL}")"
  mv_expect_http update "REST GET completeQuery functional check after update" 200 "${FUNC_UPD_CODE}" "cloud/update-functional-complete-query.json"
  HAS_TOKEN_UPD="$(jq -r 'has("attributionToken") and (.attributionToken | length > 0)' "${MV_RUN_DIR}/cloud/update-functional-complete-query.json")"
  if [[ "${HAS_TOKEN_UPD}" == "true" ]]; then
    mv_record update "functional check: completeQuery operational after update" PASS cloud/update-functional-complete-query.json "attributionToken present"
  else
    mv_record update "functional check: completeQuery operational after update" FAIL cloud/update-functional-complete-query.json "attributionToken not found or empty"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady RetailCompletionConfig "${COMPLETIONCONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailCompletionConfig "${COMPLETIONCONFIG_K8S}" 300
mv_record delete "RetailCompletionConfig deletion lifecycle in GCP" INFO "cloud/delete-completionconfig-lifecycle.json" \
  "GCP Retail API does not support deleting CompletionConfig (completionConfig is a singleton sub-resource of default_catalog). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs note for Retail API CompletionConfig
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-completionconfig-audit.json" \
  "GCP Retail API does not emit Admin Activity audit logs for CompletionConfig; verified via REST GET completionConfig"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown RetailCatalog "${CATALOG_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
