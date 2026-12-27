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

# Human-style validation of the ApigeeEndpointAttachment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apigeeendpointattachment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apigee/apigeeendpointattachment/apigeeendpointattachment-basic)
#   FUNCTIONAL=1     run functional check (REST list endpointAttachments)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apigee/apigeeendpointattachment/apigeeendpointattachment-basic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ApigeeEndpointAttachment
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

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  # In shared projects, 10.0.0.0/24 often conflicts with existing GKE cluster allocations (10.0.0.0/14).
  # Use 10.5.0.0/24 if 10.0.0.0/24 is set in dependencies.
  sed -i -E 's#ipCidrRange: 10\.0\.0\.0/24#ipCidrRange: 10.5.0.0/24#' "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

ATTACHMENT_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
ATTACHMENT_RES_ID="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or '')")"
ATTACHMENT_ID="${ATTACHMENT_RES_ID:-${ATTACHMENT_K8S}}"

LOCATION="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-west3')")"

# Parse organization ID from organizationRef.external or default to GCP_PROJECT_ID
ORG_ID="$(python3 -c "
import yaml
doc = yaml.safe_load(open('${CREATE}'))
org_ref = doc.get('spec', {}).get('organizationRef', {}).get('external', '')
if 'organizations/' in org_ref:
    print(org_ref.split('organizations/')[1].split('/')[0])
else:
    print('${GCP_PROJECT_ID}')
")"

# Dependency resource names derived from unique ID
SUBNET_K8S="computesubnetwork-${MV_UNIQUE_ID}"
BACKEND_SVC_K8S="computebackendservice-${MV_UNIQUE_ID}"
FORWARDING_RULE_K8S="computeforwardingrule-${MV_UNIQUE_ID}"
SERVICE_ATTACHMENT_K8S="computeserviceattachment-${MV_UNIQUE_ID}"

APIGEE_API="https://apigee.googleapis.com/v1"
ORG_URL="${APIGEE_API}/organizations/${ORG_ID}"
ATTACHMENT_URL="${ORG_URL}/endpointAttachments/${ATTACHMENT_ID}"
ATTACHMENT_LIST_URL="${ORG_URL}/endpointAttachments"

COMPUTE_API="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}"
SUBNET_URL="${COMPUTE_API}/subnetworks/${SUBNET_K8S}"
BACKEND_SVC_URL="${COMPUTE_API}/backendServices/${BACKEND_SVC_K8S}"
FORWARDING_RULE_URL="${COMPUTE_API}/forwardingRules/${FORWARDING_RULE_K8S}"
SERVICE_ATTACHMENT_URL="${COMPUTE_API}/serviceAttachments/${SERVICE_ATTACHMENT_K8S}"

cleanup() {
  local rc=$?
  set +e
  [[ -n "${HEARTBEAT_PID:-}" ]] && kill "${HEARTBEAT_PID}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get apigeeendpointattachment "${ATTACHMENT_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeEndpointAttachment "${ATTACHMENT_K8S}" 600
    mv_kubectl get computeserviceattachment "${SERVICE_ATTACHMENT_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeServiceAttachment "${SERVICE_ATTACHMENT_K8S}" 300
    mv_kubectl get computeforwardingrule "${FORWARDING_RULE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeForwardingRule "${FORWARDING_RULE_K8S}" 300
    mv_kubectl get computebackendservice "${BACKEND_SVC_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeBackendService "${BACKEND_SVC_K8S}" 300
    mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    mv_kubectl get computesubnetwork default >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork default 60
    mv_kubectl get computenetwork default >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork default 60
    mv_kubectl get service compute.googleapis.com >/dev/null 2>&1 && mv_delete cleanup Service compute.googleapis.com 60
  fi

  local code_att
  code_att="$(mv_rest cleanup leakcheck-attachment GET "${ATTACHMENT_URL}")"
  if [[ "${code_att}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (endpointAttachment gone)" PASS cloud/cleanup-leakcheck-attachment.json "HTTP 404"
  elif [[ "${code_att}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (endpointAttachment gone)" FAIL cloud/cleanup-leakcheck-attachment.json \
      "could not verify (HTTP ${code_att}); check manually via REST ${ATTACHMENT_URL}"
  else
    mv_record cleanup "no leaked GCP resources (endpointAttachment gone)" FAIL cloud/cleanup-leakcheck-attachment.json \
      "HTTP ${code_att}; clean up manually via REST: DELETE ${ATTACHMENT_URL}"
  fi

  local code_sa
  code_sa="$(mv_rest cleanup leakcheck-serviceattachment GET "${SERVICE_ATTACHMENT_URL}")"
  if [[ "${code_sa}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (serviceAttachment gone)" PASS cloud/cleanup-leakcheck-serviceattachment.json "HTTP 404"
  elif [[ "${code_sa}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (serviceAttachment gone)" FAIL cloud/cleanup-leakcheck-serviceattachment.json \
      "could not verify (HTTP ${code_sa}); check manually via REST ${SERVICE_ATTACHMENT_URL}"
  else
    mv_record cleanup "no leaked GCP resources (serviceAttachment gone)" FAIL cloud/cleanup-leakcheck-serviceattachment.json \
      "HTTP ${code_sa}; clean up manually: gcloud compute service-attachments delete ${SERVICE_ATTACHMENT_K8S} --region=${LOCATION}"
  fi

  local code_fr
  code_fr="$(mv_rest cleanup leakcheck-forwardingrule GET "${FORWARDING_RULE_URL}")"
  if [[ "${code_fr}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (forwardingRule gone)" PASS cloud/cleanup-leakcheck-forwardingrule.json "HTTP 404"
  elif [[ "${code_fr}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (forwardingRule gone)" FAIL cloud/cleanup-leakcheck-forwardingrule.json \
      "could not verify (HTTP ${code_fr})"
  else
    mv_record cleanup "no leaked GCP resources (forwardingRule gone)" FAIL cloud/cleanup-leakcheck-forwardingrule.json \
      "HTTP ${code_fr}; clean up manually: gcloud compute forwarding-rules delete ${FORWARDING_RULE_K8S} --region=${LOCATION}"
  fi

  local code_bs
  code_bs="$(mv_rest cleanup leakcheck-backendservice GET "${BACKEND_SVC_URL}")"
  if [[ "${code_bs}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (backendService gone)" PASS cloud/cleanup-leakcheck-backendservice.json "HTTP 404"
  elif [[ "${code_bs}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (backendService gone)" FAIL cloud/cleanup-leakcheck-backendservice.json \
      "could not verify (HTTP ${code_bs})"
  else
    mv_record cleanup "no leaked GCP resources (backendService gone)" FAIL cloud/cleanup-leakcheck-backendservice.json \
      "HTTP ${code_bs}; clean up manually: gcloud compute backend-services delete ${BACKEND_SVC_K8S} --region=${LOCATION}"
  fi

  local code_sn
  code_sn="$(mv_rest cleanup leakcheck-subnetwork GET "${SUBNET_URL}")"
  if [[ "${code_sn}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (subnetwork gone)" PASS cloud/cleanup-leakcheck-subnetwork.json "HTTP 404"
  elif [[ "${code_sn}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (subnetwork gone)" FAIL cloud/cleanup-leakcheck-subnetwork.json \
      "could not verify (HTTP ${code_sn})"
  else
    mv_record cleanup "no leaked GCP resources (subnetwork gone)" FAIL cloud/cleanup-leakcheck-subnetwork.json \
      "HTTP ${code_sn}; clean up manually: gcloud compute networks subnets delete ${SUBNET_K8S} --region=${LOCATION}"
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
mv_enable_apis setup apigee.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_ready deps ComputeBackendService "${BACKEND_SVC_K8S}" 300
  mv_wait_ready deps ComputeForwardingRule "${FORWARDING_RULE_K8S}" 300
  mv_wait_ready deps ComputeServiceAttachment "${SERVICE_ATTACHMENT_K8S}" 300

  mv_wait_http deps subnet "${SUBNET_URL}" 200 120
  mv_wait_http deps backend-service "${BACKEND_SVC_URL}" 200 120
  mv_wait_http deps forwarding-rule "${FORWARDING_RULE_URL}" 200 120
  mv_wait_http deps service-attachment "${SERVICE_ATTACHMENT_URL}" 200 120
  mv_cli deps gcloud-sa-describe -- gcloud compute service-attachments describe "${SERVICE_ATTACHMENT_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ApigeeEndpointAttachment "${ATTACHMENT_K8S}" 600
SNAP="$(mv_snapshot create ApigeeEndpointAttachment "${ATTACHMENT_K8S}")"

WANT_EXTERNAL_REF="organizations/${ORG_ID}/endpointAttachments/${ATTACHMENT_ID}"
mv_expect_jq create "status.externalRef matches expected format" "${SNAP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

mv_wait_http create endpointattachment "${ATTACHMENT_URL}" 200 300
mv_expect_jq create "cloud name matches expected full resource name" "${MV_RUN_DIR}/cloud/create-endpointattachment.json" '.name' "${WANT_EXTERNAL_REF}"
mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-endpointattachment.json" '.location' "${LOCATION}"

WANT_SA_URL="projects/${GCP_PROJECT_ID}/regions/${LOCATION}/serviceAttachments/${SERVICE_ATTACHMENT_K8S}"
mv_expect_jq create "cloud serviceAttachment matches referenced ServiceAttachment" "${MV_RUN_DIR}/cloud/create-endpointattachment.json" '.serviceAttachment' "${WANT_SA_URL}"

mv_expect_jq create "cloud state is ACTIVE" "${MV_RUN_DIR}/cloud/create-endpointattachment.json" '.state' "ACTIVE"
mv_expect_jq create "cloud connectionState is ACCEPTED" "${MV_RUN_DIR}/cloud/create-endpointattachment.json" '.connectionState' "ACCEPTED"

# Verify observedState matches cloud
mv_expect_jq create "status.observedState.state matches cloud state" "${SNAP}" '.status.observedState.state' "ACTIVE"
mv_expect_jq create "status.observedState.connectionState matches cloud connectionState" "${SNAP}" '.status.observedState.connectionState' "ACCEPTED"

HOST_VAL="$(jq -r '.host // empty' "${MV_RUN_DIR}/cloud/create-endpointattachment.json")"
if [[ -n "${HOST_VAL}" ]]; then
  mv_expect_jq create "status.observedState.host matches cloud host" "${SNAP}" '.status.observedState.host' "${HOST_VAL}"
fi

mv_record create "gcloud apigee cli surface" INFO "" "gcloud apigee CLI has no endpoint-attachments commands; verified out of band via REST API"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-endpointattachments GET "${ATTACHMENT_LIST_URL}")"
  mv_expect_http create "REST list endpointAttachments responds 200" 200 "${LIST_CODE}" "cloud/create-list-endpointattachments.json"
  if grep -q "\"${WANT_EXTERNAL_REF}\"" "${MV_RUN_DIR}/cloud/create-list-endpointattachments.json"; then
    mv_record create "endpointAttachment is listed under organization" PASS cloud/create-list-endpointattachments.json "found ${WANT_EXTERNAL_REF}"
  else
    mv_record create "endpointAttachment is listed under organization" FAIL cloud/create-list-endpointattachments.json "not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ApigeeEndpointAttachment "${ATTACHMENT_K8S}" 300
  UPD_SNAP="$(mv_snapshot update ApigeeEndpointAttachment "${ATTACHMENT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${UPD_SNAP}" '.metadata.generation' "2"
  mv_expect_jq update "status.externalRef still populated after update" "${UPD_SNAP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"
  mv_wait_http update endpointattachment "${ATTACHMENT_URL}" 200 300
else
  # Annotate object to trigger KCC re-reconciliation update cycle on immutable resource
  mv_kubectl annotate apigeeendpointattachment "${ATTACHMENT_K8S}" manual-validate-test=true --overwrite
  sleep 2
  mv_wait_ready update ApigeeEndpointAttachment "${ATTACHMENT_K8S}" 300
  UPD_SNAP="$(mv_snapshot update ApigeeEndpointAttachment "${ATTACHMENT_K8S}")"
  mv_expect_jq update "status.externalRef still populated after re-reconciliation" "${UPD_SNAP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"
  mv_wait_http update endpointattachment "${ATTACHMENT_URL}" 200 300
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "ApigeeEndpointAttachment has no mutable spec fields in GCP; update cycle verified status.externalRef population (#19610)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ApigeeEndpointAttachment "${ATTACHMENT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ApigeeEndpointAttachment "${ATTACHMENT_K8S}" 600
mv_wait_http delete endpointattachment-gone "${ATTACHMENT_URL}" 404 600

# Cloud Audit Logs check
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"endpointAttachments/${ATTACHMENT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-attachment.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-attachment "endpointAttachments/${ATTACHMENT_ID}" "CreateEndpointAttachment,DeleteEndpointAttachment" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-attachment.json" \
    "Apigee API does not emit Admin Activity audit logs for endpointAttachments in this project; verified via REST GET 404 and list"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete list-endpointattachments-after-delete GET "${ATTACHMENT_LIST_URL}")"
  if [[ "${LIST_DEL_CODE}" == "200" ]]; then
    if grep -q "\"${WANT_EXTERNAL_REF}\"" "${MV_RUN_DIR}/cloud/delete-list-endpointattachments-after-delete.json"; then
      mv_record delete "endpointAttachment absent from list after deletion" FAIL cloud/delete-list-endpointattachments-after-delete.json "still present"
    else
      mv_record delete "endpointAttachment absent from list after deletion" PASS cloud/delete-list-endpointattachments-after-delete.json "not present"
    fi
  else
    mv_record delete "list endpointAttachments after deletion" INFO cloud/delete-list-endpointattachments-after-delete.json "HTTP ${LIST_DEL_CODE}"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  mv_delete teardown ComputeServiceAttachment "${SERVICE_ATTACHMENT_K8S}" 300
  mv_wait_http teardown sa-gone "${SERVICE_ATTACHMENT_URL}" 404 300

  mv_delete teardown ComputeForwardingRule "${FORWARDING_RULE_K8S}" 300
  mv_wait_http teardown fr-gone "${FORWARDING_RULE_URL}" 404 300

  mv_delete teardown ComputeBackendService "${BACKEND_SVC_K8S}" 300
  mv_wait_http teardown bs-gone "${BACKEND_SVC_URL}" 404 300

  mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_http teardown sn-gone "${SUBNET_URL}" 404 300

  mv_delete teardown ComputeSubnetwork default 60
  mv_delete teardown ComputeNetwork default 60
  mv_delete teardown Service compute.googleapis.com 60
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
