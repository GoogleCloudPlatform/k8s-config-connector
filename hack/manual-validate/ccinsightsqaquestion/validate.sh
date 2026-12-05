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

# Human-style validation of the CCInsightsQaQuestion controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/ccinsightsqaquestion/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the ccinsightsqaquestion-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/contactcenterinsights/v1alpha1/ccinsightsqaquestion/ccinsightsqaquestion-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/qaquestion"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init CCInsightsQaQuestion
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
SCORECARD_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*scorecard-' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SCORECARD_K8S="${SCORECARD_K8S:-scorecard-max-${MV_UNIQUE_ID}}"
REVISION_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*rev-' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
REVISION_K8S="${REVISION_K8S:-rev-max-${MV_UNIQUE_ID}}"

QUESTION_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"

LOCATION="us-central1"
SCORECARD_URL="https://contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/qaScorecards/${SCORECARD_K8S}"
REVISION_URL="https://contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/qaScorecards/${SCORECARD_K8S}/revisions/${REVISION_K8S}"
QUESTION_LIST_URL="https://contactcenterinsights.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/qaScorecards/${SCORECARD_K8S}/revisions/${REVISION_K8S}/qaQuestions"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get ccinsightsqaquestion "${QUESTION_K8S}" >/dev/null 2>&1 && mv_delete cleanup CCInsightsQaQuestion "${QUESTION_K8S}" 300
    mv_kubectl get ccinsightsqascorecardrevision "${REVISION_K8S}" >/dev/null 2>&1 && mv_delete cleanup CCInsightsQAScorecardRevision "${REVISION_K8S}" 300
    mv_kubectl get ccinsightsqascorecard "${SCORECARD_K8S}" >/dev/null 2>&1 && mv_delete cleanup CCInsightsQAScorecard "${SCORECARD_K8S}" 300
  fi

  if [[ -n "${QUESTION_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-qaquestion GET "${QUESTION_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (qaQuestion gone)" PASS cloud/cleanup-leakcheck-qaquestion.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (qaQuestion gone)" FAIL cloud/cleanup-leakcheck-qaquestion.json \
        "could not verify (HTTP ${code}); check manually: curl ${QUESTION_URL}"
    else
      mv_record cleanup "no leaked GCP resources (qaQuestion gone)" FAIL cloud/cleanup-leakcheck-qaquestion.json \
        "HTTP ${code}; clean up manually: curl -X DELETE ${QUESTION_URL}"
    fi
  fi

  if [[ -n "${SCORECARD_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-scorecard GET "${SCORECARD_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (scorecard gone)" PASS cloud/cleanup-leakcheck-scorecard.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (scorecard gone)" FAIL cloud/cleanup-leakcheck-scorecard.json \
        "could not verify (HTTP ${code}); check manually: curl ${SCORECARD_URL}"
    else
      mv_record cleanup "no leaked GCP resources (scorecard gone)" FAIL cloud/cleanup-leakcheck-scorecard.json \
        "HTTP ${code}; clean up manually: curl -X DELETE ${SCORECARD_URL}"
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
mv_enable_apis setup contactcenterinsights.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps CCInsightsQAScorecard "${SCORECARD_K8S}" 300
  mv_wait_ready deps CCInsightsQAScorecardRevision "${REVISION_K8S}" 300
  mv_wait_http deps scorecard "${SCORECARD_URL}" 200
  mv_wait_http deps revision "${REVISION_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CCInsightsQaQuestion "${QUESTION_K8S}" 300
SNAP="$(mv_snapshot create CCInsightsQaQuestion "${QUESTION_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"

if [[ -z "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
else
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
fi

QUESTION_URL="https://contactcenterinsights.googleapis.com/v1/${EXTERNAL_REF}"
QUESTION_ID="${EXTERNAL_REF##*/}"

mv_wait_http create qaquestion "${QUESTION_URL}" 200

# Verify spec fields on created GCP resource
WANT_ABBREVIATION="$(jq -r '.spec.abbreviation // empty' "${SNAP}")"
WANT_QUESTION_BODY="$(jq -r '.spec.questionBody // empty' "${SNAP}")"
WANT_ANSWER_INSTRUCTIONS="$(jq -r '.spec.answerInstructions // empty' "${SNAP}")"
WANT_ORDER="$(jq -r '.spec.order // empty' "${SNAP}")"
WANT_TAGS="$(jq -r '[.spec.tags[]?] | join(",")' "${SNAP}")"
WANT_CHOICES_KEYS="$(jq -r '[.spec.answerChoices[]?.key] | join(",")' "${SNAP}")"

mv_expect_jq create "cloud abbreviation matches spec" "${MV_RUN_DIR}/cloud/create-qaquestion.json" '.abbreviation' "${WANT_ABBREVIATION}"
mv_expect_jq create "cloud questionBody matches spec" "${MV_RUN_DIR}/cloud/create-qaquestion.json" '.questionBody' "${WANT_QUESTION_BODY}"
mv_expect_jq create "cloud answerInstructions matches spec" "${MV_RUN_DIR}/cloud/create-qaquestion.json" '.answerInstructions' "${WANT_ANSWER_INSTRUCTIONS}"
mv_expect_jq create "cloud order matches spec" "${MV_RUN_DIR}/cloud/create-qaquestion.json" '.order' "${WANT_ORDER}"

GOT_TAGS="$(jq -r '[.tags[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-qaquestion.json")"
mv_expect_eq create "cloud tags match spec" "${WANT_TAGS}" "${GOT_TAGS}" "cloud/create-qaquestion.json"

GOT_CHOICES_KEYS="$(jq -r '[.answerChoices[]?.key] | join(",")' "${MV_RUN_DIR}/cloud/create-qaquestion.json")"
mv_expect_eq create "cloud answerChoices keys match spec" "${WANT_CHOICES_KEYS}" "${GOT_CHOICES_KEYS}" "cloud/create-qaquestion.json"

# Functional check: List QA questions under revision and check our question ID is present
code="$(mv_rest create list-qaquestions GET "${QUESTION_LIST_URL}")"
mv_expect_http create "REST list qaQuestions" 200 "${code}" "cloud/create-list-qaquestions.json"
if grep -q "${QUESTION_ID}" "${MV_RUN_DIR}/cloud/create-list-qaquestions.json"; then
  mv_record create "list qaQuestions includes created question" PASS cloud/create-list-qaquestions.json "found ${QUESTION_ID}"
else
  mv_record create "list qaQuestions includes created question" FAIL cloud/create-list-qaquestions.json "did not find ${QUESTION_ID}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update CCInsightsQaQuestion "${QUESTION_K8S}" 300
  SNAP_UPD="$(mv_snapshot update CCInsightsQaQuestion "${QUESTION_K8S}")"

  WANT_UPD_ABBREVIATION="$(jq -r '.spec.abbreviation // empty' "${SNAP_UPD}")"
  WANT_UPD_QUESTION_BODY="$(jq -r '.spec.questionBody // empty' "${SNAP_UPD}")"
  WANT_UPD_ANSWER_INSTRUCTIONS="$(jq -r '.spec.answerInstructions // empty' "${SNAP_UPD}")"
  WANT_UPD_ORDER="$(jq -r '.spec.order // empty' "${SNAP_UPD}")"
  WANT_UPD_TAGS="$(jq -r '[.spec.tags[]?] | join(",")' "${SNAP_UPD}")"

  mv_wait_http update qaquestion "${QUESTION_URL}" 200
  mv_expect_jq update "cloud abbreviation updated" "${MV_RUN_DIR}/cloud/update-qaquestion.json" '.abbreviation' "${WANT_UPD_ABBREVIATION}"
  mv_expect_jq update "cloud questionBody updated" "${MV_RUN_DIR}/cloud/update-qaquestion.json" '.questionBody' "${WANT_UPD_QUESTION_BODY}"
  mv_expect_jq update "cloud answerInstructions updated" "${MV_RUN_DIR}/cloud/update-qaquestion.json" '.answerInstructions' "${WANT_UPD_ANSWER_INSTRUCTIONS}"
  mv_expect_jq update "cloud order updated" "${MV_RUN_DIR}/cloud/update-qaquestion.json" '.order' "${WANT_UPD_ORDER}"

  GOT_UPD_TAGS="$(jq -r '[.tags[]?] | join(",")' "${MV_RUN_DIR}/cloud/update-qaquestion.json")"
  mv_expect_eq update "cloud tags updated" "${WANT_UPD_TAGS}" "${GOT_UPD_TAGS}" "cloud/update-qaquestion.json"
fi

# --- Phase: steady state -----------------------------------------------------
mv_log "steady state check (~20s wait)"
sleep 20
SNAP_STEADY="$(mv_snapshot steady CCInsightsQaQuestion "${QUESTION_K8S}")"
GEN="$(jq -r '.metadata.generation' "${SNAP_STEADY}")"
OBS_GEN="$(jq -r '.status.observedGeneration' "${SNAP_STEADY}")"
COND_READY="$(jq -r '.status.conditions[]? | select(.type=="Ready") | .status' "${SNAP_STEADY}")"
if [[ "${GEN}" == "${OBS_GEN}" && "${COND_READY}" == "True" ]]; then
  mv_record steady "steady state generation and ready condition intact" PASS "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "gen=${GEN}, ready=${COND_READY}"
else
  mv_record steady "steady state generation and ready condition intact" FAIL "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "gen=${GEN}, obsGen=${OBS_GEN}, ready=${COND_READY}"
fi

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CCInsightsQaQuestion "${QUESTION_K8S}" 300
mv_wait_http delete qaquestion "${QUESTION_URL}" 404

# Functional check: List QA questions under revision and check our question ID is no longer present
code_del="$(mv_rest delete list-qaquestions GET "${QUESTION_LIST_URL}")"
mv_expect_http delete "REST list qaQuestions after delete" 200 "${code_del}" "cloud/delete-list-qaquestions.json"
if grep -q "${QUESTION_ID}" "${MV_RUN_DIR}/cloud/delete-list-qaquestions.json"; then
  mv_record delete "list qaQuestions omits deleted question" FAIL cloud/delete-list-qaquestions.json "found ${QUESTION_ID} after deletion"
else
  mv_record delete "list qaQuestions omits deleted question" PASS cloud/delete-list-qaquestions.json "confirmed ${QUESTION_ID} absent"
fi

mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-qaquestion-gone.json" \
  "Contact Center Insights API does not emit Cloud Audit Logs for QaQuestions; verified deletion via REST GET 404 and list-qaquestions"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown CCInsightsQAScorecardRevision "${REVISION_K8S}" 300
  mv_wait_http teardown revision "${REVISION_URL}" 404
  mv_delete teardown CCInsightsQAScorecard "${SCORECARD_K8S}" 300
  mv_wait_http teardown scorecard "${SCORECARD_URL}" 404
fi
