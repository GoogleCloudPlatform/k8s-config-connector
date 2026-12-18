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

# Human-style validation of the NetworkServicesGateway controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkservicesgateway/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: networkservicesgateway-swp test fixture)
#   FUNCTIONAL=0     skip gcloud list checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkservices/v1beta1/networkservicesgateway/networkservicesgateway-swp"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkServicesGateway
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

# Ensure direct reconciler annotation is present on rendered NetworkServicesGateway manifests
ensure_direct_reconciler() {
  local file="$1"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or doc.get('kind') != 'NetworkServicesGateway':
        continue
    if 'metadata' not in doc or not doc['metadata']:
        doc['metadata'] = {}
    if 'annotations' not in doc['metadata'] or not doc['metadata']['annotations']:
        doc['metadata']['annotations'] = {}
    doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'
with open(sys.argv[1], 'w') as f:
    yaml.safe_dump_all(docs, f)
" "${file}"
}
ensure_direct_reconciler "${CREATE}"
[[ -n "${UPDATE}" ]] && ensure_direct_reconciler "${UPDATE}"

# Resource identifiers derived from fixture
GATEWAY_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
RESOURCE_ID="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID', ''))")"
GATEWAY_ID="${RESOURCE_ID:-${GATEWAY_K8S}}"

LOCATION="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location', 'us-central1'))")"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://networkservices.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/gateways"
GATEWAY_URL="${API_BASE}/${GATEWAY_ID}"
EXPECTED_GATEWAY_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/gateways/${GATEWAY_ID}"

# Identify dependencies if rendered
NETWORK_K8S=""
SUBNET_K8S=""
PROXY_SUBNET_K8S=""
CERT1_K8S=""
CERT2_K8S=""
POLICY1_K8S=""
POLICY2_K8S=""

if [[ -n "${DEPS}" ]]; then
  NETWORK_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='ComputeNetwork']; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  SUBNET_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='ComputeSubnetwork' and d['metadata']['name'].startswith('subnet-')]; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  PROXY_SUBNET_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='ComputeSubnetwork' and d['metadata']['name'].startswith('proxy-subnet-')]; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  CERT1_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='CertificateManagerCertificate' and d['metadata']['name'].startswith('cert-1-')]; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  CERT2_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='CertificateManagerCertificate' and d['metadata']['name'].startswith('cert-2-')]; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  POLICY1_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='NetworkSecurityGatewaySecurityPolicy' and d['metadata']['name'].startswith('policy-1-')]; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  POLICY2_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='NetworkSecurityGatewaySecurityPolicy' and d['metadata']['name'].startswith('policy-2-')]; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
fi

COMPUTE_BASE="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}"
NETWORK_URL="${COMPUTE_BASE}/global/networks/${NETWORK_K8S}"
SUBNET_URL="${COMPUTE_BASE}/regions/${LOCATION}/subnetworks/${SUBNET_K8S}"
PROXY_SUBNET_URL="${COMPUTE_BASE}/regions/${LOCATION}/subnetworks/${PROXY_SUBNET_K8S}"

CERT_BASE="https://certificatemanager.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/certificates"
CERT1_URL="${CERT_BASE}/${CERT1_K8S}"
CERT2_URL="${CERT_BASE}/${CERT2_K8S}"

POLICY_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/gatewaySecurityPolicies"
POLICY1_URL="${POLICY_BASE}/${POLICY1_K8S}"
POLICY2_URL="${POLICY_BASE}/${POLICY2_K8S}"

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
    if mv_kubectl get networkservicesgateway "${GATEWAY_K8S}" >/dev/null 2>&1; then
      mv_delete cleanup NetworkServicesGateway "${GATEWAY_K8S}" 600
      mv_wait_http cleanup gateway-gone "${GATEWAY_URL}" 404
    fi
    if [[ -n "${POLICY2_K8S}" ]]; then
      mv_kubectl get networksecuritygatewaysecuritypolicy "${POLICY2_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityGatewaySecurityPolicy "${POLICY2_K8S}" 300
    fi
    if [[ -n "${POLICY1_K8S}" ]]; then
      mv_kubectl get networksecuritygatewaysecuritypolicy "${POLICY1_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityGatewaySecurityPolicy "${POLICY1_K8S}" 300
    fi
    if [[ -n "${CERT2_K8S}" ]]; then
      mv_kubectl get certificatemanagercertificate "${CERT2_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CertificateManagerCertificate "${CERT2_K8S}" 300
    fi
    if [[ -n "${CERT1_K8S}" ]]; then
      mv_kubectl get certificatemanagercertificate "${CERT1_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CertificateManagerCertificate "${CERT1_K8S}" 300
    fi
    if [[ -n "${PROXY_SUBNET_K8S}" ]]; then
      mv_kubectl get computesubnetwork "${PROXY_SUBNET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeSubnetwork "${PROXY_SUBNET_K8S}" 300
    fi
    if [[ -n "${SUBNET_K8S}" ]]; then
      mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    fi
    if [[ -n "${NETWORK_K8S}" ]]; then
      for router in $(gcloud compute routers list --filter="network:${NETWORK_K8S}" --format="value(name)" --project="${GCP_PROJECT_ID}" 2>/dev/null || true); do
        [[ -n "${router}" ]] && gcloud compute routers delete "${router}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet || true
      done
      mv_kubectl get computenetwork "${NETWORK_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NETWORK_K8S}" 300
    fi
  fi

  # Leak checks via REST
  local code
  code="$(mv_rest cleanup leakcheck-gateway GET "${GATEWAY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (gateway gone)" PASS cloud/cleanup-leakcheck-gateway.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (gateway gone)" FAIL cloud/cleanup-leakcheck-gateway.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-services gateways describe ${GATEWAY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (gateway gone)" FAIL cloud/cleanup-leakcheck-gateway.json \
      "HTTP ${code}; clean up manually: gcloud network-services gateways delete ${GATEWAY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup \
  networkservices.googleapis.com \
  compute.googleapis.com \
  certificatemanager.googleapis.com \
  networksecurity.googleapis.com \
  logging.googleapis.com

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  [[ -n "${NETWORK_K8S}" ]] && mv_wait_ready deps ComputeNetwork "${NETWORK_K8S}" 300
  [[ -n "${SUBNET_K8S}" ]] && mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
  [[ -n "${PROXY_SUBNET_K8S}" ]] && mv_wait_ready deps ComputeSubnetwork "${PROXY_SUBNET_K8S}" 300
  [[ -n "${CERT1_K8S}" ]] && mv_wait_ready deps CertificateManagerCertificate "${CERT1_K8S}" 300
  [[ -n "${CERT2_K8S}" ]] && mv_wait_ready deps CertificateManagerCertificate "${CERT2_K8S}" 300
  [[ -n "${POLICY1_K8S}" ]] && mv_wait_ready deps NetworkSecurityGatewaySecurityPolicy "${POLICY1_K8S}" 300
  [[ -n "${POLICY2_K8S}" ]] && mv_wait_ready deps NetworkSecurityGatewaySecurityPolicy "${POLICY2_K8S}" 300

  [[ -n "${NETWORK_K8S}" ]] && mv_wait_http deps network "${NETWORK_URL}" 200
  [[ -n "${SUBNET_K8S}" ]] && mv_wait_http deps subnet "${SUBNET_URL}" 200
  [[ -n "${PROXY_SUBNET_K8S}" ]] && mv_wait_http deps proxy-subnet "${PROXY_SUBNET_URL}" 200
  [[ -n "${CERT1_K8S}" ]] && mv_wait_http deps cert1 "${CERT1_URL}" 200
  [[ -n "${CERT2_K8S}" ]] && mv_wait_http deps cert2 "${CERT2_URL}" 200
  [[ -n "${POLICY1_K8S}" ]] && mv_wait_http deps policy1 "${POLICY1_URL}" 200
  [[ -n "${POLICY2_K8S}" ]] && mv_wait_http deps policy2 "${POLICY2_URL}" 200

  # Ensure proxy subnet has reached READY state in GCP
  if [[ -n "${PROXY_SUBNET_K8S}" ]]; then
    start_sub=$(date +%s)
    while :; do
      mv_rest deps proxy-subnet-state GET "${PROXY_SUBNET_URL}" >/dev/null
      sub_state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/deps-proxy-subnet-state.json" 2>/dev/null || true)"
      [[ "${sub_state}" == "READY" ]] && break
      (($(date +%s) - start_sub > 120)) && break
      sleep 5
    done
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkServicesGateway "${GATEWAY_K8S}" 600
SNAP="$(mv_snapshot create NetworkServicesGateway "${GATEWAY_K8S}")"
mv_record create "status.conditions" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
  "$(jq -c '.status.conditions // []' "${SNAP}")"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_SCOPE="$(jq -r '.spec.scope // empty' "${SNAP}")"
WANT_PORTS="$(jq -c '.spec.ports // []' "${SNAP}")"
WANT_ROUTING_MODE="$(jq -r '.spec.routingMode // empty' "${SNAP}")"
WANT_NETWORK="$(jq -r '.spec.networkRef.name // .spec.networkRef.external // empty' "${SNAP}")"
WANT_SUBNET="$(jq -r '.spec.subnetworkRef.name // .spec.subnetworkRef.external // empty' "${SNAP}")"
WANT_CERT="$(jq -r '.spec.certificateRefs[0].name // .spec.certificateRefs[0].external // empty' "${SNAP}")"
WANT_POLICY="$(jq -r '.spec.gatewaySecurityPolicyRef.name // .spec.gatewaySecurityPolicyRef.external // empty' "${SNAP}")"

mv_wait_http create gateway "${GATEWAY_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-gateway.json" '.name' "${EXPECTED_GATEWAY_NAME}"

if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-gateway.json" '.description' "${WANT_DESC}"
fi
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-gateway.json" '.type' "${WANT_TYPE}"
fi
if [[ -n "${WANT_SCOPE}" ]]; then
  mv_expect_jq create "cloud scope matches spec" "${MV_RUN_DIR}/cloud/create-gateway.json" '.scope' "${WANT_SCOPE}"
fi
if [[ "${WANT_PORTS}" != "[]" ]]; then
  GOT_PORTS="$(jq -c '.ports // []' "${MV_RUN_DIR}/cloud/create-gateway.json")"
  mv_expect_eq create "cloud ports match spec" "${WANT_PORTS}" "${GOT_PORTS}" cloud/create-gateway.json
fi
if [[ -n "${WANT_ROUTING_MODE}" ]]; then
  # routingMode proto3 default enum value (EXPLICIT_ROUTING_MODE = 0) is omitted in REST JSON responses
  mv_expect_jq create "cloud routingMode matches spec" "${MV_RUN_DIR}/cloud/create-gateway.json" '(.routingMode // "EXPLICIT_ROUTING_MODE")' "${WANT_ROUTING_MODE}"
fi
if [[ -n "${WANT_NETWORK}" ]]; then
  GOT_NET="$(jq -r '.network // empty' "${MV_RUN_DIR}/cloud/create-gateway.json")"
  if [[ "${GOT_NET}" == *"${WANT_NETWORK}"* ]]; then
    mv_record create "cloud network matches spec" PASS cloud/create-gateway.json "${GOT_NET}"
  else
    mv_record create "cloud network matches spec" FAIL cloud/create-gateway.json "want containing ${WANT_NETWORK}, got ${GOT_NET}"
  fi
fi
if [[ -n "${WANT_SUBNET}" ]]; then
  GOT_SUBNET="$(jq -r '.subnetwork // empty' "${MV_RUN_DIR}/cloud/create-gateway.json")"
  if [[ "${GOT_SUBNET}" == *"${WANT_SUBNET}"* ]]; then
    mv_record create "cloud subnetwork matches spec" PASS cloud/create-gateway.json "${GOT_SUBNET}"
  else
    mv_record create "cloud subnetwork matches spec" FAIL cloud/create-gateway.json "want containing ${WANT_SUBNET}, got ${GOT_SUBNET}"
  fi
fi
if [[ -n "${WANT_CERT}" ]]; then
  GOT_CERT="$(jq -r '.certificateUrls[0] // empty' "${MV_RUN_DIR}/cloud/create-gateway.json")"
  if [[ "${GOT_CERT}" == *"${WANT_CERT}"* ]]; then
    mv_record create "cloud certificateUrls match spec" PASS cloud/create-gateway.json "${GOT_CERT}"
  else
    mv_record create "cloud certificateUrls match spec" FAIL cloud/create-gateway.json "want containing ${WANT_CERT}, got ${GOT_CERT}"
  fi
fi
if [[ -n "${WANT_POLICY}" ]]; then
  GOT_POLICY="$(jq -r '.gatewaySecurityPolicy // empty' "${MV_RUN_DIR}/cloud/create-gateway.json")"
  if [[ "${GOT_POLICY}" == *"${WANT_POLICY}"* ]]; then
    mv_record create "cloud gatewaySecurityPolicy matches spec" PASS cloud/create-gateway.json "${GOT_POLICY}"
  else
    mv_record create "cloud gatewaySecurityPolicy matches spec" FAIL cloud/create-gateway.json "want containing ${WANT_POLICY}, got ${GOT_POLICY}"
  fi
fi

# Server allocated IP addresses for SWP Gateway
GOT_ADDRS="$(jq -r '.addresses // [] | join(",")' "${MV_RUN_DIR}/cloud/create-gateway.json")"
if [[ -n "${GOT_ADDRS}" ]]; then
  mv_record create "cloud gateway allocated IP addresses" PASS cloud/create-gateway.json "${GOT_ADDRS}"
else
  mv_record create "cloud gateway allocated IP addresses" FAIL cloud/create-gateway.json "no addresses allocated"
fi

# Out of band gcloud describe
mv_cli create gcloud-describe-gateway -- gcloud network-services gateways describe "${GATEWAY_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-gateways -- gcloud network-services gateways list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  LIST_JSON="${MV_RUN_DIR}/cloud/create-gcloud-list-clean.json"
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-gateways.txt" "${LIST_JSON}"
  FOUND_GW="$(jq -r --arg name "${EXPECTED_GATEWAY_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${LIST_JSON}")"
  mv_expect_eq create "gateway listed via gcloud" "${EXPECTED_GATEWAY_NAME}" "${FOUND_GW}" cloud/create-gcloud-list-clean.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkServicesGateway "${GATEWAY_K8S}" 600
  SNAP="$(mv_snapshot update NetworkServicesGateway "${GATEWAY_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_CERT="$(jq -r '.spec.certificateRefs[0].name // .spec.certificateRefs[0].external // empty' "${SNAP}")"
  WANT_UPDATED_POLICY="$(jq -r '.spec.gatewaySecurityPolicyRef.name // .spec.gatewaySecurityPolicyRef.external // empty' "${SNAP}")"

  mv_wait_http update gateway "${GATEWAY_URL}" 200

  # Check changed mutable fields
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-gateway.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_CERT}" ]]; then
    GOT_UPDATED_CERT="$(jq -r '.certificateUrls[0] // empty' "${MV_RUN_DIR}/cloud/update-gateway.json")"
    if [[ "${GOT_UPDATED_CERT}" == *"${WANT_UPDATED_CERT}"* ]]; then
      mv_record update "cloud certificateUrls updated to new spec" PASS cloud/update-gateway.json "${GOT_UPDATED_CERT}"
    else
      mv_record update "cloud certificateUrls updated to new spec" FAIL cloud/update-gateway.json "want containing ${WANT_UPDATED_CERT}, got ${GOT_UPDATED_CERT}"
    fi
  fi
  if [[ -n "${WANT_UPDATED_POLICY}" ]]; then
    GOT_UPDATED_POLICY="$(jq -r '.gatewaySecurityPolicy // empty' "${MV_RUN_DIR}/cloud/update-gateway.json")"
    if [[ "${GOT_UPDATED_POLICY}" == *"${WANT_UPDATED_POLICY}"* ]]; then
      mv_record update "cloud gatewaySecurityPolicy updated to new spec" PASS cloud/update-gateway.json "${GOT_UPDATED_POLICY}"
    else
      mv_record update "cloud gatewaySecurityPolicy updated to new spec" FAIL cloud/update-gateway.json "want containing ${WANT_UPDATED_POLICY}, got ${GOT_UPDATED_POLICY}"
    fi
  fi

  # Check immutable fields remain intact after update
  if [[ -n "${WANT_NETWORK}" ]]; then
    GOT_NET="$(jq -r '.network // empty' "${MV_RUN_DIR}/cloud/update-gateway.json")"
    if [[ "${GOT_NET}" == *"${WANT_NETWORK}"* ]]; then
      mv_record update "cloud network intact after update" PASS cloud/update-gateway.json "${GOT_NET}"
    else
      mv_record update "cloud network intact after update" FAIL cloud/update-gateway.json "want containing ${WANT_NETWORK}, got ${GOT_NET}"
    fi
  fi
  if [[ -n "${WANT_SUBNET}" ]]; then
    GOT_SUBNET="$(jq -r '.subnetwork // empty' "${MV_RUN_DIR}/cloud/update-gateway.json")"
    if [[ "${GOT_SUBNET}" == *"${WANT_SUBNET}"* ]]; then
      mv_record update "cloud subnetwork intact after update" PASS cloud/update-gateway.json "${GOT_SUBNET}"
    else
      mv_record update "cloud subnetwork intact after update" FAIL cloud/update-gateway.json "want containing ${WANT_SUBNET}, got ${GOT_SUBNET}"
    fi
  fi
  if [[ -n "${WANT_ROUTING_MODE}" ]]; then
    # routingMode proto3 default enum value (EXPLICIT_ROUTING_MODE = 0) is omitted in REST JSON responses
    mv_expect_jq update "cloud routingMode intact after update" "${MV_RUN_DIR}/cloud/update-gateway.json" '(.routingMode // "EXPLICIT_ROUTING_MODE")' "${WANT_ROUTING_MODE}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkServicesGateway "${GATEWAY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkServicesGateway "${GATEWAY_K8S}" 600
mv_wait_http delete gateway-gone "${GATEWAY_URL}" 404
mv_expect_audit delete audit-gateway "gateways/${GATEWAY_ID}" "CreateGateway,UpdateGateway,DeleteGateway"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-gateways -- gcloud network-services gateways list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  LIST_JSON="${MV_RUN_DIR}/cloud/delete-gcloud-list-clean.json"
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-gateways.txt" "${LIST_JSON}"
  FOUND_GW="$(jq -r --arg name "${EXPECTED_GATEWAY_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${LIST_JSON}")"
  mv_expect_eq delete "gateway removed from gcloud list" "" "${FOUND_GW}" cloud/delete-gcloud-list-clean.json
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${POLICY2_K8S}" ]]; then
  mv_delete teardown NetworkSecurityGatewaySecurityPolicy "${POLICY2_K8S}" 300
  mv_wait_http teardown policy2-gone "${POLICY2_URL}" 404
fi
if [[ -n "${POLICY1_K8S}" ]]; then
  mv_delete teardown NetworkSecurityGatewaySecurityPolicy "${POLICY1_K8S}" 300
  mv_wait_http teardown policy1-gone "${POLICY1_URL}" 404
fi
if [[ -n "${CERT2_K8S}" ]]; then
  mv_delete teardown CertificateManagerCertificate "${CERT2_K8S}" 300
  mv_wait_http teardown cert2-gone "${CERT2_URL}" 404
fi
if [[ -n "${CERT1_K8S}" ]]; then
  mv_delete teardown CertificateManagerCertificate "${CERT1_K8S}" 300
  mv_wait_http teardown cert1-gone "${CERT1_URL}" 404
fi
if [[ -n "${PROXY_SUBNET_K8S}" ]]; then
  mv_delete teardown ComputeSubnetwork "${PROXY_SUBNET_K8S}" 300
  mv_wait_http teardown proxy-subnet-gone "${PROXY_SUBNET_URL}" 404
fi
if [[ -n "${SUBNET_K8S}" ]]; then
  mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_http teardown subnet-gone "${SUBNET_URL}" 404
fi
if [[ -n "${NETWORK_K8S}" ]]; then
  for router in $(gcloud compute routers list --filter="network:${NETWORK_K8S}" --format="value(name)" --project="${GCP_PROJECT_ID}" 2>/dev/null || true); do
    [[ -n "${router}" ]] && gcloud compute routers delete "${router}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet || true
  done
  mv_delete teardown ComputeNetwork "${NETWORK_K8S}" 300
  mv_wait_http teardown network-gone "${NETWORK_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
