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

# Human-style validation of the AIPlatformOnlineEvaluator controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformonlineevaluator/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformonlineevaluator-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformonlineevaluator/aiplatformonlineevaluator-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformOnlineEvaluator
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

OE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
OE_DISPLAY_NAME="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('displayName') or '')")"

RE_K8S=""
RE_DISPLAY_NAME=""
if [[ -n "${DEPS}" ]]; then
  RE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc['metadata']['name'])")"
  RE_DISPLAY_NAME="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc.get('spec', {}).get('displayName') or '')")"
fi

AI_BASE_V1="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
AI_BASE_V1BETA1="https://${LOCATION}-aiplatform.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
RE_LIST_URL="${AI_BASE_V1}/reasoningEngines"
EVALUATORS_URL="${AI_BASE_V1BETA1}/onlineEvaluators"

RE_ID=""
RE_URL=""
OE_ID=""
OE_URL=""

# fetch_evaluators_list PHASE LABEL
# Fetches the list of online evaluators directly into cloud/<phase>-<label>.json.
# Uses a concise mv_trace to avoid SIGPIPE in lib.sh from large multi-megabyte JSON responses.
fetch_evaluators_list() {
  local phase="$1" label="$2" token code out
  out="cloud/${phase}-${label}.json"
  token="$(${MV_REST_TOKEN_CMD})"
  code="$(curl -sS -o "${MV_RUN_DIR}/${out}" -w '%{http_code}' \
    -H "Authorization: Bearer ${token}" -H "x-goog-user-project: ${GCP_PROJECT_ID}" "${EVALUATORS_URL}")"
  printf 'GET %s -> HTTP %s\n' "${EVALUATORS_URL}" "${code}" >>"${MV_RUN_DIR}/cloud/requests.txt"
  mv_trace "curl -sS -X GET -H 'Authorization: Bearer ***' ${EVALUATORS_URL}" "HTTP ${code}"
  echo "${code}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformonlineevaluator "${OE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformOnlineEvaluator "${OE_K8S}" 300
    if [[ -n "${RE_K8S}" ]]; then
      mv_kubectl get aiplatformreasoningengine "${RE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformReasoningEngine "${RE_K8S}" 300
    fi
  fi

  # Leak check OnlineEvaluator via REST
  if [[ -n "${OE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-onlineevaluator GET "${OE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (onlineevaluator gone)" PASS cloud/cleanup-leakcheck-onlineevaluator.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (onlineevaluator gone)" FAIL cloud/cleanup-leakcheck-onlineevaluator.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${OE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (onlineevaluator gone)" FAIL cloud/cleanup-leakcheck-onlineevaluator.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${OE_URL}"
    fi
  elif [[ -n "${OE_DISPLAY_NAME:-}" ]]; then
    fetch_evaluators_list cleanup leakcheck-evaluators >/dev/null || true
    local remaining
    remaining="$(jq -r --arg dn "${OE_DISPLAY_NAME}" '[.onlineEvaluators[]? | select(.displayName == $dn)] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-evaluators.json" 2>/dev/null || echo 0)"
    if [[ "${remaining}" -eq 0 ]]; then
      mv_record cleanup "no leaked GCP resources (onlineevaluator not found by displayName)" PASS cloud/cleanup-leakcheck-evaluators.json "not present in list"
    else
      mv_record cleanup "no leaked GCP resources (onlineevaluator not found by displayName)" FAIL cloud/cleanup-leakcheck-evaluators.json "found ${remaining} evaluator(s) with displayName ${OE_DISPLAY_NAME}"
    fi
  fi

  # Leak check ReasoningEngine via REST
  if [[ -n "${RE_URL:-}" ]]; then
    local re_code
    re_code="$(mv_rest cleanup leakcheck-reasoningengine GET "${RE_URL}")"
    if [[ "${re_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (reasoningengine gone)" PASS cloud/cleanup-leakcheck-reasoningengine.json "HTTP 404"
    elif [[ "${re_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (reasoningengine gone)" FAIL cloud/cleanup-leakcheck-reasoningengine.json \
        "could not verify (HTTP ${re_code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${RE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (reasoningengine gone)" FAIL cloud/cleanup-leakcheck-reasoningengine.json \
        "HTTP ${re_code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${RE_URL}"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps AIPlatformReasoningEngine "${RE_K8S}" 300
  RE_SNAP="$(mv_snapshot deps AIPlatformReasoningEngine "${RE_K8S}")"
  RE_STATUS_REF="$(jq -r '.status.externalRef // empty' "${RE_SNAP}")"
  mv_record deps "status.externalRef" INFO "${RE_SNAP#"${MV_RUN_DIR}"/}" "${RE_STATUS_REF:-<none>}"

  RE_ID="${RE_STATUS_REF##*/}"
  RE_URL="${AI_BASE_V1}/reasoningEngines/${RE_ID}"

  mv_wait_http deps reasoningengine "${RE_URL}" 200
  mv_expect_jq deps "cloud reasoningEngine displayName matches spec" "${MV_RUN_DIR}/cloud/deps-reasoningengine.json" \
    '.displayName' "${RE_DISPLAY_NAME}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformOnlineEvaluator "${OE_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformOnlineEvaluator "${OE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

OE_ID="${STATUS_REF##*/}"
OE_URL="${AI_BASE_V1BETA1}/onlineEvaluators/${OE_ID}"

# Verify GET on resource URL directly
mv_wait_http create onlineevaluator "${OE_URL}" 200
OE_RESP="${MV_RUN_DIR}/cloud/create-onlineevaluator.json"

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI OnlineEvaluators
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI OnlineEvaluators; validated via raw REST API"

# Functional check: ListOnlineEvaluators contains created evaluator and matches agent
if [[ "${FUNCTIONAL}" == "1" ]]; then
  fetch_evaluators_list create list-evaluators >/dev/null
  if jq -e --arg id "${OE_ID}" '[.onlineEvaluators[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-evaluators.json" >/dev/null; then
    mv_record create "functional check: ListOnlineEvaluators contains created evaluator" PASS cloud/create-list-evaluators.json "found evaluator ${OE_ID} in list"
  else
    mv_record create "functional check: ListOnlineEvaluators contains created evaluator" FAIL cloud/create-list-evaluators.json "evaluator ${OE_ID} not found in list"
  fi
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${OE_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

# agentResource check
if [[ -n "${RE_ID}" ]]; then
  CLOUD_AGENT="$(jq -r '.agentResource // empty' "${OE_RESP}")"
  if [[ "${CLOUD_AGENT}" == *"/reasoningEngines/${RE_ID}" ]]; then
    mv_record create "cloud agentResource references dependency reasoning engine" PASS "cloud/create-onlineevaluator.json" "${CLOUD_AGENT}"
  else
    mv_record create "cloud agentResource references dependency reasoning engine" FAIL "cloud/create-onlineevaluator.json" "want endswith /reasoningEngines/${RE_ID}, got ${CLOUD_AGENT}"
  fi
fi

# config fields
WANT_MAX_SAMPLES="$(jq -r '(.spec.config.maxEvaluatedSamplesPerRun // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MAX_SAMPLES}" ]]; then
  mv_expect_jq create "cloud config.maxEvaluatedSamplesPerRun matches spec" "${OE_RESP}" \
    '(.config.maxEvaluatedSamplesPerRun // empty) | tostring' "${WANT_MAX_SAMPLES}"
fi

WANT_PERCENTAGE="$(jq -r '(.spec.config.randomSampling.percentage // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_PERCENTAGE}" ]]; then
  mv_expect_jq create "cloud config.randomSampling.percentage matches spec" "${OE_RESP}" \
    '(.config.randomSampling.percentage // empty) | tostring' "${WANT_PERCENTAGE}"
fi

# cloudObservability fields
WANT_DURATION_OP="$(jq -r '.spec.cloudObservability.traceScope.filter[0].duration.comparisonOperator // empty' "${SNAP}")"
if [[ -n "${WANT_DURATION_OP}" ]]; then
  mv_expect_jq create "cloud cloudObservability duration comparisonOperator matches spec" "${OE_RESP}" \
    '.cloudObservability.traceScope.filter[0].duration.comparisonOperator // empty' "${WANT_DURATION_OP}"
fi

WANT_DURATION_VAL="$(jq -r '(.spec.cloudObservability.traceScope.filter[0].duration.value // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_DURATION_VAL}" ]]; then
  mv_expect_jq create "cloud cloudObservability duration value matches spec" "${OE_RESP}" \
    '(.cloudObservability.traceScope.filter[0].duration.value // empty) | tostring' "${WANT_DURATION_VAL}"
fi

# metricSources
WANT_METRICS="$(jq -r '[.spec.metricSources[].metric.predefinedMetricSpec.metricSpecName // empty] | sort | join(",")' "${SNAP}")"
GOT_METRICS="$(jq -r '[.metricSources[].metric.predefinedMetricSpec.metricSpecName // empty] | sort | join(",")' "${OE_RESP}")"
mv_expect_eq create "cloud metricSources match spec" "${WANT_METRICS}" "${GOT_METRICS}" "cloud/create-onlineevaluator.json"

# State info
mv_record create "cloud evaluator state" INFO "cloud/create-onlineevaluator.json" "$(jq -r '.state // empty' "${OE_RESP}")"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AIPlatformOnlineEvaluator "${OE_K8S}" 300
  UPD_SNAP="$(mv_snapshot update AIPlatformOnlineEvaluator "${OE_K8S}")"

  mv_wait_http update onlineevaluator "${OE_URL}" 200
  UPD_OE_RESP="${MV_RUN_DIR}/cloud/update-onlineevaluator.json"

  # Updated fields
  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${UPD_SNAP}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to spec" "${UPD_OE_RESP}" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi

  WANT_UPD_MAX_SAMPLES="$(jq -r '(.spec.config.maxEvaluatedSamplesPerRun // empty) | tostring' "${UPD_SNAP}")"
  if [[ -n "${WANT_UPD_MAX_SAMPLES}" ]]; then
    mv_expect_jq update "cloud config.maxEvaluatedSamplesPerRun updated to spec" "${UPD_OE_RESP}" \
      '(.config.maxEvaluatedSamplesPerRun // empty) | tostring' "${WANT_UPD_MAX_SAMPLES}"
  fi

  WANT_UPD_PERCENTAGE="$(jq -r '(.spec.config.randomSampling.percentage // empty) | tostring' "${UPD_SNAP}")"
  if [[ -n "${WANT_UPD_PERCENTAGE}" ]]; then
    mv_expect_jq update "cloud config.randomSampling.percentage updated to spec" "${UPD_OE_RESP}" \
      '(.config.randomSampling.percentage // empty) | tostring' "${WANT_UPD_PERCENTAGE}"
  fi

  # Unchanged fields intact
  if [[ -n "${WANT_DURATION_OP}" ]]; then
    mv_expect_jq update "cloud cloudObservability duration comparisonOperator unchanged" "${UPD_OE_RESP}" \
      '.cloudObservability.traceScope.filter[0].duration.comparisonOperator // empty' "${WANT_DURATION_OP}"
  fi
  if [[ -n "${WANT_DURATION_VAL}" ]]; then
    mv_expect_jq update "cloud cloudObservability duration value unchanged" "${UPD_OE_RESP}" \
      '(.cloudObservability.traceScope.filter[0].duration.value // empty) | tostring' "${WANT_DURATION_VAL}"
  fi

  # Functional check on update
  if [[ "${FUNCTIONAL}" == "1" && -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    fetch_evaluators_list update list-evaluators >/dev/null
    if jq -e --arg id "${OE_ID}" --arg dn "${WANT_UPD_DISPLAY_NAME}" \
      '[.onlineEvaluators[]? | select((.name | endswith("/" + $id)) and .displayName == $dn)] | length > 0' \
      "${MV_RUN_DIR}/cloud/update-list-evaluators.json" >/dev/null; then
      mv_record update "functional check: ListOnlineEvaluators reflects updated displayName" PASS cloud/update-list-evaluators.json "evaluator ${OE_ID} found with updated displayName"
    else
      mv_record update "functional check: ListOnlineEvaluators reflects updated displayName" FAIL cloud/update-list-evaluators.json "evaluator ${OE_ID} not found with updated displayName"
    fi
  fi
else
  mv_record update "update phase skipped" INFO "" "no update.yaml found in fixture"
fi

# --- Phase: steady -----------------------------------------------------------
mv_log "steady: waiting 20s to check for flapping or unintended reconciliation"
sleep 20
mv_wait_ready steady AIPlatformOnlineEvaluator "${OE_K8S}" 30

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformOnlineEvaluator "${OE_K8S}" 300
mv_wait_http delete onlineevaluator "${OE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  fetch_evaluators_list delete list-evaluators >/dev/null
  if jq -e --arg id "${OE_ID}" '[.onlineEvaluators[]? | select(.name | endswith("/" + $id))] | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-list-evaluators.json" >/dev/null; then
    mv_record delete "functional check: ListOnlineEvaluators confirms evaluator deleted" PASS cloud/delete-list-evaluators.json "evaluator ${OE_ID} absent from list"
  else
    mv_record delete "functional check: ListOnlineEvaluators confirms evaluator deleted" FAIL cloud/delete-list-evaluators.json "evaluator ${OE_ID} still in list"
  fi
fi

# Cloud Audit Logs note:
# Vertex AI OnlineEvaluatorService (v1beta1) does not emit Admin Activity audit logs;
# deletion is verified out of band via direct REST GET 404 and ListOnlineEvaluators.
mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-onlineevaluator.json" \
  "Vertex AI OnlineEvaluatorService (v1beta1) does not emit Cloud Audit Logs; verified deletion out of band via REST GET 404 and ListOnlineEvaluators"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${RE_K8S}" ]]; then
  mv_delete teardown AIPlatformReasoningEngine "${RE_K8S}" 300
  mv_wait_http teardown reasoningengine "${RE_URL}" 404
fi

if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "panic detected in manager.log"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "no panics detected"
fi
