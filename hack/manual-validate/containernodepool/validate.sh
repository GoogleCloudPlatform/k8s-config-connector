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

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/container/v1beta1/containernodepool/containernodepool-maintenancepolicy"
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

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Pre-render manifests to derive resource names and spec values
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture manifests
NODEPOOL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
NODEPOOL_ID="${RESOURCE_ID:-${NODEPOOL_K8S}}"

CLUSTER_K8S=""
if [[ -n "${DEPS}" ]]; then
  CLUSTER_K8S="$(grep -A 10 'kind:[[:space:]]*ContainerCluster' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"
fi
if [[ -z "${CLUSTER_K8S}" ]]; then
  CLUSTER_K8S="$(grep -A 2 'clusterRef:' "${CREATE}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"
fi
CLUSTER_RESOURCE_ID=""
if [[ -n "${DEPS}" ]]; then
  CLUSTER_RESOURCE_ID="$(grep -A 10 'kind:[[:space:]]*ContainerCluster' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" || true)"
fi
CLUSTER_ID="${CLUSTER_RESOURCE_ID:-${CLUSTER_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us-central1-a}"
ZONE="${LOCATION}"

CLUSTER_REST_URL="https://container.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${ZONE}/clusters/${CLUSTER_ID}"
NODEPOOL_REST_URL="${CLUSTER_REST_URL}/nodePools/${NODEPOOL_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get containernodepool "${NODEPOOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerNodePool "${NODEPOOL_K8S}" 600
    if [[ -n "${CLUSTER_K8S}" ]]; then
      mv_kubectl get containercluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerCluster "${CLUSTER_K8S}" 900
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-nodepool GET "${NODEPOOL_REST_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP nodepool" PASS cloud/cleanup-leakcheck-nodepool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP nodepool" FAIL cloud/cleanup-leakcheck-nodepool.json \
      "could not verify (HTTP ${code}); check manually: gcloud container node-pools describe ${NODEPOOL_ID} --cluster=${CLUSTER_ID} --zone=${ZONE} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP nodepool" FAIL cloud/cleanup-leakcheck-nodepool.json \
      "HTTP ${code}; clean up manually: gcloud container node-pools delete ${NODEPOOL_ID} --cluster=${CLUSTER_ID} --zone=${ZONE} --project=${GCP_PROJECT_ID} --quiet"
  fi
  if [[ -n "${CLUSTER_REST_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_REST_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP cluster" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP cluster" FAIL cloud/cleanup-leakcheck-cluster.json \
        "could not verify (HTTP ${code}); check manually: gcloud container clusters describe ${CLUSTER_ID} --zone=${ZONE} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP cluster" FAIL cloud/cleanup-leakcheck-cluster.json \
        "HTTP ${code}; clean up manually: gcloud container clusters delete ${CLUSTER_ID} --zone=${ZONE} --project=${GCP_PROJECT_ID} --quiet"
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

mv_up

# --- Phase: deps --------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ContainerCluster "${CLUSTER_K8S}" 900
  mv_wait_http deps "cluster" "${CLUSTER_REST_URL}" 200 300
  if mv_cli deps gcloud-cluster-describe -- gcloud container clusters describe "${CLUSTER_ID}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-cluster-describe.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-cluster-describe.json"
    mv_expect_jq deps "gcloud describe cluster status is RUNNING" "${MV_RUN_DIR}/cloud/deps-gcloud-cluster-describe.json" '.status' "RUNNING"
  else
    mv_record deps "gcloud container clusters describe succeeds" FAIL cloud/deps-gcloud-cluster-describe.txt "gcloud describe failed"
  fi
fi

# --- Phase: create ------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ContainerNodePool "${NODEPOOL_K8S}" 600
SNAP_CREATE="$(mv_snapshot create ContainerNodePool "${NODEPOOL_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // empty' "${SNAP_CREATE}")"

mv_wait_http create "nodepool" "${NODEPOOL_REST_URL}" 200 300

mv_expect_jq create "cloud nodepool status is RUNNING" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.status' "RUNNING"

WANT_MIN_NODE_COUNT="$(jq -r '.spec.autoscaling.minNodeCount // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_MIN_NODE_COUNT}" ]]; then
  mv_expect_jq create "cloud minNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.autoscaling.minNodeCount | tostring)' "${WANT_MIN_NODE_COUNT}"
fi

WANT_MAX_NODE_COUNT="$(jq -r '.spec.autoscaling.maxNodeCount // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_MAX_NODE_COUNT}" ]]; then
  mv_expect_jq create "cloud maxNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.autoscaling.maxNodeCount | tostring)' "${WANT_MAX_NODE_COUNT}"
fi

AUTOSCALING_ENABLED="$(jq -r 'if .spec.autoscaling then "true" else "false" end' "${SNAP_CREATE}")"
mv_expect_jq create "cloud autoscaling enabled matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.autoscaling.enabled // false | tostring)' "${AUTOSCALING_ENABLED}"

WANT_TAINT_KEY="$(jq -r '.spec.nodeConfig.taint[0].key // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_TAINT_KEY}" ]]; then
  mv_expect_jq create "cloud taint key matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].key' "${WANT_TAINT_KEY}"
fi

WANT_TAINT_VALUE="$(jq -r '.spec.nodeConfig.taint[0].value // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_TAINT_VALUE}" ]]; then
  mv_expect_jq create "cloud taint value matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].value' "${WANT_TAINT_VALUE}"
fi

WANT_TAINT_EFFECT="$(jq -r '.spec.nodeConfig.taint[0].effect // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_TAINT_EFFECT}" ]]; then
  mv_expect_jq create "cloud taint effect matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].effect' "${WANT_TAINT_EFFECT}"
fi

WANT_RESERVATION_TYPE="$(jq -r '.spec.nodeConfig.reservationAffinity.consumeReservationType // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_RESERVATION_TYPE}" ]]; then
  mv_expect_jq create "cloud nodeConfig.reservationAffinity matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.reservationAffinity.consumeReservationType' "${WANT_RESERVATION_TYPE}"
fi

WANT_MAINTENANCE_EXCLUSION_ENABLED="$(jq -r 'if .spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled != null then (.spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled | tostring) else empty end' "${SNAP_CREATE}")"
if [[ -n "${WANT_MAINTENANCE_EXCLUSION_ENABLED}" ]]; then
  mv_expect_jq create "cloud maintenancePolicy.exclusionUntilEndOfSupport.enabled matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.maintenancePolicy.exclusionUntilEndOfSupport.enabled // false | tostring)' "${WANT_MAINTENANCE_EXCLUSION_ENABLED}"
fi
WANT_FLEX_START="$(jq -r 'if .spec.nodeConfig.flexStart != null then (.spec.nodeConfig.flexStart | tostring) else empty end' "${SNAP_CREATE}")"
if [[ -n "${WANT_FLEX_START}" ]]; then
  mv_expect_jq create "cloud nodeConfig.flexStart matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.config.flexStart // false | tostring)' "${WANT_FLEX_START}"
fi
WANT_CPU_MANAGER_POLICY="$(jq -r '.spec.nodeConfig.kubeletConfig.cpuManagerPolicy // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_CPU_MANAGER_POLICY}" ]]; then
  mv_expect_jq create "cloud nodeConfig.kubeletConfig.cpuManagerPolicy matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.kubeletConfig.cpuManagerPolicy' "${WANT_CPU_MANAGER_POLICY}"
fi
WANT_KUBELET_READONLY_PORT="$(jq -r 'if .spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled != null then (.spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled | tostring) else empty end' "${SNAP_CREATE}")"
if [[ -n "${WANT_KUBELET_READONLY_PORT}" ]]; then
  mv_expect_jq create "cloud nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.config.kubeletConfig.insecureKubeletReadonlyPortEnabled // false | tostring)' "${WANT_KUBELET_READONLY_PORT}"
fi

# Verify user-specified resourceLabels and coexistence with server-managed goog-gke labels (#16434)
WANT_RESOURCE_LABELS="$(jq -r '.spec.nodeConfig.resourceLabels // empty' "${SNAP_CREATE}")"
if [[ -n "${WANT_RESOURCE_LABELS}" && "${WANT_RESOURCE_LABELS}" != "null" ]]; then
  for k in $(jq -r '.spec.nodeConfig.resourceLabels | keys[]' "${SNAP_CREATE}"); do
    val="$(jq -r --arg k "$k" '.spec.nodeConfig.resourceLabels[$k]' "${SNAP_CREATE}")"
    mv_expect_jq create "cloud resourceLabel ${k} matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" ".config.resourceLabels[\"${k}\"]" "${val}"
  done
fi

# Verify GKE server-managed provisioning model label is present alongside user labels (#16434)
mv_expect_jq create "cloud goog-gke provisioning model label present" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.resourceLabels["goog-gke-node-pool-provisioning-model"]' "on-demand"

if mv_cli create gcloud-nodepool-describe -- gcloud container node-pools describe "${NODEPOOL_ID}" --cluster="${CLUSTER_ID}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-nodepool-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-nodepool-describe.json"
  mv_expect_jq create "gcloud describe nodepool status is RUNNING" "${MV_RUN_DIR}/cloud/create-gcloud-nodepool-describe.json" '.status' "RUNNING"
else
  mv_record create "gcloud container node-pools describe succeeds" FAIL cloud/create-gcloud-nodepool-describe.txt "gcloud describe failed"
fi

if mv_cli create gcloud-nodepool-list -- gcloud container node-pools list --cluster="${CLUSTER_ID}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-nodepool-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-nodepool-list.json"
  if jq -e --arg np "${NODEPOOL_ID}" '[.[]? | select(.name==$np)] | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-nodepool-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud nodepool list contains created nodepool" PASS cloud/create-gcloud-nodepool-list.json "found ${NODEPOOL_ID} in cluster node pools"
  else
    mv_record create "gcloud nodepool list contains created nodepool" FAIL cloud/create-gcloud-nodepool-list.json "${NODEPOOL_ID} not found in node pool list"
  fi
else
  mv_record create "gcloud container node-pools list succeeds" FAIL cloud/create-gcloud-nodepool-list.txt "gcloud list failed"
fi

# Functional check: verify managed instance group backing the node pool
IGM_URL="$(jq -r '.instanceGroupUrls[0] // empty' "${MV_RUN_DIR}/cloud/create-nodepool.json")"
IGM_NAME="${IGM_URL##*/}"
WANT_INITIAL_NODE_COUNT="$(jq -r '.spec.initialNodeCount // empty' "${SNAP_CREATE}")"
if [[ -n "${IGM_NAME}" ]]; then
  if mv_cli create gcloud-igm-describe -- gcloud compute instance-groups managed describe "${IGM_NAME}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-igm-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-igm-describe.json"
    mv_record create "gcloud compute instance-groups managed describe succeeds" PASS cloud/create-gcloud-igm-describe.json "IGM ${IGM_NAME} exists"
  else
    mv_record create "gcloud compute instance-groups managed describe succeeds" FAIL cloud/create-gcloud-igm-describe.txt "IGM ${IGM_NAME} describe failed"
  fi

  if [[ -n "${WANT_INITIAL_NODE_COUNT}" && "${WANT_INITIAL_NODE_COUNT}" -gt 0 ]]; then
    if mv_cli create list-instances -- gcloud compute instance-groups managed list-instances "${IGM_NAME}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
      mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-list-instances.txt" "${MV_RUN_DIR}/cloud/create-list-instances.json"
      NUM_INSTANCES="$(jq 'length' "${MV_RUN_DIR}/cloud/create-list-instances.json" 2>/dev/null || echo 0)"
      if [[ "${NUM_INSTANCES}" -gt 0 ]]; then
        mv_record create "node pool IGM has running instances" PASS cloud/create-list-instances.json "found ${NUM_INSTANCES} instances"
      else
        mv_record create "node pool IGM has running instances" FAIL cloud/create-list-instances.json "expected instances but found 0"
      fi
    else
      mv_record create "list-instances succeeds" FAIL cloud/create-list-instances.txt "gcloud list-instances failed"
    fi
  else
    mv_record create "node pool IGM target size" INFO cloud/create-gcloud-igm-describe.json \
      "targetSize=$(jq -r '.targetSize // 0' "${MV_RUN_DIR}/cloud/create-gcloud-igm-describe.json" 2>/dev/null)"
  fi
fi

# --- Phase: update ------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ContainerNodePool "${NODEPOOL_K8S}" 600
  SNAP_UPDATE="$(mv_snapshot update ContainerNodePool "${NODEPOOL_K8S}")"
  GEN_UPDATE="$(jq -r '.metadata.generation // empty' "${SNAP_UPDATE}")"
  if [[ -n "${GEN_UPDATE}" && -n "${GEN_CREATE}" && "${GEN_UPDATE}" -gt "${GEN_CREATE}" ]]; then
    mv_record update "k8s generation advanced after update" PASS "${SNAP_UPDATE#"${MV_RUN_DIR}"/}" "generation ${GEN_CREATE} -> ${GEN_UPDATE}"
  else
    mv_record update "k8s generation advanced after update" FAIL "${SNAP_UPDATE#"${MV_RUN_DIR}"/}" "generation did not advance: create=${GEN_CREATE} update=${GEN_UPDATE}"
  fi

  mv_wait_http update "nodepool" "${NODEPOOL_REST_URL}" 200 300

  if [[ -n "${WANT_INITIAL_NODE_COUNT}" ]]; then
    mv_expect_jq update "cloud initialNodeCount intact after update" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.initialNodeCount | tostring)' "${WANT_INITIAL_NODE_COUNT}"
  fi
  if [[ -n "${WANT_FLEX_START}" ]]; then
    mv_expect_jq update "cloud nodeConfig.flexStart intact after update" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.config.flexStart // false | tostring)' "${WANT_FLEX_START}"
  fi
  if [[ -n "${WANT_CPU_MANAGER_POLICY}" ]]; then
    mv_expect_jq update "cloud nodeConfig.kubeletConfig.cpuManagerPolicy intact after update" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.kubeletConfig.cpuManagerPolicy' "${WANT_CPU_MANAGER_POLICY}"
  fi
  if [[ -n "${WANT_RESERVATION_TYPE}" ]]; then
    mv_expect_jq update "cloud nodeConfig.reservationAffinity intact after update" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.reservationAffinity.consumeReservationType' "${WANT_RESERVATION_TYPE}"
  fi

  WANT_UPDATE_MIN_NODE_COUNT="$(jq -r '.spec.autoscaling.minNodeCount // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_MIN_NODE_COUNT}" ]]; then
    mv_expect_jq update "cloud minNodeCount matches updated spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.autoscaling.minNodeCount | tostring)' "${WANT_UPDATE_MIN_NODE_COUNT}"
  fi
  WANT_UPDATED_KUBELET_READONLY_PORT="$(jq -r 'if .spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled != null then (.spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled | tostring) else empty end' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_KUBELET_READONLY_PORT}" ]]; then
    mv_expect_jq update "cloud nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled updated" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.config.kubeletConfig.insecureKubeletReadonlyPortEnabled // false | tostring)' "${WANT_UPDATED_KUBELET_READONLY_PORT}"
  fi

  WANT_UPDATE_MAX_NODE_COUNT="$(jq -r '.spec.autoscaling.maxNodeCount // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_MAX_NODE_COUNT}" ]]; then
    mv_expect_jq update "cloud maxNodeCount matches updated spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.autoscaling.maxNodeCount | tostring)' "${WANT_UPDATE_MAX_NODE_COUNT}"
  fi

  WANT_UPDATE_MAINTENANCE_EXCLUSION_ENABLED="$(jq -r 'if .spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled != null then (.spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled | tostring) else empty end' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_MAINTENANCE_EXCLUSION_ENABLED}" ]]; then
    mv_expect_jq update "cloud maintenancePolicy.exclusionUntilEndOfSupport.enabled updated" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.maintenancePolicy.exclusionUntilEndOfSupport.enabled // false | tostring)' "${WANT_UPDATE_MAINTENANCE_EXCLUSION_ENABLED}"
  fi

  WANT_UPDATE_TAINT_KEY="$(jq -r '.spec.nodeConfig.taint[0].key // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_TAINT_KEY}" ]]; then
    mv_expect_jq update "cloud taint key matches updated spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].key' "${WANT_UPDATE_TAINT_KEY}"
  fi

  WANT_UPDATE_TAINT_VALUE="$(jq -r '.spec.nodeConfig.taint[0].value // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_TAINT_VALUE}" ]]; then
    mv_expect_jq update "cloud taint value matches updated spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].value' "${WANT_UPDATE_TAINT_VALUE}"
  fi

  WANT_UPDATE_TAINT_EFFECT="$(jq -r '.spec.nodeConfig.taint[0].effect // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_TAINT_EFFECT}" ]]; then
    mv_expect_jq update "cloud taint effect matches updated spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].effect' "${WANT_UPDATE_TAINT_EFFECT}"
  fi

  # Verify updated resourceLabels and suppressed server labels
  WANT_UPDATE_RESOURCE_LABELS="$(jq -r '.spec.nodeConfig.resourceLabels // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATE_RESOURCE_LABELS}" && "${WANT_UPDATE_RESOURCE_LABELS}" != "null" ]]; then
    for k in $(jq -r '.spec.nodeConfig.resourceLabels | keys[]' "${SNAP_UPDATE}"); do
      val="$(jq -r --arg k "$k" '.spec.nodeConfig.resourceLabels[$k]' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud resourceLabel ${k} matches updated spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" ".config.resourceLabels[\"${k}\"]" "${val}"
    done
  fi

  mv_expect_jq update "cloud goog-gke provisioning model label still present" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.resourceLabels["goog-gke-node-pool-provisioning-model"]' "on-demand"

  if mv_cli update gcloud-nodepool-describe -- gcloud container node-pools describe "${NODEPOOL_ID}" --cluster="${CLUSTER_ID}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-nodepool-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-nodepool-describe.json"
    mv_expect_jq update "gcloud describe nodepool status is RUNNING" "${MV_RUN_DIR}/cloud/update-gcloud-nodepool-describe.json" '.status' "RUNNING"
  else
    mv_record update "gcloud container node-pools describe succeeds" FAIL cloud/update-gcloud-nodepool-describe.txt "gcloud describe failed"
  fi
fi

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

AUDIT_METHODS=("CreateNodePool")
if [[ -n "${UPDATE}" && -n "${SNAP_CREATE:-}" && -n "${SNAP_UPDATE:-}" ]]; then
  AUTOSCALE_CREATE="$(jq -c -S '.spec.autoscaling // empty' "${SNAP_CREATE}")"
  AUTOSCALE_UPDATE="$(jq -c -S '.spec.autoscaling // empty' "${SNAP_UPDATE}")"
  if [[ "${AUTOSCALE_CREATE}" != "${AUTOSCALE_UPDATE}" ]]; then
    AUDIT_METHODS+=("UpdateCluster")
  fi

  TAINT_CREATE="$(jq -c -S '.spec.nodeConfig.taint // empty' "${SNAP_CREATE}")"
  TAINT_UPDATE="$(jq -c -S '.spec.nodeConfig.taint // empty' "${SNAP_UPDATE}")"
  if [[ "${TAINT_CREATE}" != "${TAINT_UPDATE}" ]]; then
    AUDIT_METHODS+=("UpdateNodePool")
  fi

  LABELS_CREATE="$(jq -c -S '.spec.nodeConfig.resourceLabels // empty' "${SNAP_CREATE}")"
  LABELS_UPDATE="$(jq -c -S '.spec.nodeConfig.resourceLabels // empty' "${SNAP_UPDATE}")"
  if [[ "${LABELS_CREATE}" != "${LABELS_UPDATE}" ]]; then
    AUDIT_METHODS+=("UpdateNodePool")
  fi

  MAINTENANCE_CREATE="$(jq -c -S '.spec.maintenancePolicy // empty' "${SNAP_CREATE}")"
  MAINTENANCE_UPDATE="$(jq -c -S '.spec.maintenancePolicy // empty' "${SNAP_UPDATE}")"
  if [[ "${MAINTENANCE_CREATE}" != "${MAINTENANCE_UPDATE}" ]]; then
    AUDIT_METHODS+=("UpdateNodePool")
  fi
fi
AUDIT_METHODS+=("DeleteNodePool")

EXPECTED_AUDIT_METHODS="$(IFS=,; echo "${AUDIT_METHODS[*]}")"
mv_expect_audit delete "audit-nodepool" "clusters/${CLUSTER_ID}/nodePools/${NODEPOOL_ID}" "${EXPECTED_AUDIT_METHODS}" 300

if mv_cli delete gcloud-nodepool-list -- gcloud container node-pools list --cluster="${CLUSTER_ID}" --zone="${ZONE}" --project="${GCP_PROJECT_ID}" --format=json; then
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-nodepool-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-nodepool-list.json"
  if jq -e --arg np "${NODEPOOL_ID}" '[.[]? | select(.name==$np)] | length > 0' "${MV_RUN_DIR}/cloud/delete-gcloud-nodepool-list.json" >/dev/null 2>&1; then
    mv_record delete "gcloud nodepool list no longer contains nodepool" FAIL cloud/delete-gcloud-nodepool-list.json "found ${NODEPOOL_ID} in cluster node pools after deletion"
  else
    mv_record delete "gcloud nodepool list no longer contains nodepool" PASS cloud/delete-gcloud-nodepool-list.json "nodepool gone from list"
  fi
else
  mv_record delete "gcloud container node-pools list succeeds" FAIL cloud/delete-gcloud-nodepool-list.txt "gcloud list failed"
fi

# --- Phase: teardown ----------------------------------------------------------
if [[ -n "${CLUSTER_K8S}" ]]; then
  mv_delete teardown ContainerCluster "${CLUSTER_K8S}" 900
  mv_wait_http teardown "cluster-gone" "${CLUSTER_REST_URL}" 404 300
fi

if grep -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
