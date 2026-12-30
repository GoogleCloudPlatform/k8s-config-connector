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

# Human-style validation of the SpannerBackupSchedule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/spannerbackupschedule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/spanner/v1beta1/spannerbackupschedule/spannerbackupschedules-fully)
#   FUNCTIONAL=1     run functional check (gcloud spanner backup-schedules describe/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/spanner/v1beta1/spannerbackupschedule/spannerbackupschedules-fully"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SpannerBackupSchedule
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

# Resource identifiers derived from fixture using python yaml parsing
parse_k8s_kind() {
  local manifest="$1" target_kind="$2" field="$3"
  python3 -c "
import sys, yaml
manifest = sys.argv[1]
target = sys.argv[2]
field = sys.argv[3]
if not manifest:
    sys.exit(0)
with open(manifest) as f:
    for doc in yaml.safe_load_all(f):
        if doc and doc.get('kind') == target:
            if field == 'name':
                print(doc.get('metadata', {}).get('name', ''))
            elif field == 'id':
                name = doc.get('metadata', {}).get('name', '')
                print(doc.get('spec', {}).get('resourceID', name))
            sys.exit(0)
" "${manifest}" "${target_kind}" "${field}"
}

SCHEDULE_K8S="$(parse_k8s_kind "${CREATE}" "SpannerBackupSchedule" "name")"
SCHEDULE_ID="$(parse_k8s_kind "${CREATE}" "SpannerBackupSchedule" "id")"

INSTANCE_K8S="$(parse_k8s_kind "${DEPS}" "SpannerInstance" "name")"
INSTANCE_ID="$(parse_k8s_kind "${DEPS}" "SpannerInstance" "id")"

DB_K8S="$(parse_k8s_kind "${DEPS}" "SpannerDatabase" "name")"
DB_ID="$(parse_k8s_kind "${DEPS}" "SpannerDatabase" "id")"

SPANNER_API="https://spanner.googleapis.com/v1/projects/${GCP_PROJECT_ID}"
SCHEDULE_URL="${SPANNER_API}/instances/${INSTANCE_ID}/databases/${DB_ID}/backupSchedules/${SCHEDULE_ID}"
EXPECTED_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/databases/${DB_ID}/backupSchedules/${SCHEDULE_ID}"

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
    mv_kubectl get spannerbackupschedule "${SCHEDULE_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerBackupSchedule "${SCHEDULE_K8S}" 300
    mv_kubectl get spannerdatabase "${DB_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerDatabase "${DB_K8S}" 300
    mv_kubectl get spannerinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerInstance "${INSTANCE_K8S}" 600
  fi
  local code
  code="$(mv_rest cleanup leakcheck-schedule GET "${SCHEDULE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (backupSchedule gone)" PASS cloud/cleanup-leakcheck-schedule.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (backupSchedule gone)" FAIL cloud/cleanup-leakcheck-schedule.json \
      "could not verify (HTTP ${code}); check manually: gcloud spanner backup-schedules describe ${SCHEDULE_ID} --instance=${INSTANCE_ID} --database=${DB_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (backupSchedule gone)" FAIL cloud/cleanup-leakcheck-schedule.json \
      "HTTP ${code}; clean up manually: gcloud spanner backup-schedules delete ${SCHEDULE_ID} --instance=${INSTANCE_ID} --database=${DB_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup spanner.googleapis.com cloudkms.googleapis.com serviceusage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps SpannerInstance "${INSTANCE_K8S}" 600
  mv_wait_ready deps SpannerDatabase "${DB_K8S}" 300
  mv_wait_http deps instance "${SPANNER_API}/instances/${INSTANCE_ID}" 200
  mv_wait_http deps database "${SPANNER_API}/instances/${INSTANCE_ID}/databases/${DB_ID}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SpannerBackupSchedule "${SCHEDULE_K8S}" 300
SNAP="$(mv_snapshot create SpannerBackupSchedule "${SCHEDULE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Verify status.externalRef is populated correctly on Create
mv_expect_eq create "status.externalRef populated with canonical resource path" \
  "${EXPECTED_EXTERNAL_REF}" "$(jq -r '.status.externalRef // empty' "${SNAP}")" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create backupschedule "${SCHEDULE_URL}" 200

# Compare spec fields out of band via REST
WANT_CRON="$(jq -r '.spec.spec.cronSpec.text // empty' "${SNAP}")"
if [[ -n "${WANT_CRON}" ]]; then
  mv_expect_jq create "cloud cronSpec text matches spec" "${MV_RUN_DIR}/cloud/create-backupschedule.json" \
    '.spec.cronSpec.text' "${WANT_CRON}"
fi

WANT_RETENTION="$(jq -r '.spec.retentionDuration // empty' "${SNAP}")"
if [[ -n "${WANT_RETENTION}" ]]; then
  mv_expect_jq create "cloud retentionDuration matches spec" "${MV_RUN_DIR}/cloud/create-backupschedule.json" \
    '.retentionDuration' "${WANT_RETENTION}"
fi

if jq -e '.spec.fullBackupSpec' "${SNAP}" >/dev/null 2>&1; then
  mv_expect_jq create "cloud has fullBackupSpec" "${MV_RUN_DIR}/cloud/create-backupschedule.json" \
    '(.fullBackupSpec != null | tostring)' "true"
fi

if jq -e '.spec.incrementalBackupSpec' "${SNAP}" >/dev/null 2>&1; then
  mv_expect_jq create "cloud has incrementalBackupSpec" "${MV_RUN_DIR}/cloud/create-backupschedule.json" \
    '(.incrementalBackupSpec != null | tostring)' "true"
fi

WANT_ENC_TYPE="$(jq -r '.spec.encryptionConfig.encryptionType // empty' "${SNAP}")"
if [[ -n "${WANT_ENC_TYPE}" ]]; then
  mv_expect_jq create "cloud encryptionConfig type matches spec" "${MV_RUN_DIR}/cloud/create-backupschedule.json" \
    '(.encryptionConfig.encryptionType // "")' "${WANT_ENC_TYPE}"
fi

# Functional check via gcloud spanner backup-schedules describe
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-describe -- gcloud spanner backup-schedules describe "${SCHEDULE_ID}" \
    --instance="${INSTANCE_ID}" --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
  if [[ -n "${WANT_CRON}" ]]; then
    mv_expect_jq create "gcloud describe cronSpec matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
      '.spec.cronSpec.text' "${WANT_CRON}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
  mv_apply update "${UPDATE}"
  mv_wait_ready update SpannerBackupSchedule "${SCHEDULE_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update SpannerBackupSchedule "${SCHEDULE_K8S}")"
  mv_expect_jq update "generation advanced on update" "${SNAP_UPDATE}" \
    ".metadata.generation > ${GEN_CREATE}" "true"

  # Verify status.externalRef is populated/preserved on Update (behavior changed in controller PR #20043)
  mv_record update "status.externalRef" INFO "${SNAP_UPDATE#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_UPDATE}")"
  mv_expect_eq update "status.externalRef preserved on update" \
    "${EXPECTED_EXTERNAL_REF}" "$(jq -r '.status.externalRef // empty' "${SNAP_UPDATE}")" "${SNAP_UPDATE#"${MV_RUN_DIR}"/}"

  mv_wait_http update backupschedule "${SCHEDULE_URL}" 200

  WANT_UPD_CRON="$(jq -r '.spec.spec.cronSpec.text // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPD_CRON}" ]]; then
    mv_expect_jq update "cloud cronSpec text updated to new spec" "${MV_RUN_DIR}/cloud/update-backupschedule.json" \
      '.spec.cronSpec.text' "${WANT_UPD_CRON}"
  fi

  WANT_UPD_RETENTION="$(jq -r '.spec.retentionDuration // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPD_RETENTION}" ]]; then
    mv_expect_jq update "cloud retentionDuration updated to new spec" "${MV_RUN_DIR}/cloud/update-backupschedule.json" \
      '.retentionDuration' "${WANT_UPD_RETENTION}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud spanner backup-schedules describe "${SCHEDULE_ID}" \
      --instance="${INSTANCE_ID}" --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    if [[ -n "${WANT_UPD_CRON}" ]]; then
      mv_expect_jq update "gcloud describe cronSpec reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
        '.spec.cronSpec.text' "${WANT_UPD_CRON}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady SpannerBackupSchedule "${SCHEDULE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SpannerBackupSchedule "${SCHEDULE_K8S}" 300
mv_wait_http delete backupschedule-gone "${SCHEDULE_URL}" 404

# Out-of-band functional check: gcloud spanner backup-schedules list shows schedule gone
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud spanner backup-schedules list \
    --instance="${INSTANCE_ID}" --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${SCHEDULE_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: schedule no longer listed in gcloud spanner backup-schedules list" PASS cloud/delete-gcloud-list.json "schedule ${SCHEDULE_ID} gone from list"
  else
    mv_record delete "functional check: schedule no longer listed in gcloud spanner backup-schedules list" FAIL cloud/delete-gcloud-list.json "schedule ${SCHEDULE_ID} still in list"
  fi
fi

# Audit log verification: write operations on the backupSchedule
mv_expect_audit delete audit-backupschedule "backupSchedules/${SCHEDULE_ID}" \
  "CreateBackupSchedule,UpdateBackupSchedule,DeleteBackupSchedule"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown SpannerDatabase "${DB_K8S}" 300
  mv_delete teardown SpannerInstance "${INSTANCE_K8S}" 600
  mv_wait_http teardown database-gone "${SPANNER_API}/instances/${INSTANCE_ID}/databases/${DB_ID}" 404
  mv_wait_http teardown instance-gone "${SPANNER_API}/instances/${INSTANCE_ID}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
