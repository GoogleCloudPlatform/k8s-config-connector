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

# Human-style validation of the DialogflowCXEnvironment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxenvironment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxenvironment-maximal test fixture)
#   FUNCTIONAL=1     run functional check (detect intent session against environment)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxenvironment/dialogflowcxenvironment-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXEnvironment
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
VERSION_K8S="dialogflowcxversion-${MV_UNIQUE_ID}"
ENV_K8S="dialogflowcxenvironment-${MV_UNIQUE_ID}"

AGENT_ID=""
AGENT_URL=""
VERSION_NAME=""
VERSION_URL=""
ENV_ID=""
ENV_URL=""
CLOUD_NAME=""
WANT_CREATE_DISPLAY_NAME=""

LOCATION="global"
LOCATION_HOST="${LOCATION}-dialogflow.googleapis.com"
AGENT_LIST_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents?alt=json"
ENV_LIST_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxenvironment "${ENV_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXEnvironment "${ENV_K8S}" 300
    mv_kubectl get dialogflowcxversion "${VERSION_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXVersion "${VERSION_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
    if [[ -n "${DEPS_APPLIED:-}" ]]; then
      mv_kubectl delete -f "${DEPS_APPLIED}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
    fi
  fi

  # If ENV_URL not known, try discovering it from ListEnvironments if agent is known
  if [[ -z "${ENV_URL:-}" && -n "${ENV_LIST_URL:-}" && -n "${WANT_CREATE_DISPLAY_NAME:-}" ]]; then
    mv_rest cleanup check-created-env GET "${ENV_LIST_URL}" >/dev/null 2>&1 || true
    local list_file="${MV_RUN_DIR}/cloud/cleanup-check-created-env.json"
    if [[ -f "${list_file}" ]]; then
      local found_env
      found_env="$(jq -r --arg dn "${WANT_CREATE_DISPLAY_NAME}" '[.environments[]? | select(.displayName==$dn)][0].name // empty' "${list_file}")"
      if [[ -n "${found_env}" ]]; then
        ENV_URL="https://${LOCATION_HOST}/v3/${found_env}?alt=json"
      fi
    fi
  fi

  if [[ -n "${ENV_URL:-}" ]]; then
    local ecode
    ecode="$(mv_rest cleanup leakcheck-env GET "${ENV_URL}")"
    if [[ "${ecode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (environment gone)" PASS cloud/cleanup-leakcheck-env.json "HTTP 404"
    elif [[ "${ecode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (environment gone)" FAIL cloud/cleanup-leakcheck-env.json \
        "could not verify (HTTP ${ecode}); check manually: ${ENV_URL}"
    else
      mv_record cleanup "no leaked GCP resources (environment gone)" FAIL cloud/cleanup-leakcheck-env.json \
        "HTTP ${ecode}; clean up manually: DELETE ${ENV_URL}"
    fi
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
mkdir -p "${MV_RUN_DIR}/rendered"

# 1. DialogflowCXAgent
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
  location: ${LOCATION}
  defaultLanguageCode: en
  timeZone: America/New_York
EOF

mv_apply deps "${AGENT_DEP}"
mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
SNAP_AGENT="$(mv_snapshot deps DialogflowCXAgent "${AGENT_K8S}")"
AGENT_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_AGENT}")"
AGENT_ID="${AGENT_NAME##*/}"
AGENT_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}?alt=json"
ENV_LIST_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/environments?alt=json"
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

# 2. DialogflowCXVersion on Default Start Flow (required by versionConfigs)
START_FLOW_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/flows/00000000-0000-0000-0000-000000000000"
VERSION_DEP="${MV_RUN_DIR}/rendered/version-dep.yaml"
cat <<EOF >"${VERSION_DEP}"
apiVersion: dialogflowcx.cnrm.cloud.google.com/v1alpha1
kind: DialogflowCXVersion
metadata:
  annotations:
    cnrm.cloud.google.com/reconciler: direct
  name: ${VERSION_K8S}
spec:
  parentRef:
    external: ${START_FLOW_NAME}
  displayName: ver-${MV_UNIQUE_ID}
  description: Flow version for environment validation
EOF

mv_apply deps "${VERSION_DEP}"
mv_wait_ready deps DialogflowCXVersion "${VERSION_K8S}" 300
SNAP_VER="$(mv_snapshot deps DialogflowCXVersion "${VERSION_K8S}")"
VERSION_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_VER}")"
VERSION_URL="https://${LOCATION_HOST}/v3/${VERSION_NAME}?alt=json"
mv_wait_http deps version "${VERSION_URL}" 200

# Verify out of band that version is listed under Start Flow
START_FLOW_VERSIONS_URL="https://${LOCATION_HOST}/v3/${START_FLOW_NAME}/versions?alt=json"
start=$(date +%s)
while :; do
  mv_rest deps list-versions GET "${START_FLOW_VERSIONS_URL}" >/dev/null
  FOUND_VERSION="$(jq -r --arg dn "ver-${MV_UNIQUE_ID}" '[.versions[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/deps-list-versions.json")"
  [[ -n "${FOUND_VERSION}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${FOUND_VERSION}" ]]; then
  mv_record deps "ListVersions contains version matching displayName" PASS cloud/deps-list-versions.json "${FOUND_VERSION}"
else
  mv_record deps "ListVersions contains version matching displayName" FAIL cloud/deps-list-versions.json "not found in ${START_FLOW_VERSIONS_URL}"
fi

# Optional dependencies.yaml from FIXTURE_DIR if present
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS_APPLIED="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS_APPLIED}"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ENV_K8S="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])")"

# Patch CREATE:
# - set cnrm.cloud.google.com/reconciler: direct
# - replace placeholder agent in parentRef.external with actual AGENT_ID
# - replace flow version in spec.versionConfigs with actual VERSION_NAME
python3 -c "
import sys, yaml, re

path = sys.argv[1]
agent_id = sys.argv[2]
version_name = sys.argv[3]

with open(path) as f:
    doc = yaml.safe_load(f)

if not doc.get('metadata'):
    doc['metadata'] = {}
if not doc['metadata'].get('annotations'):
    doc['metadata']['annotations'] = {}
doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'

spec = doc.get('spec', {})
parent_ref = spec.get('parentRef', {})
if isinstance(parent_ref, dict) and 'external' in parent_ref:
    ext = parent_ref['external']
    parent_ref['external'] = re.sub(r'(agents/)[^/]+', r'\g<1>' + agent_id, ext)

vcs = spec.get('versionConfigs', [])
if isinstance(vcs, list):
    for vc in vcs:
        if isinstance(vc, dict) and 'version' in vc:
            vc['version'] = version_name

with open(path, 'w') as f:
    yaml.dump(doc, f)
" "${CREATE}" "${AGENT_ID}" "${VERSION_NAME}"

mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXEnvironment "${ENV_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXEnvironment "${ENV_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
STATUS_RES_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_record create "spec.resourceID (server-generated)" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_RES_ID:-<none>}"

WANT_CREATE_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_CONT_RUN="$(jq -r 'if .spec.testCasesConfig.enableContinuousRun != null then (.spec.testCasesConfig.enableContinuousRun | tostring) else "" end' "${SNAP}")"
WANT_PREDEP_RUN="$(jq -r 'if .spec.testCasesConfig.enablePredeploymentRun != null then (.spec.testCasesConfig.enablePredeploymentRun | tostring) else "" end' "${SNAP}")"
WANT_VERSION="$(jq -r '.spec.versionConfigs[0].version // empty' "${SNAP}")"

# Find environment out of band via ListEnvironments
start=$(date +%s)
while :; do
  mv_rest create list-environments GET "${ENV_LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_CREATE_DISPLAY_NAME}" '[.environments[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-environments.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListEnvironments contains environment matching displayName" PASS cloud/create-list-environments.json "${CLOUD_NAME}"
  ENV_ID="${CLOUD_NAME##*/}"
  ENV_URL="https://${LOCATION_HOST}/v3/${CLOUD_NAME}?alt=json"
else
  mv_record create "ListEnvironments contains environment matching displayName" FAIL cloud/create-list-environments.json "not found in ${ENV_LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    ENV_ID="${CLOUD_NAME##*/}"
    ENV_URL="https://${LOCATION_HOST}/v3/${CLOUD_NAME}?alt=json"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create env "${ENV_URL}" 200
ENV_RESP="${MV_RUN_DIR}/cloud/create-env.json"

# Compare spec fields against cloud response
if [[ -n "${WANT_CREATE_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${ENV_RESP}" '.displayName' "${WANT_CREATE_DISPLAY_NAME}"
fi

if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${ENV_RESP}" '.description' "${WANT_DESCRIPTION}"
fi

if [[ -n "${WANT_VERSION}" ]]; then
  mv_expect_jq create "cloud versionConfigs[0].version matches spec" "${ENV_RESP}" '.versionConfigs[0].version' "${WANT_VERSION}"
fi

if [[ -n "${WANT_CONT_RUN}" ]]; then
  mv_expect_jq create "cloud enableContinuousRun matches spec" "${ENV_RESP}" '(.testCasesConfig.enableContinuousRun // false | tostring)' "${WANT_CONT_RUN}"
fi

if [[ -n "${WANT_PREDEP_RUN}" ]]; then
  mv_expect_jq create "cloud enablePredeploymentRun matches spec" "${ENV_RESP}" '(.testCasesConfig.enablePredeploymentRun // false | tostring)' "${WANT_PREDEP_RUN}"
fi

# Verify parentRef: environment resource belongs to the specified parent agent
PARENT_AGENT_PREFIX="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/environments/"
if [[ "${CLOUD_NAME}" == "${PARENT_AGENT_PREFIX}"* ]]; then
  mv_record create "cloud resource name is under spec parentRef agent" PASS "${ENV_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_NAME}"
else
  mv_record create "cloud resource name is under spec parentRef agent" FAIL "${ENV_RESP#"${MV_RUN_DIR}"/}" "expected prefix ${PARENT_AGENT_PREFIX}, got ${CLOUD_NAME}"
fi

# Observed state fields
UPDATE_TIME="$(jq -r '.updateTime // empty' "${ENV_RESP}")"
mv_record create "cloud updateTime" INFO "${ENV_RESP#"${MV_RUN_DIR}"/}" "${UPDATE_TIME:-<none>}"

mv_record create "gcloud CLI surface" INFO "${ENV_RESP#"${MV_RUN_DIR}"/}" \
  "no gcloud CLI command for dialogflow cx environments; REST GET and ListEnvironments used out of band"

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-environments GET "${ENV_LIST_URL}")"
  mv_expect_http create "REST GET verify-list-environments returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-environments.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.environments[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-environments.json")"
  mv_expect_eq create "ListEnvironments returns created environment" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-environments.json

  # Conversational check: send detectIntent query to session in this environment
  DETECT_INTENT_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/environments/${ENV_ID}/sessions/validate-session:detectIntent?alt=json"
  DETECT_PAYLOAD='{"queryInput":{"text":{"text":"hello"},"languageCode":"en"}}'
  DETECT_CODE="$(mv_rest create detect-intent POST "${DETECT_INTENT_URL}" "${DETECT_PAYLOAD}")"
  mv_expect_http create "REST POST detectIntent on environment session returns 200" 200 "${DETECT_CODE}" "cloud/create-detect-intent.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

  python3 -c "
import sys, yaml, re

path = sys.argv[1]
agent_id = sys.argv[2]
version_name = sys.argv[3]

with open(path) as f:
    doc = yaml.safe_load(f)

if not doc.get('metadata'):
    doc['metadata'] = {}
if not doc['metadata'].get('annotations'):
    doc['metadata']['annotations'] = {}
doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'

spec = doc.get('spec', {})
parent_ref = spec.get('parentRef', {})
if isinstance(parent_ref, dict) and 'external' in parent_ref:
    ext = parent_ref['external']
    parent_ref['external'] = re.sub(r'(agents/)[^/]+', r'\g<1>' + agent_id, ext)

vcs = spec.get('versionConfigs', [])
if isinstance(vcs, list):
    for vc in vcs:
        if isinstance(vc, dict) and 'version' in vc:
            vc['version'] = version_name

with open(path, 'w') as f:
    yaml.dump(doc, f)
" "${UPDATE}" "${AGENT_ID}" "${VERSION_NAME}"

  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DialogflowCXEnvironment "${ENV_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DialogflowCXEnvironment "${ENV_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"

  mv_wait_http update env "${ENV_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-env.json"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  WANT_UPD_CONT_RUN="$(jq -r 'if .spec.testCasesConfig.enableContinuousRun != null then (.spec.testCasesConfig.enableContinuousRun | tostring) else "" end' "${SNAP_UPD}")"
  WANT_UPD_PREDEP_RUN="$(jq -r 'if .spec.testCasesConfig.enablePredeploymentRun != null then (.spec.testCasesConfig.enablePredeploymentRun | tostring) else "" end' "${SNAP_UPD}")"

  if [[ -n "${WANT_UPD_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" != "${WANT_CREATE_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${UPDATE_RESP}" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  elif [[ -n "${WANT_CREATE_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName unchanged" "${UPDATE_RESP}" '.displayName' "${WANT_CREATE_DISPLAY_NAME}"
  fi

  if [[ -n "${WANT_UPD_DESCRIPTION}" && "${WANT_UPD_DESCRIPTION}" != "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description' "${WANT_UPD_DESCRIPTION}"
  elif [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description unchanged" "${UPDATE_RESP}" '.description' "${WANT_DESCRIPTION}"
  fi

  if [[ -n "${WANT_UPD_CONT_RUN}" && "${WANT_UPD_CONT_RUN}" != "${WANT_CONT_RUN}" ]]; then
    mv_expect_jq update "cloud enableContinuousRun updated to new spec" "${UPDATE_RESP}" '(.testCasesConfig.enableContinuousRun // false | tostring)' "${WANT_UPD_CONT_RUN}"
  elif [[ -n "${WANT_CONT_RUN}" ]]; then
    mv_expect_jq update "cloud enableContinuousRun unchanged" "${UPDATE_RESP}" '(.testCasesConfig.enableContinuousRun // false | tostring)' "${WANT_CONT_RUN}"
  fi

  if [[ -n "${WANT_UPD_PREDEP_RUN}" && "${WANT_UPD_PREDEP_RUN}" != "${WANT_PREDEP_RUN}" ]]; then
    mv_expect_jq update "cloud enablePredeploymentRun updated to new spec" "${UPDATE_RESP}" '(.testCasesConfig.enablePredeploymentRun // false | tostring)' "${WANT_UPD_PREDEP_RUN}"
  elif [[ -n "${WANT_PREDEP_RUN}" ]]; then
    mv_expect_jq update "cloud enablePredeploymentRun unchanged" "${UPDATE_RESP}" '(.testCasesConfig.enablePredeploymentRun // false | tostring)' "${WANT_PREDEP_RUN}"
  fi

  # Verify unchanged versionConfigs intact
  if [[ -n "${WANT_VERSION}" ]]; then
    mv_expect_jq update "cloud versionConfigs unchanged" "${UPDATE_RESP}" '.versionConfigs[0].version' "${WANT_VERSION}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_CODE="$(mv_rest update verify-list-environments GET "${ENV_LIST_URL}")"
    mv_expect_http update "REST GET verify-list-environments returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-environments.json"
    if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
      UPD_NAME="$(jq -r --arg dn "${WANT_UPD_DISPLAY_NAME}" '[.environments[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-environments.json")"
      mv_expect_eq update "ListEnvironments reflects updated displayName" "${CLOUD_NAME}" "${UPD_NAME}" cloud/update-verify-list-environments.json
    fi

    # Conversational check still works on updated environment
    DETECT_CODE="$(mv_rest update detect-intent POST "${DETECT_INTENT_URL}" "${DETECT_PAYLOAD}")"
    mv_expect_http update "REST POST detectIntent on updated environment session returns 200" 200 "${DETECT_CODE}" "cloud/update-detect-intent.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXEnvironment "${ENV_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXEnvironment "${ENV_K8S}" 300
mv_wait_http delete env-gone "${ENV_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-environments GET "${ENV_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-environments returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-environments.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.environments[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-environments.json")"
  mv_expect_eq delete "ListEnvironments no longer contains deleted environment" "" "${FOUND_DELETED}" cloud/delete-verify-list-environments.json
fi

# Cloud Audit Logs check
AUDIT_ENTRIES="$(gcloud logging read \
  "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${CLOUD_NAME}\" AND timestamp>=\"${MV_STARTED_UTC}\"" \
  --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_record delete "audit log write calls on environment" INFO "cloud/delete-audit.json" "${AUDIT_CALLS}"
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit.json" \
    "Dialogflow CX API does not emit Admin Activity audit logs for Environment sub-resources; verified via REST GET 404 and ListEnvironments"
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DialogflowCXVersion "${VERSION_K8S}" 300
mv_wait_http teardown version-gone "${VERSION_URL}" 404

mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http teardown agent-gone "${AGENT_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
