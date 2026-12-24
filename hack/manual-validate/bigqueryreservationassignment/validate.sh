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

# Human-style validation of the BigQueryReservationAssignment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigqueryreservationassignment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigqueryreservationassignmentschedulingpolicy test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigqueryreservation/v1beta1/bigqueryreservationassignment/bigqueryreservationassignmentschedulingpolicy"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init BigQueryReservationAssignment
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
RESERVATION_K8S=""
RESERVATION_ID=""
LOCATION="us-west2"
if [[ -n "${DEPS}" ]]; then
  RESERVATION_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}')"
  RESERVATION_RES_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  RESERVATION_ID="${RESERVATION_RES_ID:-${RESERVATION_K8S}}"
  LOC="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  [[ -n "${LOC}" ]] && LOCATION="${LOC}"
fi

ASSIGNMENT_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
ASSIGNMENT_RES_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ASSIGNMENT_ID="${ASSIGNMENT_RES_ID:-${ASSIGNMENT_K8S}}"

API_BASE="https://bigqueryreservation.googleapis.com/v1"
PARENT_RESERVATION="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/reservations/${RESERVATION_ID}"
RESERVATION_URL="${API_BASE}/${PARENT_RESERVATION}"
ASSIGNMENTS_URL="${RESERVATION_URL}/assignments"
EXPECTED_ASSIGNMENT_NAME="${PARENT_RESERVATION}/assignments/${ASSIGNMENT_ID}"

# Polls until the assignment appears in the reservation assignments list.
# Saves the matched assignment JSON to ${MV_RUN_DIR}/cloud/${phase}-assignment.json.
mv_wait_assignment_in_list() {
  local phase="$1" label="$2" timeout="${3:-120}" start code found
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${ASSIGNMENTS_URL}")"
    if [[ "${code}" == "200" ]]; then
      found="$(jq -r --arg name "${EXPECTED_ASSIGNMENT_NAME}" \
        '[.assignments[]? | select(.name == $name)][0].name // empty' \
        "${MV_RUN_DIR}/cloud/${phase}-${label}.json" 2>/dev/null || true)"
      if [[ -n "${found}" ]]; then
        break
      fi
    fi
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
  if [[ -n "${found}" ]]; then
    mv_record "${phase}" "REST list assignments contains assignment" PASS "cloud/${phase}-${label}.json" "found ${EXPECTED_ASSIGNMENT_NAME}"
    jq --arg name "${EXPECTED_ASSIGNMENT_NAME}" \
      '[.assignments[]? | select(.name == $name)][0]' \
      "${MV_RUN_DIR}/cloud/${phase}-${label}.json" >"${MV_RUN_DIR}/cloud/${phase}-assignment.json"
    return 0
  else
    mv_record "${phase}" "REST list assignments contains assignment" FAIL "cloud/${phase}-${label}.json" "assignment not found in list after ${timeout}s"
    return 1
  fi
}

# Polls until the assignment is no longer present in the reservation assignments list.
mv_wait_assignment_absent() {
  local phase="$1" label="$2" timeout="${3:-120}" start code found
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${ASSIGNMENTS_URL}")"
    if [[ "${code}" == "200" || "${code}" == "404" ]]; then
      found="$(jq -r --arg name "${EXPECTED_ASSIGNMENT_NAME}" \
        '[.assignments[]? | select(.name == $name)][0].name // empty' \
        "${MV_RUN_DIR}/cloud/${phase}-${label}.json" 2>/dev/null || true)"
      if [[ -z "${found}" ]]; then
        break
      fi
    fi
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
  if [[ -z "${found}" ]]; then
    mv_record "${phase}" "REST list assignments no longer contains assignment" PASS "cloud/${phase}-${label}.json" "assignment absent from list"
    return 0
  else
    mv_record "${phase}" "REST list assignments no longer contains assignment" FAIL "cloud/${phase}-${label}.json" "assignment still present after ${timeout}s"
    return 1
  fi
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigqueryreservationassignment "${ASSIGNMENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BigQueryReservationAssignment "${ASSIGNMENT_K8S}" 300
    if [[ -n "${DEPS}" && -n "${RESERVATION_K8S}" ]]; then
      mv_kubectl get bigqueryreservationreservation "${RESERVATION_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup BigQueryReservationReservation "${RESERVATION_K8S}" 300
    fi
  fi

  local code found
  code="$(mv_rest cleanup leakcheck-list GET "${ASSIGNMENTS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP assignment (parent reservation gone)" PASS cloud/cleanup-leakcheck-list.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    found="$(jq -r --arg name "${EXPECTED_ASSIGNMENT_NAME}" \
      '[.assignments[]? | select(.name == $name)][0].name // empty' \
      "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || true)"
    if [[ -z "${found}" ]]; then
      mv_record cleanup "no leaked GCP assignment (absent from list)" PASS cloud/cleanup-leakcheck-list.json "assignment not found"
    else
      mv_record cleanup "no leaked GCP assignment" FAIL cloud/cleanup-leakcheck-list.json \
        "leaked assignment ${EXPECTED_ASSIGNMENT_NAME}; clean up manually: bq rm --reservation_assignment --project_id=${GCP_PROJECT_ID} --location=${LOCATION} ${ASSIGNMENT_ID}"
    fi
  else
    mv_record cleanup "no leaked GCP assignment" FAIL cloud/cleanup-leakcheck-list.json "could not verify (HTTP ${code})"
  fi

  if [[ -n "${RESERVATION_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-reservation GET "${RESERVATION_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP reservation" PASS cloud/cleanup-leakcheck-reservation.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP reservation" FAIL cloud/cleanup-leakcheck-reservation.json \
        "HTTP ${code}; clean up manually: bq rm --reservation --project_id=${GCP_PROJECT_ID} --location=${LOCATION} ${RESERVATION_ID}"
    fi
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  exit "${rc}"
}
trap cleanup EXIT

# Enable service APIs needed for BigQuery Reservation and audit logging
mv_enable_apis setup bigqueryreservation.googleapis.com bigquery.googleapis.com logging.googleapis.com

# Start local envtest + manager
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BigQueryReservationReservation "${RESERVATION_K8S}" 300
  mv_wait_http deps reservation "${RESERVATION_URL}" 200 60
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryReservationAssignment "${ASSIGNMENT_K8S}" 300

# Wait for assignment to appear in the reservation assignments list
mv_wait_assignment_in_list create list-assignments 120

# Snapshot applied KCC object to verify cloud values against spec
SNAP="$(mv_snapshot create BigQueryReservationAssignment "${ASSIGNMENT_K8S}")"

# Verify assignment name
mv_expect_jq create "cloud assignment name matches expected" \
  "${MV_RUN_DIR}/cloud/create-assignment.json" '.name' "${EXPECTED_ASSIGNMENT_NAME}"

# Verify assignee matches spec
WANT_ASSIGNEE_PROJECT="$(jq -r '.spec.assignee.projectRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_ASSIGNEE_PROJECT}" ]]; then
  EXPECTED_ASSIGNEE="projects/${WANT_ASSIGNEE_PROJECT}"
  mv_expect_jq create "cloud assignee matches spec" \
    "${MV_RUN_DIR}/cloud/create-assignment.json" '.assignee' "${EXPECTED_ASSIGNEE}"
fi

# Verify schedulingPolicy fields if present in spec
WANT_CONCURRENCY="$(jq -r '(.spec.schedulingPolicy.concurrency // empty | tostring)' "${SNAP}")"
if [[ -n "${WANT_CONCURRENCY}" ]]; then
  GOT_CONCURRENCY="$(jq -r '(.schedulingPolicy.concurrency // empty | tostring)' "${MV_RUN_DIR}/cloud/create-assignment.json")"
  mv_expect_eq create "cloud schedulingPolicy.concurrency matches spec" \
    "${WANT_CONCURRENCY}" "${GOT_CONCURRENCY}" cloud/create-assignment.json
fi

WANT_MAX_SLOTS="$(jq -r '(.spec.schedulingPolicy.maxSlots // empty | tostring)' "${SNAP}")"
if [[ -n "${WANT_MAX_SLOTS}" ]]; then
  GOT_MAX_SLOTS="$(jq -r '(.schedulingPolicy.maxSlots // empty | tostring)' "${MV_RUN_DIR}/cloud/create-assignment.json")"
  mv_expect_eq create "cloud schedulingPolicy.maxSlots matches spec" \
    "${WANT_MAX_SLOTS}" "${GOT_MAX_SLOTS}" cloud/create-assignment.json
fi

# Verify jobType if present in spec
WANT_JOB_TYPE="$(jq -r '.spec.jobType // empty' "${SNAP}")"
if [[ -n "${WANT_JOB_TYPE}" ]]; then
  mv_expect_jq create "cloud jobType matches spec" \
    "${MV_RUN_DIR}/cloud/create-assignment.json" '.jobType' "${WANT_JOB_TYPE}"
fi

# Verify assignment state is ACTIVE (or 2)
GOT_STATE="$(jq -r '(.state // empty | tostring)' "${MV_RUN_DIR}/cloud/create-assignment.json")"
if [[ "${GOT_STATE}" == "ACTIVE" || "${GOT_STATE}" == "2" ]]; then
  mv_record create "cloud state is ACTIVE" PASS cloud/create-assignment.json "state: ${GOT_STATE}"
else
  mv_record create "cloud state is ACTIVE" FAIL cloud/create-assignment.json "want ACTIVE or 2, got ${GOT_STATE}"
fi

# Out-of-band CLI check via bq
mv_cli create bq-list-assignments -- bq ls --reservation_assignment --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" "${RESERVATION_ID}" || true
if grep -q "${ASSIGNMENT_ID}" "${MV_RUN_DIR}/cloud/create-bq-list-assignments.txt"; then
  mv_record create "bq ls lists assignment" PASS cloud/create-bq-list-assignments.txt "found ${ASSIGNMENT_ID}"
else
  mv_record create "bq CLI surface" INFO cloud/create-bq-list-assignments.txt \
    "bq ls does not show assignment or lacks permission; out-of-band REST verification used"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update BigQueryReservationAssignment "${ASSIGNMENT_K8S}" 300

  SNAP_UPD="$(mv_snapshot update BigQueryReservationAssignment "${ASSIGNMENT_K8S}")"

  UPD_CONCURRENCY="$(jq -r '(.spec.schedulingPolicy.concurrency // empty | tostring)' "${SNAP_UPD}")"
  UPD_MAX_SLOTS="$(jq -r '(.spec.schedulingPolicy.maxSlots // empty | tostring)' "${SNAP_UPD}")"

  # Poll cloud until the updated scheduling policy values are observed
  start=$(date +%s)
  while :; do
    mv_rest update list-assignments GET "${ASSIGNMENTS_URL}" >/dev/null
    jq --arg name "${EXPECTED_ASSIGNMENT_NAME}" \
      '[.assignments[]? | select(.name == $name)][0]' \
      "${MV_RUN_DIR}/cloud/update-list-assignments.json" >"${MV_RUN_DIR}/cloud/update-assignment.json"
    cur_c="$(jq -r '(.schedulingPolicy.concurrency // empty | tostring)' "${MV_RUN_DIR}/cloud/update-assignment.json")"
    cur_m="$(jq -r '(.schedulingPolicy.maxSlots // empty | tostring)' "${MV_RUN_DIR}/cloud/update-assignment.json")"
    if [[ -n "${UPD_CONCURRENCY}" && "${cur_c}" == "${UPD_CONCURRENCY}" ]] && \
       [[ -n "${UPD_MAX_SLOTS}" && "${cur_m}" == "${UPD_MAX_SLOTS}" ]]; then
      break
    fi
    (($(date +%s) - start > 120)) && break
    sleep 5
  done

  if [[ -n "${UPD_CONCURRENCY}" ]]; then
    GOT_UPD_CONCURRENCY="$(jq -r '(.schedulingPolicy.concurrency // empty | tostring)' "${MV_RUN_DIR}/cloud/update-assignment.json")"
    mv_expect_eq update "cloud schedulingPolicy.concurrency updated" \
      "${UPD_CONCURRENCY}" "${GOT_UPD_CONCURRENCY}" cloud/update-assignment.json
  fi

  if [[ -n "${UPD_MAX_SLOTS}" ]]; then
    GOT_UPD_MAX_SLOTS="$(jq -r '(.schedulingPolicy.maxSlots // empty | tostring)' "${MV_RUN_DIR}/cloud/update-assignment.json")"
    mv_expect_eq update "cloud schedulingPolicy.maxSlots updated" \
      "${UPD_MAX_SLOTS}" "${GOT_UPD_MAX_SLOTS}" cloud/update-assignment.json
  fi

  # Verify unchanged fields intact
  if [[ -n "${EXPECTED_ASSIGNEE:-}" ]]; then
    mv_expect_jq update "cloud assignee unchanged" \
      "${MV_RUN_DIR}/cloud/update-assignment.json" '.assignee' "${EXPECTED_ASSIGNEE}"
  fi
  if [[ -n "${WANT_JOB_TYPE:-}" ]]; then
    mv_expect_jq update "cloud jobType unchanged" \
      "${MV_RUN_DIR}/cloud/update-assignment.json" '.jobType' "${WANT_JOB_TYPE}"
  fi
  mv_expect_jq update "cloud assignment name unchanged (in-place update)" \
    "${MV_RUN_DIR}/cloud/update-assignment.json" '.name' "${EXPECTED_ASSIGNMENT_NAME}"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady BigQueryReservationAssignment "${ASSIGNMENT_K8S}")"
mv_expect_jq steady "k8s condition Ready is True" "${SNAP_STEADY}" \
  '.status.conditions[]? | select(.type=="Ready") | .status' "True"
mv_expect_jq steady "k8s condition reason is UpToDate" "${SNAP_STEADY}" \
  '.status.conditions[]? | select(.type=="Ready") | .reason' "UpToDate"
mv_expect_jq steady "k8s observedGeneration equals generation" "${SNAP_STEADY}" \
  '[(.status.observedGeneration // 0) == .metadata.generation] | .[0] | tostring' "true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryReservationAssignment "${ASSIGNMENT_K8S}" 300
mv_wait_assignment_absent delete check-deleted 120

# Audit log check: verify admin activity write calls
EXPECTED_AUDIT="CreateAssignment,DeleteAssignment"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateAssignment,UpdateAssignment,DeleteAssignment"
fi
mv_expect_audit delete audit-assignment \
  "reservations/${RESERVATION_ID}/assignments/${ASSIGNMENT_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" && -n "${RESERVATION_K8S}" ]]; then
  mv_delete teardown BigQueryReservationReservation "${RESERVATION_K8S}" 300
  mv_wait_http teardown reservation-gone "${RESERVATION_URL}" 404 120
fi

# Manager log check: no panics or data races
if grep -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log \
    "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi

# Final report
mv_report
