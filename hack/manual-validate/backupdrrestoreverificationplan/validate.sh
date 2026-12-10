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

# Human-style validation of the BackupDRRestoreVerificationPlan controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/backupdrrestoreverificationplan/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the backupdrrestoreverificationplan-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing restore verification plans via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/backupdr/v1alpha1/backupdrrestoreverificationplan/backupdrrestoreverificationplan-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BackupDRRestoreVerificationPlan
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

# Resource identifiers derived from fixture so out-of-band checks never ask KCC
PLAN_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
PLAN_ID="${RESOURCE_ID:-${PLAN_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://backupdr.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
PLAN_URL="${API_BASE}/${PARENT}/restoreVerificationPlans/${PLAN_ID}"
LIST_URL="${API_BASE}/${PARENT}/restoreVerificationPlans"
EXPECTED_PLAN_NAME="${PARENT}/restoreVerificationPlans/${PLAN_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get backupdrrestoreverificationplan "${PLAN_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-plan GET "${PLAN_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (restore verification plan gone)" PASS cloud/cleanup-leakcheck-plan.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (restore verification plan gone)" FAIL cloud/cleanup-leakcheck-plan.json \
      "could not verify (HTTP ${code}); check manually: gcloud backup-dr restore-verification-plans describe ${PLAN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (restore verification plan gone)" FAIL cloud/cleanup-leakcheck-plan.json \
      "HTTP ${code}; clean up manually: gcloud backup-dr restore-verification-plans delete ${PLAN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup backupdr.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
SNAP="$(mv_snapshot create BackupDRRestoreVerificationPlan "${PLAN_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_PROJECT="$(jq -r '.spec.projectRef.external // empty' "${SNAP}")"
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_SCHEDULE="$(jq -r '.spec.schedule // empty' "${SNAP}")"
WANT_TIMEZONE="$(jq -r '.spec.timeZone // empty' "${SNAP}")"
WANT_SUCCESS_DELAY="$(jq -r '.spec.successCleanupRule.cleanupDelay // empty' "${SNAP}")"
WANT_SUCCESS_SKIP="$(jq -r 'if .spec.successCleanupRule.skipCleanup != null then (.spec.successCleanupRule.skipCleanup|tostring) else empty end' "${SNAP}")"
WANT_FAILURE_DELAY="$(jq -r '.spec.failureCleanupRule.cleanupDelay // empty' "${SNAP}")"
WANT_FAILURE_SKIP="$(jq -r 'if .spec.failureCleanupRule.skipCleanup != null then (.spec.failureCleanupRule.skipCleanup|tostring) else empty end' "${SNAP}")"
WANT_TEST_LABEL="$(jq -r '.metadata.labels["test-label"] // empty' "${SNAP}")"

mv_wait_http create plan "${PLAN_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches expected full resource name" "${MV_RUN_DIR}/cloud/create-plan.json" '.name' "${EXPECTED_PLAN_NAME}"

if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '(.name | split("/")[3])' "${WANT_LOCATION}"
fi
if [[ -n "${WANT_PROJECT}" ]]; then
  mv_expect_jq create "cloud project matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '(.name | split("/")[1])' "${WANT_PROJECT}"
fi
if [[ -n "${WANT_RESOURCE_ID}" ]]; then
  mv_expect_jq create "cloud resource ID matches spec.resourceID" "${MV_RUN_DIR}/cloud/create-plan.json" '(.name | split("/")[5])' "${WANT_RESOURCE_ID}"
else
  WANT_NAME="$(jq -r '.metadata.name' "${SNAP}")"
  mv_expect_jq create "cloud resource ID matches metadata.name default" "${MV_RUN_DIR}/cloud/create-plan.json" '(.name | split("/")[5])' "${WANT_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_SCHEDULE}" ]]; then
  mv_expect_jq create "cloud schedule matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '.schedule' "${WANT_SCHEDULE}"
fi
if [[ -n "${WANT_TIMEZONE}" ]]; then
  mv_expect_jq create "cloud timeZone matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '.timeZone' "${WANT_TIMEZONE}"
fi
if [[ -n "${WANT_SUCCESS_DELAY}" ]]; then
  mv_expect_jq create "cloud successCleanupRule.cleanupDelay matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '.successCleanupRule.cleanupDelay' "${WANT_SUCCESS_DELAY}"
fi
if [[ -n "${WANT_SUCCESS_SKIP}" ]]; then
  mv_expect_jq create "cloud successCleanupRule.skipCleanup matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '(.successCleanupRule.skipCleanup // false | tostring)' "${WANT_SUCCESS_SKIP}"
fi
if [[ -n "${WANT_FAILURE_DELAY}" ]]; then
  mv_expect_jq create "cloud failureCleanupRule.cleanupDelay matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '.failureCleanupRule.cleanupDelay' "${WANT_FAILURE_DELAY}"
fi
if [[ -n "${WANT_FAILURE_SKIP}" ]]; then
  mv_expect_jq create "cloud failureCleanupRule.skipCleanup matches spec" "${MV_RUN_DIR}/cloud/create-plan.json" '(.failureCleanupRule.skipCleanup // false | tostring)' "${WANT_FAILURE_SKIP}"
fi
if [[ -n "${WANT_TEST_LABEL}" ]]; then
  mv_expect_jq create "cloud test-label label matches metadata.labels" "${MV_RUN_DIR}/cloud/create-plan.json" '.labels["test-label"]' "${WANT_TEST_LABEL}"
fi

STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-plan.json")"
mv_record create "cloud state" INFO cloud/create-plan.json "${STATE}"

# Out of band gcloud describe
mv_cli create gcloud-describe -- gcloud backup-dr restore-verification-plans describe "${PLAN_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_PLAN_NAME}"
if [[ -n "${WANT_SCHEDULE}" ]]; then
  mv_expect_jq create "gcloud describe schedule matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.schedule' "${WANT_SCHEDULE}"
fi

# Functional check: ListRestoreVerificationPlans via REST and gcloud
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud backup-dr restore-verification-plans list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_PLAN_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created restore verification plan" PASS cloud/create-gcloud-list.json "found ${PLAN_ID} in list"
  else
    mv_record create "gcloud list includes created restore verification plan" FAIL cloud/create-gcloud-list.json "restore verification plan ${PLAN_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${LIST_URL}")"
  mv_expect_http create "REST GET list restoreVerificationPlans returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_PLAN_NAME}" '[.restoreVerificationPlans[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list restoreVerificationPlans contains created plan" "${EXPECTED_PLAN_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
  SNAP="$(mv_snapshot update BackupDRRestoreVerificationPlan "${PLAN_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "BackupDRRestoreVerificationPlan is immutable in GCP; update manifest verifies steady state reconciliation"
  mv_wait_http update plan "${PLAN_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "BackupDRRestoreVerificationPlan is immutable in GCP (there is no UpdateRestoreVerificationPlan RPC); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BackupDRRestoreVerificationPlan "${PLAN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
mv_wait_http delete plan-gone "${PLAN_URL}" 404
mv_expect_audit delete audit-plan "restoreVerificationPlans/${PLAN_ID}" "CreateRestoreVerificationPlan,DeleteRestoreVerificationPlan"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud backup-dr restore-verification-plans list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_PLAN_NAME}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "restore verification plan removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "restore verification plan removed from gcloud list" FAIL cloud/delete-gcloud-list.json "plan still listed in gcloud output"
  fi

  LIST_CODE="$(mv_rest delete rest-list-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list restoreVerificationPlans returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-rest-list-after-delete.json"
  FOUND_DELETED="$(jq -r --arg name "${EXPECTED_PLAN_NAME}" '[.restoreVerificationPlans[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list-after-delete.json")"
  mv_expect_eq delete "REST list restoreVerificationPlans no longer contains deleted plan" "" "${FOUND_DELETED}" cloud/delete-rest-list-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
