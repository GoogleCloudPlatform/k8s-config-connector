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

# Human-style validation of the ManagedKafkaCluster controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/managedkafkacluster/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the managedkafkacluster-tls test fixture)
#   FUNCTIONAL=0     skip the functional check (create and list a topic in the cluster)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/managedkafka/v1beta1/managedkafkacluster/managedkafkacluster-tls"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ManagedKafkaCluster
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests so names and expected values are derived from what is applied
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixtures so out-of-band checks never ask KCC.
CLUSTER_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CLUSTER_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CLUSTER_ID="${CLUSTER_ID:-${CLUSTER_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

# Dependency K8s names
NET_K8S="$(grep -m1 -B 2 'kind: ComputeNetwork' "${DEPS:-}" | grep '^[[:space:]]*name:' | awk '{print $2}' || true)"
if [[ -z "${NET_K8S}" ]]; then
  NET_K8S="$(grep -A 5 'kind: ComputeNetwork' "${DEPS:-}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"
fi
SUBNET_K8S="$(grep -A 5 'kind: ComputeSubnetwork' "${DEPS:-}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"
CAPOOL_K8S="$(grep -A 5 'kind: PrivateCACAPool' "${DEPS:-}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"

API_BASE="https://managedkafka.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CLUSTER_URL="${API_BASE}/${PARENT}/clusters/${CLUSTER_ID}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_K8S}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
CAPOOL_URL="https://privateca.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/caPools/${CAPOOL_K8S}"

TOPIC_ID="mvt-${MV_UNIQUE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    # Delete functional check topic if it was created
    gcloud managed-kafka topics delete "${TOPIC_ID}" --cluster="${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true

    mv_kubectl get managedkafkacluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup ManagedKafkaCluster "${CLUSTER_K8S}" 720
    if [[ -n "${CAPOOL_K8S}" ]]; then
      mv_kubectl get privatecacapool "${CAPOOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup PrivateCACAPool "${CAPOOL_K8S}" 300
    fi
    if [[ -n "${SUBNET_K8S}" ]]; then
      mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    fi
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CLUSTER_URL}"
  else
    mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CLUSTER_URL}"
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
mv_enable_apis setup managedkafka.googleapis.com compute.googleapis.com privateca.googleapis.com logging.googleapis.com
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
    mv_wait_http deps subnetwork "${SUBNET_URL}" 200
  fi
  if [[ -n "${CAPOOL_K8S}" ]]; then
    mv_wait_ready deps PrivateCACAPool "${CAPOOL_K8S}" 300
    mv_wait_http deps capool "${CAPOOL_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
# ManagedKafka clusters can take several minutes to provision
mv_wait_ready create ManagedKafkaCluster "${CLUSTER_K8S}" 900
SNAP="$(mv_snapshot create ManagedKafkaCluster "${CLUSTER_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create cluster "${CLUSTER_URL}" 200

# Extract spec fields from applied object snapshot
WANT_VCPU="$(jq -r '.spec.capacityConfig.vcpuCount // empty' "${SNAP}")"
WANT_MEMORY="$(jq -r '.spec.capacityConfig.memoryBytes // empty' "${SNAP}")"
WANT_REBALANCE="$(jq -r '.spec.rebalanceConfig.mode // empty' "${SNAP}")"
WANT_SSL_RULES="$(jq -r '.spec.tlsConfig.sslPrincipalMappingRules // empty' "${SNAP}")"
WANT_SUBNET="$(jq -r '.spec.gcpConfig.accessConfig.networkConfigs[0].subnetworkRef.name // empty' "${SNAP}")"
WANT_CAPOOL="$(jq -r '.spec.tlsConfig.trustConfig.casConfigs[0].caPoolRef.name // empty' "${SNAP}")"

# Verify capacityConfig
if [[ -n "${WANT_VCPU}" ]]; then
  mv_expect_jq create "cloud vcpuCount matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" '(.capacityConfig.vcpuCount | tostring)' "${WANT_VCPU}"
fi
if [[ -n "${WANT_MEMORY}" ]]; then
  mv_expect_jq create "cloud memoryBytes matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" '(.capacityConfig.memoryBytes | tostring)' "${WANT_MEMORY}"
fi

# Verify rebalanceConfig mode (GCP enum values: 1=NO_REBALANCE, 2=AUTO_REBALANCE_ON_SCALE_UP)
if [[ -n "${WANT_REBALANCE}" ]]; then
  if [[ "${WANT_REBALANCE}" == "NO_REBALANCE" ]]; then
    mv_expect_jq create "cloud rebalanceConfig mode matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
      '((.rebalanceConfig.mode == 1 or .rebalanceConfig.mode == "NO_REBALANCE") | tostring)' "true"
  elif [[ "${WANT_REBALANCE}" == "AUTO_REBALANCE_ON_SCALE_UP" ]]; then
    mv_expect_jq create "cloud rebalanceConfig mode matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
      '((.rebalanceConfig.mode == 2 or .rebalanceConfig.mode == "AUTO_REBALANCE_ON_SCALE_UP") | tostring)' "true"
  fi
fi

# Verify gcpConfig subnet reference
if [[ -n "${WANT_SUBNET}" ]]; then
  mv_expect_jq create "cloud accessConfig subnet matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.gcpConfig.accessConfig.networkConfigs[0].subnet | split("/") | last)' "${WANT_SUBNET}"
fi

# Verify tlsConfig (new fields: tlsConfig, sslPrincipalMappingRules, trustConfig.casConfigs[].caPoolRef)
if [[ -n "${WANT_SSL_RULES}" ]]; then
  mv_expect_jq create "cloud tlsConfig.sslPrincipalMappingRules matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '.tlsConfig.sslPrincipalMappingRules' "${WANT_SSL_RULES}"
fi
if [[ -n "${WANT_CAPOOL}" ]]; then
  mv_expect_jq create "cloud tlsConfig caPool matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.tlsConfig.trustConfig.casConfigs[0].caPool | split("/") | last)' "${WANT_CAPOOL}"
fi

# Out of band gcloud describe
mv_cli create gcloud-describe -- gcloud managed-kafka clusters describe "${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${CLUSTER_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud describe returns created cluster" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud describe returns created cluster" FAIL cloud/create-gcloud-describe.txt "cluster id not found in gcloud describe output"
fi

# Functional check: create a topic in the cluster and list topics
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if mv_cli create gcloud-create-topic -- gcloud managed-kafka topics create "${TOPIC_ID}" \
      --cluster="${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" \
      --partitions=1 --replication-factor=3; then
    mv_record create "created topic in cluster via gcloud" PASS cloud/create-gcloud-create-topic.txt ""
  else
    mv_record create "created topic in cluster via gcloud" FAIL cloud/create-gcloud-create-topic.txt "gcloud topics create failed"
  fi

  mv_cli create gcloud-list-topics -- gcloud managed-kafka topics list "${CLUSTER_ID}" \
      --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${TOPIC_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-topics.txt"; then
    mv_record create "gcloud topics list includes created topic" PASS cloud/create-gcloud-list-topics.txt ""
  else
    mv_record create "gcloud topics list includes created topic" FAIL cloud/create-gcloud-list-topics.txt "topic id not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ManagedKafkaCluster "${CLUSTER_K8S}" 900
  SNAP="$(mv_snapshot update ManagedKafkaCluster "${CLUSTER_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update cluster "${CLUSTER_URL}" 200

  UPDATED_SSL_RULES="$(jq -r '.spec.tlsConfig.sslPrincipalMappingRules // empty' "${SNAP}")"
  if [[ -n "${UPDATED_SSL_RULES}" ]]; then
    mv_expect_jq update "cloud tlsConfig.sslPrincipalMappingRules updated to new spec" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '.tlsConfig.sslPrincipalMappingRules' "${UPDATED_SSL_RULES}"
  fi

  # Verify unchanged fields remain intact
  if [[ -n "${WANT_CAPOOL}" ]]; then
    mv_expect_jq update "cloud tlsConfig caPool remains intact after update" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '(.tlsConfig.trustConfig.casConfigs[0].caPool | split("/") | last)' "${WANT_CAPOOL}"
  fi
  if [[ -n "${WANT_VCPU}" ]]; then
    mv_expect_jq update "cloud vcpuCount remains intact after update" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '(.capacityConfig.vcpuCount | tostring)' "${WANT_VCPU}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ManagedKafkaCluster "${CLUSTER_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
# Delete functional topic first so cluster can be deleted cleanly
if [[ "${FUNCTIONAL}" == "1" ]]; then
  gcloud managed-kafka topics delete "${TOPIC_ID}" --cluster="${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true
fi

mv_delete delete ManagedKafkaCluster "${CLUSTER_K8S}" 720
mv_wait_http delete cluster-gone "${CLUSTER_URL}" 404

# Functional check: cluster removed from gcloud list
mv_cli delete gcloud-list-after-delete -- gcloud managed-kafka clusters list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${CLUSTER_ID}" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt"; then
  mv_record delete "cluster removed from gcloud list" FAIL cloud/delete-gcloud-list-after-delete.txt "found ${CLUSTER_ID} in list after delete"
else
  mv_record delete "cluster removed from gcloud list" PASS cloud/delete-gcloud-list-after-delete.txt ""
fi

# expect_cluster_audit PHASE LABEL WANT [TIMEOUT]
# Reads Cloud Audit Logs (admin activity) for write calls on the ManagedKafkaCluster.
# Uses mv_audit_calls on cluster-level methods (ending in Cluster), filtering out
# operations on sub-resources created during functional checks (e.g. CreateTopic/DeleteTopic).
expect_cluster_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"clusters/${CLUSTER_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(jq -r 'reduce (.[] | select(.protoPayload.methodName | endswith("Cluster"))) as $e ({seen: {}, out: []};
        ($e.operation.id // "") as $id
        | if $id == "" then .out += [$e]
          elif .seen[$id] then .
          else .seen[$id] = true | .out += [$e] end)
      | [.out[].protoPayload.methodName | split(".") | last] | join(",")' "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${CLUSTER_ID}" "${want}" "${got}" "${out}"
}

# Audit log check: verify Cloud Audit Logs for cluster
if [[ -n "${UPDATE:-}" ]]; then
  EXPECTED_AUDIT="CreateCluster,UpdateCluster,DeleteCluster"
else
  EXPECTED_AUDIT="CreateCluster,DeleteCluster"
fi
expect_cluster_audit delete audit-cluster "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CAPOOL_K8S}" ]]; then
  mv_delete teardown PrivateCACAPool "${CAPOOL_K8S}" 300
  mv_wait_http teardown capool-gone "${CAPOOL_URL}" 404
fi
if [[ -n "${SUBNET_K8S}" ]]; then
  mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_http teardown subnetwork-gone "${SUBNET_URL}" 404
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
