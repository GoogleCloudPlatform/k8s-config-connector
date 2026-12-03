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

# Human-style validation of the DiscoveryEngineAssistant controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryengineassistant/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryengineassistant-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (listing assistants)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryengineassistant/discoveryengineassistant-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DiscoveryEngineAssistant
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
DATASTORE_K8S="datastore-${MV_UNIQUE_ID}"
ENGINE_K8S="engine-${MV_UNIQUE_ID}"
ASSISTANT_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ASSISTANT_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ASSISTANT_ID="${ASSISTANT_ID:-${ASSISTANT_K8S}}"
DATASTORE_ID="${DATASTORE_K8S}"
ENGINE_ID="${ENGINE_K8S}"
LOCATION="global"
COLLECTION="default_collection"

API_BASE="https://discoveryengine.googleapis.com/v1"
COLLECTION_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/collections/${COLLECTION}"
DATASTORE_URL="${COLLECTION_URL}/dataStores/${DATASTORE_ID}"
ENGINE_URL="${COLLECTION_URL}/engines/${ENGINE_ID}"
ASSISTANT_URL="${ENGINE_URL}/assistants/${ASSISTANT_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryengineassistant "${ASSISTANT_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineAssistant "${ASSISTANT_K8S}" 300
    mv_kubectl get discoveryengineengine "${ENGINE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineEngine "${ENGINE_K8S}" 300
    mv_kubectl get discoveryenginedatastore "${DATASTORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-assistant GET "${ASSISTANT_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (assistant gone)" PASS cloud/cleanup-leakcheck-assistant.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (assistant gone)" FAIL cloud/cleanup-leakcheck-assistant.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${ASSISTANT_URL}"
  else
    mv_record cleanup "no leaked GCP resources (assistant gone)" FAIL cloud/cleanup-leakcheck-assistant.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" -H \"x-goog-user-project: ${GCP_PROJECT_ID}\" ${ASSISTANT_URL}"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup discoveryengine.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
  mv_wait_ready deps DiscoveryEngineEngine "${ENGINE_K8S}" 300
  mv_wait_http deps datastore "${DATASTORE_URL}" 200
  mv_wait_http deps engine "${ENGINE_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineAssistant "${ASSISTANT_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineAssistant "${ASSISTANT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create assistant "${ASSISTANT_URL}" 200

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_DEFAULT_LANGUAGE="$(jq -r '.spec.generationConfig.defaultLanguage // empty' "${SNAP}")"
WANT_ADDITIONAL_INSTRUCTION="$(jq -r '.spec.generationConfig.systemInstruction.additionalSystemInstruction // empty' "${SNAP}")"
WANT_WEB_GROUNDING="$(jq -r '.spec.webGroundingType // empty' "${SNAP}")"
WANT_PHRASE="$(jq -r '.spec.customerPolicy.bannedPhrases[0].phrase // empty' "${SNAP}")"
WANT_MATCH_TYPE="$(jq -r '.spec.customerPolicy.bannedPhrases[0].matchType // empty' "${SNAP}")"
WANT_IGNORE_DIACRITICS="$(jq -r '.spec.customerPolicy.bannedPhrases[0].ignoreDiacritics // false' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_DEFAULT_LANGUAGE}" ]]; then
  mv_expect_jq create "cloud generationConfig.defaultLanguage matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.generationConfig.defaultLanguage' "${WANT_DEFAULT_LANGUAGE}"
fi
if [[ -n "${WANT_ADDITIONAL_INSTRUCTION}" ]]; then
  mv_expect_jq create "cloud generationConfig.systemInstruction.additionalSystemInstruction matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.generationConfig.systemInstruction.additionalSystemInstruction' "${WANT_ADDITIONAL_INSTRUCTION}"
fi
if [[ -n "${WANT_WEB_GROUNDING}" ]]; then
  mv_expect_jq create "cloud webGroundingType matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.webGroundingType' "${WANT_WEB_GROUNDING}"
fi
if [[ -n "${WANT_PHRASE}" ]]; then
  mv_expect_jq create "cloud customerPolicy.bannedPhrases[0].phrase matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.customerPolicy.bannedPhrases[0].phrase' "${WANT_PHRASE}"
fi
if [[ -n "${WANT_MATCH_TYPE}" ]]; then
  mv_expect_jq create "cloud customerPolicy.bannedPhrases[0].matchType matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '.customerPolicy.bannedPhrases[0].matchType' "${WANT_MATCH_TYPE}"
fi
mv_expect_jq create "cloud customerPolicy.bannedPhrases[0].ignoreDiacritics matches spec" "${MV_RUN_DIR}/cloud/create-assistant.json" '(.customerPolicy.bannedPhrases[0].ignoreDiacritics // false | tostring)' "${WANT_IGNORE_DIACRITICS}"

# Resource name in cloud ends with assistant ID
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-assistant.json")"
EXPECTED_SUFFIX="/engines/${ENGINE_ID}/assistants/${ASSISTANT_ID}"
if [[ "${GOT_NAME}" == *"${EXPECTED_SUFFIX}" ]]; then
  mv_record create "cloud resource name ends with expected assistant ID" PASS cloud/create-assistant.json "${GOT_NAME}"
else
  mv_record create "cloud resource name ends with expected assistant ID" FAIL cloud/create-assistant.json "want *${EXPECTED_SUFFIX}, got ${GOT_NAME}"
fi

# Note on gcloud CLI support:
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for discoveryengine assistant; verified via REST"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-assistants GET "${ENGINE_URL}/assistants")"
  mv_expect_http create "REST GET list-assistants returns 200" 200 "${LIST_CODE}" "cloud/create-list-assistants.json"
  FOUND_ASST="$(jq -r --arg ID "${ASSISTANT_ID}" '[.assistants[]? | select(.name | endswith("/assistants/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-assistants.json")"
  if [[ -n "${FOUND_ASST}" ]]; then
    mv_record create "List assistants contains created assistant" PASS cloud/create-list-assistants.json "${FOUND_ASST}"
  else
    mv_record create "List assistants contains created assistant" FAIL cloud/create-list-assistants.json "assistant ${ASSISTANT_ID} not found in engine"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DiscoveryEngineAssistant "${ASSISTANT_K8S}" 300
SNAP="$(mv_snapshot update DiscoveryEngineAssistant "${ASSISTANT_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update assistant "${ASSISTANT_URL}" 200

# Verify changed fields
WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPDATED_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_UPDATED_ADDITIONAL_INSTRUCTION="$(jq -r '.spec.generationConfig.systemInstruction.additionalSystemInstruction // empty' "${SNAP}")"
WANT_UPDATED_TOGGLE_OFF="$(jq -r '.spec.defaultWebGroundingToggleOff // false' "${SNAP}")"
WANT_UPDATED_PHRASE="$(jq -r '.spec.customerPolicy.bannedPhrases[0].phrase // empty' "${SNAP}")"
WANT_UPDATED_MATCH_TYPE="$(jq -r '.spec.customerPolicy.bannedPhrases[0].matchType // empty' "${SNAP}")"
WANT_UPDATED_IGNORE_DIACRITICS="$(jq -r '.spec.customerPolicy.bannedPhrases[0].ignoreDiacritics // false' "${SNAP}")"

if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
fi
if [[ -n "${WANT_UPDATED_DESCRIPTION}" ]]; then
  mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '.description' "${WANT_UPDATED_DESCRIPTION}"
fi
if [[ -n "${WANT_UPDATED_ADDITIONAL_INSTRUCTION}" ]]; then
  mv_expect_jq update "cloud generationConfig.systemInstruction.additionalSystemInstruction updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '.generationConfig.systemInstruction.additionalSystemInstruction' "${WANT_UPDATED_ADDITIONAL_INSTRUCTION}"
fi
mv_expect_jq update "cloud defaultWebGroundingToggleOff updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '(.defaultWebGroundingToggleOff // false | tostring)' "${WANT_UPDATED_TOGGLE_OFF}"
if [[ -n "${WANT_UPDATED_PHRASE}" ]]; then
  mv_expect_jq update "cloud customerPolicy.bannedPhrases[0].phrase updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '.customerPolicy.bannedPhrases[0].phrase' "${WANT_UPDATED_PHRASE}"
fi
if [[ -n "${WANT_UPDATED_MATCH_TYPE}" ]]; then
  mv_expect_jq update "cloud customerPolicy.bannedPhrases[0].matchType updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '.customerPolicy.bannedPhrases[0].matchType' "${WANT_UPDATED_MATCH_TYPE}"
fi
mv_expect_jq update "cloud customerPolicy.bannedPhrases[0].ignoreDiacritics updated to new spec" "${MV_RUN_DIR}/cloud/update-assistant.json" '(.customerPolicy.bannedPhrases[0].ignoreDiacritics // false | tostring)' "${WANT_UPDATED_IGNORE_DIACRITICS}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update list-assistants GET "${ENGINE_URL}/assistants")"
  mv_expect_http update "REST GET list-assistants returns 200 after update" 200 "${LIST_CODE}" "cloud/update-list-assistants.json"
  UPDATED_DISPLAY="$(jq -r --arg ID "${ASSISTANT_ID}" '[.assistants[]? | select(.name | endswith("/assistants/" + $ID))][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-list-assistants.json")"
  mv_expect_eq update "List assistants reflects updated displayName" "${WANT_UPDATED_DISPLAY_NAME}" "${UPDATED_DISPLAY}" cloud/update-list-assistants.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineAssistant "${ASSISTANT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineAssistant "${ASSISTANT_K8S}" 300
mv_wait_http delete assistant-gone "${ASSISTANT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-assistants GET "${ENGINE_URL}/assistants")"
  mv_expect_http delete "REST GET list-assistants returns 200" 200 "${LIST_CODE}" "cloud/delete-list-assistants.json"
  FOUND_DELETED="$(jq -r --arg ID "${ASSISTANT_ID}" '[.assistants[]? | select(.name | endswith("/assistants/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-assistants.json")"
  mv_expect_eq delete "List assistants no longer contains deleted assistant" "" "${FOUND_DELETED}" cloud/delete-list-assistants.json
fi

# Audit log check
expect_assistant_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${ASSISTANT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(jq -r '[.[].protoPayload.methodName | split(".") | last] | join(",")' "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "${out}"
  mv_expect_eq "${phase}" "audit log write calls for ${ASSISTANT_ID}" "${want}" "${got}" "${out}"
}

expect_assistant_audit delete audit-assistant "UpdateAssistant,DeleteAssistant"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown DiscoveryEngineEngine "${ENGINE_K8S}" 300
  mv_delete teardown DiscoveryEngineDataStore "${DATASTORE_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
