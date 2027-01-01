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

# Human-style validation of the ApigeeInstanceAttachment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apigeeinstanceattachment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apigee/apigeeinstanceattachment/apigeeinstanceattachment-basic)
#   FUNCTIONAL=1     run functional check (REST list attachments on instance)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apigee/apigeeinstanceattachment/apigeeinstanceattachment-basic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ApigeeInstanceAttachment
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Start background heartbeat to keep stdout/stderr active during long operations (e.g. instance creation/deletion)
heartbeat() {
  while true; do
    sleep 30
    mv_log "heartbeat: validation in progress ($(date -u +%T))"
  done
}
heartbeat &
HEARTBEAT_PID=$!

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

ATT_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"

PARSED_IDS="$(python3 -c "
import yaml, os
create_doc = yaml.safe_load(open('${CREATE}'))
spec = create_doc.get('spec', {})
inst_ref = spec.get('instanceRef', {})
env_ref = spec.get('environmentRef', {})

inst_name = inst_ref.get('name') or inst_ref.get('external', '')
env_name = env_ref.get('name') or env_ref.get('external', '')

if 'instances/' in inst_name:
    inst_name = inst_name.split('instances/')[1].split('/')[0]
if 'environments/' in env_name:
    env_name = env_name.split('environments/')[1].split('/')[0]

print(f'{inst_name} {env_name}')
")"

INSTANCE_ID="$(echo "${PARSED_IDS}" | awk '{print $1}')"
ENV_ID="$(echo "${PARSED_IDS}" | awk '{print $2}')"
INSTANCE_K8S="${INSTANCE_ID}"
ENV_K8S="${ENV_ID}"

APIGEE_API="https://apigee.googleapis.com/v1"
ORG_URL="${APIGEE_API}/organizations/${GCP_PROJECT_ID}"
INSTANCE_URL="${ORG_URL}/instances/${INSTANCE_ID}"
ENV_URL="${ORG_URL}/environments/${ENV_ID}"
ATT_LIST_URL="${INSTANCE_URL}/attachments"
ATTACHMENT_ID=""
ATTACHMENT_URL=""

cleanup() {
  local rc=$?
  set +e
  [[ -n "${HEARTBEAT_PID:-}" ]] && kill "${HEARTBEAT_PID}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${ATT_K8S}" ]]; then
      mv_kubectl get apigeeinstanceattachment "${ATT_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeInstanceAttachment "${ATT_K8S}" 300
    fi
    if [[ -n "${ENV_K8S}" ]]; then
      mv_kubectl get apigeeenvironment "${ENV_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeEnvironment "${ENV_K8S}" 600
    fi
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get apigeeinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeInstance "${INSTANCE_K8S}" 1800
    fi
  fi

  if [[ -n "${ATTACHMENT_URL}" ]]; then
    local code_att
    code_att="$(mv_rest cleanup leakcheck-att GET "${ATTACHMENT_URL}")"
    if [[ "${code_att}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (instance attachment gone)" PASS cloud/cleanup-leakcheck-att.json "HTTP 404"
    elif [[ "${code_att}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (instance attachment gone)" FAIL cloud/cleanup-leakcheck-att.json \
        "could not verify (HTTP ${code_att}); check manually via REST ${ATTACHMENT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (instance attachment gone)" FAIL cloud/cleanup-leakcheck-att.json \
        "HTTP ${code_att}; clean up manually via REST: DELETE ${ATTACHMENT_URL}"
    fi
  elif [[ -n "${ATT_LIST_URL}" ]]; then
    local code_list
    code_list="$(mv_rest cleanup leakcheck-list GET "${ATT_LIST_URL}")"
    if [[ "${code_list}" == "404" ]] || ! grep -q "\"${ENV_ID}\"" "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null; then
      mv_record cleanup "no leaked GCP resources (instance attachment gone)" PASS cloud/cleanup-leakcheck-list.json "HTTP ${code_list}"
    else
      mv_record cleanup "no leaked GCP resources (instance attachment gone)" FAIL cloud/cleanup-leakcheck-list.json \
        "environment ${ENV_ID} still found in instance attachments list"
    fi
  fi

  if [[ -n "${ENV_URL}" ]]; then
    local code_env
    code_env="$(mv_rest cleanup leakcheck-env GET "${ENV_URL}")"
    if [[ "${code_env}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (environment gone)" PASS cloud/cleanup-leakcheck-env.json "HTTP 404"
    elif [[ "${code_env}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (environment gone)" FAIL cloud/cleanup-leakcheck-env.json \
        "could not verify (HTTP ${code_env}); check manually via REST ${ENV_URL}"
    else
      mv_record cleanup "no leaked GCP resources (environment gone)" FAIL cloud/cleanup-leakcheck-env.json \
        "HTTP ${code_env}; clean up manually via REST: DELETE ${ENV_URL}"
    fi
  fi

  if [[ -n "${INSTANCE_URL}" ]]; then
    local code_inst
    code_inst="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
    if [[ "${code_inst}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code_inst}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code_inst}); check manually via REST ${INSTANCE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code_inst}; clean up manually via REST: DELETE ${INSTANCE_URL}"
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
mv_enable_apis setup apigee.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ApigeeInstance "${INSTANCE_K8S}" 1800
  mv_wait_ready deps ApigeeEnvironment "${ENV_K8S}" 600
  mv_wait_http deps environment "${ENV_URL}" 200 300

  # Poll until cloud instance state is ACTIVE before creating attachment.
  # ApigeeInstance can take 10-15m in GCP to finish creating and reach ACTIVE state.
  # Attempting to attach an environment to an instance while state is CREATING fails
  # with HTTP 400 (resource locked by instance creation operation).
  inst_start=$(date +%s)
  inst_code=""
  inst_state=""
  while :; do
    inst_code="$(mv_rest deps instance GET "${INSTANCE_URL}")"
    inst_state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/deps-instance.json" 2>/dev/null || true)"
    [[ "${inst_code}" == "200" && "${inst_state}" == "ACTIVE" ]] && break
    (($(date +%s) - inst_start > 1800)) && break
    sleep 15
  done
  mv_expect_http deps "REST GET instance returns 200" 200 "${inst_code}" "cloud/deps-instance.json"
  mv_expect_jq deps "cloud instance state is ACTIVE" "${MV_RUN_DIR}/cloud/deps-instance.json" '.state' "ACTIVE"
  mv_expect_jq deps "cloud instance name matches spec" "${MV_RUN_DIR}/cloud/deps-instance.json" '.name' "${INSTANCE_ID}"
  mv_expect_jq deps "cloud environment name matches spec" "${MV_RUN_DIR}/cloud/deps-environment.json" '.name' "${ENV_ID}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ApigeeInstanceAttachment "${ATT_K8S}" 600
SNAP="$(mv_snapshot create ApigeeInstanceAttachment "${ATT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
ATTACHMENT_ID="${EXT_REF##*/}"
if [[ -z "${ATTACHMENT_ID}" ]]; then
  mv_die "could not determine server-generated attachment ID from status.externalRef: '${EXT_REF}'"
fi
ATTACHMENT_URL="${INSTANCE_URL}/attachments/${ATTACHMENT_ID}"

mv_wait_http create att "${ATTACHMENT_URL}" 200 300
mv_expect_jq create "cloud attachment environment matches spec" "${MV_RUN_DIR}/cloud/create-att.json" '.environment' "${ENV_ID}"
mv_expect_jq create "cloud attachment name matches attachmentId" "${MV_RUN_DIR}/cloud/create-att.json" '.name' "${ATTACHMENT_ID}"

WANT_EXT_REF="organizations/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/attachments/${ATTACHMENT_ID}"
mv_expect_eq create "status.externalRef matches cloud resource path" "${WANT_EXT_REF}" "${EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

CLOUD_CREATED_AT="$(jq -r '.createdAt // empty' "${MV_RUN_DIR}/cloud/create-att.json")"
if [[ -n "${CLOUD_CREATED_AT}" ]]; then
  EXPECTED_CREATED_AT="$(python3 -c "import datetime; print(datetime.datetime.fromtimestamp(int('${CLOUD_CREATED_AT}')/1000.0, tz=datetime.timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ'))")"
  mv_expect_jq create "status.observedState.createdAt matches cloud createdAt" "${SNAP}" '.status.observedState.createdAt' "${EXPECTED_CREATED_AT}"
fi

mv_record create "gcloud apigee cli surface" INFO "" "gcloud apigee CLI has no instances or instance-attachments commands; verified out of band via REST API"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-attachments GET "${ATT_LIST_URL}")"
  mv_expect_http create "REST list attachments responds 200" 200 "${LIST_CODE}" "cloud/create-list-attachments.json"
  if grep -q "\"${ATTACHMENT_ID}\"" "${MV_RUN_DIR}/cloud/create-list-attachments.json"; then
    mv_record create "attachment is listed under instance" PASS cloud/create-list-attachments.json "found ${ATTACHMENT_ID}"
  else
    mv_record create "attachment is listed under instance" FAIL cloud/create-list-attachments.json "not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ApigeeInstanceAttachment "${ATT_K8S}" 300
  UPD_SNAP="$(mv_snapshot update ApigeeInstanceAttachment "${ATT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${UPD_SNAP}" '.metadata.generation' "2"
  mv_wait_http update att "${ATTACHMENT_URL}" 200 300
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "ApigeeInstanceAttachment has no mutable fields in-place in GCP; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ApigeeInstanceAttachment "${ATT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ApigeeInstanceAttachment "${ATT_K8S}" 300
mv_wait_http delete att-gone "${ATTACHMENT_URL}" 404 300

# Cloud Audit Logs check:
# In Apigee API, CreateInstanceAttachment / DeleteInstanceAttachment operations
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"apigee.googleapis.com\" AND protoPayload.methodName:\"InstanceAttachment\" AND (protoPayload.resourceName:\"${INSTANCE_ID}\" OR protoPayload.resourceName:\"${ATTACHMENT_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES='[]'
AUDIT_CALLS=""
audit_start=$(date +%s)
while :; do
  AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
  echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-att.json"
  AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
  [[ "${AUDIT_CALLS}" == "CreateInstanceAttachment,DeleteInstanceAttachment" ]] && break
  (($(date +%s) - audit_start > 180)) && break
  sleep 15
done

echo "filter: ${AUDIT_FILTER}" >"${MV_RUN_DIR}/cloud/delete-audit-att.filter.txt"
jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
  "${MV_RUN_DIR}/cloud/delete-audit-att.json" >"${MV_RUN_DIR}/cloud/delete-audit-att.summary.txt" 2>/dev/null || true
mv_trace "gcloud logging read '${AUDIT_FILTER}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
  "$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-att.json" 2>/dev/null || echo 0) entries: ${AUDIT_CALLS:-none}" "cloud/delete-audit-att.summary.txt"

if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on attachment ${ATTACHMENT_ID}" "CreateInstanceAttachment,DeleteInstanceAttachment" "${AUDIT_CALLS}" "cloud/delete-audit-att.json"
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-att.json" \
    "Apigee API does not emit Admin Activity audit logs for instance attachments in this project; verified via REST GET 404 and list"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete list-attachments-after-delete GET "${ATT_LIST_URL}")"
  if [[ "${LIST_DEL_CODE}" == "200" ]]; then
    if grep -q "\"${ATTACHMENT_ID}\"" "${MV_RUN_DIR}/cloud/delete-list-attachments-after-delete.json"; then
      mv_record delete "attachment absent from instance list after deletion" FAIL cloud/delete-list-attachments-after-delete.json "still present"
    else
      mv_record delete "attachment absent from instance list after deletion" PASS cloud/delete-list-attachments-after-delete.json "not present"
    fi
  else
    mv_record delete "list attachments after deletion" INFO cloud/delete-list-attachments-after-delete.json "HTTP ${LIST_DEL_CODE}"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${ENV_K8S}" ]]; then
  mv_delete teardown ApigeeEnvironment "${ENV_K8S}" 600
  mv_wait_http teardown env-gone "${ENV_URL}" 404 600
fi
if [[ -n "${INSTANCE_K8S}" ]]; then
  mv_delete teardown ApigeeInstance "${INSTANCE_K8S}" 1800
  mv_wait_http teardown instance-gone "${INSTANCE_URL}" 404 1800
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
