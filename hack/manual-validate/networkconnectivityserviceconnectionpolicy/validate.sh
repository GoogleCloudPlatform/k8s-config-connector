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

# Human-style validation of the NetworkConnectivityServiceConnectionPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkconnectivityserviceconnectionpolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivityserviceconnectionpolicy/serviceconnectionpolicybasic)
#   FUNCTIONAL=0     skip functional checks (listing service connection policies via gcloud and REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivityserviceconnectionpolicy/serviceconnectionpolicybasic"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/serviceconnectionpolicy"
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

mv_init NetworkConnectivityServiceConnectionPolicy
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
POLICY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
POLICY_ID="${RESOURCE_ID:-${POLICY_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

NET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computenetwork|network)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"
SUBNET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computesubnetwork|subnet)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
SUBNET_ID="${SUBNET_K8S}"

POLICY_BASE="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionPolicies"
POLICY_URL="${POLICY_BASE}/${POLICY_ID}"
EXPECTED_POLICY_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionPolicies/${POLICY_ID}"
EXPECTED_NETWORK_URL="projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
EXPECTED_SUBNETWORK_URL="projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_ID}"

NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_ID}"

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
    mv_kubectl get networkconnectivityserviceconnectionpolicy "${POLICY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}" 300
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
  code="$(mv_rest cleanup leakcheck-policy GET "${POLICY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" PASS cloud/cleanup-leakcheck-policy.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-connectivity service-connection-policies describe ${POLICY_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "HTTP ${code}; clean up manually: gcloud network-connectivity service-connection-policies delete ${POLICY_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup networkconnectivity.googleapis.com compute.googleapis.com logging.googleapis.com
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
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot create NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_eq create "status.externalRef matches expected GCP path" "${EXPECTED_POLICY_NAME}" "$(jq -r '.status.externalRef // empty' "${SNAP}")" "${SNAP}"

WANT_SERVICE_CLASS="$(jq -r '.spec.serviceClass // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LIMIT="$(jq -r '.spec.pscConfig.limit // empty' "${SNAP}")"

mv_wait_http create policy "${POLICY_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-policy.json" '.name' "${EXPECTED_POLICY_NAME}"
if [[ -n "${WANT_SERVICE_CLASS}" ]]; then
  mv_expect_jq create "cloud serviceClass matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '.serviceClass' "${WANT_SERVICE_CLASS}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${NET_K8S}" ]]; then
  mv_expect_jq create "cloud network matches spec networkRef" "${MV_RUN_DIR}/cloud/create-policy.json" '.network' "${EXPECTED_NETWORK_URL}"
fi
if [[ -n "${SUBNET_K8S}" ]]; then
  mv_expect_jq create "cloud pscConfig subnetwork matches spec subnetworkRef" "${MV_RUN_DIR}/cloud/create-policy.json" '.pscConfig.subnetworks[0]' "${EXPECTED_SUBNETWORK_URL}"
fi
if [[ -n "${WANT_LIMIT}" ]]; then
  mv_expect_jq create "cloud pscConfig limit matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '(.pscConfig.limit | tostring)' "${WANT_LIMIT}"
fi

# Out-of-band check via gcloud CLI
mv_cli create gcloud-describe -- gcloud network-connectivity service-connection-policies describe "${POLICY_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_POLICY_NAME}"
if [[ -n "${WANT_SERVICE_CLASS}" ]]; then
  mv_expect_jq create "gcloud describe serviceClass matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.serviceClass' "${WANT_SERVICE_CLASS}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_LIMIT}" ]]; then
  mv_expect_jq create "gcloud describe pscConfig limit matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '(.pscConfig.limit | tostring)' "${WANT_LIMIT}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud network-connectivity service-connection-policies list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${POLICY_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created service connection policy" PASS cloud/create-gcloud-list.json "found ${POLICY_ID} in list"
  else
    mv_record create "gcloud list contains created service connection policy" FAIL cloud/create-gcloud-list.json "policy ${POLICY_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${POLICY_BASE}")"
  mv_expect_http create "REST GET list serviceConnectionPolicies returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_POLICY_NAME}" '[.serviceConnectionPolicies[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list serviceConnectionPolicies contains created policy" "${EXPECTED_POLICY_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}" 300
  SNAP="$(mv_snapshot update NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}")"
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
  mv_expect_eq update "status.externalRef remains intact after update" "${EXPECTED_POLICY_NAME}" "$(jq -r '.status.externalRef // empty' "${SNAP}")" "${SNAP}"

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LIMIT="$(jq -r '.spec.pscConfig.limit // empty' "${SNAP}")"

  mv_wait_http update policy "${POLICY_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new value" "${MV_RUN_DIR}/cloud/update-policy.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_LIMIT}" ]]; then
    mv_expect_jq update "cloud pscConfig limit updated to new value" "${MV_RUN_DIR}/cloud/update-policy.json" '(.pscConfig.limit | tostring)' "${WANT_UPDATED_LIMIT}"
  fi
  if [[ -n "${WANT_SERVICE_CLASS}" ]]; then
    mv_expect_jq update "cloud serviceClass remains unchanged" "${MV_RUN_DIR}/cloud/update-policy.json" '.serviceClass' "${WANT_SERVICE_CLASS}"
  fi
  if [[ -n "${NET_K8S}" ]]; then
    mv_expect_jq update "cloud network remains unchanged" "${MV_RUN_DIR}/cloud/update-policy.json" '.network' "${EXPECTED_NETWORK_URL}"
  fi
  if [[ -n "${SUBNET_K8S}" ]]; then
    mv_expect_jq update "cloud subnetwork remains unchanged" "${MV_RUN_DIR}/cloud/update-policy.json" '.pscConfig.subnetworks[0]' "${EXPECTED_SUBNETWORK_URL}"
  fi

  mv_cli update gcloud-describe -- gcloud network-connectivity service-connection-policies describe "${POLICY_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "gcloud describe description updated to new value" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_LIMIT}" ]]; then
    mv_expect_jq update "gcloud describe pscConfig limit updated to new value" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '(.pscConfig.limit | tostring)' "${WANT_UPDATED_LIMIT}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkConnectivityServiceConnectionPolicy "${POLICY_K8S}" 300
mv_wait_http delete policy-gone "${POLICY_URL}" 404
mv_expect_audit delete audit-policy "serviceConnectionPolicies/${POLICY_ID}" "CreateServiceConnectionPolicy,UpdateServiceConnectionPolicy,DeleteServiceConnectionPolicy"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud network-connectivity service-connection-policies list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${POLICY_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "service connection policy removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "service connection policy removed from gcloud list" FAIL cloud/delete-gcloud-list.json "policy ${POLICY_ID} still listed"
  fi

  LIST_CODE="$(mv_rest delete rest-list GET "${POLICY_BASE}")"
  mv_expect_http delete "REST GET list serviceConnectionPolicies returns 200" 200 "${LIST_CODE}" "cloud/delete-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_POLICY_NAME}" '[.serviceConnectionPolicies[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list.json")"
  mv_expect_eq delete "service connection policy removed from REST list" "" "${FOUND_NAME}" cloud/delete-rest-list.json
fi

# --- Phase: teardown ---------------------------------------------------------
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
