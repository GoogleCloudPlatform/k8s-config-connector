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
#                    (default: hack/manual-validate/containernodepool/fixtures/resourcelabels)
#   FUNCTIONAL=1     run functional check (verify node pool status via gcloud)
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
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ContainerNodePool
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests so resource IDs / names can be extracted without asking KCC
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

POOL_K8S="$(grep -E '^[[:space:]]*name:' "${CREATE}" | head -n1 | awk '{print $2}')"
CLUSTER_K8S="$(grep -A 5 'clusterRef:' "${CREATE}" | grep 'name:' | head -n1 | awk '{print $2}')"
if [[ -z "${CLUSTER_K8S}" && -n "${DEPS}" ]]; then
  CLUSTER_K8S="$(grep -E '^[[:space:]]*name:' "${DEPS}" | head -n1 | awk '{print $2}')"
fi
LOCATION="$(grep -E '^[[:space:]]*location:' "${CREATE}" | head -n1 | awk '{print $2}')"
LOCATION="${LOCATION:-us-central1-a}"

CLUSTER_URL="https://container.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/clusters/${CLUSTER_K8S}"
POOL_URL="${CLUSTER_URL}/nodePools/${POOL_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get containernodepool "${POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerNodePool "${POOL_K8S}" 900
    if [[ -n "${CLUSTER_K8S}" ]]; then
      mv_kubectl get containercluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerCluster "${CLUSTER_K8S}" 900
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-nodepool GET "${POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (nodepool gone)" PASS cloud/cleanup-leakcheck-nodepool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (nodepool gone)" FAIL cloud/cleanup-leakcheck-nodepool.json \
      "could not verify (HTTP ${code}); check manually: gcloud container node-pools describe ${POOL_K8S} --cluster=${CLUSTER_K8S} --zone=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (nodepool gone)" FAIL cloud/cleanup-leakcheck-nodepool.json \
      "HTTP ${code}; clean up manually: gcloud container node-pools delete ${POOL_K8S} --cluster=${CLUSTER_K8S} --zone=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup container.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ContainerCluster "${CLUSTER_K8S}" 900
  mv_wait_http deps cluster "${CLUSTER_URL}" 200
  mv_cli deps gcloud-describe-cluster -- gcloud container clusters describe "${CLUSTER_K8S}" --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ContainerNodePool "${POOL_K8S}" 900
SNAP="$(mv_snapshot create ContainerNodePool "${POOL_K8S}")"
mv_record create "status.conditions" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // "<none>"' "${SNAP}")"

WANT_MIN_COUNT="$(jq -r '.spec.autoscaling.minNodeCount // empty' "${SNAP}")"
WANT_MAX_COUNT="$(jq -r '.spec.autoscaling.maxNodeCount // empty' "${SNAP}")"
WANT_INITIAL_COUNT="$(jq -r '.spec.initialNodeCount // empty' "${SNAP}")"
WANT_MACHINE_TYPE="$(jq -r '.spec.nodeConfig.machineType // empty' "${SNAP}")"
WANT_DISK_SIZE="$(jq -r '.spec.nodeConfig.diskSizeGb // empty' "${SNAP}")"
WANT_RESOURCE_LABELS="$(jq -r '.spec.nodeConfig.resourceLabels // empty' "${SNAP}")"
WANT_RESERVATION_TYPE="$(jq -r '.spec.nodeConfig.reservationAffinity.consumeReservationType // empty' "${SNAP}")"
WANT_MAINTENANCE_EXCLUSION_ENABLED="$(jq -r 'if .spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled != null then (.spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled | tostring) else empty end' "${SNAP}")"
WANT_FLEX_START="$(jq -r 'if .spec.nodeConfig.flexStart != null then (.spec.nodeConfig.flexStart | tostring) else empty end' "${SNAP}")"
WANT_CPU_MANAGER_POLICY="$(jq -r '.spec.nodeConfig.kubeletConfig.cpuManagerPolicy // empty' "${SNAP}")"
WANT_KUBELET_READONLY_PORT="$(jq -r 'if .spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled != null then (.spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled | tostring) else empty end' "${SNAP}")"

mv_wait_http create nodepool "${POOL_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches metadata.name" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.name' "${POOL_K8S}"

if [[ -n "${WANT_MIN_COUNT}" ]]; then
  mv_expect_jq create "cloud autoscaling.minNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.autoscaling.minNodeCount | tostring)' "${WANT_MIN_COUNT}"
fi
if [[ -n "${WANT_MAX_COUNT}" ]]; then
  mv_expect_jq create "cloud autoscaling.maxNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.autoscaling.maxNodeCount | tostring)' "${WANT_MAX_COUNT}"
fi
if [[ -n "${WANT_INITIAL_COUNT}" ]]; then
  mv_expect_jq create "cloud initialNodeCount matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.initialNodeCount | tostring)' "${WANT_INITIAL_COUNT}"
fi
if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud nodeConfig.machineType matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.machineType' "${WANT_MACHINE_TYPE}"
fi
if [[ -n "${WANT_DISK_SIZE}" ]]; then
  mv_expect_jq create "cloud nodeConfig.diskSizeGb matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.config.diskSizeGb | tostring)' "${WANT_DISK_SIZE}"
fi
if [[ -n "${WANT_RESERVATION_TYPE}" ]]; then
  mv_expect_jq create "cloud nodeConfig.reservationAffinity matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.reservationAffinity.consumeReservationType' "${WANT_RESERVATION_TYPE}"
fi
if [[ -n "${WANT_MAINTENANCE_EXCLUSION_ENABLED}" ]]; then
  mv_expect_jq create "cloud maintenancePolicy.exclusionUntilEndOfSupport.enabled matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.maintenancePolicy.exclusionUntilEndOfSupport.enabled // false | tostring)' "${WANT_MAINTENANCE_EXCLUSION_ENABLED}"
fi
if [[ -n "${WANT_FLEX_START}" ]]; then
  mv_expect_jq create "cloud nodeConfig.flexStart matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.config.flexStart // false | tostring)' "${WANT_FLEX_START}"
fi
if [[ -n "${WANT_CPU_MANAGER_POLICY}" ]]; then
  mv_expect_jq create "cloud nodeConfig.kubeletConfig.cpuManagerPolicy matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.kubeletConfig.cpuManagerPolicy' "${WANT_CPU_MANAGER_POLICY}"
fi
if [[ -n "${WANT_KUBELET_READONLY_PORT}" ]]; then
  mv_expect_jq create "cloud nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '(.config.kubeletConfig.insecureKubeletReadonlyPortEnabled // false | tostring)' "${WANT_KUBELET_READONLY_PORT}"
fi

# Compare user resourceLabels while accounting for GKE server-managed goog-gke labels
if [[ -n "${WANT_RESOURCE_LABELS}" ]]; then
  while IFS= read -r k; do
    v="$(jq -r --arg key "$k" '.spec.nodeConfig.resourceLabels[$key]' "${SNAP}")"
    mv_expect_jq create "cloud resourceLabel [${k}] matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" ".config.resourceLabels[\"${k}\"]" "${v}"
  done < <(jq -r '.spec.nodeConfig.resourceLabels // {} | keys[]' "${SNAP}")
fi

# Verify taint if specified in create spec
if jq -e '.spec.nodeConfig.taint // empty' "${SNAP}" >/dev/null 2>&1; then
  FIRST_TAINT_KEY="$(jq -r '.spec.nodeConfig.taint[0].key' "${SNAP}")"
  FIRST_TAINT_VAL="$(jq -r '.spec.nodeConfig.taint[0].value' "${SNAP}")"
  FIRST_TAINT_EFF="$(jq -r '.spec.nodeConfig.taint[0].effect' "${SNAP}")"
  mv_expect_jq create "cloud taint key matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].key' "${FIRST_TAINT_KEY}"
  mv_expect_jq create "cloud taint value matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].value' "${FIRST_TAINT_VAL}"
  mv_expect_jq create "cloud taint effect matches spec" "${MV_RUN_DIR}/cloud/create-nodepool.json" '.config.taints[0].effect' "${FIRST_TAINT_EFF}"
fi

mv_cli create gcloud-describe-nodepool -- gcloud container node-pools describe "${POOL_K8S}" --cluster="${CLUSTER_K8S}" --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  NP_STATUS="$(gcloud container node-pools describe "${POOL_K8S}" --cluster="${CLUSTER_K8S}" --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format="value(status)" 2>/dev/null || true)"
  mv_expect_eq create "gcloud describes node pool as RUNNING" "RUNNING" "${NP_STATUS}" cloud/create-gcloud-describe-nodepool.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  INITIAL_GEN="$(jq -r '.metadata.generation' "${SNAP}")"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ContainerNodePool "${POOL_K8S}" 900
  SNAP="$(mv_snapshot update ContainerNodePool "${POOL_K8S}")"
  
  UPD_GEN="$(jq -r '.metadata.generation' "${SNAP}")"
  UPD_OBS_GEN="$(jq -r '.status.observedGeneration' "${SNAP}")"
  if [[ "${UPD_GEN}" -gt "${INITIAL_GEN}" && "${UPD_GEN}" == "${UPD_OBS_GEN}" ]]; then
    mv_record update "k8s generation advanced and reconciled" PASS "${SNAP#"${MV_RUN_DIR}"/}" "gen=${UPD_GEN}"
  else
    mv_record update "k8s generation advanced and reconciled" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "gen=${UPD_GEN}, initial=${INITIAL_GEN}, obsGen=${UPD_OBS_GEN}"
  fi

  WANT_UPDATED_MIN="$(jq -r '.spec.autoscaling.minNodeCount // empty' "${SNAP}")"
  WANT_UPDATED_MAX="$(jq -r '.spec.autoscaling.maxNodeCount // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -r '.spec.nodeConfig.resourceLabels // empty' "${SNAP}")"
  WANT_UPDATED_MAINTENANCE_EXCLUSION_ENABLED="$(jq -r 'if .spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled != null then (.spec.maintenancePolicy.exclusionUntilEndOfSupport.enabled | tostring) else empty end' "${SNAP}")"
  WANT_UPDATED_FLEX_START="$(jq -r 'if .spec.nodeConfig.flexStart != null then (.spec.nodeConfig.flexStart | tostring) else empty end' "${SNAP}")"
  WANT_UPDATED_KUBELET_READONLY_PORT="$(jq -r 'if .spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled != null then (.spec.nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled | tostring) else empty end' "${SNAP}")"

  mv_wait_http update nodepool "${POOL_URL}" 200

  if [[ -n "${WANT_INITIAL_COUNT}" ]]; then
    mv_expect_jq update "cloud initialNodeCount intact after update" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.initialNodeCount | tostring)' "${WANT_INITIAL_COUNT}"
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
  if [[ -n "${WANT_UPDATED_MIN}" ]]; then
    mv_expect_jq update "cloud autoscaling.minNodeCount updated" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.autoscaling.minNodeCount | tostring)' "${WANT_UPDATED_MIN}"
  fi
  if [[ -n "${WANT_UPDATED_MAX}" ]]; then
    mv_expect_jq update "cloud autoscaling.maxNodeCount updated" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.autoscaling.maxNodeCount | tostring)' "${WANT_UPDATED_MAX}"
  fi
  if [[ -n "${WANT_UPDATED_LABELS}" ]]; then
    while IFS= read -r k; do
      v="$(jq -r --arg key "$k" '.spec.nodeConfig.resourceLabels[$key]' "${SNAP}")"
      mv_expect_jq update "cloud resourceLabel [${k}] updated to match spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" ".config.resourceLabels[\"${k}\"]" "${v}"
    done < <(jq -r '.spec.nodeConfig.resourceLabels // {} | keys[]' "${SNAP}")
  fi
  if [[ -n "${WANT_UPDATED_MAINTENANCE_EXCLUSION_ENABLED}" ]]; then
    mv_expect_jq update "cloud maintenancePolicy.exclusionUntilEndOfSupport.enabled updated" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.maintenancePolicy.exclusionUntilEndOfSupport.enabled // false | tostring)' "${WANT_UPDATED_MAINTENANCE_EXCLUSION_ENABLED}"
  fi
  if [[ -n "${WANT_UPDATED_KUBELET_READONLY_PORT}" ]]; then
    mv_expect_jq update "cloud nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled updated" "${MV_RUN_DIR}/cloud/update-nodepool.json" '(.config.kubeletConfig.insecureKubeletReadonlyPortEnabled // false | tostring)' "${WANT_UPDATED_KUBELET_READONLY_PORT}"
  fi

  # Verify updated taint if present
  if jq -e '.spec.nodeConfig.taint // empty' "${SNAP}" >/dev/null 2>&1; then
    UPDATED_TAINT_KEY="$(jq -r '.spec.nodeConfig.taint[0].key' "${SNAP}")"
    UPDATED_TAINT_VAL="$(jq -r '.spec.nodeConfig.taint[0].value' "${SNAP}")"
    UPDATED_TAINT_EFF="$(jq -r '.spec.nodeConfig.taint[0].effect' "${SNAP}")"
    mv_expect_jq update "cloud updated taint key matches spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].key' "${UPDATED_TAINT_KEY}"
    mv_expect_jq update "cloud updated taint value matches spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].value' "${UPDATED_TAINT_VAL}"
    mv_expect_jq update "cloud updated taint effect matches spec" "${MV_RUN_DIR}/cloud/update-nodepool.json" '.config.taints[0].effect' "${UPDATED_TAINT_EFF}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    NP_STATUS="$(gcloud container node-pools describe "${POOL_K8S}" --cluster="${CLUSTER_K8S}" --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format="value(status)" 2>/dev/null || true)"
    mv_expect_eq update "gcloud describes updated node pool as RUNNING" "RUNNING" "${NP_STATUS}" cloud/update-nodepool.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ContainerNodePool "${POOL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ContainerNodePool "${POOL_K8S}" 900
mv_wait_http delete nodepool-gone "${POOL_URL}" 404

# Verify audit log activity:
# When autoscaling, taints, and labels are updated, GKE logs:
# - CreateNodePool on creation
# - UpdateCluster (for autoscaling) and UpdateNodePool (for taints and labels) during update
# - DeleteNodePool on deletion
# When maintenancePolicy is updated, GKE logs CreateNodePool, UpdateNodePool, DeleteNodePool.
if [[ -n "${UPDATE}" ]]; then
  if [[ -n "${WANT_UPDATED_MAX}" ]]; then
    mv_expect_audit delete audit-nodepool "nodePools/${POOL_K8S}" \
      "CreateNodePool,UpdateCluster,UpdateNodePool,UpdateNodePool,DeleteNodePool"
  elif [[ -n "${WANT_UPDATED_MAINTENANCE_EXCLUSION_ENABLED}" ]]; then
    mv_expect_audit delete audit-nodepool "nodePools/${POOL_K8S}" \
      "CreateNodePool,UpdateNodePool,DeleteNodePool"
  else
    mv_expect_audit delete audit-nodepool "nodePools/${POOL_K8S}" \
      "CreateNodePool,UpdateNodePool,DeleteNodePool"
  fi
else
  mv_expect_audit delete audit-nodepool "nodePools/${POOL_K8S}" \
    "CreateNodePool,DeleteNodePool"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if gcloud container node-pools describe "${POOL_K8S}" --cluster="${CLUSTER_K8S}" --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" >/dev/null 2>&1; then
    mv_record delete "gcloud describes node pool as gone (not found)" FAIL cloud/delete-nodepool-gone.json "node pool still found via gcloud"
  else
    mv_record delete "gcloud describes node pool as gone (not found)" PASS cloud/delete-nodepool-gone.json "node pool not found via gcloud"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CLUSTER_K8S}" ]]; then
  mv_delete teardown ContainerCluster "${CLUSTER_K8S}" 900
  mv_wait_http teardown cluster-gone "${CLUSTER_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
