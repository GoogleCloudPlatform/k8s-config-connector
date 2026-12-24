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

# Human-style validation of the DialogflowCXPage controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxpage/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxpage-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing pages)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxpage/dialogflowcxpage-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXPage
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
PAGE_K8S="dialogflowcxpage-maximal-${MV_UNIQUE_ID}"

PAGE_URL=""
PAGES_LIST_URL=""
FLOW_URL=""
AGENT_URL=""
AGENT_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents?alt=json"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxpage "${PAGE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXPage "${PAGE_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
  fi

  if [[ -n "${PAGE_URL:-}" ]]; then
    local pcode
    pcode="$(mv_rest cleanup leakcheck-page GET "${PAGE_URL}")"
    if [[ "${pcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (page gone)" PASS cloud/cleanup-leakcheck-page.json "HTTP 404"
    elif [[ "${pcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (page gone)" FAIL cloud/cleanup-leakcheck-page.json \
        "could not verify (HTTP ${pcode}); check manually: ${PAGE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (page gone)" FAIL cloud/cleanup-leakcheck-page.json \
        "HTTP ${pcode}; clean up manually: DELETE ${PAGE_URL}"
    fi
  fi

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
# DialogflowCXPage resides under a flow (typically Default Start Flow 00000000-0000-0000-0000-000000000000)
# within a DialogflowCXAgent.
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  AGENT_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='DialogflowCXAgent']; print(docs[0]['metadata']['name'] if docs else '${AGENT_K8S}')")"
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
else
  mkdir -p "${MV_RUN_DIR}/rendered"
  DEPS="${MV_RUN_DIR}/rendered/dependencies.yaml"
  cat <<EOF >"${DEPS}"
apiVersion: dialogflowcx.cnrm.cloud.google.com/v1alpha1
kind: DialogflowCXAgent
metadata:
  annotations:
    cnrm.cloud.google.com/reconciler: direct
  name: ${AGENT_K8S}
spec:
  projectRef:
    external: ${GCP_PROJECT_ID}
  displayName: agent-${MV_UNIQUE_ID}
  location: global
  defaultLanguageCode: en
  timeZone: America/New_York
EOF
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
fi

SNAP_AGENT="$(mv_snapshot deps DialogflowCXAgent "${AGENT_K8S}")"
AGENT_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_AGENT}")"
AGENT_ID="${AGENT_NAME##*/}"
AGENT_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}?alt=json"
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

# The default start flow is automatically created by Dialogflow CX for any agent:
FLOW_ID="00000000-0000-0000-0000-000000000000"
FLOW_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/flows/${FLOW_ID}?alt=json"
PAGES_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/flows/${FLOW_ID}/pages?alt=json"
mv_wait_http deps default-start-flow "${FLOW_URL}" 200

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
PAGE_K8S="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])")"

# If parent in create.yaml points to a placeholder agent, replace placeholder agent ID with the real created AGENT_ID
sed -i -E "s|(parent:[[:space:]]*\"?.*agents/)[^ /\"']+(\"?)|\\1${AGENT_ID}\\2|g" "${CREATE}"

mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXPage "${PAGE_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXPage "${PAGE_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
STATUS_NAME="$(jq -r '.status.name // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"

start=$(date +%s)
while :; do
  mv_rest create list-pages GET "${PAGES_LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.pages[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-pages.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListPages contains page matching displayName" PASS cloud/create-list-pages.json "${CLOUD_NAME}"
  PAGE_ID="${CLOUD_NAME##*/}"
  PAGE_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
else
  mv_record create "ListPages contains page matching displayName" FAIL cloud/create-list-pages.json "not found in ${PAGES_LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    PAGE_ID="${CLOUD_NAME##*/}"
    PAGE_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
  fi
fi

# Verify status.name and status.externalRef parity with cloud resource
# Backward compatibility in DialogflowCXPage: status.name can be short page UUID or full name.
if [[ -n "${STATUS_NAME}" && -n "${PAGE_ID}" ]]; then
  if [[ "${STATUS_NAME}" == "${PAGE_ID}" || "${STATUS_NAME}" == "${CLOUD_NAME}" ]]; then
    mv_record create "status.name matches cloud page ID or full name" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME}"
  else
    mv_record create "status.name matches cloud page ID or full name" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "expected ${PAGE_ID} or ${CLOUD_NAME}, got ${STATUS_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create page "${PAGE_URL}" 200

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-page.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_PARENT="$(jq -r '.spec.parent // empty' "${SNAP}")"
CLOUD_PARENT="${CLOUD_NAME%/pages/*}"
if [[ -n "${WANT_PARENT}" ]]; then
  mv_expect_eq create "cloud parent matches spec" "${WANT_PARENT}" "${CLOUD_PARENT}" cloud/create-page.json
fi

# entryFulfillment
if jq -e '.spec.entryFulfillment' "${SNAP}" >/dev/null 2>&1; then
  # entryFulfillment.messages
  if jq -e '.spec.entryFulfillment.messages' "${SNAP}" >/dev/null 2>&1; then
    WANT_MSGS="$(jq -S -c '.spec.entryFulfillment.messages' "${SNAP}")"
    GOT_MSGS="$(jq -S -c '.entryFulfillment.messages' "${MV_RUN_DIR}/cloud/create-page.json")"
    mv_expect_eq create "cloud entryFulfillment.messages matches spec" "${WANT_MSGS}" "${GOT_MSGS}" cloud/create-page.json
  fi
  # entryFulfillment.setParameterActions
  if jq -e '.spec.entryFulfillment.setParameterActions' "${SNAP}" >/dev/null 2>&1; then
    WANT_PARAMS="$(jq -S -c '[.spec.entryFulfillment.setParameterActions[]? | {parameter: .parameter, value: (.value | fromjson? // .value)}] | sort_by(.parameter)' "${SNAP}")"
    GOT_PARAMS="$(jq -S -c '[.entryFulfillment.setParameterActions[]? | {parameter: .parameter, value: .value}] | sort_by(.parameter)' "${MV_RUN_DIR}/cloud/create-page.json")"
    mv_expect_eq create "cloud entryFulfillment.setParameterActions matches spec" "${WANT_PARAMS}" "${GOT_PARAMS}" cloud/create-page.json
  fi
fi

# transitionRoutes
if jq -e '.spec.transitionRoutes' "${SNAP}" >/dev/null 2>&1; then
  # Transition routes have server-generated names; compare condition and triggerFulfillment messages
  WANT_TR="$(jq -c '[.spec.transitionRoutes[]? | {condition: .condition, messages: .triggerFulfillment.messages}] | sort_by(.condition)' "${SNAP}")"
  GOT_TR="$(jq -c '[.transitionRoutes[]? | {condition: .condition, messages: .triggerFulfillment.messages}] | sort_by(.condition)' "${MV_RUN_DIR}/cloud/create-page.json")"
  mv_expect_eq create "cloud transitionRoutes matches spec" "${WANT_TR}" "${GOT_TR}" cloud/create-page.json
fi

# eventHandlers
if jq -e '.spec.eventHandlers' "${SNAP}" >/dev/null 2>&1; then
  # Event handlers have server-generated names; compare event and triggerFulfillment messages
  WANT_EH="$(jq -c '[.spec.eventHandlers[]? | {event: .event, messages: .triggerFulfillment.messages}] | sort_by(.event)' "${SNAP}")"
  GOT_EH="$(jq -c '[.eventHandlers[]? | {event: .event, messages: .triggerFulfillment.messages}] | sort_by(.event)' "${MV_RUN_DIR}/cloud/create-page.json")"
  mv_expect_eq create "cloud eventHandlers matches spec" "${WANT_EH}" "${GOT_EH}" cloud/create-page.json
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-page.json" \
  "no gcloud CLI command for dialogflow cx pages; REST GET and ListPages used out of band"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-pages GET "${PAGES_LIST_URL}")"
  mv_expect_http create "REST GET verify-list-pages returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-pages.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.pages[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-pages.json")"
  mv_expect_eq create "ListPages returns created page" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-pages.json
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
# If parent points to an agent, replace placeholder agent ID with the real created AGENT_ID
sed -i -E "s|(parent:[[:space:]]*\"?.*agents/)[^ /\"']+(\"?)|\\1${AGENT_ID}\\2|g" "${UPDATE}"

mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowCXPage "${PAGE_K8S}" 300
SNAP="$(mv_snapshot update DialogflowCXPage "${PAGE_K8S}")"
WANT_GEN=$(( GEN_CREATE + 1 ))
mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

mv_wait_http update page "${PAGE_URL}" 200

# Compare updated spec fields against cloud response
WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" != "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-page.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
elif [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName unchanged" "${MV_RUN_DIR}/cloud/update-page.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_UPD_PARENT="$(jq -r '.spec.parent // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_PARENT}" ]]; then
  mv_expect_eq update "cloud parent unchanged" "${WANT_UPD_PARENT}" "${CLOUD_PARENT}" cloud/update-page.json
fi

# updated entryFulfillment
if jq -e '.spec.entryFulfillment' "${SNAP}" >/dev/null 2>&1; then
  if jq -e '.spec.entryFulfillment.messages' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_MSGS="$(jq -S -c '.spec.entryFulfillment.messages' "${SNAP}")"
    GOT_UPD_MSGS="$(jq -S -c '.entryFulfillment.messages' "${MV_RUN_DIR}/cloud/update-page.json")"
    mv_expect_eq update "cloud entryFulfillment.messages updated to new spec" "${WANT_UPD_MSGS}" "${GOT_UPD_MSGS}" cloud/update-page.json
  fi
  if jq -e '.spec.entryFulfillment.setParameterActions' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_PARAMS="$(jq -S -c '[.spec.entryFulfillment.setParameterActions[]? | {parameter: .parameter, value: (.value | fromjson? // .value)}] | sort_by(.parameter)' "${SNAP}")"
    GOT_UPD_PARAMS="$(jq -S -c '[.entryFulfillment.setParameterActions[]? | {parameter: .parameter, value: .value}] | sort_by(.parameter)' "${MV_RUN_DIR}/cloud/update-page.json")"
    mv_expect_eq update "cloud entryFulfillment.setParameterActions updated to new spec" "${WANT_UPD_PARAMS}" "${GOT_UPD_PARAMS}" cloud/update-page.json
  fi
fi

# updated transitionRoutes
if jq -e '.spec.transitionRoutes' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_TR="$(jq -c '[.spec.transitionRoutes[]? | {condition: .condition, messages: .triggerFulfillment.messages}] | sort_by(.condition)' "${SNAP}")"
  GOT_UPD_TR="$(jq -c '[.transitionRoutes[]? | {condition: .condition, messages: .triggerFulfillment.messages}] | sort_by(.condition)' "${MV_RUN_DIR}/cloud/update-page.json")"
  mv_expect_eq update "cloud transitionRoutes updated to new spec" "${WANT_UPD_TR}" "${GOT_UPD_TR}" cloud/update-page.json
fi

# updated eventHandlers
if jq -e '.spec.eventHandlers' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_EH="$(jq -c '[.spec.eventHandlers[]? | {event: .event, messages: .triggerFulfillment.messages}] | sort_by(.event)' "${SNAP}")"
  GOT_UPD_EH="$(jq -c '[.eventHandlers[]? | {event: .event, messages: .triggerFulfillment.messages}] | sort_by(.event)' "${MV_RUN_DIR}/cloud/update-page.json")"
  mv_expect_eq update "cloud eventHandlers updated to new spec" "${WANT_UPD_EH}" "${GOT_UPD_EH}" cloud/update-page.json
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-pages GET "${PAGES_LIST_URL}")"
  mv_expect_http update "REST GET verify-list-pages returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-pages.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.pages[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-pages.json")"
  mv_expect_eq update "ListPages reflects updated page" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/update-verify-list-pages.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXPage "${PAGE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXPage "${PAGE_K8S}" 300
mv_wait_http delete page-gone "${PAGE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-pages GET "${PAGES_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-pages returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-pages.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.pages[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-pages.json")"
  mv_expect_eq delete "ListPages no longer contains deleted page" "" "${FOUND_DELETED}" cloud/delete-verify-list-pages.json
fi

# Dialogflow CX API does not emit Cloud Audit Log (Admin Activity) entries for
# Page child resource mutations (only for top-level Agents).
# Verified delete out of band via REST GET 404 and ListPages omission above.
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-page-gone.json" \
  "Dialogflow CX API does not emit Admin Activity audit logs for Page sub-resources; verified via REST GET 404 and ListPages"

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http teardown agent-gone "${AGENT_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
