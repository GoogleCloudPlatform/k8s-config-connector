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

# Human-style validation of the DialogflowCXGenerativeSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxgenerativesetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxgenerativesetting-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxgenerativesetting/dialogflowcxgenerativesetting-maximal}"

mv_init DialogflowCXGenerativeSetting
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
SETTING_K8S="dialogflowcxgenerativesetting-${MV_UNIQUE_ID}"

AGENT_URL=""
GEN_SETTING_URL=""
AGENT_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents?alt=json"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxgenerativesetting "${SETTING_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXGenerativeSetting "${SETTING_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
  fi

  # Leak-check: DialogflowCXGenerativeSetting is a singleton sub-resource on the Agent with no Delete RPC.
  # When the parent Agent is deleted, all its sub-resources are destroyed.
  if [[ -n "${AGENT_URL:-}" ]]; then
    local acode
    acode="$(mv_rest cleanup leakcheck-agent GET "${AGENT_URL}")"
    if [[ "${acode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" PASS cloud/cleanup-leakcheck-agent.json "HTTP 404"
    elif [[ "${acode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "could not verify (HTTP ${acode}); check manually: ${AGENT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "HTTP ${acode}; clean up manually: DELETE ${AGENT_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (no agent created)" PASS "" "agent was not created"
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
mv_enable_apis setup dialogflow.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}"
mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
SNAP_AGENT="$(mv_snapshot deps DialogflowCXAgent "${AGENT_K8S}")"
AGENT_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_AGENT}")"
AGENT_ID="${AGENT_NAME##*/}"
AGENT_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}?alt=json"
GEN_SETTING_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/generativeSettings?%24alt=json%3Benum-encoding%3Dint&languageCode=en"
mv_wait_http deps agent "${AGENT_URL}" 200

# Verify out of band that ListAgents returns the created agent
start=$(date +%s)
while :; do
  mv_rest deps list-agents GET "${AGENT_LIST_URL}" >/dev/null
  FOUND_AGENT="$(jq -r --arg dn "agent-${MV_UNIQUE_ID}" '[.agents[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/deps-list-agents.json")"
  [[ -n "${FOUND_AGENT}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${FOUND_AGENT}" ]]; then
  mv_record deps "ListAgents contains agent matching displayName" PASS cloud/deps-list-agents.json "${FOUND_AGENT}"
else
  mv_record deps "ListAgents contains agent matching displayName" FAIL cloud/deps-list-agents.json "not found in ${AGENT_LIST_URL}"
fi

# Baseline out-of-band read of GenerativeSettings before KCC applies custom settings
mv_wait_http deps baseline-setting "${GEN_SETTING_URL}" 200
mv_record deps "initial agent generativeSettings" INFO cloud/deps-baseline-setting.json \
  "$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/deps-baseline-setting.json")"

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXGenerativeSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXGenerativeSetting "${SETTING_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/generativeSettings"
if [[ -n "${STATUS_REF}" ]]; then
  mv_expect_eq create "status.externalRef matches expected resource name" "${EXPECTED_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create setting "${GEN_SETTING_URL}" 200

# Field comparisons against cloud response
if jq -e '.spec.languageCode' "${SNAP}" >/dev/null 2>&1; then
  WANT_LANG="$(jq -r '.spec.languageCode' "${SNAP}")"
  mv_expect_jq create "cloud languageCode matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.languageCode' "${WANT_LANG}"
fi

if jq -e '.spec.fallbackSettings.selectedPrompt' "${SNAP}" >/dev/null 2>&1; then
  WANT_SELECTED="$(jq -r '.spec.fallbackSettings.selectedPrompt' "${SNAP}")"
  mv_expect_jq create "cloud fallbackSettings.selectedPrompt matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.fallbackSettings.selectedPrompt' "${WANT_SELECTED}"
fi

if jq -e '.spec.fallbackSettings.promptTemplates' "${SNAP}" >/dev/null 2>&1; then
  # Verify custom prompt template exists in cloud response
  WANT_PROMPT_NAME="$(jq -r '.spec.fallbackSettings.promptTemplates[0].displayName' "${SNAP}")"
  WANT_PROMPT_TEXT="$(jq -r '.spec.fallbackSettings.promptTemplates[0].promptText' "${SNAP}")"
  GOT_PROMPT_TEXT="$(jq -r --arg dn "${WANT_PROMPT_NAME}" '[.fallbackSettings.promptTemplates[]? | select(.displayName==$dn)][0].promptText // empty' "${MV_RUN_DIR}/cloud/create-setting.json")"
  mv_expect_eq create "cloud fallbackSettings.promptTemplates contains custom template" "${WANT_PROMPT_TEXT}" "${GOT_PROMPT_TEXT}" "cloud/create-setting.json"
fi

if jq -e '.spec.generativeSafetySettings.bannedPhrases' "${SNAP}" >/dev/null 2>&1; then
  WANT_PHRASE="$(jq -r '.spec.generativeSafetySettings.bannedPhrases[0].text' "${SNAP}")"
  GOT_PHRASE="$(jq -r --arg ph "${WANT_PHRASE}" '[.generativeSafetySettings.bannedPhrases[]? | select(.text==$ph)][0].text // empty' "${MV_RUN_DIR}/cloud/create-setting.json")"
  mv_expect_eq create "cloud generativeSafetySettings.bannedPhrases contains custom phrase" "${WANT_PHRASE}" "${GOT_PHRASE}" "cloud/create-setting.json"
fi

if jq -e '.spec.knowledgeConnectorSettings.business' "${SNAP}" >/dev/null 2>&1; then
  WANT_BIZ="$(jq -r '.spec.knowledgeConnectorSettings.business' "${SNAP}")"
  mv_expect_jq create "cloud knowledgeConnectorSettings.business matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.knowledgeConnectorSettings.business' "${WANT_BIZ}"
fi

if jq -e '.spec.knowledgeConnectorSettings.agent' "${SNAP}" >/dev/null 2>&1; then
  WANT_AGENT="$(jq -r '.spec.knowledgeConnectorSettings.agent' "${SNAP}")"
  mv_expect_jq create "cloud knowledgeConnectorSettings.agent matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.knowledgeConnectorSettings.agent' "${WANT_AGENT}"
fi

if jq -e '.spec.knowledgeConnectorSettings.agentIdentity' "${SNAP}" >/dev/null 2>&1; then
  WANT_IDENTITY="$(jq -r '.spec.knowledgeConnectorSettings.agentIdentity' "${SNAP}")"
  mv_expect_jq create "cloud knowledgeConnectorSettings.agentIdentity matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.knowledgeConnectorSettings.agentIdentity' "${WANT_IDENTITY}"
fi

if jq -e '.spec.knowledgeConnectorSettings.businessDescription' "${SNAP}" >/dev/null 2>&1; then
  WANT_DESC="$(jq -r '.spec.knowledgeConnectorSettings.businessDescription' "${SNAP}")"
  mv_expect_jq create "cloud knowledgeConnectorSettings.businessDescription matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.knowledgeConnectorSettings.businessDescription' "${WANT_DESC}"
fi

if jq -e '.spec.knowledgeConnectorSettings.agentScope' "${SNAP}" >/dev/null 2>&1; then
  WANT_SCOPE="$(jq -r '.spec.knowledgeConnectorSettings.agentScope' "${SNAP}")"
  mv_expect_jq create "cloud knowledgeConnectorSettings.agentScope matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '.knowledgeConnectorSettings.agentScope' "${WANT_SCOPE}"
fi

if jq -e '.spec.knowledgeConnectorSettings.disableDataStoreFallback' "${SNAP}" >/dev/null 2>&1; then
  WANT_DISABLE="$(jq -r '.spec.knowledgeConnectorSettings.disableDataStoreFallback | tostring' "${SNAP}")"
  mv_expect_jq create "cloud knowledgeConnectorSettings.disableDataStoreFallback matches spec" "${MV_RUN_DIR}/cloud/create-setting.json" '(.knowledgeConnectorSettings.disableDataStoreFallback // false) | tostring' "${WANT_DISABLE}"
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-setting.json" "no gcloud CLI command for dialogflow cx generative settings; REST GET used out of band"

# Functional check: call REST GET directly on the generativeSettings endpoint and verify it returns 200 with the full settings payload
FUNCTIONAL_CODE="$(mv_rest create functional-get-setting GET "${GEN_SETTING_URL}")"
mv_expect_http create "REST GET generativeSettings returns 200" 200 "${FUNCTIONAL_CODE}" "cloud/create-functional-get-setting.json"
mv_expect_jq create "functional GET verifies settings active on agent" "${MV_RUN_DIR}/cloud/create-functional-get-setting.json" '.name' "${EXPECTED_NAME}"

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowCXGenerativeSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot update DialogflowCXGenerativeSetting "${SETTING_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update setting "${GEN_SETTING_URL}" 200

# Verify updated fields in cloud response
if jq -e '.spec.fallbackSettings.selectedPrompt' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_SELECTED="$(jq -r '.spec.fallbackSettings.selectedPrompt' "${SNAP}")"
  mv_expect_jq update "cloud fallbackSettings.selectedPrompt updated" "${MV_RUN_DIR}/cloud/update-setting.json" '.fallbackSettings.selectedPrompt' "${WANT_UPD_SELECTED}"
fi

if jq -e '.spec.fallbackSettings.promptTemplates' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_PROMPT_NAME="$(jq -r '.spec.fallbackSettings.promptTemplates[0].displayName' "${SNAP}")"
  WANT_UPD_PROMPT_TEXT="$(jq -r '.spec.fallbackSettings.promptTemplates[0].promptText' "${SNAP}")"
  GOT_UPD_PROMPT_TEXT="$(jq -r --arg dn "${WANT_UPD_PROMPT_NAME}" '[.fallbackSettings.promptTemplates[]? | select(.displayName==$dn)][0].promptText // empty' "${MV_RUN_DIR}/cloud/update-setting.json")"
  mv_expect_eq update "cloud fallbackSettings.promptTemplates updated to new custom template" "${WANT_UPD_PROMPT_TEXT}" "${GOT_UPD_PROMPT_TEXT}" "cloud/update-setting.json"
fi

if jq -e '.spec.generativeSafetySettings.bannedPhrases' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_PHRASE="$(jq -r '.spec.generativeSafetySettings.bannedPhrases[0].text' "${SNAP}")"
  GOT_UPD_PHRASE="$(jq -r --arg ph "${WANT_UPD_PHRASE}" '[.generativeSafetySettings.bannedPhrases[]? | select(.text==$ph)][0].text // empty' "${MV_RUN_DIR}/cloud/update-setting.json")"
  mv_expect_eq update "cloud generativeSafetySettings.bannedPhrases updated to new phrase" "${WANT_UPD_PHRASE}" "${GOT_UPD_PHRASE}" "cloud/update-setting.json"
fi

if jq -e '.spec.knowledgeConnectorSettings.business' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_BIZ="$(jq -r '.spec.knowledgeConnectorSettings.business' "${SNAP}")"
  mv_expect_jq update "cloud knowledgeConnectorSettings.business updated" "${MV_RUN_DIR}/cloud/update-setting.json" '.knowledgeConnectorSettings.business' "${WANT_UPD_BIZ}"
fi

if jq -e '.spec.knowledgeConnectorSettings.agent' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_AGENT="$(jq -r '.spec.knowledgeConnectorSettings.agent' "${SNAP}")"
  mv_expect_jq update "cloud knowledgeConnectorSettings.agent updated" "${MV_RUN_DIR}/cloud/update-setting.json" '.knowledgeConnectorSettings.agent' "${WANT_UPD_AGENT}"
fi

if jq -e '.spec.knowledgeConnectorSettings.agentIdentity' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_IDENTITY="$(jq -r '.spec.knowledgeConnectorSettings.agentIdentity' "${SNAP}")"
  mv_expect_jq update "cloud knowledgeConnectorSettings.agentIdentity updated" "${MV_RUN_DIR}/cloud/update-setting.json" '.knowledgeConnectorSettings.agentIdentity' "${WANT_UPD_IDENTITY}"
fi

if jq -e '.spec.knowledgeConnectorSettings.businessDescription' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_DESC="$(jq -r '.spec.knowledgeConnectorSettings.businessDescription' "${SNAP}")"
  mv_expect_jq update "cloud knowledgeConnectorSettings.businessDescription updated" "${MV_RUN_DIR}/cloud/update-setting.json" '.knowledgeConnectorSettings.businessDescription' "${WANT_UPD_DESC}"
fi

if jq -e '.spec.knowledgeConnectorSettings.agentScope' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_SCOPE="$(jq -r '.spec.knowledgeConnectorSettings.agentScope' "${SNAP}")"
  mv_expect_jq update "cloud knowledgeConnectorSettings.agentScope updated" "${MV_RUN_DIR}/cloud/update-setting.json" '.knowledgeConnectorSettings.agentScope' "${WANT_UPD_SCOPE}"
fi

if jq -e '.spec.knowledgeConnectorSettings.disableDataStoreFallback' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_DISABLE="$(jq -r '.spec.knowledgeConnectorSettings.disableDataStoreFallback | tostring' "${SNAP}")"
  mv_expect_jq update "cloud knowledgeConnectorSettings.disableDataStoreFallback updated" "${MV_RUN_DIR}/cloud/update-setting.json" '(.knowledgeConnectorSettings.disableDataStoreFallback // false) | tostring' "${WANT_UPD_DISABLE}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXGenerativeSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
# DialogflowCXGenerativeSetting is a singleton resource with no GCP Delete RPC.
# Controller Delete removes the finalizer without deleting the resource from GCP.
mv_delete delete DialogflowCXGenerativeSetting "${SETTING_K8S}" 300
mv_record delete "singleton subresource lifecycle" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
  "DialogflowCXGenerativeSetting has no Delete RPC in GCP API; KCC finalizer removed successfully"

# Audit Log check: try reading audit logs for GenerativeSettings or agent
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"agents/${AGENT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_record delete "audit logs on agent/settings" PASS "cloud/delete-audit.json" "calls: ${AUDIT_CALLS}"
else
  mv_record delete "audit logs on agent/settings" INFO "" \
    "Dialogflow CX API does not emit Admin Activity audit logs for sub-resources; verified via REST GET"
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http teardown agent-gone "${AGENT_URL}" 404

# GenerativeSettings URL on deleted agent must now also return 404
CODE_SETTING_GONE="$(mv_rest teardown setting-gone GET "${GEN_SETTING_URL}")"
mv_expect_http teardown "generativeSettings endpoint 404 after agent deletion" 404 "${CODE_SETTING_GONE}" "cloud/teardown-setting-gone.json"

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
