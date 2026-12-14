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

# Human-style validation of the MemorystoreAuthToken controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/memorystoreauthtoken/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: memorystoreauthtoken-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list and retrieve auth tokens out of band)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/memorystore/v1alpha1/memorystoreauthtoken/memorystoreauthtoken-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MemorystoreAuthToken
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with progress logging every 30s
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-300}" start json gen ogen ready reason msg elapsed
  start=$(date +%s)
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    elapsed=$(($(date +%s) - start))
    if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after ${elapsed}s reason=${reason}"
      return 0
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    if ((elapsed % 30 == 0 && elapsed > 0)); then
      mv_log "waiting for ${kind}/${name} (elapsed ${elapsed}s/${timeout}s, ready=${ready:-unknown}, reason=${reason:-none})..."
    fi
    sleep 3
  done
}

# Render manifests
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
TOKEN_K8S="memorystoreauthtoken-${MV_UNIQUE_ID}"
USER_K8S="memorystoretokenauthuser-${MV_UNIQUE_ID}"
INST_K8S="memorystoreinstance-${MV_UNIQUE_ID}"
SCP_K8S="scp-${MV_UNIQUE_ID}"
SUBNET_K8S="computesubnetwork-${MV_UNIQUE_ID}"
NET_K8S="computenetwork-${MV_UNIQUE_ID}"
LOCATION="us-central1"

INST_URL="https://memorystore.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/instances/${INST_K8S}"
USER_URL="${INST_URL}/tokenAuthUsers/${USER_K8S}"
TOKENS_URL="${USER_URL}/authTokens"
SCP_URL="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionPolicies/${SCP_K8S}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_K8S}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get memorystoreauthtoken "${TOKEN_K8S}" >/dev/null 2>&1 && mv_delete cleanup MemorystoreAuthToken "${TOKEN_K8S}" 300
    mv_kubectl get memorystoretokenauthuser "${USER_K8S}" >/dev/null 2>&1 && mv_delete cleanup MemorystoreTokenAuthUser "${USER_K8S}" 300
    mv_kubectl get memorystoreinstance "${INST_K8S}" >/dev/null 2>&1 && mv_delete cleanup MemorystoreInstance "${INST_K8S}" 1200
    mv_kubectl get networkconnectivityserviceconnectionpolicy "${SCP_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
    mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-instance GET "${INST_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance and child resources gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "could not verify (HTTP ${code}); check manually: gcloud memorystore instances describe ${INST_K8S} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "HTTP ${code}; clean up manually: gcloud memorystore instances delete ${INST_K8S} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  fi

  code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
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

# Enable required APIs and start harness
mv_enable_apis setup compute.googleapis.com networkconnectivity.googleapis.com memorystore.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_ready deps NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
  mv_wait_ready deps MemorystoreInstance "${INST_K8S}" 1200
  mv_wait_ready deps MemorystoreTokenAuthUser "${USER_K8S}" 300

  mv_wait_http deps network "${NET_URL}" 200
  mv_wait_http deps subnetwork "${SUBNET_URL}" 200
  mv_wait_http deps scp "${SCP_URL}" 200
  mv_wait_http deps instance "${INST_URL}" 200
  mv_cli deps gcloud-describe-instance -- gcloud memorystore instances describe "${INST_K8S}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_wait_http deps token-auth-user "${USER_URL}" 200

  # Record baseline auth tokens present on TokenAuthUser prior to MemorystoreAuthToken creation
  mv_wait_http deps list-tokens-baseline "${TOKENS_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create MemorystoreAuthToken "${TOKEN_K8S}" 300
SNAP="$(mv_snapshot create MemorystoreAuthToken "${TOKEN_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read the tokens list after creation to find the newly added AuthToken
mv_wait_http create list-tokens "${TOKENS_URL}" 200

NEW_TOKEN_NAME="$(jq -r --argjson baseline "$(jq -r '[.authTokens[]?.name]' "${MV_RUN_DIR}/cloud/deps-list-tokens-baseline.json" 2>/dev/null || echo '[]')" '
  [.authTokens[]? | select(.name as $n | ($baseline | index($n)) == null)] | sort_by(.createTime) | last | .name // empty
' "${MV_RUN_DIR}/cloud/create-list-tokens.json" 2>/dev/null || true)"

if [[ -z "${NEW_TOKEN_NAME}" ]]; then
  NEW_TOKEN_NAME="$(jq -r '[.authTokens[]?] | sort_by(.createTime) | last | .name // empty' "${MV_RUN_DIR}/cloud/create-list-tokens.json" 2>/dev/null || true)"
fi

TOKEN_ID=""
TOKEN_URL=""
if [[ -n "${NEW_TOKEN_NAME}" ]]; then
  TOKEN_ID="${NEW_TOKEN_NAME##*/}"
  TOKEN_URL="${TOKENS_URL}/${TOKEN_ID}"
  mv_record create "new AuthToken identified in GCP" PASS cloud/create-list-tokens.json "id=${TOKEN_ID} name=${NEW_TOKEN_NAME}"
else
  mv_record create "new AuthToken identified in GCP" FAIL cloud/create-list-tokens.json "could not identify new token"
fi

if [[ -n "${TOKEN_URL}" ]]; then
  mv_wait_http create token "${TOKEN_URL}" 200

  # Spec verification against cloud state
  WANT_PARENT_USER="${USER_K8S}"
  mv_expect_jq create "cloud token parent matches spec parent" "${MV_RUN_DIR}/cloud/create-token.json" \
    '(.name | contains("tokenAuthUsers/'"${WANT_PARENT_USER}"'"))' "true"
  mv_expect_jq create "cloud token state is ACTIVE" "${MV_RUN_DIR}/cloud/create-token.json" \
    '(.state == 1 or .state == "ACTIVE")' "true"

  CLOUD_TOKEN_VAL="$(jq -r '.token // empty' "${MV_RUN_DIR}/cloud/create-token.json")"
  if [[ -n "${CLOUD_TOKEN_VAL}" ]]; then
    mv_record create "cloud token string is non-empty" PASS cloud/create-token.json "token=${CLOUD_TOKEN_VAL:0:8}..."
  else
    mv_record create "cloud token string is non-empty" FAIL cloud/create-token.json "empty token"
  fi
  mv_expect_jq create "cloud token has valid createTime" "${MV_RUN_DIR}/cloud/create-token.json" \
    '(.createTime != null and (.createTime | length) > 0)' "true"

  # Status verification against cloud state
  STATUS_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_expect_eq create "status.externalRef matches cloud resource name" "${NEW_TOKEN_NAME}" "${STATUS_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
  STATUS_TOKEN_VAL="$(jq -r '.status.observedState.token // empty' "${SNAP}")"
  mv_expect_eq create "status.observedState.token matches cloud token" "${CLOUD_TOKEN_VAL}" "${STATUS_TOKEN_VAL}" "${SNAP#"${MV_RUN_DIR}"/}"
  STATUS_STATE="$(jq -r '.status.observedState.state // empty' "${SNAP}")"
  mv_expect_eq create "status.observedState.state is ACTIVE" "ACTIVE" "${STATUS_STATE}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# gcloud CLI coverage note
mv_record create "gcloud cli surface" INFO "" "gcloud memorystore CLI does not support tokenAuthUsers or authTokens; out-of-band checks performed via REST API"

# Functional check: control plane list and describe
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_record create "functional check (Valkey data plane)" INFO "" "Memorystore endpoints are private PSC IP addresses inside VPC; data plane access skipped (control plane ListAuthTokens verified out of band)"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update MemorystoreAuthToken "${TOKEN_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (MemorystoreAuthToken has no mutable fields and GCP API does not support update); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady MemorystoreAuthToken "${TOKEN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MemorystoreAuthToken "${TOKEN_K8S}" 300
if [[ -n "${TOKEN_URL}" ]]; then
  mv_wait_http delete token-gone "${TOKEN_URL}" 404
  mv_wait_http delete list-tokens "${TOKENS_URL}" 200
  mv_expect_jq delete "deleted token is not in ListAuthTokens" "${MV_RUN_DIR}/cloud/delete-list-tokens.json" \
    '[.authTokens[]? | select(.name=="'"${NEW_TOKEN_NAME}"'")] | length' "0"

  # Cloud Audit log check
  mv_expect_audit delete audit-authtoken-delete "authTokens/${TOKEN_ID}" "DeleteAuthToken" 240
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown MemorystoreTokenAuthUser "${USER_K8S}" 300
mv_wait_http teardown user-gone "${USER_URL}" 404

mv_delete teardown MemorystoreInstance "${INST_K8S}" 1200
mv_wait_http teardown inst-gone "${INST_URL}" 404

mv_delete teardown NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
mv_wait_http teardown scp-gone "${SCP_URL}" 404

mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
mv_wait_http teardown subnet-gone "${SUBNET_URL}" 404

mv_delete teardown ComputeNetwork "${NET_K8S}" 300
mv_wait_http teardown net-gone "${NET_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
