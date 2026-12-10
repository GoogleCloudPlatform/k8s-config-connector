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

# Human-style validation of the DialogflowCXEntityType controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxentitytype/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxentitytype-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing entity types)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxentitytype/dialogflowcxentitytype-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXEntityType
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

AGENT_K8S="dialogflowcxagent-${MV_UNIQUE_ID}"
ENTITYTYPE_K8S="dialogflowcxentitytype-maximal-${MV_UNIQUE_ID}"

ENTITYTYPE_URL=""
AGENT_URL=""
ENTITYTYPE_LIST_URL=""
AGENT_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents?alt=json"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxentitytype "${ENTITYTYPE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXEntityType "${ENTITYTYPE_K8S}" 300
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
  fi

  if [[ -n "${ENTITYTYPE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-entitytype GET "${ENTITYTYPE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (entity type gone)" PASS cloud/cleanup-leakcheck-entitytype.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (entity type gone)" FAIL cloud/cleanup-leakcheck-entitytype.json \
        "could not verify (HTTP ${code}); check manually: ${ENTITYTYPE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (entity type gone)" FAIL cloud/cleanup-leakcheck-entitytype.json \
        "HTTP ${code}; clean up manually: DELETE ${ENTITYTYPE_URL}"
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
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  AGENT_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='DialogflowCXAgent']; print(docs[0]['metadata']['name'] if docs else '${AGENT_K8S}')")"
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
fi

mv_apply deps "${DEPS}"
mv_wait_ready deps DialogflowCXAgent "${AGENT_K8S}" 300
SNAP_AGENT="$(mv_snapshot deps DialogflowCXAgent "${AGENT_K8S}")"
AGENT_NAME="$(jq -r '.status.name // .status.externalRef // empty' "${SNAP_AGENT}")"
AGENT_ID="${AGENT_NAME##*/}"
AGENT_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}?alt=json"
ENTITYTYPE_LIST_URL="https://global-dialogflow.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/global/agents/${AGENT_ID}/entityTypes?alt=json"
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

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ENTITYTYPE_K8S="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])")"
# If parent points to an agent, replace placeholder agent ID with the real created AGENT_ID
sed -i -E "s|(parent:[[:space:]]*\"?.*agents/)[^ /\"']+(\"?)|\\1${AGENT_ID}\\2|g" "${CREATE}"

mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXEntityType "${ENTITYTYPE_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXEntityType "${ENTITYTYPE_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
STATUS_NAME="$(jq -r '.status.name // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_KIND="$(jq -r '.spec.kind // empty' "${SNAP}")"
WANT_AUTO_EXPANSION="$(jq -r '.spec.autoExpansionMode // empty' "${SNAP}")"
WANT_FUZZY="$(jq -r '.spec.enableFuzzyExtraction // empty' "${SNAP}")"
WANT_REDACT="$(jq -r '.spec.redact // empty' "${SNAP}")"

start=$(date +%s)
while :; do
  mv_rest create list-entitytypes GET "${ENTITYTYPE_LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.entityTypes[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-entitytypes.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListEntityTypes contains entity type matching displayName" PASS cloud/create-list-entitytypes.json "${CLOUD_NAME}"
  ENTITYTYPE_ID="${CLOUD_NAME##*/}"
  ENTITYTYPE_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
else
  mv_record create "ListEntityTypes contains entity type matching displayName" FAIL cloud/create-list-entitytypes.json "not found in ${ENTITYTYPE_LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    ENTITYTYPE_ID="${CLOUD_NAME##*/}"
    ENTITYTYPE_URL="https://global-dialogflow.googleapis.com/v3/${CLOUD_NAME}?alt=json"
  fi
fi

if [[ -n "${STATUS_NAME}" && -n "${ENTITYTYPE_ID}" ]]; then
  mv_expect_eq create "status.name matches cloud entity type ID" "${ENTITYTYPE_ID}" "${STATUS_NAME}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create entitytype "${ENTITYTYPE_URL}" 200

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-entitytype.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if [[ -n "${WANT_KIND}" ]]; then
  mv_expect_jq create "cloud kind matches spec" "${MV_RUN_DIR}/cloud/create-entitytype.json" '.kind' "${WANT_KIND}"
fi

if [[ -n "${WANT_AUTO_EXPANSION}" ]]; then
  mv_expect_jq create "cloud autoExpansionMode matches spec" "${MV_RUN_DIR}/cloud/create-entitytype.json" '.autoExpansionMode' "${WANT_AUTO_EXPANSION}"
fi

if [[ -n "${WANT_FUZZY}" ]]; then
  mv_expect_jq create "cloud enableFuzzyExtraction matches spec" "${MV_RUN_DIR}/cloud/create-entitytype.json" '(.enableFuzzyExtraction // false | tostring)' "${WANT_FUZZY}"
fi

if [[ -n "${WANT_REDACT}" ]]; then
  mv_expect_jq create "cloud redact matches spec" "${MV_RUN_DIR}/cloud/create-entitytype.json" '(.redact // false | tostring)' "${WANT_REDACT}"
fi

if jq -e '.spec.entities' "${SNAP}" >/dev/null 2>&1; then
  WANT_ENTITIES="$(jq -c '[.spec.entities[]? | {value: .value, synonyms: (.synonyms // [] | sort)}] | sort_by(.value)' "${SNAP}")"
  GOT_ENTITIES="$(jq -c '[.entities[]? | {value: .value, synonyms: (.synonyms // [] | sort)}] | sort_by(.value)' "${MV_RUN_DIR}/cloud/create-entitytype.json")"
  mv_expect_eq create "cloud entities matches spec" "${WANT_ENTITIES}" "${GOT_ENTITIES}" cloud/create-entitytype.json
fi

if jq -e '.spec.excludedPhrases' "${SNAP}" >/dev/null 2>&1; then
  WANT_EXCLUDED="$(jq -c '[.spec.excludedPhrases[]? | {value: .value}] | sort_by(.value)' "${SNAP}")"
  GOT_EXCLUDED="$(jq -c '[.excludedPhrases[]? | {value: .value}] | sort_by(.value)' "${MV_RUN_DIR}/cloud/create-entitytype.json")"
  mv_expect_eq create "cloud excludedPhrases matches spec" "${WANT_EXCLUDED}" "${GOT_EXCLUDED}" cloud/create-entitytype.json
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-entitytype.json" "no gcloud CLI command for dialogflow cx entity-types; REST GET and ListEntityTypes used out of band"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-entitytypes GET "${ENTITYTYPE_LIST_URL}")"
  mv_expect_http create "REST GET verify-list-entitytypes returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-entitytypes.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.entityTypes[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-entitytypes.json")"
  mv_expect_eq create "ListEntityTypes returns created entity type" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-entitytypes.json
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
# If parent points to an agent, replace placeholder agent ID with the real created AGENT_ID
sed -i -E "s|(parent:[[:space:]]*\"?.*agents/)[^ /\"']+(\"?)|\\1${AGENT_ID}\\2|g" "${UPDATE}"

mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowCXEntityType "${ENTITYTYPE_K8S}" 300
SNAP="$(mv_snapshot update DialogflowCXEntityType "${ENTITYTYPE_K8S}")"
WANT_GEN=$(( GEN_CREATE + 1 ))
mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

mv_wait_http update entitytype "${ENTITYTYPE_URL}" 200

# Compare updated spec fields against cloud response
WANT_UPD_FUZZY="$(jq -r '.spec.enableFuzzyExtraction // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_FUZZY}" ]]; then
  mv_expect_jq update "cloud enableFuzzyExtraction updated to new spec" "${MV_RUN_DIR}/cloud/update-entitytype.json" '(.enableFuzzyExtraction // false | tostring)' "${WANT_UPD_FUZZY}"
fi

if jq -e '.spec.entities' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_ENTITIES="$(jq -c '[.spec.entities[]? | {value: .value, synonyms: (.synonyms // [] | sort)}] | sort_by(.value)' "${SNAP}")"
  GOT_UPD_ENTITIES="$(jq -c '[.entities[]? | {value: .value, synonyms: (.synonyms // [] | sort)}] | sort_by(.value)' "${MV_RUN_DIR}/cloud/update-entitytype.json")"
  mv_expect_eq update "cloud entities updated to new spec" "${WANT_UPD_ENTITIES}" "${GOT_UPD_ENTITIES}" cloud/update-entitytype.json
fi

if jq -e '.spec.excludedPhrases' "${SNAP}" >/dev/null 2>&1; then
  WANT_UPD_EXCLUDED="$(jq -c '[.spec.excludedPhrases[]? | {value: .value}] | sort_by(.value)' "${SNAP}")"
  GOT_UPD_EXCLUDED="$(jq -c '[.excludedPhrases[]? | {value: .value}] | sort_by(.value)' "${MV_RUN_DIR}/cloud/update-entitytype.json")"
  mv_expect_eq update "cloud excludedPhrases updated to new spec" "${WANT_UPD_EXCLUDED}" "${GOT_UPD_EXCLUDED}" cloud/update-entitytype.json
fi

# Compare preserved unchanged fields
WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_DISPLAY_NAME}" && "${WANT_UPD_DISPLAY_NAME}" != "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-entitytype.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
elif [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName unchanged" "${MV_RUN_DIR}/cloud/update-entitytype.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_UPD_KIND="$(jq -r '.spec.kind // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_KIND}" && "${WANT_UPD_KIND}" != "${WANT_KIND}" ]]; then
  mv_expect_jq update "cloud kind updated to new spec" "${MV_RUN_DIR}/cloud/update-entitytype.json" '.kind' "${WANT_UPD_KIND}"
elif [[ -n "${WANT_KIND}" ]]; then
  mv_expect_jq update "cloud kind unchanged" "${MV_RUN_DIR}/cloud/update-entitytype.json" '.kind' "${WANT_KIND}"
fi

WANT_UPD_AUTO_EXPANSION="$(jq -r '.spec.autoExpansionMode // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_AUTO_EXPANSION}" && "${WANT_UPD_AUTO_EXPANSION}" != "${WANT_AUTO_EXPANSION}" ]]; then
  mv_expect_jq update "cloud autoExpansionMode updated to new spec" "${MV_RUN_DIR}/cloud/update-entitytype.json" '.autoExpansionMode' "${WANT_UPD_AUTO_EXPANSION}"
elif [[ -n "${WANT_AUTO_EXPANSION}" ]]; then
  mv_expect_jq update "cloud autoExpansionMode unchanged" "${MV_RUN_DIR}/cloud/update-entitytype.json" '.autoExpansionMode' "${WANT_AUTO_EXPANSION}"
fi

WANT_UPD_REDACT="$(jq -r '.spec.redact // empty' "${SNAP}")"
if [[ -n "${WANT_UPD_REDACT}" && "${WANT_UPD_REDACT}" != "${WANT_REDACT}" ]]; then
  mv_expect_jq update "cloud redact updated to new spec" "${MV_RUN_DIR}/cloud/update-entitytype.json" '(.redact // false | tostring)' "${WANT_UPD_REDACT}"
elif [[ -n "${WANT_REDACT}" ]]; then
  mv_expect_jq update "cloud redact unchanged" "${MV_RUN_DIR}/cloud/update-entitytype.json" '(.redact // false | tostring)' "${WANT_REDACT}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-entitytypes GET "${ENTITYTYPE_LIST_URL}")"
  mv_expect_http update "REST GET verify-list-entitytypes returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-entitytypes.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.entityTypes[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-entitytypes.json")"
  mv_expect_eq update "ListEntityTypes reflects updated entity type" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/update-verify-list-entitytypes.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowCXEntityType "${ENTITYTYPE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXEntityType "${ENTITYTYPE_K8S}" 300
mv_wait_http delete entitytype-gone "${ENTITYTYPE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-entitytypes GET "${ENTITYTYPE_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-entitytypes returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-entitytypes.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.entityTypes[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-entitytypes.json")"
  mv_expect_eq delete "ListEntityTypes no longer contains deleted entity type" "" "${FOUND_DELETED}" cloud/delete-verify-list-entitytypes.json
fi

# Dialogflow CX API does not emit Cloud Audit Log (Admin Activity) entries for
# EntityType child resource mutations (only for top-level Agents).
# Verified delete out of band via REST GET 404 and ListEntityTypes omission above.
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-entitytype-gone.json" \
  "Dialogflow CX API does not emit Admin Activity audit logs for EntityType sub-resources; verified via REST GET 404 and ListEntityTypes"

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http teardown agent-gone "${AGENT_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
