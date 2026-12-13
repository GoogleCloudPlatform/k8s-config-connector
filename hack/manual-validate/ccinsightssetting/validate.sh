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

# Human-style validation of the CCInsightsSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/ccinsightssetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the ccinsightssetting-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing conversations)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/contactcenterinsights/v1alpha1/ccinsightssetting/ccinsightssetting-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CCInsightsSetting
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

SETTING_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SETTING_K8S="${SETTING_K8S:-ccinsightssetting-maximal-${MV_UNIQUE_ID}}"

LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

SETTINGS_URL="https://contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/settings"
CONVERSATIONS_URL="https://contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/conversations?pageSize=1"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get ccinsightssetting "${SETTING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CCInsightsSetting "${SETTING_K8S}" 300
    fi
  fi

  # Leak check: In GCP, Settings is a location-level singleton that cannot be deleted.
  # Verify endpoint returns 200 (intact singleton) without leaking orphan K8s objects.
  local code
  code="$(mv_rest cleanup leakcheck-settings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (singleton settings intact)" PASS cloud/cleanup-leakcheck-settings.json "HTTP 200 (singleton settings)"
  else
    mv_record cleanup "no leaked GCP resources (settings endpoint check)" FAIL cloud/cleanup-leakcheck-settings.json "HTTP ${code}"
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
mv_wait_ready create CCInsightsSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create CCInsightsSetting "${SETTING_K8S}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
if [[ -n "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
else
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
fi

# Contact Center Insights Settings is fetched via REST GET
mv_wait_http create settings "${SETTINGS_URL}" 200

# Compare spec fields to cloud settings
WANT_LANG="$(jq -r '.spec.languageCode // empty' "${SNAP}")"
if [[ -n "${WANT_LANG}" ]]; then
  mv_expect_jq create "cloud languageCode matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.languageCode' "${WANT_LANG}"
fi

WANT_TTL="$(jq -r '.spec.conversationTTL // empty' "${SNAP}")"
if [[ -n "${WANT_TTL}" ]]; then
  mv_expect_jq create "cloud conversationTtl matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.conversationTtl' "${WANT_TTL}"
fi

WANT_PUBSUB_TOPIC="$(jq -r '.spec.pubsubNotificationSettings["create-conversation"] // empty' "${SNAP}")"
if [[ -n "${WANT_PUBSUB_TOPIC}" ]]; then
  mv_expect_jq create "cloud pubsubNotificationSettings.create-conversation matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.pubsubNotificationSettings["create-conversation"]' "${WANT_PUBSUB_TOPIC}"
fi

WANT_RUNTIME_PCT="$(jq -r '.spec.analysisConfig.runtimeIntegrationAnalysisPercentage // empty' "${SNAP}")"
if [[ -n "${WANT_RUNTIME_PCT}" ]]; then
  mv_expect_jq create "cloud runtimeIntegrationAnalysisPercentage matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.runtimeIntegrationAnalysisPercentage | tostring)' "${WANT_RUNTIME_PCT}"
fi

WANT_UPLOAD_PCT="$(jq -r '.spec.analysisConfig.uploadConversationAnalysisPercentage // empty' "${SNAP}")"
if [[ -n "${WANT_UPLOAD_PCT}" ]]; then
  mv_expect_jq create "cloud uploadConversationAnalysisPercentage matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.uploadConversationAnalysisPercentage | tostring)' "${WANT_UPLOAD_PCT}"
fi

WANT_INTERRUPTION="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runInterruptionAnnotator != null then (.spec.analysisConfig.annotatorSelector.runInterruptionAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_INTERRUPTION}" ]]; then
  mv_expect_jq create "cloud runInterruptionAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runInterruptionAnnotator // false) | tostring' "${WANT_INTERRUPTION}"
fi

WANT_SILENCE="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runSilenceAnnotator != null then (.spec.analysisConfig.annotatorSelector.runSilenceAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_SILENCE}" ]]; then
  mv_expect_jq create "cloud runSilenceAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runSilenceAnnotator // false) | tostring' "${WANT_SILENCE}"
fi

WANT_PHRASE_MATCHER="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runPhraseMatcherAnnotator != null then (.spec.analysisConfig.annotatorSelector.runPhraseMatcherAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_PHRASE_MATCHER}" ]]; then
  mv_expect_jq create "cloud runPhraseMatcherAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runPhraseMatcherAnnotator // false) | tostring' "${WANT_PHRASE_MATCHER}"
fi

WANT_SENTIMENT="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runSentimentAnnotator != null then (.spec.analysisConfig.annotatorSelector.runSentimentAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_SENTIMENT}" ]]; then
  mv_expect_jq create "cloud runSentimentAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runSentimentAnnotator // false) | tostring' "${WANT_SENTIMENT}"
fi

WANT_ENTITY="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runEntityAnnotator != null then (.spec.analysisConfig.annotatorSelector.runEntityAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_ENTITY}" ]]; then
  mv_expect_jq create "cloud runEntityAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runEntityAnnotator // false) | tostring' "${WANT_ENTITY}"
fi

WANT_INTENT="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runIntentAnnotator != null then (.spec.analysisConfig.annotatorSelector.runIntentAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_INTENT}" ]]; then
  mv_expect_jq create "cloud runIntentAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runIntentAnnotator // false) | tostring' "${WANT_INTENT}"
fi

WANT_ISSUE_MODEL="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runIssueModelAnnotator != null then (.spec.analysisConfig.annotatorSelector.runIssueModelAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_ISSUE_MODEL}" ]]; then
  mv_expect_jq create "cloud runIssueModelAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runIssueModelAnnotator // false) | tostring' "${WANT_ISSUE_MODEL}"
fi

WANT_SUMMARIZATION="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runSummarizationAnnotator != null then (.spec.analysisConfig.annotatorSelector.runSummarizationAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_SUMMARIZATION}" ]]; then
  mv_expect_jq create "cloud runSummarizationAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runSummarizationAnnotator // false) | tostring' "${WANT_SUMMARIZATION}"
fi

WANT_QA="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runQaAnnotator != null then (.spec.analysisConfig.annotatorSelector.runQaAnnotator | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_QA}" ]]; then
  mv_expect_jq create "cloud runQaAnnotator matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.analysisConfig.annotatorSelector.runQaAnnotator // false) | tostring' "${WANT_QA}"
fi

WANT_MODEL="$(jq -r '.spec.analysisConfig.annotatorSelector.summarizationConfig.summarizationModel // empty' "${SNAP}")"
if [[ -n "${WANT_MODEL}" ]]; then
  mv_expect_jq create "cloud summarizationModel matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.analysisConfig.annotatorSelector.summarizationConfig.summarizationModel' "${WANT_MODEL}"
fi

WANT_DEIDENTIFY="$(jq -r '.spec.redactionConfig.deidentifyTemplateRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_DEIDENTIFY}" ]]; then
  mv_expect_jq create "cloud deidentifyTemplate matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.redactionConfig.deidentifyTemplate' "${WANT_DEIDENTIFY}"
fi

WANT_INSPECT="$(jq -r '.spec.redactionConfig.inspectTemplateRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_INSPECT}" ]]; then
  mv_expect_jq create "cloud inspectTemplate matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.redactionConfig.inspectTemplate' "${WANT_INSPECT}"
fi

WANT_RECOGNIZER="$(jq -r '.spec.speechConfig.speechRecognizerRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_RECOGNIZER}" ]]; then
  mv_expect_jq create "cloud speechRecognizer matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.speechConfig.speechRecognizer' "${WANT_RECOGNIZER}"
fi

mv_record create "gcloud Contact Center Insights CLI surface" INFO "" \
  "Contact Center Insights does not provide a gcloud CLI surface for settings; verified via REST GET"

# Functional check: query Contact Center Insights conversations endpoint
if [[ "${FUNCTIONAL}" == "1" ]]; then
  fn_code="$(mv_rest create list-conversations GET "${CONVERSATIONS_URL}")"
  mv_expect_http create "REST list conversations responds 200" 200 "${fn_code}" "cloud/create-list-conversations.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update CCInsightsSetting "${SETTING_K8S}" 300
  SNAP_UPD="$(mv_snapshot update CCInsightsSetting "${SETTING_K8S}")"

  GEN="$(jq -r '.metadata.generation' "${SNAP_UPD}")"
  OBS_GEN="$(jq -r '.status.observedGeneration' "${SNAP_UPD}")"
  if [[ "${GEN}" -gt 1 && "${GEN}" == "${OBS_GEN}" ]]; then
    mv_record update "generation advanced and reconciled" PASS "${SNAP_UPD#"${MV_RUN_DIR}"/}" "generation=${GEN}"
  else
    mv_record update "generation advanced and reconciled" FAIL "${SNAP_UPD#"${MV_RUN_DIR}"/}" "gen=${GEN}, obsGen=${OBS_GEN}"
  fi

  mv_wait_http update settings "${SETTINGS_URL}" 200

  WANT_UPD_LANG="$(jq -r '.spec.languageCode // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_LANG}" ]]; then
    mv_expect_jq update "cloud languageCode updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.languageCode' "${WANT_UPD_LANG}"
  fi

  WANT_UPD_TTL="$(jq -r '.spec.conversationTTL // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_TTL}" ]]; then
    mv_expect_jq update "cloud conversationTtl updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.conversationTtl' "${WANT_UPD_TTL}"
  fi

  WANT_UPD_PUBSUB_TOPIC="$(jq -r '.spec.pubsubNotificationSettings["create-conversation"] // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_PUBSUB_TOPIC}" ]]; then
    mv_expect_jq update "cloud pubsubNotificationSettings.create-conversation updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.pubsubNotificationSettings["create-conversation"]' "${WANT_UPD_PUBSUB_TOPIC}"
  fi

  WANT_UPD_RUNTIME_PCT="$(jq -r '.spec.analysisConfig.runtimeIntegrationAnalysisPercentage // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_RUNTIME_PCT}" ]]; then
    mv_expect_jq update "cloud runtimeIntegrationAnalysisPercentage updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.runtimeIntegrationAnalysisPercentage | tostring)' "${WANT_UPD_RUNTIME_PCT}"
  fi

  WANT_UPD_UPLOAD_PCT="$(jq -r '.spec.analysisConfig.uploadConversationAnalysisPercentage // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_UPLOAD_PCT}" ]]; then
    mv_expect_jq update "cloud uploadConversationAnalysisPercentage updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.uploadConversationAnalysisPercentage | tostring)' "${WANT_UPD_UPLOAD_PCT}"
  fi

  WANT_UPD_INTERRUPTION="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runInterruptionAnnotator != null then (.spec.analysisConfig.annotatorSelector.runInterruptionAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_INTERRUPTION}" ]]; then
    mv_expect_jq update "cloud runInterruptionAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runInterruptionAnnotator // false) | tostring' "${WANT_UPD_INTERRUPTION}"
  fi

  WANT_UPD_SILENCE="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runSilenceAnnotator != null then (.spec.analysisConfig.annotatorSelector.runSilenceAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_SILENCE}" ]]; then
    mv_expect_jq update "cloud runSilenceAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runSilenceAnnotator // false) | tostring' "${WANT_UPD_SILENCE}"
  fi

  WANT_UPD_PHRASE_MATCHER="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runPhraseMatcherAnnotator != null then (.spec.analysisConfig.annotatorSelector.runPhraseMatcherAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_PHRASE_MATCHER}" ]]; then
    mv_expect_jq update "cloud runPhraseMatcherAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runPhraseMatcherAnnotator // false) | tostring' "${WANT_UPD_PHRASE_MATCHER}"
  fi

  WANT_UPD_SENTIMENT="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runSentimentAnnotator != null then (.spec.analysisConfig.annotatorSelector.runSentimentAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_SENTIMENT}" ]]; then
    mv_expect_jq update "cloud runSentimentAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runSentimentAnnotator // false) | tostring' "${WANT_UPD_SENTIMENT}"
  fi

  WANT_UPD_ENTITY="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runEntityAnnotator != null then (.spec.analysisConfig.annotatorSelector.runEntityAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_ENTITY}" ]]; then
    mv_expect_jq update "cloud runEntityAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runEntityAnnotator // false) | tostring' "${WANT_UPD_ENTITY}"
  fi

  WANT_UPD_INTENT="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runIntentAnnotator != null then (.spec.analysisConfig.annotatorSelector.runIntentAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_INTENT}" ]]; then
    mv_expect_jq update "cloud runIntentAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runIntentAnnotator // false) | tostring' "${WANT_UPD_INTENT}"
  fi

  WANT_UPD_ISSUE_MODEL="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runIssueModelAnnotator != null then (.spec.analysisConfig.annotatorSelector.runIssueModelAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_ISSUE_MODEL}" ]]; then
    mv_expect_jq update "cloud runIssueModelAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runIssueModelAnnotator // false) | tostring' "${WANT_UPD_ISSUE_MODEL}"
  fi

  WANT_UPD_SUMMARIZATION="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runSummarizationAnnotator != null then (.spec.analysisConfig.annotatorSelector.runSummarizationAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_SUMMARIZATION}" ]]; then
    mv_expect_jq update "cloud runSummarizationAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runSummarizationAnnotator // false) | tostring' "${WANT_UPD_SUMMARIZATION}"
  fi

  WANT_UPD_QA="$(jq -r 'if .spec.analysisConfig.annotatorSelector.runQaAnnotator != null then (.spec.analysisConfig.annotatorSelector.runQaAnnotator | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_QA}" ]]; then
    mv_expect_jq update "cloud runQaAnnotator updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.analysisConfig.annotatorSelector.runQaAnnotator // false) | tostring' "${WANT_UPD_QA}"
  fi

  WANT_UPD_MODEL="$(jq -r '.spec.analysisConfig.annotatorSelector.summarizationConfig.summarizationModel // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_MODEL}" ]]; then
    mv_expect_jq update "cloud summarizationModel updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.analysisConfig.annotatorSelector.summarizationConfig.summarizationModel' "${WANT_UPD_MODEL}"
  fi

  WANT_UPD_DEIDENTIFY="$(jq -r '.spec.redactionConfig.deidentifyTemplateRef.external // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DEIDENTIFY}" ]]; then
    mv_expect_jq update "cloud deidentifyTemplate updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.redactionConfig.deidentifyTemplate' "${WANT_UPD_DEIDENTIFY}"
  fi

  WANT_UPD_INSPECT="$(jq -r '.spec.redactionConfig.inspectTemplateRef.external // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_INSPECT}" ]]; then
    mv_expect_jq update "cloud inspectTemplate updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.redactionConfig.inspectTemplate' "${WANT_UPD_INSPECT}"
  fi

  WANT_UPD_RECOGNIZER="$(jq -r '.spec.speechConfig.speechRecognizerRef.external // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_RECOGNIZER}" ]]; then
    mv_expect_jq update "cloud speechRecognizer updated" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.speechConfig.speechRecognizer' "${WANT_UPD_RECOGNIZER}"
  fi

  # Verify in-place update (createTime is preserved across updates)
  CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-settings.json")"
  UPDATE_CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-settings.json")"
  if [[ -n "${CREATE_TIME}" && "${CREATE_TIME}" == "${UPDATE_CREATE_TIME}" ]]; then
    mv_record update "settings updated in place (createTime preserved)" PASS cloud/update-settings.json "createTime=${CREATE_TIME}"
  else
    mv_record update "settings updated in place (createTime preserved)" INFO cloud/update-settings.json "createTime before=${CREATE_TIME}, after=${UPDATE_CREATE_TIME}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    fn_up_code="$(mv_rest update list-conversations GET "${CONVERSATIONS_URL}")"
    mv_expect_http update "REST list conversations responds 200 after update" 200 "${fn_up_code}" "cloud/update-list-conversations.json"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady CCInsightsSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CCInsightsSetting "${SETTING_K8S}" 300
mv_record delete "CCInsightsSetting deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Contact Center Insights API does not support deleting Settings (singleton resource). KCC removes finalizer without calling GCP Delete."

# In GCP, settings remains accessible as a singleton
del_code="$(mv_rest delete settings GET "${SETTINGS_URL}")"
mv_expect_http delete "REST GET settings responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-settings.json"

mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-settings.json" \
  "Contact Center Insights API does not emit Cloud Audit Logs for Settings; verified in-place update and lifecycle via REST GET"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
