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

# Human-style validation of the DialogflowAgent controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowagent/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowagent-maximal test fixture)
#   FUNCTIONAL=1     run functional check (detect intent conversational queries)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowagent/dialogflowagent-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowAgent
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests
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
AGENT_URL="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/agent"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowagent "${AGENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DialogflowAgent "${AGENT_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
    fi
  fi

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
    # Attempt REST deletion if KCC delete didn't clean it up
    mv_rest cleanup delete-leaked-agent DELETE "${AGENT_URL}" >/dev/null 2>&1 || true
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

# Normalization helpers for enums
norm_match_mode() {
  case "$1" in
    1|MATCH_MODE_HYBRID) echo "MATCH_MODE_HYBRID" ;;
    2|MATCH_MODE_ML_ONLY) echo "MATCH_MODE_ML_ONLY" ;;
    *) echo "$1" ;;
  esac
}

norm_api_version() {
  case "$1" in
    1|API_VERSION_V1) echo "API_VERSION_V1" ;;
    2|API_VERSION_V2) echo "API_VERSION_V2" ;;
    3|API_VERSION_V2_BETA_1) echo "API_VERSION_V2_BETA_1" ;;
    *) echo "$1" ;;
  esac
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup dialogflow.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_record deps "dependencies" INFO "" "dependencies applied"
else
  mv_record deps "dependencies" INFO "" "none required for DialogflowAgent"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowAgent "${AGENT_K8S}" 300
SNAP="$(mv_snapshot create DialogflowAgent "${AGENT_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

mv_wait_http create agent "${AGENT_URL}" 200
CREATE_JSON="${MV_RUN_DIR}/cloud/create-agent.json"

# Out-of-band CLI describe check
mv_cli create gcloud-describe -- gcloud alpha dialogflow agent describe --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${GCP_PROJECT_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud alpha dialogflow agent describe succeeds" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud alpha dialogflow agent describe succeeds" FAIL cloud/create-gcloud-describe.txt "agent describe failed or not found"
fi

# Verify parent
mv_expect_jq create "cloud parent matches project" "${CREATE_JSON}" '.parent // empty' "projects/${GCP_PROJECT_ID}"

# Verify spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CREATE_JSON}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_DEFAULT_LANG="$(jq -r '.spec.defaultLanguageCode // empty' "${SNAP}")"
if [[ -n "${WANT_DEFAULT_LANG}" ]]; then
  mv_expect_jq create "cloud defaultLanguageCode matches spec" "${CREATE_JSON}" '.defaultLanguageCode // empty' "${WANT_DEFAULT_LANG}"
fi

WANT_TIME_ZONE="$(jq -r '.spec.timeZone // empty' "${SNAP}")"
if [[ -n "${WANT_TIME_ZONE}" ]]; then
  mv_expect_jq create "cloud timeZone matches spec" "${CREATE_JSON}" '.timeZone // empty' "${WANT_TIME_ZONE}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CREATE_JSON}" '.description // empty' "${WANT_DESC}"
fi

WANT_SUPP_LANG="$(jq -r '[.spec.supportedLanguageCodes[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_SUPP_LANG}" ]]; then
  GOT_SUPP_LANG="$(jq -r '[.supportedLanguageCodes[]?] | sort | join(",")' "${CREATE_JSON}")"
  mv_expect_eq create "cloud supportedLanguageCodes match spec" "${WANT_SUPP_LANG}" "${GOT_SUPP_LANG}" "cloud/create-agent.json"
fi

WANT_LOGGING="$(jq -r 'if .spec.enableLogging != null then (.spec.enableLogging | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_LOGGING}" ]]; then
  GOT_LOGGING="$(jq -r 'if .enableLogging != null then (.enableLogging | tostring) else "false" end' "${CREATE_JSON}")"
  mv_expect_eq create "cloud enableLogging matches spec" "${WANT_LOGGING}" "${GOT_LOGGING}" "cloud/create-agent.json"
fi

WANT_MATCH_MODE="$(jq -r '.spec.matchMode // empty' "${SNAP}")"
if [[ -n "${WANT_MATCH_MODE}" ]]; then
  RAW_MATCH_MODE="$(jq -r '.matchMode // empty' "${CREATE_JSON}")"
  GOT_MATCH_MODE="$(norm_match_mode "${RAW_MATCH_MODE}")"
  mv_expect_eq create "cloud matchMode matches spec" "${WANT_MATCH_MODE}" "${GOT_MATCH_MODE}" "cloud/create-agent.json"
fi

WANT_THRESHOLD="$(jq -r 'if .spec.classificationThreshold != null then (((.spec.classificationThreshold * 100 | round) / 100) | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_THRESHOLD}" ]]; then
  GOT_THRESHOLD="$(jq -r 'if .classificationThreshold != null then (((.classificationThreshold * 100 | round) / 100) | tostring) else "0" end' "${CREATE_JSON}")"
  mv_expect_eq create "cloud classificationThreshold matches spec" "${WANT_THRESHOLD}" "${GOT_THRESHOLD}" "cloud/create-agent.json"
fi

WANT_API_VER="$(jq -r '.spec.apiVersion // empty' "${SNAP}")"
if [[ -n "${WANT_API_VER}" ]]; then
  RAW_API_VER="$(jq -r '.apiVersion // empty' "${CREATE_JSON}")"
  GOT_API_VER="$(norm_api_version "${RAW_API_VER}")"
  mv_expect_eq create "cloud apiVersion matches spec" "${WANT_API_VER}" "${GOT_API_VER}" "cloud/create-agent.json"
fi

WANT_AVATAR_URI="$(jq -r '.spec.avatarUri // empty' "${SNAP}")"
if [[ -n "${WANT_AVATAR_URI}" ]]; then
  mv_expect_jq create "cloud avatarUri matches spec" "${CREATE_JSON}" '.avatarUri // empty' "${WANT_AVATAR_URI}"
fi

WANT_TIER="$(jq -r '.spec.tier // empty' "${SNAP}")"
if [[ -n "${WANT_TIER}" ]]; then
  mv_expect_jq create "cloud tier matches spec" "${CREATE_JSON}" '.tier // empty' "${WANT_TIER}"
fi

# Functional check: query conversational agent using detectIntent
if [[ "${FUNCTIONAL}" == "1" ]]; then
  SESSION_ID="session-${MV_UNIQUE_ID}"
  DETECT_URL="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/agent/sessions/${SESSION_ID}:detectIntent"
  DETECT_BODY='{"queryInput":{"text":{"text":"hello","languageCode":"en"}}}'
  CODE="$(mv_rest create agent-detect-intent POST "${DETECT_URL}" "${DETECT_BODY}")"
  mv_expect_http create "REST detectIntent on agent returns 200" 200 "${CODE}" "cloud/create-agent-detect-intent.json"
  if jq -e '.queryResult' "${MV_RUN_DIR}/cloud/create-agent-detect-intent.json" >/dev/null 2>&1; then
    mv_record create "functional check: detectIntent returned valid queryResult" PASS cloud/create-agent-detect-intent.json \
      "$(jq -r '.queryResult.action // .queryResult.intent.displayName // "intent detected"' "${MV_RUN_DIR}/cloud/create-agent-detect-intent.json")"
  else
    mv_record create "functional check: detectIntent returned valid queryResult" FAIL cloud/create-agent-detect-intent.json "missing queryResult"
  fi

  # Also try gcloud query
  mv_cli create agent-query -- gcloud alpha dialogflow agent query --project="${GCP_PROJECT_ID}" --query-text="hello" --format=json || true
  if grep -q 'queryResult' "${MV_RUN_DIR}/cloud/create-agent-query.txt"; then
    mv_record create "gcloud alpha dialogflow agent query succeeds" PASS cloud/create-agent-query.txt ""
  else
    mv_record create "gcloud alpha dialogflow agent query succeeds" INFO cloud/create-agent-query.txt "gcloud query returned non-standard output"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DialogflowAgent "${AGENT_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DialogflowAgent "${AGENT_K8S}")"

  mv_wait_http update agent "${AGENT_URL}" 200
  UPDATE_JSON="${MV_RUN_DIR}/cloud/update-agent.json"

  # Out-of-band CLI describe check
  mv_cli update gcloud-describe -- gcloud alpha dialogflow agent describe --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${GCP_PROJECT_ID}" "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt"; then
    mv_record update "gcloud alpha dialogflow agent describe succeeds after update" PASS cloud/update-gcloud-describe.txt ""
  else
    mv_record update "gcloud alpha dialogflow agent describe succeeds after update" FAIL cloud/update-gcloud-describe.txt "agent describe failed"
  fi

  # Verify updated and unchanged fields
  UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName matches updated spec" "${UPDATE_JSON}" '.displayName // empty' "${UPD_DISPLAY_NAME}"
  fi

  # defaultLanguageCode is immutable; verify still intact
  UPD_DEFAULT_LANG="$(jq -r '.spec.defaultLanguageCode // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_DEFAULT_LANG}" ]]; then
    mv_expect_jq update "cloud defaultLanguageCode intact after update" "${UPDATE_JSON}" '.defaultLanguageCode // empty' "${UPD_DEFAULT_LANG}"
  fi

  UPD_TIME_ZONE="$(jq -r '.spec.timeZone // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_TIME_ZONE}" ]]; then
    mv_expect_jq update "cloud timeZone matches updated spec" "${UPDATE_JSON}" '.timeZone // empty' "${UPD_TIME_ZONE}"
  fi

  UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_DESC}" ]]; then
    mv_expect_jq update "cloud description matches updated spec" "${UPDATE_JSON}" '.description // empty' "${UPD_DESC}"
  fi

  UPD_SUPP_LANG="$(jq -r '[.spec.supportedLanguageCodes[]?] | sort | join(",")' "${SNAP_UPD}")"
  if [[ -n "${UPD_SUPP_LANG}" ]]; then
    GOT_UPD_SUPP_LANG="$(jq -r '[.supportedLanguageCodes[]?] | sort | join(",")' "${UPDATE_JSON}")"
    mv_expect_eq update "cloud supportedLanguageCodes match updated spec" "${UPD_SUPP_LANG}" "${GOT_UPD_SUPP_LANG}" "cloud/update-agent.json"
  fi

  UPD_LOGGING="$(jq -r 'if .spec.enableLogging != null then (.spec.enableLogging | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_LOGGING}" ]]; then
    GOT_UPD_LOGGING="$(jq -r 'if .enableLogging != null then (.enableLogging | tostring) else "false" end' "${UPDATE_JSON}")"
    mv_expect_eq update "cloud enableLogging matches updated spec" "${UPD_LOGGING}" "${GOT_UPD_LOGGING}" "cloud/update-agent.json"
  fi

  UPD_MATCH_MODE="$(jq -r '.spec.matchMode // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_MATCH_MODE}" ]]; then
    RAW_UPD_MATCH_MODE="$(jq -r '.matchMode // empty' "${UPDATE_JSON}")"
    GOT_UPD_MATCH_MODE="$(norm_match_mode "${RAW_UPD_MATCH_MODE}")"
    mv_expect_eq update "cloud matchMode matches updated spec" "${UPD_MATCH_MODE}" "${GOT_UPD_MATCH_MODE}" "cloud/update-agent.json"
  fi

  UPD_THRESHOLD="$(jq -r 'if .spec.classificationThreshold != null then (((.spec.classificationThreshold * 100 | round) / 100) | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_THRESHOLD}" ]]; then
    GOT_UPD_THRESHOLD="$(jq -r 'if .classificationThreshold != null then (((.classificationThreshold * 100 | round) / 100) | tostring) else "0" end' "${UPDATE_JSON}")"
    mv_expect_eq update "cloud classificationThreshold matches updated spec" "${UPD_THRESHOLD}" "${GOT_UPD_THRESHOLD}" "cloud/update-agent.json"
  fi

  UPD_API_VER="$(jq -r '.spec.apiVersion // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_API_VER}" ]]; then
    RAW_UPD_API_VER="$(jq -r '.apiVersion // empty' "${UPDATE_JSON}")"
    GOT_UPD_API_VER="$(norm_api_version "${RAW_UPD_API_VER}")"
    mv_expect_eq update "cloud apiVersion matches updated spec" "${UPD_API_VER}" "${GOT_UPD_API_VER}" "cloud/update-agent.json"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    SESSION_ID="session-up-${MV_UNIQUE_ID}"
    DETECT_URL="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/agent/sessions/${SESSION_ID}:detectIntent"
    DETECT_BODY='{"queryInput":{"text":{"text":"hello","languageCode":"en"}}}'
    CODE="$(mv_rest update agent-detect-intent POST "${DETECT_URL}" "${DETECT_BODY}")"
    mv_expect_http update "REST detectIntent on updated agent returns 200" 200 "${CODE}" "cloud/update-agent-detect-intent.json"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DialogflowAgent "${AGENT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowAgent "${AGENT_K8S}" 300
mv_wait_http delete agent-gone "${AGENT_URL}" 404

# Out-of-band CLI check after delete
mv_cli delete gcloud-describe-after-delete -- gcloud alpha dialogflow agent describe --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q -i 'NotFound\|not found' "${MV_RUN_DIR}/cloud/delete-gcloud-describe-after-delete.txt"; then
  mv_record delete "gcloud alpha dialogflow agent describe confirms agent is deleted" PASS cloud/delete-gcloud-describe-after-delete.txt ""
else
  mv_record delete "gcloud alpha dialogflow agent describe confirms agent is deleted" FAIL cloud/delete-gcloud-describe-after-delete.txt "agent describe did not return NotFound"
fi

# Functional check after delete: detectIntent must fail with 404
if [[ "${FUNCTIONAL}" == "1" ]]; then
  SESSION_ID="session-del-${MV_UNIQUE_ID}"
  DETECT_URL="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/agent/sessions/${SESSION_ID}:detectIntent"
  DETECT_BODY='{"queryInput":{"text":{"text":"hello","languageCode":"en"}}}'
  CODE="$(mv_rest delete agent-detect-intent-after-delete POST "${DETECT_URL}" "${DETECT_BODY}")"
  mv_expect_http delete "REST detectIntent returns 404 after agent delete" 404 "${CODE}" "cloud/delete-agent-detect-intent-after-delete.json"
fi

# Cloud Audit Logs check:
# Dialogflow ES agents are project singletons without unique resource names (the resourceName
# in audit logs is "projects/<project>/locations/global"). To avoid matching unrelated services
# in the project (e.g. AI Platform PipelineJobs), we filter on protoPayload.serviceName="dialogflow.googleapis.com".
expect_agent_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-120}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"dialogflow.googleapis.com\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on agent" "${want}" "${got}" "${out}"
}

EXPECTED_AUDIT="SetAgent,DeleteAgent"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="SetAgent,SetAgent,DeleteAgent"
fi
expect_agent_audit delete audit-agent "${EXPECTED_AUDIT}" 120

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
