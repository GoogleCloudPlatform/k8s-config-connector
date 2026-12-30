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

# Human-style validation of the NetworkManagementConnectivityTest controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkmanagementconnectivitytest/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: basicnetworkmanagementconnectivitytest test fixture)
#   FUNCTIONAL=0     skip the functional checks (gcloud rerun / list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkmanagement/v1alpha1/networkmanagementconnectivitytest/basicnetworkmanagementconnectivitytest}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkManagementConnectivityTest
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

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
TEST_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"

RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TEST_ID="${RESOURCE_ID:-${TEST_K8S}}"

# ConnectivityTests are always global in the Network Management API
BASE_URL="https://networkmanagement.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global"
LIST_URL="${BASE_URL}/connectivityTests"
TEST_URL="${LIST_URL}/${TEST_ID}"
CLOUD_NAME="projects/${GCP_PROJECT_ID}/locations/global/connectivityTests/${TEST_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get networkmanagementconnectivitytest "${TEST_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetworkManagementConnectivityTest "${TEST_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      # Delete dependencies in reverse order if any
      mv_apply_delete cleanup "${DEPS}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-test GET "${TEST_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (connectivity test gone)" PASS cloud/cleanup-leakcheck-test.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (connectivity test gone)" FAIL cloud/cleanup-leakcheck-test.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TEST_URL}"
  else
    mv_record cleanup "no leaked GCP resources (connectivity test gone)" FAIL cloud/cleanup-leakcheck-test.json \
      "HTTP ${code}; clean up manually: DELETE ${TEST_URL}"
  fi

  code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leaked
    leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.resources[]? | select(.name | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
    if [[ "${leaked}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (no tests with uniqueId in name)" PASS cloud/cleanup-leakcheck-list.json "none found"
    else
      mv_record cleanup "no leaked GCP resources (no tests with uniqueId in name)" FAIL cloud/cleanup-leakcheck-list.json \
        "found ${leaked} leaked tests in ${LIST_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-list.json "could not list tests: HTTP ${code}"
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
mv_enable_apis setup networkmanagement.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for NetworkManagementConnectivityTest"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkManagementConnectivityTest "${TEST_K8S}" 300
SNAP="$(mv_snapshot create NetworkManagementConnectivityTest "${TEST_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

if [[ -n "${STATUS_REF}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create test "${TEST_URL}" 200

# Compare spec fields against cloud response
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-test.json" '.description' "${WANT_DESC}"
fi

# protocol: if omitted in spec, API defaults to TCP
WANT_PROTOCOL="$(jq -r '.spec.protocol // "TCP"' "${SNAP}")"
ACTUAL_PROTOCOL="$(jq -r '.protocol // empty' "${MV_RUN_DIR}/cloud/create-test.json")"
mv_expect_eq create "cloud protocol matches spec or default TCP" "${WANT_PROTOCOL}" "${ACTUAL_PROTOCOL}" cloud/create-test.json

# source IP address
WANT_SRC_IP="$(jq -r '.spec.source.ipAddress // empty' "${SNAP}")"
if [[ -n "${WANT_SRC_IP}" ]]; then
  mv_expect_jq create "cloud source ipAddress matches spec" "${MV_RUN_DIR}/cloud/create-test.json" '.source.ipAddress' "${WANT_SRC_IP}"
fi

# destination IP address
WANT_DST_IP="$(jq -r '.spec.destination.ipAddress // empty' "${SNAP}")"
if [[ -n "${WANT_DST_IP}" ]]; then
  mv_expect_jq create "cloud destination ipAddress matches spec" "${MV_RUN_DIR}/cloud/create-test.json" '.destination.ipAddress' "${WANT_DST_IP}"
fi

# labels
WANT_LABELS="$(jq -r '.spec.labels // {} | to_entries | sort_by(.key) | from_entries' "${SNAP}")"
if [[ "${WANT_LABELS}" != "{}" ]]; then
  ACTUAL_LABELS="$(jq -r '.labels // {} | to_entries | sort_by(.key) | from_entries' "${MV_RUN_DIR}/cloud/create-test.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${ACTUAL_LABELS}" cloud/create-test.json
fi

# roundTrip
WANT_ROUND_TRIP="$(jq -r '.spec.roundTrip // empty' "${SNAP}")"
if [[ -n "${WANT_ROUND_TRIP}" ]]; then
  mv_expect_jq create "cloud roundTrip matches spec" "${MV_RUN_DIR}/cloud/create-test.json" '.roundTrip' "${WANT_ROUND_TRIP}"
fi

# bypassFirewallChecks
WANT_BYPASS_FW="$(jq -r '.spec.bypassFirewallChecks // empty' "${SNAP}")"
if [[ -n "${WANT_BYPASS_FW}" ]]; then
  mv_expect_jq create "cloud bypassFirewallChecks matches spec" "${MV_RUN_DIR}/cloud/create-test.json" '.bypassFirewallChecks' "${WANT_BYPASS_FW}"
fi

# Out-of-band check via gcloud CLI describe
mv_cli create gcloud-describe -- gcloud network-management connectivity-tests describe "${TEST_ID}" \
  --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${TEST_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud describe succeeds and contains test id" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud describe succeeds and contains test id" FAIL cloud/create-gcloud-describe.txt "test id not found in describe output"
fi

# Functional check: Rerun the connectivity test via gcloud
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-rerun -- gcloud network-management connectivity-tests rerun "${TEST_ID}" \
    --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${TEST_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-rerun.txt"; then
    mv_record create "gcloud rerun succeeds on connectivity test" PASS cloud/create-gcloud-rerun.txt ""
  else
    mv_record create "gcloud rerun succeeds on connectivity test" FAIL cloud/create-gcloud-rerun.txt "rerun failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkManagementConnectivityTest "${TEST_K8S}" 300
  SNAP="$(mv_snapshot update NetworkManagementConnectivityTest "${TEST_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update test "${TEST_URL}" 200

  # Check updated fields
  WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-test.json" '.description' "${WANT_UPD_DESC}"
  fi

  # Check unchanged fields remain intact
  if [[ -n "${WANT_SRC_IP}" ]]; then
    mv_expect_jq update "cloud source ipAddress unchanged" "${MV_RUN_DIR}/cloud/update-test.json" '.source.ipAddress' "${WANT_SRC_IP}"
  fi
  if [[ -n "${WANT_DST_IP}" ]]; then
    mv_expect_jq update "cloud destination ipAddress unchanged" "${MV_RUN_DIR}/cloud/update-test.json" '.destination.ipAddress' "${WANT_DST_IP}"
  fi

  ACTUAL_UPD_PROTOCOL="$(jq -r '.protocol // empty' "${MV_RUN_DIR}/cloud/update-test.json")"
  mv_expect_eq update "cloud protocol unchanged" "${WANT_PROTOCOL}" "${ACTUAL_UPD_PROTOCOL}" cloud/update-test.json

  mv_cli update gcloud-describe -- gcloud network-management connectivity-tests describe "${TEST_ID}" \
    --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${TEST_ID}" "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt"; then
    mv_record update "gcloud describe succeeds after update" PASS cloud/update-gcloud-describe.txt ""
  else
    mv_record update "gcloud describe succeeds after update" FAIL cloud/update-gcloud-describe.txt "describe failed after update"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkManagementConnectivityTest "${TEST_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkManagementConnectivityTest "${TEST_K8S}" 300
mv_wait_http delete test-gone "${TEST_URL}" 404

EXPECTED_AUDIT="CreateConnectivityTest"
if [[ "${FUNCTIONAL}" == "1" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},RerunConnectivityTest"
fi
if [[ -n "${UPDATE:-}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},UpdateConnectivityTest"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},DeleteConnectivityTest"

mv_expect_audit delete audit-test "${TEST_ID}" \
  "${EXPECTED_AUDIT}" 240

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud network-management connectivity-tests list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${TEST_ID}" "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt"; then
    mv_record delete "gcloud list no longer contains deleted test" FAIL cloud/delete-gcloud-list.txt "still found in list output"
  else
    mv_record delete "gcloud list no longer contains deleted test" PASS cloud/delete-gcloud-list.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
