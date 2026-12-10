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

# Human-style validation of the BackupDRDataSource controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/backupdrdatasource/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the backupdrdatasource-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing data sources via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/backupdr/v1alpha1/backupdrdatasource/backupdrdatasource-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BackupDRDataSource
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
DATA_SOURCE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DATA_SOURCE_ID="${RESOURCE_ID:-${DATA_SOURCE_K8S}}"

VAULT_K8S=""
VAULT_ID=""
LOCATION=""
if [[ -n "${DEPS}" ]]; then
  VAULT_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}')"
  VAULT_RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  VAULT_ID="${VAULT_RESOURCE_ID:-${VAULT_K8S}}"
  LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
fi
if [[ -z "${VAULT_ID}" ]]; then
  VAULT_REF_NAME="$(grep -A3 'parentRef:' "${CREATE}" | grep 'name:' | head -1 | awk '{print $2}' || true)"
  VAULT_ID="${VAULT_REF_NAME}"
fi
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://backupdr.googleapis.com/v1"
VAULT_PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/backupVaults/${VAULT_ID}"
VAULT_URL="${API_BASE}/${VAULT_PARENT}"
DATA_SOURCE_URL="${VAULT_URL}/dataSources/${DATA_SOURCE_ID}"
LIST_URL="${VAULT_URL}/dataSources"
EXPECTED_DATA_SOURCE_NAME="${VAULT_PARENT}/dataSources/${DATA_SOURCE_ID}"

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
    mv_kubectl get backupdrdatasource "${DATA_SOURCE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BackupDRDataSource "${DATA_SOURCE_K8S}" 300
    if [[ -n "${VAULT_K8S:-}" ]]; then
      mv_kubectl get backupdrbackupvault "${VAULT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup BackupDRBackupVault "${VAULT_K8S}" 300
    fi
  fi

  if [[ -n "${VAULT_ID:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-vault GET "${VAULT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (backup vault gone)" PASS cloud/cleanup-leakcheck-vault.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (backup vault gone)" FAIL cloud/cleanup-leakcheck-vault.json \
        "could not verify (HTTP ${code}); check manually: gcloud backup-dr backup-vaults describe ${VAULT_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (backup vault gone)" FAIL cloud/cleanup-leakcheck-vault.json \
        "HTTP ${code}; clean up manually: gcloud backup-dr backup-vaults delete ${VAULT_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --ignore-inactive-datasources --quiet"
    fi
  fi

  local dscode
  dscode="$(mv_rest cleanup leakcheck-datasource GET "${DATA_SOURCE_URL}")"
  if [[ "${dscode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (datasource gone)" PASS cloud/cleanup-leakcheck-datasource.json "HTTP 404"
  elif [[ "${dscode}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (datasource gone)" FAIL cloud/cleanup-leakcheck-datasource.json \
      "could not verify (HTTP ${dscode}); check manually: gcloud backup-dr data-sources describe ${DATA_SOURCE_ID} --backup-vault=${VAULT_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (datasource gone)" FAIL cloud/cleanup-leakcheck-datasource.json \
      "HTTP ${dscode}; data source still exists under vault ${VAULT_ID}"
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
mv_enable_apis setup backupdr.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BackupDRBackupVault "${VAULT_K8S}" 300
  mv_wait_http deps vault "${VAULT_URL}" 200
  mv_cli deps gcloud-describe-vault -- gcloud backup-dr backup-vaults describe "${VAULT_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BackupDRDataSource "${DATA_SOURCE_K8S}" 300
SNAP="$(mv_snapshot create BackupDRDataSource "${DATA_SOURCE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create datasource "${DATA_SOURCE_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches expected full resource name" "${MV_RUN_DIR}/cloud/create-datasource.json" '.name' "${EXPECTED_DATA_SOURCE_NAME}"

# Compare labels from spec.labels
for k in $(jq -r '.spec.labels // {} | keys[]?' "${SNAP}"); do
  v="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP}")"
  mv_expect_jq create "cloud label ${k} matches spec.labels" "${MV_RUN_DIR}/cloud/create-datasource.json" ".labels[\"${k}\"]" "${v}"
done

# Check optional spec fields if set in manifest
WANT_BACKUP_COUNT="$(jq -r '.spec.backupCount // empty' "${SNAP}")"
if [[ -n "${WANT_BACKUP_COUNT}" ]]; then
  mv_expect_jq create "cloud backupCount matches spec" "${MV_RUN_DIR}/cloud/create-datasource.json" '(.backupCount // 0 | tostring)' "${WANT_BACKUP_COUNT}"
fi

WANT_TOTAL_STORED_BYTES="$(jq -r '.spec.totalStoredBytes // empty' "${SNAP}")"
if [[ -n "${WANT_TOTAL_STORED_BYTES}" ]]; then
  mv_expect_jq create "cloud totalStoredBytes matches spec" "${MV_RUN_DIR}/cloud/create-datasource.json" '(.totalStoredBytes // 0 | tostring)' "${WANT_TOTAL_STORED_BYTES}"
fi

STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-datasource.json")"
mv_record create "cloud state" INFO cloud/create-datasource.json "${STATE}"

# Out of band gcloud describe
mv_cli create gcloud-describe -- gcloud backup-dr data-sources describe "${DATA_SOURCE_ID}" \
  --backup-vault="${VAULT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_DATA_SOURCE_NAME}"

for k in $(jq -r '.spec.labels // {} | keys[]?' "${SNAP}"); do
  v="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP}")"
  mv_expect_jq create "gcloud describe label ${k} matches spec.labels" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ".labels[\"${k}\"]" "${v}"
done

# Functional check: ListDataSources via REST and gcloud
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud backup-dr data-sources list \
    --backup-vault="${VAULT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_DATA_SOURCE_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created data source" PASS cloud/create-gcloud-list.json "found ${DATA_SOURCE_ID} in list"
  else
    mv_record create "gcloud list includes created data source" FAIL cloud/create-gcloud-list.json "data source ${DATA_SOURCE_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${LIST_URL}")"
  mv_expect_http create "REST GET list dataSources returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_DATA_SOURCE_NAME}" '[.dataSources[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list dataSources contains created data source" "${EXPECTED_DATA_SOURCE_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BackupDRDataSource "${DATA_SOURCE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update BackupDRDataSource "${DATA_SOURCE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update datasource "${DATA_SOURCE_URL}" 200
  for k in $(jq -r '.spec.labels // {} | keys[]?' "${SNAP_UPD}"); do
    v="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP_UPD}")"
    mv_expect_jq update "cloud label ${k} updated to new spec" "${MV_RUN_DIR}/cloud/update-datasource.json" ".labels[\"${k}\"]" "${v}"
  done

  # Verify unchanged fields intact
  mv_expect_jq update "cloud name intact after update" "${MV_RUN_DIR}/cloud/update-datasource.json" '.name' "${EXPECTED_DATA_SOURCE_NAME}"

  mv_cli update gcloud-describe -- gcloud backup-dr data-sources describe "${DATA_SOURCE_ID}" \
    --backup-vault="${VAULT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  for k in $(jq -r '.spec.labels // {} | keys[]?' "${SNAP_UPD}"); do
    v="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP_UPD}")"
    mv_expect_jq update "gcloud describe label ${k} updated to new spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" ".labels[\"${k}\"]" "${v}"
  done

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-list -- gcloud backup-dr data-sources list \
      --backup-vault="${VAULT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list.json"
    if jq -e --arg name "${EXPECTED_DATA_SOURCE_NAME}" 'map(select(.name == $name)) | length > 0' \
      "${MV_RUN_DIR}/cloud/update-gcloud-list.json" >/dev/null 2>&1; then
      mv_record update "gcloud list includes updated data source" PASS cloud/update-gcloud-list.json "found ${DATA_SOURCE_ID} in list"
    else
      mv_record update "gcloud list includes updated data source" FAIL cloud/update-gcloud-list.json "data source ${DATA_SOURCE_ID} not found in list"
    fi
  fi
else
  mv_record update "no update manifest" INFO "" "skipping update phase"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady BackupDRDataSource "${DATA_SOURCE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BackupDRDataSource "${DATA_SOURCE_K8S}" 300

# GCP BackupDRDataSource has no delete RPC; KCC removes finalizer without deleting GCP resource.
# The resource remains in GCP until the parent BackupVault is deleted.
DEL_CODE="$(mv_rest delete get-datasource GET "${DATA_SOURCE_URL}")"
mv_expect_http delete "REST GET data source after K8s delete (non-deletable resource remains until vault deletion)" 200 "${DEL_CODE}" "cloud/delete-get-datasource.json"
mv_record delete "BackupDRDataSource deletion lifecycle in GCP" INFO "cloud/delete-get-datasource.json" \
  "GCP Backup and DR does not support deleting individual DataSource resources. KCC removes finalizer without calling GCP Delete. The DataSource will be deleted when parent BackupVault is deleted."

# Cloud Audit Logs: verify exactly UpdateDataSource calls (create and optional update), no writes while idle or deleting
WANT_AUDIT="UpdateDataSource"
if [[ -n "${UPDATE}" ]]; then
  WANT_AUDIT="UpdateDataSource,UpdateDataSource"
fi
mv_expect_audit delete audit-datasource "dataSources/${DATA_SOURCE_ID}" "${WANT_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" && -n "${VAULT_K8S:-}" ]]; then
  mv_delete teardown BackupDRBackupVault "${VAULT_K8S}" 300
  mv_wait_http teardown vault-gone "${VAULT_URL}" 404
  mv_wait_http teardown datasource-gone "${DATA_SOURCE_URL}" 404
  mv_record teardown "data source deleted with parent vault" PASS "cloud/teardown-datasource-gone.json" "HTTP 404"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
