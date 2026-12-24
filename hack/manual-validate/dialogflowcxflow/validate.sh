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

# Human-style validation of the DialogflowCXFlow controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxflow/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxflow-maximal test fixture)
#   FUNCTIONAL=1     run functional check (listing flows and validating train flow)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxflow/dialogflowcxflow-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXFlow
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
FLOW_K8S="dialogflowcxflow-maximal-${MV_UNIQUE_ID}"

FLOW_URL=""
FLOWS_LIST_URL=""
AGENT_URL=""
AGENT_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents?alt=json"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxflow "${FLOW_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXFlow "${FLOW_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
  fi

  if [[ -n "${FLOW_URL:-}" ]]; then
    local fcode
    fcode="$(mv_rest cleanup leakcheck-flow GET "${FLOW_URL}")"
    if [[ "${fcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (flow gone)" PASS cloud/cleanup-leakcheck-flow.json "HTTP 404"
    elif [[ "${fcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (flow gone)" FAIL cloud/cleanup-leakcheck-flow.json \
        "could not verify (HTTP ${fcode}); check manually: ${FLOW_URL}"
    else
      mv_record cleanup "no leaked GCP resources (flow gone)" FAIL cloud/cleanup-leakcheck-flow.json \
        "HTTP ${fcode}; clean up manually: DELETE ${FLOW_URL}"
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
# DialogflowCXFlow resides directly under a DialogflowCXAgent.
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

FLOWS_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/flows?alt=json"

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
FLOW_K8S="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])")"

# Ensure direct reconciler annotation and replace placeholder agent with the real AGENT_ID
python3 -c "
import sys, yaml, re

path = sys.argv[1]
agent_id = sys.argv[2]

with open(path) as f:
    doc = yaml.safe_load(f)

if not doc.get('metadata'):
    doc['metadata'] = {}
if not doc['metadata'].get('annotations'):
    doc['metadata']['annotations'] = {}
doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'

parent = doc.get('spec', {}).get('parent', '')
if parent:
    doc['spec']['parent'] = re.sub(r'(agents/)[^/]+', r'\g<1>' + agent_id, parent)

with open(path, 'w') as f:
    yaml.dump(doc, f)
" "${CREATE}" "${AGENT_ID}"

mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXFlow "${FLOW_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXFlow "${FLOW_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
STATUS_NAME="$(jq -r '.status.name // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_MODEL_TYPE="$(jq -r '.spec.nluSettings.modelType // empty' "${SNAP}")"
WANT_THRESH="$(jq -r '.spec.nluSettings.classificationThreshold // empty' "${SNAP}")"
WANT_TRAIN_MODE="$(jq -r '.spec.nluSettings.modelTrainingMode // empty' "${SNAP}")"

# Find flow out of band via ListFlows
start=$(date +%s)
while :; do
  mv_rest create list-flows GET "${FLOWS_LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.flows[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-flows.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListFlows contains flow matching displayName" PASS cloud/create-list-flows.json "${CLOUD_NAME}"
  FLOW_ID="${CLOUD_NAME##*/}"
  FLOW_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
else
  mv_record create "ListFlows contains flow matching displayName" FAIL cloud/create-list-flows.json "not found in ${FLOWS_LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    FLOW_ID="${CLOUD_NAME##*/}"
    FLOW_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
  fi
fi

# Verify status.name and status.externalRef parity with cloud resource
if [[ -n "${STATUS_NAME}" && -n "${FLOW_ID}" ]]; then
  if [[ "${STATUS_NAME}" == "${FLOW_ID}" || "${STATUS_NAME}" == "${CLOUD_NAME}" ]]; then
    mv_record create "status.name matches cloud flow ID or full name" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME}"
  else
    mv_record create "status.name matches cloud flow ID or full name" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "expected ${FLOW_ID} or ${CLOUD_NAME}, got ${STATUS_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create flow "${FLOW_URL}" 200
CREATE_RESP="${MV_RUN_DIR}/cloud/create-flow.json"

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CREATE_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CREATE_RESP}" '.description' "${WANT_DESCRIPTION}"
fi

if [[ -n "${WANT_MODEL_TYPE}" ]]; then
  # Note: Dialogflow CX API may return enum strings like MODEL_TYPE_STANDARD
  mv_expect_jq create "cloud nluSettings.modelType matches spec" "${CREATE_RESP}" '.nluSettings.modelType' "${WANT_MODEL_TYPE}"
fi

if [[ -n "${WANT_THRESH}" ]]; then
  mv_expect_jq create "cloud nluSettings.classificationThreshold matches spec" "${CREATE_RESP}" '(.nluSettings.classificationThreshold | tostring)' "${WANT_THRESH}"
fi

if [[ -n "${WANT_TRAIN_MODE}" ]]; then
  mv_expect_jq create "cloud nluSettings.modelTrainingMode matches spec" "${CREATE_RESP}" '.nluSettings.modelTrainingMode' "${WANT_TRAIN_MODE}"
fi

mv_record create "gcloud CLI surface" INFO "${CREATE_RESP#"${MV_RUN_DIR}"/}" \
  "no gcloud CLI command for dialogflow cx flows; REST GET and ListFlows used out of band"

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-flows GET "${FLOWS_LIST_URL}")"
  mv_expect_http create "REST GET verify-list-flows returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-flows.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.flows[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-flows.json")"
  mv_expect_eq create "ListFlows returns created flow" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-flows.json

  # TrainFlow API functional verification: trigger training on the flow
  TRAIN_FLOW_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}:train?alt=json"
  TRAIN_CODE="$(mv_rest create train-flow POST "${TRAIN_FLOW_URL}" "{}")"
  mv_expect_http create "REST POST train flow returns 200" 200 "${TRAIN_CODE}" "cloud/create-train-flow.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

  python3 -c "
import sys, yaml, re

path = sys.argv[1]
agent_id = sys.argv[2]

with open(path) as f:
    doc = yaml.safe_load(f)

if not doc.get('metadata'):
    doc['metadata'] = {}
if not doc['metadata'].get('annotations'):
    doc['metadata']['annotations'] = {}
doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'

parent = doc.get('spec', {}).get('parent', '')
if parent:
    doc['spec']['parent'] = re.sub(r'(agents/)[^/]+', r'\g<1>' + agent_id, parent)

with open(path, 'w') as f:
    yaml.dump(doc, f)
" "${UPDATE}" "${AGENT_ID}"

  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DialogflowCXFlow "${FLOW_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DialogflowCXFlow "${FLOW_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"

  mv_wait_http update flow "${FLOW_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-flow.json"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  WANT_UPD_MODEL_TYPE="$(jq -r '.spec.nluSettings.modelType // empty' "${SNAP_UPD}")"
  WANT_UPD_THRESH="$(jq -r '.spec.nluSettings.classificationThreshold // empty' "${SNAP_UPD}")"
  WANT_UPD_TRAIN_MODE="$(jq -r '.spec.nluSettings.modelTrainingMode // empty' "${SNAP_UPD}")"

  if [[ -n "${WANT_UPD_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" != "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${UPDATE_RESP}" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  elif [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName unchanged" "${UPDATE_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
  fi

  if [[ -n "${WANT_UPD_DESCRIPTION}" && "${WANT_UPD_DESCRIPTION}" != "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description' "${WANT_UPD_DESCRIPTION}"
  elif [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description unchanged" "${UPDATE_RESP}" '.description' "${WANT_DESCRIPTION}"
  fi

  if [[ -n "${WANT_UPD_THRESH}" && "${WANT_UPD_THRESH}" != "${WANT_THRESH}" ]]; then
    mv_expect_jq update "cloud classificationThreshold updated to new spec" "${UPDATE_RESP}" '(.nluSettings.classificationThreshold | tostring)' "${WANT_UPD_THRESH}"
  elif [[ -n "${WANT_THRESH}" ]]; then
    mv_expect_jq update "cloud classificationThreshold unchanged" "${UPDATE_RESP}" '(.nluSettings.classificationThreshold | tostring)' "${WANT_THRESH}"
  fi

  if [[ -n "${WANT_UPD_MODEL_TYPE}" && "${WANT_UPD_MODEL_TYPE}" != "${WANT_MODEL_TYPE}" ]]; then
    mv_expect_jq update "cloud modelType updated to new spec" "${UPDATE_RESP}" '.nluSettings.modelType' "${WANT_UPD_MODEL_TYPE}"
  elif [[ -n "${WANT_MODEL_TYPE}" ]]; then
    mv_expect_jq update "cloud modelType unchanged" "${UPDATE_RESP}" '.nluSettings.modelType' "${WANT_MODEL_TYPE}"
  fi

  if [[ -n "${WANT_UPD_TRAIN_MODE}" && "${WANT_UPD_TRAIN_MODE}" != "${WANT_TRAIN_MODE}" ]]; then
    mv_expect_jq update "cloud modelTrainingMode updated to new spec" "${UPDATE_RESP}" '.nluSettings.modelTrainingMode' "${WANT_UPD_TRAIN_MODE}"
  elif [[ -n "${WANT_TRAIN_MODE}" ]]; then
    mv_expect_jq update "cloud modelTrainingMode unchanged" "${UPDATE_RESP}" '.nluSettings.modelTrainingMode' "${WANT_TRAIN_MODE}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_CODE="$(mv_rest update verify-list-flows GET "${FLOWS_LIST_URL}")"
    mv_expect_http update "REST GET verify-list-flows returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-flows.json"
    FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.flows[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-flows.json")"
    mv_expect_eq update "ListFlows reflects updated flow" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/update-verify-list-flows.json

    TRAIN_CODE="$(mv_rest update train-flow POST "${TRAIN_FLOW_URL}" "{}")"
    mv_expect_http update "REST POST train flow returns 200" 200 "${TRAIN_CODE}" "cloud/update-train-flow.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXFlow "${FLOW_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXFlow "${FLOW_K8S}" 300
mv_wait_http delete flow-gone "${FLOW_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-flows GET "${FLOWS_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-flows returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-flows.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.flows[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-flows.json")"
  mv_expect_eq delete "ListFlows no longer contains deleted flow" "" "${FOUND_DELETED}" cloud/delete-verify-list-flows.json
fi

# Dialogflow CX API does not emit Cloud Audit Log (Admin Activity) entries for
# Flow child resource mutations (only for top-level Agents).
# Verified delete out of band via REST GET 404 and ListFlows omission above.
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-flow-gone.json" \
  "Dialogflow CX API does not emit Admin Activity audit logs for Flow sub-resources; verified via REST GET 404 and ListFlows"

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http teardown agent-gone "${AGENT_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
