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

# Human-style validation of the BigQueryConnectionConnection controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigqueryconnectionconnection/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/bigqueryconnection/v1beta1/bigqueryconnectionconnection/bigqueryconnectionconnectionfull)
#   FUNCTIONAL=0     skip the functional checks (bq describe, ls, and SA validation)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigqueryconnection/v1beta1/bigqueryconnectionconnection/bigqueryconnectionconnectionfull}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryConnectionConnection
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' "${src}" >"${dst}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

CONN_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="${LOCATION:-us-central1}"
CONN_ID=""
CONN_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigqueryconnectionconnection "${CONN_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryConnectionConnection "${CONN_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true --wait=true --timeout=300s >/dev/null 2>&1 || true
    fi
  fi
  if [[ -n "${CONN_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-conn GET "${CONN_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (connection gone)" PASS cloud/cleanup-leakcheck-conn.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (connection gone)" FAIL cloud/cleanup-leakcheck-conn.json \
        "could not verify (HTTP ${code}); check manually: bq show --connection --project_id=${GCP_PROJECT_ID} --location=${LOCATION} ${CONN_ID}"
    else
      mv_record cleanup "no leaked GCP resources (connection gone)" FAIL cloud/cleanup-leakcheck-conn.json \
        "HTTP ${code}; clean up manually: bq rm --connection -f --project_id=${GCP_PROJECT_ID} --location=${LOCATION} ${CONN_ID}"
    fi
  else
    mv_record cleanup "no leaked GCP resources" PASS "" "no cloud connection created"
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
mv_enable_apis setup bigqueryconnection.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for cloudResource connection"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryConnectionConnection "${CONN_K8S}" 300
SNAP="$(mv_snapshot create BigQueryConnectionConnection "${CONN_K8S}")"

STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
[[ -n "${STATUS_REF}" ]] || mv_die "status.externalRef was not populated on create"

CONN_ID="${STATUS_REF##*/}"
CONN_URL="https://bigqueryconnection.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONN_ID}"
WANT_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONN_ID}"

mv_expect_eq create "k8s status.externalRef matches canonical resource path" "${WANT_EXTERNAL_REF}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create conn "${CONN_URL}" 200
CREATE_RESP="${MV_RUN_DIR}/cloud/create-conn.json"

WANT_FRIENDLY_NAME="$(jq -r '.spec.friendlyName // empty' "${SNAP}")"
if [[ -n "${WANT_FRIENDLY_NAME}" ]]; then
  mv_expect_jq create "cloud friendlyName matches spec" "${CREATE_RESP}" '.friendlyName // empty' "${WANT_FRIENDLY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CREATE_RESP}" '.description // empty' "${WANT_DESCRIPTION}"
fi

if jq -e '.spec.cloudResource' "${SNAP}" >/dev/null 2>&1; then
  mv_expect_jq create "cloud cloudResource property exists" "${CREATE_RESP}" '(.cloudResource != null) | tostring' "true"
fi

# Out-of-band describe via bq
mv_cli create bq-show -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" show --format=prettyjson --connection "${CONN_ID}" || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-bq-show.txt" "${MV_RUN_DIR}/cloud/create-bq-show.json"
if [[ -n "${WANT_FRIENDLY_NAME}" ]]; then
  mv_expect_jq create "bq show connection returns matching friendlyName" "${MV_RUN_DIR}/cloud/create-bq-show.json" '.friendlyName // empty' "${WANT_FRIENDLY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "bq show connection returns matching description" "${MV_RUN_DIR}/cloud/create-bq-show.json" '.description // empty' "${WANT_DESCRIPTION}"
fi

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  SA_ID="$(jq -r '.cloudResource.serviceAccountId // empty' "${CREATE_RESP}")"
  if [[ -n "${SA_ID}" ]]; then
    mv_record create "functional check: cloud resource connection assigned service account" PASS "cloud/create-conn.json" "${SA_ID}"
  else
    mv_record create "functional check: cloud resource connection assigned service account" FAIL "cloud/create-conn.json" "no service account found in cloudResource"
  fi

  mv_cli create bq-ls -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" ls --connection --format=prettyjson || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-bq-ls.txt" "${MV_RUN_DIR}/cloud/create-bq-ls.json"
  if jq -e --arg id "${CONN_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-bq-ls.json" >/dev/null 2>&1; then
    mv_record create "functional check: bq ls --connection lists the connection" PASS cloud/create-bq-ls.json ""
  else
    mv_record create "functional check: bq ls --connection lists the connection" FAIL cloud/create-bq-ls.json "connection id not found in bq ls"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryConnectionConnection "${CONN_K8S}" 300
  SNAP_UPD="$(mv_snapshot update BigQueryConnectionConnection "${CONN_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  STATUS_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${STATUS_REF_UPD:-<none>}"
  mv_expect_eq update "k8s status.externalRef preserved on update" "${WANT_EXTERNAL_REF}" "${STATUS_REF_UPD}" "${SNAP_UPD#"${MV_RUN_DIR}"/}"

  mv_wait_http update conn "${CONN_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-conn.json"

  WANT_UPDATED_FRIENDLY_NAME="$(jq -r '.spec.friendlyName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPDATED_FRIENDLY_NAME}" ]]; then
    mv_expect_jq update "cloud friendlyName updated to new spec" "${UPDATE_RESP}" '.friendlyName // empty' "${WANT_UPDATED_FRIENDLY_NAME}"
  fi

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description // empty' "${WANT_UPDATED_DESC}"
  fi

  CREATE_T="$(jq -r '.creationTime // empty' "${CREATE_RESP}")"
  UPDATE_T="$(jq -r '.creationTime // empty' "${UPDATE_RESP}")"
  mv_record update "creationTime before/after update" INFO cloud/update-conn.json "${CREATE_T} -> ${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update bq-show -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" show --format=prettyjson --connection "${CONN_ID}" || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-bq-show.txt" "${MV_RUN_DIR}/cloud/update-bq-show.json"
    if [[ -n "${WANT_UPDATED_FRIENDLY_NAME}" ]]; then
      mv_expect_jq update "bq show connection reflects updated friendlyName" "${MV_RUN_DIR}/cloud/update-bq-show.json" '.friendlyName // empty' "${WANT_UPDATED_FRIENDLY_NAME}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady BigQueryConnectionConnection "${CONN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryConnectionConnection "${CONN_K8S}" 300
mv_wait_http delete conn-gone "${CONN_URL}" 404

# In BigQuery Connection API, CreateConnection logs with protoPayload.resourceName set to the
# parent location (projects/.../locations/...), while authorizationInfo.resourceAttributes.name
# contains the created connection path. UpdateConnection is logged twice by the service per update
# (pre-update and post-update states).
# Filtering protoPayload.resourceName on "connections/${CONN_ID}" catches UpdateConnection and DeleteConnection.
mv_expect_audit delete audit-conn "connections/${CONN_ID}" "UpdateConnection,UpdateConnection,DeleteConnection"

# Independently verify that CreateConnection was audited for this connection ID
CREATE_AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.methodName=\"google.cloud.bigquery.connection.v1.ConnectionService.CreateConnection\" AND protoPayload.authorizationInfo.resourceAttributes.name:\"connections/${CONN_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${CREATE_AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
  >"${MV_RUN_DIR}/cloud/delete-audit-create-conn.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-create-conn.json"
if [[ "$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-create-conn.json" 2>/dev/null || echo 0)" -ge 1 ]]; then
  mv_record delete "audit log records CreateConnection for connection" PASS cloud/delete-audit-create-conn.json ""
else
  mv_record delete "audit log records CreateConnection for connection" FAIL cloud/delete-audit-create-conn.json "CreateConnection audit entry not found"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete bq-show-deleted -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" show --connection "${CONN_ID}" || true
  if grep -qi 'not found' "${MV_RUN_DIR}/cloud/delete-bq-show-deleted.txt"; then
    mv_record delete "functional check: bq show connection reports not found after delete" PASS cloud/delete-bq-show-deleted.txt ""
  else
    mv_record delete "functional check: bq show connection reports not found after delete" INFO cloud/delete-bq-show-deleted.txt "see output"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_log "teardown: deleting dependencies"
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true --wait=true --timeout=300s >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
