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

# Human-style validation of the BackupDRBackupPlanAssociation controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/backupdrbackupplanassociation/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the backupdrbackupplanassociation-minimal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing associations via gcloud/REST, querying DataSource in vault)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/backupdr/v1beta1/backupdrbackupplanassociation/backupdrbackupplanassociation-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BackupDRBackupPlanAssociation
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  # Replace deprecated debian-11 with debian-12 in rendered dependencies manifest
  sed 's|debian-cloud/debian-11|debian-cloud/debian-12|g' "${DEPS}" >"${DEPS}.tmp" && mv "${DEPS}.tmp" "${DEPS}"
  # Annotate BackupDRBackupVault with deletion-policy: abandon because auto-provisioned
  # DataSource and enforced retention duration prevent cloud deletion.
  python3 -c '
import sys
content = open(sys.argv[1]).read()
target = "kind: BackupDRBackupVault"
idx = content.find(target)
if idx != -1:
    ann_idx = content.find("annotations:", idx)
    next_sep = content.find("---", idx)
    if ann_idx != -1 and (next_sep == -1 or ann_idx < next_sep):
        newline_idx = content.find("\n", ann_idx)
        content = content[:newline_idx] + "\n    cnrm.cloud.google.com/deletion-policy: \"abandon\"" + content[newline_idx:]
    else:
        meta_idx = content.find("metadata:", idx)
        if meta_idx != -1:
            newline_idx = content.find("\n", meta_idx)
            content = content[:newline_idx] + "\n  annotations:\n    cnrm.cloud.google.com/deletion-policy: \"abandon\"" + content[newline_idx:]
open(sys.argv[1], "w").write(content)
' "${DEPS}"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
# If the fixture has spec.description (which was inadvertently added to the test fixture and is rejected by k8s strict decoding), strip it.
sed '/^[[:space:]]*description:[[:space:]]*/d' "${CREATE}" >"${CREATE}.tmp" && mv "${CREATE}.tmp" "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture so out-of-band checks never ask KCC
BPA_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
BPA_ID="${RESOURCE_ID:-${BPA_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://backupdr.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ASSOCIATION_URL="${API_BASE}/${PARENT}/backupPlanAssociations/${BPA_ID}"
LIST_URL="${API_BASE}/${PARENT}/backupPlanAssociations"
EXPECTED_ASSOCIATION_NAME="${PARENT}/backupPlanAssociations/${BPA_ID}"

# Extract dependency resource names if present
PLAN_K8S=""
VAULT_K8S=""
INSTANCE_K8S=""
SQL_K8S=""
HAS_NETWORK=""
if [[ -n "${DEPS}" ]]; then
  PLAN_K8S="$(grep -A10 'kind:[[:space:]]*BackupDRBackupPlan' "${DEPS}" | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
  VAULT_K8S="$(grep -A10 'kind:[[:space:]]*BackupDRBackupVault' "${DEPS}" | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
  INSTANCE_K8S="$(grep -A10 'kind:[[:space:]]*ComputeInstance' "${DEPS}" | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
  SQL_K8S="$(grep -A10 'kind:[[:space:]]*SQLInstance' "${DEPS}" | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
  if grep -q 'kind:[[:space:]]*ComputeNetwork' "${DEPS}"; then
    HAS_NETWORK="default"
  fi
fi

PLAN_URL=""
if [[ -n "${PLAN_K8S}" ]]; then
  PLAN_URL="${API_BASE}/${PARENT}/backupPlans/${PLAN_K8S}"
fi

VAULT_URL=""
if [[ -n "${VAULT_K8S}" ]]; then
  VAULT_URL="${API_BASE}/${PARENT}/backupVaults/${VAULT_K8S}"
fi

INSTANCE_URL=""
if [[ -n "${INSTANCE_K8S}" ]]; then
  INSTANCE_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/zones/us-central1-a/instances/${INSTANCE_K8S}"
fi

SQL_URL=""
if [[ -n "${SQL_K8S}" ]]; then
  SQL_URL="https://sqladmin.googleapis.com/v1/projects/${GCP_PROJECT_ID}/instances/${SQL_K8S}"
fi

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
    mv_kubectl get backupdrbackupplanassociation "${BPA_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BackupDRBackupPlanAssociation "${BPA_K8S}" 300
    if [[ -n "${PLAN_K8S}" ]]; then
      mv_kubectl get backupdrbackupplan "${PLAN_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup BackupDRBackupPlan "${PLAN_K8S}" 300
    fi
    if [[ -n "${VAULT_K8S}" ]]; then
      mv_kubectl get backupdrbackupvault "${VAULT_K8S}" >/dev/null 2>&1 && {
        mv_kubectl annotate backupdrbackupvault "${VAULT_K8S}" cnrm.cloud.google.com/deletion-policy=abandon --overwrite >/dev/null 2>&1 || true
        mv_delete cleanup BackupDRBackupVault "${VAULT_K8S}" 60
      }
    fi
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get computeinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeInstance "${INSTANCE_K8S}" 300
    fi
    if [[ -n "${SQL_K8S}" ]]; then
      mv_kubectl get sqlinstance "${SQL_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup SQLInstance "${SQL_K8S}" 600
    fi
    if [[ -n "${HAS_NETWORK}" ]]; then
      mv_kubectl get computenetwork default >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork default 60
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-bpa GET "${ASSOCIATION_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (backup plan association gone)" PASS cloud/cleanup-leakcheck-bpa.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (backup plan association gone)" FAIL cloud/cleanup-leakcheck-bpa.json \
      "could not verify (HTTP ${code}); check manually: gcloud backup-dr backup-plan-associations describe ${BPA_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (backup plan association gone)" FAIL cloud/cleanup-leakcheck-bpa.json \
      "HTTP ${code}; clean up manually: gcloud backup-dr backup-plan-associations delete ${BPA_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
APIS_TO_ENABLE=(backupdr.googleapis.com logging.googleapis.com)
if [[ -n "${INSTANCE_K8S}" || -n "${HAS_NETWORK}" ]]; then
  APIS_TO_ENABLE+=(compute.googleapis.com)
fi
if [[ -n "${SQL_K8S}" ]]; then
  APIS_TO_ENABLE+=(sqladmin.googleapis.com)
fi

mv_enable_apis setup "${APIS_TO_ENABLE[@]}"
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${HAS_NETWORK}" ]]; then
    mv_log "waiting for ComputeNetwork default..."
    mv_wait_ready deps ComputeNetwork default 300
  fi
  if [[ -n "${INSTANCE_K8S}" ]]; then
    mv_log "waiting for ComputeInstance ${INSTANCE_K8S}..."
    mv_wait_ready deps ComputeInstance "${INSTANCE_K8S}" 600
    mv_wait_http deps instance "${INSTANCE_URL}" 200
  fi
  if [[ -n "${SQL_K8S}" ]]; then
    mv_log "waiting for SQLInstance ${SQL_K8S}..."
    mv_wait_ready deps SQLInstance "${SQL_K8S}" 900
    mv_wait_http deps sqlinstance "${SQL_URL}" 200
  fi
  if [[ -n "${VAULT_K8S}" ]]; then
    mv_log "waiting for BackupDRBackupVault ${VAULT_K8S}..."
    mv_wait_ready deps BackupDRBackupVault "${VAULT_K8S}" 600
    mv_wait_http deps vault "${VAULT_URL}" 200
  fi
  if [[ -n "${PLAN_K8S}" ]]; then
    mv_log "waiting for BackupDRBackupPlan ${PLAN_K8S}..."
    mv_wait_ready deps BackupDRBackupPlan "${PLAN_K8S}" 600
    mv_wait_http deps plan "${PLAN_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BackupDRBackupPlanAssociation "${BPA_K8S}" 600
SNAP="$(mv_snapshot create BackupDRBackupPlanAssociation "${BPA_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create association "${ASSOCIATION_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-association.json" '.name' "${EXPECTED_ASSOCIATION_NAME}"

WANT_RESOURCE_TYPE="$(jq -r '.spec.resourceType' "${SNAP}")"
mv_expect_jq create "cloud resourceType matches spec" "${MV_RUN_DIR}/cloud/create-association.json" '.resourceType' "${WANT_RESOURCE_TYPE}"

if [[ -n "${INSTANCE_K8S}" ]]; then
  INSTANCE_NUMERIC_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/deps-instance.json" 2>/dev/null || true)"
  EXPECTED_RESOURCE="projects/${GCP_PROJECT_NUMBER}/zones/us-central1-a/instances/${INSTANCE_NUMERIC_ID:-${INSTANCE_K8S}}"
  GOT_RESOURCE="$(jq -r '.resource // empty' "${MV_RUN_DIR}/cloud/create-association.json")"
  if [[ "${GOT_RESOURCE}" == "${EXPECTED_RESOURCE}" || "${GOT_RESOURCE}" == "projects/${GCP_PROJECT_ID}/zones/us-central1-a/instances/${INSTANCE_K8S}" ]]; then
    mv_record create "cloud resource matches compute instance" PASS cloud/create-association.json "${GOT_RESOURCE}"
  else
    mv_record create "cloud resource matches compute instance" FAIL cloud/create-association.json "want '${EXPECTED_RESOURCE}', got '${GOT_RESOURCE}'"
  fi
elif [[ -n "${SQL_K8S}" ]]; then
  EXPECTED_RESOURCE="projects/${GCP_PROJECT_ID}/instances/${SQL_K8S}"
  mv_expect_jq create "cloud resource matches sql instance" "${MV_RUN_DIR}/cloud/create-association.json" '.resource' "${EXPECTED_RESOURCE}"
fi

if [[ -n "${PLAN_K8S}" ]]; then
  EXPECTED_PLAN="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/backupPlans/${PLAN_K8S}"
  mv_expect_jq create "cloud backupPlan matches spec (with projectNumber)" "${MV_RUN_DIR}/cloud/create-association.json" '.backupPlan' "${EXPECTED_PLAN}"
fi

mv_expect_jq create "cloud state is ACTIVE" "${MV_RUN_DIR}/cloud/create-association.json" '.state' "ACTIVE"

mv_cli create gcloud-describe -- gcloud backup-dr backup-plan-associations describe "${BPA_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe reports state ACTIVE" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "ACTIVE"

DATA_SOURCE="$(jq -r '.dataSource // empty' "${MV_RUN_DIR}/cloud/create-association.json")"
mv_record create "associated dataSource in vault" INFO cloud/create-association.json "${DATA_SOURCE}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list contains the association
  mv_cli create gcloud-list -- gcloud backup-dr backup-plan-associations list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_ASSOCIATION_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created backup plan association" PASS cloud/create-gcloud-list.json "found ${BPA_ID} in list"
  else
    mv_record create "gcloud list includes created backup plan association" FAIL cloud/create-gcloud-list.json "association ${BPA_ID} not found in list"
  fi

  # Functional check 2: REST list contains the association
  LIST_CODE="$(mv_rest create rest-list GET "${LIST_URL}")"
  mv_expect_http create "REST GET list backupPlanAssociations returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_ASSOCIATION_NAME}" '[.backupPlanAssociations[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list backupPlanAssociations contains created association" "${EXPECTED_ASSOCIATION_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json

  # Functional check 3: Verify the auto-provisioned DataSource in BackupVault
  if [[ -n "${DATA_SOURCE}" ]]; then
    DS_CODE="$(mv_rest create datasource GET "https://backupdr.googleapis.com/v1/${DATA_SOURCE}")"
    mv_expect_http create "REST GET DataSource in BackupVault returns 200" 200 "${DS_CODE}" "cloud/create-datasource.json"
    mv_expect_jq create "DataSource state is ACTIVE" "${MV_RUN_DIR}/cloud/create-datasource.json" '.state' "ACTIVE"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BackupDRBackupPlanAssociation "${BPA_K8S}" 300
  SNAP="$(mv_snapshot update BackupDRBackupPlanAssociation "${BPA_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "BackupDRBackupPlanAssociation is immutable in GCP; update manifest verifies steady state reconciliation"
  mv_wait_http update association "${ASSOCIATION_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "BackupDRBackupPlanAssociation is immutable in GCP (all spec fields immutable); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BackupDRBackupPlanAssociation "${BPA_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BackupDRBackupPlanAssociation "${BPA_K8S}" 300
mv_wait_http delete association-gone "${ASSOCIATION_URL}" 404
mv_expect_audit delete audit-bpa "backupPlanAssociations/${BPA_ID}" "CreateBackupPlanAssociation,DeleteBackupPlanAssociation"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud backup-dr backup-plan-associations list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_ASSOCIATION_NAME}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "backup plan association removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "backup plan association removed from gcloud list" FAIL cloud/delete-gcloud-list.json "association still listed in gcloud output"
  fi

  LIST_CODE="$(mv_rest delete rest-list-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list backupPlanAssociations returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-rest-list-after-delete.json"
  FOUND_DELETED="$(jq -r --arg name "${EXPECTED_ASSOCIATION_NAME}" '[.backupPlanAssociations[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list-after-delete.json")"
  mv_expect_eq delete "REST list backupPlanAssociations no longer contains deleted association" "" "${FOUND_DELETED}" cloud/delete-rest-list-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DATA_SOURCE}" ]]; then
  DS_TEARDOWN_CODE="$(mv_rest teardown datasource GET "https://backupdr.googleapis.com/v1/${DATA_SOURCE}")"
  mv_record teardown "DataSource post-association lifecycle" INFO cloud/teardown-datasource.json \
    "DataSource ${DATA_SOURCE} remains in vault after association deletion (HTTP ${DS_TEARDOWN_CODE}); RemoveDataSource is not supported for GCP resources"
fi

if [[ -n "${PLAN_K8S}" ]]; then
  mv_delete teardown BackupDRBackupPlan "${PLAN_K8S}" 300
  mv_wait_http teardown plan-gone "${PLAN_URL}" 404
fi

if [[ -n "${VAULT_K8S}" ]]; then
  mv_kubectl annotate backupdrbackupvault "${VAULT_K8S}" cnrm.cloud.google.com/deletion-policy=abandon --overwrite >/dev/null 2>&1 || true
  mv_delete teardown BackupDRBackupVault "${VAULT_K8S}" 60
  mv_record teardown "BackupDRBackupVault abandoned in GCP" INFO cloud/deps-vault.json \
    "vault retention duration and auto-provisioned DataSource prevent GCP deletion; abandoned per deletion-policy"
fi

if [[ -n "${INSTANCE_K8S}" ]]; then
  mv_delete teardown ComputeInstance "${INSTANCE_K8S}" 300
  mv_wait_http teardown instance-gone "${INSTANCE_URL}" 404
fi

if [[ -n "${SQL_K8S}" ]]; then
  mv_delete teardown SQLInstance "${SQL_K8S}" 600
  mv_wait_http teardown sqlinstance-gone "${SQL_URL}" 404
fi

if [[ -n "${HAS_NETWORK}" ]]; then
  mv_delete teardown ComputeNetwork default 60
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
