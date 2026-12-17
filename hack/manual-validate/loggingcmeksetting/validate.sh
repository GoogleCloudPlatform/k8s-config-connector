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

# Human-style validation of the LoggingCMEKSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/loggingcmeksetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the loggingcmeksetting-maximal test fixture)
#   FUNCTIONAL=1     run functional check (write and read log entry via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/logging/v1alpha1/loggingcmeksetting/loggingcmeksetting-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init LoggingCMEKSetting
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

API_BASE="https://logging.googleapis.com/v2"
SETTINGS_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/cmekSettings"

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
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get loggingcmeksetting "${SETTING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup LoggingCMEKSetting "${SETTING_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-cmeksettings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    # cmekSettings is a project-level singleton resource in GCP Cloud Logging that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton cmekSettings intact)" PASS cloud/cleanup-leakcheck-cmeksettings.json "HTTP 200 (singleton cmekSettings)"
  else
    mv_record cleanup "no leaked GCP resources (cmekSettings endpoint check)" FAIL cloud/cleanup-leakcheck-cmeksettings.json "HTTP ${code}"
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
# Every API the controller and the out-of-band checks call.
mv_enable_apis setup logging.googleapis.com cloudresourcemanager.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
SETTING_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
SETTING_K8S="${SETTING_K8S:-loggingcmeksetting-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create LoggingCMEKSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create LoggingCMEKSetting "${SETTING_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.serviceAccountID" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.serviceAccountID // "<none>"' "${SNAP}")"

mv_wait_http create cmeksettings "${SETTINGS_URL}" 200

# Compare spec fields to cloud settings
WANT_PROJECT="$(jq -r '.spec.projectRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_PROJECT}" ]]; then
  mv_expect_jq create "cloud cmekSettings name matches projectRef" \
    "${MV_RUN_DIR}/cloud/create-cmeksettings.json" '.name' "projects/${GCP_PROJECT_ID}/cmekSettings"
fi

WANT_KMS_KEY="$(jq -r '.spec.kmsKeyRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_KMS_KEY}" ]]; then
  mv_expect_jq create "cloud kmsKeyName matches spec.kmsKeyRef" \
    "${MV_RUN_DIR}/cloud/create-cmeksettings.json" '.kmsKeyName' "${WANT_KMS_KEY}"
fi

# Verify cloud serviceAccountId is populated matching logging SA format
mv_expect_jq create "cloud serviceAccountId matches project logging service account" \
  "${MV_RUN_DIR}/cloud/create-cmeksettings.json" '.serviceAccountId' "service-${GCP_PROJECT_NUMBER}@gcp-sa-logging.iam.gserviceaccount.com"

# Check CLI describe
mv_cli create gcloud-settings-describe -- gcloud logging settings describe --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.json"
mv_expect_jq create "gcloud describe loggingServiceAccountId matches project" \
  "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.json" '.loggingServiceAccountId' "service-${GCP_PROJECT_NUMBER}@gcp-sa-logging.iam.gserviceaccount.com"

# Functional check: prove Cloud Logging log routing works for the project
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LOG_NAME="mv-validation-${MV_UNIQUE_ID}"
  mv_cli create functional-write-log -- gcloud logging write "${LOG_NAME}" "Logging CMEK setting validation probe" --project="${GCP_PROJECT_ID}" --severity=NOTICE
  mv_record create "functional check: gcloud logging write succeeds" PASS cloud/create-functional-write-log.txt "exit code 0"

  READ_OK="false"
  for i in $(seq 1 12); do
    mv_cli create "functional-read-log-${i}" -- gcloud logging read "logName=projects/${GCP_PROJECT_ID}/logs/${LOG_NAME}" --limit=1 --format=json --project="${GCP_PROJECT_ID}" || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-functional-read-log-${i}.txt" "${MV_RUN_DIR}/cloud/create-functional-read-log.json"
    PAYLOAD="$(jq -r '.[0].textPayload // empty' "${MV_RUN_DIR}/cloud/create-functional-read-log.json" 2>/dev/null || true)"
    if [[ "${PAYLOAD}" == "Logging CMEK setting validation probe" ]]; then
      READ_OK="true"
      break
    fi
    sleep 2
  done
  mv_expect_eq create "functional check: log entry received by Cloud Logging" "true" "${READ_OK}" cloud/create-functional-read-log.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update LoggingCMEKSetting "${SETTING_K8S}" 300
  SNAP_UPD="$(mv_snapshot update LoggingCMEKSetting "${SETTING_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update cmeksettings "${SETTINGS_URL}" 200

  WANT_KMS_KEY_UPD="$(jq -r '.spec.kmsKeyRef.external // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_KMS_KEY_UPD}" ]]; then
    mv_expect_jq update "cloud kmsKeyName matches updated spec" \
      "${MV_RUN_DIR}/cloud/update-cmeksettings.json" '.kmsKeyName' "${WANT_KMS_KEY_UPD}"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture (singleton settings on project; kmsKeyRef is org-scoped in GCP Logging API)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady LoggingCMEKSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete LoggingCMEKSetting "${SETTING_K8S}" 300
mv_record delete "LoggingCMEKSetting deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Cloud Logging API does not support deleting cmekSettings (singleton resource). KCC removes finalizer without calling GCP Delete."

# In GCP, cmekSettings remains accessible as a singleton
del_code="$(mv_rest delete cmeksettings GET "${SETTINGS_URL}")"
mv_expect_http delete "REST GET cmekSettings responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-cmeksettings.json"

EXPECTED_AUDIT=""
if [[ -n "${WANT_KMS_KEY:-}" ]]; then
  EXPECTED_AUDIT="UpdateCmekSettings"
fi
mv_expect_audit delete audit-cmeksettings "cmekSettings" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
