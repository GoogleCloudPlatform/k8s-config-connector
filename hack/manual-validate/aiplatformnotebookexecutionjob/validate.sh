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

# Human-style validation of the AIPlatformNotebookExecutionJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformnotebookexecutionjob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformnotebookexecutionjob-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformnotebookexecutionjob/aiplatformnotebookexecutionjob-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformNotebookExecutionJob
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
JOB_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

JOB_URL="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/notebookExecutionJobs/${JOB_ID}"

BUCKET_K8S=""
KEYRING_K8S=""
KEY_K8S=""
KEYRING_LOCATION=""
IAM_MEMBERS=()
if [[ -n "${DEPS}" ]]; then
  BUCKET_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='StorageBucket'), ''))" 2>/dev/null || true)"
  KEYRING_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='KMSKeyRing'), ''))" 2>/dev/null || true)"
  KEY_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='KMSCryptoKey'), ''))" 2>/dev/null || true)"
  KEYRING_LOCATION="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d.get('spec', {}).get('location', '') for d in docs if d and d.get('kind')=='KMSKeyRing'), ''))" 2>/dev/null || true)"
  while IFS= read -r m; do
    [[ -n "${m}" ]] && IAM_MEMBERS+=("${m}")
  done < <(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print('\n'.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='IAMPolicyMember']))" 2>/dev/null || true)
fi

BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}"
KEYRING_LOCATION="${KEYRING_LOCATION:-${LOCATION}}"
KEYRING_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${KEYRING_LOCATION}/keyRings/${KEYRING_K8S}"
KEY_URL="${KEYRING_URL}/cryptoKeys/${KEY_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformnotebookexecutionjob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformNotebookExecutionJob "${JOB_K8S}" 300
    if [[ -n "${BUCKET_K8S}" ]]; then
      gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
    for (( idx=${#IAM_MEMBERS[@]}-1 ; idx>=0 ; idx-- )); do
      m="${IAM_MEMBERS[idx]}"
      mv_kubectl get iampolicymember "${m}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${m}" 300
    done
    if [[ -n "${KEY_K8S}" ]]; then
      mv_kubectl get kmscryptokey "${KEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${KEY_K8S}" 300
    fi
    if [[ -n "${KEYRING_K8S}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-job GET "${JOB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (notebookExecutionJob gone)" PASS cloud/cleanup-leakcheck-job.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (notebookExecutionJob gone)" FAIL cloud/cleanup-leakcheck-job.json \
      "could not verify (HTTP ${code})"
  else
    mv_record cleanup "no leaked GCP resources (notebookExecutionJob gone)" FAIL cloud/cleanup-leakcheck-job.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${JOB_URL}'"
  fi

  if [[ -n "${BUCKET_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${code})"
    else
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP ${code}; clean up manually: gcloud storage rm --recursive gs://${BUCKET_K8S}"
    fi
  fi

  if [[ -n "${KEY_K8S}" ]]; then
    mv_record cleanup "shared static KMS key preserved for reuse" INFO "" \
      "KMSCryptoKey ${KEY_K8S} intentionally abandoned (deletion-policy: abandon) to reuse sticky quota"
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
mv_enable_apis setup aiplatform.googleapis.com storage.googleapis.com logging.googleapis.com cloudkms.googleapis.com compute.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  while read -r kind name; do
    [[ -n "${kind}" && -n "${name}" ]] || continue
    mv_wait_ready deps "${kind}" "${name}" 300
  done < <(python3 -c "
import yaml
docs = list(yaml.safe_load_all(open('${DEPS}')))
for doc in docs:
    if doc and 'kind' in doc and 'metadata' in doc:
        print(f\"{doc['kind']} {doc['metadata']['name']}\")
")
  if [[ -n "${BUCKET_K8S}" ]]; then
    mv_wait_http deps bucket "${BUCKET_URL}" 200
  fi
  if [[ -n "${KEY_K8S}" ]]; then
    mv_wait_http deps kmskey "${KEY_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
( while sleep 30; do echo "[HEARTBEAT] waiting for ${JOB_K8S} readiness..."; done ) &
HEARTBEAT_PID=$!
mv_wait_ready create AIPlatformNotebookExecutionJob "${JOB_K8S}" 360 || true
kill "${HEARTBEAT_PID}" 2>/dev/null || true
SNAP="$(mv_snapshot create AIPlatformNotebookExecutionJob "${JOB_K8S}")"
mv_wait_http create job "${JOB_URL}" 200 30 || true
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-job.json"

# Check out-of-band GCP resource
mv_expect_jq create "cloud name ends with notebookExecutionJobs/${JOB_ID}" "${CLOUD_JSON}" \
  '(.name // "") | endswith("/notebookExecutionJobs/'"${JOB_ID}"'") | tostring' "true" || true

# Compare spec fields
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CLOUD_JSON}" \
    '.displayName' "${WANT_DISPLAY_NAME}" || true
fi

WANT_GCS_OUTPUT="$(jq -r '.spec.gcsOutputURI // empty' "${SNAP}")"
if [[ -n "${WANT_GCS_OUTPUT}" ]]; then
  mv_expect_jq create "cloud gcsOutputUri matches spec" "${CLOUD_JSON}" \
    '.gcsOutputUri' "${WANT_GCS_OUTPUT}" || true
fi

WANT_TIMEOUT="$(jq -r '.spec.executionTimeout // empty' "${SNAP}")"
if [[ -n "${WANT_TIMEOUT}" ]]; then
  mv_expect_jq create "cloud executionTimeout matches spec" "${CLOUD_JSON}" \
    '.executionTimeout' "${WANT_TIMEOUT}" || true
fi

WANT_SA="$(jq -r '.spec.serviceAccountRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_SA}" ]]; then
  mv_expect_jq create "cloud serviceAccount matches spec" "${CLOUD_JSON}" \
    '.serviceAccount' "${WANT_SA}" || true
fi

WANT_USER="$(jq -r '.spec.executionUser // empty' "${SNAP}")"
if [[ -n "${WANT_USER}" ]]; then
  mv_expect_jq create "cloud executionUser matches spec" "${CLOUD_JSON}" \
    '.executionUser' "${WANT_USER}" || true
fi

WANT_KERNEL="$(jq -r '.spec.kernelName // empty' "${SNAP}")"
if [[ -n "${WANT_KERNEL}" ]]; then
  mv_expect_jq create "cloud kernelName matches spec" "${CLOUD_JSON}" \
    '.kernelName' "${WANT_KERNEL}" || true
fi

WANT_MACHINE="$(jq -r '.spec.customEnvironmentSpec.machineSpec.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_MACHINE}" ]]; then
  mv_expect_jq create "cloud machineType matches spec" "${CLOUD_JSON}" \
    '.customEnvironmentSpec.machineSpec.machineType' "${WANT_MACHINE}" || true
fi

WANT_DISK_TYPE="$(jq -r '.spec.customEnvironmentSpec.persistentDiskSpec.diskType // empty' "${SNAP}")"
if [[ -n "${WANT_DISK_TYPE}" ]]; then
  mv_expect_jq create "cloud diskType matches spec" "${CLOUD_JSON}" \
    '.customEnvironmentSpec.persistentDiskSpec.diskType' "${WANT_DISK_TYPE}" || true
fi

WANT_DISK_SIZE="$(jq -r '.spec.customEnvironmentSpec.persistentDiskSpec.diskSizeGB // empty' "${SNAP}")"
if [[ -n "${WANT_DISK_SIZE}" ]]; then
  mv_expect_jq create "cloud diskSizeGb matches spec" "${CLOUD_JSON}" \
    '(.customEnvironmentSpec.persistentDiskSpec.diskSizeGb // "") | tostring' "${WANT_DISK_SIZE}" || true
fi

WANT_INTERNET="$(jq -r '.spec.customEnvironmentSpec.networkSpec.enableInternetAccess // empty' "${SNAP}")"
if [[ -n "${WANT_INTERNET}" ]]; then
  mv_expect_jq create "cloud enableInternetAccess matches spec" "${CLOUD_JSON}" \
    '(.customEnvironmentSpec.networkSpec.enableInternetAccess // false) | tostring' "${WANT_INTERNET}" || true
fi

WANT_KMS_REF="$(jq -r '.spec.encryptionSpec.kmsKeyRef.name // .spec.encryptionSpec.kmsKeyRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_KMS_REF}" ]]; then
  CLOUD_KMS="$(jq -r '.encryptionSpec.kmsKeyName // empty' "${CLOUD_JSON}" 2>/dev/null || true)"
  if [[ "${CLOUD_KMS}" == *"${WANT_KMS_REF}"* ]]; then
    mv_record create "cloud encryptionSpec.kmsKeyName matches spec" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${CLOUD_KMS}"
  else
    mv_record create "cloud encryptionSpec.kmsKeyName matches spec" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "want contains ${WANT_KMS_REF}, got ${CLOUD_KMS}"
  fi
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  JOB_STATE="$(jq -r '.jobState // empty' "${CLOUD_JSON}" 2>/dev/null || true)"
  if [[ -n "${JOB_STATE}" && "${JOB_STATE}" != "null" && "${JOB_STATE}" != "JOB_STATE_UNSPECIFIED" ]]; then
    mv_record create "notebook execution job active in GCP (${JOB_STATE})" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${JOB_STATE}"
  else
    mv_record create "notebook execution job active in GCP" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "unexpected jobState: ${JOB_STATE}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformNotebookExecutionJob "${JOB_K8S}" 300 || true
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (AIPlatformNotebookExecutionJob is immutable after creation in GCP); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AIPlatformNotebookExecutionJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformNotebookExecutionJob "${JOB_K8S}" 300 || true
mv_wait_http delete job-deleted "${JOB_URL}" 404 180 || true

# In Vertex AI Notebook Service, CreateNotebookExecutionJob is logged with resourceName set
# to parent location (locations/${LOCATION}), with notebookExecutionJobId in
# protoPayload.request.notebookExecutionJobId (and protoPayload.response.name / operation.id),
# while DeleteNotebookExecutionJob logs with resourceName set to notebookExecutionJobs/${JOB_ID}.
mv_expect_audit delete audit-job-delete "notebookExecutionJobs/${JOB_ID}" \
  "DeleteNotebookExecutionJob" 120 || true

CREATE_AUDIT_OUT="cloud/delete-audit-job-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName:\"CreateNotebookExecutionJob\" AND (protoPayload.request.notebookExecutionJobId=\"${JOB_ID}\" OR protoPayload.response.name:\"${JOB_ID}\" OR operation.id:\"${JOB_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateNotebookExecutionJob" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateNotebookExecutionJob called" "CreateNotebookExecutionJob" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}" || true

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${BUCKET_K8S}" ]] && mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1; then
  gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-deleted "${BUCKET_URL}" 404 180
fi
for (( idx=${#IAM_MEMBERS[@]}-1 ; idx>=0 ; idx-- )); do
  m="${IAM_MEMBERS[idx]}"
  if mv_kubectl get iampolicymember "${m}" >/dev/null 2>&1; then
    mv_delete teardown IAMPolicyMember "${m}" 300
  fi
done
if [[ -n "${KEY_K8S}" ]] && mv_kubectl get kmscryptokey "${KEY_K8S}" >/dev/null 2>&1; then
  mv_delete teardown KMSCryptoKey "${KEY_K8S}" 300
fi
if [[ -n "${KEYRING_K8S}" ]] && mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
