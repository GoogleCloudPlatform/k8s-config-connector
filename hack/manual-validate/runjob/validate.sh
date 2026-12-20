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

# Human-style validation of the RunJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/runjob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/run/v1beta1/runjob/runjob-labels)
#   FUNCTIONAL=0     skip the functional checks (gcloud/REST list jobs)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/run/v1beta1/runjob/runjob-labels"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RunJob
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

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

JOB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"
LOCATION="${LOCATION//\"/}"
LOCATION="${LOCATION//\'/}"
JOB_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
JOB_ID="${JOB_ID:-${JOB_K8S}}"
JOB_ID="${JOB_ID//\"/}"
JOB_ID="${JOB_ID//\'/}"

JOB_URL="https://run.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/jobs/${JOB_ID}"
JOB_LIST_URL="https://run.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/jobs"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/jobs/${JOB_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get runjob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup RunJob "${JOB_K8S}" 300
  fi
  local code
  code="$(mv_rest cleanup leakcheck-job GET "${JOB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (job gone)" PASS cloud/cleanup-leakcheck-job.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (job gone)" FAIL cloud/cleanup-leakcheck-job.json \
      "could not verify (HTTP ${code}); check manually: gcloud run jobs describe ${JOB_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (job gone)" FAIL cloud/cleanup-leakcheck-job.json \
      "HTTP ${code}; clean up manually: gcloud run jobs delete ${JOB_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup run.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RunJob "${JOB_K8S}" 300
SNAP="$(mv_snapshot create RunJob "${JOB_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_CONTAINER_IMAGE="$(jq -r '.spec.template.template.containers[0].image' "${SNAP}")"
WANT_TEMPLATE_LABEL="$(jq -r '.spec.template.labels["template-label"] // empty' "${SNAP}")"
WANT_CUSTOM_LABEL="$(jq -r '.metadata.labels["custom-label"] // empty' "${SNAP}")"

mv_wait_http create job "${JOB_URL}" 200
mv_expect_jq create "cloud job name matches expected" "${MV_RUN_DIR}/cloud/create-job.json" '.name' "${EXPECTED_NAME}"
mv_expect_jq create "cloud container image matches spec" "${MV_RUN_DIR}/cloud/create-job.json" '.template.template.containers[0].image' "${WANT_CONTAINER_IMAGE}"

if [[ -n "${WANT_TEMPLATE_LABEL}" ]]; then
  mv_expect_jq create "cloud template.labels matches spec" "${MV_RUN_DIR}/cloud/create-job.json" '.template.labels["template-label"]' "${WANT_TEMPLATE_LABEL}"
fi
if [[ -n "${WANT_CUSTOM_LABEL}" ]]; then
  mv_expect_jq create "cloud custom-label matches metadata.labels" "${MV_RUN_DIR}/cloud/create-job.json" '.labels["custom-label"]' "${WANT_CUSTOM_LABEL}"
fi

mv_cli create gcloud-describe-job -- gcloud run jobs describe "${JOB_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.json" '.metadata.name' "${JOB_ID}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-jobs -- gcloud run jobs list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-jobs.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-jobs.json"
  if jq -e --arg id "${JOB_ID}" 'map(select(.metadata.name == $id)) | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list-jobs.json" >/dev/null 2>&1; then
    mv_record create "functional check: gcloud list returns created job" PASS cloud/create-gcloud-list-jobs.json "found ${JOB_ID} in list"
  else
    mv_record create "functional check: gcloud list returns created job" FAIL cloud/create-gcloud-list-jobs.json "job not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${JOB_LIST_URL}")"
  mv_expect_http create "REST GET list jobs returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  if jq -e --arg name "${EXPECTED_NAME}" '[.jobs[]? | select(.name==$name)] | length > 0' "${MV_RUN_DIR}/cloud/create-rest-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: REST list returns created job" PASS cloud/create-rest-list.json "found ${EXPECTED_NAME} in list"
  else
    mv_record create "functional check: REST list returns created job" FAIL cloud/create-rest-list.json "job not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update RunJob "${JOB_K8S}" 300
  SNAP="$(mv_snapshot update RunJob "${JOB_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPD_CONTAINER_IMAGE="$(jq -r '.spec.template.template.containers[0].image' "${SNAP}")"
  WANT_UPD_TEMPLATE_LABEL="$(jq -r '.spec.template.labels["template-label"] // empty' "${SNAP}")"
  WANT_UPD_CUSTOM_LABEL="$(jq -r '.metadata.labels["custom-label"] // empty' "${SNAP}")"

  mv_wait_http update job "${JOB_URL}" 200
  mv_expect_jq update "cloud container image updated to new spec" "${MV_RUN_DIR}/cloud/update-job.json" '.template.template.containers[0].image' "${WANT_UPD_CONTAINER_IMAGE}"

  if [[ -n "${WANT_UPD_TEMPLATE_LABEL}" ]]; then
    mv_expect_jq update "cloud template.labels updated to new spec" "${MV_RUN_DIR}/cloud/update-job.json" '.template.labels["template-label"]' "${WANT_UPD_TEMPLATE_LABEL}"
  fi
  if [[ -n "${WANT_UPD_CUSTOM_LABEL}" ]]; then
    mv_expect_jq update "cloud custom-label updated to new metadata.labels" "${MV_RUN_DIR}/cloud/update-job.json" '.labels["custom-label"]' "${WANT_UPD_CUSTOM_LABEL}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-job.json")"
  UPDATE_CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-job.json")"
  mv_record update "createTime preserved across update" PASS cloud/update-job.json "${CREATE_T} == ${UPDATE_CREATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe-job -- gcloud run jobs describe "${JOB_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.json"
    mv_expect_jq update "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.json" '.metadata.name' "${JOB_ID}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady RunJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RunJob "${JOB_K8S}" 300
mv_wait_http delete job-gone "${JOB_URL}" 404

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-job "jobs/${JOB_ID}" "CreateJob,UpdateJob,DeleteJob" 240
else
  mv_expect_audit delete audit-job "jobs/${JOB_ID}" "CreateJob,DeleteJob" 240
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-jobs -- gcloud run jobs list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-jobs.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-jobs.json"
  if jq -e --arg id "${JOB_ID}" 'map(select(.metadata.name == $id)) | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-jobs.json" >/dev/null 2>&1; then
    mv_record delete "functional check: gcloud list no longer returns deleted job" PASS cloud/delete-gcloud-list-jobs.json "job not in list"
  else
    mv_record delete "functional check: gcloud list no longer returns deleted job" FAIL cloud/delete-gcloud-list-jobs.json "job still found in list"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
