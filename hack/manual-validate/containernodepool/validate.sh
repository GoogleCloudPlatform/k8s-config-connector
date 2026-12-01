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

# Human-style validation of the ContainerNodePool controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/containernodepool/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/container/v1beta1/containernodepool/containernodepool"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init ContainerNodePool
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

mv_enable_apis setup container.googleapis.com compute.googleapis.com logging.googleapis.com

ZONE="us-central1-a"
CLUSTER_K8S="cluster-sample-${MV_UNIQUE_ID}"
NODEPOOL_K8S="nodepool-sample-${MV_UNIQUE_ID}"

CLUSTER_REST_URL="https://container.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${ZONE}/clusters/${CLUSTER_K8S}"
NODEPOOL_REST_URL="${CLUSTER_REST_URL}/nodePools/${NODEPOOL_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get containernodepool "${NODEPOOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerNodePool "${NODEPOOL_K8S}" 600
    mv_kubectl get containercluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerCluster "${CLUSTER_K8S}" 900
  fi
  local code
  code="$(mv_rest cleanup leakcheck-nodepool GET "${NODEPOOL_REST_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP nodepool" PASS cloud/cleanup-leakcheck-nodepool.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP nodepool" FAIL cloud/cleanup-leakcheck-nodepool.json "HTTP ${code}"
  fi
  code="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_REST_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP cluster" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP cluster" FAIL cloud/cleanup-leakcheck-cluster.json "HTTP ${code}"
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

mv_up

# --- Phase: deps --------------------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}"
mv_wait_ready deps ContainerCluster "${CLUSTER_K8S}" 900
mv_wait_http deps "cluster" "${CLUSTER_REST_URL}" 200 300
mv_cli deps gcloud-cluster-describe -- gcloud container clusters describe "${CLUSTER_K8S}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}"

# --- Phase: create ------------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create ContainerNodePool "${NODEPOOL_K8S}" 600
mv_snapshot create ContainerNodePool "${NODEPOOL_K8S}" >/dev/null

mv_wait_http create "nodepool" "${NODEPOOL_REST_URL}" 200 300

mv_expect_jq create "cloud nodepool status is RUNNING" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.status' "RUNNING"
mv_expect_jq create "cloud minNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.autoscaling.minNodeCount' "1"
mv_expect_jq create "cloud maxNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.autoscaling.maxNodeCount' "3"
mv_expect_jq create "cloud autoscaling enabled matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.autoscaling.enabled' "true"
mv_expect_jq create "cloud taint key matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].key' "originalKey"
mv_expect_jq create "cloud taint value matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].value' "originalValue"

# Verify GKE server-managed provisioning model label is present (fix #16434)
mv_expect_jq create "cloud goog-gke provisioning model label present" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.resourceLabels["goog-gke-node-pool-provisioning-model"]' "on-demand"

mv_cli create gcloud-nodepool-describe -- gcloud container node-pools describe "${NODEPOOL_K8S}" --cluster="${CLUSTER_K8S}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}"
mv_cli create gcloud-nodepool-list -- gcloud container node-pools list --cluster="${CLUSTER_K8S}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}"

# Functional check: verify managed instance group for the node pool has running instances
IGM_URL="$(jq -r '.instanceGroupUrls[0] // empty' "${MV_RUN_DIR}/cloud/create-nodepool.json")"
IGM_NAME="${IGM_URL##*/}"
if [[ -n "${IGM_NAME}" ]]; then
  mv_cli create list-instances -- gcloud compute instance-groups list-instances "${IGM_NAME}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}"
fi

# --- Phase: update ------------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
mv_wait_ready update ContainerNodePool "${NODEPOOL_K8S}" 600
mv_snapshot update ContainerNodePool "${NODEPOOL_K8S}" >/dev/null

mv_wait_http update "nodepool" "${NODEPOOL_REST_URL}" 200 300

mv_expect_jq update "cloud maxNodeCount updated to 5" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.autoscaling.maxNodeCount' "5"
mv_expect_jq update "cloud taint key updated to newKey" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].key' "newKey"
mv_expect_jq update "cloud taint value updated to newValue" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].value' "newValue"

# Verify unchanged fields and suppressed server labels
mv_expect_jq update "cloud minNodeCount still 1" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.autoscaling.minNodeCount' "1"
mv_expect_jq update "cloud goog-gke provisioning model label still present" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.resourceLabels["goog-gke-node-pool-provisioning-model"]' "on-demand"

mv_cli update gcloud-nodepool-describe -- gcloud container node-pools describe "${NODEPOOL_K8S}" --cluster="${CLUSTER_K8S}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}"

# --- Phase: steady ------------------------------------------------------------
sleep 20
mv_snapshot steady ContainerNodePool "${NODEPOOL_K8S}" >/dev/null
GEN="$(jq -r '.metadata.generation' "${MV_RUN_DIR}/k8s/steady-containernodepool-${NODEPOOL_K8S}.json")"
OBSGEN="$(jq -r '.status.observedGeneration' "${MV_RUN_DIR}/k8s/steady-containernodepool-${NODEPOOL_K8S}.json")"
READY="$(jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status' "${MV_RUN_DIR}/k8s/steady-containernodepool-${NODEPOOL_K8S}.json")"
if [[ "${GEN}" == "${OBSGEN}" && "${READY}" == "True" ]]; then
  mv_record steady "still Ready, observedGeneration == generation" PASS "k8s/steady-containernodepool-${NODEPOOL_K8S}.json" "gen=${GEN} ready=${READY}"
else
  mv_record steady "still Ready, observedGeneration == generation" FAIL "k8s/steady-containernodepool-${NODEPOOL_K8S}.json" "gen=${GEN} obsgen=${OBSGEN} ready=${READY}"
fi

# --- Phase: delete ------------------------------------------------------------
mv_delete delete ContainerNodePool "${NODEPOOL_K8S}" 600
mv_wait_http delete "nodepool-gone" "${NODEPOOL_REST_URL}" 404 300
mv_expect_audit delete "audit-nodepool" "clusters/${CLUSTER_K8S}/nodePools/${NODEPOOL_K8S}" "CreateNodePool,UpdateCluster,UpdateNodePool,DeleteNodePool" 300
mv_cli delete gcloud-nodepool-list -- gcloud container node-pools list --cluster="${CLUSTER_K8S}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}"

# --- Phase: teardown ----------------------------------------------------------
mv_delete teardown ContainerCluster "${CLUSTER_K8S}" 900
mv_wait_http teardown "cluster-gone" "${CLUSTER_REST_URL}" 404 300

if grep -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
