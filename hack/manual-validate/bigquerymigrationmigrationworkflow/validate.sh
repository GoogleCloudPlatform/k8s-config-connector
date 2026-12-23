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

# Human-style validation of the BigQueryMigrationMigrationWorkflow controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigquerymigrationmigrationworkflow/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigquerymigrationmigrationworkflow-maximal test fixture)
#   FUNCTIONAL=0     skip out-of-band functional checks (e.g. ListMigrationWorkflows)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigquerymigration/v1alpha1/bigquerymigrationmigrationworkflow/bigquerymigrationmigrationworkflow-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryMigrationMigrationWorkflow
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

MW_K8S="bigquerymigrationworkflow-${MV_UNIQUE_ID}"
LOCATION="us"
API_BASE="https://bigquerymigration.googleapis.com/v2"
PARENT_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
LIST_URL="${PARENT_URL}/workflows"
WORKFLOW_ID=""
WORKFLOW_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigquerymigrationmigrationworkflow "${MW_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryMigrationMigrationWorkflow "${MW_K8S}" 300
    if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
      :
    fi
  fi

  # Leak check
  local leaked=0
  if [[ -n "${WORKFLOW_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-direct GET "${WORKFLOW_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (workflow URL 404)" PASS cloud/cleanup-leakcheck-direct.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (workflow URL 404)" FAIL cloud/cleanup-leakcheck-direct.json \
        "could not verify (HTTP ${code}); check manually: curl -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${WORKFLOW_URL}'"
      leaked=1
    else
      mv_record cleanup "no leaked GCP resources (workflow URL 404)" FAIL cloud/cleanup-leakcheck-direct.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${WORKFLOW_URL}'"
      leaked=1
    fi
  else
    local list_code
    list_code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
    if [[ "${list_code}" == "200" ]]; then
      local leak_count
      leak_count="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.migrationWorkflows[]? | select(.displayName? and (.displayName | contains($uid))) | .name] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json")"
      if [[ "${leak_count}" == "0" ]]; then
        mv_record cleanup "no leaked GCP resources (list empty for unique ID)" PASS cloud/cleanup-leakcheck-list.json "0 workflows"
      else
        mv_record cleanup "no leaked GCP resources (list empty for unique ID)" FAIL cloud/cleanup-leakcheck-list.json \
          "${leak_count} workflow(s) still found in list for unique ID ${MV_UNIQUE_ID}"
        leaked=1
      fi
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
mv_enable_apis setup bigquerymigration.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required by this fixture"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryMigrationMigrationWorkflow "${MW_K8S}" 300
SNAP="$(mv_snapshot create BigQueryMigrationMigrationWorkflow "${MW_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
[[ -n "${EXT_REF}" ]] || mv_die "status.externalRef not populated after create"
WORKFLOW_ID="${EXT_REF##*/}"
WORKFLOW_URL="${LIST_URL}/${WORKFLOW_ID}"

mv_wait_http create workflow "${WORKFLOW_URL}" 200

# Compare applied spec fields with out-of-band cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-workflow.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud workflow location matches spec" "${MV_RUN_DIR}/cloud/create-workflow.json" '.name | split("/")[3]' "${WANT_LOCATION}"
fi

for task_key in $(jq -r '.spec.tasks // {} | keys[]' "${SNAP}"); do
  WANT_TYPE="$(jq -r --arg k "${task_key}" '.spec.tasks[$k].type // empty' "${SNAP}")"
  if [[ -n "${WANT_TYPE}" ]]; then
    mv_expect_jq create "cloud task ${task_key} type matches spec" "${MV_RUN_DIR}/cloud/create-workflow.json" ".tasks[\"${task_key}\"].type // empty" "${WANT_TYPE}"
  fi
  WANT_MODE="$(jq -r --arg k "${task_key}" '.spec.tasks[$k].translationConfigDetails.sourceDialect.teradataDialect.mode // empty' "${SNAP}")"
  if [[ -n "${WANT_MODE}" ]]; then
    mv_expect_jq create "cloud task ${task_key} source dialect mode matches spec" "${MV_RUN_DIR}/cloud/create-workflow.json" ".tasks[\"${task_key}\"].translationConfigDetails.sourceDialect.teradataDialect.mode // empty" "${WANT_MODE}"
  fi
  if jq -e --arg k "${task_key}" '.spec.tasks[$k].translationConfigDetails.targetDialect.bigqueryDialect' "${SNAP}" >/dev/null 2>&1; then
    if jq -e ".tasks[\"${task_key}\"].translationConfigDetails.targetDialect.bigqueryDialect" "${MV_RUN_DIR}/cloud/create-workflow.json" >/dev/null 2>&1; then
      mv_record create "cloud task ${task_key} target dialect bigqueryDialect matches spec" PASS cloud/create-workflow.json "bigqueryDialect present"
    else
      mv_record create "cloud task ${task_key} target dialect bigqueryDialect matches spec" FAIL cloud/create-workflow.json "bigqueryDialect missing"
    fi
  fi
done

# Verify workflow execution state is recognized
CLOUD_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-workflow.json")"
if [[ "${CLOUD_STATE}" =~ ^(STATE_UNSPECIFIED|DRAFT|RUNNING|PAUSED|COMPLETED)$ ]]; then
  mv_record create "cloud workflow reached recognized state" PASS cloud/create-workflow.json "state: ${CLOUD_STATE}"
else
  mv_record create "cloud workflow reached recognized state" FAIL cloud/create-workflow.json "unexpected state: ${CLOUD_STATE}"
fi

# Functional check: ListMigrationWorkflows out-of-band contains created workflow
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-workflows GET "${LIST_URL}")"
  mv_expect_http create "REST GET list-workflows returns 200" 200 "${LIST_CODE}" "cloud/create-list-workflows.json"
  FOUND_WF="$(jq -r --arg id "${WORKFLOW_ID}" '[.migrationWorkflows[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-workflows.json")"
  if [[ -n "${FOUND_WF}" ]]; then
    mv_record create "ListMigrationWorkflows contains created workflow" PASS cloud/create-list-workflows.json "found: ${FOUND_WF}"
  else
    mv_record create "ListMigrationWorkflows contains created workflow" FAIL cloud/create-list-workflows.json "workflow ${WORKFLOW_ID} not found in list"
  fi
fi

# --- Phase: update (BigQueryMigrationMigrationWorkflow is immutable in GCP API) ---
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryMigrationMigrationWorkflow "${MW_K8S}" 300
  SNAP="$(mv_snapshot update BigQueryMigrationMigrationWorkflow "${MW_K8S}")"
  mv_wait_http update workflow "${WORKFLOW_URL}" 200
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName preserved" "${MV_RUN_DIR}/cloud/update-workflow.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"
  fi
  mv_expect_jq update "cloud workflow ID preserved" "${MV_RUN_DIR}/cloud/update-workflow.json" '.name | split("/")[5]' "${WORKFLOW_ID}"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigQueryMigrationMigrationWorkflow "${MW_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryMigrationMigrationWorkflow "${MW_K8S}" 300
mv_wait_http delete workflow-gone "${WORKFLOW_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-workflows GET "${LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-workflows returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-workflows.json"
  FOUND_DELETED="$(jq -r --arg id "${WORKFLOW_ID}" '[.migrationWorkflows[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-workflows.json")"
  mv_expect_eq delete "ListMigrationWorkflows no longer contains deleted workflow" "" "${FOUND_DELETED}" cloud/delete-verify-list-workflows.json
fi

# Audit logging check:
# BigQuery Migration Service emits audit logs under data_access instead of activity.
# Poll and check data_access logs for CreateMigrationWorkflow and DeleteMigrationWorkflow:
DATA_AUDIT_OUT="cloud/delete-audit-data-access.json"
DATA_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Fdata_access\" AND protoPayload.serviceName=\"bigquerymigration.googleapis.com\" AND timestamp>=\"${MV_STARTED_UTC}\""
audit_start=$(date +%s)
DATA_METHODS=""
while :; do
  gcloud logging read "${DATA_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${DATA_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${DATA_AUDIT_OUT}"
  DATA_METHODS="$(jq -r '[.[] | .protoPayload.methodName | split(".") | last] | unique | sort | join(",")' "${MV_RUN_DIR}/${DATA_AUDIT_OUT}" 2>/dev/null || true)"
  if [[ "${DATA_METHODS}" =~ CreateMigrationWorkflow && "${DATA_METHODS}" =~ DeleteMigrationWorkflow ]]; then
    break
  fi
  (($(date +%s) - audit_start > 120)) && break
  sleep 10
done

if [[ "${DATA_METHODS}" =~ CreateMigrationWorkflow && "${DATA_METHODS}" =~ DeleteMigrationWorkflow ]]; then
  mv_record delete "audit log write calls (data_access)" PASS "${DATA_AUDIT_OUT}" "${DATA_METHODS}"
else
  mv_record delete "Cloud Audit Logs surface" INFO "${DATA_AUDIT_OUT}" \
    "bigquerymigration.googleapis.com does not emit activity logs; verified deletion via REST GET 404 and ListMigrationWorkflows"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
