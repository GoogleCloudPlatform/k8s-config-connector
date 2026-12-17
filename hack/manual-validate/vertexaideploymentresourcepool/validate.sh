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

# Human-style validation of the VertexAIDeploymentResourcePool controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vertexaideploymentresourcepool/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the vertexaideploymentresourcepool-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/vertexai/v1alpha1/vertexaideploymentresourcepool/vertexaideploymentresourcepool-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VertexAIDeploymentResourcePool
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

POOL_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
POOL_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1beta1"
POOLS_URL="${AI_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/deploymentResourcePools"
POOL_URL="${POOLS_URL}/${POOL_ID}"
QUERY_MODELS_URL="${POOL_URL}:queryDeployedModels"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get vertexaideploymentresourcepool "${POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup VertexAIDeploymentResourcePool "${POOL_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order if any were applied
      mv_kubectl delete -f "${DEPS}" --timeout=300s >/dev/null 2>&1 || true
    fi
  fi

  # Leak check VertexAIDeploymentResourcePool via REST
  local code
  code="$(mv_rest cleanup leakcheck-pool GET "${POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (deploymentResourcePool gone)" PASS cloud/cleanup-leakcheck-pool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (deploymentResourcePool gone)" FAIL cloud/cleanup-leakcheck-pool.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${POOL_URL}"
  else
    mv_record cleanup "no leaked GCP resources (deploymentResourcePool gone)" FAIL cloud/cleanup-leakcheck-pool.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${POOL_URL}"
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
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create VertexAIDeploymentResourcePool "${POOL_K8S}" 300
SNAP="$(mv_snapshot create VertexAIDeploymentResourcePool "${POOL_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

# Verify GET on resource URL directly
mv_wait_http create pool "${POOL_URL}" 200
POOL_RESP="${MV_RUN_DIR}/cloud/create-pool.json"

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI DeploymentResourcePool
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI DeploymentResourcePool; validated via raw REST API"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. ListDeploymentResourcePools contains the created pool
  mv_rest create list-pools GET "${POOLS_URL}" >/dev/null
  if jq -e --arg id "${POOL_ID}" '[.deploymentResourcePools[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-pools.json" >/dev/null; then
    mv_record create "functional check: ListDeploymentResourcePools contains created pool" PASS cloud/create-list-pools.json "found pool ${POOL_ID} in list"
  else
    mv_record create "functional check: ListDeploymentResourcePools contains created pool" FAIL cloud/create-list-pools.json "pool ${POOL_ID} not found in list"
  fi

  # 2. QueryDeployedModels on the newly created pool responds 200
  qcode="$(mv_rest create query-deployed-models GET "${QUERY_MODELS_URL}")"
  mv_expect_http create "functional check: REST GET queryDeployedModels returns 200" 200 "${qcode}" "cloud/create-query-deployed-models.json"
fi

# Compare spec fields against cloud response
WANT_LOGGING="$(jq -r '(.spec.disableContainerLogging // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_LOGGING}" ]]; then
  mv_expect_jq create "cloud disableContainerLogging matches spec" "${POOL_RESP}" '(.disableContainerLogging // false) | tostring' "${WANT_LOGGING}"
fi

WANT_MACHINE_TYPE="$(jq -r '.spec.dedicatedResources.machineSpec.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud machineType matches spec" "${POOL_RESP}" '.dedicatedResources.machineSpec.machineType // empty' "${WANT_MACHINE_TYPE}"
fi

WANT_MIN_REPLICAS="$(jq -r '(.spec.dedicatedResources.minReplicaCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MIN_REPLICAS}" ]]; then
  mv_expect_jq create "cloud minReplicaCount matches spec" "${POOL_RESP}" '(.dedicatedResources.minReplicaCount // empty) | tostring' "${WANT_MIN_REPLICAS}"
fi

WANT_MAX_REPLICAS="$(jq -r '(.spec.dedicatedResources.maxReplicaCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MAX_REPLICAS}" ]]; then
  mv_expect_jq create "cloud maxReplicaCount matches spec" "${POOL_RESP}" '(.dedicatedResources.maxReplicaCount // empty) | tostring' "${WANT_MAX_REPLICAS}"
elif [[ -n "${WANT_MIN_REPLICAS}" ]]; then
  # When maxReplicaCount is unspecified in spec, GCP defaults it to minReplicaCount
  mv_expect_jq create "cloud maxReplicaCount defaults to minReplicaCount" "${POOL_RESP}" '(.dedicatedResources.maxReplicaCount // empty) | tostring' "${WANT_MIN_REPLICAS}"
fi

# Record observedState fields
CREATE_TIME="$(jq -r '.createTime // empty' "${POOL_RESP}")"
mv_record create "cloud createTime" INFO "${POOL_RESP#"${MV_RUN_DIR}"/}" "${CREATE_TIME:-<none>}"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update VertexAIDeploymentResourcePool "${POOL_K8S}" 300
  SNAP="$(mv_snapshot update VertexAIDeploymentResourcePool "${POOL_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update pool "${POOL_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-pool.json"

  # Verify mutable fields updated to new spec values
  WANT_MIN_REPLICAS_UPDATED="$(jq -r '(.spec.dedicatedResources.minReplicaCount // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_MIN_REPLICAS_UPDATED}" ]]; then
    mv_expect_jq update "cloud minReplicaCount updated to new spec" "${UPDATE_RESP}" '(.dedicatedResources.minReplicaCount // empty) | tostring' "${WANT_MIN_REPLICAS_UPDATED}"
  fi

  WANT_MAX_REPLICAS_UPDATED="$(jq -r '(.spec.dedicatedResources.maxReplicaCount // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_MAX_REPLICAS_UPDATED}" ]]; then
    mv_expect_jq update "cloud maxReplicaCount updated to new spec" "${UPDATE_RESP}" '(.dedicatedResources.maxReplicaCount // empty) | tostring' "${WANT_MAX_REPLICAS_UPDATED}"
  fi

  # Verify immutable fields remained intact
  if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
    mv_expect_jq update "cloud machineType unchanged" "${UPDATE_RESP}" '.dedicatedResources.machineSpec.machineType // empty' "${WANT_MACHINE_TYPE}"
  fi
  if [[ -n "${WANT_LOGGING}" ]]; then
    mv_expect_jq update "cloud disableContainerLogging unchanged" "${UPDATE_RESP}" '(.disableContainerLogging // false) | tostring' "${WANT_LOGGING}"
  fi

  # Functional check: queryDeployedModels still works after update
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    qcode="$(mv_rest update query-deployed-models GET "${QUERY_MODELS_URL}")"
    mv_expect_http update "functional check: REST GET queryDeployedModels returns 200 after update" 200 "${qcode}" "cloud/update-query-deployed-models.json"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady VertexAIDeploymentResourcePool "${POOL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VertexAIDeploymentResourcePool "${POOL_K8S}" 300
mv_wait_http delete pool-gone "${POOL_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. ListDeploymentResourcePools no longer contains the deleted pool
  mv_rest delete list-pools-after-delete GET "${POOLS_URL}" >/dev/null
  if jq -e --arg id "${POOL_ID}" '[.deploymentResourcePools[]? | select(.name | endswith("/" + $id))] | length == 0' "${MV_RUN_DIR}/cloud/delete-list-pools-after-delete.json" >/dev/null; then
    mv_record delete "functional check: deleted pool no longer in ListDeploymentResourcePools" PASS cloud/delete-list-pools-after-delete.json ""
  else
    mv_record delete "functional check: deleted pool no longer in ListDeploymentResourcePools" FAIL cloud/delete-list-pools-after-delete.json "pool ${POOL_ID} still present in list"
  fi

  # 2. QueryDeployedModels on deleted pool returns 404
  qcode="$(mv_rest delete query-deployed-models-after-delete GET "${QUERY_MODELS_URL}")"
  mv_expect_http delete "functional check: REST GET queryDeployedModels returns 404 after delete" 404 "${qcode}" "cloud/delete-query-deployed-models-after-delete.json"
fi

# Audit log verification:
# In Vertex AI DeploymentResourcePoolService:
# - CreateDeploymentResourcePool logs with protoPayload.resourceName set to parent location (locations/${LOCATION})
#   and operation.id set to projects/.../locations/${LOCATION}/deploymentResourcePools/${POOL_ID}/operations/...
# - UpdateDeploymentResourcePool and DeleteDeploymentResourcePool log with protoPayload.resourceName set to
#   projects/.../locations/${LOCATION}/deploymentResourcePools/${POOL_ID}.
EXPECTED_AUDIT="UpdateDeploymentResourcePool,DeleteDeploymentResourcePool"
if [[ -z "${UPDATE}" ]]; then
  EXPECTED_AUDIT="DeleteDeploymentResourcePool"
fi
mv_expect_audit delete audit-pool "deploymentResourcePools/${POOL_ID}" "${EXPECTED_AUDIT}" 240

# Verify CreateDeploymentResourcePool was called for this pool via its operation.id in Cloud Audit Logs
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName=\"google.cloud.aiplatform.v1beta1.DeploymentResourcePoolService.CreateDeploymentResourcePool\" AND operation.id:\"deploymentResourcePools/${POOL_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateDeploymentResourcePool" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateDeploymentResourcePool called" "CreateDeploymentResourcePool" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown dependencies "${DEPS}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
