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

# Human-style validation of the DatabaseMigrationPrivateConnection controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/databasemigrationprivateconnection/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the databasemigrationprivateconnection-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (gcloud list private connections)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datamigration/v1alpha1/databasemigrationprivateconnection/databasemigrationprivateconnection-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DatabaseMigrationPrivateConnection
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
PC_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"
RESOURCE_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
PC_ID="${RESOURCE_ID:-${PC_K8S}}"

NET_K8S=""
if [[ -n "${DEPS}" ]]; then
  NET_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
fi

PC_URL="https://datamigration.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/privateConnections/${PC_ID}"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/privateConnections/${PC_ID}"

NET_URL=""
EXPECTED_VPC_NAME=""
if [[ -n "${NET_K8S}" ]]; then
  NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
  EXPECTED_VPC_NAME="projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
fi

# Helper to convert mv_cli output to pure JSON for jq / mv_expect_jq
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get databasemigrationprivateconnection "${PC_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DatabaseMigrationPrivateConnection "${PC_K8S}" 600
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  if [[ -n "${PC_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-pc GET "${PC_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (privateConnection gone)" PASS cloud/cleanup-leakcheck-pc.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (privateConnection gone)" FAIL cloud/cleanup-leakcheck-pc.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${PC_URL}"
    else
      mv_record cleanup "no leaked GCP resources (privateConnection gone)" FAIL cloud/cleanup-leakcheck-pc.json \
        "HTTP ${code}; clean up manually: gcloud database-migration private-connections delete ${PC_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    fi
  fi

  if [[ -n "${NET_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${NET_URL}"
    else
      mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "HTTP ${code}; clean up manually: gcloud compute networks delete ${NET_K8S} --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup datamigration.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_http deps network "${NET_URL}" 200 120
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DatabaseMigrationPrivateConnection "${PC_K8S}" 600
SNAP="$(mv_snapshot create DatabaseMigrationPrivateConnection "${PC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create privateconnection "${PC_URL}" 200 120
REST_FILE="${MV_RUN_DIR}/cloud/create-privateconnection.json"

mv_expect_jq create "name matches expected" "${REST_FILE}" ".name" "${EXPECTED_NAME}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "displayName matches spec" "${REST_FILE}" ".displayName" "${WANT_DISPLAY_NAME}"
fi

WANT_LABEL_ENV="$(jq -r '.spec.labels.env // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL_ENV}" ]]; then
  mv_expect_jq create "labels.env matches spec" "${REST_FILE}" ".labels.env" "${WANT_LABEL_ENV}"
fi

WANT_SUBNET="$(jq -r '.spec.vpcPeeringConfig.subnet // empty' "${SNAP}")"
if [[ -n "${WANT_SUBNET}" ]]; then
  mv_expect_jq create "vpcPeeringConfig.subnet matches spec" "${REST_FILE}" ".vpcPeeringConfig.subnet" "${WANT_SUBNET}"
fi

if [[ -n "${EXPECTED_VPC_NAME}" ]]; then
  mv_expect_jq create "vpcPeeringConfig.vpcName matches expected" "${REST_FILE}" ".vpcPeeringConfig.vpcName" "${EXPECTED_VPC_NAME}"
fi

mv_expect_jq create "state is CREATED" "${REST_FILE}" ".state" "CREATED"

# gcloud CLI describe check (--region flag used by gcloud database-migration)
mv_cli create gcloud-describe -- gcloud database-migration private-connections describe "${PC_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ".name" "${EXPECTED_NAME}"

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud database-migration private-connections list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  HAS_PC="$(jq -r --arg name "${EXPECTED_NAME}" '[.[]? | select(.name==$name)] | length' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" 2>/dev/null || echo 0)"
  mv_expect_eq create "gcloud list includes private connection" "1" "${HAS_PC}" "cloud/create-gcloud-list.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DatabaseMigrationPrivateConnection "${PC_K8S}" 600
  mv_rest update privateconnection GET "${PC_URL}"
else
  # Re-apply create manifest to verify steady re-reconciliation
  mv_apply update "${CREATE}"
  mv_wait_ready update DatabaseMigrationPrivateConnection "${PC_K8S}" 300
  mv_rest update privateconnection GET "${PC_URL}"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_snapshot steady DatabaseMigrationPrivateConnection "${PC_K8S}" >/dev/null
STEADY_JSON="$(mv_kubectl get DatabaseMigrationPrivateConnection "${PC_K8S}" -o json)"
STEADY_GEN="$(echo "${STEADY_JSON}" | jq -r '.metadata.generation // empty')"
STEADY_OGEN="$(echo "${STEADY_JSON}" | jq -r '.status.observedGeneration // empty')"
STEADY_READY="$(echo "${STEADY_JSON}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"

if [[ "${STEADY_READY}" == "True" && "${STEADY_GEN}" == "${STEADY_OGEN}" ]]; then
  mv_record steady "DatabaseMigrationPrivateConnection remains Ready (no flapping)" PASS "k8s/steady-databasemigrationprivateconnection-${PC_K8S}.json" "gen=${STEADY_GEN}"
else
  mv_record steady "DatabaseMigrationPrivateConnection remains Ready (no flapping)" FAIL "k8s/steady-databasemigrationprivateconnection-${PC_K8S}.json" "ready=${STEADY_READY} gen=${STEADY_GEN} ogen=${STEADY_OGEN}"
fi

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DatabaseMigrationPrivateConnection "${PC_K8S}" 600
mv_wait_http delete leakcheck-pc "${PC_URL}" 404 180

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud database-migration private-connections list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  GONE_PC="$(jq -r --arg name "${EXPECTED_NAME}" '[.[]? | select(.name==$name)] | length' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" 2>/dev/null || echo 0)"
  mv_expect_eq delete "gcloud list shows private connection is gone" "0" "${GONE_PC}" "cloud/delete-gcloud-list.json"
fi

mv_expect_audit delete audit-pc "privateConnections/${PC_ID}" "CreatePrivateConnection,DeletePrivateConnection" 300

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network "${NET_URL}" 404 180
fi

PANICS="$(grep -c 'panic:' "${MV_RUN_DIR}/manager.log" || true)"
mv_expect_eq teardown "manager log has no panics" "0" "${PANICS}" "manager.log"
