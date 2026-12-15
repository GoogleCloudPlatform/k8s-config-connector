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

# Human-style validation of the RedisAuthToken controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/redisauthtoken/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: redisauthtoken-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list and describe auth tokens out of band)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/redis/v1alpha1/redisauthtoken/redisauthtoken-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RedisAuthToken
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Periodic heartbeat to keep CLI tools from timing out during long GCP operations
(
  while true; do
    sleep 45
    echo "[heartbeat $(date -u +%Y-%m-%dT%H:%M:%SZ)] waiting for operation to complete..."
  done
) &
HEARTBEAT_PID=$!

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

# Resource identifiers derived from fixture and uniqueId so out-of-band checks never ask KCC
TOKEN_K8S="redisauthtoken-${MV_UNIQUE_ID}"
INIT_TOKEN_K8S="redisauthtoken-init-${MV_UNIQUE_ID}"
USER_K8S="redistokenauthuser-${MV_UNIQUE_ID}"
CLUSTER_K8S="rediscluster-${MV_UNIQUE_ID}"
SCP_K8S="scp-${MV_UNIQUE_ID}"
SUBNET_K8S="computesubnetwork-${MV_UNIQUE_ID}"
NET_K8S="computenetwork-${MV_UNIQUE_ID}"
LOCATION="us-central1"

CLUSTER_URL="https://redis.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/clusters/${CLUSTER_K8S}"
USER_URL="${CLUSTER_URL}/tokenAuthUsers/${USER_K8S}"
TOKENS_URL="${USER_URL}/authTokens"
INIT_TOKEN_URL="${TOKENS_URL}/version-1"
SCP_URL="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionPolicies/${SCP_K8S}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_K8S}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"

cleanup() {
  local rc=$?
  set +e
  kill "${HEARTBEAT_PID:-0}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get redisauthtoken "${TOKEN_K8S}" >/dev/null 2>&1 && mv_delete cleanup RedisAuthToken "${TOKEN_K8S}" 300
    mv_kubectl get redisauthtoken "${INIT_TOKEN_K8S}" >/dev/null 2>&1 && mv_delete cleanup RedisAuthToken "${INIT_TOKEN_K8S}" 300
    mv_kubectl get redistokenauthuser "${USER_K8S}" >/dev/null 2>&1 && mv_delete cleanup RedisTokenAuthUser "${USER_K8S}" 300
    mv_kubectl get rediscluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup RedisCluster "${CLUSTER_K8S}" 1200
    mv_kubectl get networkconnectivityserviceconnectionpolicy "${SCP_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
    mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
  fi

  local code
  if [[ -n "${CLUSTER_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (cluster and child tokenAuthUsers/tokens gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
        "could not verify (HTTP ${code}); check manually: gcloud redis clusters describe ${CLUSTER_K8S} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
        "HTTP ${code}; clean up manually: gcloud redis clusters delete ${CLUSTER_K8S} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${SCP_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-scp GET "${SCP_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" PASS cloud/cleanup-leakcheck-scp.json "HTTP 404"
    fi
  fi

  if [[ -n "${SUBNET_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-subnetwork GET "${SUBNET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (subnetwork gone)" PASS cloud/cleanup-leakcheck-subnetwork.json "HTTP 404"
    fi
  fi

  if [[ -n "${NET_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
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

# Enable required APIs and start harness
mv_enable_apis setup compute.googleapis.com networkconnectivity.googleapis.com redis.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_ready deps NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
  mv_wait_ready deps RedisCluster "${CLUSTER_K8S}" 1200
  mv_wait_ready deps RedisTokenAuthUser "${USER_K8S}" 300
  mv_wait_ready deps RedisAuthToken "${INIT_TOKEN_K8S}" 300

  mv_wait_http deps network "${NET_URL}" 200
  mv_wait_http deps subnetwork "${SUBNET_URL}" 200
  mv_wait_http deps scp "${SCP_URL}" 200
  mv_wait_http deps cluster "${CLUSTER_URL}" 200
  mv_cli deps gcloud-describe-cluster -- gcloud redis clusters describe "${CLUSTER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_wait_http deps token-auth-user "${USER_URL}" 200
  mv_wait_http deps init-token "${INIT_TOKEN_URL}" 200

  # Record baseline auth tokens present on TokenAuthUser prior to primary RedisAuthToken creation
  mv_wait_http deps list-tokens-baseline "${TOKENS_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RedisAuthToken "${TOKEN_K8S}" 300
SNAP="$(mv_snapshot create RedisAuthToken "${TOKEN_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read the tokens list after creation to identify the newly added AuthToken out of band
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

  # Spec verification against cloud state:
  # Verify parentRef matches cloud resource parent path
  WANT_PARENT_USER="${USER_K8S}"
  mv_expect_jq create "cloud token parent matches spec parent" "${MV_RUN_DIR}/cloud/create-token.json" \
    '(.name | contains("clusters/'"${CLUSTER_K8S}"'/tokenAuthUsers/'"${WANT_PARENT_USER}"'"))' "true"

  # If spec.resourceID was specified, compare against token ID
  SPEC_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
  if [[ -n "${SPEC_RESOURCE_ID}" ]]; then
    mv_expect_eq create "cloud token id matches spec.resourceID" "${SPEC_RESOURCE_ID}" "${TOKEN_ID}" cloud/create-token.json
  fi

  # Cloud token state and output fields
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

  # Out of band gcloud describe
  mv_cli create gcloud-describe-authtoken -- gcloud redis clusters token-auth-users auth-tokens describe "${TOKEN_ID}" \
    --cluster="${CLUSTER_K8S}" --token-auth-user="${USER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json && \
    mv_record create "gcloud redis clusters token-auth-users auth-tokens describe succeeds" PASS cloud/create-gcloud-describe-authtoken.txt "" || \
    mv_record create "gcloud redis clusters token-auth-users auth-tokens describe succeeds" FAIL cloud/create-gcloud-describe-authtoken.txt "gcloud describe failed"

  # Status verification against cloud state
  STATUS_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_expect_eq create "status.externalRef matches cloud resource name" "${NEW_TOKEN_NAME}" "${STATUS_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
  STATUS_TOKEN_VAL="$(jq -r '.status.observedState.token // empty' "${SNAP}")"
  mv_expect_eq create "status.observedState.token matches cloud token" "${CLOUD_TOKEN_VAL}" "${STATUS_TOKEN_VAL}" "${SNAP#"${MV_RUN_DIR}"/}"
  STATUS_STATE="$(jq -r '.status.observedState.state // empty' "${SNAP}")"
  mv_expect_eq create "status.observedState.state is ACTIVE" "ACTIVE" "${STATUS_STATE}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# Functional check: control plane list and describe out of band
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-authtokens -- gcloud redis clusters token-auth-users auth-tokens list \
    --cluster="${CLUSTER_K8S}" --token-auth-user="${USER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  if grep -q "authTokens/${TOKEN_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list-authtokens.txt" 2>/dev/null; then
    mv_record create "functional check: gcloud auth-tokens list includes created token" PASS cloud/create-gcloud-list-authtokens.txt "found ${TOKEN_ID}"
  else
    mv_record create "functional check: gcloud auth-tokens list includes created token" FAIL cloud/create-gcloud-list-authtokens.txt "missing ${TOKEN_ID}"
  fi
  mv_record create "data plane functional check" INFO "" "Redis Cluster endpoints are private PSC IP addresses inside VPC; data plane access skipped (control plane list and describe verified out of band)"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update RedisAuthToken "${TOKEN_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (RedisAuthToken has no mutable fields and GCP API does not support update); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady RedisAuthToken "${TOKEN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RedisAuthToken "${TOKEN_K8S}" 300
if [[ -n "${TOKEN_URL}" ]]; then
  mv_wait_http delete token-gone "${TOKEN_URL}" 404
  mv_wait_http delete list-tokens "${TOKENS_URL}" 200
  mv_expect_jq delete "deleted token is not in ListAuthTokens" "${MV_RUN_DIR}/cloud/delete-list-tokens.json" \
    '[.authTokens[]? | select(.name=="'"${NEW_TOKEN_NAME}"'")] | length' "0"

  # Functional check: gcloud list confirms token is removed
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli delete gcloud-list-authtokens -- gcloud redis clusters token-auth-users auth-tokens list \
      --cluster="${CLUSTER_K8S}" --token-auth-user="${USER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
    if ! grep -q "authTokens/${TOKEN_ID}\"" "${MV_RUN_DIR}/cloud/delete-gcloud-list-authtokens.txt" 2>/dev/null; then
      mv_record delete "functional check: gcloud auth-tokens list confirms token is gone" PASS cloud/delete-gcloud-list-authtokens.txt "token ${TOKEN_ID} absent"
    else
      mv_record delete "functional check: gcloud auth-tokens list confirms token is gone" FAIL cloud/delete-gcloud-list-authtokens.txt "token ${TOKEN_ID} still present"
    fi
  fi

  # Cloud Audit log check
  mv_expect_audit delete audit-authtoken-delete "authTokens/${TOKEN_ID}" "DeleteAuthToken" 240
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown RedisAuthToken "${INIT_TOKEN_K8S}" 300

mv_delete teardown RedisTokenAuthUser "${USER_K8S}" 300
mv_wait_http teardown user-gone "${USER_URL}" 404

mv_delete teardown RedisCluster "${CLUSTER_K8S}" 1200
mv_wait_http teardown cluster-gone "${CLUSTER_URL}" 404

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
