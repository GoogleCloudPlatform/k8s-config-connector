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

# Human-style validation of the DialogflowTool controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowtool/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowtool-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing tools)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowtool/dialogflowtool-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowTool
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
TOOL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="${LOCATION:-global}"

RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TOOL_ID="${RESOURCE_ID:-${TOOL_K8S}}"

if [[ "${LOCATION}" == "global" ]]; then
  DF="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/global"
else
  DF="https://${LOCATION}-dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
fi
LIST_URL="${DF}/tools"
TOOL_URL="${LIST_URL}/${TOOL_ID}"
CLOUD_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/tools/${TOOL_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowtool "${TOOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup DialogflowTool "${TOOL_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      :
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-tool GET "${TOOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (tool gone)" PASS cloud/cleanup-leakcheck-tool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (tool gone)" FAIL cloud/cleanup-leakcheck-tool.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TOOL_URL}"
  else
    mv_record cleanup "no leaked GCP resources (tool gone)" FAIL cloud/cleanup-leakcheck-tool.json \
      "HTTP ${code}; clean up manually: DELETE ${TOOL_URL}"
  fi

  code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leaked
    leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.tools[]? | select(.name | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
    if [[ "${leaked}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (no tools with uniqueId in name)" PASS cloud/cleanup-leakcheck-list.json "none found"
    else
      mv_record cleanup "no leaked GCP resources (no tools with uniqueId in name)" FAIL cloud/cleanup-leakcheck-list.json \
        "found ${leaked} leaked tools in ${LIST_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-list.json "could not list tools: HTTP ${code}"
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
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for DialogflowTool"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowTool "${TOOL_K8S}" 300
SNAP="$(mv_snapshot create DialogflowTool "${TOOL_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

if [[ -n "${STATUS_REF}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create tool "${TOOL_URL}" 200

# Compare spec fields against cloud response
WANT_TOOL_KEY="$(jq -r '.spec.toolKey // empty' "${SNAP}")"
if [[ -n "${WANT_TOOL_KEY}" ]]; then
  mv_expect_jq create "cloud toolKey matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" '.toolKey' "${WANT_TOOL_KEY}"
fi

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" '.description' "${WANT_DESC}"
fi

WANT_SCHEMA="$(jq -r '.spec.openAPISpec.textSchema // empty' "${SNAP}")"
if [[ -n "${WANT_SCHEMA}" ]]; then
  mv_expect_jq create "cloud openApiSpec.textSchema matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" '.openApiSpec.textSchema' "${WANT_SCHEMA}"
fi

# Check actionConfirmationRequirement if specified in spec
WANT_CONF_DEFAULT="$(jq -r '.spec.actionConfirmationRequirement[""] // empty' "${SNAP}")"
if [[ -n "${WANT_CONF_DEFAULT}" ]]; then
  mv_expect_jq create "cloud actionConfirmationRequirement[\"\"] matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" \
    '(.actionConfirmationRequirement[""] | tostring | if . == "2" then "NOT_REQUIRED" elif . == "1" then "REQUIRED" else . end)' "${WANT_CONF_DEFAULT}"
fi

WANT_CONF_PATH="$(jq -r '.spec.actionConfirmationRequirement["/test:get"] // empty' "${SNAP}")"
if [[ -n "${WANT_CONF_PATH}" ]]; then
  mv_expect_jq create "cloud actionConfirmationRequirement[\"/test:get\"] matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" \
    '(.actionConfirmationRequirement["/test:get"] | tostring | if . == "2" then "NOT_REQUIRED" elif . == "1" then "REQUIRED" else . end)' "${WANT_CONF_PATH}"
fi

# Check functionSpec if specified in spec (e.g. minimal fixture)
WANT_FUNC_INPUT="$(jq -r '.spec.functionSpec.inputSchema // empty' "${SNAP}")"
if [[ -n "${WANT_FUNC_INPUT}" ]]; then
  mv_expect_jq create "cloud functionSpec.inputSchema matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" \
    '.functionSpec.inputSchema | tostring' "$(jq -r '.spec.functionSpec.inputSchema | tostring' "${SNAP}")"
fi

WANT_FUNC_OUTPUT="$(jq -r '.spec.functionSpec.outputSchema // empty' "${SNAP}")"
if [[ -n "${WANT_FUNC_OUTPUT}" ]]; then
  mv_expect_jq create "cloud functionSpec.outputSchema matches spec" "${MV_RUN_DIR}/cloud/create-tool.json" \
    '.functionSpec.outputSchema | tostring' "$(jq -r '.spec.functionSpec.outputSchema | tostring' "${SNAP}")"
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-tool.json" "no gcloud CLI command for DialogflowTool (v2); verified via REST GET and ListTools"

# Functional check: ListTools contains the created tool
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-tools GET "${LIST_URL}")"
  mv_expect_http create "REST GET verify-list-tools returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-tools.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.tools[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-tools.json")"
  mv_expect_eq create "ListTools returns created tool" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-tools.json
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowTool "${TOOL_K8S}" 300
SNAP="$(mv_snapshot update DialogflowTool "${TOOL_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update tool "${TOOL_URL}" 200

# Check updated fields
WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-tool.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
fi

WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_UPDATED_DESC}" ]]; then
  mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-tool.json" '.description' "${WANT_UPDATED_DESC}"
fi

WANT_UPDATED_SCHEMA="$(jq -r '.spec.openAPISpec.textSchema // empty' "${SNAP}")"
if [[ -n "${WANT_UPDATED_SCHEMA}" ]]; then
  mv_expect_jq update "cloud openApiSpec.textSchema updated to new spec" "${MV_RUN_DIR}/cloud/update-tool.json" '.openApiSpec.textSchema' "${WANT_UPDATED_SCHEMA}"
fi

WANT_UPDATED_FUNC_INPUT="$(jq -r '.spec.functionSpec.inputSchema // empty' "${SNAP}")"
if [[ -n "${WANT_UPDATED_FUNC_INPUT}" ]]; then
  mv_expect_jq update "cloud functionSpec.inputSchema updated to new spec" "${MV_RUN_DIR}/cloud/update-tool.json" \
    '.functionSpec.inputSchema | tostring' "$(jq -r '.spec.functionSpec.inputSchema | tostring' "${SNAP}")"
fi

# Unchanged fields intact: toolKey
if [[ -n "${WANT_TOOL_KEY}" ]]; then
  mv_expect_jq update "cloud toolKey intact after update" "${MV_RUN_DIR}/cloud/update-tool.json" '.toolKey' "${WANT_TOOL_KEY}"
fi

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-tool.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-tool.json")"
mv_record update "createTime preserved, updateTime updated" INFO cloud/update-tool.json "createTime=${CREATE_T} updateTime=${UPDATE_T}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-tools GET "${LIST_URL}")"
  mv_expect_http update "REST GET verify-list-tools returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-tools.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    UPDATED_DESC="$(jq -r --arg NAME "${CLOUD_NAME}" '[.tools[]? | select(.name==$NAME)][0].description // empty' "${MV_RUN_DIR}/cloud/update-verify-list-tools.json")"
    mv_expect_eq update "ListTools reflects updated description" "${WANT_UPDATED_DESC}" "${UPDATED_DESC}" cloud/update-verify-list-tools.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowTool "${TOOL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowTool "${TOOL_K8S}" 300
mv_wait_http delete tool-gone "${TOOL_URL}" 404
mv_record delete "audit log write calls" INFO "cloud/delete-tool-gone.json" "Dialogflow Tools API (v2) does not emit Cloud Audit Logs; verified deletion via REST GET 404"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-tools GET "${LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-tools returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-tools.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.tools[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-tools.json")"
  mv_expect_eq delete "ListTools no longer contains deleted tool" "" "${FOUND_DELETED}" cloud/delete-verify-list-tools.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
