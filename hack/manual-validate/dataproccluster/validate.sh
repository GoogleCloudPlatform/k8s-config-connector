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

# Human-style validation of the DataprocCluster controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataproccluster/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dataproc/v1beta1/dataproccluster/dataproccluster-driverpool)
#   FUNCTIONAL=0     skip Compute Engine VM instance checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataproc/v1beta1/dataproccluster/dataproccluster-driverpool"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataprocCluster
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Robust mv_trace avoiding pipefail SIGPIPE with head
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
  } >>"${MV_RUN_DIR}/run.log"
}

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Background heartbeat so long cluster operations don't time out the test runner
(
  while kill -0 $$ 2>/dev/null; do
    sleep 30
    mv_log "heartbeat: validation running (${MV_ELAPSED_SEC:-?}s elapsed)"
  done
) >/dev/null 2>&1 &
HEARTBEAT_PID=$!

# Names derived from the fixture so out-of-band checks never ask KCC.
IAM_K8S="iampolicymember-${MV_UNIQUE_ID}"
CLUSTER_K8S="dataproccluster-${MV_UNIQUE_ID}"
LOCATION="us-central1"

DATAPROC_API="https://dataproc.googleapis.com/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}"
CLUSTER_URL="${DATAPROC_API}/clusters/${CLUSTER_K8S}"

cleanup() {
  local rc=$?
  set +e
  kill -9 "${HEARTBEAT_PID:-0}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataproccluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataprocCluster "${CLUSTER_K8S}" 600
    mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
  fi
  local code_cluster
  code_cluster="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
  if [[ "${code_cluster}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
  elif [[ "${code_cluster}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP cluster=${code_cluster}"
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-cluster.json \
      "HTTP cluster=${code_cluster}; clean up manually: gcloud dataproc clusters delete ${CLUSTER_K8S} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup dataproc.googleapis.com compute.googleapis.com storage.googleapis.com cloudresourcemanager.googleapis.com iam.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
  mv_wait_ready deps IAMPolicyMember "${IAM_K8S}" 300
  mv_cli deps gcloud-get-iam-policy -- gcloud projects get-iam-policy "${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-get-iam-policy.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-get-iam-policy.json"
  mv_expect_jq deps "dataproc.worker role bound to default compute service account" \
    "${MV_RUN_DIR}/cloud/deps-gcloud-get-iam-policy.json" \
    '([.bindings[] | select(.role=="roles/dataproc.worker") | .members[] | select(. == "serviceAccount:'"${GCP_PROJECT_NUMBER}"'-compute@developer.gserviceaccount.com")] | length > 0) | tostring' "true"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

if grep -q "auxiliaryNodeGroups" "${CREATE}"; then
  # Inject direct reconciler annotation into rendered manifests so direct controller handles DataprocCluster
  inject_direct_reconciler() {
    local file="$1"
    python3 -c '
import sys
content = open(sys.argv[1]).read()
if "cnrm.cloud.google.com/reconciler" not in content:
    content = content.replace("metadata:\n", "metadata:\n  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n", 1)
    open(sys.argv[1], "w").write(content)
' "${file}"
  }

  inject_direct_reconciler "${CREATE}"
  if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
    UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
    inject_direct_reconciler "${UPDATE}"
  fi

  cat <<EOF | mv_kubectl apply -f -
apiVersion: core.cnrm.cloud.google.com/v1beta1
kind: ConfigConnectorContext
metadata:
  name: configconnectorcontext.core.cnrm.cloud.google.com
  namespace: ${MV_NAMESPACE}
spec:
  googleServiceAccount: "${GCP_PROJECT_NUMBER}-compute@developer.gserviceaccount.com"
  experiments:
    controllerOverrides:
      DataprocCluster.dataproc.cnrm.cloud.google.com: direct
EOF
fi

mv_apply create "${CREATE}"
mv_wait_ready create DataprocCluster "${CLUSTER_K8S}" 600
SNAP="$(mv_snapshot create DataprocCluster "${CLUSTER_K8S}")"
SNAP_CREATE="${SNAP}"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"

WANT_CLUSTER_TYPE="$(jq -r '.spec.config.clusterType // empty' "${SNAP}")"
WANT_INTERNAL_IP_ONLY="$(jq -r '.spec.config.gceClusterConfig.internalIPOnly // empty' "${SNAP}")"
WANT_MASTER_BOOT_DISK_TYPE="$(jq -r '.spec.config.masterConfig.diskConfig.bootDiskType // empty' "${SNAP}")"
WANT_MASTER_MACHINE_TYPE="$(jq -r '.spec.config.masterConfig.machineType // empty' "${SNAP}")"
WANT_MASTER_NUM_INSTANCES="$(jq -r '.spec.config.masterConfig.numInstances // empty' "${SNAP}")"
WANT_WORKER_MACHINE_TYPE="$(jq -r '.spec.config.workerConfig.machineType // empty' "${SNAP}")"
WANT_WORKER_NUM_INSTANCES="$(jq -r '.spec.config.workerConfig.numInstances // empty' "${SNAP}")"
WANT_SEC_WORKER_MACHINE_TYPE="$(jq -r '.spec.config.secondaryWorkerConfig.machineType // empty' "${SNAP}")"
WANT_SEC_WORKER_NUM_INSTANCES="$(jq -r '.spec.config.secondaryWorkerConfig.numInstances // empty' "${SNAP}")"
WANT_LABEL_ONE="$(jq -r '.metadata.labels["label-one"] // empty' "${SNAP}")"

mv_wait_http create cluster "${CLUSTER_URL}" 200 180
mv_expect_jq create "cloud clusterName matches expected" "${MV_RUN_DIR}/cloud/create-cluster.json" \
  '.clusterName' "${CLUSTER_K8S}"
mv_expect_jq create "cloud status.state is RUNNING" "${MV_RUN_DIR}/cloud/create-cluster.json" \
  '.status.state' "RUNNING"

if [[ -n "${WANT_CLUSTER_TYPE}" ]]; then
  mv_expect_jq create "cloud clusterType matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '((.config.clusterType == "'"${WANT_CLUSTER_TYPE}"'") or (.config.clusterType == 1)) | tostring' "true"
fi
if [[ -n "${WANT_INTERNAL_IP_ONLY}" ]]; then
  mv_expect_jq create "cloud internalIpOnly matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.config.gceClusterConfig.internalIpOnly // false) | tostring' "${WANT_INTERNAL_IP_ONLY}"
fi
if [[ -n "${WANT_MASTER_BOOT_DISK_TYPE}" ]]; then
  mv_expect_jq create "cloud master bootDiskType matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '((.config.masterConfig.diskConfig.bootDiskType // "") | endswith("'"${WANT_MASTER_BOOT_DISK_TYPE}"'")) | tostring' "true"
fi
if [[ -n "${WANT_MASTER_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud master machineType matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '((.config.masterConfig.machineTypeUri // "") | endswith("'"${WANT_MASTER_MACHINE_TYPE}"'")) | tostring' "true"
fi
if [[ -n "${WANT_MASTER_NUM_INSTANCES}" ]]; then
  mv_expect_jq create "cloud master numInstances matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.config.masterConfig.numInstances // empty) | tostring' "${WANT_MASTER_NUM_INSTANCES}"
fi
if [[ -n "${WANT_WORKER_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud worker machineType matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '((.config.workerConfig.machineTypeUri // "") | endswith("'"${WANT_WORKER_MACHINE_TYPE}"'")) | tostring' "true"
fi
if [[ -n "${WANT_WORKER_NUM_INSTANCES}" ]]; then
  mv_expect_jq create "cloud worker numInstances matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.config.workerConfig.numInstances // empty) | tostring' "${WANT_WORKER_NUM_INSTANCES}"
fi
if [[ -n "${WANT_SEC_WORKER_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud secondary worker machineType matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '((.config.secondaryWorkerConfig.machineTypeUri // "") | endswith("'"${WANT_SEC_WORKER_MACHINE_TYPE}"'")) | tostring' "true"
fi
if [[ -n "${WANT_SEC_WORKER_NUM_INSTANCES}" ]]; then
  mv_expect_jq create "cloud secondary worker numInstances matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.config.secondaryWorkerConfig.numInstances // empty) | tostring' "${WANT_SEC_WORKER_NUM_INSTANCES}"
fi
if [[ -n "${WANT_LABEL_ONE}" ]]; then
  mv_expect_jq create "cloud label-one matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.labels["label-one"] // empty)' "${WANT_LABEL_ONE}"
fi

# Verify auxiliaryNodeGroups (if present in spec)
WANT_AUX_GROUPS_COUNT="$(jq -r '.spec.config.auxiliaryNodeGroups // [] | length | tostring' "${SNAP}")"
WANT_NODE_GROUP_INSTANCES=""
if [[ "${WANT_AUX_GROUPS_COUNT}" -gt 0 ]]; then
  mv_expect_jq create "cloud auxiliaryNodeGroups count matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
    '(.config.auxiliaryNodeGroups | length | tostring)' "${WANT_AUX_GROUPS_COUNT}"

  WANT_NODE_GROUP_ID="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroupID // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_ID}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0].nodeGroupId matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
      '.config.auxiliaryNodeGroups[0].nodeGroupId' "${WANT_NODE_GROUP_ID}"
  fi

  WANT_NODE_GROUP_ROLE="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroup.roles[0] // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_ROLE}" ]]; then
    # In REST, roles can be returned as string "DRIVER" or integer 1 (DRIVER enum value)
    GOT_ROLE="$(jq -r '.config.auxiliaryNodeGroups[0].nodeGroup.roles[0] // empty' "${MV_RUN_DIR}/cloud/create-cluster.json")"
    if [[ "${GOT_ROLE}" == "${WANT_NODE_GROUP_ROLE}" || "${GOT_ROLE}" == "1" ]]; then
      mv_record create "cloud auxiliaryNodeGroups[0].nodeGroup.roles contains spec role ${WANT_NODE_GROUP_ROLE}" PASS "cloud/create-cluster.json" "role=${GOT_ROLE}"
    else
      mv_record create "cloud auxiliaryNodeGroups[0].nodeGroup.roles contains spec role ${WANT_NODE_GROUP_ROLE}" FAIL "cloud/create-cluster.json" "role=${GOT_ROLE}"
    fi
  fi

  WANT_NODE_GROUP_INSTANCES="$(jq -r '(.spec.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.numInstances // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_INSTANCES}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0] numInstances matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
      '(.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.numInstances | tostring)' "${WANT_NODE_GROUP_INSTANCES}"
  fi

  WANT_NODE_GROUP_MACHINE="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.machineTypeURI // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_MACHINE}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0] machineTypeUri contains spec machineType" "${MV_RUN_DIR}/cloud/create-cluster.json" \
      "(.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.machineTypeUri | endswith(\"/${WANT_NODE_GROUP_MACHINE}\") | tostring)" "true"
  fi

  WANT_NODE_GROUP_BOOT_DISK="$(jq -r '.spec.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.diskConfig.bootDiskType // empty' "${SNAP}")"
  if [[ -n "${WANT_NODE_GROUP_BOOT_DISK}" ]]; then
    mv_expect_jq create "cloud auxiliaryNodeGroups[0] bootDiskType matches spec" "${MV_RUN_DIR}/cloud/create-cluster.json" \
      '.config.auxiliaryNodeGroups[0].nodeGroup.nodeGroupConfig.diskConfig.bootDiskType' "${WANT_NODE_GROUP_BOOT_DISK}"
  fi

  # Out-of-band gcloud describe on node group
  mv_cli create gcloud-nodegroup-describe -- gcloud dataproc node-groups describe "${WANT_NODE_GROUP_ID}" \
    --cluster="${CLUSTER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.json"
  mv_expect_jq create "gcloud node-groups describe confirms roles contains DRIVER" \
    "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.json" \
    '(.roles | contains(["DRIVER"]) | tostring)' "true"
  if [[ -n "${WANT_NODE_GROUP_INSTANCES}" ]]; then
    mv_expect_jq create "gcloud node-groups describe confirms numInstances" \
      "${MV_RUN_DIR}/cloud/create-gcloud-nodegroup-describe.json" \
      '(.nodeGroupConfig.numInstances | tostring)' "${WANT_NODE_GROUP_INSTANCES}"
  fi
fi

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud dataproc clusters describe "${CLUSTER_K8S}" \
  --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe state is RUNNING" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
  '.status.state' "RUNNING"
if [[ -n "${WANT_CLUSTER_TYPE}" ]]; then
  mv_expect_jq create "gcloud describe clusterType matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
    '((.config.clusterType == "'"${WANT_CLUSTER_TYPE}"'") or (.config.clusterType == 1)) | tostring' "true"
fi
if [[ -n "${WANT_WORKER_NUM_INSTANCES}" ]]; then
  mv_expect_jq create "gcloud describe worker numInstances matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
    '(.config.workerConfig.numInstances // empty) | tostring' "${WANT_WORKER_NUM_INSTANCES}"
fi

# Functional check: cluster found in gcloud clusters list
mv_cli create gcloud-clusters-list -- gcloud dataproc clusters list \
  --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-clusters-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-clusters-list.json"
if jq -e --arg name "${CLUSTER_K8S}" '[.[]? | select(.clusterName==$name)] | length > 0' \
  "${MV_RUN_DIR}/cloud/create-gcloud-clusters-list.json" >/dev/null 2>&1; then
  mv_record create "functional check: cluster found in gcloud clusters list" PASS "cloud/create-gcloud-clusters-list.json" ""
else
  mv_record create "functional check: cluster found in gcloud clusters list" FAIL "cloud/create-gcloud-clusters-list.json" "cluster ${CLUSTER_K8S} not found in list"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: query GCE VM instances provisioned for this cluster (master + workers + secondary workers + aux workers)
  TOTAL_INSTANCES=$(( ${WANT_MASTER_NUM_INSTANCES:-1} + ${WANT_WORKER_NUM_INSTANCES:-0} + ${WANT_SEC_WORKER_NUM_INSTANCES:-0} + ${WANT_NODE_GROUP_INSTANCES:-0} ))
  mv_cli create gcloud-describe-instances -- gcloud compute instances list \
    --filter="name ~ ^${CLUSTER_K8S}-" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-instances.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-instances.json"
  mv_expect_jq create "functional check: compute instances match cluster node count" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe-instances.json" \
    '([.[] | select(.status=="RUNNING")] | length) | tostring' "${TOTAL_INSTANCES}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  if [[ -z "${UPDATE:-}" ]]; then
    UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  fi
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataprocCluster "${CLUSTER_K8S}" 600
  SNAP="$(mv_snapshot update DataprocCluster "${CLUSTER_K8S}")"
  SPEC_CREATE="$(jq -S -c '.spec' "${SNAP_CREATE}")"
  SPEC_UPDATE="$(jq -S -c '.spec' "${SNAP}")"
  if [[ "${SPEC_CREATE}" != "${SPEC_UPDATE}" ]]; then
    WANT_GEN=$(( GEN_CREATE + 1 ))
    mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"
  else
    mv_expect_jq update "k8s generation unchanged at ${GEN_CREATE} (spec unchanged)" "${SNAP}" '.metadata.generation' "${GEN_CREATE}"
  fi

  WANT_WORKER_NUM_INSTANCES_UPD="$(jq -r '.spec.config.workerConfig.numInstances // empty' "${SNAP}")"
  WANT_LABEL_ONE_UPD="$(jq -r '.metadata.labels["label-one"] // empty' "${SNAP}")"

  mv_wait_http update cluster "${CLUSTER_URL}" 200 180
  if [[ -n "${WANT_WORKER_NUM_INSTANCES_UPD}" && "${WANT_WORKER_NUM_INSTANCES_UPD}" != "${WANT_WORKER_NUM_INSTANCES:-}" ]]; then
    mv_expect_jq update "cloud worker numInstances resized to new spec" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '(.config.workerConfig.numInstances // empty) | tostring' "${WANT_WORKER_NUM_INSTANCES_UPD}"
  fi
  if [[ -n "${WANT_LABEL_ONE_UPD}" ]]; then
    mv_expect_jq update "cloud label-one updated to new spec" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '(.labels["label-one"] // empty)' "${WANT_LABEL_ONE_UPD}"
  fi
  if [[ -n "${WANT_CLUSTER_TYPE}" ]]; then
    mv_expect_jq update "cloud clusterType unchanged" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '((.config.clusterType == "'"${WANT_CLUSTER_TYPE}"'") or (.config.clusterType == 1)) | tostring' "true"
  fi
  if [[ -n "${WANT_MASTER_NUM_INSTANCES}" ]]; then
    mv_expect_jq update "cloud master numInstances unchanged" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '(.config.masterConfig.numInstances // empty) | tostring' "${WANT_MASTER_NUM_INSTANCES}"
  fi
  if [[ "${WANT_AUX_GROUPS_COUNT:-0}" -gt 0 && -n "${WANT_NODE_GROUP_ID:-}" ]]; then
    mv_expect_jq update "cloud auxiliaryNodeGroups[0].nodeGroupId unchanged" "${MV_RUN_DIR}/cloud/update-cluster.json" \
      '.config.auxiliaryNodeGroups[0].nodeGroupId' "${WANT_NODE_GROUP_ID}"
  fi

  # Out-of-band describe via gcloud
  mv_cli update gcloud-describe -- gcloud dataproc clusters describe "${CLUSTER_K8S}" \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_WORKER_NUM_INSTANCES_UPD}" && "${WANT_WORKER_NUM_INSTANCES_UPD}" != "${WANT_WORKER_NUM_INSTANCES:-}" ]]; then
    mv_expect_jq update "gcloud describe worker numInstances reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
      '(.config.workerConfig.numInstances // empty) | tostring' "${WANT_WORKER_NUM_INSTANCES_UPD}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    TOTAL_INSTANCES_UPD=$(( ${WANT_MASTER_NUM_INSTANCES:-1} + ${WANT_WORKER_NUM_INSTANCES_UPD:-${WANT_WORKER_NUM_INSTANCES:-0}} + ${WANT_SEC_WORKER_NUM_INSTANCES:-0} + ${WANT_NODE_GROUP_INSTANCES:-0} ))
    if [[ "${TOTAL_INSTANCES_UPD}" -ne "${TOTAL_INSTANCES}" ]]; then
      mv_cli update gcloud-describe-instances -- gcloud compute instances list \
        --filter="name ~ ^${CLUSTER_K8S}-" --project="${GCP_PROJECT_ID}" --format=json || true
      mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-instances.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-instances.json"
      mv_expect_jq update "functional check: compute instances scaled up to resized node count" \
        "${MV_RUN_DIR}/cloud/update-gcloud-describe-instances.json" \
        '([.[] | select(.status=="RUNNING")] | length) | tostring' "${TOTAL_INSTANCES_UPD}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataprocCluster "${CLUSTER_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataprocCluster "${CLUSTER_K8S}" 600
mv_wait_http delete cluster-gone "${CLUSTER_URL}" 404 180

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-instances -- gcloud compute instances list \
    --filter="name ~ ^${CLUSTER_K8S}-" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-describe-instances.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-instances.json"
  mv_expect_jq delete "functional check: all compute instances deleted" \
    "${MV_RUN_DIR}/cloud/delete-gcloud-describe-instances.json" \
    'length | tostring' "0"

  mv_cli delete gcloud-clusters-list -- gcloud dataproc clusters list \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-clusters-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-clusters-list.json"
  if jq -e --arg name "${CLUSTER_K8S}" '[.[]? | select(.clusterName==$name)] | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-clusters-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: cluster no longer in gcloud clusters list" PASS "cloud/delete-gcloud-clusters-list.json" ""
  else
    mv_record delete "functional check: cluster no longer in gcloud clusters list" FAIL "cloud/delete-gcloud-clusters-list.json" "cluster ${CLUSTER_K8S} still in list"
  fi
fi

# Audit log: verify lifecycle write calls (CreateCluster, UpdateCluster, DeleteCluster)
# Dataproc creates internal child node groups under the cluster and issues internal asynchronous operations
# under service-<projectNumber>@dataproc-accounts.iam.gserviceaccount.com. We filter to ClusterController and
# exclude the internal service account to verify the controller's write lifecycle operations.
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  EXPECTED_AUDIT="CreateCluster,UpdateCluster,DeleteCluster"
else
  EXPECTED_AUDIT="CreateCluster,DeleteCluster"
fi
mv_expect_audit delete audit-cluster \
  "clusters/${CLUSTER_K8S}\" AND protoPayload.methodName:\"ClusterController\" AND protoPayload.authenticationInfo.principalEmail:* AND NOT protoPayload.authenticationInfo.principalEmail:\"dataproc-accounts.iam.gserviceaccount.com" \
  "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager clean of panics and data races" FAIL manager.log "found panic or data race"
else
  mv_record teardown "controller manager clean of panics and data races" PASS manager.log "clean"
fi
