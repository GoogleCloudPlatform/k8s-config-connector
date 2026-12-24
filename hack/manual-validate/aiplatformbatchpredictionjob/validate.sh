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

# Human-style validation of the AIPlatformBatchPredictionJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformbatchpredictionjob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformbatchpredictionjob-maximal test fixture)
#   FUNCTIONAL=1     run functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformbatchpredictionjob/aiplatformbatchpredictionjob-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformBatchPredictionJob
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

JOB_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
DISPLAY_NAME="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('displayName') or '')")"

BUCKET_K8S=""
if [[ -n "${DEPS}" ]]; then
  BUCKET_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='StorageBucket'), ''))" 2>/dev/null || true)"
fi
BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1"
JOBS_URL="${AI_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/batchPredictionJobs"

JOB_ID=""
JOB_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformbatchpredictionjob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformBatchPredictionJob "${JOB_K8S}" 360
    if [[ -n "${BUCKET_K8S}" ]]; then
      gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  # Leak check batchPredictionJob via REST
  if [[ -n "${JOB_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-job GET "${JOB_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (batchPredictionJob gone)" PASS cloud/cleanup-leakcheck-job.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (batchPredictionJob gone)" FAIL cloud/cleanup-leakcheck-job.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" '${JOB_URL}'"
    else
      # If still present, cancel and delete
      mv_rest cleanup cancel-job POST "${JOB_URL}:cancel" '{}' >/dev/null 2>&1 || true
      mv_rest cleanup delete-job DELETE "${JOB_URL}" >/dev/null 2>&1 || true
      mv_record cleanup "no leaked GCP resources (batchPredictionJob gone)" FAIL cloud/cleanup-leakcheck-job.json \
        "HTTP ${code}; clean up manually: curl -X POST -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" '${JOB_URL}:cancel' && curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" '${JOB_URL}'"
    fi
  else
    local list_code
    list_code="$(mv_rest cleanup leakcheck-jobs-list GET "${JOBS_URL}")"
    local remaining
    remaining="$(jq -r --arg dn "${DISPLAY_NAME}" '[.batchPredictionJobs[]? | select(.displayName == $dn)] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-jobs-list.json" 2>/dev/null || echo 0)"
    if [[ "${remaining}" -eq 0 ]]; then
      mv_record cleanup "no leaked GCP resources (batchPredictionJob not found by displayName)" PASS cloud/cleanup-leakcheck-jobs-list.json "not present in list"
    else
      mv_record cleanup "no leaked GCP resources (batchPredictionJob not found by displayName)" FAIL cloud/cleanup-leakcheck-jobs-list.json "found ${remaining} job(s) with displayName ${DISPLAY_NAME}"
    fi
  fi

  if [[ -n "${BUCKET_K8S}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${code})"
    else
      gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP ${code}; clean up manually: gcloud storage rm --recursive gs://${BUCKET_K8S}"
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
mv_enable_apis setup aiplatform.googleapis.com storage.googleapis.com logging.googleapis.com compute.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${BUCKET_K8S}" ]]; then
    mv_wait_ready deps StorageBucket "${BUCKET_K8S}" 300
    mv_wait_http deps bucket "${BUCKET_URL}" 200
    mv_cli deps gcloud-storage-bucket -- gcloud storage buckets describe "gs://${BUCKET_K8S}" --format=json || true
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
( while sleep 30; do echo "[HEARTBEAT] waiting for ${JOB_K8S} readiness..."; done ) &
HEARTBEAT_PID=$!
mv_wait_ready create AIPlatformBatchPredictionJob "${JOB_K8S}" 360 || true
kill "${HEARTBEAT_PID}" 2>/dev/null || true
SNAP="$(mv_snapshot create AIPlatformBatchPredictionJob "${JOB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

JOB_ID="${STATUS_REF##*/}"
JOB_URL="${AI_BASE}/${STATUS_REF}"

# Out-of-band CLI note (Vertex AI batchPredictionJobs has no gcloud CLI surface)
mv_record create "gcloud command surface" INFO "" "Vertex AI batchPredictionJobs has no gcloud CLI surface; out-of-band validation is performed via raw REST API"

# Wait for cloud resource to be retrievable via REST
mv_wait_http create job "${JOB_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-job.json"

# Check out-of-band GCP resource name and ID
mv_expect_jq create "cloud name ends with batchPredictionJobs/${JOB_ID}" "${CLOUD_JSON}" \
  '(.name // "") | endswith("/batchPredictionJobs/'"${JOB_ID}"'") | tostring' "true"

# Functional check: query list endpoint out-of-band to confirm job is discoverable
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_wait_http create jobs-list "${JOBS_URL}" 200
  LIST_JSON="${MV_RUN_DIR}/cloud/create-jobs-list.json"
  if jq -e --arg id "${JOB_ID}" '[.batchPredictionJobs[]? | select(.name | endswith("/" + $id))] | length > 0' "${LIST_JSON}" >/dev/null; then
    mv_record create "batch prediction job discoverable in list endpoint" PASS "${LIST_JSON#"${MV_RUN_DIR}"/}" "job ${JOB_ID} present"
  else
    mv_record create "batch prediction job discoverable in list endpoint" FAIL "${LIST_JSON#"${MV_RUN_DIR}"/}" "job ${JOB_ID} not in list"
  fi

  JOB_STATE="$(jq -r '.state // empty' "${CLOUD_JSON}" 2>/dev/null || true)"
  if [[ -n "${JOB_STATE}" && "${JOB_STATE}" != "null" && "${JOB_STATE}" != "JOB_STATE_UNSPECIFIED" ]]; then
    mv_record create "batch prediction job active or terminal in GCP (${JOB_STATE})" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${JOB_STATE}"
  else
    mv_record create "batch prediction job active in GCP" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "unexpected state: ${JOB_STATE}"
  fi
fi

# Compare all spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CLOUD_JSON}" \
    '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_IMAGE_URI="$(jq -r '.spec.unmanagedContainerModel.containerSpec.imageURI // empty' "${SNAP}")"
if [[ -n "${WANT_IMAGE_URI}" ]]; then
  # In Vertex AI BatchPredictionJob, unmanagedContainerModel is input-only on creation;
  # REST GET returns an ephemeral model reference (.model: projects/.../models/0) instead of echoing unmanagedContainerModel.
  CLOUD_IMAGE_URI="$(jq -r '.unmanagedContainerModel.containerSpec.imageUri // empty' "${CLOUD_JSON}")"
  if [[ -n "${CLOUD_IMAGE_URI}" ]]; then
    mv_expect_jq create "cloud unmanagedContainerModel.containerSpec.imageUri matches spec" "${CLOUD_JSON}" \
      '.unmanagedContainerModel.containerSpec.imageUri' "${WANT_IMAGE_URI}"
  else
    mv_expect_jq create "cloud unmanagedContainerModel creates ephemeral model reference in REST GET" "${CLOUD_JSON}" \
      '(.model // "") | test("/models/0$") | tostring' "true"
  fi
fi

WANT_MACHINE_TYPE="$(jq -r '.spec.dedicatedResources.machineSpec.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud dedicatedResources.machineSpec.machineType matches spec" "${CLOUD_JSON}" \
    '.dedicatedResources.machineSpec.machineType' "${WANT_MACHINE_TYPE}"
fi

WANT_STARTING_REPLICA="$(jq -r '.spec.dedicatedResources.startingReplicaCount // empty' "${SNAP}")"
if [[ -n "${WANT_STARTING_REPLICA}" ]]; then
  mv_expect_jq create "cloud dedicatedResources.startingReplicaCount matches spec" "${CLOUD_JSON}" \
    '(.dedicatedResources.startingReplicaCount // "") | tostring' "${WANT_STARTING_REPLICA}"
fi

WANT_MAX_REPLICA="$(jq -r '.spec.dedicatedResources.maxReplicaCount // empty' "${SNAP}")"
if [[ -n "${WANT_MAX_REPLICA}" ]]; then
  mv_expect_jq create "cloud dedicatedResources.maxReplicaCount matches spec" "${CLOUD_JSON}" \
    '(.dedicatedResources.maxReplicaCount // "") | tostring' "${WANT_MAX_REPLICA}"
fi

WANT_BATCH_SIZE="$(jq -r '.spec.manualBatchTuningParameters.batchSize // empty' "${SNAP}")"
if [[ -n "${WANT_BATCH_SIZE}" ]]; then
  mv_expect_jq create "cloud manualBatchTuningParameters.batchSize matches spec" "${CLOUD_JSON}" \
    '(.manualBatchTuningParameters.batchSize // "") | tostring' "${WANT_BATCH_SIZE}"
fi

WANT_DISABLE_LOGGING="$(jq -r '(.spec.disableContainerLogging // false) | tostring' "${SNAP}")"
if [[ -n "${WANT_DISABLE_LOGGING}" ]]; then
  mv_expect_jq create "cloud disableContainerLogging matches spec" "${CLOUD_JSON}" \
    '(.disableContainerLogging // false) | tostring' "${WANT_DISABLE_LOGGING}"
fi

WANT_INSTANCES_FORMAT="$(jq -r '.spec.inputConfig.instancesFormat // empty' "${SNAP}")"
if [[ -n "${WANT_INSTANCES_FORMAT}" ]]; then
  mv_expect_jq create "cloud inputConfig.instancesFormat matches spec" "${CLOUD_JSON}" \
    '.inputConfig.instancesFormat' "${WANT_INSTANCES_FORMAT}"
fi

WANT_INPUT_URIS="$(jq -r '[.spec.inputConfig.gcsSource.uris[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_INPUT_URIS}" ]]; then
  mv_expect_jq create "cloud inputConfig.gcsSource.uris matches spec" "${CLOUD_JSON}" \
    '([.inputConfig.gcsSource.uris[]?] | join(","))' "${WANT_INPUT_URIS}"
fi

WANT_PREDICTIONS_FORMAT="$(jq -r '.spec.outputConfig.predictionsFormat // empty' "${SNAP}")"
if [[ -n "${WANT_PREDICTIONS_FORMAT}" ]]; then
  mv_expect_jq create "cloud outputConfig.predictionsFormat matches spec" "${CLOUD_JSON}" \
    '.outputConfig.predictionsFormat' "${WANT_PREDICTIONS_FORMAT}"
fi

WANT_OUTPUT_PREFIX="$(jq -r '.spec.outputConfig.gcsDestination.outputURIPrefix // empty' "${SNAP}")"
if [[ -n "${WANT_OUTPUT_PREFIX}" ]]; then
  mv_expect_jq create "cloud outputConfig.gcsDestination.outputUriPrefix matches spec" "${CLOUD_JSON}" \
    '.outputConfig.gcsDestination.outputUriPrefix' "${WANT_OUTPUT_PREFIX}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformBatchPredictionJob "${JOB_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (AIPlatformBatchPredictionJob is immutable after creation in GCP); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AIPlatformBatchPredictionJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformBatchPredictionJob "${JOB_K8S}" 360
mv_wait_http delete job-deleted "${JOB_URL}" 404 180

# Audit log checks:
# Verify CreateBatchPredictionJob and DeleteBatchPredictionJob in Cloud Audit Logs.
CREATE_AUDIT_OUT="cloud/delete-audit-job-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName:\"CreateBatchPredictionJob\" AND (protoPayload.response.name:\"${JOB_ID}\" OR protoPayload.request.batchPredictionJob.displayName:\"${DISPLAY_NAME}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName // ""' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null | awk -F. '{print $NF}')"
  [[ "${GOT_CREATE}" == "CreateBatchPredictionJob" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateBatchPredictionJob called" "CreateBatchPredictionJob" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

if [[ -n "${WANT_IMAGE_URI}" ]]; then
  AUDIT_IMAGE_URI="$(jq -r '.[0].protoPayload.request.batchPredictionJob.unmanagedContainerModel.containerSpec.imageUri // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || true)"
  mv_expect_eq delete "audit log CreateBatchPredictionJob received unmanagedContainerModel imageUri" "${WANT_IMAGE_URI}" "${AUDIT_IMAGE_URI}" "${CREATE_AUDIT_OUT}"
fi

DELETE_AUDIT_OUT="cloud/delete-audit-job-delete.json"
FILTER_DELETE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName:\"DeleteBatchPredictionJob\" AND (protoPayload.resourceName:\"${JOB_ID}\" OR protoPayload.request.name:\"${JOB_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_DELETE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${DELETE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${DELETE_AUDIT_OUT}"
  GOT_DELETE="$(jq -r '.[0].protoPayload.methodName // ""' "${MV_RUN_DIR}/${DELETE_AUDIT_OUT}" 2>/dev/null | awk -F. '{print $NF}')"
  [[ "${GOT_DELETE}" == "DeleteBatchPredictionJob" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 10
done
mv_expect_eq delete "audit log DeleteBatchPredictionJob called" "DeleteBatchPredictionJob" "${GOT_DELETE}" "${DELETE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${BUCKET_K8S}" ]] && mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1; then
  gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-deleted "${BUCKET_URL}" 404 180
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
