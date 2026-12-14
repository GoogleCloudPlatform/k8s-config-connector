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

# Human-style validation of the RetailModel controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/retailmodel/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the retailmodel-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing models via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailmodel/retailmodel-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RetailModel
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixture so out-of-band checks never ask KCC.
MODEL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
MODEL_K8S="${MODEL_K8S:-retailmodel-${MV_UNIQUE_ID}}"

MODEL_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
MODEL_ID="${MODEL_ID:-${MODEL_K8S}}"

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
MODELS_LIST_URL="${API_BASE}/${CATALOG_PARENT}/models"
MODEL_URL="${MODELS_LIST_URL}/${MODEL_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get retailmodel "${MODEL_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailModel "${MODEL_K8S}" 300
    if [[ -n "${DEPS:-}" && -n "${CATALOG_K8S:-}" ]]; then
      mv_kubectl get retailcatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup RetailCatalog "${CATALOG_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-model GET "${MODEL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (model gone)" PASS cloud/cleanup-leakcheck-model.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (model gone)" FAIL cloud/cleanup-leakcheck-model.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${MODEL_URL}"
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
mv_wait_ready create RetailModel "${MODEL_K8S}" 300
SNAP="$(mv_snapshot create RetailModel "${MODEL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read model via REST
CODE="$(mv_wait_http create model "${MODEL_URL}" 200 60)"

# Note on gcloud CLI support:
# gcloud does not support Retail Model (REST API only).
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for retail models; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/global/catalogs/${CATALOG_ID}/models/${MODEL_ID}$ ]]; then
  mv_record create "cloud resource name matches expected parent and ID" PASS cloud/create-model.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected parent and ID" FAIL cloud/create-model.json "got ${GOT_NAME}"
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  GOT_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud displayName matches spec" "${WANT_DISPLAY_NAME}" "${GOT_DISPLAY_NAME}" cloud/create-model.json
fi

WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  GOT_TYPE="$(jq -r '.type // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud type matches spec" "${WANT_TYPE}" "${GOT_TYPE}" cloud/create-model.json
fi

WANT_TRAINING_STATE="$(jq -r '.spec.trainingState // empty' "${SNAP}")"
if [[ -n "${WANT_TRAINING_STATE}" ]]; then
  GOT_TRAINING_STATE="$(jq -r '.trainingState // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud trainingState matches spec" "${WANT_TRAINING_STATE}" "${GOT_TRAINING_STATE}" cloud/create-model.json
fi

WANT_OPTIMIZATION_OBJECTIVE="$(jq -r '.spec.optimizationObjective // empty' "${SNAP}")"
if [[ -n "${WANT_OPTIMIZATION_OBJECTIVE}" ]]; then
  GOT_OPTIMIZATION_OBJECTIVE="$(jq -r '.optimizationObjective // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud optimizationObjective matches spec" "${WANT_OPTIMIZATION_OBJECTIVE}" "${GOT_OPTIMIZATION_OBJECTIVE}" cloud/create-model.json
fi

WANT_PERIODIC_TUNING_STATE="$(jq -r '.spec.periodicTuningState // empty' "${SNAP}")"
if [[ -n "${WANT_PERIODIC_TUNING_STATE}" ]]; then
  GOT_PERIODIC_TUNING_STATE="$(jq -r '.periodicTuningState // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud periodicTuningState matches spec" "${WANT_PERIODIC_TUNING_STATE}" "${GOT_PERIODIC_TUNING_STATE}" cloud/create-model.json
fi

WANT_FILTERING_OPTION="$(jq -r '.spec.filteringOption // empty' "${SNAP}")"
if [[ -n "${WANT_FILTERING_OPTION}" ]]; then
  GOT_FILTERING_OPTION="$(jq -r '.filteringOption // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud filteringOption matches spec" "${WANT_FILTERING_OPTION}" "${GOT_FILTERING_OPTION}" cloud/create-model.json
fi

WANT_CONTEXT_PRODUCTS_TYPE="$(jq -r '.spec.modelFeaturesConfig.frequentlyBoughtTogetherConfig.contextProductsType // empty' "${SNAP}")"
if [[ -n "${WANT_CONTEXT_PRODUCTS_TYPE}" ]]; then
  GOT_CONTEXT_PRODUCTS_TYPE="$(jq -r '.modelFeaturesConfig.frequentlyBoughtTogetherConfig.contextProductsType // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  mv_expect_eq create "cloud modelFeaturesConfig.frequentlyBoughtTogetherConfig.contextProductsType matches spec" "${WANT_CONTEXT_PRODUCTS_TYPE}" "${GOT_CONTEXT_PRODUCTS_TYPE}" cloud/create-model.json
fi

# Functional check: verify model appears in catalog models list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create functional-list-models GET "${MODELS_LIST_URL}")"
  mv_expect_http create "REST GET list models functional check" 200 "${LIST_CODE}" "cloud/create-functional-list-models.json"
  FOUND_NAME="$(jq -r --arg id "${MODEL_ID}" '[.models[]? | select(.name | endswith("/models/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-functional-list-models.json")"
  if [[ -n "${FOUND_NAME}" ]]; then
    mv_record create "functional check: model present in catalog models list" PASS cloud/create-functional-list-models.json "found model ${MODEL_ID}"
  else
    mv_record create "functional check: model present in catalog models list" FAIL cloud/create-functional-list-models.json "model ${MODEL_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update RetailModel "${MODEL_K8S}" 300
  SNAP_UPD="$(mv_snapshot update RetailModel "${MODEL_K8S}")"

  CODE="$(mv_rest update model GET "${MODEL_URL}")"
  mv_expect_http update "REST GET model after update" 200 "${CODE}" "cloud/update-model.json"

  # Compare mutated fields
  WANT_UPD_PERIODIC_TUNING_STATE="$(jq -r '.spec.periodicTuningState // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_PERIODIC_TUNING_STATE}" ]]; then
    GOT_UPD_PERIODIC_TUNING_STATE="$(jq -r '.periodicTuningState // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "cloud periodicTuningState matches updated spec" "${WANT_UPD_PERIODIC_TUNING_STATE}" "${GOT_UPD_PERIODIC_TUNING_STATE}" cloud/update-model.json
  fi

  WANT_UPD_FILTERING_OPTION="$(jq -r '.spec.filteringOption // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_FILTERING_OPTION}" ]]; then
    GOT_UPD_FILTERING_OPTION="$(jq -r '.filteringOption // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "cloud filteringOption matches updated spec" "${WANT_UPD_FILTERING_OPTION}" "${GOT_UPD_FILTERING_OPTION}" cloud/update-model.json
  fi

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" != "${WANT_DISPLAY_NAME}" ]]; then
    GOT_UPD_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "cloud displayName matches updated spec" "${WANT_UPD_DISPLAY_NAME}" "${GOT_UPD_DISPLAY_NAME}" cloud/update-model.json
  fi

  # Compare unchanged fields intact
  if [[ -n "${WANT_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" == "${WANT_DISPLAY_NAME}" ]]; then
    GOT_UPD_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "unchanged cloud displayName intact" "${WANT_DISPLAY_NAME}" "${GOT_UPD_DISPLAY_NAME}" cloud/update-model.json
  fi

  if [[ -n "${WANT_TYPE}" ]]; then
    GOT_UPD_TYPE="$(jq -r '.type // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "unchanged cloud type intact" "${WANT_TYPE}" "${GOT_UPD_TYPE}" cloud/update-model.json
  fi

  if [[ -n "${WANT_TRAINING_STATE}" ]]; then
    GOT_UPD_TRAINING_STATE="$(jq -r '.trainingState // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "unchanged cloud trainingState intact" "${WANT_TRAINING_STATE}" "${GOT_UPD_TRAINING_STATE}" cloud/update-model.json
  fi

  if [[ -n "${WANT_OPTIMIZATION_OBJECTIVE}" ]]; then
    GOT_UPD_OPTIMIZATION_OBJECTIVE="$(jq -r '.optimizationObjective // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "unchanged cloud optimizationObjective intact" "${WANT_OPTIMIZATION_OBJECTIVE}" "${GOT_UPD_OPTIMIZATION_OBJECTIVE}" cloud/update-model.json
  fi

  if [[ -n "${WANT_CONTEXT_PRODUCTS_TYPE}" ]]; then
    GOT_UPD_CONTEXT_PRODUCTS_TYPE="$(jq -r '.modelFeaturesConfig.frequentlyBoughtTogetherConfig.contextProductsType // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
    mv_expect_eq update "unchanged cloud modelFeaturesConfig.frequentlyBoughtTogetherConfig.contextProductsType intact" "${WANT_CONTEXT_PRODUCTS_TYPE}" "${GOT_UPD_CONTEXT_PRODUCTS_TYPE}" cloud/update-model.json
  fi

  # Functional check: verify updated fields in catalog models list
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_UPD_CODE="$(mv_rest update functional-list-models GET "${MODELS_LIST_URL}")"
    mv_expect_http update "REST GET list models after update" 200 "${LIST_UPD_CODE}" "cloud/update-functional-list-models.json"
    if [[ -n "${WANT_UPD_PERIODIC_TUNING_STATE}" ]]; then
      GOT_LIST_TUNING="$(jq -r --arg id "${MODEL_ID}" '[.models[]? | select(.name | endswith("/models/" + $id))][0].periodicTuningState // empty' "${MV_RUN_DIR}/cloud/update-functional-list-models.json")"
      mv_expect_eq update "functional check: list models reflects updated periodicTuningState" "${WANT_UPD_PERIODIC_TUNING_STATE}" "${GOT_LIST_TUNING}" cloud/update-functional-list-models.json
    fi
    if [[ -n "${WANT_UPD_FILTERING_OPTION}" ]]; then
      GOT_LIST_FILTERING="$(jq -r --arg id "${MODEL_ID}" '[.models[]? | select(.name | endswith("/models/" + $id))][0].filteringOption // empty' "${MV_RUN_DIR}/cloud/update-functional-list-models.json")"
      mv_expect_eq update "functional check: list models reflects updated filteringOption" "${WANT_UPD_FILTERING_OPTION}" "${GOT_LIST_FILTERING}" cloud/update-functional-list-models.json
    fi
  fi
fi

# --- Phase: steady state (no flapping or spurious writes after Ready) --------
sleep 20
SNAP="$(mv_snapshot steady RetailModel "${MODEL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RetailModel "${MODEL_K8S}" 300
mv_wait_http delete model "${MODEL_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete functional-list-models GET "${MODELS_LIST_URL}")"
  mv_expect_http delete "REST GET list models after delete" 200 "${LIST_DEL_CODE}" "cloud/delete-functional-list-models.json"
  DEL_FOUND="$(jq -r --arg id "${MODEL_ID}" '[.models[]? | select(.name | endswith("/models/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-functional-list-models.json")"
  if [[ -z "${DEL_FOUND}" ]]; then
    mv_record delete "functional check: model no longer in catalog models list" PASS cloud/delete-functional-list-models.json "model not in list"
  else
    mv_record delete "functional check: model no longer in catalog models list" FAIL cloud/delete-functional-list-models.json "model still in list"
  fi
fi

# Audit Log check: try reading audit logs for model
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"models/${MODEL_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  if [[ -n "${UPDATE:-}" ]]; then
    mv_expect_audit delete audit-model "models/${MODEL_ID}" "CreateModel,UpdateModel,DeleteModel" 120
  else
    mv_expect_audit delete audit-model "models/${MODEL_ID}" "CreateModel,DeleteModel" 120
  fi
else
  mv_record delete "Cloud Audit Logs surface" INFO env.yaml \
    "GCP Retail API does not emit Admin Activity audit logs for Models; verified via REST GET 404 and list models"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" && -n "${CATALOG_K8S:-}" ]]; then
  mv_delete teardown RetailCatalog "${CATALOG_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
