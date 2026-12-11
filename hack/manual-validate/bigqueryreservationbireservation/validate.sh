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

# Human-style validation of the BigQueryReservationBIReservation controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigqueryreservationbireservation/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigqueryreservationbireservation-maximal test fixture)
#   FUNCTIONAL=0     skip the data-level check (query INFORMATION_SCHEMA.BI_CAPACITIES)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigqueryreservation/v1alpha1/bigqueryreservationbireservation/bigqueryreservationbireservation-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryReservationBIReservation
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
BI_RES_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us-west2}"

API_BASE="https://bigqueryreservation.googleapis.com/v1"
PARENT_LOCATION="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
BI_RES_URL="${API_BASE}/${PARENT_LOCATION}/biReservation"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigqueryreservationbireservation "${BI_RES_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryReservationBIReservation "${BI_RES_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      :
    fi
  fi

  # Reset the singleton BI reservation so it leaves no RAM capacity (and no charges) behind in GCP
  mv_rest cleanup reset-bireservation PATCH "${BI_RES_URL}?updateMask=size,preferredTables" '{"size":"0","preferredTables":[]}' >/dev/null 2>&1 || true

  # Leak-check: ensure size is 0/empty and preferredTables is empty on the singleton reservation
  local code
  code="$(mv_rest cleanup leakcheck-bireservation GET "${BI_RES_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leak_size leak_tables
    leak_size="$(jq -r '(.size // "0")' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-bireservation.json" 2>/dev/null || echo "0")"
    leak_tables="$(jq -r '(.preferredTables // []) | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-bireservation.json" 2>/dev/null || echo "0")"
    if [[ "${leak_size}" == "0" && "${leak_tables}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (BI reservation size is 0 and tables cleared)" PASS cloud/cleanup-leakcheck-bireservation.json "size: 0, preferredTables: 0"
    else
      mv_record cleanup "no leaked GCP resources (BI reservation size is 0 and tables cleared)" FAIL cloud/cleanup-leakcheck-bireservation.json \
        "HTTP 200 but reservation still allocated (size: ${leak_size}, preferredTables count: ${leak_tables}); clean up manually: bq update --reservation --location=${LOCATION} --project_id=${GCP_PROJECT_ID} --bi_reservation_size=0"
    fi
  else
    mv_record cleanup "no leaked GCP resources (BI reservation endpoint accessible)" FAIL cloud/cleanup-leakcheck-bireservation.json "HTTP ${code}"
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

# Functional check: query BigQuery INFORMATION_SCHEMA.BI_CAPACITIES as the operator.
# Returns the capacity size configured in this location.
query_bi_capacity_size() {
  local phase="$1" label="$2"
  mv_cli "${phase}" "${label}" -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
    --use_legacy_sql=false --format=json \
    "SELECT size FROM \`region-${LOCATION}\`.INFORMATION_SCHEMA.BI_CAPACITIES" || true
  local rows
  rows="$(grep -m1 '^\[' "${MV_RUN_DIR}/cloud/${phase}-${label}.txt" || true)"
  echo "${rows:-[]}" | jq -r '.[0].size // "0"' 2>/dev/null || echo "0"
}

# ---------------------------------------------------------------------------
# Every API the controller and the out-of-band checks call.
mv_enable_apis setup bigqueryreservation.googleapis.com bigquery.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryReservationBIReservation "${BI_RES_K8S}" 300
SNAP="$(mv_snapshot create BigQueryReservationBIReservation "${BI_RES_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_SIZE="$(jq -r '(.spec.size // 0) | tostring' "${SNAP}")"
WANT_TABLES="$(jq -c '[.spec.preferredTables[]? | {datasetId: .datasetID, projectId: .projectID, tableId: .tableID}] | sort_by(.datasetId)' "${SNAP}")"

mv_wait_http create bi-reservation "${BI_RES_URL}" 200
mv_expect_jq create "cloud size matches spec" "${MV_RUN_DIR}/cloud/create-bi-reservation.json" '(.size // 0) | tostring' "${WANT_SIZE}"

GOT_TABLES="$(jq -c '[.preferredTables[]? | {datasetId: .datasetId, projectId: .projectId, tableId: .tableId}] | sort_by(.datasetId)' "${MV_RUN_DIR}/cloud/create-bi-reservation.json")"
mv_expect_eq create "cloud preferredTables match spec" "${WANT_TABLES}" "${GOT_TABLES}" cloud/create-bi-reservation.json

mv_record create "out-of-band CLI describe" INFO "" "gcloud has no bigquery-reservation describe CLI command; verified via raw REST GET and bq query"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  GOT_CAPACITY="$(query_bi_capacity_size create query-bi-capacity)"
  mv_expect_eq create "functional check: INFORMATION_SCHEMA.BI_CAPACITIES reports spec size" "${WANT_SIZE}" "${GOT_CAPACITY}" cloud/create-query-bi-capacity.txt
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryReservationBIReservation "${BI_RES_K8S}" 300
  SNAP="$(mv_snapshot update BigQueryReservationBIReservation "${BI_RES_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPDATED_SIZE="$(jq -r '(.spec.size // 0) | tostring' "${SNAP}")"
  WANT_UPDATED_TABLES="$(jq -c '[.spec.preferredTables[]? | {datasetId: .datasetID, projectId: .projectID, tableId: .tableID}] | sort_by(.datasetId)' "${SNAP}")"

  mv_wait_http update bi-reservation "${BI_RES_URL}" 200
  mv_expect_jq update "cloud size updated to new spec" "${MV_RUN_DIR}/cloud/update-bi-reservation.json" '(.size // 0) | tostring' "${WANT_UPDATED_SIZE}"

  GOT_UPDATED_TABLES="$(jq -c '[.preferredTables[]? | {datasetId: .datasetId, projectId: .projectId, tableId: .tableId}] | sort_by(.datasetId)' "${MV_RUN_DIR}/cloud/update-bi-reservation.json")"
  mv_expect_eq update "cloud preferredTables updated to new spec" "${WANT_UPDATED_TABLES}" "${GOT_UPDATED_TABLES}" cloud/update-bi-reservation.json

  CREATE_TIME="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/create-bi-reservation.json")"
  UPDATE_TIME="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-bi-reservation.json")"
  mv_record update "updateTime before/after update" INFO cloud/update-bi-reservation.json "${CREATE_TIME} -> ${UPDATE_TIME}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    GOT_UPDATED_CAPACITY="$(query_bi_capacity_size update query-bi-capacity)"
    mv_expect_eq update "functional check: INFORMATION_SCHEMA.BI_CAPACITIES reports updated size" "${WANT_UPDATED_SIZE}" "${GOT_UPDATED_CAPACITY}" cloud/update-query-bi-capacity.txt
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigQueryReservationBIReservation "${BI_RES_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryReservationBIReservation "${BI_RES_K8S}" 300

del_code="$(mv_rest delete bi-reservation GET "${BI_RES_URL}")"
mv_expect_http delete "REST GET biReservation responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-bi-reservation.json"
mv_record delete "BigQueryReservationBIReservation deletion lifecycle in GCP" INFO "cloud/delete-bi-reservation.json" \
  "GCP BigQuery Reservation API does not support deleting BI reservation (singleton resource). KCC removes finalizer without calling GCP Delete."

# Prove GCP received UpdateBiReservation write calls with no spurious writes while steady
EXPECTED_AUDIT="UpdateBiReservation"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateBiReservation,UpdateBiReservation"
fi
mv_expect_audit delete audit-bireservation "locations/${LOCATION}/biReservation" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
