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

# Human-style validation of the AIPlatformModelDeploymentMonitoringJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformmodeldeploymentmonitoringjob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the aiplatformmodeldeploymentmonitoringjob-maximal test fixture)
#   FUNCTIONAL=1     run functional checks (list/describe monitoring jobs via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformmodeldeploymentmonitoringjob/aiplatformmodeldeploymentmonitoringjob-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformModelDeploymentMonitoringJob
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

JOB_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
WANT_DISPLAY_NAME="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('displayName', ''))")"

AI_ENDPOINT="https://${LOCATION}-aiplatform.googleapis.com/v1"
LIST_URL="${AI_ENDPOINT}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/modelDeploymentMonitoringJobs"
JOB_ID=""
JOB_URL=""
JOB_NAME=""

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^Using endpoint/d' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformmodeldeploymentmonitoringjob "${JOB_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}" 300
  fi

  # Leak check in GCP
  if [[ -n "${JOB_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-job GET "${JOB_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (job gone)" PASS cloud/cleanup-leakcheck-job.json "HTTP 404"
    else
      mv_log "cleaning up leftover job ${JOB_ID} via gcloud..."
      gcloud ai model-monitoring-jobs pause "${JOB_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true
      gcloud ai model-monitoring-jobs delete "${JOB_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true
      code="$(mv_rest cleanup leakcheck-job-after-delete GET "${JOB_URL}")"
      if [[ "${code}" == "404" ]]; then
        mv_record cleanup "no leaked GCP resources (job deleted by cleanup)" PASS cloud/cleanup-leakcheck-job-after-delete.json "HTTP 404"
      else
        mv_record cleanup "no leaked GCP resources (job gone)" FAIL cloud/cleanup-leakcheck-job.json \
          "HTTP ${code}; clean up manually: gcloud ai model-monitoring-jobs delete ${JOB_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
      fi
    fi
  else
    local list_code
    list_code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
    if [[ "${list_code}" == "200" ]]; then
      local leaked
      leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.modelDeploymentMonitoringJobs[]? | select(.displayName | contains($uid)) | .name] | join(",")' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json")"
      if [[ -z "${leaked}" ]]; then
        mv_record cleanup "no leaked GCP resources (list empty)" PASS cloud/cleanup-leakcheck-list.json "no jobs matching unique ID"
      else
        mv_record cleanup "no leaked GCP resources (list empty)" FAIL cloud/cleanup-leakcheck-list.json \
          "leaked jobs found: ${leaked}; clean up manually"
      fi
    fi
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: leaving envtest running; KUBECONFIG=${KUBECONFIG}"
  else
    mv_down
  fi
  exit "${rc}"
}
trap cleanup EXIT

# Enable required APIs before starting envtest and manager
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# Polling for job to appear in GCP list out of band
wait_for_job() {
  local phase="$1" label="$2" timeout="${3:-120}" start code
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${LIST_URL}")"
    if [[ "${code}" == "200" ]]; then
      local found
      found="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.modelDeploymentMonitoringJobs[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/${phase}-${label}.json")"
      [[ -n "${found}" ]] && break
    fi
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
}

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}" 600
SNAP="$(mv_snapshot create AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Find job via out-of-band list
wait_for_job create list-jobs 120
JOB_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.modelDeploymentMonitoringJobs[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-jobs.json")"
if [[ -z "${JOB_NAME}" ]]; then
  mv_record create "found created job via out-of-band list" FAIL cloud/create-list-jobs.json "job with displayName ${WANT_DISPLAY_NAME} not found"
  exit 1
fi
mv_record create "found created job via out-of-band list" PASS cloud/create-list-jobs.json "${JOB_NAME}"
JOB_ID="${JOB_NAME##*/}"
JOB_URL="${AI_ENDPOINT}/${JOB_NAME}"

# Direct REST GET on the monitoring job
mv_wait_http create job "${JOB_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-job.json"

# Compare EVERY set spec field against cloud response
# 1. displayName
WANT_SPEC_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_SPEC_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CLOUD_JSON}" '.displayName' "${WANT_SPEC_DISPLAY_NAME}"
fi

# 2. endpointRef
WANT_ENDPOINT="$(jq -r '.spec.endpointRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_ENDPOINT}" ]]; then
  CLOUD_ENDPOINT="$(jq -r '.endpoint // empty' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud endpoint matches spec endpointRef" "${WANT_ENDPOINT##*/}" "${CLOUD_ENDPOINT##*/}" cloud/create-job.json
fi

# 3. labels
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
if [[ "${WANT_LABELS}" != "{}" && "${WANT_LABELS}" != "null" ]]; then
  mv_expect_jq create "cloud labels match spec" "${CLOUD_JSON}" \
    'if (.labels // {}) == '"${WANT_LABELS}"' then "true" else "false" end' "true"
fi

# 4. enableMonitoringPipelineLogs
WANT_EMPL="$(jq -r '.spec.enableMonitoringPipelineLogs // empty' "${SNAP}")"
if [[ -n "${WANT_EMPL}" ]]; then
  mv_expect_jq create "cloud enableMonitoringPipelineLogs matches spec" "${CLOUD_JSON}" \
    '(.enableMonitoringPipelineLogs // false) | tostring' "${WANT_EMPL}"
fi

# 5. loggingSamplingStrategy
WANT_SAMPLE_RATE="$(jq -r '.spec.loggingSamplingStrategy.randomSampleConfig.sampleRate // empty' "${SNAP}")"
if [[ -n "${WANT_SAMPLE_RATE}" ]]; then
  mv_expect_jq create "cloud loggingSamplingStrategy sampleRate matches spec" "${CLOUD_JSON}" \
    '(.loggingSamplingStrategy.randomSampleConfig.sampleRate // "") | tostring' "${WANT_SAMPLE_RATE}"
fi

# 6. modelDeploymentMonitoringScheduleConfig
WANT_INTERVAL="$(jq -r '.spec.modelDeploymentMonitoringScheduleConfig.monitorInterval // empty' "${SNAP}")"
if [[ -n "${WANT_INTERVAL}" ]]; then
  mv_expect_jq create "cloud scheduleConfig monitorInterval matches spec" "${CLOUD_JSON}" \
    '.modelDeploymentMonitoringScheduleConfig.monitorInterval' "${WANT_INTERVAL}"
fi
WANT_WINDOW="$(jq -r '.spec.modelDeploymentMonitoringScheduleConfig.monitorWindow // empty' "${SNAP}")"
if [[ -n "${WANT_WINDOW}" ]]; then
  mv_expect_jq create "cloud scheduleConfig monitorWindow matches spec" "${CLOUD_JSON}" \
    '.modelDeploymentMonitoringScheduleConfig.monitorWindow' "${WANT_WINDOW}"
fi

# 7. modelMonitoringAlertConfig
WANT_ALERT_EMAILS="$(jq -r '(.spec.modelMonitoringAlertConfig.emailAlertConfig.userEmails // []) | join(",")' "${SNAP}")"
if [[ -n "${WANT_ALERT_EMAILS}" ]]; then
  mv_expect_jq create "cloud alertConfig userEmails match spec" "${CLOUD_JSON}" \
    '(.modelMonitoringAlertConfig.emailAlertConfig.userEmails // []) | join(",")' "${WANT_ALERT_EMAILS}"
fi
WANT_ALERT_LOGGING="$(jq -r '.spec.modelMonitoringAlertConfig.enableLogging // empty' "${SNAP}")"
if [[ -n "${WANT_ALERT_LOGGING}" ]]; then
  mv_expect_jq create "cloud alertConfig enableLogging matches spec" "${CLOUD_JSON}" \
    '(.modelMonitoringAlertConfig.enableLogging // false) | tostring' "${WANT_ALERT_LOGGING}"
fi

# 8. modelDeploymentMonitoringObjectiveConfigs
WANT_DEPLOYED_MODEL_ID="$(jq -r '.spec.modelDeploymentMonitoringObjectiveConfigs[0].deployedModelID // empty' "${SNAP}")"
if [[ -n "${WANT_DEPLOYED_MODEL_ID}" ]]; then
  mv_expect_jq create "cloud objectiveConfig deployedModelId matches spec" "${CLOUD_JSON}" \
    '.modelDeploymentMonitoringObjectiveConfigs[0].deployedModelId' "${WANT_DEPLOYED_MODEL_ID}"
fi
WANT_DRIFT_THRESH="$(jq -r '.spec.modelDeploymentMonitoringObjectiveConfigs[0].objectiveConfig.predictionDriftDetectionConfig.defaultDriftThreshold.value // empty' "${SNAP}")"
if [[ -n "${WANT_DRIFT_THRESH}" ]]; then
  mv_expect_jq create "cloud objectiveConfig defaultDriftThreshold matches spec" "${CLOUD_JSON}" \
    '(.modelDeploymentMonitoringObjectiveConfigs[0].objectiveConfig.predictionDriftDetectionConfig.defaultDriftThreshold.value // "") | tostring' "${WANT_DRIFT_THRESH}"
fi

# Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud ai model-monitoring-jobs describe "${JOB_ID}" \
  --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe displayName matches spec" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_SPEC_DISPLAY_NAME}"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. gcloud list contains created job
  mv_cli create gcloud-list -- gcloud ai model-monitoring-jobs list \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_IN_LIST="$(jq -r --arg id "${JOB_ID}" '[.[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: gcloud list includes created job" "${JOB_NAME}" "${FOUND_IN_LIST}" cloud/create-gcloud-list.json

  # 2. Check initial job state and scheduleState
  mv_expect_jq create "cloud job state is JOB_STATE_PENDING" "${CLOUD_JSON}" '.state' "JOB_STATE_PENDING"
  mv_expect_jq create "cloud scheduleState is OFFLINE" "${CLOUD_JSON}" '.scheduleState' "OFFLINE"
fi

# --- Phase: update -----------------------------------------------------------
# In Vertex AI, ModelDeploymentMonitoringJob cannot be updated while in JOB_STATE_PENDING.
# The job remains in PENDING until 1,000 prediction requests are received by the endpoint to infer schemas.
# Applying the update manifest verifies that the resource reconciles in place without error.
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}" 300
  SNAP_UPDATED="$(mv_snapshot update AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}")"
  mv_record update "model deployment monitoring job re-reconciled after update apply" INFO \
    "${SNAP_UPDATED#"${MV_RUN_DIR}"/}" \
    "Vertex AI rejects field updates while job is in JOB_STATE_PENDING; verified in-place steady reconciliation without error"

  mv_wait_http update job "${JOB_URL}" 200
  CLOUD_UPDATED_JSON="${MV_RUN_DIR}/cloud/update-job.json"
  mv_expect_jq update "cloud displayName unchanged" "${CLOUD_UPDATED_JSON}" '.displayName' "${WANT_SPEC_DISPLAY_NAME}"
fi

# --- Phase: steady state (no flapping after Ready) ---------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformModelDeploymentMonitoringJob "${JOB_K8S}" 300
mv_wait_http delete job-gone "${JOB_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify job removed from gcloud list
  mv_cli delete gcloud-list-after-delete -- gcloud ai model-monitoring-jobs list \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  FOUND_AFTER_DEL="$(jq -r --arg id "${JOB_ID}" '[.[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json")"
  mv_expect_eq delete "functional check: job removed from gcloud list" "" "${FOUND_AFTER_DEL}" cloud/delete-gcloud-list-after-delete.json
fi

# Audit log verification:
# 1. Delete invokes PauseModelDeploymentMonitoringJob followed by DeleteModelDeploymentMonitoringJob,
# which log with resourceName set to modelDeploymentMonitoringJobs/${JOB_ID}.
mv_expect_audit delete audit-job-pause-delete "modelDeploymentMonitoringJobs/${JOB_ID}" \
  "PauseModelDeploymentMonitoringJob,DeleteModelDeploymentMonitoringJob" 240

# 2. In Vertex AI JobService, CreateModelDeploymentMonitoringJob is logged with resourceName
# set to the parent location (locations/${LOCATION}) and response.name set to the created job.
CREATE_AUDIT_OUT="cloud/delete-audit-job-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName=\"google.cloud.aiplatform.v1.JobService.CreateModelDeploymentMonitoringJob\" AND protoPayload.response.name:\"${JOB_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateModelDeploymentMonitoringJob" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateModelDeploymentMonitoringJob called" "CreateModelDeploymentMonitoringJob" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi

mv_report
