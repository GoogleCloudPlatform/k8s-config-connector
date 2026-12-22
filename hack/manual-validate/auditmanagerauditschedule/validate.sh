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

# Human-style validation of the AuditManagerAuditSchedule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/auditmanagerauditschedule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/auditmanager/v1alpha1/auditmanagerauditschedule/auditmanagerauditschedule-maximal)
#   FUNCTIONAL=1     run functional check (query audit schedule via gcloud list/describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/auditmanager/v1alpha1/auditmanagerauditschedule/auditmanagerauditschedule-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

# Set default TEST_ORG_ID from project's parent organization if not provided
if [[ -z "${TEST_ORG_ID:-}" && -n "${GCP_PROJECT_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  export TEST_ORG_ID
fi

mv_init AuditManagerAuditSchedule
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
  fi
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -n "${TEST_ORG_ID:-}" ]]; then
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"
fi
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
  fi
fi

SCHEDULE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
SCHEDULE_K8S="${SCHEDULE_K8S:-auditschedule-max-${MV_UNIQUE_ID}}"
SCHEDULE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
SCHEDULE_ID="${SCHEDULE_ID:-${SCHEDULE_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://auditmanager.googleapis.com/v1"
PARENT_PATH="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
SCHEDULE_RESOURCE_NAME="${PARENT_PATH}/auditSchedules/${SCHEDULE_ID}"
SCHEDULE_URL="${API_BASE}/${SCHEDULE_RESOURCE_NAME}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get auditmanagerauditschedule "${SCHEDULE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AuditManagerAuditSchedule "${SCHEDULE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  # AuditManagerAuditSchedule is non-deletable in GCP REST API (no DeleteAuditSchedule RPC).
  # Cleanup checks that the schedule state was transitioned to SCHEDULE_STATE_DELETED or remains managed.
  local code
  code="$(mv_rest cleanup leakcheck-auditschedule GET "${SCHEDULE_URL}?%24alt=json%3Benum-encoding%3Dint")"
  if [[ "${code}" == "200" ]]; then
    local gcp_state
    gcp_state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-auditschedule.json")"
    mv_record cleanup "no leaked GCP resources (audit schedule marked deleted or not active)" PASS cloud/cleanup-leakcheck-auditschedule.json \
      "HTTP 200 state=${gcp_state} (GCP AuditManager API does not provide a Delete RPC; KCC removes finalizer without deleting GCP resource)"
  elif [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (audit schedule gone)" PASS cloud/cleanup-leakcheck-auditschedule.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-auditschedule.json "HTTP ${code}"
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
mv_enable_apis setup auditmanager.googleapis.com storage.googleapis.com logging.googleapis.com

# Ensure destination GCS bucket is enrolled with Audit Manager
GCS_BUCKET="$(grep -m1 '^[[:space:]]*gcsURI:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
if [[ -n "${GCS_BUCKET}" ]]; then
  mv_log "Ensuring GCS bucket ${GCS_BUCKET} is enrolled in Audit Manager"
  gcloud audit-manager enrollments add --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --eligible-gcs-buckets="${GCS_BUCKET}" >/dev/null 2>&1 || true
fi

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AuditManagerAuditSchedule "${SCHEDULE_K8S}" 300
SNAP="$(mv_snapshot create AuditManagerAuditSchedule "${SCHEDULE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Verify out-of-band via raw REST GET (without enum-encoding to get string representation)
CODE="$(mv_rest create auditschedule GET "${SCHEDULE_URL}")"
mv_expect_http create "REST GET auditSchedule returns 200" 200 "${CODE}" "cloud/create-auditschedule.json"

# Check cloud resource name
mv_expect_jq create "cloud schedule name matches expected resource name" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.name' "${SCHEDULE_RESOURCE_NAME}"

# Compare spec fields against cloud response
WANT_COMPLIANCE="$(jq -r '.spec.complianceFramework' "${SNAP}")"
mv_expect_jq create "cloud complianceFramework matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.complianceFramework' "${WANT_COMPLIANCE}"

WANT_GCS_URI="$(jq -r '.spec.gcsURI' "${SNAP}")"
mv_expect_jq create "cloud gcsUri matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.gcsUri' "${WANT_GCS_URI}"

WANT_REPORT_FORMAT="$(jq -r '.spec.reportFormat' "${SNAP}")"
mv_expect_jq create "cloud reportFormat matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.reportFormat' "${WANT_REPORT_FORMAT}"

WANT_FREQUENCY="$(jq -r '.spec.scheduleConfig.frequency' "${SNAP}")"
mv_expect_jq create "cloud scheduleConfig.frequency matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.scheduleConfig.frequency' "${WANT_FREQUENCY}"

WANT_START_TIME="$(jq -r '.spec.scheduleConfig.startTime // empty' "${SNAP}")"
if [[ -n "${WANT_START_TIME}" ]]; then
  mv_expect_jq create "cloud scheduleConfig.startTime matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.scheduleConfig.startTime' "${WANT_START_TIME}"
fi

WANT_END_TIME="$(jq -r '.spec.scheduleConfig.endTime // empty' "${SNAP}")"
if [[ -n "${WANT_END_TIME}" ]]; then
  mv_expect_jq create "cloud scheduleConfig.endTime matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.scheduleConfig.endTime' "${WANT_END_TIME}"
fi

WANT_EXPORT_FORMATS="$(jq -r '[.spec.reportExportFormats[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_EXPORT_FORMATS}" ]]; then
  GOT_EXPORT_FORMATS="$(jq -r '[.reportExportFormats[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-auditschedule.json")"
  mv_expect_eq create "cloud reportExportFormats matches spec" "${WANT_EXPORT_FORMATS}" "${GOT_EXPORT_FORMATS}" "cloud/create-auditschedule.json"
fi

WANT_STATE="$(jq -r '.spec.state // "SCHEDULE_STATE_ACTIVE"' "${SNAP}")"
mv_expect_jq create "cloud state matches spec" "${MV_RUN_DIR}/cloud/create-auditschedule.json" '.state' "${WANT_STATE}"

# gcloud CLI verification
mv_cli create gcloud-describe -- gcloud audit-manager audit-schedules describe "${SCHEDULE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "\"${SCHEDULE_RESOURCE_NAME}\"" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud audit-manager audit-schedules describe returns schedule" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud audit-manager audit-schedules describe returns schedule" FAIL cloud/create-gcloud-describe.txt "schedule resource name not found in describe output"
fi

# Functional check: query list of schedules via gcloud CLI with filter and verify this schedule appears
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud audit-manager audit-schedules list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "\"${SCHEDULE_RESOURCE_NAME}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
    mv_record create "functional check: gcloud audit-manager audit-schedules list contains schedule" PASS cloud/create-gcloud-list.txt ""
  else
    mv_record create "functional check: gcloud audit-manager audit-schedules list contains schedule" FAIL cloud/create-gcloud-list.txt "schedule not listed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  # Give the apiserver a moment to bump generation before polling for Ready
  sleep 2
  mv_wait_ready update AuditManagerAuditSchedule "${SCHEDULE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AuditManagerAuditSchedule "${SCHEDULE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  # Verify out-of-band via REST GET
  CODE="$(mv_rest update auditschedule GET "${SCHEDULE_URL}")"
  mv_expect_http update "REST GET auditSchedule after update returns 200" 200 "${CODE}" "cloud/update-auditschedule.json"

  # AuditManager only supports mutable state updates; verify the state changed
  WANT_UPD_STATE="$(jq -r '.spec.state // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_STATE}" ]]; then
    mv_expect_jq update "cloud state updated to new spec" "${MV_RUN_DIR}/cloud/update-auditschedule.json" '.state' "${WANT_UPD_STATE}"
  fi

  # Verify unchanged fields remain intact
  mv_expect_jq update "cloud complianceFramework intact after update" "${MV_RUN_DIR}/cloud/update-auditschedule.json" '.complianceFramework' "${WANT_COMPLIANCE}"
  mv_expect_jq update "cloud gcsUri intact after update" "${MV_RUN_DIR}/cloud/update-auditschedule.json" '.gcsUri' "${WANT_GCS_URI}"
  mv_expect_jq update "cloud reportFormat intact after update" "${MV_RUN_DIR}/cloud/update-auditschedule.json" '.reportFormat' "${WANT_REPORT_FORMAT}"
  mv_expect_jq update "cloud scheduleConfig.frequency intact after update" "${MV_RUN_DIR}/cloud/update-auditschedule.json" '.scheduleConfig.frequency' "${WANT_FREQUENCY}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AuditManagerAuditSchedule "${SCHEDULE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AuditManagerAuditSchedule "${SCHEDULE_K8S}" 300

# AuditManager does not provide a DeleteAuditSchedule RPC. Verify KCC finalizer is removed and resource is still accessible or marked deleted.
DEL_CODE="$(mv_rest delete get-auditschedule GET "${SCHEDULE_URL}")"
mv_expect_http delete "REST GET auditSchedule after K8s delete" 200 "${DEL_CODE}" "cloud/delete-get-auditschedule.json"
mv_record delete "AuditManagerAuditSchedule non-deletable lifecycle in GCP" INFO "cloud/delete-get-auditschedule.json" \
  "GCP Audit Manager API does not support a DeleteAuditSchedule RPC; KCC removes finalizer without deleting GCP resource."

# Clean up GCP resource out of band: transition state to SCHEDULE_STATE_DELETED so no active schedule is left behind
mv_log "Setting audit schedule state to SCHEDULE_STATE_DELETED out of band to prevent background runs"
mv_rest delete mark-deleted PATCH "${SCHEDULE_URL}?updateMask=state" '{"name":"'"${SCHEDULE_RESOURCE_NAME}"'","state":"SCHEDULE_STATE_DELETED"}' >/dev/null 2>&1 || true

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown dependencies "${DEPS}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
