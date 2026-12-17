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

# Human-style validation of the DialogflowCXAgent controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowcxagent/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowcxagent-maximal test fixture)
#   FUNCTIONAL=1     run functional check (detect intent + start flow verification)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflowcx/v1alpha1/dialogflowcxagent/dialogflowcxagent-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowCXAgent
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Ensure direct reconciler annotation is set so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if re.search(r'\n  annotations:\n', content):
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    with open(sys.argv[1], 'w') as f:
        f.write(content)
" "${manifest}"
}

ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi

AGENT_K8S="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['spec'].get('location', 'global'))")"
WANT_CREATE_DISPLAY_NAME="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['spec']['displayName'])")"

LOCATION_HOST="${LOCATION}-dialogflow.googleapis.com"
AGENT_LIST_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents?alt=json"

AGENT_ID=""
AGENT_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowcxagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowCXAgent "${AGENT_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
    fi
  fi

  # If AGENT_URL is not set yet, check AGENT_LIST_URL to see if agent with displayName was created
  if [[ -z "${AGENT_URL:-}" ]]; then
    mv_rest cleanup check-created-agent GET "${AGENT_LIST_URL}" >/dev/null 2>&1 || true
    local list_file="${MV_RUN_DIR}/cloud/cleanup-check-created-agent.json"
    if [[ -f "${list_file}" ]]; then
      local found_name
      found_name="$(jq -r --arg dn "${WANT_CREATE_DISPLAY_NAME}" '[.agents[]? | select(.displayName==$dn)][0].name // empty' "${list_file}")"
      if [[ -n "${found_name}" ]]; then
        AGENT_ID="${found_name##*/}"
        AGENT_URL="https://${LOCATION_HOST}/v3/${found_name}?alt=json"
      fi
    fi
  fi

  if [[ -n "${AGENT_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-agent GET "${AGENT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" PASS cloud/cleanup-leakcheck-agent.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "could not verify (HTTP ${code}); check manually: ${AGENT_URL}"
    else
      # If still present, attempt DELETE via REST
      mv_rest cleanup manual-delete-agent DELETE "${AGENT_URL}" >/dev/null 2>&1 || true
      local check_again
      check_again="$(mv_rest cleanup leakcheck-agent-again GET "${AGENT_URL}")"
      if [[ "${check_again}" == "404" ]]; then
        mv_record cleanup "no leaked GCP resources (agent cleaned up manually)" PASS cloud/cleanup-leakcheck-agent-again.json "HTTP 404"
      else
        mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
          "HTTP ${code}; clean up manually: DELETE ${AGENT_URL}"
      fi
    fi
  else
    mv_record cleanup "no leaked GCP resources (agent never created)" PASS "" "AGENT_URL unset"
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
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for dependencies if any exist
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowCXAgent "${AGENT_K8S}" 300
SNAP="$(mv_snapshot create DialogflowCXAgent "${AGENT_K8S}")"

STATUS_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
STATUS_NAME="$(jq -r '.status.name // empty' "${SNAP}")"
STATUS_START_FLOW="$(jq -r '.status.startFlow // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_EXT_REF:-<none>}"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"
mv_record create "status.startFlow" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_START_FLOW:-<none>}"

AGENT_ID="${STATUS_NAME:-${STATUS_EXT_REF##*/}}"

# Out-of-band: Poll ListAgents until created agent is returned
start=$(date +%s)
while :; do
  mv_rest create list-agents GET "${AGENT_LIST_URL}" >/dev/null
  FOUND_AGENT_NAME="$(jq -r --arg dn "${WANT_CREATE_DISPLAY_NAME}" '[.agents[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-agents.json")"
  [[ -n "${FOUND_AGENT_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${FOUND_AGENT_NAME}" ]]; then
  mv_record create "ListAgents contains agent matching displayName" PASS cloud/create-list-agents.json "${FOUND_AGENT_NAME}"
  [[ -z "${AGENT_ID}" ]] && AGENT_ID="${FOUND_AGENT_NAME##*/}"
else
  mv_record create "ListAgents contains agent matching displayName" FAIL cloud/create-list-agents.json "not found in ${AGENT_LIST_URL}"
fi

AGENT_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}?alt=json"
mv_wait_http create agent-rest "${AGENT_URL}" 200 120
CREATE_RESP="${MV_RUN_DIR}/cloud/create-agent-rest.json"

# Check spec fields out of band
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DEFAULT_LANG="$(jq -r '.spec.defaultLanguageCode // empty' "${SNAP}")"
WANT_TIME_ZONE="$(jq -r '.spec.timeZone // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_AVATAR_URI="$(jq -r '.spec.avatarUri // empty' "${SNAP}")"
WANT_SPELL_CORRECTION="$(jq -r '.spec.enableSpellCorrection // false | tostring' "${SNAP}")"
WANT_STACKDRIVER_LOGGING="$(jq -r '.spec.enableStackdriverLogging // false | tostring' "${SNAP}")"
WANT_LANGS_CSV="$(jq -r '.spec.supportedLanguageCodes // [] | sort | join(",")' "${SNAP}")"
WANT_SECURITY_SETTINGS="$(jq -r '.spec.securitySettings // empty' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "displayName matches spec" "${CREATE_RESP}" '(.displayName // "")' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DEFAULT_LANG}" ]]; then
  mv_expect_jq create "defaultLanguageCode matches spec" "${CREATE_RESP}" '(.defaultLanguageCode // "")' "${WANT_DEFAULT_LANG}"
fi
if [[ -n "${WANT_TIME_ZONE}" ]]; then
  mv_expect_jq create "timeZone matches spec" "${CREATE_RESP}" '(.timeZone // "")' "${WANT_TIME_ZONE}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "description matches spec" "${CREATE_RESP}" '(.description // "")' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_AVATAR_URI}" ]]; then
  mv_expect_jq create "avatarUri matches spec" "${CREATE_RESP}" '(.avatarUri // "")' "${WANT_AVATAR_URI}"
fi
if [[ -n "${WANT_SPELL_CORRECTION}" ]]; then
  mv_expect_jq create "enableSpellCorrection matches spec" "${CREATE_RESP}" '(.enableSpellCorrection // false | tostring)' "${WANT_SPELL_CORRECTION}"
fi
if [[ -n "${WANT_STACKDRIVER_LOGGING}" ]]; then
  mv_expect_jq create "enableStackdriverLogging matches spec" "${CREATE_RESP}" '(.enableStackdriverLogging // false | tostring)' "${WANT_STACKDRIVER_LOGGING}"
fi
if [[ -n "${WANT_LANGS_CSV}" ]]; then
  mv_expect_jq create "supportedLanguageCodes matches spec" "${CREATE_RESP}" '(.supportedLanguageCodes // [] | sort | join(","))' "${WANT_LANGS_CSV}"
fi
if [[ -n "${WANT_SECURITY_SETTINGS}" ]]; then
  mv_expect_jq create "securitySettings matches spec" "${CREATE_RESP}" '(.securitySettings // "")' "${WANT_SECURITY_SETTINGS}"
fi

# startFlow verification
CLOUD_START_FLOW="$(jq -r '.startFlow // empty' "${CREATE_RESP}")"
if [[ -n "${CLOUD_START_FLOW}" ]]; then
  mv_expect_jq create "startFlow is initialized in cloud response" "${CREATE_RESP}" '(.startFlow | test("^projects/.+/locations/.+/agents/.+/flows/00000000-0000-0000-0000-000000000000$") | tostring)' "true"
  if [[ -n "${STATUS_START_FLOW}" ]]; then
    mv_expect_eq create "status.startFlow matches cloud startFlow" "${CLOUD_START_FLOW}" "${STATUS_START_FLOW}" "${SNAP#"${MV_RUN_DIR}"/}"
  fi
fi

# Record gcloud CLI surface note (per skill instructions when no CLI surface exists)
mv_record create "gcloud CLI surface" INFO "${CREATE_RESP#"${MV_RUN_DIR}"/}" \
  "no gcloud CLI command for dialogflow cx agents; REST GET and ListAgents used out of band"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. Flow check: verify agent has default start flow accessible via REST
  FLOWS_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/flows?alt=json"
  mv_rest create list-flows GET "${FLOWS_URL}" >/dev/null
  START_FLOW_NAME="$(jq -r '[.flows[]? | select(.displayName=="Default Start Flow")][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-flows.json")"
  if [[ -n "${START_FLOW_NAME}" ]]; then
    mv_record create "agent has functional default start flow" PASS cloud/create-list-flows.json "${START_FLOW_NAME}"
  else
    mv_record create "agent has functional default start flow" FAIL cloud/create-list-flows.json "start flow not found in ${FLOWS_URL}"
  fi

  # 2. Conversational check: send detectIntent query to session
  DETECT_INTENT_URL="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/sessions/validate-session:detectIntent?alt=json"
  DETECT_PAYLOAD='{"queryInput":{"text":{"text":"hello"},"languageCode":"en"}}'
  mv_rest create detect-intent POST "${DETECT_INTENT_URL}" "${DETECT_PAYLOAD}" >/dev/null
  MATCHED_INTENT="$(jq -r '.queryResult.match.intent.displayName // empty' "${MV_RUN_DIR}/cloud/create-detect-intent.json")"
  if [[ "${MATCHED_INTENT}" == "Default Welcome Intent" ]]; then
    mv_record create "agent detectIntent responds with Default Welcome Intent" PASS cloud/create-detect-intent.json "matched: ${MATCHED_INTENT}"
  else
    mv_record create "agent detectIntent responds with Default Welcome Intent" FAIL cloud/create-detect-intent.json "unexpected match: ${MATCHED_INTENT:-none}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DialogflowCXAgent "${AGENT_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DialogflowCXAgent "${AGENT_K8S}")"

  mv_wait_http update agent-rest "${AGENT_URL}" 200 120
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-agent-rest.json"

  UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  UPD_TIME_ZONE="$(jq -r '.spec.timeZone // empty' "${SNAP_UPD}")"
  UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  UPD_SPELL_CORRECTION="$(jq -r '.spec.enableSpellCorrection // false | tostring' "${SNAP_UPD}")"
  UPD_SPEECH_ADAPTATION="$(jq -r '.spec.speechToTextSettings.enableSpeechAdaptation // false | tostring' "${SNAP_UPD}")"
  UPD_LANGS_CSV="$(jq -r '.spec.supportedLanguageCodes // [] | sort | join(",")' "${SNAP_UPD}")"
  UPD_SECURITY_SETTINGS="$(jq -r '.spec.securitySettings // empty' "${SNAP_UPD}")"

  if [[ -n "${UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "displayName updated" "${UPDATE_RESP}" '(.displayName // "")' "${UPD_DISPLAY_NAME}"
  fi
  if [[ -n "${UPD_TIME_ZONE}" ]]; then
    mv_expect_jq update "timeZone updated" "${UPDATE_RESP}" '(.timeZone // "")' "${UPD_TIME_ZONE}"
  fi
  if [[ -n "${UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "description updated" "${UPDATE_RESP}" '(.description // "")' "${UPD_DESCRIPTION}"
  fi
  if [[ -n "${UPD_SPELL_CORRECTION}" ]]; then
    mv_expect_jq update "enableSpellCorrection updated" "${UPDATE_RESP}" '(.enableSpellCorrection // false | tostring)' "${UPD_SPELL_CORRECTION}"
  fi
  if [[ "${UPD_SPEECH_ADAPTATION}" != "false" ]]; then
    mv_expect_jq update "speechToTextSettings.enableSpeechAdaptation updated" "${UPDATE_RESP}" '(.speechToTextSettings.enableSpeechAdaptation // false | tostring)' "${UPD_SPEECH_ADAPTATION}"
  fi
  if [[ -n "${UPD_LANGS_CSV}" ]]; then
    mv_expect_jq update "supportedLanguageCodes updated" "${UPDATE_RESP}" '(.supportedLanguageCodes // [] | sort | join(","))' "${UPD_LANGS_CSV}"
  fi
  if [[ -n "${UPD_SECURITY_SETTINGS}" ]]; then
    mv_expect_jq update "securitySettings updated" "${UPDATE_RESP}" '(.securitySettings // "")' "${UPD_SECURITY_SETTINGS}"
  fi

  # Verify unchanged fields intact
  mv_expect_jq update "defaultLanguageCode unchanged" "${UPDATE_RESP}" '(.defaultLanguageCode // "")' "${WANT_DEFAULT_LANG}"
  if [[ -n "${WANT_AVATAR_URI}" ]]; then
    mv_expect_jq update "avatarUri unchanged" "${UPDATE_RESP}" '(.avatarUri // "")' "${WANT_AVATAR_URI}"
  fi
  mv_expect_jq update "enableStackdriverLogging unchanged" "${UPDATE_RESP}" '(.enableStackdriverLogging // false | tostring)' "${WANT_STACKDRIVER_LOGGING}"
  if [[ -n "${CLOUD_START_FLOW}" ]]; then
    mv_expect_jq update "startFlow unchanged" "${UPDATE_RESP}" '(.startFlow // "")' "${CLOUD_START_FLOW}"
  fi

  # Functional check on update: verify detectIntent works in newly supported language
  if [[ "${FUNCTIONAL}" == "1" && "${UPD_LANGS_CSV}" =~ "es" ]]; then
    DETECT_INTENT_URL_ES="https://${LOCATION_HOST}/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agents/${AGENT_ID}/sessions/validate-session-es:detectIntent?alt=json"
    DETECT_PAYLOAD_ES='{"queryInput":{"text":{"text":"hola"},"languageCode":"es"}}'
    mv_rest update detect-intent-es POST "${DETECT_INTENT_URL_ES}" "${DETECT_PAYLOAD_ES}" >/dev/null
    MATCHED_INTENT_ES="$(jq -r '.queryResult.match.intent.displayName // empty' "${MV_RUN_DIR}/cloud/update-detect-intent-es.json")"
    if [[ "${MATCHED_INTENT_ES}" == "Default Welcome Intent" ]]; then
      mv_record update "agent detectIntent responds in updated language (es)" PASS cloud/update-detect-intent-es.json "matched: ${MATCHED_INTENT_ES}"
    else
      mv_record update "agent detectIntent responds in updated language (es)" FAIL cloud/update-detect-intent-es.json "unexpected match: ${MATCHED_INTENT_ES:-none}"
    fi
  fi
else
  mv_record update "update" INFO "" "no update.yaml provided"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_wait_ready steady DialogflowCXAgent "${AGENT_K8S}" 60

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowCXAgent "${AGENT_K8S}" 300
mv_wait_http delete agent-rest-404 "${AGENT_URL}" 404 120

# Functional check: verify agent is no longer returned in ListAgents
mv_rest delete list-agents GET "${AGENT_LIST_URL}" >/dev/null
DELETED_AGENT="$(jq -r --arg id "${AGENT_ID}" '[.agents[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-agents.json")"
if [[ -z "${DELETED_AGENT}" ]]; then
  mv_record delete "agent removed from ListAgents" PASS cloud/delete-list-agents.json ""
else
  mv_record delete "agent removed from ListAgents" FAIL cloud/delete-list-agents.json "agent still listed: ${DELETED_AGENT}"
fi

# Audit log verification:
# In Dialogflow CX Agents:
# - CreateAgent logs with protoPayload.resourceName set to parent location (projects/.../locations/${LOCATION})
#   and protoPayload.response.name set to projects/.../locations/${LOCATION}/agents/${AGENT_ID}.
# - UpdateAgent and DeleteAgent log with protoPayload.resourceName set to
#   projects/.../locations/${LOCATION}/agents/${AGENT_ID}.
EXPECTED_AUDIT="UpdateAgent,DeleteAgent"
if [[ -z "${UPDATE}" ]]; then
  EXPECTED_AUDIT="DeleteAgent"
fi
mv_expect_audit delete audit-agent "agents/${AGENT_ID}" "${EXPECTED_AUDIT}" 240

# Verify CreateAgent was called for this agent via protoPayload.response.name in Cloud Audit Logs
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"dialogflow.googleapis.com\" AND protoPayload.methodName=\"google.cloud.dialogflow.cx.v3.Agents.CreateAgent\" AND protoPayload.response.name:\"agents/${AGENT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  got_create="$(jq -r '.[0].protoPayload.methodName // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || true)"
  [[ -n "${got_create}" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
if [[ "${got_create}" == *"CreateAgent"* ]]; then
  mv_record delete "audit log records CreateAgent for agent" PASS "${CREATE_AUDIT_OUT}" "${got_create}"
else
  mv_record delete "audit log records CreateAgent for agent" FAIL "${CREATE_AUDIT_OUT}" "not found with filter: ${FILTER_CREATE}"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
else
  mv_record teardown "dependencies" INFO "" "none to tear down"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
