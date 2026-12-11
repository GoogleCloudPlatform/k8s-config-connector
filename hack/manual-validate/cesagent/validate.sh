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

# Human-style validation of the CesAgent controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cesagent/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cesagent-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing agents via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/ces/v1alpha1/cesagent/cesagent-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CesAgent
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixtures so out-of-band checks never ask KCC.
APP_K8S="$( (grep -A 5 'kind:[[:space:]]*CESApp' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
APP_ID="$( (grep -A 10 'kind:[[:space:]]*CESApp' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
APP_ID="${APP_ID:-${APP_K8S}}"
LOCATION="$( (grep -A 10 'kind:[[:space:]]*CESApp' "${DEPS}" | grep -m1 '^[[:space:]]*location:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us}"

TOOL_K8S="$( (grep -A 5 'kind:[[:space:]]*CESTool' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
TOOL_ID="$( (grep -A 10 'kind:[[:space:]]*CESTool' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
TOOL_ID="${TOOL_ID:-${TOOL_K8S}}"

GUARDRAIL_K8S="$( (grep -A 5 'kind:[[:space:]]*CESGuardrail' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
GUARDRAIL_ID="$( (grep -A 10 'kind:[[:space:]]*CESGuardrail' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
GUARDRAIL_ID="${GUARDRAIL_ID:-${GUARDRAIL_K8S}}"

TOOLSET_K8S="$( (grep -A 5 'kind:[[:space:]]*CESToolset' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
TOOLSET_ID="$( (grep -A 10 'kind:[[:space:]]*CESToolset' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
TOOLSET_ID="${TOOLSET_ID:-${TOOLSET_K8S}}"

CHILD_AGENT_K8S="$( (grep -A 5 'kind:[[:space:]]*CesAgent' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
CHILD_AGENT_ID="$( (grep -A 10 'kind:[[:space:]]*CesAgent' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
CHILD_AGENT_ID="${CHILD_AGENT_ID:-${CHILD_AGENT_K8S}}"

AGENT_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
AGENT_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
AGENT_ID="${AGENT_ID:-${AGENT_K8S}}"

CES_BASE="https://ces.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
APP_URL="${CES_BASE}/apps/${APP_ID}"
TOOL_URL="${APP_URL}/tools/${TOOL_ID}"
GUARDRAIL_URL="${APP_URL}/guardrails/${GUARDRAIL_ID}"
TOOLSET_URL="${APP_URL}/toolsets/${TOOLSET_ID}"
CHILD_AGENT_URL="${APP_URL}/agents/${CHILD_AGENT_ID}"
AGENT_URL="${APP_URL}/agents/${AGENT_ID}"
AGENT_LIST_URL="${APP_URL}/agents"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/apps/${APP_ID}/agents/${AGENT_ID}"
EXPECTED_CHILD_AGENT_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/apps/${APP_ID}/agents/${CHILD_AGENT_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cesagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CesAgent "${AGENT_K8S}" 300
    if [[ -n "${CHILD_AGENT_K8S}" ]]; then
      mv_kubectl get cesagent "${CHILD_AGENT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CesAgent "${CHILD_AGENT_K8S}" 300
    fi
    if [[ -n "${TOOLSET_K8S}" ]]; then
      mv_kubectl get cestoolset "${TOOLSET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CESToolset "${TOOLSET_K8S}" 300
    fi
    if [[ -n "${GUARDRAIL_K8S}" ]]; then
      mv_kubectl get cesguardrail "${GUARDRAIL_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CESGuardrail "${GUARDRAIL_K8S}" 300
    fi
    if [[ -n "${TOOL_K8S}" ]]; then
      mv_kubectl get cestool "${TOOL_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CESTool "${TOOL_K8S}" 300
    fi
    if [[ -n "${APP_K8S}" ]]; then
      mv_kubectl get cesapp "${APP_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CESApp "${APP_K8S}" 300
    fi
  fi

  # Leak checks via REST
  if [[ -n "${AGENT_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-agent GET "${AGENT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" PASS cloud/cleanup-leakcheck-agent.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${AGENT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "HTTP ${code}; clean up manually: DELETE ${AGENT_URL}"
    fi
  fi

  if [[ -n "${CHILD_AGENT_URL:-}" ]]; then
    local ccode
    ccode="$(mv_rest cleanup leakcheck-child-agent GET "${CHILD_AGENT_URL}")"
    if [[ "${ccode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (child agent gone)" PASS cloud/cleanup-leakcheck-child-agent.json "HTTP 404"
    elif [[ "${ccode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (child agent gone)" FAIL cloud/cleanup-leakcheck-child-agent.json \
        "could not verify (HTTP ${ccode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CHILD_AGENT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (child agent gone)" FAIL cloud/cleanup-leakcheck-child-agent.json \
        "HTTP ${ccode}; clean up manually: DELETE ${CHILD_AGENT_URL}"
    fi
  fi

  if [[ -n "${TOOLSET_URL:-}" ]]; then
    local tcode
    tcode="$(mv_rest cleanup leakcheck-toolset GET "${TOOLSET_URL}")"
    if [[ "${tcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (toolset gone)" PASS cloud/cleanup-leakcheck-toolset.json "HTTP 404"
    elif [[ "${tcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (toolset gone)" FAIL cloud/cleanup-leakcheck-toolset.json \
        "could not verify (HTTP ${tcode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TOOLSET_URL}"
    else
      mv_record cleanup "no leaked GCP resources (toolset gone)" FAIL cloud/cleanup-leakcheck-toolset.json \
        "HTTP ${tcode}; clean up manually: DELETE ${TOOLSET_URL}"
    fi
  fi

  if [[ -n "${GUARDRAIL_URL:-}" ]]; then
    local gcode
    gcode="$(mv_rest cleanup leakcheck-guardrail GET "${GUARDRAIL_URL}")"
    if [[ "${gcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (guardrail gone)" PASS cloud/cleanup-leakcheck-guardrail.json "HTTP 404"
    elif [[ "${gcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (guardrail gone)" FAIL cloud/cleanup-leakcheck-guardrail.json \
        "could not verify (HTTP ${gcode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${GUARDRAIL_URL}"
    else
      mv_record cleanup "no leaked GCP resources (guardrail gone)" FAIL cloud/cleanup-leakcheck-guardrail.json \
        "HTTP ${gcode}; clean up manually: DELETE ${GUARDRAIL_URL}"
    fi
  fi

  if [[ -n "${TOOL_URL:-}" ]]; then
    local toolcode
    toolcode="$(mv_rest cleanup leakcheck-tool GET "${TOOL_URL}")"
    if [[ "${toolcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (tool gone)" PASS cloud/cleanup-leakcheck-tool.json "HTTP 404"
    elif [[ "${toolcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (tool gone)" FAIL cloud/cleanup-leakcheck-tool.json \
        "could not verify (HTTP ${toolcode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TOOL_URL}"
    else
      mv_record cleanup "no leaked GCP resources (tool gone)" FAIL cloud/cleanup-leakcheck-tool.json \
        "HTTP ${toolcode}; clean up manually: DELETE ${TOOL_URL}"
    fi
  fi

  if [[ -n "${APP_URL:-}" ]]; then
    local acode
    acode="$(mv_rest cleanup leakcheck-app GET "${APP_URL}")"
    if [[ "${acode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (app gone)" PASS cloud/cleanup-leakcheck-app.json "HTTP 404"
    elif [[ "${acode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (app gone)" FAIL cloud/cleanup-leakcheck-app.json \
        "could not verify (HTTP ${acode}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${APP_URL}"
    else
      mv_record cleanup "no leaked GCP resources (app gone)" FAIL cloud/cleanup-leakcheck-app.json \
        "HTTP ${acode}; clean up manually: DELETE ${APP_URL}"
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
mv_enable_apis setup ces.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
mv_apply deps "${DEPS}"
mv_wait_ready deps CESApp "${APP_K8S}" 300
mv_wait_http deps app "${APP_URL}" 200

if [[ -n "${TOOL_K8S}" ]]; then
  mv_wait_ready deps CESTool "${TOOL_K8S}" 300
  mv_wait_http deps tool "${TOOL_URL}" 200
fi

if [[ -n "${GUARDRAIL_K8S}" ]]; then
  mv_wait_ready deps CESGuardrail "${GUARDRAIL_K8S}" 300
  mv_wait_http deps guardrail "${GUARDRAIL_URL}" 200
fi

if [[ -n "${TOOLSET_K8S}" ]]; then
  mv_wait_ready deps CESToolset "${TOOLSET_K8S}" 300
  mv_wait_http deps toolset "${TOOLSET_URL}" 200
fi

if [[ -n "${CHILD_AGENT_K8S}" ]]; then
  mv_wait_ready deps CesAgent "${CHILD_AGENT_K8S}" 300
  mv_wait_http deps child-agent "${CHILD_AGENT_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CesAgent "${AGENT_K8S}" 300
SNAP="$(mv_snapshot create CesAgent "${AGENT_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

if [[ -n "${STATUS_REF}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${EXPECTED_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create agent "${AGENT_URL}" 200

# Out-of-band tool availability
mv_record create "gcloud surface for CES" INFO "" "no gcloud CLI for Customer Engagement Suite (ces.googleapis.com); using raw REST"

# Extract expected fields from SNAP
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_INSTRUCTION="$(jq -r '.spec.instruction // empty' "${SNAP}")"
WANT_MODEL="$(jq -r '.spec.modelSettings?.model // empty' "${SNAP}")"
WANT_TEMP="$(jq -r 'if .spec.modelSettings?.temperature != null then .spec.modelSettings.temperature | tostring else empty end' "${SNAP}")"

WANT_BEFORE_AGENT_CODE="$(jq -r '.spec.beforeAgentCallbacks?[0]?.pythonCode // empty' "${SNAP}")"
WANT_BEFORE_AGENT_DESC="$(jq -r '.spec.beforeAgentCallbacks?[0]?.description // empty' "${SNAP}")"
WANT_AFTER_AGENT_CODE="$(jq -r '.spec.afterAgentCallbacks?[0]?.pythonCode // empty' "${SNAP}")"
WANT_AFTER_AGENT_DESC="$(jq -r '.spec.afterAgentCallbacks?[0]?.description // empty' "${SNAP}")"

WANT_BEFORE_MODEL_CODE="$(jq -r '.spec.beforeModelCallbacks?[0]?.pythonCode // empty' "${SNAP}")"
WANT_BEFORE_MODEL_DESC="$(jq -r '.spec.beforeModelCallbacks?[0]?.description // empty' "${SNAP}")"
WANT_AFTER_MODEL_CODE="$(jq -r '.spec.afterModelCallbacks?[0]?.pythonCode // empty' "${SNAP}")"
WANT_AFTER_MODEL_DESC="$(jq -r '.spec.afterModelCallbacks?[0]?.description // empty' "${SNAP}")"

WANT_BEFORE_TOOL_CODE="$(jq -r '.spec.beforeToolCallbacks?[0]?.pythonCode // empty' "${SNAP}")"
WANT_BEFORE_TOOL_DESC="$(jq -r '.spec.beforeToolCallbacks?[0]?.description // empty' "${SNAP}")"
WANT_AFTER_TOOL_CODE="$(jq -r '.spec.afterToolCallbacks?[0]?.pythonCode // empty' "${SNAP}")"
WANT_AFTER_TOOL_DESC="$(jq -r '.spec.afterToolCallbacks?[0]?.description // empty' "${SNAP}")"

WANT_TOOL_REF="$(jq -r '.spec.toolRefs?[0]?.external // empty' "${SNAP}")"
WANT_GUARDRAIL_REF="$(jq -r '.spec.guardrailRefs?[0]?.external // empty' "${SNAP}")"
WANT_TOOLSET_REF="$(jq -r '.spec.toolsets?[0]?.toolsetRef?.external // empty' "${SNAP}")"
WANT_CHILD_AGENT_REF="$(jq -r '.spec.childAgentRefs?[0]?.name // .spec.childAgentRefs?[0]?.external // empty' "${SNAP}")"

WANT_TRANSFER_CHILD="$(jq -r '.spec.transferRules?[0]?.childAgentRef?.external // .spec.transferRules?[0]?.childAgentRef?.name // empty' "${SNAP}")"
WANT_TRANSFER_DIRECTION="$(jq -r '.spec.transferRules?[0]?.direction // empty' "${SNAP}")"
WANT_TRANSFER_EXPR="$(jq -r '.spec.transferRules?[0]?.deterministicTransfer?.expressionCondition?.expression // empty' "${SNAP}")"

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.displayName // ""' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.description // ""' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_INSTRUCTION}" ]]; then
  mv_expect_jq create "cloud instruction matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.instruction // ""' "${WANT_INSTRUCTION}"
fi
if [[ -n "${WANT_MODEL}" ]]; then
  mv_expect_jq create "cloud modelSettings.model matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.modelSettings?.model // ""' "${WANT_MODEL}"
fi
if [[ -n "${WANT_TEMP}" ]]; then
  mv_expect_jq create "cloud modelSettings.temperature matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" 'if .modelSettings?.temperature != null then .modelSettings.temperature | tostring else "" end' "${WANT_TEMP}"
fi

if [[ -n "${WANT_BEFORE_AGENT_CODE}" ]]; then
  mv_expect_jq create "cloud beforeAgentCallbacks pythonCode matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.beforeAgentCallbacks?[0]?.pythonCode // ""' "${WANT_BEFORE_AGENT_CODE}"
fi
if [[ -n "${WANT_BEFORE_AGENT_DESC}" ]]; then
  mv_expect_jq create "cloud beforeAgentCallbacks description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.beforeAgentCallbacks?[0]?.description // ""' "${WANT_BEFORE_AGENT_DESC}"
fi
if [[ -n "${WANT_AFTER_AGENT_CODE}" ]]; then
  mv_expect_jq create "cloud afterAgentCallbacks pythonCode matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.afterAgentCallbacks?[0]?.pythonCode // ""' "${WANT_AFTER_AGENT_CODE}"
fi
if [[ -n "${WANT_AFTER_AGENT_DESC}" ]]; then
  mv_expect_jq create "cloud afterAgentCallbacks description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.afterAgentCallbacks?[0]?.description // ""' "${WANT_AFTER_AGENT_DESC}"
fi

if [[ -n "${WANT_BEFORE_MODEL_CODE}" ]]; then
  mv_expect_jq create "cloud beforeModelCallbacks pythonCode matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.beforeModelCallbacks?[0]?.pythonCode // ""' "${WANT_BEFORE_MODEL_CODE}"
fi
if [[ -n "${WANT_BEFORE_MODEL_DESC}" ]]; then
  mv_expect_jq create "cloud beforeModelCallbacks description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.beforeModelCallbacks?[0]?.description // ""' "${WANT_BEFORE_MODEL_DESC}"
fi
if [[ -n "${WANT_AFTER_MODEL_CODE}" ]]; then
  mv_expect_jq create "cloud afterModelCallbacks pythonCode matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.afterModelCallbacks?[0]?.pythonCode // ""' "${WANT_AFTER_MODEL_CODE}"
fi
if [[ -n "${WANT_AFTER_MODEL_DESC}" ]]; then
  mv_expect_jq create "cloud afterModelCallbacks description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.afterModelCallbacks?[0]?.description // ""' "${WANT_AFTER_MODEL_DESC}"
fi

if [[ -n "${WANT_BEFORE_TOOL_CODE}" ]]; then
  mv_expect_jq create "cloud beforeToolCallbacks pythonCode matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.beforeToolCallbacks?[0]?.pythonCode // ""' "${WANT_BEFORE_TOOL_CODE}"
fi
if [[ -n "${WANT_BEFORE_TOOL_DESC}" ]]; then
  mv_expect_jq create "cloud beforeToolCallbacks description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.beforeToolCallbacks?[0]?.description // ""' "${WANT_BEFORE_TOOL_DESC}"
fi
if [[ -n "${WANT_AFTER_TOOL_CODE}" ]]; then
  mv_expect_jq create "cloud afterToolCallbacks pythonCode matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.afterToolCallbacks?[0]?.pythonCode // ""' "${WANT_AFTER_TOOL_CODE}"
fi
if [[ -n "${WANT_AFTER_TOOL_DESC}" ]]; then
  mv_expect_jq create "cloud afterToolCallbacks description matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.afterToolCallbacks?[0]?.description // ""' "${WANT_AFTER_TOOL_DESC}"
fi

if [[ -n "${WANT_TOOL_REF}" ]]; then
  mv_expect_jq create "cloud tools[0] matches spec toolRefs" "${MV_RUN_DIR}/cloud/create-agent.json" '.tools?[0] // ""' "${WANT_TOOL_REF}"
fi
if [[ -n "${WANT_GUARDRAIL_REF}" ]]; then
  mv_expect_jq create "cloud guardrails[0] matches spec guardrailRefs" "${MV_RUN_DIR}/cloud/create-agent.json" '.guardrails?[0] // ""' "${WANT_GUARDRAIL_REF}"
fi
if [[ -n "${WANT_TOOLSET_REF}" ]]; then
  mv_expect_jq create "cloud toolsets[0].toolset matches spec toolsets[0].toolsetRef" "${MV_RUN_DIR}/cloud/create-agent.json" '.toolsets?[0]?.toolset // ""' "${WANT_TOOLSET_REF}"
fi
if [[ -n "${WANT_CHILD_AGENT_REF}" ]]; then
  mv_expect_jq create "cloud childAgents[0] matches spec childAgentRefs" "${MV_RUN_DIR}/cloud/create-agent.json" '.childAgents?[0] // ""' "${EXPECTED_CHILD_AGENT_NAME}"
fi

if [[ -n "${WANT_TRANSFER_CHILD}" ]]; then
  mv_expect_jq create "cloud transferRules[0].childAgent matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" '.transferRules?[0]?.childAgent // ""' "${EXPECTED_CHILD_AGENT_NAME}"
fi
if [[ -n "${WANT_TRANSFER_DIRECTION}" ]]; then
  mv_expect_jq create "cloud transferRules[0].direction matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" \
    'if .transferRules?[0]?.direction == 1 or .transferRules?[0]?.direction == "PARENT_TO_CHILD" then "PARENT_TO_CHILD" elif .transferRules?[0]?.direction == 2 or .transferRules?[0]?.direction == "CHILD_TO_PARENT" then "CHILD_TO_PARENT" else (.transferRules?[0]?.direction // "" | tostring) end' \
    "${WANT_TRANSFER_DIRECTION}"
fi
if [[ -n "${WANT_TRANSFER_EXPR}" ]]; then
  mv_expect_jq create "cloud transferRules[0] deterministicTransfer expression matches spec" "${MV_RUN_DIR}/cloud/create-agent.json" \
    '.transferRules?[0]?.deterministicTransfer?.expressionCondition?.expression // ""' \
    "${WANT_TRANSFER_EXPR}"
fi

# Functional check: listing agents in the parent CESApp proves agent is queryable
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-agents GET "${AGENT_LIST_URL}")"
  mv_expect_http create "REST GET list-agents returns 200" 200 "${LIST_CODE}" "cloud/create-list-agents.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.agents[]? | select(.name == $NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-agents.json")"
  mv_expect_eq create "ListAgents contains created agent" "${EXPECTED_NAME}" "${FOUND_NAME}" cloud/create-list-agents.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CesAgent "${AGENT_K8S}" 300
  SNAP_UP="$(mv_snapshot update CesAgent "${AGENT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UP}" '.metadata.generation' "2"

  WANT_UP_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UP}")"
  WANT_UP_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UP}")"
  WANT_UP_INSTRUCTION="$(jq -r '.spec.instruction // empty' "${SNAP_UP}")"
  WANT_UP_TEMP="$(jq -r 'if .spec.modelSettings?.temperature != null then .spec.modelSettings.temperature | tostring else empty end' "${SNAP_UP}")"

  WANT_UP_BEFORE_AGENT_DESC="$(jq -r '.spec.beforeAgentCallbacks?[0]?.description // empty' "${SNAP_UP}")"
  WANT_UP_AFTER_AGENT_DESC="$(jq -r '.spec.afterAgentCallbacks?[0]?.description // empty' "${SNAP_UP}")"
  WANT_UP_BEFORE_MODEL_DESC="$(jq -r '.spec.beforeModelCallbacks?[0]?.description // empty' "${SNAP_UP}")"
  WANT_UP_AFTER_MODEL_DESC="$(jq -r '.spec.afterModelCallbacks?[0]?.description // empty' "${SNAP_UP}")"
  WANT_UP_BEFORE_TOOL_DESC="$(jq -r '.spec.beforeToolCallbacks?[0]?.description // empty' "${SNAP_UP}")"
  WANT_UP_AFTER_TOOL_DESC="$(jq -r '.spec.afterToolCallbacks?[0]?.description // empty' "${SNAP_UP}")"

  WANT_UP_TRANSFER_EXPR="$(jq -r '.spec.transferRules?[0]?.deterministicTransfer?.expressionCondition?.expression // empty' "${SNAP_UP}")"

  mv_wait_http update agent "${AGENT_URL}" 200

  # Verify mutated fields in cloud response
  if [[ -n "${WANT_UP_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.displayName // ""' "${WANT_UP_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UP_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.description // ""' "${WANT_UP_DESCRIPTION}"
  fi
  if [[ -n "${WANT_UP_INSTRUCTION}" ]]; then
    mv_expect_jq update "cloud instruction updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.instruction // ""' "${WANT_UP_INSTRUCTION}"
  fi
  if [[ -n "${WANT_UP_TEMP}" ]]; then
    mv_expect_jq update "cloud modelSettings.temperature updated" "${MV_RUN_DIR}/cloud/update-agent.json" 'if .modelSettings?.temperature != null then .modelSettings.temperature | tostring else "" end' "${WANT_UP_TEMP}"
  fi

  if [[ -n "${WANT_UP_BEFORE_AGENT_DESC}" ]]; then
    mv_expect_jq update "cloud beforeAgentCallbacks description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.beforeAgentCallbacks?[0]?.description // ""' "${WANT_UP_BEFORE_AGENT_DESC}"
  fi
  if [[ -n "${WANT_UP_AFTER_AGENT_DESC}" ]]; then
    mv_expect_jq update "cloud afterAgentCallbacks description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.afterAgentCallbacks?[0]?.description // ""' "${WANT_UP_AFTER_AGENT_DESC}"
  fi
  if [[ -n "${WANT_UP_BEFORE_MODEL_DESC}" ]]; then
    mv_expect_jq update "cloud beforeModelCallbacks description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.beforeModelCallbacks?[0]?.description // ""' "${WANT_UP_BEFORE_MODEL_DESC}"
  fi
  if [[ -n "${WANT_UP_AFTER_MODEL_DESC}" ]]; then
    mv_expect_jq update "cloud afterModelCallbacks description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.afterModelCallbacks?[0]?.description // ""' "${WANT_UP_AFTER_MODEL_DESC}"
  fi
  if [[ -n "${WANT_UP_BEFORE_TOOL_DESC}" ]]; then
    mv_expect_jq update "cloud beforeToolCallbacks description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.beforeToolCallbacks?[0]?.description // ""' "${WANT_UP_BEFORE_TOOL_DESC}"
  fi
  if [[ -n "${WANT_UP_AFTER_TOOL_DESC}" ]]; then
    mv_expect_jq update "cloud afterToolCallbacks description updated" "${MV_RUN_DIR}/cloud/update-agent.json" '.afterToolCallbacks?[0]?.description // ""' "${WANT_UP_AFTER_TOOL_DESC}"
  fi

  if [[ -n "${WANT_UP_TRANSFER_EXPR}" ]]; then
    mv_expect_jq update "cloud transferRules[0] deterministicTransfer expression updated" "${MV_RUN_DIR}/cloud/update-agent.json" \
      '.transferRules?[0]?.deterministicTransfer?.expressionCondition?.expression // ""' \
      "${WANT_UP_TRANSFER_EXPR}"
  fi

  # Unchanged fields intact
  if [[ -n "${WANT_MODEL}" ]]; then
    mv_expect_jq update "cloud modelSettings.model intact" "${MV_RUN_DIR}/cloud/update-agent.json" '.modelSettings?.model // ""' "${WANT_MODEL}"
  fi
  if [[ -n "${WANT_TOOL_REF}" ]]; then
    mv_expect_jq update "cloud tools[0] intact" "${MV_RUN_DIR}/cloud/update-agent.json" '.tools?[0] // ""' "${WANT_TOOL_REF}"
  fi
  if [[ -n "${WANT_GUARDRAIL_REF}" ]]; then
    mv_expect_jq update "cloud guardrails[0] intact" "${MV_RUN_DIR}/cloud/update-agent.json" '.guardrails?[0] // ""' "${WANT_GUARDRAIL_REF}"
  fi
  if [[ -n "${WANT_TOOLSET_REF}" ]]; then
    mv_expect_jq update "cloud toolsets[0].toolset intact" "${MV_RUN_DIR}/cloud/update-agent.json" '.toolsets?[0]?.toolset // ""' "${WANT_TOOLSET_REF}"
  fi
  if [[ -n "${WANT_CHILD_AGENT_REF}" ]]; then
    mv_expect_jq update "cloud childAgents[0] intact" "${MV_RUN_DIR}/cloud/update-agent.json" '.childAgents?[0] // ""' "${EXPECTED_CHILD_AGENT_NAME}"
  fi
  if [[ -n "${WANT_TRANSFER_CHILD}" ]]; then
    mv_expect_jq update "cloud transferRules[0].childAgent intact" "${MV_RUN_DIR}/cloud/update-agent.json" '.transferRules?[0]?.childAgent // ""' "${EXPECTED_CHILD_AGENT_NAME}"
  fi
  if [[ -n "${WANT_TRANSFER_DIRECTION}" ]]; then
    mv_expect_jq update "cloud transferRules[0].direction intact" "${MV_RUN_DIR}/cloud/update-agent.json" \
      'if .transferRules?[0]?.direction == 1 or .transferRules?[0]?.direction == "PARENT_TO_CHILD" then "PARENT_TO_CHILD" elif .transferRules?[0]?.direction == 2 or .transferRules?[0]?.direction == "CHILD_TO_PARENT" then "CHILD_TO_PARENT" else (.transferRules?[0]?.direction // "" | tostring) end' \
      "${WANT_TRANSFER_DIRECTION}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-agent.json")"
  UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-agent.json")"
  mv_expect_eq update "createTime preserved across update (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-agent.json

  CREATE_UT="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/create-agent.json")"
  UPDATE_UT="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-agent.json")"
  mv_record update "updateTime before/after update" INFO cloud/update-agent.json "${CREATE_UT} -> ${UPDATE_UT}"

  # Functional check: list agents reflects updated displayName
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_CODE="$(mv_rest update list-agents GET "${AGENT_LIST_URL}")"
    mv_expect_http update "REST GET list-agents returns 200 after update" 200 "${LIST_CODE}" "cloud/update-list-agents.json"
    if [[ -n "${WANT_UP_DISPLAY_NAME}" ]]; then
      UPDATED_DISPLAY="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.agents[]? | select(.name == $NAME)][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-list-agents.json")"
      mv_expect_eq update "ListAgents reflects updated displayName" "${WANT_UP_DISPLAY_NAME}" "${UPDATED_DISPLAY}" cloud/update-list-agents.json
    fi
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady CesAgent "${AGENT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CesAgent "${AGENT_K8S}" 300
mv_wait_http delete agent-gone "${AGENT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-agents GET "${AGENT_LIST_URL}")"
  mv_expect_http delete "REST GET list-agents returns 200" 200 "${LIST_CODE}" "cloud/delete-list-agents.json"
  FOUND_DELETED="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.agents[]? | select(.name == $NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-agents.json")"
  mv_expect_eq delete "List agents no longer contains deleted agent" "" "${FOUND_DELETED}" cloud/delete-list-agents.json
fi

# Out-of-band verification after delete:
# GCP CES Agents API does not emit Cloud Audit Log (Admin Activity) entries for
# Agent mutations (only for top-level Apps).
# Deletion is proven out of band via:
# 1. Direct REST GET returning 404 (verified above).
# 2. ListAgents no longer containing the deleted agent (verified above).
mv_record delete "audit log write calls" INFO "cloud/delete-agent-gone.json" \
  "CES Agents API does not emit Cloud Audit Logs; verified deletion via REST GET 404 and ListAgents"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${CHILD_AGENT_K8S}" ]]; then
  mv_delete teardown CesAgent "${CHILD_AGENT_K8S}" 300
  mv_wait_http teardown child-agent-gone "${CHILD_AGENT_URL}" 404
fi
if [[ -n "${TOOLSET_K8S}" ]]; then
  mv_delete teardown CESToolset "${TOOLSET_K8S}" 300
  mv_wait_http teardown toolset-gone "${TOOLSET_URL}" 404
fi
if [[ -n "${GUARDRAIL_K8S}" ]]; then
  mv_delete teardown CESGuardrail "${GUARDRAIL_K8S}" 300
  mv_wait_http teardown guardrail-gone "${GUARDRAIL_URL}" 404
fi
if [[ -n "${TOOL_K8S}" ]]; then
  mv_delete teardown CESTool "${TOOL_K8S}" 300
  mv_wait_http teardown tool-gone "${TOOL_URL}" 404
fi
if [[ -n "${APP_K8S}" ]]; then
  mv_delete teardown CESApp "${APP_K8S}" 300
  mv_wait_http teardown app-gone "${APP_URL}" 404
fi

if grep -q 'panic:' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log has no panics" FAIL manager.log "panic detected in controller manager"
else
  mv_record teardown "manager log has no panics" PASS manager.log "no panics detected"
fi
