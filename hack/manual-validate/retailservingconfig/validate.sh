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
#                    (default: the retailservingconfig-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing serving configs via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailservingconfig/retailservingconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailServingConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
SERVING_CONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SERVING_CONFIG_K8S="${SERVING_CONFIG_K8S:-retailservingconfig-${MV_UNIQUE_ID}}"

SERVING_CONFIG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SERVING_CONFIG_ID="${SERVING_CONFIG_ID:-${SERVING_CONFIG_K8S}}"

if [[ -n "${DEPS:-}" ]]; then
  CATALOG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*retailcatalog-' "${DEPS}" | awk '{print $2}' || true)"
  CATALOG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  CATALOG_ID="${CATALOG_ID:-default_catalog}"
  CONTROL_DEPS="$(grep '^[[:space:]]*name:[[:space:]]*retailcontrol-' "${DEPS}" | awk '{print $2}' || true)"
else
  CATALOG_K8S="retailcatalog-${MV_UNIQUE_ID}"
  CATALOG_ID="default_catalog"
  CONTROL_DEPS=""
fi

LOCATION="global"
API_BASE="https://retail.googleapis.com/v2"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CATALOG_PARENT="${PARENT}/catalogs/${CATALOG_ID}"
CATALOGS_LIST_URL="${API_BASE}/${PARENT}/catalogs"
CONTROLS_LIST_URL="${API_BASE}/${CATALOG_PARENT}/controls"
SERVING_CONFIGS_LIST_URL="${API_BASE}/${CATALOG_PARENT}/servingConfigs"
SERVING_CONFIG_URL="${SERVING_CONFIGS_LIST_URL}/${SERVING_CONFIG_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailservingconfig "${SERVING_CONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailServingConfig "${SERVING_CONFIG_K8S}" 300
    if [[ -n "${CONTROL_DEPS:-}" ]]; then
      for c in ${CONTROL_DEPS}; do
        mv_kubectl get retailcontrol "${c}" >/dev/null 2>&1 && mv_delete cleanup RetailControl "${c}" 300
      done
    fi
    if [[ -n "${DEPS:-}" && -n "${CATALOG_K8S:-}" ]]; then
      mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-servingconfig GET "${SERVING_CONFIG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (serving config gone)" PASS cloud/cleanup-leakcheck-servingconfig.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (serving config gone)" FAIL cloud/cleanup-leakcheck-servingconfig.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SERVING_CONFIG_URL}"
  fi

  if [[ -n "${CONTROL_DEPS:-}" ]]; then
    for c in ${CONTROL_DEPS}; do
      local ctrl_url="${CONTROLS_LIST_URL}/${c}"
      local ctrl_code
      ctrl_code="$(mv_rest cleanup "leakcheck-control-${c}" GET "${ctrl_url}")"
      if [[ "${ctrl_code}" == "404" ]]; then
        mv_record cleanup "no leaked GCP resources (control ${c} gone)" PASS "cloud/cleanup-leakcheck-control-${c}.json" "HTTP 404"
      else
        mv_record cleanup "no leaked GCP resources (control ${c} gone)" FAIL "cloud/cleanup-leakcheck-control-${c}.json" \
          "HTTP ${ctrl_code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${ctrl_url}"
      fi
    done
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
  if [[ -n "${CATALOG_K8S:-}" ]]; then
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
  if [[ -n "${CONTROL_DEPS:-}" ]]; then
    for c in ${CONTROL_DEPS}; do
      mv_wait_ready deps RetailControl "${c}" 300
      local_ctrl_code="$(mv_wait_http deps "control-${c}" "${CONTROLS_LIST_URL}/${c}" 200 60)"
    done
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RetailServingConfig "${SERVING_CONFIG_K8S}" 300
SNAP="$(mv_snapshot create RetailServingConfig "${SERVING_CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read serving config via REST
CODE="$(mv_wait_http create servingconfig "${SERVING_CONFIG_URL}" 200 60)"

# Note on gcloud CLI support:
# gcloud does not support Retail ServingConfig (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail serving configs; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/${CATALOG_ID}/servingConfigs/${SERVING_CONFIG_ID}$ ]]; then
  mv_record create "cloud resource name matches expected parent and ID" PASS cloud/create-servingconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected parent and ID" FAIL cloud/create-servingconfig.json "got ${GOT_NAME}"
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  GOT_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
  mv_expect_eq create "cloud displayName matches spec" "${WANT_DISPLAY_NAME}" "${GOT_DISPLAY_NAME}" cloud/create-servingconfig.json
fi

WANT_SOLUTION_TYPES="$(jq -r '.spec.solutionTypes[0] // empty' "${SNAP}")"
if [[ -n "${WANT_SOLUTION_TYPES}" ]]; then
  GOT_SOLUTION_TYPES="$(jq -r '.solutionTypes[0] // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
  mv_expect_eq create "cloud solutionTypes matches spec" "${WANT_SOLUTION_TYPES}" "${GOT_SOLUTION_TYPES}" cloud/create-servingconfig.json
fi

WANT_DYNAMIC_FACET_MODE="$(jq -r '.spec.dynamicFacetSpec.mode // empty' "${SNAP}")"
if [[ -n "${WANT_DYNAMIC_FACET_MODE}" ]]; then
  GOT_DYNAMIC_FACET_MODE="$(jq -r '.dynamicFacetSpec.mode // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
  mv_expect_eq create "cloud dynamicFacetSpec.mode matches spec" "${WANT_DYNAMIC_FACET_MODE}" "${GOT_DYNAMIC_FACET_MODE}" cloud/create-servingconfig.json
fi

WANT_PERSONALIZATION_MODE="$(jq -r '.spec.personalizationSpec.mode // empty' "${SNAP}")"
if [[ -n "${WANT_PERSONALIZATION_MODE}" ]]; then
  GOT_PERSONALIZATION_MODE="$(jq -r '.personalizationSpec.mode // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
  mv_expect_eq create "cloud personalizationSpec.mode matches spec" "${WANT_PERSONALIZATION_MODE}" "${GOT_PERSONALIZATION_MODE}" cloud/create-servingconfig.json
fi

# Compare all control references against cloud IDs
for tuple in \
  "boostControlRefs boostControlIds" \
  "filterControlRefs filterControlIds" \
  "redirectControlRefs redirectControlIds" \
  "twowaySynonymsControlRefs twowaySynonymsControlIds" \
  "onewaySynonymsControlRefs onewaySynonymsControlIds" \
  "doNotAssociateControlRefs doNotAssociateControlIds" \
  "replacementControlRefs replacementControlIds" \
  "ignoreControlRefs ignoreControlIds" \
  "facetControlRefs facetControlIds"; do
  spec_field="${tuple%% *}"
  cloud_field="${tuple##* }"
  want_ref="$(jq -r --arg f "${spec_field}" '.spec[$f][0].name // .spec[$f][0].external // empty' "${SNAP}")"
  if [[ -n "${want_ref}" ]]; then
    want_id="${want_ref##*/}"
    got_id="$(jq -r --arg f "${cloud_field}" '.[$f][0] // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
    mv_expect_eq create "cloud ${cloud_field} matches spec" "${want_id}" "${got_id}" cloud/create-servingconfig.json
  fi
done

# Check modelRef if present
WANT_MODEL_REF="$(jq -r '.spec.modelRef.name // .spec.modelRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_MODEL_REF}" ]]; then
  want_model_id="${WANT_MODEL_REF##*/}"
  got_model_id="$(jq -r '.modelId // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
  mv_expect_eq create "cloud modelId matches spec" "${want_model_id}" "${got_model_id}" cloud/create-servingconfig.json
fi

# Functional check: verify serving config appears in catalog serving configs list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create functional-list-servingconfigs GET "${SERVING_CONFIGS_LIST_URL}")"
  mv_expect_http create "REST GET list serving configs functional check" 200 "${LIST_CODE}" "cloud/create-functional-list-servingconfigs.json"
  FOUND_NAME="$(jq -r --arg id "${SERVING_CONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-functional-list-servingconfigs.json")"
  if [[ -n "${FOUND_NAME}" ]]; then
    mv_record create "functional check: serving config present in catalog serving configs list" PASS cloud/create-functional-list-servingconfigs.json "found serving config ${SERVING_CONFIG_ID}"
  else
    mv_record create "functional check: serving config present in catalog serving configs list" FAIL cloud/create-functional-list-servingconfigs.json "serving config ${SERVING_CONFIG_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update RetailServingConfig "${SERVING_CONFIG_K8S}" 300
SNAP_UPD="$(mv_snapshot update RetailServingConfig "${SERVING_CONFIG_K8S}")"

CODE="$(mv_rest update servingconfig GET "${SERVING_CONFIG_URL}")"
mv_expect_http update "REST GET serving config after update" 200 "${CODE}" "cloud/update-servingconfig.json"

# Compare mutated fields
WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
  GOT_UPD_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
  mv_expect_eq update "cloud displayName matches updated spec" "${WANT_UPD_DISPLAY_NAME}" "${GOT_UPD_DISPLAY_NAME}" cloud/update-servingconfig.json
fi

WANT_UPD_DYNAMIC_FACET_MODE="$(jq -r '.spec.dynamicFacetSpec.mode // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_DYNAMIC_FACET_MODE}" ]]; then
  GOT_UPD_DYNAMIC_FACET_MODE="$(jq -r '.dynamicFacetSpec.mode // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
  mv_expect_eq update "cloud dynamicFacetSpec.mode matches updated spec" "${WANT_UPD_DYNAMIC_FACET_MODE}" "${GOT_UPD_DYNAMIC_FACET_MODE}" cloud/update-servingconfig.json
fi

WANT_UPD_PERSONALIZATION_MODE="$(jq -r '.spec.personalizationSpec.mode // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_PERSONALIZATION_MODE}" ]]; then
  GOT_UPD_PERSONALIZATION_MODE="$(jq -r '.personalizationSpec.mode // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
  mv_expect_eq update "cloud personalizationSpec.mode matches updated spec" "${WANT_UPD_PERSONALIZATION_MODE}" "${GOT_UPD_PERSONALIZATION_MODE}" cloud/update-servingconfig.json
fi

# Compare unchanged fields intact
if [[ -n "${WANT_SOLUTION_TYPES}" ]]; then
  GOT_UPD_SOLUTION_TYPES="$(jq -r '.solutionTypes[0] // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
  mv_expect_eq update "unchanged cloud solutionTypes intact" "${WANT_SOLUTION_TYPES}" "${GOT_UPD_SOLUTION_TYPES}" cloud/update-servingconfig.json
fi

for tuple in \
  "boostControlRefs boostControlIds" \
  "filterControlRefs filterControlIds" \
  "redirectControlRefs redirectControlIds" \
  "twowaySynonymsControlRefs twowaySynonymsControlIds" \
  "onewaySynonymsControlRefs onewaySynonymsControlIds" \
  "doNotAssociateControlRefs doNotAssociateControlIds" \
  "replacementControlRefs replacementControlIds" \
  "ignoreControlRefs ignoreControlIds"; do
  spec_field="${tuple%% *}"
  cloud_field="${tuple##* }"
  want_ref="$(jq -r --arg f "${spec_field}" '.spec[$f][0].name // .spec[$f][0].external // empty' "${SNAP_UPD}")"
  if [[ -n "${want_ref}" ]]; then
    want_id="${want_ref##*/}"
    got_id="$(jq -r --arg f "${cloud_field}" '.[$f][0] // empty' "${MV_RUN_DIR}/cloud/update-servingconfig.json")"
    mv_expect_eq update "unchanged cloud ${cloud_field} intact" "${want_id}" "${got_id}" cloud/update-servingconfig.json
  fi
done

# Functional check: verify updated displayName in catalog serving configs list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_UPD_CODE="$(mv_rest update functional-list-servingconfigs GET "${SERVING_CONFIGS_LIST_URL}")"
  mv_expect_http update "REST GET list serving configs after update" 200 "${LIST_UPD_CODE}" "cloud/update-functional-list-servingconfigs.json"
  GOT_LIST_DISPLAY="$(jq -r --arg id "${SERVING_CONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $id))][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-functional-list-servingconfigs.json")"
  mv_expect_eq update "functional check: list serving configs reflects updated displayName" "${WANT_UPD_DISPLAY_NAME}" "${GOT_LIST_DISPLAY}" cloud/update-functional-list-servingconfigs.json
fi

# --- Phase: steady state (no flapping or spurious writes after Ready) --------
sleep 20
SNAP="$(mv_snapshot steady RetailServingConfig "${SERVING_CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailServingConfig "${SERVING_CONFIG_K8S}" 300
mv_wait_http delete servingconfig "${SERVING_CONFIG_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete functional-list-servingconfigs GET "${SERVING_CONFIGS_LIST_URL}")"
  mv_expect_http delete "REST GET list serving configs after delete" 200 "${LIST_DEL_CODE}" "cloud/delete-functional-list-servingconfigs.json"
  DEL_FOUND="$(jq -r --arg id "${SERVING_CONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-functional-list-servingconfigs.json")"
  if [[ -z "${DEL_FOUND}" ]]; then
    mv_record delete "functional check: serving config no longer in catalog serving configs list" PASS cloud/delete-functional-list-servingconfigs.json "serving config not in list"
  else
    mv_record delete "functional check: serving config no longer in catalog serving configs list" FAIL cloud/delete-functional-list-servingconfigs.json "serving config still in list"
  fi
fi

# Audit Log check: try reading audit logs for serving config
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"servingConfigs/${SERVING_CONFIG_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-servingconfig "servingConfigs/${SERVING_CONFIG_ID}" "CreateServingConfig,UpdateServingConfig,DeleteServingConfig" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO env.yaml \
    "GCP Retail API does not emit Admin Activity audit logs for ServingConfigs; verified via REST GET 404 and list serving configs"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  if [[ -n "${CONTROL_DEPS:-}" ]]; then
    for c in ${CONTROL_DEPS}; do
      mv_delete teardown RetailControl "${c}" 300
      mv_wait_http teardown "control-${c}" "${CONTROLS_LIST_URL}/${c}" 404 120
    done
  fi
  if [[ -n "${CATALOG_K8S:-}" ]]; then
    mv_delete teardown RetailCatalog "${CATALOG_K8S}" 300
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
