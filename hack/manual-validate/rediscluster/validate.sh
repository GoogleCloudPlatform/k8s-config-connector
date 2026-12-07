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

# Human-style validation of the RedisCluster controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/rediscluster/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: redisclustermultizone test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/redis/v1beta1/rediscluster/redisclustermultizone"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init RedisCluster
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

# Names derived from the fixtures so out-of-band checks never ask KCC.
CLUSTER_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
CLUSTER_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CLUSTER_ID="${CLUSTER_ID:-${CLUSTER_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

CLUSTER_URL="https://redis.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/clusters/${CLUSTER_ID}"

NET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computenetwork|network)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"

SUBNET_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(computesubnetwork|subnetwork)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
SUBNET_ID="${SUBNET_K8S}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_ID}"

SCP_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*(scp|serviceconnectionpolicy)-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
SCP_ID="${SCP_K8S}"
SCP_URL="https://networkconnectivity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceConnectionPolicies/${SCP_ID}"

KEYRING_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*kmskeyring-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
CRYPTOKEY_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*kmscryptokey-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
IAMPOLICY_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*iampolicy-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"

cleanup() {
  local rc=$?
  set +e
  kill "${HEARTBEAT_PID:-0}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get rediscluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup RedisCluster "${CLUSTER_K8S}" 1200
    if [[ -n "${IAMPOLICY_K8S:-}" ]]; then
      mv_kubectl get iampolicy "${IAMPOLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicy "${IAMPOLICY_K8S}" 300
    fi
    if [[ -n "${CRYPTOKEY_K8S:-}" ]]; then
      mv_kubectl get kmscryptokey "${CRYPTOKEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    fi
    if [[ -n "${KEYRING_K8S:-}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
    if [[ -n "${SCP_K8S:-}" ]]; then
      mv_kubectl get networkconnectivityserviceconnectionpolicy "${SCP_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
    fi
    if [[ -n "${SUBNET_K8S:-}" ]]; then
      mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    fi
    if [[ -n "${NET_K8S:-}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  if [[ -n "${CLUSTER_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (redisCluster gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (redisCluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
        "could not verify (HTTP ${code}); check manually: gcloud redis clusters describe ${CLUSTER_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (redisCluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
        "HTTP ${code}; clean up manually: gcloud redis clusters delete ${CLUSTER_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (redisCluster never created)" PASS "" "CLUSTER_URL unset"
  fi

  if [[ -n "${SCP_URL:-}" && -n "${SCP_K8S:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-scp GET "${SCP_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" PASS cloud/cleanup-leakcheck-scp.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" FAIL cloud/cleanup-leakcheck-scp.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SCP_URL}"
    else
      mv_record cleanup "no leaked GCP resources (serviceConnectionPolicy gone)" FAIL cloud/cleanup-leakcheck-scp.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SCP_URL}"
    fi
  fi

  if [[ -n "${SUBNET_URL:-}" && -n "${SUBNET_K8S:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-subnetwork GET "${SUBNET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (subnetwork gone)" PASS cloud/cleanup-leakcheck-subnetwork.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (subnetwork gone)" FAIL cloud/cleanup-leakcheck-subnetwork.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute networks subnets describe ${SUBNET_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (subnetwork gone)" FAIL cloud/cleanup-leakcheck-subnetwork.json \
        "HTTP ${code}; clean up manually: gcloud compute networks subnets delete ${SUBNET_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${NET_URL:-}" && -n "${NET_K8S:-}" ]]; then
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
mv_enable_apis setup redis.googleapis.com compute.googleapis.com networkconnectivity.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${NET_K8S:-}" ]]; then
    mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
    mv_wait_http deps network "${NET_URL}" 200
  fi
  if [[ -n "${SUBNET_K8S:-}" ]]; then
    mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
    mv_wait_http deps subnetwork "${SUBNET_URL}" 200
  fi
  if [[ -n "${SCP_K8S:-}" ]]; then
    mv_wait_ready deps NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
    mv_wait_http deps scp "${SCP_URL}" 200
  fi
  if [[ -n "${KEYRING_K8S:-}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
  fi
  if [[ -n "${CRYPTOKEY_K8S:-}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${CRYPTOKEY_K8S}" 300
  fi
  if [[ -n "${IAMPOLICY_K8S:-}" ]]; then
    mv_wait_ready deps IAMPolicy "${IAMPOLICY_K8S}" 300
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RedisCluster "${CLUSTER_K8S}" 1200
SNAP="$(mv_snapshot create RedisCluster "${CLUSTER_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

mv_wait_http create cluster-rest "${CLUSTER_URL}" 200 1200
CREATE_RESP="${MV_RUN_DIR}/cloud/create-cluster-rest.json"

# Check created spec fields out-of-band via raw REST API
WANT_SHARD_COUNT="$(jq -r '.spec.shardCount // empty' "${SNAP}")"
WANT_ZONE_MODE="$(jq -r '.spec.zoneDistributionConfig.mode // empty' "${SNAP}")"
WANT_ZONES="$(jq -r '[.spec.zoneDistributionConfig.zones[]?] | sort | join(",")' "${SNAP}")"
WANT_ZONE="$(jq -r '.spec.zoneDistributionConfig.zone // empty' "${SNAP}")"

if [[ -n "${WANT_SHARD_COUNT}" ]]; then
  mv_expect_jq create "shardCount matches spec" "${CREATE_RESP}" '(.shardCount | tostring)' "${WANT_SHARD_COUNT}"
fi
if [[ -n "${WANT_ZONE_MODE}" ]]; then
  mv_expect_jq create "zoneDistributionConfig.mode matches spec" "${CREATE_RESP}" '(.zoneDistributionConfig.mode | tostring)' "${WANT_ZONE_MODE}"
fi
if [[ -n "${WANT_ZONES}" ]]; then
  mv_expect_jq create "zoneDistributionConfig.zones match spec" "${CREATE_RESP}" '([.zoneDistributionConfig.zones[]?] | sort | join(","))' "${WANT_ZONES}"
fi
if [[ -n "${WANT_ZONE}" ]]; then
  mv_expect_jq create "zoneDistributionConfig.zone matches spec" "${CREATE_RESP}" '(.zoneDistributionConfig.zone | tostring)' "${WANT_ZONE}"
fi

# Check status.observedState.zoneDistributionConfig.activeZones is populated when zones are configured
if [[ -n "${WANT_ZONES}" ]]; then
  mv_expect_jq create "status.observedState.zoneDistributionConfig.activeZones populated" "${SNAP}" '((.status.observedState.zoneDistributionConfig.activeZones // []) | length > 0 | tostring)' "true"
  mv_expect_jq create "cloud activeZones populated" "${CREATE_RESP}" '((.zoneDistributionConfig.activeZones // []) | length > 0 | tostring)' "true"
fi

# Out-of-band functional check: describe and list via gcloud CLI
mv_cli create gcloud-describe-cluster -- gcloud redis clusters describe "${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_cli create gcloud-list-clusters -- gcloud redis clusters list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

if grep -q "/clusters/${CLUSTER_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list-clusters.txt"; then
  mv_record create "gcloud list includes created redis cluster" PASS cloud/create-gcloud-list-clusters.txt "found ${CLUSTER_ID} in list"
else
  mv_record create "gcloud list includes created redis cluster" FAIL cloud/create-gcloud-list-clusters.txt "cluster ${CLUSTER_ID} not found in list"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update RedisCluster "${CLUSTER_K8S}" 1200
  SNAP_UPD="$(mv_snapshot update RedisCluster "${CLUSTER_K8S}")"
  mv_wait_http update cluster-rest "${CLUSTER_URL}" 200 1200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-cluster-rest.json"

  UPD_SHARD_COUNT="$(jq -r '.spec.shardCount // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_SHARD_COUNT}" ]]; then
    mv_expect_jq update "shardCount updated in cloud" "${UPDATE_RESP}" '(.shardCount | tostring)' "${UPD_SHARD_COUNT}"
  fi
  if [[ -n "${WANT_ZONE_MODE}" ]]; then
    mv_expect_jq update "zoneDistributionConfig.mode unchanged" "${UPDATE_RESP}" '(.zoneDistributionConfig.mode | tostring)' "${WANT_ZONE_MODE}"
  fi
  if [[ -n "${WANT_ZONES}" ]]; then
    mv_expect_jq update "zoneDistributionConfig.zones unchanged" "${UPDATE_RESP}" '([.zoneDistributionConfig.zones[]?] | sort | join(","))' "${WANT_ZONES}"
  fi
  if [[ -n "${WANT_ZONE}" ]]; then
    mv_expect_jq update "zoneDistributionConfig.zone unchanged" "${UPDATE_RESP}" '(.zoneDistributionConfig.zone | tostring)' "${WANT_ZONE}"
  fi
else
  mv_record update "update" INFO "" "no update.yaml provided"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_wait_ready steady RedisCluster "${CLUSTER_K8S}" 60

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RedisCluster "${CLUSTER_K8S}" 1200
mv_wait_http delete cluster-rest-404 "${CLUSTER_URL}" 404 1200

# Out-of-band functional check: verify cluster is removed from gcloud list
mv_cli delete gcloud-list-clusters-after-delete -- gcloud redis clusters list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "/clusters/${CLUSTER_ID}\"" "${MV_RUN_DIR}/cloud/delete-gcloud-list-clusters-after-delete.txt"; then
  mv_record delete "cluster removed from gcloud list" FAIL cloud/delete-gcloud-list-clusters-after-delete.txt "found ${CLUSTER_ID} in list after delete"
else
  mv_record delete "cluster removed from gcloud list" PASS cloud/delete-gcloud-list-clusters-after-delete.txt ""
fi

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-cluster "${CLUSTER_ID}" "CreateCluster,UpdateCluster,DeleteCluster"
else
  mv_expect_audit delete audit-cluster "${CLUSTER_ID}" "CreateCluster,DeleteCluster"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${IAMPOLICY_K8S:-}" ]]; then
  mv_delete teardown IAMPolicy "${IAMPOLICY_K8S}" 300
fi
if [[ -n "${CRYPTOKEY_K8S:-}" ]]; then
  mv_delete teardown KMSCryptoKey "${CRYPTOKEY_K8S}" 300
fi
if [[ -n "${KEYRING_K8S:-}" ]]; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi
if [[ -n "${SCP_K8S:-}" ]]; then
  mv_delete teardown NetworkConnectivityServiceConnectionPolicy "${SCP_K8S}" 300
  mv_wait_http teardown scp-gone "${SCP_URL}" 404 300
fi
if [[ -n "${SUBNET_K8S:-}" ]]; then
  mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_http teardown subnetwork-gone "${SUBNET_URL}" 404 300
fi
if [[ -n "${NET_K8S:-}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network-gone "${NET_URL}" 404 300
fi

if grep -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log" >/dev/null 2>&1; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
