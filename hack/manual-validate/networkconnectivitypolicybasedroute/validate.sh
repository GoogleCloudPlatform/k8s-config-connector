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

# Human-style validation of the NetworkConnectivityPolicyBasedRoute controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkconnectivitypolicybasedroute/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/policybasedroute)
#   FUNCTIONAL=0     skip functional checks (listing policy-based routes via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivitypolicybasedroute/networkconnectivitypolicybasedroute-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/policybasedroute"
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

mv_init NetworkConnectivityPolicyBasedRoute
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
PBR_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
PBR_ID="${RESOURCE_ID:-${PBR_K8S}}"

NET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*computenetwork-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"

PBR_BASE="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/policyBasedRoutes"
PBR_URL="${PBR_BASE}/${PBR_ID}"
EXPECTED_PBR_NAME="projects/${GCP_PROJECT_ID}/locations/global/policyBasedRoutes/${PBR_ID}"
EXPECTED_NETWORK_URL="projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"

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
    mv_kubectl get networkconnectivitypolicybasedroute "${PBR_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkConnectivityPolicyBasedRoute "${PBR_K8S}" 300
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-pbr GET "${PBR_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (policyBasedRoute gone)" PASS cloud/cleanup-leakcheck-pbr.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (policyBasedRoute gone)" FAIL cloud/cleanup-leakcheck-pbr.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-connectivity policy-based-routes describe ${PBR_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (policyBasedRoute gone)" FAIL cloud/cleanup-leakcheck-pbr.json \
      "HTTP ${code}; clean up manually: gcloud network-connectivity policy-based-routes delete ${PBR_ID} --project=${GCP_PROJECT_ID} --quiet"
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
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_http deps network "${NET_URL}" 200
  mv_cli deps gcloud-describe-network -- gcloud compute networks describe "${NET_ID}" --project="${GCP_PROJECT_ID}" --format=json
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkConnectivityPolicyBasedRoute "${PBR_K8S}" 300
SNAP="$(mv_snapshot create NetworkConnectivityPolicyBasedRoute "${PBR_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_PRIORITY="$(jq -r '.spec.priority // empty' "${SNAP}")"
WANT_NEXT_HOP_OTHER="$(jq -r '.spec.nextHopOtherRoutes // empty' "${SNAP}")"
WANT_DEST_RANGE="$(jq -r '.spec.filter.destRange // empty' "${SNAP}")"
WANT_SRC_RANGE="$(jq -r '.spec.filter.srcRange // empty' "${SNAP}")"
WANT_IP_PROTOCOL="$(jq -r '.spec.filter.ipProtocol // empty' "${SNAP}")"
WANT_PROTOCOL_VERSION="$(jq -r '.spec.filter.protocolVersion // empty' "${SNAP}")"
WANT_VM_TAGS="$(jq -r '[.spec.virtualMachine.tags[]?] | sort | join(",")' "${SNAP}")"
WANT_LABELS="$(jq -r '.spec.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"

mv_wait_http create pbr "${PBR_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-pbr.json" '.name' "${EXPECTED_PBR_NAME}"
mv_expect_jq create "cloud network matches spec networkRef" "${MV_RUN_DIR}/cloud/create-pbr.json" '.network' "${EXPECTED_NETWORK_URL}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_PRIORITY}" ]]; then
  mv_expect_jq create "cloud priority matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '(.priority | tostring)' "${WANT_PRIORITY}"
fi
if [[ -n "${WANT_NEXT_HOP_OTHER}" ]]; then
  mv_expect_jq create "cloud nextHopOtherRoutes matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '.nextHopOtherRoutes' "${WANT_NEXT_HOP_OTHER}"
fi
if [[ -n "${WANT_DEST_RANGE}" ]]; then
  mv_expect_jq create "cloud filter.destRange matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '.filter.destRange' "${WANT_DEST_RANGE}"
fi
if [[ -n "${WANT_SRC_RANGE}" ]]; then
  mv_expect_jq create "cloud filter.srcRange matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '.filter.srcRange' "${WANT_SRC_RANGE}"
fi
if [[ -n "${WANT_IP_PROTOCOL}" ]]; then
  mv_expect_jq create "cloud filter.ipProtocol matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '.filter.ipProtocol' "${WANT_IP_PROTOCOL}"
fi
if [[ -n "${WANT_PROTOCOL_VERSION}" ]]; then
  mv_expect_jq create "cloud filter.protocolVersion matches spec" "${MV_RUN_DIR}/cloud/create-pbr.json" '.filter.protocolVersion' "${WANT_PROTOCOL_VERSION}"
fi
if [[ -n "${WANT_VM_TAGS}" ]]; then
  GOT_VM_TAGS="$(jq -r '[.virtualMachine.tags[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-pbr.json")"
  mv_expect_eq create "cloud virtualMachine.tags match spec" "${WANT_VM_TAGS}" "${GOT_VM_TAGS}" cloud/create-pbr.json
fi
if [[ -n "${WANT_LABELS}" ]]; then
  GOT_LABELS="$(jq -r '.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${MV_RUN_DIR}/cloud/create-pbr.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-pbr.json
fi

mv_cli create gcloud-describe -- gcloud network-connectivity policy-based-routes describe "${PBR_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe network matches spec networkRef" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.network' "${EXPECTED_NETWORK_URL}"
if [[ -n "${WANT_PRIORITY}" ]]; then
  mv_expect_jq create "gcloud describe priority matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '(.priority | tostring)' "${WANT_PRIORITY}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud network-connectivity policy-based-routes list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${PBR_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created policy-based route" PASS cloud/create-gcloud-list.json "found ${PBR_ID} in list"
  else
    mv_record create "gcloud list contains created policy-based route" FAIL cloud/create-gcloud-list.json "policy-based route ${PBR_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${PBR_BASE}")"
  mv_expect_http create "REST GET list policyBasedRoutes returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_PBR_NAME}" '[.policyBasedRoutes[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list policyBasedRoutes contains created route" "${EXPECTED_PBR_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json

  mv_record create "data plane traffic routing" INFO "" "end-to-end packet forwarding requires deployed VMs and ILB forwarding rules; control plane list and describe verified out of band"
fi

# --- Phase: update (PolicyBasedRoute is immutable in GCP API) ----------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkConnectivityPolicyBasedRoute "${PBR_K8S}" 300
  SNAP="$(mv_snapshot update NetworkConnectivityPolicyBasedRoute "${PBR_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "NetworkConnectivityPolicyBasedRoute has no Update/Patch RPC in GCP API; update manifest verifies steady state reconciliation"

  mv_wait_http update pbr "${PBR_URL}" 200
  mv_expect_jq update "cloud network still matches spec networkRef" "${MV_RUN_DIR}/cloud/update-pbr.json" '.network' "${EXPECTED_NETWORK_URL}"
  if [[ -n "${WANT_PRIORITY}" ]]; then
    mv_expect_jq update "cloud priority remains unchanged" "${MV_RUN_DIR}/cloud/update-pbr.json" '(.priority | tostring)' "${WANT_PRIORITY}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkConnectivityPolicyBasedRoute "${PBR_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkConnectivityPolicyBasedRoute "${PBR_K8S}" 300
mv_wait_http delete pbr-gone "${PBR_URL}" 404
mv_expect_audit delete audit-pbr "policyBasedRoutes/${PBR_ID}" "CreatePolicyBasedRoute,DeletePolicyBasedRoute"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud network-connectivity policy-based-routes list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${PBR_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "policy-based route removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "policy-based route removed from gcloud list" FAIL cloud/delete-gcloud-list.json "policy-based route ${PBR_ID} still listed"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${NET_K8S}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network-gone "${NET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
