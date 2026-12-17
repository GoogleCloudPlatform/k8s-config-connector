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

# Human-style validation of the DialogflowTransitionRouteGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowtransitionroutegroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowtransitionroutegroup-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing transition route groups)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowtransitionroutegroup/dialogflowtransitionroutegroup-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowTransitionRouteGroup
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
TRG_K8S="dialogflowtransitionroutegroup-${MV_UNIQUE_ID}"

TRG_URL=""
AGENT_URL=""
TRG_LIST_URL=""
AGENT_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents?alt=json"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowtransitionroutegroup "${TRG_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowTransitionRouteGroup "${TRG_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
  fi

  if [[ -n "${TRG_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-trg GET "${TRG_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (transition route group gone)" PASS cloud/cleanup-leakcheck-trg.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (transition route group gone)" FAIL cloud/cleanup-leakcheck-trg.json \
        "could not verify (HTTP ${code}); check manually: ${TRG_URL}"
    else
      mv_record cleanup "no leaked GCP resources (transition route group gone)" FAIL cloud/cleanup-leakcheck-trg.json \
        "HTTP ${code}; clean up manually: DELETE ${TRG_URL}"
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
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  PARSED_AGENT="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='DialogflowCXAgent']; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  if [[ -n "${PARSED_AGENT}" ]]; then
    AGENT_K8S="${PARSED_AGENT}"
  fi
fi

if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
  SNAP_AGENT="$(mv_snapshot deps DialogflowCXAgent "${AGENT_K8S}")"
  AGENT_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_AGENT}")"
  AGENT_ID="${AGENT_NAME##*/}"
  AGENT_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}?alt=json"
  TRG_LIST_URL="https://dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/transitionRouteGroups?%24alt=json%3Benum-encoding%3Dint"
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
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
PARSED_TRG="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])" 2>/dev/null || true)"
if [[ -n "${PARSED_TRG}" ]]; then
  TRG_K8S="${PARSED_TRG}"
fi

mv_apply create "${CREATE}"
mv_wait_ready create DialogflowTransitionRouteGroup "${TRG_K8S}" 300
SNAP="$(mv_snapshot create DialogflowTransitionRouteGroup "${TRG_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"

start=$(date +%s)
while :; do
  mv_rest create list-trgs GET "${TRG_LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.transitionRouteGroups[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-trgs.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListTransitionRouteGroups contains group matching displayName" PASS cloud/create-list-trgs.json "${CLOUD_NAME}"
  TRG_ID="${CLOUD_NAME##*/}"
  TRG_URL="https://dialogflow.googleapis.com/v3/${CLOUD_NAME}?%24alt=json%3Benum-encoding%3Dint"
else
  mv_record create "ListTransitionRouteGroups contains group matching displayName" FAIL cloud/create-list-trgs.json "not found in ${TRG_LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    TRG_ID="${STATUS_REF##*/}"
    TRG_URL="https://dialogflow.googleapis.com/v3/${STATUS_REF}?%24alt=json%3Benum-encoding%3Dint"
  fi
fi

mv_wait_http create trg "${TRG_URL}" 200

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-trg.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if jq -e '.spec.transitionRoutes' "${SNAP}" >/dev/null 2>&1; then
  WANT_ROUTES="$(jq -S -c '.spec.transitionRoutes' "${SNAP}")"
  GOT_ROUTES="$(jq -S -c '[.transitionRoutes[]? | del(.name)]' "${MV_RUN_DIR}/cloud/create-trg.json")"
  mv_expect_eq create "cloud transitionRoutes match spec" "${WANT_ROUTES}" "${GOT_ROUTES}" "cloud/create-trg.json"

  if jq -e '.spec.transitionRoutes[0].condition' "${SNAP}" >/dev/null 2>&1; then
    WANT_COND="$(jq -r '.spec.transitionRoutes[0].condition' "${SNAP}")"
    mv_expect_jq create "cloud transitionRoutes[0].condition matches spec" "${MV_RUN_DIR}/cloud/create-trg.json" '(.transitionRoutes[0].condition // empty)' "${WANT_COND}"
  fi

  if jq -e '.spec.transitionRoutes[0].description' "${SNAP}" >/dev/null 2>&1; then
    WANT_DESC="$(jq -r '.spec.transitionRoutes[0].description' "${SNAP}")"
    mv_expect_jq create "cloud transitionRoutes[0].description matches spec" "${MV_RUN_DIR}/cloud/create-trg.json" '(.transitionRoutes[0].description // empty)' "${WANT_DESC}"
  fi

  if jq -e '.spec.transitionRoutes[0].triggerFulfillment.messages[0].text.text' "${SNAP}" >/dev/null 2>&1; then
    WANT_TEXT="$(jq -c '.spec.transitionRoutes[0].triggerFulfillment.messages[0].text.text' "${SNAP}")"
    GOT_TEXT="$(jq -c '.transitionRoutes[0].triggerFulfillment.messages[0].text.text // empty' "${MV_RUN_DIR}/cloud/create-trg.json")"
    mv_expect_eq create "cloud transitionRoutes[0].triggerFulfillment text matches spec" "${WANT_TEXT}" "${GOT_TEXT}" "cloud/create-trg.json"
  fi
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-trg.json" "no gcloud CLI command for dialogflow cx transition route groups; REST GET and ListTransitionRouteGroups used out of band"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-trgs GET "${TRG_LIST_URL}")"
  mv_expect_http create "REST GET verify-list-trgs returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-trgs.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.transitionRouteGroups[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-trgs.json")"
  mv_expect_eq create "ListTransitionRouteGroups returns created transition route group" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-trgs.json
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowTransitionRouteGroup "${TRG_K8S}" 300
SNAP="$(mv_snapshot update DialogflowTransitionRouteGroup "${TRG_K8S}")"
WANT_GEN=$(( GEN_CREATE + 1 ))
mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"

mv_wait_http update trg "${TRG_URL}" 200

# Compare updated spec fields against cloud response
if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-trg.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
fi

if jq -e '.spec.transitionRoutes' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_ROUTES="$(jq -S -c '.spec.transitionRoutes' "${SNAP}")"
  GOT_UPD_ROUTES="$(jq -S -c '[.transitionRoutes[]? | del(.name)]' "${MV_RUN_DIR}/cloud/update-trg.json")"
  mv_expect_eq update "cloud transitionRoutes updated to new spec" "${WANT_UPD_ROUTES}" "${GOT_UPD_ROUTES}" "cloud/update-trg.json"

  if jq -e '.spec.transitionRoutes[0].condition' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_COND="$(jq -r '.spec.transitionRoutes[0].condition' "${SNAP}")"
    mv_expect_jq update "cloud transitionRoutes[0].condition updated to new spec" "${MV_RUN_DIR}/cloud/update-trg.json" '(.transitionRoutes[0].condition // empty)' "${WANT_UPD_COND}"
  fi

  if jq -e '.spec.transitionRoutes[0].description' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_DESC="$(jq -r '.spec.transitionRoutes[0].description' "${SNAP}")"
    mv_expect_jq update "cloud transitionRoutes[0].description updated to new spec" "${MV_RUN_DIR}/cloud/update-trg.json" '(.transitionRoutes[0].description // empty)' "${WANT_UPD_DESC}"
  fi

  if jq -e '.spec.transitionRoutes[0].triggerFulfillment.messages[0].text.text' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_TEXT="$(jq -c '.spec.transitionRoutes[0].triggerFulfillment.messages[0].text.text' "${SNAP}")"
    GOT_UPD_TEXT="$(jq -c '.transitionRoutes[0].triggerFulfillment.messages[0].text.text // empty' "${MV_RUN_DIR}/cloud/update-trg.json")"
    mv_expect_eq update "cloud transitionRoutes[0].triggerFulfillment text updated to new spec" "${WANT_UPD_TEXT}" "${GOT_UPD_TEXT}" "cloud/update-trg.json"
  fi
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-trgs GET "${TRG_LIST_URL}")"
  mv_expect_http update "REST GET verify-list-trgs returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-trgs.json"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    UPD_NAME="$(jq -r --arg dn "${WANT_UPD_DISPLAY_NAME}" '[.transitionRouteGroups[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-trgs.json")"
    mv_expect_eq update "ListTransitionRouteGroups reflects updated displayName" "${CLOUD_NAME}" "${UPD_NAME}" cloud/update-verify-list-trgs.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowTransitionRouteGroup "${TRG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowTransitionRouteGroup "${TRG_K8S}" 300
mv_wait_http delete trg-gone "${TRG_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-trgs GET "${TRG_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-trgs returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-trgs.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.transitionRouteGroups[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-trgs.json")"
  mv_expect_eq delete "ListTransitionRouteGroups no longer contains deleted transition route group" "" "${FOUND_DELETED}" cloud/delete-verify-list-trgs.json
fi

# Dialogflow CX API does not emit Cloud Audit Log (Admin Activity) entries for
# TransitionRouteGroup child resource mutations (only for top-level Agents).
# Verified delete out of band via REST GET 404 and ListTransitionRouteGroups omission above.
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-trg-gone.json" \
  "Dialogflow CX API does not emit Admin Activity audit logs for TransitionRouteGroup sub-resources; verified via REST GET 404 and ListTransitionRouteGroups"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${AGENT_URL:-}" ]]; then
  mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
  mv_wait_http teardown agent-gone "${AGENT_URL}" 404
fi
