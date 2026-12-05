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

# Human-style validation of the NetworkServicesAgentGateway controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkservicesagentgateway/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: networkservicesagentgateway-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing agent-gateways via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkservices/v1alpha1/networkservicesagentgateway/networkservicesagentgateway-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkServicesAgentGateway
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
GATEWAY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
GATEWAY_ID="${RESOURCE_ID:-${GATEWAY_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://networkservices.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agentGateways"
GATEWAY_URL="${API_BASE}/${GATEWAY_ID}"
EXPECTED_GATEWAY_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/agentGateways/${GATEWAY_ID}"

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
    mv_kubectl get networkservicesagentgateway "${GATEWAY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup NetworkServicesAgentGateway "${GATEWAY_K8S}" 600
  fi
  local code
  code="$(mv_rest cleanup leakcheck-gateway GET "${GATEWAY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (agent gateway gone)" PASS cloud/cleanup-leakcheck-gateway.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (agent gateway gone)" FAIL cloud/cleanup-leakcheck-gateway.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-services agent-gateways describe ${GATEWAY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (agent gateway gone)" FAIL cloud/cleanup-leakcheck-gateway.json \
      "HTTP ${code}; clean up manually: gcloud network-services agent-gateways delete ${GATEWAY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup networkservices.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkServicesAgentGateway "${GATEWAY_K8S}" 300
SNAP="$(mv_snapshot create NetworkServicesAgentGateway "${GATEWAY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
WANT_GOVERNED_PATH="$(jq -r '.spec.googleManaged.governedAccessPath // empty' "${SNAP}")"

mv_wait_http create gateway "${GATEWAY_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-gateway.json" '.name' "${EXPECTED_GATEWAY_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-gateway.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_GOVERNED_PATH}" ]]; then
  # Note: API returns enum string or integer depending on encoding; gcloud / standard json returns string
  mv_expect_jq create "cloud governedAccessPath matches spec" "${MV_RUN_DIR}/cloud/create-gateway.json" '.googleManaged.governedAccessPath' "${WANT_GOVERNED_PATH}"
fi
GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-gateway.json")"
mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-gateway.json

# Describe via gcloud CLI
mv_cli create gcloud-describe-gateway -- gcloud network-services agent-gateways describe "${GATEWAY_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-gateway.txt" "${MV_RUN_DIR}/cloud/create-gcloud-gateway.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-gateway.json" '.name' "${EXPECTED_GATEWAY_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-gateway.json" '.description' "${WANT_DESCRIPTION}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list agent-gateways contains created gateway
  mv_cli create gcloud-list-gateways -- gcloud network-services agent-gateways list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-gateways.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_GATEWAY="$(jq -r --arg name "${EXPECTED_GATEWAY_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list agent-gateways contains created gateway" "${EXPECTED_GATEWAY_NAME}" "${FOUND_GATEWAY}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkServicesAgentGateway "${GATEWAY_K8S}" 300
  SNAP="$(mv_snapshot update NetworkServicesAgentGateway "${GATEWAY_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"

  mv_wait_http update gateway "${GATEWAY_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-gateway.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  GOT_UPDATED_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-gateway.json")"
  mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-gateway.json
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-gateway.json" '.name' "${EXPECTED_GATEWAY_NAME}"
  if [[ -n "${WANT_GOVERNED_PATH}" ]]; then
    mv_expect_jq update "cloud governedAccessPath unchanged" "${MV_RUN_DIR}/cloud/update-gateway.json" '.googleManaged.governedAccessPath' "${WANT_GOVERNED_PATH}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkServicesAgentGateway "${GATEWAY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkServicesAgentGateway "${GATEWAY_K8S}" 600
mv_wait_http delete gateway-gone "${GATEWAY_URL}" 404
mv_expect_audit delete audit-gateway "agentGateways/${GATEWAY_ID}" "CreateAgentGateway,UpdateAgentGateway,DeleteAgentGateway"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list agent-gateways no longer contains gateway
  mv_cli delete gcloud-list-gateways -- gcloud network-services agent-gateways list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-gateways.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_GATEWAY="$(jq -r --arg name "${EXPECTED_GATEWAY_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "gateway removed from gcloud list" "" "${FOUND_GATEWAY}" cloud/delete-gcloud-list.json
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
