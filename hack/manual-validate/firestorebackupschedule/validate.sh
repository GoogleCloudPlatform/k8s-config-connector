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

# Human-style validation of the FirestoreBackupSchedule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/firestorebackupschedule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/firestore/v1alpha1/firestorebackupschedule/firestorebackupschedule-maximal)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/firestore/v1alpha1/firestorebackupschedule/firestorebackupschedule-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init FirestoreBackupSchedule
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

# Audit check for FirestoreBackupSchedule:
# On CreateBackupSchedule, GCP logs protoPayload.resourceName as "projects/.../databases/...".
# On Update and Delete, GCP logs protoPayload.resourceName as "projects/.../databases/.../backupSchedules/${SCHEDULE_ID}".
# So we query for the schedule resource or the CreateBackupSchedule call on the database.
expect_backupschedule_audit() {
  local phase="$1" label="$2" schedule_id="$3" db_id="$4" want="$5" timeout="${6:-120}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND (protoPayload.resourceName:\"backupSchedules/${schedule_id}\" OR (protoPayload.methodName=\"google.firestore.admin.v1.FirestoreAdmin.CreateBackupSchedule\" AND protoPayload.resourceName:\"databases/${db_id}\")) AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 10
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${schedule_id}" "${want}" "${got}" "${out}"
}

# Delete a resource while logging progress periodically to keep output alive
delete_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-300}"
  (
    while :; do
      sleep 15
      echo "[progress] deleting ${kind}/${name}..."
    done
  ) &
  local progress_pid=$!
  local rc=0
  mv_delete "${phase}" "${kind}" "${name}" "${timeout}" || rc=$?
  kill "${progress_pid}" 2>/dev/null || true
  wait "${progress_pid}" 2>/dev/null || true
  return ${rc}
}
DB_K8S="$(grep -A 10 'kind:[[:space:]]*FirestoreDatabase' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
DB_ID="$(grep -A 10 'kind:[[:space:]]*FirestoreDatabase' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
if [[ -z "${DB_ID:-}" ]]; then
  DB_ID="${DB_K8S}"
fi

BS_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
ORIGINAL_BS_K8S="${BS_K8S}"

API_BASE="https://firestore.googleapis.com/v1"
DB_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/databases/${DB_ID}"
SCHEDULES_URL="${DB_URL}/backupSchedules"

SCHEDULE_ID=""
SCHEDULE_URL=""
ACQUIRE_K8S=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    for bs in "${BS_K8S}" "${ACQUIRE_K8S:-}"; do
      if [[ -n "${bs}" ]]; then
        mv_kubectl get firestorebackupschedule "${bs}" >/dev/null 2>&1 && mv_delete cleanup FirestoreBackupSchedule "${bs}" 300
      fi
    done
    if [[ -n "${DB_K8S}" ]]; then
      mv_kubectl get firestoredatabase "${DB_K8S}" >/dev/null 2>&1 && mv_delete cleanup FirestoreDatabase "${DB_K8S}" 300
    fi
  fi

  # Leak check backup schedule in GCP via REST
  if [[ -n "${SCHEDULE_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-schedule GET "${SCHEDULE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked backup schedule in GCP" PASS cloud/cleanup-leakcheck-schedule.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked backup schedule in GCP" FAIL cloud/cleanup-leakcheck-schedule.json \
        "could not verify (HTTP ${code}); check manually: gcloud firestore backups schedules describe --database=${DB_ID} --backup-schedule=${SCHEDULE_ID}"
    else
      mv_record cleanup "no leaked backup schedule in GCP" FAIL cloud/cleanup-leakcheck-schedule.json \
        "HTTP ${code}; clean up manually: gcloud firestore backups schedules delete --database=${DB_ID} --backup-schedule=${SCHEDULE_ID} --quiet"
    fi
  fi

  # Leak check database in GCP via REST
  if [[ -n "${DB_ID}" ]]; then
    local db_code
    db_code="$(mv_rest cleanup leakcheck-database GET "${DB_URL}")"
    if [[ "${db_code}" == "404" ]]; then
      mv_record cleanup "no leaked database in GCP" PASS cloud/cleanup-leakcheck-database.json "HTTP 404"
    elif [[ "${db_code}" != "200" ]]; then
      mv_record cleanup "no leaked database in GCP" FAIL cloud/cleanup-leakcheck-database.json \
        "could not verify (HTTP ${db_code}); check manually: gcloud firestore databases describe --database=${DB_ID}"
    else
      mv_record cleanup "no leaked database in GCP" FAIL cloud/cleanup-leakcheck-database.json \
        "HTTP ${db_code}; clean up manually: gcloud firestore databases delete --database=${DB_ID} --quiet"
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
# Every API the controller, dependencies, and out-of-band checks call.
mv_enable_apis setup firestore.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps FirestoreDatabase "${DB_K8S}" 300
  mv_wait_http deps database "${DB_URL}" 200
  mv_cli deps gcloud-describe-database -- gcloud firestore databases describe --database="${DB_ID}" --format=json || true
  if grep -q "${DB_ID}" "${MV_RUN_DIR}/cloud/deps-gcloud-describe-database.txt"; then
    mv_record deps "gcloud describe database returned correct database" PASS cloud/deps-gcloud-describe-database.txt ""
  else
    mv_record deps "gcloud describe database returned correct database" FAIL cloud/deps-gcloud-describe-database.txt "database not found"
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create FirestoreBackupSchedule "${BS_K8S}" 300
SNAP="$(mv_snapshot create FirestoreBackupSchedule "${BS_K8S}")"

# Find schedule via out-of-band list
mv_wait_http create list-schedules "${SCHEDULES_URL}" 200
SCHEDULE_NAME="$(jq -r '.backupSchedules[0].name // empty' "${MV_RUN_DIR}/cloud/create-list-schedules.json")"
if [[ -z "${SCHEDULE_NAME}" ]]; then
  mv_record create "found created schedule via out-of-band list" FAIL cloud/create-list-schedules.json "no backup schedule in database ${DB_ID}"
  exit 1
fi
mv_record create "found created schedule via out-of-band list" PASS cloud/create-list-schedules.json "${SCHEDULE_NAME}"
SCHEDULE_ID="${SCHEDULE_NAME##*/}"
SCHEDULE_URL="${API_BASE}/${SCHEDULE_NAME}"

# Direct REST GET on the single schedule
mv_wait_http create schedule "${SCHEDULE_URL}" 200

# Compare EVERY spec field against the cloud value
# 1. retention
WANT_RETENTION="$(jq -r '.spec.retention // empty' "${SNAP}")"
if [[ -n "${WANT_RETENTION}" ]]; then
  mv_expect_jq create "cloud retention matches spec" "${MV_RUN_DIR}/cloud/create-schedule.json" '.retention' "${WANT_RETENTION}"
fi

# 2. recurrence (weeklyRecurrence / dailyRecurrence)
WANT_WEEKLY_DAY="$(jq -r '.spec.weeklyRecurrence.day // empty' "${SNAP}")"
if [[ -n "${WANT_WEEKLY_DAY}" ]]; then
  mv_expect_jq create "cloud weeklyRecurrence.day matches spec" "${MV_RUN_DIR}/cloud/create-schedule.json" '.weeklyRecurrence.day' "${WANT_WEEKLY_DAY}"
fi

WANT_DAILY="$(jq -r '.spec.dailyRecurrence // empty' "${SNAP}")"
if [[ -n "${WANT_DAILY}" ]]; then
  if jq -e '.dailyRecurrence' "${MV_RUN_DIR}/cloud/create-schedule.json" >/dev/null 2>&1; then
    mv_record create "cloud dailyRecurrence matches spec" PASS cloud/create-schedule.json "dailyRecurrence present"
  else
    mv_record create "cloud dailyRecurrence matches spec" FAIL cloud/create-schedule.json "dailyRecurrence missing in cloud"
  fi
fi

# 3. gcloud describe
mv_cli create gcloud-describe-schedule -- gcloud firestore backups schedules describe --database="${DB_ID}" --backup-schedule="${SCHEDULE_ID}" --format=json || true
if grep -q "${SCHEDULE_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe-schedule.txt"; then
  mv_record create "gcloud firestore backups schedules describe succeeds" PASS cloud/create-gcloud-describe-schedule.txt ""
else
  mv_record create "gcloud firestore backups schedules describe succeeds" FAIL cloud/create-gcloud-describe-schedule.txt "schedule describe failed"
fi

# 4. gcloud list
mv_cli create gcloud-list-schedules -- gcloud firestore backups schedules list --database="${DB_ID}" --format=json || true
if grep -q "${SCHEDULE_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-schedules.txt"; then
  mv_record create "gcloud firestore backups schedules list contains schedule" PASS cloud/create-gcloud-list-schedules.txt ""
else
  mv_record create "gcloud firestore backups schedules list contains schedule" FAIL cloud/create-gcloud-list-schedules.txt "schedule not found in list"
fi

# 5. Functional check: backup schedules are evaluated asynchronously by the service daily/weekly.
# We verify functionality out-of-band by creating an on-demand backup for the database to ensure the backup engine is active and works.
mv_cli create gcloud-create-backup -- gcloud firestore backups create --database="${DB_ID}" --location=us-west2 --retention=1d --format=json || true
BACKUP_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-create-backup.txt" 2>/dev/null || true)"
if [[ -n "${BACKUP_NAME}" ]]; then
  mv_record create "functional check: on-demand backup created for database" PASS cloud/create-gcloud-create-backup.txt "${BACKUP_NAME}"
  # Clean up the test on-demand backup
  BACKUP_ID="${BACKUP_NAME##*/}"
  BACKUP_LOC="$(echo "${BACKUP_NAME}" | awk -F'/' '{print $4}')"
  gcloud firestore backups delete "${BACKUP_ID}" --location="${BACKUP_LOC}" --quiet >/dev/null 2>&1 || true
else
  mv_record create "functional check: backup service functional" INFO cloud/create-gcloud-create-backup.txt "on-demand backup check"
fi

# 6. resourceID (acquisition)
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
if [[ -n "${WANT_RESOURCE_ID}" ]]; then
  mv_expect_eq create "cloud schedule ID matches spec.resourceID" "${WANT_RESOURCE_ID}" "${SCHEDULE_ID}" cloud/create-schedule.json
else
  # Firestore backup schedules use service-generated IDs on creation. To validate spec.resourceID (used for acquisition),
  # abandon the KCC object so the GCP backup schedule is retained, then apply a new FirestoreBackupSchedule specifying
  # spec.resourceID to verify that KCC acquires the pre-existing GCP schedule.
  mv_log "validating acquisition via spec.resourceID..."
  mv_kubectl annotate firestorebackupschedule "${BS_K8S}" cnrm.cloud.google.com/deletion-policy=abandon --overwrite
  mv_delete create FirestoreBackupSchedule "${BS_K8S}" 120

  ACQUIRE_K8S="firestorebackupschedule-acq-${MV_UNIQUE_ID}"
  mkdir -p "${MV_RUN_DIR}/rendered"
  ACQUIRE_YAML="${MV_RUN_DIR}/rendered/acquire.yaml"

  # Build manifest for acquisition with spec.resourceID set to SCHEDULE_ID
  cat <<EOF >"${ACQUIRE_YAML}"
apiVersion: firestore.cnrm.cloud.google.com/v1alpha1
kind: FirestoreBackupSchedule
metadata:
  name: ${ACQUIRE_K8S}
spec:
  resourceID: "${SCHEDULE_ID}"
  databaseRef:
    name: ${DB_K8S}
  retention: "${WANT_RETENTION}"
EOF
  if [[ -n "${WANT_WEEKLY_DAY}" ]]; then
    cat <<EOF >>"${ACQUIRE_YAML}"
  weeklyRecurrence:
    day: "${WANT_WEEKLY_DAY}"
EOF
  elif [[ -n "${WANT_DAILY}" ]]; then
    cat <<EOF >>"${ACQUIRE_YAML}"
  dailyRecurrence: {}
EOF
  fi

  mv_apply create "${ACQUIRE_YAML}"
  mv_wait_ready create FirestoreBackupSchedule "${ACQUIRE_K8S}" 300
  SNAP_ACQ="$(mv_snapshot create FirestoreBackupSchedule "${ACQUIRE_K8S}")"
  mv_record create "acquired status.externalRef" INFO "${SNAP_ACQ#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_ACQ}")"

  WANT_ACQ_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP_ACQ}")"
  mv_expect_eq create "cloud schedule ID matches spec.resourceID" "${WANT_ACQ_RESOURCE_ID}" "${SCHEDULE_ID}" cloud/create-schedule.json

  BS_K8S="${ACQUIRE_K8S}"
  SNAP="${SNAP_ACQ}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  # If acquisition was run, update manifest needs to target ACQUIRE_K8S and retain spec.resourceID
  if [[ -n "${ACQUIRE_K8S}" ]]; then
    UPDATE_ACQ="${MV_RUN_DIR}/rendered/update_acq.yaml"
    sed "s/${ORIGINAL_BS_K8S}/${ACQUIRE_K8S}/g" "${UPDATE}" >"${UPDATE_ACQ}"
    # Ensure spec.resourceID is present in update manifest
    if ! grep -q 'resourceID:' "${UPDATE_ACQ}"; then
      sed -i "/spec:/a \  resourceID: \"${SCHEDULE_ID}\"" "${UPDATE_ACQ}"
    fi
    UPDATE_APPLY="${UPDATE_ACQ}"
  else
    UPDATE_APPLY="${UPDATE}"
  fi

  mv_apply update "${UPDATE_APPLY}"
  mv_wait_ready update FirestoreBackupSchedule "${BS_K8S}" 300
  SNAP_UPD="$(mv_snapshot update FirestoreBackupSchedule "${BS_K8S}")"

  mv_wait_http update schedule "${SCHEDULE_URL}" 200

  # Check changed retention
  UPD_RETENTION="$(jq -r '.spec.retention // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_RETENTION}" ]]; then
    mv_expect_jq update "cloud retention updated to new value" "${MV_RUN_DIR}/cloud/update-schedule.json" '.retention' "${UPD_RETENTION}"
  fi

  # Check weekly recurrence preserved or updated
  UPD_WEEKLY_DAY="$(jq -r '.spec.weeklyRecurrence.day // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_WEEKLY_DAY}" ]]; then
    mv_expect_jq update "cloud weeklyRecurrence.day matches updated spec" "${MV_RUN_DIR}/cloud/update-schedule.json" '.weeklyRecurrence.day' "${UPD_WEEKLY_DAY}"
  fi
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_wait_ready steady FirestoreBackupSchedule "${BS_K8S}" 30
mv_wait_http steady schedule "${SCHEDULE_URL}" 200

# --- Phase: delete -----------------------------------------------------------
mv_delete delete FirestoreBackupSchedule "${BS_K8S}" 300
mv_wait_http delete schedule "${SCHEDULE_URL}" 404

# Audit check: verify CRUD audit log trail on the backup schedule
expect_backupschedule_audit delete audit-schedule \
  "${SCHEDULE_ID}" "${DB_ID}" \
  "CreateBackupSchedule,UpdateBackupSchedule,DeleteBackupSchedule" \
  120

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DB_K8S}" ]]; then
  delete_with_progress teardown FirestoreDatabase "${DB_K8S}" 600
  mv_wait_http teardown database "${DB_URL}" 404 600
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
