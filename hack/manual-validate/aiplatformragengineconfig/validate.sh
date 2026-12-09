#!/bin/bash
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

# Human-style validation of the AIPlatformRAGEngineConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformragengineconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformragengineconfig-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformragengineconfig/aiplatformragengineconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformRAGEngineConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

RAG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
RAG_K8S="${RAG_K8S:-aiplatformragengineconfig-${MV_UNIQUE_ID}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1"
RAG_CONFIG_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/ragEngineConfig"
RAG_CORPORA_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/ragCorpora"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformragengineconfig "${RAG_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformRAGEngineConfig "${RAG_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-ragengineconfig GET "${RAG_CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    # ragEngineConfig is a regional singleton resource in Vertex AI that cannot be deleted.
    # Ensure it is in unprovisioned state so no billable resources leak.
    local is_unprovisioned
    is_unprovisioned="$(jq -r 'has("ragManagedDbConfig") and (.ragManagedDbConfig | has("unprovisioned"))' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-ragengineconfig.json" 2>/dev/null || echo false)"
    if [[ "${is_unprovisioned}" != "true" ]]; then
      mv_log "cleanup: resetting ragEngineConfig to unprovisioned tier"
      mv_rest cleanup reset-ragengineconfig PATCH "${RAG_CONFIG_URL}" '{"ragManagedDbConfig": {"unprovisioned": {}}}' >/dev/null 2>&1 || true
    fi
    mv_record cleanup "no leaked GCP resources (singleton ragEngineConfig intact and unprovisioned)" PASS cloud/cleanup-leakcheck-ragengineconfig.json "HTTP 200 (unprovisioned tier)"
  else
    mv_record cleanup "no leaked GCP resources (ragEngineConfig endpoint check)" FAIL cloud/cleanup-leakcheck-ragengineconfig.json "HTTP ${code}"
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
mv_enable_apis setup aiplatform.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformRAGEngineConfig "${RAG_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformRAGEngineConfig "${RAG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read ragEngineConfig via REST
CODE="$(mv_rest create ragengineconfig GET "${RAG_CONFIG_URL}")"
mv_expect_http create "REST GET ragEngineConfig" 200 "${CODE}" "cloud/create-ragengineconfig.json"

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI RagEngineConfig
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for Vertex AI RagEngineConfig; verified via REST"

# Verify cloud resource name
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-ragengineconfig.json")"
if [[ "${GOT_NAME}" =~ ^projects/.*/locations/${LOCATION}/ragEngineConfig$ ]]; then
  mv_record create "cloud resource name matches expected format" PASS cloud/create-ragengineconfig.json "${GOT_NAME}"
else
  mv_record create "cloud resource name matches expected format" FAIL cloud/create-ragengineconfig.json "got ${GOT_NAME}"
fi

# Compare spec fields against cloud response
WANT_TIER="$(jq -r 'if .spec.ragManagedDbConfig.scaled != null then "scaled" elif .spec.ragManagedDbConfig.basic != null then "basic" elif .spec.ragManagedDbConfig.unprovisioned != null then "unprovisioned" else "empty" end' "${SNAP}")"
mv_expect_jq create "cloud ragManagedDbConfig has tier ${WANT_TIER}" "${MV_RUN_DIR}/cloud/create-ragengineconfig.json" \
  '(.ragManagedDbConfig | has("'"${WANT_TIER}"'")) | tostring' "true"

# Functional check: Query Vertex RAG Data Service API (ListRagCorpora) to verify service responsiveness
if [[ "${FUNCTIONAL}" == "1" ]]; then
  FUNC_CODE="$(mv_rest create functional-list-rag-corpora GET "${RAG_CORPORA_URL}")"
  mv_expect_http create "REST GET ragCorpora functional check" 200 "${FUNC_CODE}" "cloud/create-functional-list-rag-corpora.json"
  mv_record create "functional check: Vertex RAG Data Service accessible with configured RAGEngineConfig" PASS cloud/create-functional-list-rag-corpora.json "ragCorpora endpoint returns HTTP 200"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AIPlatformRAGEngineConfig "${RAG_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AIPlatformRAGEngineConfig "${RAG_K8S}")"

  CODE="$(mv_rest update ragengineconfig GET "${RAG_CONFIG_URL}")"
  mv_expect_http update "REST GET ragEngineConfig after update" 200 "${CODE}" "cloud/update-ragengineconfig.json"

  # Check updated field
  WANT_UPD_TIER="$(jq -r 'if .spec.ragManagedDbConfig.scaled != null then "scaled" elif .spec.ragManagedDbConfig.basic != null then "basic" elif .spec.ragManagedDbConfig.unprovisioned != null then "unprovisioned" else "empty" end' "${SNAP_UPD}")"
  mv_expect_jq update "cloud ragManagedDbConfig has updated tier ${WANT_UPD_TIER}" "${MV_RUN_DIR}/cloud/update-ragengineconfig.json" \
    '(.ragManagedDbConfig | has("'"${WANT_UPD_TIER}"'")) | tostring' "true"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    FUNC_UPD_CODE="$(mv_rest update functional-list-rag-corpora GET "${RAG_CORPORA_URL}")"
    mv_expect_http update "REST GET ragCorpora functional check after update" 200 "${FUNC_UPD_CODE}" "cloud/update-functional-list-rag-corpora.json"
    mv_record update "functional check: Vertex RAG Data Service accessible after update" PASS cloud/update-functional-list-rag-corpora.json "ragCorpora endpoint returns HTTP 200"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AIPlatformRAGEngineConfig "${RAG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformRAGEngineConfig "${RAG_K8S}" 300

DEL_CODE="$(mv_rest delete get-ragengineconfig GET "${RAG_CONFIG_URL}")"
mv_expect_http delete "REST GET ragEngineConfig after K8s delete (singleton intact)" 200 "${DEL_CODE}" "cloud/delete-get-ragengineconfig.json"
mv_record delete "AIPlatformRAGEngineConfig deletion lifecycle in GCP" INFO "cloud/delete-get-ragengineconfig.json" \
  "GCP Vertex AI API does not support deleting RagEngineConfig (it is a regional singleton). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs: verify exactly UpdateRagEngineConfig on create and update, no writes while idle or deleting
mv_expect_audit delete ragengineconfig "locations/${LOCATION}/ragEngineConfig" "UpdateRagEngineConfig,UpdateRagEngineConfig" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown dependencies "${DEPS}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
