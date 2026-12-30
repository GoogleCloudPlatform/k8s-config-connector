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

# Human-style validation of the ManagedKafkaTopic controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/managedkafkatopic/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the managedkafkatopic test fixture)
#   FUNCTIONAL=1     run functional check (list topics via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/managedkafka/v1beta1/managedkafkatopic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ManagedKafkaTopic
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Audit check for ManagedKafkaTopic:
# On CreateTopic, GCP logs protoPayload.resourceName as parent cluster (".../clusters/..."),
# with topic in protoPayload.request.topicId or protoPayload.response.name.
# On UpdateTopic and DeleteTopic, GCP logs protoPayload.resourceName as ".../topics/${TOPIC_ID}".
expect_topic_audit() {
  local phase="$1" label="$2" topic_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND (protoPayload.resourceName:\"topics/${topic_id}\" OR (protoPayload.methodName=\"google.cloud.managedkafka.v1.ManagedKafka.CreateTopic\" AND (protoPayload.request.topicId=\"${topic_id}\" OR protoPayload.response.name:\"${topic_id}\"))) AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 10
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${topic_id}" "${want}" "${got}" "${out}"
}

# Pre-render manifests so names and expected values are derived from what is applied
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixtures so out-of-band checks never ask KCC.
TOPIC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TOPIC_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TOPIC_ID="${TOPIC_ID:-${TOPIC_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

# Cluster name from create.yaml (clusterRef.name) or dependencies.yaml
CLUSTER_K8S="$(grep -A 3 '^[[:space:]]*clusterRef:' "${CREATE}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"
if [[ -z "${CLUSTER_K8S}" ]]; then
  CLUSTER_K8S="$(grep -A 5 'kind: ManagedKafkaCluster' "${DEPS:-}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"
fi
CLUSTER_ID="$(grep -A 10 'kind: ManagedKafkaCluster' "${DEPS:-}" | grep '^[[:space:]]*resourceID:' | head -n 1 | awk '{print $2}' || true)"
CLUSTER_ID="${CLUSTER_ID:-${CLUSTER_K8S}}"
if [[ -z "${CLUSTER_ID}" ]]; then
  CLUSTER_EXT="$(grep -A 3 '^[[:space:]]*clusterRef:' "${CREATE}" | grep '^[[:space:]]*external:' | head -n 1 | awk '{print $2}' || true)"
  CLUSTER_ID="${CLUSTER_EXT##*/}"
fi

# Dependency K8s names
NET_K8S="$(grep -A 5 'kind: ComputeNetwork' "${DEPS:-}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"
SUBNET_K8S="$(grep -A 5 'kind: ComputeSubnetwork' "${DEPS:-}" | grep '^[[:space:]]*name:' | head -n 1 | awk '{print $2}' || true)"

API_BASE="https://managedkafka.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/clusters/${CLUSTER_ID}"
CLUSTER_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/clusters/${CLUSTER_ID}"
TOPIC_URL="${API_BASE}/${PARENT}/topics/${TOPIC_ID}"
TOPICS_LIST_URL="${API_BASE}/${PARENT}/topics"
EXPECTED_TOPIC_NAME="${PARENT}/topics/${TOPIC_ID}"
NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get managedkafkatopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup ManagedKafkaTopic "${TOPIC_K8S}" 300
    if [[ -n "${CLUSTER_K8S}" ]]; then
      mv_kubectl get managedkafkacluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup ManagedKafkaCluster "${CLUSTER_K8S}" 720
    fi
    if [[ -n "${SUBNET_K8S}" ]]; then
      mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 300
    fi
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (topic gone)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TOPIC_URL}"
  else
    mv_record cleanup "no leaked GCP resources (topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TOPIC_URL}"
  fi

  if [[ -n "${CLUSTER_ID}" ]]; then
    local code_cluster
    code_cluster="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
    if [[ "${code_cluster}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (cluster gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
    elif [[ "${code_cluster}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
        "could not verify (HTTP ${code_cluster}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CLUSTER_URL}"
    else
      mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
        "HTTP ${code_cluster}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CLUSTER_URL}"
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
mv_enable_apis setup managedkafka.googleapis.com compute.googleapis.com logging.googleapis.com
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
  if [[ -n "${CLUSTER_K8S}" ]]; then
    # ManagedKafka cluster can take 4-8 minutes to provision
    mv_wait_ready deps ManagedKafkaCluster "${CLUSTER_K8S}" 900
    mv_wait_http deps cluster "${CLUSTER_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ManagedKafkaTopic "${TOPIC_K8S}" 300
SNAP="$(mv_snapshot create ManagedKafkaTopic "${TOPIC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "status.externalRef populated and matches expected" "${SNAP}" '.status.externalRef' "${EXPECTED_TOPIC_NAME}"

mv_wait_http create topic "${TOPIC_URL}" 200
mv_expect_jq create "cloud topic name matches expected" "${MV_RUN_DIR}/cloud/create-topic.json" '.name' "${EXPECTED_TOPIC_NAME}"

WANT_PARTITION_COUNT="$(jq -r '.spec.partitionCount // empty' "${SNAP}")"
if [[ -n "${WANT_PARTITION_COUNT}" ]]; then
  mv_expect_jq create "cloud partitionCount matches spec" "${MV_RUN_DIR}/cloud/create-topic.json" '(.partitionCount // empty) | tostring' "${WANT_PARTITION_COUNT}"
fi

WANT_REPLICATION_FACTOR="$(jq -r '.spec.replicationFactor // empty' "${SNAP}")"
if [[ -n "${WANT_REPLICATION_FACTOR}" ]]; then
  mv_expect_jq create "cloud replicationFactor matches spec" "${MV_RUN_DIR}/cloud/create-topic.json" '(.replicationFactor // empty) | tostring' "${WANT_REPLICATION_FACTOR}"
fi

for k in $(jq -r '.spec.configs // {} | keys[]?' "${SNAP}"); do
  want_val="$(jq -r --arg k "$k" '.spec.configs[$k]' "${SNAP}")"
  mv_expect_jq create "cloud configs[${k}] matches spec" "${MV_RUN_DIR}/cloud/create-topic.json" ".configs[\"${k}\"]" "${want_val}"
done

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud managed-kafka topics describe "${TOPIC_ID}" \
  --cluster="${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if jq -e . "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" >/dev/null 2>&1; then
  mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_TOPIC_NAME}"
  if [[ -n "${WANT_PARTITION_COUNT}" ]]; then
    mv_expect_jq create "gcloud describe partitionCount matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '(.partitionCount // empty) | tostring' "${WANT_PARTITION_COUNT}"
  fi
fi

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. Topic appears in REST ListTopics
  LIST_CODE="$(mv_rest create list-topics GET "${TOPICS_LIST_URL}")"
  mv_expect_http create "REST GET list-topics returns 200" 200 "${LIST_CODE}" "cloud/create-list-topics.json"
  FOUND_TOPIC="$(jq -r --arg name "${EXPECTED_TOPIC_NAME}" '[.topics[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-topics.json")"
  mv_expect_eq create "REST list-topics includes created topic" "${EXPECTED_TOPIC_NAME}" "${FOUND_TOPIC}" cloud/create-list-topics.json

  # 2. Topic appears in gcloud managed-kafka topics list
  mv_cli create gcloud-list-topics -- gcloud managed-kafka topics list "${CLUSTER_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-topics.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-topics.json"
  GCLOUD_FOUND_TOPIC="$(jq -r --arg name "${EXPECTED_TOPIC_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list-topics.json")"
  mv_expect_eq create "gcloud list topics includes created topic" "${EXPECTED_TOPIC_NAME}" "${GCLOUD_FOUND_TOPIC}" cloud/create-gcloud-list-topics.json

  mv_record create "data plane functional check" INFO "" \
    "Managed Service for Apache Kafka data plane (producing/consuming messages) requires client connectivity within the VPC where the cluster networkConfigs are attached; control plane list and describe verified out of band"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ManagedKafkaTopic "${TOPIC_K8S}" 300
  SNAP="$(mv_snapshot update ManagedKafkaTopic "${TOPIC_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_expect_jq update "status.externalRef still matches expected" "${SNAP}" '.status.externalRef' "${EXPECTED_TOPIC_NAME}"

  mv_wait_http update topic "${TOPIC_URL}" 200
  WANT_UPD_PARTITION_COUNT="$(jq -r '.spec.partitionCount // empty' "${SNAP}")"
  if [[ -n "${WANT_UPD_PARTITION_COUNT}" ]]; then
    mv_expect_jq update "cloud partitionCount updated to new spec" "${MV_RUN_DIR}/cloud/update-topic.json" '(.partitionCount // empty) | tostring' "${WANT_UPD_PARTITION_COUNT}"
  fi

  for k in $(jq -r '.spec.configs // {} | keys[]?' "${SNAP}"); do
    want_val="$(jq -r --arg k "$k" '.spec.configs[$k]' "${SNAP}")"
    mv_expect_jq update "cloud configs[${k}] updated to new spec" "${MV_RUN_DIR}/cloud/update-topic.json" ".configs[\"${k}\"]" "${want_val}"
  done

  # Describe via gcloud after update
  mv_cli update gcloud-describe -- gcloud managed-kafka topics describe "${TOPIC_ID}" \
    --cluster="${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if jq -e . "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" >/dev/null 2>&1; then
    if [[ -n "${WANT_UPD_PARTITION_COUNT}" ]]; then
      mv_expect_jq update "gcloud describe partitionCount updated to new spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '(.partitionCount // empty) | tostring' "${WANT_UPD_PARTITION_COUNT}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ManagedKafkaTopic "${TOPIC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
mv_expect_jq steady "status.externalRef retained during steady state (no-diff Update branch)" "${SNAP}" '.status.externalRef' "${EXPECTED_TOPIC_NAME}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ManagedKafkaTopic "${TOPIC_K8S}" 300
mv_wait_http delete topic-gone "${TOPIC_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. Topic absent from REST ListTopics
  LIST_DEL_CODE="$(mv_rest delete list-topics-after-delete GET "${TOPICS_LIST_URL}")"
  mv_expect_http delete "REST GET list-topics after delete returns 200" 200 "${LIST_DEL_CODE}" "cloud/delete-list-topics-after-delete.json"
  DEL_FOUND="$(jq -r --arg name "${EXPECTED_TOPIC_NAME}" '[.topics[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-topics-after-delete.json")"
  mv_expect_eq delete "REST list-topics no longer contains deleted topic" "" "${DEL_FOUND}" cloud/delete-list-topics-after-delete.json

  # 2. Topic absent from gcloud list
  mv_cli delete gcloud-list-after-delete -- gcloud managed-kafka topics list "${CLUSTER_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  GCLOUD_DEL_FOUND="$(jq -r --arg name "${EXPECTED_TOPIC_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json")"
  mv_expect_eq delete "gcloud list no longer contains deleted topic" "" "${GCLOUD_DEL_FOUND}" cloud/delete-gcloud-list-after-delete.json
fi

# Audit logs check: verify CreateTopic, UpdateTopic, DeleteTopic write calls
if [[ -n "${UPDATE:-}" ]]; then
  EXPECTED_AUDIT="CreateTopic,UpdateTopic,DeleteTopic"
else
  EXPECTED_AUDIT="CreateTopic,DeleteTopic"
fi
expect_topic_audit delete audit-topic "${TOPIC_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CLUSTER_K8S}" ]]; then
  mv_delete teardown ManagedKafkaCluster "${CLUSTER_K8S}" 720
  mv_wait_http teardown cluster-gone "${CLUSTER_URL}" 404 720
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
