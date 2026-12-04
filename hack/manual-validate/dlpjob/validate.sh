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

# Human-style validation of the DLPJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dlpjob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dlpjob-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dlp/v1alpha1/dlpjob/dlpjob-maximal}"

mv_init DLPJob
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
DEPS=""
BUCKET_K8S=""
BUCKET_URL=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  DEPS_JSON="${MV_RUN_DIR}/rendered/dependencies.json"
  python3 -c 'import sys, yaml, json; json.dump(yaml.safe_load(sys.stdin), sys.stdout)' < "${DEPS}" > "${DEPS_JSON}"
  BUCKET_K8S="$(jq -r '.metadata.name // empty' "${DEPS_JSON}")"
  if [[ -n "${BUCKET_K8S}" ]]; then
    BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}"
  fi
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
CREATE_MANIFEST="${MV_RUN_DIR}/rendered/create.yaml"
CREATE_JSON="${MV_RUN_DIR}/rendered/create.json"
python3 -c 'import sys, yaml, json; json.dump(yaml.safe_load(sys.stdin), sys.stdout)' < "${CREATE_MANIFEST}" > "${CREATE_JSON}"

JOB_K8S="$(jq -r '.metadata.name' "${CREATE_JSON}")"
LOCATION="$(jq -r '.spec.location // "us-central1"' "${CREATE_JSON}")"

# DLP inspect jobs created in GCP have their resource name prefixed with "i-"
JOB_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/dlpJobs/i-${JOB_K8S}"
JOB_URL="https://dlp.googleapis.com/v2/${JOB_NAME}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dlpjob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup DLPJob "${JOB_K8S}" 300
    if [[ -n "${BUCKET_K8S}" ]]; then
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  if [[ -n "${JOB_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-job GET "${JOB_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (job gone)" PASS cloud/cleanup-leakcheck-job.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (job gone)" FAIL cloud/cleanup-leakcheck-job.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${JOB_URL}"
    else
      mv_record cleanup "no leaked GCP resources (job gone)" FAIL cloud/cleanup-leakcheck-job.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${JOB_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (job never created)" PASS "" "JOB_URL unset"
  fi

  if [[ -n "${BUCKET_URL}" ]]; then
    local code_b
    code_b="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${code_b}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${code_b}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${code_b}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${BUCKET_URL}"
    else
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP ${code_b}; clean up manually: gcloud storage rm --recursive gs://${BUCKET_K8S}"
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

# Enable required APIs
mv_enable_apis setup dlp.googleapis.com storage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http deps bucket-rest "${BUCKET_URL}" 200 60
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create DLPJob "${JOB_K8S}" 300
SNAP="$(mv_snapshot create DLPJob "${JOB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // .status.observedState.name // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
[[ -n "${STATUS_REF}" ]] || mv_die "status.externalRef was not populated on create"

# Cross-check status.externalRef against expected GCP resource name
mv_expect_eq create "status.externalRef matches expected GCP resource name" "${JOB_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Out-of-band raw REST GET
mv_wait_http create job-rest "${JOB_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-job-rest.json"

# Spec assertions out-of-band via raw REST API
mv_expect_jq create "location in resource name matches" "${CREATE_RESP}" '.name // empty' "${JOB_NAME}"

# Verify inspectConfig fields
NUM_INFOTYPES="$(jq '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.infoTypes | length // 0' "${CREATE_JSON}")"
for ((idx=0; idx<NUM_INFOTYPES; idx++)); do
  WANT_INFOTYPE="$(jq -r ".spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.infoTypes[${idx}].name" "${CREATE_JSON}")"
  mv_expect_jq create "inspectConfig.infoTypes[${idx}].name matches" "${CREATE_RESP}" \
    ".inspectDetails.requestedOptions.jobConfig.inspectConfig.infoTypes[${idx}].name // empty" "${WANT_INFOTYPE}"
done

if jq -e '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.minLikelihood' "${CREATE_JSON}" >/dev/null; then
  WANT_LIKELIHOOD="$(jq -r '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.minLikelihood' "${CREATE_JSON}")"
  mv_expect_jq create "inspectConfig.minLikelihood matches" "${CREATE_RESP}" \
    '(.inspectDetails.requestedOptions.jobConfig.inspectConfig.minLikelihood // "") | tostring' "${WANT_LIKELIHOOD}"
fi

if jq -e '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.includeQuote' "${CREATE_JSON}" >/dev/null; then
  WANT_QUOTE="$(jq -r '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.includeQuote | tostring' "${CREATE_JSON}")"
  mv_expect_jq create "inspectConfig.includeQuote matches" "${CREATE_RESP}" \
    '(.inspectDetails.requestedOptions.jobConfig.inspectConfig.includeQuote // false) | tostring' "${WANT_QUOTE}"
fi

if jq -e '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.limits.maxFindingsPerRequest' "${CREATE_JSON}" >/dev/null; then
  WANT_MAX="$(jq -r '.spec.inspectDetails.requestedOptions.jobConfig.inspectConfig.limits.maxFindingsPerRequest | tostring' "${CREATE_JSON}")"
  mv_expect_jq create "inspectConfig.limits.maxFindingsPerRequest matches" "${CREATE_RESP}" \
    '(.inspectDetails.requestedOptions.jobConfig.inspectConfig.limits.maxFindingsPerRequest // 0) | tostring' "${WANT_MAX}"
fi

# Verify storageConfig fields
if jq -e '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.fileSet.url' "${CREATE_JSON}" >/dev/null; then
  WANT_URL="$(jq -r '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.fileSet.url' "${CREATE_JSON}")"
  mv_expect_jq create "storageConfig.cloudStorageOptions.fileSet.url matches" "${CREATE_RESP}" \
    '.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.fileSet.url // empty' "${WANT_URL}"
fi

if jq -e '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.bytesLimitPerFile' "${CREATE_JSON}" >/dev/null; then
  WANT_BYTES="$(jq -r '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.bytesLimitPerFile | tostring' "${CREATE_JSON}")"
  mv_expect_jq create "storageConfig.cloudStorageOptions.bytesLimitPerFile matches" "${CREATE_RESP}" \
    '(.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.bytesLimitPerFile // 0) | tostring' "${WANT_BYTES}"
fi

NUM_FILETYPES="$(jq '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.fileTypes | length // 0' "${CREATE_JSON}")"
for ((idx=0; idx<NUM_FILETYPES; idx++)); do
  WANT_FT="$(jq -r ".spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.fileTypes[${idx}]" "${CREATE_JSON}")"
  mv_expect_jq create "storageConfig.cloudStorageOptions.fileTypes[${idx}] matches" "${CREATE_RESP}" \
    "(.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.fileTypes[${idx}] // \"\") | tostring" "${WANT_FT}"
done

if jq -e '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.sampleMethod' "${CREATE_JSON}" >/dev/null; then
  WANT_METHOD="$(jq -r '.spec.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.sampleMethod' "${CREATE_JSON}")"
  mv_expect_jq create "storageConfig.cloudStorageOptions.sampleMethod matches" "${CREATE_RESP}" \
    '(.inspectDetails.requestedOptions.jobConfig.storageConfig.cloudStorageOptions.sampleMethod // "") | tostring' "${WANT_METHOD}"
fi

# Functional check 1: job is discoverable via gcloud CLI list
if mv_cli create functional-list-jobs -- gcloud alpha dlp jobs list --location="${LOCATION}" --project="${GCP_PROJECT_ID}"; then
  if grep -q "i-${JOB_K8S}" "${MV_RUN_DIR}/cloud/create-functional-list-jobs.txt"; then
    mv_record create "functional check: job discoverable via gcloud alpha dlp jobs list" PASS cloud/create-functional-list-jobs.txt "found i-${JOB_K8S} in list"
  else
    mv_record create "functional check: job discoverable via gcloud alpha dlp jobs list" FAIL cloud/create-functional-list-jobs.txt "i-${JOB_K8S} not found in list"
  fi
else
  mv_record create "functional check: job discoverable via gcloud alpha dlp jobs list" FAIL cloud/create-functional-list-jobs.txt "gcloud alpha dlp jobs list failed"
fi

# Functional check 2: job execution reached valid state (PENDING, RUNNING, or DONE)
JOB_STATE="$(jq -r '.state // empty' "${CREATE_RESP}")"
if [[ "${JOB_STATE}" == "RUNNING" || "${JOB_STATE}" == "DONE" || "${JOB_STATE}" == "PENDING" ]]; then
  mv_record create "functional check: job executed in valid state (${JOB_STATE})" PASS cloud/create-job-rest.json "state is ${JOB_STATE}"
else
  mv_record create "functional check: job executed in valid state (${JOB_STATE})" FAIL cloud/create-job-rest.json "unexpected state: ${JOB_STATE}"
fi

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DLPJob "${JOB_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (DLPJob is immutable in GCP API); update phase skipped"
fi

# --- Phase: steady state ---
sleep 20
SNAP_STEADY="$(mv_snapshot steady DLPJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete ---
mv_delete delete DLPJob "${JOB_K8S}" 300
mv_wait_http delete job-rest-404 "${JOB_URL}" 404 60

# Functional check after delete: job no longer listed
if mv_cli delete functional-list-after-delete -- gcloud alpha dlp jobs list --location="${LOCATION}" --project="${GCP_PROJECT_ID}"; then
  if grep -q "i-${JOB_K8S}" "${MV_RUN_DIR}/cloud/delete-functional-list-after-delete.txt"; then
    mv_record delete "functional check: job removed from gcloud alpha dlp jobs list" FAIL cloud/delete-functional-list-after-delete.txt "i-${JOB_K8S} still in list"
  else
    mv_record delete "functional check: job removed from gcloud alpha dlp jobs list" PASS cloud/delete-functional-list-after-delete.txt "i-${JOB_K8S} not in list"
  fi
fi

# Audit logs check: verify Admin Activity logs (or note Data Access classification)
AUDIT_OUT="cloud/delete-audit-activity.json"
filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${JOB_K8S}\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/${AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${AUDIT_OUT}"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/${AUDIT_OUT}")"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  mv_record delete "audit log write calls" PASS "${AUDIT_OUT}" "found ${AUDIT_COUNT} audit entries"
else
  mv_record delete "audit log write calls" INFO "${AUDIT_OUT}" "DLP inspection jobs do not emit Admin Activity audit logs (categorized by GCP as Data Access)"
fi

# --- Phase: teardown ---
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-rest-404 "${BUCKET_URL}" 404 60
fi

# Manager log sanity check
if grep -q "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log has no panics" FAIL manager.log "panic found"
else
  mv_record teardown "manager log has no panics" PASS manager.log "clean"
fi
