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

# Human-style validation of the BigtableBackup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigtablebackup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigtablebackup-maximal test fixture)
#   FUNCTIONAL=1     run functional check (restoring a table from backup via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigtable/v1alpha1/bigtablebackup/bigtablebackup-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigtableBackup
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

# Bigtable backups on real GCP require expireTime to be within 90 days (2160 hours)
# of creation time, and hotToStandardTime to be at least 24 hours from creation time and <= expireTime.
# Test fixtures with static 2028 dates fail real GCP admission; adjust dates exceeding 85 days to valid future timestamps.
CREATE_HOT_TIME=$(python3 -c "import datetime; now=datetime.datetime.now(datetime.timezone.utc); print((now+datetime.timedelta(days=15)).strftime('%Y-%m-%dT%H:%M:%SZ'))")
CREATE_EXPIRE_TIME=$(python3 -c "import datetime; now=datetime.datetime.now(datetime.timezone.utc); print((now+datetime.timedelta(days=30)).strftime('%Y-%m-%dT%H:%M:%SZ'))")
UPDATE_HOT_TIME=$(python3 -c "import datetime; now=datetime.datetime.now(datetime.timezone.utc); print((now+datetime.timedelta(days=30)).strftime('%Y-%m-%dT%H:%M:%SZ'))")
UPDATE_EXPIRE_TIME=$(python3 -c "import datetime; now=datetime.datetime.now(datetime.timezone.utc); print((now+datetime.timedelta(days=45)).strftime('%Y-%m-%dT%H:%M:%SZ'))")

sed -i -e "s|2028-04-30T12:00:00Z|${CREATE_HOT_TIME}|g" \
       -e "s|2028-05-30T12:00:00Z|${CREATE_EXPIRE_TIME}|g" "${CREATE}"

if [[ -n "${UPDATE}" ]]; then
  sed -i -e "s|2028-05-30T12:00:00Z|${UPDATE_HOT_TIME}|g" \
         -e "s|2028-06-30T12:00:00Z|${UPDATE_EXPIRE_TIME}|g" "${UPDATE}"
fi

# Resource identifiers derived from fixture
BACKUP_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
BACKUP_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
BACKUP_ID="${BACKUP_ID:-${BACKUP_K8S}}"

CLUSTER_EXTERNAL="$(grep -A 2 '^[[:space:]]*clusterRef:' "${CREATE}" | grep 'external:' | awk '{print $2}' || true)"
if [[ -n "${CLUSTER_EXTERNAL}" ]]; then
  INSTANCE_ID="$(echo "${CLUSTER_EXTERNAL}" | awk -F'/' '{print $4}')"
  CLUSTER_ID="$(echo "${CLUSTER_EXTERNAL}" | awk -F'/' '{print $6}')"
fi
INSTANCE_ID="${INSTANCE_ID:-bigtable-dep-${MV_UNIQUE_ID}}"
CLUSTER_ID="${CLUSTER_ID:-cluster1-${MV_UNIQUE_ID}}"
INSTANCE_K8S="${INSTANCE_ID}"

TABLE_NAME="$(grep -A 2 '^[[:space:]]*sourceTableRef:' "${CREATE}" | grep 'name:' | awk '{print $2}' || true)"
TABLE_ID="${TABLE_NAME:-bigtabletable-dep-${MV_UNIQUE_ID}}"
TABLE_K8S="${TABLE_ID}"

RESTORE_TABLE_ID="bt-restored-${MV_UNIQUE_ID}"

BT_ADMIN="https://bigtableadmin.googleapis.com/v2/projects/${GCP_PROJECT_ID}"
INSTANCE_URL="${BT_ADMIN}/instances/${INSTANCE_ID}"
CLUSTER_URL="${INSTANCE_URL}/clusters/${CLUSTER_ID}"
TABLE_URL="${INSTANCE_URL}/tables/${TABLE_ID}"
BACKUP_URL="${CLUSTER_URL}/backups/${BACKUP_ID}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  # Delete any restored table created during functional testing
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli cleanup gcloud-delete-restored-table -- gcloud bigtable instances tables delete "${RESTORE_TABLE_ID}" \
      --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --quiet || true
  fi

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigtablebackup "${BACKUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableBackup "${BACKUP_K8S}" 300
    mv_kubectl get bigtabletable "${TABLE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableTable "${TABLE_K8S}" 300
    mv_kubectl get bigtableinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableInstance "${INSTANCE_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-backup GET "${BACKUP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (backup gone)" PASS cloud/cleanup-leakcheck-backup.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (backup gone)" FAIL cloud/cleanup-leakcheck-backup.json \
      "could not verify (HTTP ${code}); check manually: gcloud bigtable backups describe ${BACKUP_ID} --instance=${INSTANCE_ID} --cluster=${CLUSTER_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (backup gone)" FAIL cloud/cleanup-leakcheck-backup.json \
      "HTTP ${code}; clean up manually: gcloud bigtable backups delete ${BACKUP_ID} --instance=${INSTANCE_ID} --cluster=${CLUSTER_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "could not verify (HTTP ${code}); check manually: gcloud bigtable instances describe ${INSTANCE_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "HTTP ${code}; clean up manually: gcloud bigtable instances delete ${INSTANCE_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup bigtableadmin.googleapis.com bigtable.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BigtableInstance "${INSTANCE_K8S}" 300
  mv_wait_ready deps BigtableTable "${TABLE_K8S}" 300
  mv_wait_http deps instance "${INSTANCE_URL}" 200
  mv_wait_http deps table "${TABLE_URL}" 200
  mv_cli deps gcloud-describe-instance -- gcloud bigtable instances describe "${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_cli deps gcloud-describe-table -- gcloud bigtable instances tables describe "${TABLE_ID}" --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigtableBackup "${BACKUP_K8S}" 300
SNAP="$(mv_snapshot create BigtableBackup "${BACKUP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create backup "${BACKUP_URL}" 200

# Compare spec fields to cloud value read via REST
WANT_EXPIRE_TIME="$(jq -r '.spec.expireTime // empty' "${SNAP}")"
if [[ -n "${WANT_EXPIRE_TIME}" ]]; then
  mv_expect_jq create "cloud expireTime matches spec" "${MV_RUN_DIR}/cloud/create-backup.json" '.expireTime' "${WANT_EXPIRE_TIME}"
fi

WANT_BACKUP_TYPE="$(jq -r '.spec.backupType // empty' "${SNAP}")"
if [[ -n "${WANT_BACKUP_TYPE}" ]]; then
  mv_expect_jq create "cloud backupType matches spec" "${MV_RUN_DIR}/cloud/create-backup.json" '.backupType' "${WANT_BACKUP_TYPE}"
fi

WANT_HOT_TO_STANDARD_TIME="$(jq -r '.spec.hotToStandardTime // empty' "${SNAP}")"
if [[ -n "${WANT_HOT_TO_STANDARD_TIME}" ]]; then
  mv_expect_jq create "cloud hotToStandardTime matches spec" "${MV_RUN_DIR}/cloud/create-backup.json" '.hotToStandardTime' "${WANT_HOT_TO_STANDARD_TIME}"
fi

EXPECTED_SOURCE_TABLE="projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/tables/${TABLE_ID}"
mv_expect_jq create "cloud sourceTable matches spec" "${MV_RUN_DIR}/cloud/create-backup.json" '.sourceTable' "${EXPECTED_SOURCE_TABLE}"

# Validate backup state in cloud
CLOUD_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-backup.json")"
mv_expect_eq create "cloud backup state is READY" "READY" "${CLOUD_STATE}" cloud/create-backup.json

# Check via gcloud CLI
mv_cli create gcloud-describe-backup -- gcloud bigtable backups describe "${BACKUP_ID}" \
  --instance="${INSTANCE_ID}" --cluster="${CLUSTER_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-backup.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-backup.json"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/clusters/${CLUSTER_ID}/backups/${BACKUP_ID}"
mv_expect_jq create "gcloud describe backup name matches" "${MV_RUN_DIR}/cloud/create-gcloud-describe-backup.json" '.name' "${EXPECTED_NAME}"

# Functional check: restore a new table from the backup
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-restore-table -- gcloud bigtable instances tables restore \
    --source-instance="${INSTANCE_ID}" --source-cluster="${CLUSTER_ID}" --source="${BACKUP_ID}" \
    --destination-instance="${INSTANCE_ID}" --destination="${RESTORE_TABLE_ID}" \
    --project="${GCP_PROJECT_ID}"
  if [[ $? -eq 0 ]]; then
    mv_cli create gcloud-describe-restored-table -- gcloud bigtable instances tables describe "${RESTORE_TABLE_ID}" \
      --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --view=full --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-restored-table.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-restored-table.json"
    RESTORE_SRC="$(jq -r '.restoreInfo.backupInfo.backup // empty' "${MV_RUN_DIR}/cloud/create-gcloud-describe-restored-table.json")"
    mv_expect_eq create "functional check: restored table sourceBackup matches backup" "${EXPECTED_NAME}" "${RESTORE_SRC}" cloud/create-gcloud-describe-restored-table.json
    # Clean up restored table immediately
    mv_cli create gcloud-delete-restored-table -- gcloud bigtable instances tables delete "${RESTORE_TABLE_ID}" \
      --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --quiet || true
  else
    mv_record create "functional check: table restore from backup" FAIL cloud/create-gcloud-restore-table.txt "restore failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update BigtableBackup "${BACKUP_K8S}" 300
  SNAP_UPD="$(mv_snapshot update BigtableBackup "${BACKUP_K8S}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_UPD}")"

  mv_wait_http update backup "${BACKUP_URL}" 200

  # Check updated fields
  WANT_EXPIRE_TIME_UPD="$(jq -r '.spec.expireTime // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_EXPIRE_TIME_UPD}" ]]; then
    mv_expect_jq update "cloud expireTime updated" "${MV_RUN_DIR}/cloud/update-backup.json" '.expireTime' "${WANT_EXPIRE_TIME_UPD}"
  fi

  WANT_HOT_TIME_UPD="$(jq -r '.spec.hotToStandardTime // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_HOT_TIME_UPD}" ]]; then
    mv_expect_jq update "cloud hotToStandardTime updated" "${MV_RUN_DIR}/cloud/update-backup.json" '.hotToStandardTime' "${WANT_HOT_TIME_UPD}"
  fi

  # Check unchanged fields
  if [[ -n "${WANT_BACKUP_TYPE}" ]]; then
    mv_expect_jq update "cloud backupType unchanged" "${MV_RUN_DIR}/cloud/update-backup.json" '.backupType' "${WANT_BACKUP_TYPE}"
  fi
  mv_expect_jq update "cloud sourceTable unchanged" "${MV_RUN_DIR}/cloud/update-backup.json" '.sourceTable' "${EXPECTED_SOURCE_TABLE}"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_wait_ready steady BigtableBackup "${BACKUP_K8S}" 60

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigtableBackup "${BACKUP_K8S}" 300
mv_wait_http delete backup "${BACKUP_URL}" 404

# Audit-log verification: confirm CreateBackup, UpdateBackup, DeleteBackup sequence
AUDIT_SUBSTR="clusters/${CLUSTER_ID}/backups/${BACKUP_ID}"
EXPECTED_AUDIT="CreateBackup,UpdateBackup,UpdateBackup,DeleteBackup"
if [[ -z "${UPDATE:-}" ]]; then
  EXPECTED_AUDIT="CreateBackup,DeleteBackup"
fi
mv_expect_audit delete audit-backup "${AUDIT_SUBSTR}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown BigtableTable "${TABLE_K8S}" 300
  mv_delete teardown BigtableInstance "${INSTANCE_K8S}" 300
  mv_wait_http teardown table "${TABLE_URL}" 404
  mv_wait_http teardown instance "${INSTANCE_URL}" 404
fi

if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "no panics in manager.log" FAIL manager.log "panic found"
else
  mv_record teardown "no panics in manager.log" PASS manager.log "clean"
fi
