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

# Human-style validation of the AIPlatformHyperparameterTuningJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformhyperparametertuningjob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformhyperparametertuningjob-maximal test fixture)
#   FUNCTIONAL=1     run functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformhyperparametertuningjob/aiplatformhyperparametertuningjob-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformHyperparameterTuningJob
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command, exit_code lines, and gcloud log prefixes to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Using endpoint /d' -e '/^WARNING: /d' "${src}" >"${dst}"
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

JOB_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
DISPLAY_NAME="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('displayName') or '')")"

SA_K8S=""
KEYRING_K8S=""
CRYPTOKEY_K8S=""
POLICYMEMBER_K8S=""
KMS_LOCATION="${LOCATION}"
if [[ -n "${DEPS}" ]]; then
  SA_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; print(next((d['metadata']['name'] for d in docs if d.get('kind') == 'IAMServiceAccount'), ''))")"
  KEYRING_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; print(next((d['metadata']['name'] for d in docs if d.get('kind') == 'KMSKeyRing'), ''))")"
  CRYPTOKEY_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; print(next((d['metadata']['name'] for d in docs if d.get('kind') == 'KMSCryptoKey'), ''))")"
  POLICYMEMBER_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; print(next((d['metadata']['name'] for d in docs if d.get('kind') == 'IAMPolicyMember'), ''))")"
  extracted_kms_loc="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; print(next((d.get('spec', {}).get('location', '') for d in docs if d.get('kind') == 'KMSKeyRing'), ''))")"
  if [[ -n "${extracted_kms_loc}" ]]; then
    KMS_LOCATION="${extracted_kms_loc}"
  fi
fi

# Job endpoints in Vertex AI
AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1"
JOBS_URL="${AI_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/hyperparameterTuningJobs"

JOB_ID=""
JOB_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformhyperparametertuningjob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformHyperparameterTuningJob "${JOB_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order
      if [[ -n "${POLICYMEMBER_K8S}" ]]; then
        mv_kubectl get iampolicymember "${POLICYMEMBER_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${POLICYMEMBER_K8S}" 300
      fi
      if [[ -n "${CRYPTOKEY_K8S}" ]]; then
        mv_kubectl get kmscryptokey "${CRYPTOKEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${CRYPTOKEY_K8S}" 300
      fi
      if [[ -n "${KEYRING_K8S}" ]]; then
        mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
      fi
      if [[ -n "${SA_K8S}" ]]; then
        mv_kubectl get iamserviceaccount "${SA_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMServiceAccount "${SA_K8S}" 300
      fi
    fi
  fi

  # Leak check HyperparameterTuningJob via REST
  if [[ -n "${JOB_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-job GET "${JOB_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (hyperparameterTuningJob gone)" PASS cloud/cleanup-leakcheck-job.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (hyperparameterTuningJob gone)" FAIL cloud/cleanup-leakcheck-job.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${JOB_URL}"
    else
      mv_record cleanup "no leaked GCP resources (hyperparameterTuningJob gone)" FAIL cloud/cleanup-leakcheck-job.json \
        "HTTP ${code}; clean up manually: gcloud ai hp-tuning-jobs cancel ${JOB_ID} --project=${GCP_PROJECT_ID} --region=${LOCATION} && curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${JOB_URL}"
    fi
  else
    local list_code
    list_code="$(mv_rest cleanup leakcheck-jobs-list GET "${JOBS_URL}")"
    local remaining
    remaining="$(jq -r --arg dn "${DISPLAY_NAME}" '[.hyperparameterTuningJobs[]? | select(.displayName == $dn)] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-jobs-list.json" 2>/dev/null || echo 0)"
    if [[ "${remaining}" -eq 0 ]]; then
      mv_record cleanup "no leaked GCP resources (hyperparameterTuningJob not found by displayName)" PASS cloud/cleanup-leakcheck-jobs-list.json "not present in list"
    else
      mv_record cleanup "no leaked GCP resources (hyperparameterTuningJob not found by displayName)" FAIL cloud/cleanup-leakcheck-jobs-list.json "found ${remaining} job(s) with displayName ${DISPLAY_NAME}"
    fi
  fi

  # Leak check KMS resources if used
  if [[ -n "${KEYRING_K8S:-}" ]]; then
    local kr_url="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${KMS_LOCATION}/keyRings/${KEYRING_K8S}"
    local kr_code
    kr_code="$(mv_rest cleanup leakcheck-kmskeyring GET "${kr_url}")"
    # KMS key rings cannot be deleted in GCP; HTTP 200 is expected and normal.
    # The shared static key ring/crypto key has deletion-policy: abandon and is preserved for reuse across runs.
    mv_record cleanup "no leaked GCP resources (kmskeyring state recorded)" INFO cloud/cleanup-leakcheck-kmskeyring.json "KMS KeyRing ${KEYRING_K8S} intentionally abandoned for reuse (HTTP ${kr_code})"
  fi

  # Leak check IAMServiceAccount if dependency was used
  if [[ -n "${SA_K8S:-}" ]]; then
    local sa_url="https://iam.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccounts/${SA_K8S}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
    local sa_code
    sa_code="$(mv_rest cleanup leakcheck-sa GET "${sa_url}")"
    if [[ "${sa_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (iamserviceaccount gone)" PASS cloud/cleanup-leakcheck-sa.json "HTTP 404"
    elif [[ "${sa_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (iamserviceaccount gone)" FAIL cloud/cleanup-leakcheck-sa.json "could not verify (HTTP ${sa_code})"
    else
      mv_record cleanup "no leaked GCP resources (iamserviceaccount gone)" FAIL cloud/cleanup-leakcheck-sa.json "service account still exists"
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
mv_enable_apis setup aiplatform.googleapis.com iam.googleapis.com cloudkms.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${SA_K8S}" ]]; then
    mv_wait_ready deps IAMServiceAccount "${SA_K8S}" 300
    mv_wait_http deps iamserviceaccount "https://iam.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccounts/${SA_K8S}@${GCP_PROJECT_ID}.iam.gserviceaccount.com" 200
  fi
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
    if [[ -n "${CRYPTOKEY_K8S}" ]]; then
      mv_wait_ready deps KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    fi
    if [[ -n "${POLICYMEMBER_K8S}" ]]; then
      mv_wait_ready deps IAMPolicyMember "${POLICYMEMBER_K8S}" 300
    fi
    mv_wait_http deps kmskeyring "https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${KMS_LOCATION}/keyRings/${KEYRING_K8S}" 200
    if [[ -n "${CRYPTOKEY_K8S}" ]]; then
      mv_wait_http deps kmscryptokey "https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${KMS_LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${CRYPTOKEY_K8S}" 200
    fi
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformHyperparameterTuningJob "${JOB_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformHyperparameterTuningJob "${JOB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

JOB_ID="${STATUS_REF##*/}"
JOB_URL="${AI_BASE}/${STATUS_REF}"

# Verify GET on resource URL directly
mv_wait_http create hyperparametertuningjob "${JOB_URL}" 200
JOB_RESP="${MV_RUN_DIR}/cloud/create-hyperparametertuningjob.json"

# Out-of-band CLI describe: gcloud ai hp-tuning-jobs describe
mv_cli create gcloud-describe -- gcloud ai hp-tuning-jobs describe "${JOB_ID}" \
  --project="${GCP_PROJECT_ID}" --region="${LOCATION}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
  '.displayName' "${DISPLAY_NAME}"

# Functional check: gcloud ai hp-tuning-jobs list contains the job
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud ai hp-tuning-jobs list \
    --project="${GCP_PROJECT_ID}" --region="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${JOB_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null; then
    mv_record create "functional check: list contains created job" PASS cloud/create-gcloud-list.json "found job ${JOB_ID} in list"
  else
    mv_record create "functional check: list contains created job" FAIL cloud/create-gcloud-list.json "job ${JOB_ID} not found in list"
  fi
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${JOB_RESP}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_MAX_TRIAL_COUNT="$(jq -r '(.spec.maxTrialCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MAX_TRIAL_COUNT}" ]]; then
  mv_expect_jq create "cloud maxTrialCount matches spec" "${JOB_RESP}" '(.maxTrialCount // empty) | tostring' "${WANT_MAX_TRIAL_COUNT}"
fi

WANT_PARALLEL_TRIAL_COUNT="$(jq -r '(.spec.parallelTrialCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_PARALLEL_TRIAL_COUNT}" ]]; then
  mv_expect_jq create "cloud parallelTrialCount matches spec" "${JOB_RESP}" '(.parallelTrialCount // empty) | tostring' "${WANT_PARALLEL_TRIAL_COUNT}"
fi

WANT_MAX_FAILED_TRIAL_COUNT="$(jq -r '(.spec.maxFailedTrialCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MAX_FAILED_TRIAL_COUNT}" ]]; then
  mv_expect_jq create "cloud maxFailedTrialCount matches spec" "${JOB_RESP}" '(.maxFailedTrialCount // empty) | tostring' "${WANT_MAX_FAILED_TRIAL_COUNT}"
fi

# Labels
WANT_LABELS="$(jq -r '.spec.labels // {} | to_entries | sort_by(.key) | from_entries' "${SNAP}")"
GOT_LABELS="$(jq -r '.labels // {} | to_entries | sort_by(.key) | from_entries' "${JOB_RESP}")"
mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" "${JOB_RESP#"${MV_RUN_DIR}"/}"

# StudySpec algorithm
WANT_ALGO="$(jq -r '.spec.studySpec.algorithm // empty' "${SNAP}")"
if [[ -n "${WANT_ALGO}" ]]; then
  mv_expect_jq create "cloud studySpec.algorithm matches spec" "${JOB_RESP}" '.studySpec.algorithm // empty' "${WANT_ALGO}"
fi

# StudySpec metrics
WANT_METRICS="$(jq -r '[.spec.studySpec.metrics[]? | {goal: .goal, metricId: .metricID}] | sort_by(.metricId)' "${SNAP}")"
GOT_METRICS="$(jq -r '[.studySpec.metrics[]? | {goal: .goal, metricId: .metricId}] | sort_by(.metricId)' "${JOB_RESP}")"
mv_expect_eq create "cloud studySpec.metrics match spec" "${WANT_METRICS}" "${GOT_METRICS}" "${JOB_RESP#"${MV_RUN_DIR}"/}"

# StudySpec parameters count
WANT_PARAMS_COUNT="$(jq -r '(.spec.studySpec.parameters // []) | length' "${SNAP}")"
GOT_PARAMS_COUNT="$(jq -r '(.studySpec.parameters // []) | length' "${JOB_RESP}")"
mv_expect_eq create "cloud studySpec.parameters count matches spec" "${WANT_PARAMS_COUNT}" "${GOT_PARAMS_COUNT}" "${JOB_RESP#"${MV_RUN_DIR}"/}"

# TrialJobSpec service account
WANT_SA_REF="$(jq -r '.spec.trialJobSpec.serviceAccountRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_SA_REF}" ]]; then
  EXPECTED_SA="${WANT_SA_REF}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
  mv_expect_jq create "cloud trialJobSpec.serviceAccount matches spec" "${JOB_RESP}" \
    '.trialJobSpec.serviceAccount // empty' "${EXPECTED_SA}"
fi

# TrialJobSpec containerSpec imageUri
WANT_IMAGE="$(jq -r '.spec.trialJobSpec.workerPoolSpecs[0].containerSpec.imageURI // empty' "${SNAP}")"
if [[ -n "${WANT_IMAGE}" ]]; then
  mv_expect_jq create "cloud trialJobSpec container imageUri matches spec" "${JOB_RESP}" \
    '.trialJobSpec.workerPoolSpecs[0].containerSpec.imageUri // empty' "${WANT_IMAGE}"
fi

# EncryptionSpec check (if configured in spec)
WANT_KMS_REF="$(jq -r '.spec.encryptionSpec.kmsKeyRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_KMS_REF}" ]]; then
  EXPECTED_KMS_SUBSTR="${WANT_KMS_REF}"
  CLOUD_KMS="$(jq -r '.encryptionSpec.kmsKeyName // empty' "${JOB_RESP}")"
  if [[ "${CLOUD_KMS}" == *"${EXPECTED_KMS_SUBSTR}"* ]]; then
    mv_record create "cloud encryptionSpec.kmsKeyName matches spec" PASS "${JOB_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_KMS}"
  else
    mv_record create "cloud encryptionSpec.kmsKeyName matches spec" FAIL "${JOB_RESP#"${MV_RUN_DIR}"/}" "want contains ${EXPECTED_KMS_SUBSTR}, got ${CLOUD_KMS}"
  fi
fi

# State info
CLOUD_STATE="$(jq -r '.state // empty' "${JOB_RESP}")"
mv_record create "cloud job state" INFO "${JOB_RESP#"${MV_RUN_DIR}"/}" "${CLOUD_STATE:-<none>}"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformHyperparameterTuningJob "${JOB_K8S}" 300
else
  # AIPlatformHyperparameterTuningJob is an immutable batch job; update is not supported by GCP API / controller.
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (AIPlatformHyperparameterTuningJob is immutable; update is not supported); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
mv_log "steady: waiting 20s to check for flapping or unintended reconciliation"
sleep 20
SNAP="$(mv_snapshot steady AIPlatformHyperparameterTuningJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformHyperparameterTuningJob "${JOB_K8S}" 300
mv_wait_http delete job-gone "${JOB_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-after-delete -- gcloud ai hp-tuning-jobs list \
    --project="${GCP_PROJECT_ID}" --region="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  if jq -e --arg id "${JOB_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json" >/dev/null; then
    mv_record delete "functional check: deleted job no longer in list" PASS cloud/delete-gcloud-list-after-delete.json ""
  else
    mv_record delete "functional check: deleted job no longer in list" FAIL cloud/delete-gcloud-list-after-delete.json "job ${JOB_ID} still present in list"
  fi
fi

# Audit logs: JobService logs CancelHyperparameterTuningJob (during cancellation) and DeleteHyperparameterTuningJob on the job resource.
# CreateHyperparameterTuningJob is logged on the location resource (projects/.../locations/...).
# The controller polls/cancels non-terminal jobs during deletion, emitting CancelHyperparameterTuningJob, then DeleteHyperparameterTuningJob.
# We verify that DeleteHyperparameterTuningJob was called and only expected cancel/delete calls were recorded on this job.
FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"hyperparameterTuningJobs/${JOB_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
mv_cli delete audit-read -- gcloud logging read "${FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-audit-read.txt" "${MV_RUN_DIR}/cloud/delete-audit-job.json"

AUDIT_METHODS="$(jq -r '[.[].protoPayload.methodName | split(".") | last] | join(",")' "${MV_RUN_DIR}/cloud/delete-audit-job.json" 2>/dev/null || echo "")"
if [[ "${AUDIT_METHODS}" == *"DeleteHyperparameterTuningJob"* ]]; then
  # Verify methods are only CancelHyperparameterTuningJob and DeleteHyperparameterTuningJob
  NON_EXPECTED="$(jq -r '[.[].protoPayload.methodName | split(".") | last | select(. != "CancelHyperparameterTuningJob" and . != "DeleteHyperparameterTuningJob")] | length' "${MV_RUN_DIR}/cloud/delete-audit-job.json" 2>/dev/null || echo 0)"
  if [[ "${NON_EXPECTED}" -eq 0 ]]; then
    mv_record delete "audit log write calls on ${JOB_ID}" PASS cloud/delete-audit-job.json "${AUDIT_METHODS}"
  else
    mv_record delete "audit log write calls on ${JOB_ID}" FAIL cloud/delete-audit-job.json "unexpected audit methods present: ${AUDIT_METHODS}"
  fi
else
  mv_record delete "audit log write calls on ${JOB_ID}" INFO cloud/delete-audit-job.json "DeleteHyperparameterTuningJob not yet indexed (${AUDIT_METHODS})"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  if [[ -n "${POLICYMEMBER_K8S}" ]]; then
    mv_delete teardown IAMPolicyMember "${POLICYMEMBER_K8S}" 300
  fi
  if [[ -n "${CRYPTOKEY_K8S}" ]]; then
    mv_delete teardown KMSCryptoKey "${CRYPTOKEY_K8S}" 300
  fi
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
  fi
  if [[ -n "${SA_K8S}" ]]; then
    mv_delete teardown IAMServiceAccount "${SA_K8S}" 300
    mv_wait_http teardown sa-gone "https://iam.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccounts/${SA_K8S}@${GCP_PROJECT_ID}.iam.gserviceaccount.com" 404
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
