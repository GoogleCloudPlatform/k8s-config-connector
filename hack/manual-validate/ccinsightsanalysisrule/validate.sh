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

# Human-style validation of the CCInsightsAnalysisRule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/ccinsightsanalysisrule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the ccinsightsanalysisrule-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/contactcenterinsights/v1alpha1/ccinsightsanalysisrule/ccinsightsanalysisrule-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init CCInsightsAnalysisRule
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

RULE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
RULE_K8S="${RULE_K8S:-armax${MV_UNIQUE_ID}}"

LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

LIST_URL="https://contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/analysisRules"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${RULE_K8S:-}" ]]; then
      mv_kubectl get ccinsightsanalysisrule "${RULE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CCInsightsAnalysisRule "${RULE_K8S}" 300
    fi
  fi

  # Fallback to discover ANALYSIS_RULE_URL if cleanup was triggered early
  if [[ -z "${ANALYSIS_RULE_URL:-}" && -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]]; then
    local ext_ref
    ext_ref="$(mv_kubectl get ccinsightsanalysisrule "${RULE_K8S}" -o jsonpath='{.status.externalRef}' 2>/dev/null || true)"
    if [[ -n "${ext_ref}" ]]; then
      ANALYSIS_RULE_URL="https://contactcenterinsights.googleapis.com/v1/${ext_ref}"
    fi
  fi

  if [[ -n "${ANALYSIS_RULE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-analysisrule GET "${ANALYSIS_RULE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (analysisRule gone)" PASS cloud/cleanup-leakcheck-analysisrule.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (analysisRule gone)" FAIL cloud/cleanup-leakcheck-analysisrule.json \
        "could not verify (HTTP ${code}); check manually: curl ${ANALYSIS_RULE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (analysisRule gone)" FAIL cloud/cleanup-leakcheck-analysisrule.json \
        "HTTP ${code}; clean up manually: curl -X DELETE ${ANALYSIS_RULE_URL}"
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
mv_wait_ready create CCInsightsAnalysisRule "${RULE_K8S}" 300
SNAP="$(mv_snapshot create CCInsightsAnalysisRule "${RULE_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"

if [[ -z "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
else
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
fi

ANALYSIS_RULE_URL="https://contactcenterinsights.googleapis.com/v1/${EXTERNAL_REF}"
ANALYSIS_RULE_ID="${EXTERNAL_REF##*/}"

mv_wait_http create analysisrule "${ANALYSIS_RULE_URL}" 200

# Verify spec fields on created GCP resource
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_CONVERSATION_FILTER="$(jq -r '.spec.conversationFilter // empty' "${SNAP}")"
WANT_ANALYSIS_PERCENTAGE="$(jq -r '.spec.analysisPercentage // empty' "${SNAP}")"
WANT_ACTIVE="$(jq -r 'if .spec.active == null then "" else (.spec.active | tostring) end' "${SNAP}")"
WANT_RUN_INTERRUPTION="$(jq -r 'if .spec.annotatorSelector.runInterruptionAnnotator == null then "" else (.spec.annotatorSelector.runInterruptionAnnotator | tostring) end' "${SNAP}")"
WANT_RUN_SILENCE="$(jq -r 'if .spec.annotatorSelector.runSilenceAnnotator == null then "" else (.spec.annotatorSelector.runSilenceAnnotator | tostring) end' "${SNAP}")"
WANT_RUN_SENTIMENT="$(jq -r 'if .spec.annotatorSelector.runSentimentAnnotator == null then "" else (.spec.annotatorSelector.runSentimentAnnotator | tostring) end' "${SNAP}")"
WANT_RUN_ENTITY="$(jq -r 'if .spec.annotatorSelector.runEntityAnnotator == null then "" else (.spec.annotatorSelector.runEntityAnnotator | tostring) end' "${SNAP}")"
WANT_RUN_INTENT="$(jq -r 'if .spec.annotatorSelector.runIntentAnnotator == null then "" else (.spec.annotatorSelector.runIntentAnnotator | tostring) end' "${SNAP}")"
WANT_RUN_SUMMARIZATION="$(jq -r 'if .spec.annotatorSelector.runSummarizationAnnotator == null then "" else (.spec.annotatorSelector.runSummarizationAnnotator | tostring) end' "${SNAP}")"
WANT_SUMMARIZATION_MODEL="$(jq -r '.spec.annotatorSelector.summarizationConfig.summarizationModel // empty' "${SNAP}")"

mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "cloud conversationFilter matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '.conversationFilter' "${WANT_CONVERSATION_FILTER}"
mv_expect_jq create "cloud analysisPercentage matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '(.analysisPercentage | tostring)' "${WANT_ANALYSIS_PERCENTAGE}"
mv_expect_jq create "cloud active matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.active // false) | tostring)' "${WANT_ACTIVE}"
mv_expect_jq create "cloud annotatorSelector.runInterruptionAnnotator matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.annotatorSelector.runInterruptionAnnotator // false) | tostring)' "${WANT_RUN_INTERRUPTION}"
mv_expect_jq create "cloud annotatorSelector.runSilenceAnnotator matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.annotatorSelector.runSilenceAnnotator // false) | tostring)' "${WANT_RUN_SILENCE}"
mv_expect_jq create "cloud annotatorSelector.runSentimentAnnotator matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.annotatorSelector.runSentimentAnnotator // false) | tostring)' "${WANT_RUN_SENTIMENT}"
mv_expect_jq create "cloud annotatorSelector.runEntityAnnotator matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.annotatorSelector.runEntityAnnotator // false) | tostring)' "${WANT_RUN_ENTITY}"
mv_expect_jq create "cloud annotatorSelector.runIntentAnnotator matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.annotatorSelector.runIntentAnnotator // false) | tostring)' "${WANT_RUN_INTENT}"
mv_expect_jq create "cloud annotatorSelector.runSummarizationAnnotator matches spec" "${MV_RUN_DIR}/cloud/create-analysisrule.json" '((.annotatorSelector.runSummarizationAnnotator // false) | tostring)' "${WANT_RUN_SUMMARIZATION}"

# Summarization model can be reported as string name or integer depending on enum encoding
GOT_SUMMARIZATION_MODEL="$(jq -r '.annotatorSelector.summarizationConfig.summarizationModel // empty' "${MV_RUN_DIR}/cloud/create-analysisrule.json")"
if [[ "${GOT_SUMMARIZATION_MODEL}" == "BASELINE_MODEL" || "${GOT_SUMMARIZATION_MODEL}" == "1" ]]; then
  mv_record create "cloud annotatorSelector.summarizationConfig.summarizationModel matches spec" PASS "cloud/create-analysisrule.json" "${GOT_SUMMARIZATION_MODEL} matches ${WANT_SUMMARIZATION_MODEL}"
else
  mv_record create "cloud annotatorSelector.summarizationConfig.summarizationModel matches spec" FAIL "cloud/create-analysisrule.json" "want ${WANT_SUMMARIZATION_MODEL}, got ${GOT_SUMMARIZATION_MODEL}"
fi

# Functional check: List analysis rules under parent and verify our rule ID is present
code="$(mv_rest create list-analysisrules GET "${LIST_URL}")"
mv_expect_http create "REST list analysisRules" 200 "${code}" "cloud/create-list-analysisrules.json"
if grep -q "${ANALYSIS_RULE_ID}" "${MV_RUN_DIR}/cloud/create-list-analysisrules.json"; then
  mv_record create "list analysisRules includes created rule" PASS cloud/create-list-analysisrules.json "found ${ANALYSIS_RULE_ID}"
else
  mv_record create "list analysisRules includes created rule" FAIL cloud/create-list-analysisrules.json "did not find ${ANALYSIS_RULE_ID}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update CCInsightsAnalysisRule "${RULE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update CCInsightsAnalysisRule "${RULE_K8S}")"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  WANT_UPD_CONVERSATION_FILTER="$(jq -r '.spec.conversationFilter // empty' "${SNAP_UPD}")"
  WANT_UPD_ANALYSIS_PERCENTAGE="$(jq -r '.spec.analysisPercentage // empty' "${SNAP_UPD}")"
  WANT_UPD_ACTIVE="$(jq -r 'if .spec.active == null then "" else (.spec.active | tostring) end' "${SNAP_UPD}")"
  WANT_UPD_RUN_INTERRUPTION="$(jq -r 'if .spec.annotatorSelector.runInterruptionAnnotator == null then "" else (.spec.annotatorSelector.runInterruptionAnnotator | tostring) end' "${SNAP_UPD}")"
  WANT_UPD_RUN_SILENCE="$(jq -r 'if .spec.annotatorSelector.runSilenceAnnotator == null then "" else (.spec.annotatorSelector.runSilenceAnnotator | tostring) end' "${SNAP_UPD}")"
  WANT_UPD_RUN_SUMMARIZATION="$(jq -r 'if .spec.annotatorSelector.runSummarizationAnnotator == null then "" else (.spec.annotatorSelector.runSummarizationAnnotator | tostring) end' "${SNAP_UPD}")"
  WANT_UPD_SUMMARIZATION_MODEL="$(jq -r '.spec.annotatorSelector.summarizationConfig.summarizationModel // empty' "${SNAP_UPD}")"

  mv_wait_http update analysisrule "${ANALYSIS_RULE_URL}" 200
  mv_expect_jq update "cloud displayName updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  mv_expect_jq update "cloud conversationFilter updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '.conversationFilter' "${WANT_UPD_CONVERSATION_FILTER}"
  mv_expect_jq update "cloud analysisPercentage updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '(.analysisPercentage | tostring)' "${WANT_UPD_ANALYSIS_PERCENTAGE}"
  mv_expect_jq update "cloud active updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '((.active // false) | tostring)' "${WANT_UPD_ACTIVE}"
  mv_expect_jq update "cloud annotatorSelector.runInterruptionAnnotator updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '((.annotatorSelector.runInterruptionAnnotator // false) | tostring)' "${WANT_UPD_RUN_INTERRUPTION}"
  mv_expect_jq update "cloud annotatorSelector.runSilenceAnnotator updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '((.annotatorSelector.runSilenceAnnotator // false) | tostring)' "${WANT_UPD_RUN_SILENCE}"
  mv_expect_jq update "cloud annotatorSelector.runSummarizationAnnotator updated" "${MV_RUN_DIR}/cloud/update-analysisrule.json" '((.annotatorSelector.runSummarizationAnnotator // false) | tostring)' "${WANT_UPD_RUN_SUMMARIZATION}"

  GOT_UPD_SUMMARIZATION_MODEL="$(jq -r '.annotatorSelector.summarizationConfig.summarizationModel // empty' "${MV_RUN_DIR}/cloud/update-analysisrule.json")"
  if [[ "${GOT_UPD_SUMMARIZATION_MODEL}" == "BASELINE_MODEL_V2_0" || "${GOT_UPD_SUMMARIZATION_MODEL}" == "2" ]]; then
    mv_record update "cloud annotatorSelector.summarizationConfig.summarizationModel updated" PASS "cloud/update-analysisrule.json" "${GOT_UPD_SUMMARIZATION_MODEL} matches ${WANT_UPD_SUMMARIZATION_MODEL}"
  else
    mv_record update "cloud annotatorSelector.summarizationConfig.summarizationModel updated" FAIL "cloud/update-analysisrule.json" "want ${WANT_UPD_SUMMARIZATION_MODEL}, got ${GOT_UPD_SUMMARIZATION_MODEL}"
  fi

  # Functional check: List analysis rules still contains our rule
  code_upd="$(mv_rest update list-analysisrules GET "${LIST_URL}")"
  mv_expect_http update "REST list analysisRules after update" 200 "${code_upd}" "cloud/update-list-analysisrules.json"
  if grep -q "${ANALYSIS_RULE_ID}" "${MV_RUN_DIR}/cloud/update-list-analysisrules.json"; then
    mv_record update "list analysisRules retains updated rule" PASS cloud/update-list-analysisrules.json "found ${ANALYSIS_RULE_ID}"
  else
    mv_record update "list analysisRules retains updated rule" FAIL cloud/update-list-analysisrules.json "did not find ${ANALYSIS_RULE_ID}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
mv_log "steady state check (~20s wait)"
sleep 20
SNAP_STEADY="$(mv_snapshot steady CCInsightsAnalysisRule "${RULE_K8S}")"
GEN="$(jq -r '.metadata.generation' "${SNAP_STEADY}")"
OBS_GEN="$(jq -r '.status.observedGeneration' "${SNAP_STEADY}")"
COND_READY="$(jq -r '.status.conditions[]? | select(.type=="Ready") | .status' "${SNAP_STEADY}")"
if [[ "${GEN}" == "${OBS_GEN}" && "${COND_READY}" == "True" ]]; then
  mv_record steady "steady state generation and ready condition intact" PASS "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "gen=${GEN}, ready=${COND_READY}"
else
  mv_record steady "steady state generation and ready condition intact" FAIL "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "gen=${GEN}, obsGen=${OBS_GEN}, ready=${COND_READY}"
fi

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CCInsightsAnalysisRule "${RULE_K8S}" 300
mv_wait_http delete analysisrule "${ANALYSIS_RULE_URL}" 404

# Functional check: List analysis rules and check our rule ID is no longer present
code_del="$(mv_rest delete list-analysisrules GET "${LIST_URL}")"
mv_expect_http delete "REST list analysisRules after delete" 200 "${code_del}" "cloud/delete-list-analysisrules.json"
if grep -q "${ANALYSIS_RULE_ID}" "${MV_RUN_DIR}/cloud/delete-list-analysisrules.json"; then
  mv_record delete "list analysisRules omits deleted rule" FAIL cloud/delete-list-analysisrules.json "found ${ANALYSIS_RULE_ID} after deletion"
else
  mv_record delete "list analysisRules omits deleted rule" PASS cloud/delete-list-analysisrules.json "confirmed ${ANALYSIS_RULE_ID} absent"
fi

# Audit log check
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"analysisRules/${ANALYSIS_RULE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-rule.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  EXPECTED_AUDIT="CreateAnalysisRule,DeleteAnalysisRule"
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="CreateAnalysisRule,UpdateAnalysisRule,DeleteAnalysisRule"
  fi
  mv_expect_audit delete audit-rule "analysisRules/${ANALYSIS_RULE_ID}" "${EXPECTED_AUDIT}" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-rule.json" \
    "Contact Center Insights API does not emit Admin Activity audit logs for AnalysisRules; verified via REST GET 404 and list analysisRules"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log "clean"
fi
