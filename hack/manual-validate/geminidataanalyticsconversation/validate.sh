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

# Human-style validation of the GeminiDataAnalyticsConversation controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/geminidataanalyticsconversation/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the geminidataanalyticsconversation-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (list conversations via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/geminidataanalytics/v1alpha1/geminidataanalyticsconversation/geminidataanalyticsconversation-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init GeminiDataAnalyticsConversation
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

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

CONVERSATION_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
CONVERSATION_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
CONVERSATION_ID="${CONVERSATION_ID:-${CONVERSATION_K8S}}"

LOCATION="$( (grep -A 5 'spec:' "${CREATE}" | grep -m1 '^[[:space:]]*location:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-global}"

if [[ -n "${LOCATION}" && "${LOCATION}" != "global" ]]; then
  CONVERSATION_HOST="geminidataanalytics.${LOCATION}.rep.googleapis.com"
else
  CONVERSATION_HOST="geminidataanalytics.googleapis.com"
fi
CONVERSATION_BASE="https://${CONVERSATION_HOST}/v1beta/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CONVERSATION_URL="${CONVERSATION_BASE}/conversations/${CONVERSATION_ID}"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/conversations/${CONVERSATION_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get geminidataanalyticsconversation "${CONVERSATION_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup GeminiDataAnalyticsConversation "${CONVERSATION_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      :
    fi
  fi

  if [[ -n "${CONVERSATION_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-conversation GET "${CONVERSATION_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (conversation gone)" PASS cloud/cleanup-leakcheck-conversation.json "HTTP 404"
    elif [[ "${code}" == "200" ]]; then
      mv_record cleanup "no leaked GCP resources (conversation gone)" FAIL cloud/cleanup-leakcheck-conversation.json \
        "HTTP 200; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CONVERSATION_URL}"
    else
      mv_record cleanup "no leaked GCP resources (conversation gone)" FAIL cloud/cleanup-leakcheck-conversation.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CONVERSATION_URL}"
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
mv_enable_apis setup geminidataanalytics.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create GeminiDataAnalyticsConversation "${CONVERSATION_K8S}" 300

mv_wait_http create conversation-get "${CONVERSATION_URL}" 200

# gcloud CLI tool availability check
mv_record create "gcloud surface for GeminiDataAnalyticsConversation" INFO "" "no gcloud CLI for Gemini Data Analytics Conversation (geminidataanalytics.googleapis.com); using raw REST"

SNAP="$(mv_snapshot create GeminiDataAnalyticsConversation "${CONVERSATION_K8S}")"

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-conversation-get.json" ".name" "${EXPECTED_NAME}"

WANT_AGENT="$(jq -r '.spec.agentRefs[0].external // empty' "${SNAP}")"
if [[ -z "${WANT_AGENT}" ]]; then
  WANT_AGENT_NAME="$(jq -r '.spec.agentRefs[0].name // empty' "${SNAP}")"
  if [[ -n "${WANT_AGENT_NAME}" ]]; then
    WANT_AGENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/dataAgents/${WANT_AGENT_NAME}"
  fi
fi
if [[ -n "${WANT_AGENT}" ]]; then
  mv_expect_jq create "cloud agent matches spec" "${MV_RUN_DIR}/cloud/create-conversation-get.json" ".agents[0]" "${WANT_AGENT}"
fi

for k in $(jq -r '.spec.labels | keys[]? // empty' "${SNAP}"); do
  val="$(jq -r ".spec.labels[\"${k}\"]" "${SNAP}")"
  mv_expect_jq create "cloud label '${k}' matches spec" "${MV_RUN_DIR}/cloud/create-conversation-get.json" ".labels[\"${k}\"]" "${val}"
done

# Functional check: list conversations and verify created conversation is present
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-conversations GET "${CONVERSATION_BASE}/conversations")"
  mv_expect_http create "REST GET list-conversations returns 200" 200 "${LIST_CODE}" "cloud/create-list-conversations.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.conversations[]? | select(.name == $NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-conversations.json")"
  mv_expect_eq create "List conversations contains created conversation" "${EXPECTED_NAME}" "${FOUND_NAME}" "cloud/create-list-conversations.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update GeminiDataAnalyticsConversation "${CONVERSATION_K8S}" 300

  mv_wait_http update conversation-get "${CONVERSATION_URL}" 200

  SNAP_UPDATE="$(mv_snapshot update GeminiDataAnalyticsConversation "${CONVERSATION_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation // empty' "2"
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" "GeminiDataAnalyticsConversation has no mutable spec fields and is immutable on GCP; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady GeminiDataAnalyticsConversation "${CONVERSATION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete GeminiDataAnalyticsConversation "${CONVERSATION_K8S}" 300

mv_wait_http delete conversation-get "${CONVERSATION_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-conversations GET "${CONVERSATION_BASE}/conversations")"
  mv_expect_http delete "REST GET list-conversations returns 200" 200 "${LIST_CODE}" "cloud/delete-list-conversations.json"
  FOUND_DELETED="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.conversations[]? | select(.name == $NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-conversations.json")"
  mv_expect_eq delete "List conversations no longer contains deleted conversation" "" "${FOUND_DELETED}" "cloud/delete-list-conversations.json"
fi

# Audit log check: DataChatService does not emit Admin Activity audit logs for conversations in GCP
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-conversation-get.json" "geminidataanalytics.googleapis.com DataChatService does not emit Admin Activity audit logs for conversations; verified deletion via REST GET 404 and ListConversations"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
