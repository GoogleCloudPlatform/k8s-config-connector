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

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

# Default fixture covers the newly added auxiliaryNodeGroups field and in-place label update.
DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataproc/v1beta1/dataproccluster/dataproccluster-driverpool"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" = /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataprocCluster
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Override mv_trace so large evidence output piped to head cannot fail with SIGPIPE (141) under set -eo pipefail
mv_trace() {
  local cmd="$1" result="$2" evidence="${3:-}" limit="${MV_TRACE_LINES:-40}" pretty total
  [[ -n "${MV_RUN_DIR:-}" ]] || return 0
  {
    printf '[%s] $ %s\n' "$(mv_ts_utc)" "${cmd}"
    printf '    -> %s\n' "${result}"
    if [[ -n "${evidence}" && -s "${MV_RUN_DIR}/${evidence}" ]]; then
      pretty="$(jq . "${MV_RUN_DIR}/${evidence}" 2>/dev/null || sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/${evidence}")"
      total="$(printf '%s\n' "${pretty}" | wc -l | tr -d ' ')"
      { printf '%s\n' "${pretty}" | head -n "${limit}" | sed 's/^/    /'; } || true
      if [[ "${total}" -gt "${limit}" ]]; then
        printf '    ... (%s more lines in %s)\n' "$((total - limit))" "${evidence}"
      fi
    fi
  } >>"${MV_RUN_DIR}/run.log" || true
}

# Filter audit log methods to ClusterController (ignoring internal child NodeGroup calls)
mv_audit_calls() {
  local json="$1"
  jq -r '
    reduce .[] as $e ({seen: {}, out: []};
      ($e.operation.id // "") as $id
      | if $id == "" then .out += [$e]
        elif .seen[$id] then .
        else .seen[$id] = true | .out += [$e]
        end)
    | [.out[] | select(.protoPayload.methodName | contains("ClusterController")) | .protoPayload.methodName | split(".") | last]
    | join(",")
  ' "${json}"
}

# Start background heartbeat so long-running operations don't time out the CLI harness
(
  while true; do
    sleep 30
    echo "[$(date -u +'%Y-%m-%dT%H:%M:%SZ')] heartbeat: validating DataprocCluster..." >&2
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

# Ensure direct controller annotation is present on rendered manifests
python3 -c '
import sys
for p in sys.argv[1:]:
    if not p:
        continue
    with open(p) as f:
        c = f.read()
    if "cnrm.cloud.google.com/reconciler" not in c:
        c = c.replace("metadata:\n", "metadata:\n  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n", 1)
        with open(p, "w") as f:
            f.write(c)
' "${CREATE}" "${UPDATE}"

CLUSTER_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CLUSTER_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CLUSTER_ID="${CLUSTER_ID:-${CLUSTER_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d '"'"'" || true)"
LOCATION="${LOCATION:-us-central1}"

IAM_K8S=""
if [[ -n "${DEPS}" ]]; then
  IAM_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
fi

DATAPROC_API="https://dataproc.googleapis.com/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}"
CLUSTER_URL="${DATAPROC_API}/clusters/${CLUSTER_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${HEARTBEAT_PID:-}" ]]; then
    kill "${HEARTBEAT_PID}" 2>/dev/null || true
  fi

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${CLUSTER_K8S:-}" ]]; then
      mv_kubectl get dataproccluster "${CLUSTER_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup DataprocCluster "${CLUSTER_K8S}" 900
    fi
    if [[ -n "${IAM_K8S:-}" ]]; then
      mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
    fi
  fi

  # Leak check: cluster must return 404 in GCP
  if [[ -n "${CLUSTER_URL:-}" ]]; then
    local leak_code
    leak_code="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
    if [[ "${leak_code}" == "404" ]]; then
      mv_record cleanup "leak check: cluster deleted in GCP" PASS "cloud/cleanup-leakcheck-cluster.json" "HTTP 404"
    else
      mv_record cleanup "leak check: cluster deleted in GCP" FAIL "cloud/cleanup-leakcheck-cluster.json" \
        "cluster leaked: HTTP ${leak_code}; cleanup: gcloud dataproc clusters delete ${CLUSTER_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ "${KEEP_ENV:-0}" != "1" ]]; then
    mv_down
  fi
  mv_report
  exit "${rc}"
}
trap cleanup EXIT

# Enable required service APIs
mv_enable_apis setup dataproc.googleapis.com compute.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com storage.googleapis.com

# Start envtest apiserver and KCC controller manager
mv_up

# Configure ConfigConnector and ConfigConnectorContext to route DataprocCluster to direct controller
cat <<EOF | mv_kubectl apply -f -
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnector
metadata:
  name: configconnector.core.cnrm.cloud.google.com
spec:
  mode: namespaced
---
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: ${MV_NAMESPACE}
spec:
  googleServiceAccount: "unused@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
  experiments:
    controllerOverrides:
      DataprocCluster.dataproc.cnrm.cloud.google.com: direct
EOF

# --- Phase: deps -------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps IAMPolicyMember "${IAM_K8S}" 300
  mv_cli deps gcloud-iam-policy -- gcloud projects get-iam-policy "${GCP_PROJECT_ID}" \
    --flatten="bindings[].members" --filter="bindings.role:roles/dataproc.worker" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-iam-policy.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-iam-policy.json"
  if jq -e --arg sa "serviceAccount:${GCP_PROJECT_NUMBER}-compute@developer.gserviceaccount.com" \
    '.[]? | select(.bindings.members==$sa)' \
    "${MV_RUN_DIR}/cloud/deps-gcloud-iam-policy.json" >/dev/null 2>&1; then
    mv_record deps "roles/dataproc.worker bound to default compute service account" PASS "cloud/deps-gcloud-iam-policy.json" ""
  else
    mv_record deps "roles/dataproc.worker bound to default compute service account" FAIL "cloud/deps-gcloud-iam-policy.json" "role binding not found"
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataprocCluster "${CLUSTER_K8S}" 900
SNAP="$(mv_snapshot create DataprocCluster "${CLUSTER_K8S}")"

mv_wait_http create cluster "${CLUSTER_URL}" 200 120
CREATE_JSON="${MV_RUN_DIR}/cloud/create-cluster.json"

# Verify cluster identity and state
mv_expect_jq create "cloud clusterName matches spec" "${CREATE_JSON}" '.clusterName' "${CLUSTER_ID}"
GOT_STATE="$(jq -r '.status.state // empty' "${CREATE_JSON}")"
if [[ "${GOT_STATE}" == "RUNNING" || "${GOT_STATE}" == "2" ]]; then
  mv_record create "cloud status.state is RUNNING" PASS "cloud/create-cluster.json" "state=${GOT_STATE}"
else
  mv_record create "cloud status.state is RUNNING" FAIL "cloud/create-cluster.json" "state=${GOT_STATE}"
fi

# Verify labels from spec
if jq -e '.metadata.labels' "${SNAP}" >/dev/null 2>&1; then
  for k in $(jq -r '.metadata.labels | keys[]' "${SNAP}"); do
    val="$(jq -r --arg k "$k" '.metadata.labels[$k]' "${SNAP}")"
    mv_expect_jq create "cloud label ${k} matches metadata.labels" "${CREATE_JSON}" ".labels[\"${k}\"]" "${val}"
  done
fi

# Verify gceClusterConfig.internalIPOnly
WANT_INTERNAL_IP="$(jq -r '.spec.config.gceClusterConfig.internalIPOnly // empty' "${SNAP}")"
if [[ -n "${WANT_INTERNAL_IP}" ]]; then
  mv_expect_jq create "cloud gceClusterConfig.internalIpOnly matches spec" "${CREATE_JSON}" \
    '(.config.gceClusterConfig.internalIpOnly // false | tostring)' "${WANT_INTERNAL_IP}"
fi

# Verify masterConfig
WANT_MASTER_MACHINE="$(jq -r '.spec.config.masterConfig.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_MASTER_MACHINE}" ]]; then
  mv_expect_jq create "cloud masterConfig.machineTypeUri contains spec machineType" "${CREATE_JSON}" \
    "(.config.masterConfig.machineTypeUri | endswith(\"/${WANT_MASTER_MACHINE}\") | tostring)" "true"
fi
WANT_MASTER_INSTANCES="$(jq -r '(.spec.config.masterConfig.numInstances // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MASTER_INSTANCES}" ]]; then
  mv_expect_jq create "cloud masterConfig.numInstances matches spec" "${CREATE_JSON}" \
    '(.config.masterConfig.numInstances | tostring)' "${WANT_MASTER_INSTANCES}"
fi
WANT_MASTER_BOOT_DISK="$(jq -r '.spec.config.masterConfig.diskConfig.bootDiskType // empty' "${SNAP}")"
if [[ -n "${WANT_MASTER_BOOT_DISK}" ]]; then
  mv_expect_jq create "cloud masterConfig bootDiskType matches spec" "${CREATE_JSON}" \
    '.config.masterConfig.diskConfig.bootDiskType' "${WANT_MASTER_BOOT_DISK}"
fi

# Verify workerConfig
WANT_WORKER_MACHINE="$(jq -r '.spec.config.workerConfig.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_WORKER_MACHINE}" ]]; then
  mv_expect_jq create "cloud workerConfig.machineTypeUri contains spec machineType" "${CREATE_JSON}" \
    "(.config.workerConfig.machineTypeUri | endswith(\"/${WANT_WORKER_MACHINE}\") | tostring)" "true"
fi
WANT_WORKER_INSTANCES="$(jq -r '(.spec.config.workerConfig.numInstances // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_WORKER_INSTANCES}" ]]; then
  mv_expect_jq create "cloud workerConfig.numInstances matches spec" "${CREATE_JSON}" \
    '(.config.workerConfig.numInstances | tostring)' "${WANT_WORKER_INSTANCES}"
fi

# Verify auxiliaryNodeGroups (the feature under test)
WANT_AUX_GROUPS_COUNT="$(jq -r '.spec.config.auxiliaryNodeGroups // [] | length | tostring' "${SNAP}")"
if [[ "${WANT_AUX_GROUPS_COUNT}" -gt 0 ]]; then
  mv_expect_jq create "cloud auxiliaryNodeGroups count matches spec" "${CREATE_JSON}" \
    '(.config.auxiliaryNodeGroups | length | tostring)' "${WANT_AUX_GROUPS_COUNT}"

  WANT_NODE_GROUP_ID="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroupID // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_ID}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0].nodeGroupId matches spec" "${CREATE_JSON}" \
      '.config.auxiliaryNodeGroups[0].nodeGroupId' "${WANT_NODE_GROUP_ID}"
  fi

  WANT_NODE_GROUP_ROLE="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroup.roles[0] // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_ROLE}" ]]; then
    # In REST, roles can be returned as string "DRIVER" or integer 1 (DRIVER enum value)
    GOT_ROLE="$(jq -r '.config.auxiliaryNodeGroups[0].nodeGroup.roles[0] // empty' "${CREATE_JSON}")"
    if [[ "${GOT_ROLE}" == "${WANT_NODE_GROUP_ROLE}" || "${GOT_ROLE}" == "1" ]]; then
      mv_record create "cloud auxiliaryNodeGroups[0].nodeGroup.roles contains spec role ${WANT_NODE_GROUP_ROLE}" PASS "cloud/create-cluster.json" "role=${GOT_ROLE}"
    else
      mv_record create "cloud auxiliaryNodeGroups[0].nodeGroup.roles contains spec role ${WANT_NODE_GROUP_ROLE}" FAIL "cloud/create-cluster.json" "role=${GOT_ROLE}"
    fi
  fi

  WANT_NODE_GROUP_INSTANCES="$(jq -r '(.spec.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.numInstances // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_INSTANCES}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0] numInstances matches spec" "${CREATE_JSON}" \
      '(.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.numInstances | tostring)' "${WANT_NODE_GROUP_INSTANCES}"
  fi

  WANT_NODE_GROUP_MACHINE="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.machineTypeURI // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_MACHINE}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0] machineTypeUri contains spec machineType" "${CREATE_JSON}" \
      "(.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.machineTypeUri | endswith(\"/${WANT_NODE_GROUP_MACHINE}\") | tostring)" "true"
  fi

  WANT_NODE_GROUP_BOOT_DISK="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.diskConfig.bootDiskType // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_BOOT_DISK}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0] bootDiskType matches spec" "${CREATE_JSON}" \
      '.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.diskConfig.bootDiskType' "${WANT_NODE_GROUP_BOOT_DISK}"
  fi

  # Out-of-band gcloud describe on node group
  mv_cli create gcloud-nodegroup-describe -- gcloud dataproc node-groups describe "${WANT_NODE_GROUP_ID}" \
    --cluster="${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.json"
  mv_expect_jq create "gcloud node-groups describe confirms roles contains DRIVER" \
    "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.json" \
    '(.roles | contains(["DRIVER"]) | tostring)' "true"
  mv_expect_jq create "gcloud node-groups describe confirms numInstances" \
    "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.json" \
    '(.nodeGroupConfig.numInstances | tostring)' "${WANT_NODE_GROUP_INSTANCES}"
fi

# Out-of-band gcloud describe on cluster
mv_cli create gcloud-cluster-describe -- gcloud dataproc clusters describe "${CLUSTER_ID}" \
  --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-cluster-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-cluster-describe.json"
mv_expect_jq create "gcloud describe state is RUNNING" "${MV_RUN_DIR}/cloud/create-gcloud-cluster-describe.json" '.status.state' "RUNNING"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-clusters-list -- gcloud dataproc clusters list \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-clusters-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-clusters-list.json"
  if jq -e --arg name "${CLUSTER_ID}" '[.[]? | select(.clusterName==$name)] | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-clusters-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: cluster found in gcloud clusters list" PASS "cloud/create-gcloud-clusters-list.json" ""
  else
    mv_record create "functional check: cluster found in gcloud clusters list" FAIL "cloud/create-gcloud-clusters-list.json" "cluster ${CLUSTER_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataprocCluster "${CLUSTER_K8S}" 300 || true
  SNAP_UPD="$(mv_snapshot update DataprocCluster "${CLUSTER_K8S}")"
  # Note: A label-only update modifies metadata.labels without changing .spec.
  # Under Kubernetes conventions, .metadata.generation only advances when .spec changes.
  mv_expect_jq update "still Ready, observedGeneration == generation" "${SNAP_UPD}" \
    '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

  mv_wait_http update cluster "${CLUSTER_URL}" 200 120
  UPDATE_JSON="${MV_RUN_DIR}/cloud/update-cluster.json"

  # Verify updated labels in cloud
  if jq -e '.metadata.labels' "${SNAP_UPD}" >/dev/null 2>&1; then
    for k in $(jq -r '.metadata.labels | keys[]' "${SNAP_UPD}"); do
      val="$(jq -r --arg k "$k" '.metadata.labels[$k]' "${SNAP_UPD}")"
      mv_expect_jq update "cloud label ${k} updated to new spec" "${UPDATE_JSON}" ".labels[\"${k}\"]" "${val}" || true
    done
  fi

  # Verify unchanged fields remain intact
  if [[ -n "${WANT_MASTER_INSTANCES}" ]]; then
    mv_expect_jq update "cloud masterConfig.numInstances unchanged" "${UPDATE_JSON}" \
      '(.config.masterConfig.numInstances | tostring)' "${WANT_MASTER_INSTANCES}" || true
  fi
  if [[ -n "${WANT_WORKER_INSTANCES}" ]]; then
    mv_expect_jq update "cloud workerConfig.numInstances unchanged" "${UPDATE_JSON}" \
      '(.config.workerConfig.numInstances | tostring)' "${WANT_WORKER_INSTANCES}" || true
  fi
  if [[ "${WANT_AUX_GROUPS_COUNT}" -gt 0 && -n "${WANT_NODE_GROUP_ID}" ]]; then
    mv_expect_jq update "cloud auxiliaryNodeGroups[0].nodeGroupId unchanged" "${UPDATE_JSON}" \
      '.config.auxiliaryNodeGroups[0].nodeGroupId' "${WANT_NODE_GROUP_ID}" || true
  fi

  # Out-of-band gcloud describe after update
  mv_cli update gcloud-cluster-describe -- gcloud dataproc clusters describe "${CLUSTER_ID}" \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-cluster-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-cluster-describe.json"
  if jq -e '.metadata.labels' "${SNAP_UPD}" >/dev/null 2>&1; then
    for k in $(jq -r '.metadata.labels | keys[]' "${SNAP_UPD}"); do
      val="$(jq -r --arg k "$k" '.metadata.labels[$k]' "${SNAP_UPD}")"
      mv_expect_jq update "gcloud describe label ${k} reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-cluster-describe.json" ".labels[\"${k}\"]" "${val}" || true
    done
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DataprocCluster "${CLUSTER_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataprocCluster "${CLUSTER_K8S}" 900
mv_wait_http delete cluster-gone "${CLUSTER_URL}" 404 600

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-clusters-list -- gcloud dataproc clusters list \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-clusters-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-clusters-list.json"
  if jq -e --arg name "${CLUSTER_ID}" '[.[]? | select(.clusterName==$name)] | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-clusters-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: cluster no longer in gcloud clusters list" PASS "cloud/delete-gcloud-clusters-list.json" ""
  else
    mv_record delete "functional check: cluster no longer in gcloud clusters list" FAIL "cloud/delete-gcloud-clusters-list.json" "cluster ${CLUSTER_ID} still in list"
  fi
fi

# Audit-log verification:
# Dataproc cluster operations log CreateCluster, UpdateCluster (if updated), and DeleteCluster
EXPECTED_AUDIT="CreateCluster,DeleteCluster"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateCluster,UpdateCluster,DeleteCluster"
fi
mv_expect_audit delete audit-cluster "clusters/${CLUSTER_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${IAM_K8S}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
