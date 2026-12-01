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

# Human-style validation of the NetworkConnectivityServiceConnectionToken controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkconnectivityserviceconnectiontoken/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/serviceconnectiontoken)
#   FUNCTIONAL=0     skip functional checks (listing service connection tokens via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkconnectivity/v1alpha1/networkconnectivityserviceconnectiontoken/networkconnectivityserviceconnectiontoken-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/serviceconnectiontoken"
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

mv_init NetworkConnectivityServiceConnectionToken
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
TOKEN_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TOKEN_ID="${RESOURCE_ID:-${TOKEN_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

NET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computenetwork|network)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"

TOKEN_BASE="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionTokens"
TOKEN_URL="${TOKEN_BASE}/${TOKEN_ID}"
EXPECTED_TOKEN_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionTokens/${TOKEN_ID}"
EXPECTED_NETWORK_URL="projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get networkconnectivityserviceconnectiontoken "${TOKEN_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}" 300
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-token GET "${TOKEN_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (serviceConnectionToken gone)" PASS cloud/cleanup-leakcheck-token.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (serviceConnectionToken gone)" FAIL cloud/cleanup-leakcheck-token.json \
      "could not verify (HTTP ${code}); check manually: curl -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' ${TOKEN_URL}"
  else
    mv_record cleanup "no leaked GCP resources (serviceConnectionToken gone)" FAIL cloud/cleanup-leakcheck-token.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' ${TOKEN_URL}"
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
mv_wait_ready create NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}" 300
SNAP="$(mv_snapshot create NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABELS="$(jq -r '.spec.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"

mv_wait_http create token "${TOKEN_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-token.json" '.name' "${EXPECTED_TOKEN_NAME}"
mv_expect_jq create "cloud network matches spec networkRef" "${MV_RUN_DIR}/cloud/create-token.json" '.network' "${EXPECTED_NETWORK_URL}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-token.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_LABELS}" ]]; then
  GOT_LABELS="$(jq -r '.labels // {} | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${MV_RUN_DIR}/cloud/create-token.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-token.json
fi

# Verify generated token and timestamps are present in GCP
mv_record create "token generated in cloud response" INFO cloud/create-token.json \
  "token=$(jq -r '.token // "<none>"' "${MV_RUN_DIR}/cloud/create-token.json") expireTime=$(jq -r '.expireTime // "<none>"' "${MV_RUN_DIR}/cloud/create-token.json")"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud CLI has no surface for service-connection-tokens; verify via REST list
  mv_record create "gcloud CLI support" INFO "" "gcloud has no 'network-connectivity service-connection-tokens' surface; REST used for out-of-band verification"

  LIST_CODE="$(mv_rest create rest-list GET "${TOKEN_BASE}")"
  mv_expect_http create "REST GET list serviceConnectionTokens returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_TOKEN_NAME}" '[.serviceConnectionTokens[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list serviceConnectionTokens contains created token" "${EXPECTED_TOKEN_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update (ServiceConnectionToken is immutable in GCP API) ----------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}" 300
  SNAP="$(mv_snapshot update NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "NetworkConnectivityServiceConnectionToken has no Update/Patch RPC in GCP API; update manifest verifies steady state reconciliation"

  mv_wait_http update token "${TOKEN_URL}" 200
  mv_expect_jq update "cloud network still matches spec networkRef" "${MV_RUN_DIR}/cloud/update-token.json" '.network' "${EXPECTED_NETWORK_URL}"
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description remains unchanged" "${MV_RUN_DIR}/cloud/update-token.json" '.description' "${WANT_DESCRIPTION}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkConnectivityServiceConnectionToken "${TOKEN_K8S}" 300
mv_wait_http delete token-gone "${TOKEN_URL}" 404
mv_expect_audit delete audit-token "serviceConnectionTokens/${TOKEN_ID}" "CreateServiceConnectionToken,DeleteServiceConnectionToken"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete rest-list GET "${TOKEN_BASE}")"
  mv_expect_http delete "REST GET list serviceConnectionTokens returns 200" 200 "${LIST_CODE}" "cloud/delete-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_TOKEN_NAME}" '[.serviceConnectionTokens[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list.json")"
  mv_expect_eq delete "service connection token removed from REST list" "" "${FOUND_NAME}" cloud/delete-rest-list.json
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
