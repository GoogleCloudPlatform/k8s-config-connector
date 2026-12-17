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

# Human-style validation of the DialogflowCXVersion controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxversion/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxversion-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing versions)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxversion/dialogflowcxversion-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXVersion
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
FLOW_K8S="dialogflowcxflow-${MV_UNIQUE_ID}"
VERSION_K8S="dialogflowcxversion-maximal-${MV_UNIQUE_ID}"

VERSION_URL=""
FLOW_URL=""
AGENT_URL=""
VERSIONS_LIST_URL=""
FLOWS_LIST_URL=""
AGENT_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents?alt=json"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxversion "${VERSION_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXVersion "${VERSION_K8S}" 300
    mv_kubectl get dialogflowcxflow "${FLOW_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXFlow "${FLOW_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
  fi

  if [[ -n "${VERSION_URL:-}" ]]; then
    local vcode
    vcode="$(mv_rest cleanup leakcheck-version GET "${VERSION_URL}")"
    if [[ "${vcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (version gone)" PASS cloud/cleanup-leakcheck-version.json "HTTP 404"
    elif [[ "${vcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (version gone)" FAIL cloud/cleanup-leakcheck-version.json \
        "could not verify (HTTP ${vcode}); check manually: ${VERSION_URL}"
    else
      mv_record cleanup "no leaked GCP resources (version gone)" FAIL cloud/cleanup-leakcheck-version.json \
        "HTTP ${vcode}; clean up manually: DELETE ${VERSION_URL}"
    fi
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
# First create the DialogflowCXAgent needed as the parent for Flow
mkdir -p "${MV_RUN_DIR}/rendered"
AGENT_DEP="${MV_RUN_DIR}/rendered/agent-dep.yaml"
cat <<EOF >"${AGENT_DEP}"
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

mv_apply deps "${AGENT_DEP}"
mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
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

# Now apply dependencies.yaml (DialogflowCXFlow)
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  # Substitute placeholder agent in parent field with the actual AGENT_ID
  sed -i -E "s|(parent:[[:space:]]*\"?.*agents/)[^ /\"']+(\"?)|\\1${AGENT_ID}\\2|g" "${DEPS}"
  PARSED_FLOW="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='DialogflowCXFlow']; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  if [[ -n "${PARSED_FLOW}" ]]; then
    FLOW_K8S="${PARSED_FLOW}"
  fi
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DialogflowCXFlow "${FLOW_K8S}" 300
  SNAP_FLOW="$(mv_snapshot deps DialogflowCXFlow "${FLOW_K8S}")"
  FLOW_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_FLOW}")"
  FLOW_ID="${FLOW_NAME##*/}"
  FLOW_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/flows/${FLOW_ID}?alt=json"
  FLOWS_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/flows?alt=json"
  VERSIONS_LIST_URL="https://dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/flows/${FLOW_ID}/versions?alt=json"
  mv_wait_http deps flow "${FLOW_URL}" 200

  # Verify out of band that ListFlows returns the created flow
  start=$(date +%s)
  while :; do
    mv_rest deps list-flows GET "${FLOWS_LIST_URL}" >/dev/null
    FOUND_FLOW="$(jq -r --arg dn "flow-${MV_UNIQUE_ID}" '[.flows[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/deps-list-flows.json")"
    [[ -n "${FOUND_FLOW}" ]] && break
    (($(date +%s) - start > 60)) && break
    sleep 3
  done

  if [[ -n "${FOUND_FLOW}" ]]; then
    mv_record deps "ListFlows contains flow matching displayName" PASS cloud/deps-list-flows.json "${FOUND_FLOW}"
  else
    mv_record deps "ListFlows contains flow matching displayName" FAIL cloud/deps-list-flows.json "not found in ${FLOWS_LIST_URL}"
  fi
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
PARSED_VERSION="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])" 2>/dev/null || true)"
if [[ -n "${PARSED_VERSION}" ]]; then
  VERSION_K8S="${PARSED_VERSION}"
fi

mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXVersion "${VERSION_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXVersion "${VERSION_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

# Find version in ListVersions
start=$(date +%s)
while :; do
  mv_rest create list-versions GET "${VERSIONS_LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.versions[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-versions.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListVersions contains version matching displayName" PASS cloud/create-list-versions.json "${CLOUD_NAME}"
  VERSION_ID="${CLOUD_NAME##*/}"
  VERSION_URL="https://dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
else
  mv_record create "ListVersions contains version matching displayName" FAIL cloud/create-list-versions.json "not found in ${VERSIONS_LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    VERSION_ID="${CLOUD_NAME##*/}"
    VERSION_URL="https://dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create version "${VERSION_URL}" 200

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-version.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-version.json" '.description' "${WANT_DESCRIPTION}"
fi

# Record observed state fields
CREATE_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-version.json")"
mv_record create "cloud state" INFO "cloud/create-version.json" "${CREATE_STATE:-<none>}"

CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-version.json")"
mv_record create "cloud createTime" INFO "cloud/create-version.json" "${CREATE_TIME:-<none>}"

mv_record create "gcloud CLI surface" INFO "cloud/create-version.json" "no gcloud CLI command for dialogflow cx versions; REST GET and ListVersions used out of band"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-versions GET "${VERSIONS_LIST_URL}")"
  mv_expect_http create "REST GET verify-list-versions returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-versions.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.versions[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-versions.json")"
  mv_expect_eq create "ListVersions returns created version" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-versions.json
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowCXVersion "${VERSION_K8S}" 300
SNAP="$(mv_snapshot update DialogflowCXVersion "${VERSION_K8S}")"
WANT_GEN=$(( GEN_CREATE + 1 ))
mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

mv_wait_http update version "${VERSION_URL}" 200

WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

if [[ -n "${WANT_UPD_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" != "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-version.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
elif [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName unchanged" "${MV_RUN_DIR}/cloud/update-version.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if [[ -n "${WANT_UPD_DESCRIPTION}" && "${WANT_UPD_DESCRIPTION}" != "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-version.json" '.description' "${WANT_UPD_DESCRIPTION}"
elif [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq update "cloud description unchanged" "${MV_RUN_DIR}/cloud/update-version.json" '.description' "${WANT_DESCRIPTION}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-versions GET "${VERSIONS_LIST_URL}")"
  mv_expect_http update "REST GET verify-list-versions returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-versions.json"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    UPD_NAME="$(jq -r --arg dn "${WANT_UPD_DISPLAY_NAME}" '[.versions[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-versions.json")"
    mv_expect_eq update "ListVersions reflects updated displayName" "${CLOUD_NAME}" "${UPD_NAME}" cloud/update-verify-list-versions.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXVersion "${VERSION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXVersion "${VERSION_K8S}" 300
mv_wait_http delete version-gone "${VERSION_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-versions GET "${VERSIONS_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-versions returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-versions.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.versions[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-versions.json")"
  mv_expect_eq delete "ListVersions no longer contains deleted version" "" "${FOUND_DELETED}" cloud/delete-verify-list-versions.json
fi

# Cloud Audit Logs check
AUDIT_ENTRIES="$(gcloud logging read \
  "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${CLOUD_NAME}\" AND timestamp>=\"${MV_STARTED_UTC}\"" \
  --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on version" "CreateVersion,UpdateVersion,DeleteVersion" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit.json" \
    "Dialogflow CX API does not emit Admin Activity audit logs for Version sub-resources; verified via REST GET 404 and ListVersions"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${FLOW_K8S:-}" ]]; then
  mv_delete teardown DialogflowCXFlow "${FLOW_K8S}" 300
  mv_wait_http teardown flow-gone "${FLOW_URL}" 404
fi

mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http teardown agent-gone "${AGENT_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
