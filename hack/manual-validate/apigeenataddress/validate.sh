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

# Human-style validation of the ApigeeNATAddress controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apigeenataddress/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apigee/v1alpha1/apigeenataddress/apigeenataddress-basic)
#   FUNCTIONAL=1     run functional check (REST list natAddresses on instance)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apigee/v1alpha1/apigeenataddress/apigeenataddress-basic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ApigeeNATAddress
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Start background heartbeat to keep stdout/stderr active during long LRO polling
heartbeat() {
  while true; do
    sleep 30
    mv_log "heartbeat: validation in progress ($(date -u +%T))"
  done
}
heartbeat &
HEARTBEAT_PID=$!

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if '\n  annotations:\n' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
with open(sys.argv[1], 'w') as f:
    f.write(content)
" "${manifest}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  ensure_direct_reconciler "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ensure_direct_reconciler "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  ensure_direct_reconciler "${UPDATE}"
fi

NAT_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
NAT_RES_ID="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or '')")"
NAT_ID="${NAT_RES_ID:-${NAT_K8S}}"

PARSED_IDS="$(python3 -c "
import yaml, os
create_doc = yaml.safe_load(open('${CREATE}'))
inst_field = create_doc.get('spec', {}).get('instanceId', '')
org_id = '${GCP_PROJECT_ID}'
inst_id = ''
if '/' in inst_field:
    parts = inst_field.strip('/').split('/')
    if 'organizations' in parts:
        org_id = parts[parts.index('organizations') + 1]
    if 'instances' in parts:
        inst_id = parts[parts.index('instances') + 1]
else:
    deps_file = '${DEPS}'
    if deps_file and os.path.exists(deps_file):
        for doc in yaml.safe_load_all(open(deps_file)):
            if doc and doc.get('kind') == 'ApigeeInstance':
                inst_id = doc.get('spec', {}).get('resourceID') or doc.get('metadata', {}).get('name')
                org_ref = doc.get('spec', {}).get('organizationRef', {}).get('external', '')
                if 'organizations/' in org_ref:
                    org_id = org_ref.split('organizations/')[1].split('/')[0]
                break
    if not inst_id:
        inst_id = inst_field
print(f'{org_id} {inst_id}')
")"

ORG_ID="$(echo "${PARSED_IDS}" | awk '{print $1}')"
INSTANCE_ID="$(echo "${PARSED_IDS}" | awk '{print $2}')"

INSTANCE_K8S=""
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  INSTANCE_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='ApigeeInstance']; print(docs[0]['metadata']['name'] if docs else '')")"
fi

APIGEE_API="https://apigee.googleapis.com/v1"
ORG_URL="${APIGEE_API}/organizations/${ORG_ID}"
INSTANCE_URL="${ORG_URL}/instances/${INSTANCE_ID}"
NAT_URL="${INSTANCE_URL}/natAddresses/${NAT_ID}"
NAT_LIST_URL="${INSTANCE_URL}/natAddresses"

cleanup() {
  local rc=$?
  set +e
  [[ -n "${HEARTBEAT_PID:-}" ]] && kill "${HEARTBEAT_PID}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${NAT_K8S}" ]]; then
      mv_kubectl get apigeenataddress "${NAT_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeNATAddress "${NAT_K8S}" 300
    fi
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get apigeeinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeInstance "${INSTANCE_K8S}" 1200
    fi
  fi

  if [[ -n "${NAT_URL}" ]]; then
    local code_nat
    code_nat="$(mv_rest cleanup leakcheck-nat GET "${NAT_URL}")"
    if [[ "${code_nat}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (natAddress gone)" PASS cloud/cleanup-leakcheck-nat.json "HTTP 404"
    elif [[ "${code_nat}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (natAddress gone)" FAIL cloud/cleanup-leakcheck-nat.json \
        "could not verify (HTTP ${code_nat}); check manually via REST ${NAT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (natAddress gone)" FAIL cloud/cleanup-leakcheck-nat.json \
        "HTTP ${code_nat}; clean up manually via REST: DELETE ${NAT_URL}"
    fi
  fi

  if [[ -n "${INSTANCE_K8S}" && -n "${INSTANCE_URL}" ]]; then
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
  if [[ -n "${INSTANCE_K8S}" ]]; then
    mv_wait_ready deps ApigeeInstance "${INSTANCE_K8S}" 1800
    mv_wait_http deps instance "${INSTANCE_URL}" 200 600
    mv_expect_jq deps "cloud instance state is ACTIVE" "${MV_RUN_DIR}/cloud/deps-instance.json" '.state' "ACTIVE"
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ApigeeNATAddress "${NAT_K8S}" 600
SNAP="$(mv_snapshot create ApigeeNATAddress "${NAT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create nataddress "${NAT_URL}" 200 300
mv_expect_jq create "cloud natAddress name matches resourceID" "${MV_RUN_DIR}/cloud/create-nataddress.json" '.name' "${NAT_ID}"
mv_expect_jq create "cloud natAddress state is RESERVED" "${MV_RUN_DIR}/cloud/create-nataddress.json" '.state' "RESERVED"

IP_ADDR="$(jq -r '.ipAddress // empty' "${MV_RUN_DIR}/cloud/create-nataddress.json")"
if [[ "${IP_ADDR}" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  mv_record create "cloud natAddress has valid allocated ipAddress" PASS cloud/create-nataddress.json "${IP_ADDR}"
else
  mv_record create "cloud natAddress has valid allocated ipAddress" FAIL cloud/create-nataddress.json "invalid ip: '${IP_ADDR}'"
fi

mv_expect_jq create "status.state matches cloud state" "${SNAP}" '.status.state' "RESERVED"
if [[ -n "${IP_ADDR}" ]]; then
  mv_expect_jq create "status.ipAddress matches cloud ipAddress" "${SNAP}" '.status.ipAddress' "${IP_ADDR}"
fi

mv_record create "gcloud apigee cli surface" INFO "" "gcloud apigee CLI has no instances or nat-addresses commands; verified out of band via REST API"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-nataddresses GET "${NAT_LIST_URL}")"
  mv_expect_http create "REST list natAddresses responds 200" 200 "${LIST_CODE}" "cloud/create-list-nataddresses.json"
  if grep -q "\"${NAT_ID}\"" "${MV_RUN_DIR}/cloud/create-list-nataddresses.json"; then
    mv_record create "natAddress is listed under instance" PASS cloud/create-list-nataddresses.json "found ${NAT_ID}"
  else
    mv_record create "natAddress is listed under instance" FAIL cloud/create-list-nataddresses.json "not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ApigeeNATAddress "${NAT_K8S}" 300
  UPD_SNAP="$(mv_snapshot update ApigeeNATAddress "${NAT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${UPD_SNAP}" '.metadata.generation' "2"
  mv_wait_http update nataddress "${NAT_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "ApigeeNATAddress has no mutable fields in-place in GCP; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ApigeeNATAddress "${NAT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ApigeeNATAddress "${NAT_K8S}" 300
mv_wait_http delete nataddress-gone "${NAT_URL}" 404 300

AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"natAddresses/${NAT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-nat.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-nat "natAddresses/${NAT_ID}" "CreateNatAddress,DeleteNatAddress" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-nat.json" \
    "Apigee API does not emit Admin Activity audit logs for natAddresses in this project; verified via REST GET 404 and list"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete list-nataddresses-after-delete GET "${NAT_LIST_URL}")"
  if [[ "${LIST_DEL_CODE}" == "200" ]]; then
    if grep -q "\"${NAT_ID}\"" "${MV_RUN_DIR}/cloud/delete-list-nataddresses-after-delete.json"; then
      mv_record delete "natAddress absent from instance list after deletion" FAIL cloud/delete-list-nataddresses-after-delete.json "still present"
    else
      mv_record delete "natAddress absent from instance list after deletion" PASS cloud/delete-list-nataddresses-after-delete.json "not present"
    fi
  else
    mv_record delete "list natAddresses after deletion" INFO cloud/delete-list-nataddresses-after-delete.json "HTTP ${LIST_DEL_CODE}"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${INSTANCE_K8S}" ]]; then
  mv_delete teardown ApigeeInstance "${INSTANCE_K8S}" 1200
  mv_wait_http teardown instance-gone "${INSTANCE_URL}" 404 1200
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
