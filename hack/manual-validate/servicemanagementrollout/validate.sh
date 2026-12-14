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

# Human-style validation of the ServiceManagementRollout controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/servicemanagementrollout/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the servicemanagementrollout-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list service rollouts and verify active rollout)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/servicemanagement/v1alpha1/servicemanagementrollout/servicemanagementrollout-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ServiceManagementRollout
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

CREATE_SRC="${FIXTURE_DIR}/create.yaml"
DEPS_SRC="${FIXTURE_DIR}/dependencies.yaml"
UPDATE_SRC="${FIXTURE_DIR}/update.yaml"

# Inspect source manifests for resource names
ROLLOUT_K8S_TPL="$(awk '/kind:[[:space:]]*ServiceManagementRollout/{found=1; next} found && /name:/{print $2; exit}' "${CREATE_SRC}" | tr -d "\"'" || true)"
ROLLOUT_K8S="${ROLLOUT_K8S_TPL//\$\{uniqueId\}/${MV_UNIQUE_ID}}"
ROLLOUT_ID="${ROLLOUT_K8S}"

PARENT_SERVICE_TPL="$(awk '/parentRef:/{found=1; next} found && /(name|external):/{print $2; exit}' "${CREATE_SRC}" | tr -d "\"'" | sed -e 's#^services/##' || true)"
SERVICE_NAME="${PARENT_SERVICE_TPL//\$\{uniqueId\}/${MV_UNIQUE_ID}}"
SERVICE_NAME="${SERVICE_NAME//\$\{projectId\}/${GCP_PROJECT_ID}}"

API_BASE="https://servicemanagement.googleapis.com/v1"
SERVICE_URL="${API_BASE}/services/${SERVICE_NAME}"
ROLLOUT_URL="${SERVICE_URL}/rollouts/${ROLLOUT_ID}"
ROLLOUTS_LIST_URL="${SERVICE_URL}/rollouts"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${ROLLOUT_K8S:-}" ]]; then
      mv_kubectl get servicemanagementrollout "${ROLLOUT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ServiceManagementRollout "${ROLLOUT_K8S}" 300
    fi
    for cfg in $(mv_kubectl get servicemanagementservice -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
      mv_delete cleanup ServiceManagementService "${cfg}" 300
    done
    if [[ -n "${SERVICE_NAME:-}" ]]; then
      mv_kubectl get servicemanagementmanagedservice "${SERVICE_NAME}" >/dev/null 2>&1 && \
        mv_delete cleanup ServiceManagementManagedService "${SERVICE_NAME}" 300
    fi
  fi

  if [[ -n "${SERVICE_URL:-}" ]]; then
    local scode
    scode="$(mv_rest cleanup leakcheck-service GET "${SERVICE_URL}")"
    if [[ "${scode}" == "404" || "${scode}" == "403" ]]; then
      mv_record cleanup "no leaked GCP resources (managed service and child rollouts gone)" PASS cloud/cleanup-leakcheck-service.json "HTTP ${scode}"
    else
      mv_record cleanup "no leaked GCP resources (managed service and child rollouts gone)" FAIL cloud/cleanup-leakcheck-service.json \
        "HTTP ${scode}; clean up manually: gcloud endpoints services delete ${SERVICE_NAME}"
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
mv_enable_apis setup servicemanagement.googleapis.com endpoints.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
DEPS=""
CONFIG_NAMES=()
if [[ -f "${DEPS_SRC}" ]]; then
  DEPS="$(mv_render "${DEPS_SRC}" dependencies.yaml)"
  mv_apply deps "${DEPS}"

  # Wait for ServiceManagementManagedService
  mv_wait_ready deps ServiceManagementManagedService "${SERVICE_NAME}" 300
  mv_wait_http deps service "${SERVICE_URL}" 200

  # Wait for all ServiceManagementService configs
  while IFS= read -r cfg_name; do
    [[ -n "${cfg_name}" ]] || continue
    CONFIG_NAMES+=("${cfg_name}")
    mv_wait_ready deps ServiceManagementService "${cfg_name}" 300
    mv_wait_http deps "config-${cfg_name}" "${SERVICE_URL}/configs/${cfg_name}?view=FULL" 200
  done < <(awk '/kind:[[:space:]]*ServiceManagementService/{found=1; next} found && /name:/{print $2; found=0}' "${DEPS}" | tr -d "\"'" || true)

  # Out-of-band gcloud describe on parent service and configs list
  mv_cli deps gcloud-endpoints-services-describe -- gcloud endpoints services describe "${SERVICE_NAME}" --format=json || true
  mv_cli deps gcloud-endpoints-configs-list -- gcloud endpoints configs list --service="${SERVICE_NAME}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${CREATE_SRC}" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create ServiceManagementRollout "${ROLLOUT_K8S}" 300
SNAP="$(mv_snapshot create ServiceManagementRollout "${ROLLOUT_K8S}")"

STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

mv_wait_http create rollout "${ROLLOUT_URL}" 200
CLOUD_ROLLOUT="${MV_RUN_DIR}/cloud/create-rollout.json"

# Check rolloutId
mv_expect_jq create "cloud rolloutId matches spec" "${CLOUD_ROLLOUT}" '.rolloutId' "${ROLLOUT_ID}"

# Check serviceName
mv_expect_jq create "cloud serviceName matches spec parentRef" "${CLOUD_ROLLOUT}" '.serviceName' "${SERVICE_NAME}"

# Check rollout status
CLOUD_STATUS="$(jq -r '.status // empty' "${CLOUD_ROLLOUT}")"
if [[ "${CLOUD_STATUS}" == "SUCCESS" || "${CLOUD_STATUS}" == "2" ]]; then
  mv_record create "cloud rollout status is SUCCESS" PASS cloud/create-rollout.json "status: ${CLOUD_STATUS}"
else
  mv_record create "cloud rollout status is SUCCESS" FAIL cloud/create-rollout.json "status: ${CLOUD_STATUS}"
fi

# Compare each traffic percentage in spec with cloud response
PERCENTAGES_LEN="$(jq -r '(.spec.trafficPercentStrategy.percentages // []) | length' "${SNAP}")"
for ((i=0; i<PERCENTAGES_LEN; i++)); do
  CONFIG_REF="$(jq -r --argjson idx "${i}" '.spec.trafficPercentStrategy.percentages[$idx].serviceConfigRef.name // .spec.trafficPercentStrategy.percentages[$idx].serviceConfigRef.external' "${SNAP}" | sed -e 's#^.*/##')"
  WANT_PCT="$(jq -r --argjson idx "${i}" '.spec.trafficPercentStrategy.percentages[$idx].percentage' "${SNAP}")"
  WANT_PCT_NUM="$(awk -v p="${WANT_PCT}" 'BEGIN { printf "%g", p }')"

  GOT_PCT="$(jq -r --arg cfg "${CONFIG_REF}" '.trafficPercentStrategy.percentages[$cfg] // empty' "${CLOUD_ROLLOUT}")"
  GOT_PCT_NUM="$(awk -v p="${GOT_PCT}" 'BEGIN { printf "%g", p }')"

  mv_expect_eq create "cloud traffic percentage for ${CONFIG_REF} matches spec" "${WANT_PCT_NUM}" "${GOT_PCT_NUM}" cloud/create-rollout.json
done

CLOUD_TOTAL_PCT="$(jq -r '[.trafficPercentStrategy.percentages[]] | add' "${CLOUD_ROLLOUT}")"
mv_expect_eq create "cloud total traffic percentage is 100" "100" "${CLOUD_TOTAL_PCT}" cloud/create-rollout.json

# Functional check: list service rollouts via REST and verify rollout is present and active
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-rollouts GET "${ROLLOUTS_LIST_URL}")"
  mv_expect_http create "REST GET list rollouts" 200 "${LIST_CODE}" cloud/create-list-rollouts.json

  MATCHING_ROLLOUTS="$(jq -r --arg id "${ROLLOUT_ID}" '[.rollouts[]? | select(.rolloutId == $id)] | length' "${MV_RUN_DIR}/cloud/create-list-rollouts.json")"
  if [[ "${MATCHING_ROLLOUTS}" -ge 1 ]]; then
    mv_record create "functional: rollout is listed in service rollouts" PASS cloud/create-list-rollouts.json "found ${MATCHING_ROLLOUTS} matching rollout"
  else
    mv_record create "functional: rollout is listed in service rollouts" FAIL cloud/create-list-rollouts.json "rollout ${ROLLOUT_ID} not found in service rollouts"
  fi
fi

# --- Phase: update (ServiceManagementRollout is immutable in GCP API) ---------
if [[ -f "${UPDATE_SRC}" ]]; then
  UPDATE="$(mv_render "${UPDATE_SRC}" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ServiceManagementRollout "${ROLLOUT_K8S}" 300
  SNAP_UPD="$(mv_snapshot update ServiceManagementRollout "${ROLLOUT_K8S}")"
  mv_wait_http update rollout "${ROLLOUT_URL}" 200
  mv_expect_jq update "k8s generation advanced" "${SNAP_UPD}" '.metadata.generation' "2"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (ServiceManagementRollout is immutable in GCP API); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ServiceManagementRollout "${ROLLOUT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ServiceManagementRollout "${ROLLOUT_K8S}" 300
mv_record delete "ServiceManagementRollout deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Service Management API does not support deleting rollouts. KCC removes finalizer without calling GCP Delete."

# In GCP, the rollout remains accessible via REST GET until the parent service is deleted
del_code="$(mv_rest delete rollout GET "${ROLLOUT_URL}")"
mv_expect_http delete "REST GET rollout responds 200 (rollout retained per GCP lifecycle)" 200 "${del_code}" "cloud/delete-rollout.json"

# Cloud Audit Logs check: only CreateServiceRollout should have been called
mv_expect_audit delete audit-rollout "rollouts/${ROLLOUT_ID}" "CreateServiceRollout"

# --- Phase: dependency teardown ----------------------------------------------
# Delete configs in reverse order
for ((i=${#CONFIG_NAMES[@]}-1; i>=0; i--)); do
  cfg="${CONFIG_NAMES[i]}"
  mv_delete teardown ServiceManagementService "${cfg}" 300
done

# Delete managed service
if [[ -n "${SERVICE_NAME:-}" ]]; then
  mv_delete teardown ServiceManagementManagedService "${SERVICE_NAME}" 300

  # Poll until service is gone in GCP (returns 403 or 404)
  start=$(date +%s)
  svc_code=""
  while :; do
    svc_code="$(mv_rest teardown service-gone GET "${SERVICE_URL}")"
    [[ "${svc_code}" == "403" || "${svc_code}" == "404" ]] && break
    (($(date +%s) - start > 180)) && break
    sleep 5
  done
  if [[ "${svc_code}" == "403" || "${svc_code}" == "404" ]]; then
    mv_record teardown "REST GET service responds 403/404 (service deleted in GCP)" PASS cloud/teardown-service-gone.json "HTTP ${svc_code}"
  else
    mv_record teardown "REST GET service responds 403/404 (service deleted in GCP)" FAIL cloud/teardown-service-gone.json "got HTTP ${svc_code}"
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
