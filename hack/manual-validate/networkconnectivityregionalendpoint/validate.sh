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

# Human-style validation of the NetworkConnectivityRegionalEndpoint controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkconnectivityregionalendpoint/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivityregionalendpoint/networkconnectivityregionalendpoint-maximal)
#   FUNCTIONAL=0     skip functional checks (listing regional endpoints, checking PSC forwarding rule)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivityregionalendpoint/networkconnectivityregionalendpoint-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/regionalendpoint"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkConnectivityRegionalEndpoint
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

# Resource identifiers derived from fixture
REP_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
REP_ID="${RESOURCE_ID:-${REP_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

NET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computenetwork|network)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"
SUBNET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computesubnetwork|subnet)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
SUBNET_ID="${SUBNET_K8S}"
ADDR_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computeaddress|address)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
ADDR_ID="${ADDR_K8S}"

REP_BASE="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/regionalEndpoints"
REP_URL="${REP_BASE}/${REP_ID}"
EXPECTED_REP_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/regionalEndpoints/${REP_ID}"
EXPECTED_NETWORK_URL="projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
EXPECTED_SUBNETWORK_URL="projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_ID}"

NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_ID}"
ADDR_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/addresses/${ADDR_ID}"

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
    mv_kubectl get networkconnectivityregionalendpoint "${REP_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkConnectivityRegionalEndpoint "${REP_K8S}" 300
    if [[ -n "${ADDR_K8S}" ]]; then
      mv_kubectl get computeaddress "${ADDR_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeAddress "${ADDR_K8S}" 300
    fi
    if [[ -n "${SUBNET_K8S}" ]]; then
      mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    fi
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-rep GET "${REP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (regionalEndpoint gone)" PASS cloud/cleanup-leakcheck-rep.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (regionalEndpoint gone)" FAIL cloud/cleanup-leakcheck-rep.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-connectivity regional-endpoints describe ${REP_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (regionalEndpoint gone)" FAIL cloud/cleanup-leakcheck-rep.json \
      "HTTP ${code}; clean up manually: gcloud network-connectivity regional-endpoints delete ${REP_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${ADDR_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-address GET "${ADDR_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (compute address gone)" PASS cloud/cleanup-leakcheck-address.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (compute address gone)" FAIL cloud/cleanup-leakcheck-address.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute addresses describe ${ADDR_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (compute address gone)" FAIL cloud/cleanup-leakcheck-address.json \
        "HTTP ${code}; clean up manually: gcloud compute addresses delete ${ADDR_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${SUBNET_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-subnet GET "${SUBNET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (compute subnetwork gone)" PASS cloud/cleanup-leakcheck-subnet.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (compute subnetwork gone)" FAIL cloud/cleanup-leakcheck-subnet.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute networks subnets describe ${SUBNET_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (compute subnetwork gone)" FAIL cloud/cleanup-leakcheck-subnet.json \
        "HTTP ${code}; clean up manually: gcloud compute networks subnets delete ${SUBNET_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${NET_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (compute network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (compute network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute networks describe ${NET_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (compute network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "HTTP ${code}; clean up manually: gcloud compute networks delete ${NET_ID} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup networkconnectivity.googleapis.com compute.googleapis.com logging.googleapis.com cloudkms.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${NET_K8S}" ]]; then
    mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
    mv_wait_http deps network "${NET_URL}" 200
  fi
  if [[ -n "${SUBNET_K8S}" ]]; then
    mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
    mv_wait_http deps subnet "${SUBNET_URL}" 200
  fi
  if [[ -n "${ADDR_K8S}" ]]; then
    mv_wait_ready deps ComputeAddress "${ADDR_K8S}" 300
    mv_wait_http deps address "${ADDR_URL}" 200
    mv_cli deps gcloud-describe-address -- gcloud compute addresses describe "${ADDR_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  fi
fi

ASSIGNED_IP=""
if [[ -f "${MV_RUN_DIR}/cloud/deps-address.json" ]]; then
  ASSIGNED_IP="$(jq -r '.address // empty' "${MV_RUN_DIR}/cloud/deps-address.json")"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkConnectivityRegionalEndpoint "${REP_K8S}" 300
SNAP="$(mv_snapshot create NetworkConnectivityRegionalEndpoint "${REP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_eq create "status.externalRef matches expected GCP path" "${EXPECTED_REP_NAME}" "$(jq -r '.status.externalRef // empty' "${SNAP}")" "${SNAP}"

WANT_ACCESS_TYPE="$(jq -r '.spec.accessType // empty' "${SNAP}")"
WANT_TARGET_API="$(jq -r '.spec.targetGoogleAPI // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

mv_wait_http create rep "${REP_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-rep.json" '.name' "${EXPECTED_REP_NAME}"
if [[ -n "${WANT_ACCESS_TYPE}" ]]; then
  mv_expect_jq create "cloud accessType matches spec" "${MV_RUN_DIR}/cloud/create-rep.json" '.accessType' "${WANT_ACCESS_TYPE}"
fi
if [[ -n "${WANT_TARGET_API}" ]]; then
  mv_expect_jq create "cloud targetGoogleApi matches spec" "${MV_RUN_DIR}/cloud/create-rep.json" '.targetGoogleApi' "${WANT_TARGET_API}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-rep.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${NET_K8S}" ]]; then
  mv_expect_jq create "cloud network matches spec networkRef" "${MV_RUN_DIR}/cloud/create-rep.json" '.network' "${EXPECTED_NETWORK_URL}"
fi
if [[ -n "${SUBNET_K8S}" ]]; then
  mv_expect_jq create "cloud subnetwork matches spec subnetworkRef" "${MV_RUN_DIR}/cloud/create-rep.json" '.subnetwork' "${EXPECTED_SUBNETWORK_URL}"
fi
if [[ -n "${ADDR_K8S}" && -n "${ASSIGNED_IP}" ]]; then
  mv_expect_jq create "cloud address matches allocated IP" "${MV_RUN_DIR}/cloud/create-rep.json" '.address' "${ASSIGNED_IP}"
fi

mv_cli create gcloud-describe -- gcloud network-connectivity regional-endpoints describe "${REP_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_REP_NAME}"
if [[ -n "${WANT_ACCESS_TYPE}" ]]; then
  mv_expect_jq create "gcloud describe accessType matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.accessType' "${WANT_ACCESS_TYPE}"
fi
if [[ -n "${WANT_TARGET_API}" ]]; then
  mv_expect_jq create "gcloud describe targetGoogleApi matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.targetGoogleApi' "${WANT_TARGET_API}"
fi

PSC_FR_NAME=""
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud network-connectivity regional-endpoints list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${REP_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created regional endpoint" PASS cloud/create-gcloud-list.json "found ${REP_ID} in list"
  else
    mv_record create "gcloud list contains created regional endpoint" FAIL cloud/create-gcloud-list.json "regional endpoint ${REP_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${REP_BASE}")"
  mv_expect_http create "REST GET list regionalEndpoints returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_REP_NAME}" '[.regionalEndpoints[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list regionalEndpoints contains created endpoint" "${EXPECTED_REP_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json

  PSC_FR="$(jq -r '.pscForwardingRule // empty' "${MV_RUN_DIR}/cloud/create-rep.json")"
  if [[ -n "${PSC_FR}" ]]; then
    PSC_FR_NAME="${PSC_FR##*/}"
    mv_cli create gcloud-describe-psc-fr -- gcloud compute forwarding-rules describe "${PSC_FR_NAME}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-psc-fr.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-psc-fr.json"
    if [[ -n "${ASSIGNED_IP}" ]]; then
      mv_expect_jq create "PSC forwarding rule IP matches regional endpoint address" "${MV_RUN_DIR}/cloud/create-gcloud-describe-psc-fr.json" '.IPAddress' "${ASSIGNED_IP}"
    else
      mv_record create "PSC forwarding rule generated in cloud" PASS cloud/create-gcloud-describe-psc-fr.json "rule name ${PSC_FR_NAME}"
    fi
  fi
fi

# --- Phase: update (RegionalEndpoint is immutable in GCP API) ----------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkConnectivityRegionalEndpoint "${REP_K8S}" 300
  SNAP="$(mv_snapshot update NetworkConnectivityRegionalEndpoint "${REP_K8S}")"
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
  mv_expect_eq update "status.externalRef remains intact after update" "${EXPECTED_REP_NAME}" "$(jq -r '.status.externalRef // empty' "${SNAP}")" "${SNAP}"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "NetworkConnectivityRegionalEndpoint has no Update/Patch RPC in GCP API; update manifest verifies steady state reconciliation"

  mv_wait_http update rep "${REP_URL}" 200
  if [[ -n "${WANT_ACCESS_TYPE}" ]]; then
    mv_expect_jq update "cloud accessType remains unchanged" "${MV_RUN_DIR}/cloud/update-rep.json" '.accessType' "${WANT_ACCESS_TYPE}"
  fi
  if [[ -n "${WANT_TARGET_API}" ]]; then
    mv_expect_jq update "cloud targetGoogleApi remains unchanged" "${MV_RUN_DIR}/cloud/update-rep.json" '.targetGoogleApi' "${WANT_TARGET_API}"
  fi
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description remains unchanged" "${MV_RUN_DIR}/cloud/update-rep.json" '.description' "${WANT_DESCRIPTION}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkConnectivityRegionalEndpoint "${REP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkConnectivityRegionalEndpoint "${REP_K8S}" 300
mv_wait_http delete rep-gone "${REP_URL}" 404
mv_expect_audit delete audit-rep "regionalEndpoints/${REP_ID}" "CreateRegionalEndpoint,DeleteRegionalEndpoint"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud network-connectivity regional-endpoints list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${REP_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "regional endpoint removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "regional endpoint removed from gcloud list" FAIL cloud/delete-gcloud-list.json "regional endpoint ${REP_ID} still listed"
  fi

  if [[ -n "${PSC_FR_NAME}" ]]; then
    PSC_FR_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/forwardingRules/${PSC_FR_NAME}"
    mv_wait_http delete psc-fr-gone "${PSC_FR_URL}" 404
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${ADDR_K8S}" ]]; then
  mv_delete teardown ComputeAddress "${ADDR_K8S}" 300
  mv_wait_http teardown address-gone "${ADDR_URL}" 404
fi

if [[ -n "${SUBNET_K8S}" ]]; then
  mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_http teardown subnet-gone "${SUBNET_URL}" 404
fi

if [[ -n "${NET_K8S}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network-gone "${NET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
