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

# Human-style validation of the DiscoveryEngineServingConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryengineservingconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/discoveryengineservingconfig)
#   FUNCTIONAL=0     skip the functional checks (listing servingConfigs)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${HERE}/fixtures/discoveryengineservingconfig"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryengineservingconfig/discoveryengineservingconfig-maximal"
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

mv_init DiscoveryEngineServingConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixtures so out-of-band checks never ask KCC.
DATASTORE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*datastore-' "${DEPS}" | awk '{print $2}' || true)"
DATASTORE_K8S="${DATASTORE_K8S:-datastore-${MV_UNIQUE_ID}}"
DATASTORE_ID="${DATASTORE_K8S}"

ENGINE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*engine-' "${DEPS}" | awk '{print $2}' || true)"
ENGINE_K8S="${ENGINE_K8S:-engine-${MV_UNIQUE_ID}}"
ENGINE_ID="${ENGINE_K8S}"

SERVINGCONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SERVINGCONFIG_K8S="${SERVINGCONFIG_K8S:-servingconfig-${MV_UNIQUE_ID}}"
SERVINGCONFIG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SERVINGCONFIG_ID="${SERVINGCONFIG_ID:-${SERVINGCONFIG_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

COLLECTION="default_collection"

API_BASE_V1="https://discoveryengine.googleapis.com/v1"
API_BASE_V1BETA="https://discoveryengine.googleapis.com/v1beta"
COLLECTION_URL="${API_BASE_V1}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION}"
DATASTORE_URL="${COLLECTION_URL}/dataStores/${DATASTORE_ID}"
ENGINE_URL="${COLLECTION_URL}/engines/${ENGINE_ID}"
SERVINGCONFIG_URL="${API_BASE_V1BETA}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION}/engines/${ENGINE_ID}/servingConfigs/${SERVINGCONFIG_ID}"
LIST_SERVINGCONFIGS_URL="${API_BASE_V1BETA}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION}/engines/${ENGINE_ID}/servingConfigs"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryengineservingconfig "${SERVINGCONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}" 300
    mv_kubectl get discoveryengineengine "${ENGINE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineEngine "${ENGINE_K8S}" 300
    mv_kubectl get discoveryenginedatastore "${DATASTORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  fi

  local scode
  scode="$(mv_rest cleanup leakcheck-servingconfig GET "${SERVINGCONFIG_URL}")"
  if [[ "${scode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (servingConfig gone)" PASS cloud/cleanup-leakcheck-servingconfig.json "HTTP 404"
  elif [[ "${scode}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (servingConfig gone)" FAIL cloud/cleanup-leakcheck-servingconfig.json \
      "could not verify (HTTP ${scode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${SERVINGCONFIG_URL}"
  else
    mv_record cleanup "no leaked GCP resources (servingConfig gone)" FAIL cloud/cleanup-leakcheck-servingconfig.json \
      "HTTP ${scode}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${SERVINGCONFIG_URL}"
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
  mv_wait_ready deps DiscoveryEngineEngine "${ENGINE_K8S}" 300
  mv_wait_http deps datastore "${DATASTORE_URL}" 200
  mv_wait_http deps engine "${ENGINE_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create servingconfig "${SERVINGCONFIG_URL}" 200

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_SOLUTION_TYPE="$(jq -r '.spec.solutionType // empty' "${SNAP}")"
WANT_RANKING_EXPRESSION="$(jq -r '.spec.rankingExpression // empty' "${SNAP}")"
WANT_PERSONALIZATION_MODE="$(jq -r '.spec.personalizationSpec.mode // empty' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-servingconfig.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if [[ -n "${WANT_SOLUTION_TYPE}" ]]; then
  mv_expect_jq create "cloud solutionType matches spec" "${MV_RUN_DIR}/cloud/create-servingconfig.json" '.solutionType' "${WANT_SOLUTION_TYPE}"
fi

if [[ -n "${WANT_RANKING_EXPRESSION}" ]]; then
  mv_expect_jq create "cloud rankingExpression matches spec" "${MV_RUN_DIR}/cloud/create-servingconfig.json" '.rankingExpression' "${WANT_RANKING_EXPRESSION}"
fi

if [[ -n "${WANT_PERSONALIZATION_MODE}" ]]; then
  mv_expect_jq create "cloud personalizationSpec.mode matches spec" "${MV_RUN_DIR}/cloud/create-servingconfig.json" '.personalizationSpec.mode' "${WANT_PERSONALIZATION_MODE}"
fi

# Resource name in cloud ends with serving config ID
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-servingconfig.json")"
EXPECTED_SUFFIX="/engines/${ENGINE_ID}/servingConfigs/${SERVINGCONFIG_ID}"
if [[ "${GOT_NAME}" == *"${EXPECTED_SUFFIX}" ]]; then
  mv_record create "cloud resource name ends with expected servingconfig ID" PASS cloud/create-servingconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name ends with expected servingconfig ID" FAIL cloud/create-servingconfig.json "want *${EXPECTED_SUFFIX}, got ${GOT_NAME}"
fi

# Note on gcloud CLI support:
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine servingconfig; verified via REST"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-servingconfigs GET "${LIST_SERVINGCONFIGS_URL}")"
  mv_expect_http create "REST GET list-servingconfigs returns 200" 200 "${LIST_CODE}" "cloud/create-list-servingconfigs.json"
  FOUND_SC="$(jq -r --arg ID "${SERVINGCONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-servingconfigs.json")"
  if [[ -n "${FOUND_SC}" ]]; then
    mv_record create "List servingConfigs contains created servingConfig" PASS cloud/create-list-servingconfigs.json "${FOUND_SC}"
  else
    mv_record create "List servingConfigs contains created servingConfig" FAIL cloud/create-list-servingconfigs.json "servingConfig ${SERVINGCONFIG_ID} not found in engine"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}" 300
  SNAP="$(mv_snapshot update DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update servingconfig "${SERVINGCONFIG_URL}" 200

  # Verify changed fields
  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_UPDATED_RANKING_EXPRESSION="$(jq -r '.spec.rankingExpression // empty' "${SNAP}")"

  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-servingconfig.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UPDATED_RANKING_EXPRESSION}" ]]; then
    mv_expect_jq update "cloud rankingExpression updated to new spec" "${MV_RUN_DIR}/cloud/update-servingconfig.json" '.rankingExpression' "${WANT_UPDATED_RANKING_EXPRESSION}"
  fi

  # Verify unchanged fields
  if [[ -n "${WANT_SOLUTION_TYPE}" ]]; then
    mv_expect_jq update "cloud solutionType unchanged" "${MV_RUN_DIR}/cloud/update-servingconfig.json" '.solutionType' "${WANT_SOLUTION_TYPE}"
  fi

  if [[ -n "${WANT_PERSONALIZATION_MODE}" ]]; then
    mv_expect_jq update "cloud personalizationSpec.mode unchanged" "${MV_RUN_DIR}/cloud/update-servingconfig.json" '.personalizationSpec.mode' "${WANT_PERSONALIZATION_MODE}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_CODE="$(mv_rest update list-servingconfigs GET "${LIST_SERVINGCONFIGS_URL}")"
    mv_expect_http update "REST GET list-servingconfigs returns 200 after update" 200 "${LIST_CODE}" "cloud/update-list-servingconfigs.json"
    UPDATED_DISPLAY="$(jq -r --arg ID "${SERVINGCONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $ID))][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-list-servingconfigs.json")"
    mv_expect_eq update "List servingConfigs reflects updated displayName" "${WANT_UPDATED_DISPLAY_NAME}" "${UPDATED_DISPLAY}" cloud/update-list-servingconfigs.json
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineServingConfig "${SERVINGCONFIG_K8S}" 300
mv_wait_http delete servingconfig-gone "${SERVINGCONFIG_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-servingconfigs GET "${LIST_SERVINGCONFIGS_URL}")"
  mv_expect_http delete "REST GET list-servingconfigs returns 200" 200 "${LIST_CODE}" "cloud/delete-list-servingconfigs.json"
  FOUND_DELETED="$(jq -r --arg ID "${SERVINGCONFIG_ID}" '[.servingConfigs[]? | select(.name | endswith("/servingConfigs/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-servingconfigs.json")"
  mv_expect_eq delete "List servingConfigs no longer contains deleted servingConfig" "" "${FOUND_DELETED}" cloud/delete-list-servingconfigs.json
fi

# Audit log check:
# Reads Cloud Audit Logs (admin activity) for write calls on the servingConfig resource.
# Note: In Discovery Engine Cloud Audit Logs, CreateServingConfig is audited on the parent engine
# (resourceName: projects/.../engines/${ENGINE_ID}), while UpdateServingConfig and DeleteServingConfig
# are audited on the servingConfig itself (resourceName: .../servingConfigs/${SERVINGCONFIG_ID}).
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-servingconfig "servingConfigs/${SERVINGCONFIG_ID}" "UpdateServingConfig,DeleteServingConfig"
else
  mv_expect_audit delete audit-servingconfig "servingConfigs/${SERVINGCONFIG_ID}" "DeleteServingConfig"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown DiscoveryEngineEngine "${ENGINE_K8S}" 300
  mv_wait_http teardown engine-gone "${ENGINE_URL}" 404
  mv_delete teardown DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  mv_wait_http teardown datastore-gone "${DATASTORE_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
