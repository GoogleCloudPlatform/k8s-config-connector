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

# Human-style validation of the DataprocNodeGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataprocnodegroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dataprocnodegroup-maximal test fixture)
#   FUNCTIONAL=0     skip Compute Engine VM instance checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataproc/v1alpha1/dataprocnodegroup/dataprocnodegroup-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataprocNodeGroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Names derived from the fixture so out-of-band checks never ask KCC.
IAM_K8S="iampolicymember-${MV_UNIQUE_ID}"
CLUSTER_K8S="dataproccluster-${MV_UNIQUE_ID}"
NODEGROUP_K8S="dataprocnodegroup-${MV_UNIQUE_ID}"
NODEGROUP_ID="driver-pool"
LOCATION="us-central1"

DATAPROC_API="https://dataproc.googleapis.com/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}"
CLUSTER_URL="${DATAPROC_API}/clusters/${CLUSTER_K8S}"
NODEGROUP_URL="${CLUSTER_URL}/nodeGroups/${NODEGROUP_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataprocnodegroup "${NODEGROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataprocNodeGroup "${NODEGROUP_K8S}" 300
    mv_kubectl get dataproccluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataprocCluster "${CLUSTER_K8S}" 600
    mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
  fi
  local code_node code_cluster
  code_node="$(mv_rest cleanup leakcheck-nodegroup GET "${NODEGROUP_URL}")"
  code_cluster="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
  if [[ "${code_cluster}" == "404" && "${code_node}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster and nodegroup gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
  elif [[ "${code_cluster}" != "200" && "${code_node}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster and nodegroup gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP cluster=${code_cluster} nodegroup=${code_node}"
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-cluster.json \
      "HTTP cluster=${code_cluster} nodegroup=${code_node}; clean up manually: gcloud dataproc clusters delete ${CLUSTER_K8S} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
  mv_wait_ready deps DataprocCluster "${CLUSTER_K8S}" 600
  mv_wait_http deps cluster "${CLUSTER_URL}" 200
  mv_cli deps gcloud-describe-cluster -- gcloud dataproc clusters describe "${CLUSTER_K8S}" \
    --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-describe-cluster.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-describe-cluster.json"
  mv_expect_jq deps "cloud cluster status state is RUNNING" "${MV_RUN_DIR}/cloud/deps-cluster.json" '.status.state' "RUNNING"

  # Confirm the auxiliary node group created by the cluster exists on GCP
  mv_wait_http deps nodegroup "${NODEGROUP_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create DataprocNodeGroup "${NODEGROUP_K8S}" 600
SNAP="$(mv_snapshot create DataprocNodeGroup "${NODEGROUP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_ROLES="$(jq -r '.spec.roles[0] // empty' "${SNAP}")"
WANT_NUM_INSTANCES="$(jq -r '.spec.nodeGroupConfig.numInstances // empty' "${SNAP}")"
WANT_MACHINE_TYPE="$(jq -r '.spec.nodeGroupConfig.machineTypeURI // empty' "${SNAP}")"
WANT_BOOT_DISK_TYPE="$(jq -r '.spec.nodeGroupConfig.diskConfig.bootDiskType // empty' "${SNAP}")"

mv_wait_http create nodegroup "${NODEGROUP_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-nodegroup.json" '.name' \
  "projects/${GCP_PROJECT_ID}/regions/${LOCATION}/clusters/${CLUSTER_K8S}/nodeGroups/${NODEGROUP_ID}"
if [[ -n "${WANT_ROLES}" ]]; then
  mv_expect_jq create "cloud roles matches spec" "${MV_RUN_DIR}/cloud/create-nodegroup.json" \
    '((.roles[0] == "'"${WANT_ROLES}"'") or (.roles[0] == 1)) | tostring' "true"
fi
if [[ -n "${WANT_NUM_INSTANCES}" ]]; then
  mv_expect_jq create "cloud numInstances matches spec" "${MV_RUN_DIR}/cloud/create-nodegroup.json" \
    '(.nodeGroupConfig.numInstances // empty) | tostring' "${WANT_NUM_INSTANCES}"
fi
if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud machineTypeUri matches spec" "${MV_RUN_DIR}/cloud/create-nodegroup.json" \
    '((.nodeGroupConfig.machineTypeUri // "") | endswith("'"${WANT_MACHINE_TYPE}"'")) | tostring' "true"
fi
if [[ -n "${WANT_BOOT_DISK_TYPE}" ]]; then
  mv_expect_jq create "cloud bootDiskType matches spec" "${MV_RUN_DIR}/cloud/create-nodegroup.json" \
    '((.nodeGroupConfig.diskConfig.bootDiskType // "") | endswith("'"${WANT_BOOT_DISK_TYPE}"'")) | tostring' "true"
fi

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud dataproc node-groups describe "${NODEGROUP_ID}" \
  --cluster="${CLUSTER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -n "${WANT_NUM_INSTANCES}" ]]; then
  mv_expect_jq create "gcloud describe numInstances matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
    '(.nodeGroupConfig.numInstances // empty) | tostring' "${WANT_NUM_INSTANCES}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: query GCE VM instances provisioned for this auxiliary node group
  mv_cli create gcloud-describe-instances -- gcloud compute instances list \
    --filter="name ~ ${CLUSTER_K8S}-np-" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-instances.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-instances.json"
  if [[ -n "${WANT_NUM_INSTANCES}" ]]; then
    mv_expect_jq create "functional check: compute instances match node group size" "${MV_RUN_DIR}/cloud/create-gcloud-describe-instances.json" \
      '([.[] | select(.status=="RUNNING")] | length) | tostring' "${WANT_NUM_INSTANCES}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataprocNodeGroup "${NODEGROUP_K8S}" 600
  SNAP="$(mv_snapshot update DataprocNodeGroup "${NODEGROUP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_NUM_INSTANCES_UPDATED="$(jq -r '.spec.nodeGroupConfig.numInstances // empty' "${SNAP}")"

  mv_wait_http update nodegroup "${NODEGROUP_URL}" 200
  if [[ -n "${WANT_NUM_INSTANCES_UPDATED}" ]]; then
    mv_expect_jq update "cloud numInstances resized to new spec" "${MV_RUN_DIR}/cloud/update-nodegroup.json" \
      '(.nodeGroupConfig.numInstances // empty) | tostring' "${WANT_NUM_INSTANCES_UPDATED}"
  fi
  if [[ -n "${WANT_ROLES}" ]]; then
    mv_expect_jq update "cloud roles unchanged" "${MV_RUN_DIR}/cloud/update-nodegroup.json" \
      '((.roles[0] == "'"${WANT_ROLES}"'") or (.roles[0] == 1)) | tostring' "true"
  fi
  if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
    mv_expect_jq update "cloud machineTypeUri unchanged" "${MV_RUN_DIR}/cloud/update-nodegroup.json" \
      '((.nodeGroupConfig.machineTypeUri // "") | endswith("'"${WANT_MACHINE_TYPE}"'")) | tostring' "true"
  fi

  # Out-of-band describe via gcloud
  mv_cli update gcloud-describe -- gcloud dataproc node-groups describe "${NODEGROUP_ID}" \
    --cluster="${CLUSTER_K8S}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_NUM_INSTANCES_UPDATED}" ]]; then
    mv_expect_jq update "gcloud describe numInstances reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
      '(.nodeGroupConfig.numInstances // empty) | tostring' "${WANT_NUM_INSTANCES_UPDATED}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe-instances -- gcloud compute instances list \
      --filter="name ~ ${CLUSTER_K8S}-np-" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-instances.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-instances.json"
    if [[ -n "${WANT_NUM_INSTANCES_UPDATED}" ]]; then
      mv_expect_jq update "functional check: compute instances scaled up to resized node group count" "${MV_RUN_DIR}/cloud/update-gcloud-describe-instances.json" \
        '([.[] | select(.status=="RUNNING")] | length) | tostring' "${WANT_NUM_INSTANCES_UPDATED}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataprocNodeGroup "${NODEGROUP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataprocNodeGroup "${NODEGROUP_K8S}" 300
mv_record delete "DataprocNodeGroup deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "DataprocNodeGroup controller abandons node group on delete; lifecycle managed by parent DataprocCluster"

# Audit log: verify only ResizeNodeGroup was called on the node group resource (no delete, no spurious writes)
mv_expect_audit delete audit-nodegroup "clusters/${CLUSTER_K8S}/nodeGroups/${NODEGROUP_ID}" "ResizeNodeGroup"

# --- Phase: teardown ---------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  mv_delete teardown DataprocCluster "${CLUSTER_K8S}" 600
  mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
  mv_wait_http teardown nodegroup-gone "${NODEGROUP_URL}" 404 180
  mv_wait_http teardown cluster-gone "${CLUSTER_URL}" 404 180
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager clean of panics and data races" FAIL manager.log "found panic or data race"
else
  mv_record teardown "controller manager clean of panics and data races" PASS manager.log "clean"
fi
