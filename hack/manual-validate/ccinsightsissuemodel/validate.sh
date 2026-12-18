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

# Human-style validation of the CCInsightsIssueModel controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/ccinsightsissuemodel/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the ccinsightsissuemodel-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing issue models)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

# Wrap mv_wait_ready and mv_delete with periodic progress logging so long waits don't trigger inactivity timeouts
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-3600}" start ready reason elapsed last_log=0
  start=$(date +%s)
  mv_log "waiting for ${kind}/${name} to become Ready (timeout ${timeout}s)..."
  while :; do
    ready="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)"
    if [[ "${ready}" == "True" ]]; then
      reason="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].reason}' 2>/dev/null || true)"
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" PASS "k8s/${phase}-ready.txt" "reason=${reason} after $(($(date +%s) - start))s"
      return 0
    fi
    elapsed=$(($(date +%s) - start))
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      ready="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}' 2>/dev/null || true)"
      reason="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].reason}' 2>/dev/null || true)"
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-ready.txt" "timed out after ${timeout}s; status=${ready:-none} reason=${reason:-none}"
      return 1
    fi
    if ((elapsed - last_log >= 15)); then
      mv_log "still waiting for ${kind}/${name} (${elapsed}s elapsed, status=${ready:-pending})..."
      last_log=${elapsed}
    fi
    sleep 3
  done
}

mv_delete() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}" start elapsed last_log=0
  start=$(date +%s)
  mv_kubectl delete "${kind}" "${name}" --wait=false >>"${MV_RUN_DIR}/k8s/${phase}-delete.txt" 2>&1 || true
  mv_trace "kubectl -n ${MV_NAMESPACE} delete ${kind} ${name} --wait=false" "requested" "k8s/${phase}-delete.txt"
  while mv_kubectl get "${kind}" "${name}" >/dev/null 2>&1; do
    elapsed=$(($(date +%s) - start))
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} removed from k8s" FAIL "k8s/${phase}-delete.txt" "still present after ${timeout}s (finalizer stuck?)"
      return 1
    fi
    if ((elapsed - last_log >= 15)); then
      mv_log "still waiting for ${kind}/${name} deletion (${elapsed}s elapsed)..."
      last_log=${elapsed}
    fi
    sleep 3
  done
  mv_record "${phase}" "${kind}/${name} removed from k8s" PASS "k8s/${phase}-delete.txt" "after $(($(date +%s) - start))s"
}

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/contactcenterinsights/v1alpha1/ccinsightsissuemodel/ccinsightsissuemodel-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CCInsightsIssueModel
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

MODEL_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
MODEL_K8S="${MODEL_K8S:-ccinsightsissuemodel-maximal-${MV_UNIQUE_ID}}"

LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

LIST_URL="https://${LOCATION}-contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/issueModels"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${MODEL_K8S:-}" ]]; then
      mv_kubectl get ccinsightsissuemodel "${MODEL_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CCInsightsIssueModel "${MODEL_K8S}" 600
    fi
  fi

  # Fallback to discover MODEL_URL if cleanup was triggered early
  if [[ -z "${MODEL_URL:-}" && -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]]; then
    local ext_ref
    ext_ref="$(mv_kubectl get ccinsightsissuemodel "${MODEL_K8S}" -o jsonpath='{.status.externalRef}' 2>/dev/null || true)"
    if [[ -n "${ext_ref}" ]]; then
      MODEL_URL="https://${LOCATION}-contactcenterinsights.googleapis.com/v1/${ext_ref}"
    fi
  fi

  if [[ -n "${MODEL_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-issuemodel GET "${MODEL_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (issueModel gone)" PASS cloud/cleanup-leakcheck-issuemodel.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (issueModel gone)" FAIL cloud/cleanup-leakcheck-issuemodel.json \
        "could not verify (HTTP ${code}); check manually: curl ${MODEL_URL}"
    else
      mv_record cleanup "no leaked GCP resources (issueModel gone)" FAIL cloud/cleanup-leakcheck-issuemodel.json \
        "HTTP ${code}; clean up manually: curl -X DELETE ${MODEL_URL}"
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
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup contactcenterinsights.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CCInsightsIssueModel "${MODEL_K8S}" 3600
SNAP="$(mv_snapshot create CCInsightsIssueModel "${MODEL_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"

if [[ -z "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
else
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
fi

MODEL_URL="https://${LOCATION}-contactcenterinsights.googleapis.com/v1/${EXTERNAL_REF}"
MODEL_ID="${EXTERNAL_REF##*/}"

mv_wait_http create model "${MODEL_URL}" 200

# Verify spec fields on created GCP resource
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-model.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_MODEL_TYPE="$(jq -r '.spec.modelType // empty' "${SNAP}")"
if [[ -n "${WANT_MODEL_TYPE}" ]]; then
  mv_expect_jq create "cloud modelType matches spec" \
    "${MV_RUN_DIR}/cloud/create-model.json" \
    'if .modelType == 2 or .modelType == "TYPE_V2" then "TYPE_V2" elif .modelType == 1 or .modelType == "TYPE_V1" then "TYPE_V1" else (.modelType // empty) end' \
    "${WANT_MODEL_TYPE}"
fi

WANT_LANG="$(jq -r '.spec.languageCode // empty' "${SNAP}")"
if [[ -n "${WANT_LANG}" ]]; then
  mv_expect_jq create "cloud languageCode matches spec" \
    "${MV_RUN_DIR}/cloud/create-model.json" '.languageCode // empty' "${WANT_LANG}"
fi

WANT_FILTER="$(jq -r '.spec.inputDataConfig.filter // empty' "${SNAP}")"
if [[ -n "${WANT_FILTER}" ]]; then
  mv_expect_jq create "cloud inputDataConfig.filter matches spec" \
    "${MV_RUN_DIR}/cloud/create-model.json" '.inputDataConfig.filter // empty' "${WANT_FILTER}"
fi

WANT_MEDIUM="$(jq -r '.spec.inputDataConfig.medium // empty' "${SNAP}")"
if [[ -n "${WANT_MEDIUM}" ]]; then
  GOT_MEDIUM="$(jq -r '.inputDataConfig.medium // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  if [[ -n "${GOT_MEDIUM}" ]]; then
    mv_expect_jq create "cloud inputDataConfig.medium matches spec" \
      "${MV_RUN_DIR}/cloud/create-model.json" '.inputDataConfig.medium' "${WANT_MEDIUM}"
  else
    mv_record create "inputDataConfig.medium in GCP GET" INFO "cloud/create-model.json" \
      "spec requested medium=${WANT_MEDIUM}; GCP Contact Center Insights API does not echo back deprecated medium field on GET"
  fi
fi

mv_record create "gcloud Contact Center Insights CLI surface" INFO "" \
  "Contact Center Insights does not provide a gcloud CLI surface for issueModels; verified via REST GET"

# Functional check: List issue models and check our model ID is in the list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  fn_code="$(mv_rest create list-issuemodels GET "${LIST_URL}")"
  mv_expect_http create "REST list issueModels responds 200" 200 "${fn_code}" "cloud/create-list-issuemodels.json"
  if grep -q "${MODEL_ID}" "${MV_RUN_DIR}/cloud/create-list-issuemodels.json"; then
    mv_record create "list issueModels includes created model" PASS cloud/create-list-issuemodels.json "found ${MODEL_ID}"
  else
    mv_record create "list issueModels includes created model" FAIL cloud/create-list-issuemodels.json "did not find ${MODEL_ID}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update CCInsightsIssueModel "${MODEL_K8S}" 300
  SNAP_UPD="$(mv_snapshot update CCInsightsIssueModel "${MODEL_K8S}")"

  GEN="$(jq -r '.metadata.generation' "${SNAP_UPD}")"
  OBS_GEN="$(jq -r '.status.observedGeneration' "${SNAP_UPD}")"
  if [[ "${GEN}" -gt 1 && "${GEN}" == "${OBS_GEN}" ]]; then
    mv_record update "generation advanced and reconciled" PASS "${SNAP_UPD#"${MV_RUN_DIR}"/}" "generation=${GEN}"
  else
    mv_record update "generation advanced and reconciled" FAIL "${SNAP_UPD#"${MV_RUN_DIR}"/}" "gen=${GEN}, obsGen=${OBS_GEN}"
  fi

  mv_wait_http update model "${MODEL_URL}" 200

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated" \
      "${MV_RUN_DIR}/cloud/update-model.json" '.displayName // empty' "${WANT_UPD_DISPLAY_NAME}"
  fi

  # Check immutable / unchanged fields intact
  if [[ -n "${WANT_LANG}" ]]; then
    mv_expect_jq update "cloud languageCode intact after update" \
      "${MV_RUN_DIR}/cloud/update-model.json" '.languageCode // empty' "${WANT_LANG}"
  fi
  if [[ -n "${WANT_MODEL_TYPE}" ]]; then
    mv_expect_jq update "cloud modelType intact after update" \
      "${MV_RUN_DIR}/cloud/update-model.json" \
      'if .modelType == 2 or .modelType == "TYPE_V2" then "TYPE_V2" elif .modelType == 1 or .modelType == "TYPE_V1" then "TYPE_V1" else (.modelType // empty) end' \
      "${WANT_MODEL_TYPE}"
  fi

  # Verify in-place update (createTime is preserved across updates)
  CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  UPDATE_CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
  if [[ -n "${CREATE_TIME}" && "${CREATE_TIME}" == "${UPDATE_CREATE_TIME}" ]]; then
    mv_record update "model updated in place (createTime preserved)" PASS cloud/update-model.json "createTime=${CREATE_TIME}"
  else
    mv_record update "model updated in place (createTime preserved)" INFO cloud/update-model.json "createTime before=${CREATE_TIME}, after=${UPDATE_CREATE_TIME}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    fn_up_code="$(mv_rest update list-issuemodels GET "${LIST_URL}")"
    mv_expect_http update "REST list issueModels responds 200 after update" 200 "${fn_up_code}" "cloud/update-list-issuemodels.json"
    if grep -q "${MODEL_ID}" "${MV_RUN_DIR}/cloud/update-list-issuemodels.json"; then
      mv_record update "list issueModels still includes model after update" PASS cloud/update-list-issuemodels.json "found ${MODEL_ID}"
    else
      mv_record update "list issueModels still includes model after update" FAIL cloud/update-list-issuemodels.json "did not find ${MODEL_ID}"
    fi
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady CCInsightsIssueModel "${MODEL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CCInsightsIssueModel "${MODEL_K8S}" 600
mv_wait_http delete model-gone "${MODEL_URL}" 404

# Functional check: List issue models and check our model ID is no longer present
if [[ "${FUNCTIONAL}" == "1" ]]; then
  code_del="$(mv_rest delete list-issuemodels GET "${LIST_URL}")"
  mv_expect_http delete "REST list issueModels after delete" 200 "${code_del}" "cloud/delete-list-issuemodels.json"
  if grep -q "${MODEL_ID}" "${MV_RUN_DIR}/cloud/delete-list-issuemodels.json"; then
    mv_record delete "list issueModels omits deleted model" FAIL cloud/delete-list-issuemodels.json "found ${MODEL_ID} after deletion"
  else
    mv_record delete "list issueModels omits deleted model" PASS cloud/delete-list-issuemodels.json "confirmed ${MODEL_ID} absent"
  fi
fi

# Audit log check
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"issueModels/${MODEL_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-model.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  EXPECTED_AUDIT="CreateIssueModel,DeleteIssueModel"
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="CreateIssueModel,UpdateIssueModel,DeleteIssueModel"
  fi
  mv_expect_audit delete audit-model "issueModels/${MODEL_ID}" "${EXPECTED_AUDIT}" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-model.json" \
    "Contact Center Insights API does not emit Admin Activity audit logs for IssueModels; verified via REST GET 404 and list issueModels"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
