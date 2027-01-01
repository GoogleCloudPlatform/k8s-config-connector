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

# Human-style validation of the ApigeeInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apigeeinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apigee/apigeeinstance/apigeeinstance-full)
#   FUNCTIONAL=1     run functional check (REST list instances, attachments, natAddresses)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apigee/apigeeinstance/apigeeinstance-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ApigeeInstance
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Start background heartbeat to keep stdout/stderr active during long operations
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

# Normalize CEL boolean expressions (e.g. '&&' -> 'and', '||' -> 'or') for comparison,
# as Apigee API server-side normalizes CEL boolean operators to their word form ('and'/'or').
normalize_cel_filter() {
  local expr="$1"
  python3 -c "
import sys, re
s = sys.argv[1]
if not s:
    print('')
    sys.exit(0)
tokens = re.split(r'(\"[^\"\\\\]*(?:\\\\.[^\"\\\\]*)*\"|\'[^\'\\\\]*(?:\\\\.[^\'\\\\]*)*\')', s)
for i in range(0, len(tokens), 2):
    tokens[i] = re.sub(r'\s*&&\s*', ' and ', tokens[i])
    tokens[i] = re.sub(r'\s*\|\|\s*', ' or ', tokens[i])
result = ''.join(tokens)
print(re.sub(r'\s+', ' ', result).strip())
" "${expr}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ensure_direct_reconciler "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  ensure_direct_reconciler "${UPDATE}"
fi

INSTANCE_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
INSTANCE_RES_ID="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or '')")"
INSTANCE_ID="${INSTANCE_RES_ID:-${INSTANCE_K8S}}"

PARSED_ORG="$(python3 -c "
import yaml
create_doc = yaml.safe_load(open('${CREATE}'))
org_ref = create_doc.get('spec', {}).get('organizationRef', {}).get('external', '')
org_id = '${GCP_PROJECT_ID}'
if 'organizations/' in org_ref:
    org_id = org_ref.split('organizations/')[1].split('/')[0]
print(org_id)
")"
ORG_ID="${PARSED_ORG:-${GCP_PROJECT_ID}}"

SVCID_K8S=""
IAM_K8S=""
KEYRING_K8S=""
CRYPTOKEY_K8S=""
KEYRING_ID=""
CRYPTOKEY_ID=""
KEYRING_LOC=""

if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  SVCID_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='ServiceIdentity']; print(docs[0]['metadata']['name'] if docs else '')")"
  IAM_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='IAMPolicyMember']; print(docs[0]['metadata']['name'] if docs else '')")"
  KEYRING_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='KMSKeyRing']; print(docs[0]['metadata']['name'] if docs else '')")"
  CRYPTOKEY_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='KMSCryptoKey']; print(docs[0]['metadata']['name'] if docs else '')")"
  KEYRING_ID="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='KMSKeyRing']; print(docs[0].get('spec', {}).get('resourceID') or docs[0]['metadata']['name'] if docs else '')")"
  CRYPTOKEY_ID="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='KMSCryptoKey']; print(docs[0].get('spec', {}).get('resourceID') or docs[0]['metadata']['name'] if docs else '')")"
  KEYRING_LOC="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='KMSKeyRing']; print(docs[0].get('spec', {}).get('location', 'us-central1') if docs else '')")"
fi

APIGEE_API="https://apigee.googleapis.com/v1"
ORG_URL="${APIGEE_API}/organizations/${ORG_ID}"
INSTANCE_URL="${ORG_URL}/instances/${INSTANCE_ID}"
INSTANCE_LIST_URL="${ORG_URL}/instances"
INSTANCE_ATTACHMENTS_URL="${INSTANCE_URL}/attachments"
INSTANCE_NAT_URL="${INSTANCE_URL}/natAddresses"

KMS_API="https://cloudkms.googleapis.com/v1"
KEYRING_URL="${KMS_API}/projects/${GCP_PROJECT_ID}/locations/${KEYRING_LOC:-us-central1}/keyRings/${KEYRING_ID}"
CRYPTOKEY_URL="${KEYRING_URL}/cryptoKeys/${CRYPTOKEY_ID}"

wait_for_apigee_org_idle() {
  local timeout="${1:-1800}" start
  start=$(date +%s)
  mv_log "checking if Apigee organization ${ORG_ID} has in-progress instance operations..."
  while :; do
    local in_prog
    in_prog="$(python3 -c "
import subprocess, json, urllib.request
token = subprocess.check_output(['gcloud', 'auth', 'application-default', 'print-access-token']).decode().strip()
req = urllib.request.Request('${ORG_URL}/instances', headers={'Authorization': 'Bearer ' + token})
try:
    with urllib.request.urlopen(req) as resp:
        data = json.loads(resp.read().decode())
        instances = data.get('instances', [])
        transitioning = [i['name'] for i in instances if i.get('state') != 'ACTIVE']
        print(len(transitioning))
except Exception:
    print(0)
")"
    if [[ "${in_prog}" == "0" ]]; then
      mv_log "Apigee organization ${ORG_ID} is idle (no in-progress instance operations)"
      break
    fi
    if (($(date +%s) - start > timeout)); then
      mv_log "timed out waiting for Apigee organization ${ORG_ID} to become idle"
      break
    fi
    mv_log "Apigee organization ${ORG_ID} has ${in_prog} transitioning instance(s); waiting 15s..."
    sleep 15
  done
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get apigeeinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeInstance "${INSTANCE_K8S}" 1800
    fi
    if [[ -n "${IAM_K8S}" ]]; then
      mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
    fi
    if [[ -n "${SVCID_K8S}" ]]; then
      mv_kubectl get serviceidentity "${SVCID_K8S}" >/dev/null 2>&1 && mv_delete cleanup ServiceIdentity "${SVCID_K8S}" 300
    fi
    if [[ -n "${CRYPTOKEY_K8S}" ]]; then
      mv_kubectl get kmscryptokey "${CRYPTOKEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    fi
    if [[ -n "${KEYRING_K8S}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "could not verify (HTTP ${code}); check manually via REST ${INSTANCE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "HTTP ${code}; clean up manually via REST: DELETE ${INSTANCE_URL}"
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || rc=1
  [[ -n "${HEARTBEAT_PID:-}" ]] && kill "${HEARTBEAT_PID}" 2>/dev/null || true
  exit ${rc}
}
trap cleanup EXIT

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup apigee.googleapis.com cloudkms.googleapis.com cloudresourcemanager.googleapis.com serviceusage.googleapis.com logging.googleapis.com

# Check the Apigee organization networking mode (VPC Peering vs PSC)
ORG_GET_CODE="$(mv_rest setup get-org GET "${ORG_URL}")"
if [[ "${ORG_GET_CODE}" == "200" ]]; then
  DISABLE_VPC_PEERING="$(jq -r '.disableVpcPeering // false' "${MV_RUN_DIR}/cloud/setup-get-org.json")"
  if [[ "${DISABLE_VPC_PEERING}" == "true" ]]; then
    mv_record setup "organization VPC peering mode" INFO cloud/setup-get-org.json "disableVpcPeering: true (ipRange/peeringCIDRRange are rejected by Apigee API in PSC mode)"
    # Strip ipRange and peeringCIDRRange from rendered manifests to comply with Apigee API contract
    python3 -c "
import sys, yaml
for p in ['${CREATE}', '${UPDATE}']:
    if not p:
        continue
    try:
        with open(p, 'r') as f:
            docs = list(yaml.safe_load_all(f))
        changed = False
        for doc in docs:
            if doc and doc.get('kind') == 'ApigeeInstance':
                spec = doc.get('spec', {})
                if 'ipRange' in spec:
                    del spec['ipRange']
                    changed = True
                if 'peeringCIDRRange' in spec:
                    del spec['peeringCIDRRange']
                    changed = True
        if changed:
            with open(p, 'w') as f:
                yaml.dump_all(docs, f)
    except Exception:
        pass
"
  else
    mv_record setup "organization VPC peering mode" INFO cloud/setup-get-org.json "disableVpcPeering: false (VPC peering mode active)"
  fi
fi

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${SVCID_K8S}" ]]; then
    mv_wait_ready deps ServiceIdentity "${SVCID_K8S}" 300
  fi
  if [[ -n "${IAM_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAM_K8S}" 300
  fi
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
    mv_wait_http deps keyring "${KEYRING_URL}" 200 120
  fi
  if [[ -n "${CRYPTOKEY_K8S}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    mv_wait_http deps cryptokey "${CRYPTOKEY_URL}" 200 120
  fi
else
  mv_record deps "dependencies" INFO "" "no dependencies required (Apigee organization already exists)"
fi

# Ensure Apigee organization is not locked by prior instance operations
wait_for_apigee_org_idle 1800

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ApigeeInstance "${INSTANCE_K8S}" 1800
SNAP="$(mv_snapshot create ApigeeInstance "${INSTANCE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "status.externalRef matches expected format" "${SNAP}" '.status.externalRef' "organizations/${ORG_ID}/instances/${INSTANCE_ID}"

mv_wait_http create instance "${INSTANCE_URL}" 200 300
WANT_NAME="$(jq -r '.spec.resourceID // .metadata.name' "${SNAP}")"
WANT_LOC="$(jq -r '.spec.location' "${SNAP}")"
WANT_DESC="$(jq -r '.spec.description' "${SNAP}")"
WANT_DISP="$(jq -r '.spec.displayName' "${SNAP}")"
WANT_IPRANGE="$(jq -r '.spec.ipRange // empty' "${SNAP}")"
WANT_PEERING_CIDR="$(jq -r '.spec.peeringCIDRRange // empty' "${SNAP}")"
WANT_LOGGING_FILTER="$(jq -r '.spec.accessLoggingConfig.filter' "${SNAP}")"

mv_expect_jq create "cloud instance name matches resourceID" "${MV_RUN_DIR}/cloud/create-instance.json" '.name' "${WANT_NAME}"
mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.location' "${WANT_LOC}"
mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.description' "${WANT_DESC}"
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.displayName' "${WANT_DISP}"

if [[ -n "${WANT_IPRANGE}" ]]; then
  mv_expect_jq create "cloud ipRange matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.ipRange' "${WANT_IPRANGE}"
fi
if [[ -n "${WANT_PEERING_CIDR}" ]]; then
  mv_expect_jq create "cloud peeringCidrRange matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.peeringCidrRange' "${WANT_PEERING_CIDR}"
fi

if [[ -n "${WANT_LOGGING_FILTER}" ]]; then
  GOT_LOGGING_FILTER="$(jq -r '.accessLoggingConfig.filter // empty' "${MV_RUN_DIR}/cloud/create-instance.json")"
  NORM_WANT_FILTER="$(normalize_cel_filter "${WANT_LOGGING_FILTER}")"
  NORM_GOT_FILTER="$(normalize_cel_filter "${GOT_LOGGING_FILTER}")"
  mv_expect_eq create "cloud accessLoggingConfig.filter matches spec" "${NORM_WANT_FILTER}" "${NORM_GOT_FILTER}" cloud/create-instance.json
fi
mv_expect_eq create "cloud accessLoggingConfig.enabled matches spec" "false" "$(jq -r '(.accessLoggingConfig.enabled // false) | tostring' "${MV_RUN_DIR}/cloud/create-instance.json")" cloud/create-instance.json

if [[ -n "${CRYPTOKEY_ID}" ]]; then
  EXPECTED_KMS="projects/${GCP_PROJECT_ID}/locations/${KEYRING_LOC:-us-central1}/keyRings/${KEYRING_ID}/cryptoKeys/${CRYPTOKEY_ID}"
  mv_expect_eq create "cloud diskEncryptionKeyName matches spec" "${EXPECTED_KMS}" "$(jq -r '.diskEncryptionKeyName // empty' "${MV_RUN_DIR}/cloud/create-instance.json")" cloud/create-instance.json
fi

mv_expect_jq create "cloud instance state is ACTIVE" "${MV_RUN_DIR}/cloud/create-instance.json" '.state' "ACTIVE"
mv_expect_jq create "status.observedState.state matches cloud state" "${SNAP}" '.status.observedState.state' "ACTIVE"
mv_record create "cloud consumerAcceptList" INFO cloud/create-instance.json "$(jq -r '.consumerAcceptList // [] | join(",")' "${MV_RUN_DIR}/cloud/create-instance.json")"

mv_record create "gcloud apigee cli surface" INFO "" "gcloud apigee CLI has no instances command; verified out of band via REST API"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-instances GET "${INSTANCE_LIST_URL}")"
  mv_expect_http create "REST list instances responds 200" 200 "${LIST_CODE}" "cloud/create-list-instances.json"
  if grep -q "\"${INSTANCE_ID}\"" "${MV_RUN_DIR}/cloud/create-list-instances.json"; then
    mv_record create "instance is listed in organization instances" PASS cloud/create-list-instances.json "found ${INSTANCE_ID}"
  else
    mv_record create "instance is listed in organization instances" FAIL cloud/create-list-instances.json "not found in list"
  fi

  ATT_CODE="$(mv_rest create list-attachments GET "${INSTANCE_ATTACHMENTS_URL}")"
  mv_expect_http create "REST list instance attachments responds 200" 200 "${ATT_CODE}" "cloud/create-list-attachments.json"

  NAT_CODE="$(mv_rest create list-nataddresses GET "${INSTANCE_NAT_URL}")"
  mv_expect_http create "REST list instance natAddresses responds 200" 200 "${NAT_CODE}" "cloud/create-list-nataddresses.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  wait_for_apigee_org_idle 1800
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ApigeeInstance "${INSTANCE_K8S}" 1200
  UPD_SNAP="$(mv_snapshot update ApigeeInstance "${INSTANCE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${UPD_SNAP}" '.metadata.generation' "2"
  # Verifies status.externalRef is populated on Update() success path (commit 5aff461fc6)
  mv_expect_jq update "status.externalRef still matches after update" "${UPD_SNAP}" '.status.externalRef' "organizations/${ORG_ID}/instances/${INSTANCE_ID}"

  mv_wait_http update instance "${INSTANCE_URL}" 200 300
  WANT_UPD_FILTER="$(jq -r '.spec.accessLoggingConfig.filter // empty' "${UPD_SNAP}")"
  if [[ -n "${WANT_UPD_FILTER}" ]]; then
    GOT_UPD_FILTER="$(jq -r '.accessLoggingConfig.filter // empty' "${MV_RUN_DIR}/cloud/update-instance.json")"
    NORM_WANT_UPD_FILTER="$(normalize_cel_filter "${WANT_UPD_FILTER}")"
    NORM_GOT_UPD_FILTER="$(normalize_cel_filter "${GOT_UPD_FILTER}")"
    mv_expect_eq update "cloud accessLoggingConfig.filter updated to new spec" "${NORM_WANT_UPD_FILTER}" "${NORM_GOT_UPD_FILTER}" cloud/update-instance.json
  fi
  mv_expect_eq update "cloud accessLoggingConfig.enabled updated to true" "true" "$(jq -r '(.accessLoggingConfig.enabled // false) | tostring' "${MV_RUN_DIR}/cloud/update-instance.json")" cloud/update-instance.json

  WANT_CONSUMERS="$(jq -r '[.spec.consumerAcceptList[]?] | sort | join(",")' "${UPD_SNAP}")"
  if [[ -n "${WANT_CONSUMERS}" ]]; then
    if grep -q "${ORG_ID}" "${MV_RUN_DIR}/cloud/update-instance.json"; then
      mv_record update "cloud consumerAcceptList contains customer project" PASS cloud/update-instance.json "found ${ORG_ID}"
    else
      mv_record update "cloud consumerAcceptList contains customer project" FAIL cloud/update-instance.json "not found in list"
    fi
  fi

  # Verify unchanged fields remain intact
  mv_expect_jq update "cloud displayName unchanged" "${MV_RUN_DIR}/cloud/update-instance.json" '.displayName' "${WANT_DISP}"
  mv_expect_jq update "cloud description unchanged" "${MV_RUN_DIR}/cloud/update-instance.json" '.description' "${WANT_DESC}"
  mv_expect_jq update "cloud location unchanged" "${MV_RUN_DIR}/cloud/update-instance.json" '.location' "${WANT_LOC}"

  CREATED_AT="$(jq -r '.createdAt // empty' "${MV_RUN_DIR}/cloud/create-instance.json")"
  LAST_MOD_AT="$(jq -r '.lastModifiedAt // empty' "${MV_RUN_DIR}/cloud/update-instance.json")"
  mv_record update "createdAt / lastModifiedAt after update" INFO cloud/update-instance.json "createdAt: ${CREATED_AT}, lastModifiedAt: ${LAST_MOD_AT}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_UPD_CODE="$(mv_rest update list-instances GET "${INSTANCE_LIST_URL}")"
    mv_expect_http update "REST list instances responds 200 after update" 200 "${LIST_UPD_CODE}" "cloud/update-list-instances.json"
    if grep -q "\"${INSTANCE_ID}\"" "${MV_RUN_DIR}/cloud/update-list-instances.json"; then
      mv_record update "instance still listed in organization instances" PASS cloud/update-list-instances.json "found ${INSTANCE_ID}"
    else
      mv_record update "instance still listed in organization instances" FAIL cloud/update-list-instances.json "not found in list"
    fi
  fi
else
  mv_record update "no update manifest provided" INFO "${SNAP#"${MV_RUN_DIR}"/}" "update phase skipped"
fi

# Audit log check for ApigeeInstance:
# In Cloud Audit Logs:
# Filtering by protoPayload.serviceName="apigee.googleapis.com", methodName:"InstanceService",
# and "${instance_id}" catches CreateInstance, PatchInstance/UpdateInstance, and DeleteInstance,
# while ignoring background RuntimeService.ReportInstanceStatus calls and failed retries.
expect_instance_audit() {
  local phase="$1" label="$2" instance_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"apigee.googleapis.com\" AND protoPayload.methodName:\"InstanceService\" AND \"${instance_id}\" AND NOT protoPayload.status.code:* AND timestamp>=\"${MV_STARTED_UTC}\""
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
  mv_expect_eq "${phase}" "audit log write calls on ${instance_id}" "${want}" "${got}" "${out}"
}

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ApigeeInstance "${INSTANCE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ApigeeInstance "${INSTANCE_K8S}" 1800
mv_wait_http delete instance-gone "${INSTANCE_URL}" 404 1800

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete list-instances-after-delete GET "${INSTANCE_LIST_URL}")"
  if [[ "${LIST_DEL_CODE}" == "200" ]]; then
    if grep -q "\"${INSTANCE_ID}\"" "${MV_RUN_DIR}/cloud/delete-list-instances-after-delete.json"; then
      mv_record delete "instance absent from organization list after deletion" FAIL cloud/delete-list-instances-after-delete.json "still present"
    else
      mv_record delete "instance absent from organization list after deletion" PASS cloud/delete-list-instances-after-delete.json "not present"
    fi
  else
    mv_record delete "list instances after deletion" INFO cloud/delete-list-instances-after-delete.json "HTTP ${LIST_DEL_CODE}"
  fi
fi

# Audit logs check:
EXPECTED_AUDIT="CreateInstance,DeleteInstance"
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateInstance,UpdateInstance,DeleteInstance"
fi
expect_instance_audit delete audit-instance "${INSTANCE_ID}" "${EXPECTED_AUDIT}"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${IAM_K8S}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
fi
if [[ -n "${SVCID_K8S}" ]]; then
  mv_delete teardown ServiceIdentity "${SVCID_K8S}" 300
fi
if [[ -n "${CRYPTOKEY_K8S}" ]]; then
  mv_delete teardown KMSCryptoKey "${CRYPTOKEY_K8S}" 300
fi
if [[ -n "${KEYRING_K8S}" ]]; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
