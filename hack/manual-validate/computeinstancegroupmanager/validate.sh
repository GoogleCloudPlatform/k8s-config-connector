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

set -o errexit
set -o nounset
set -o pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computeinstancegroupmanager/zonalcomputeinstancegroupmanager-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init ComputeInstanceGroupManager
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

IGM_ID="computeinstancegroupmanager-${MV_UNIQUE_ID}"
HEALTHCHECK_ID="computehealthcheck-${MV_UNIQUE_ID}"
NETWORK_ID="computenetwork-${MV_UNIQUE_ID}"
TEMPLATE_ID="computeinstancetemplate-${MV_UNIQUE_ID}"
TARGETPOOL_ID="computetargetpool-${MV_UNIQUE_ID}"

DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
sed -i 's|debian-cloud/debian-11|debian-cloud/debian-12|g' "${DEPS}"
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Determine whether the IGM is zonal or regional from create.yaml location
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'us-central1-a') for d in docs if d and d.get('kind')=='ComputeInstanceGroupManager'))")"

if [[ "${LOCATION}" =~ -[a-z]$ ]]; then
  IS_ZONAL="true"
  IGM_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/zones/${LOCATION}/instanceGroupManagers/${IGM_ID}"
  GCLOUD_LOC_FLAG="--zone=${LOCATION}"
else
  IS_ZONAL="false"
  IGM_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/instanceGroupManagers/${IGM_ID}"
  GCLOUD_LOC_FLAG="--region=${LOCATION}"
fi

HEALTHCHECK_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/healthChecks/${HEALTHCHECK_ID}"
NETWORK_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NETWORK_ID}"
TEMPLATE_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/instanceTemplates/${TEMPLATE_ID}"
TARGETPOOL_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/us-central1/targetPools/${TARGETPOOL_ID}"

HAS_TARGETPOOL="false"
if grep -q "ComputeTargetPool" "${DEPS}" "${CREATE}"; then
  HAS_TARGETPOOL="true"
fi

NETWORK_ABANDONED="false"
if grep -q 'cnrm.cloud.google.com/deletion-policy:[[:space:]]*"abandon"' "${DEPS}"; then
  NETWORK_ABANDONED="true"
fi

cleanup() {
  local exit_code=$?
  trap - EXIT
  set +e

  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -f "${KUBECONFIG:-}" ]]; then
    mv_kubectl delete -f "${CREATE}" --wait=false >/dev/null 2>&1 || true
    mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
  fi

  # Leak-check IGM
  local code
  code="$(mv_rest cleanup leakcheck-igm GET "${IGM_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (IGM gone)" PASS "cloud/cleanup-leakcheck-igm.json" "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (IGM gone)" FAIL "cloud/cleanup-leakcheck-igm.json" \
      "HTTP ${code}; clean up with: gcloud compute instance-groups managed delete ${IGM_ID} ${GCLOUD_LOC_FLAG} --project=${GCP_PROJECT_ID} --quiet"
  fi

  # Leak-check dependencies
  code="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance template gone)" PASS "cloud/cleanup-leakcheck-template.json" "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (instance template gone)" FAIL "cloud/cleanup-leakcheck-template.json" \
      "HTTP ${code}; clean up with: gcloud compute instance-templates delete ${TEMPLATE_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-healthcheck GET "${HEALTHCHECK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (healthcheck gone)" PASS "cloud/cleanup-leakcheck-healthcheck.json" "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (healthcheck gone)" FAIL "cloud/cleanup-leakcheck-healthcheck.json" \
      "HTTP ${code}; clean up with: gcloud compute health-checks delete ${HEALTHCHECK_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ "${HAS_TARGETPOOL}" == "true" ]]; then
    code="$(mv_rest cleanup leakcheck-targetpool GET "${TARGETPOOL_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (target pool gone)" PASS "cloud/cleanup-leakcheck-targetpool.json" "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (target pool gone)" FAIL "cloud/cleanup-leakcheck-targetpool.json" \
        "HTTP ${code}; clean up with: gcloud compute target-pools delete ${TARGETPOOL_ID} --region=us-central1 --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  # If network was created with deletion-policy abandon, delete it directly via gcloud during cleanup
  if [[ "${NETWORK_ABANDONED}" == "true" ]]; then
    gcloud compute networks delete "${NETWORK_ID}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true
  fi

  code="$(mv_rest cleanup leakcheck-network GET "${NETWORK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (network gone)" PASS "cloud/cleanup-leakcheck-network.json" "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (network gone)" FAIL "cloud/cleanup-leakcheck-network.json" \
      "HTTP ${code}; clean up with: gcloud compute networks delete ${NETWORK_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || exit_code=1
  exit "${exit_code}"
}
trap cleanup EXIT

# -----------------------------------------------------------------------------
# Setup
# -----------------------------------------------------------------------------
mv_enable_apis setup compute.googleapis.com logging.googleapis.com
mv_up

# -----------------------------------------------------------------------------
# Dependencies
# -----------------------------------------------------------------------------
mv_apply deps "${DEPS}"
mv_wait_ready deps ComputeHealthCheck "${HEALTHCHECK_ID}" 300
mv_wait_ready deps ComputeNetwork "${NETWORK_ID}" 300
mv_wait_ready deps ComputeInstanceTemplate "${TEMPLATE_ID}" 300

mv_wait_http deps healthcheck "${HEALTHCHECK_URL}" 200 60
mv_wait_http deps network "${NETWORK_URL}" 200 60
mv_wait_http deps template "${TEMPLATE_URL}" 200 60

if [[ "${HAS_TARGETPOOL}" == "true" ]]; then
  mv_wait_ready deps ComputeTargetPool "${TARGETPOOL_ID}" 300
  mv_wait_http deps targetpool "${TARGETPOOL_URL}" 200 60
fi

# -----------------------------------------------------------------------------
# Create
# -----------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeInstanceGroupManager "${IGM_ID}" 600

# Snapshot KCC object
mv_snapshot create ComputeInstanceGroupManager "${IGM_ID}"
SNAP="${MV_RUN_DIR}/k8s/create-computeinstancegroupmanager-${IGM_ID}.json"

mv_wait_http create igm "${IGM_URL}" 200 60
IGM_JSON="${MV_RUN_DIR}/cloud/create-igm.json"

# Compare spec fields to cloud response
EXPECTED_BASE_NAME="$(jq -r '.spec.baseInstanceName // empty' "${SNAP}")"
if [[ -n "${EXPECTED_BASE_NAME}" ]]; then
  mv_expect_jq create "cloud baseInstanceName matches spec" \
    "${IGM_JSON}" '.baseInstanceName' "${EXPECTED_BASE_NAME}"
fi

EXPECTED_TARGET_SIZE="$(jq -r '.spec.targetSize // empty' "${SNAP}")"
if [[ -n "${EXPECTED_TARGET_SIZE}" ]]; then
  mv_expect_jq create "cloud targetSize matches spec" \
    "${IGM_JSON}" '.targetSize' "${EXPECTED_TARGET_SIZE}"
fi

if [[ "${IS_ZONAL}" == "true" ]]; then
  mv_expect_jq create "cloud zone matches spec location" \
    "${IGM_JSON}" '.zone | endswith("/'"${LOCATION}"'") | tostring' "true"
else
  mv_expect_jq create "cloud region matches spec location" \
    "${IGM_JSON}" '.region | endswith("/'"${LOCATION}"'") | tostring' "true"
fi

EXPECTED_ACTION="$(jq -r '.spec.updatePolicy.minimalAction // empty' "${SNAP}")"
if [[ -n "${EXPECTED_ACTION}" ]]; then
  mv_expect_jq create "cloud updatePolicy.minimalAction matches spec" \
    "${IGM_JSON}" '.updatePolicy.minimalAction' "${EXPECTED_ACTION}"
fi

EXPECTED_MAX_SURGE="$(jq -r '.spec.updatePolicy.maxSurge.fixed // empty' "${SNAP}")"
if [[ -n "${EXPECTED_MAX_SURGE}" ]]; then
  mv_expect_jq create "cloud updatePolicy.maxSurge matches spec" \
    "${IGM_JSON}" '.updatePolicy.maxSurge.fixed' "${EXPECTED_MAX_SURGE}"
fi

EXPECTED_MAX_UNAVAIL="$(jq -r '.spec.updatePolicy.maxUnavailable.fixed // empty' "${SNAP}")"
if [[ -n "${EXPECTED_MAX_UNAVAIL}" ]]; then
  mv_expect_jq create "cloud updatePolicy.maxUnavailable matches spec" \
    "${IGM_JSON}" '.updatePolicy.maxUnavailable.fixed' "${EXPECTED_MAX_UNAVAIL}"
fi

EXPECTED_REDISTRIBUTION="$(jq -r '.spec.updatePolicy.instanceRedistributionType // empty' "${SNAP}")"
if [[ -n "${EXPECTED_REDISTRIBUTION}" ]]; then
  mv_expect_jq create "cloud updatePolicy.instanceRedistributionType matches spec" \
    "${IGM_JSON}" '.updatePolicy.instanceRedistributionType' "${EXPECTED_REDISTRIBUTION}"
fi

EXPECTED_INITIAL_DELAY="$(jq -r '.spec.autoHealingPolicies[0].initialDelaySec // empty' "${SNAP}")"
if [[ -n "${EXPECTED_INITIAL_DELAY}" ]]; then
  mv_expect_jq create "cloud autoHealingPolicies[0].initialDelaySec matches spec" \
    "${IGM_JSON}" '.autoHealingPolicies[0].initialDelaySec' "${EXPECTED_INITIAL_DELAY}"
fi

EXPECTED_HEALTHCHECK="$(jq -r '.spec.autoHealingPolicies[0].healthCheckRef.name // empty' "${SNAP}")"
if [[ -n "${EXPECTED_HEALTHCHECK}" ]]; then
  mv_expect_jq create "cloud autoHealingPolicies[0].healthCheck contains healthCheck name" \
    "${IGM_JSON}" '.autoHealingPolicies[0].healthCheck | endswith("/'"${EXPECTED_HEALTHCHECK}"'") | tostring' "true"
fi

EXPECTED_TEMPLATE="$(jq -r '.spec.instanceTemplateRef.name // empty' "${SNAP}")"
if [[ -n "${EXPECTED_TEMPLATE}" ]]; then
  mv_expect_jq create "cloud instanceTemplate contains template name" \
    "${IGM_JSON}" '.instanceTemplate | endswith("/'"${EXPECTED_TEMPLATE}"'") | tostring' "true"
fi

# Stateful policy check if configured
DISK_A_AUTO_DELETE="$(jq -r '.spec.statefulPolicy.preservedState.disks["disk-a"].autoDelete // empty' "${SNAP}")"
if [[ -n "${DISK_A_AUTO_DELETE}" ]]; then
  mv_expect_jq create "cloud statefulPolicy disk-a autoDelete matches spec" \
    "${IGM_JSON}" '.statefulPolicy.preservedState.disks["disk-a"].autoDelete' "${DISK_A_AUTO_DELETE}"
fi

DISK_B_AUTO_DELETE="$(jq -r '.spec.statefulPolicy.preservedState.disks["disk-b"].autoDelete // empty' "${SNAP}")"
if [[ -n "${DISK_B_AUTO_DELETE}" ]]; then
  mv_expect_jq create "cloud statefulPolicy disk-b autoDelete matches spec" \
    "${IGM_JSON}" '.statefulPolicy.preservedState.disks["disk-b"].autoDelete' "${DISK_B_AUTO_DELETE}"
fi

# targetPools check if configured
EXPECTED_TARGET_POOL="$(jq -r '.spec.targetPools[0].name // empty' "${SNAP}")"
if [[ -n "${EXPECTED_TARGET_POOL}" ]]; then
  mv_expect_jq create "cloud targetPools contains targetPool name" \
    "${IGM_JSON}" '[(.targetPools[]? | endswith("/'"${EXPECTED_TARGET_POOL}"'"))] | any | tostring' "true"
fi

# Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud compute instance-groups managed describe "${IGM_ID}" ${GCLOUD_LOC_FLAG} --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe baseInstanceName matches expected" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.baseInstanceName' "${EXPECTED_BASE_NAME}"

# Functional check: list instances in the managed instance group
mv_cli create gcloud-list-instances -- gcloud compute instance-groups managed list-instances "${IGM_ID}" ${GCLOUD_LOC_FLAG} --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-instances.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-instances.json"
mv_expect_jq create "managed instance group instances count matches targetSize" \
  "${MV_RUN_DIR}/cloud/create-gcloud-list-instances.json" 'length' "${EXPECTED_TARGET_SIZE}"

# -----------------------------------------------------------------------------
# Update
# -----------------------------------------------------------------------------
mv_apply update "${UPDATE}"
mv_wait_ready update ComputeInstanceGroupManager "${IGM_ID}" 600

# Advance generation check
mv_snapshot update ComputeInstanceGroupManager "${IGM_ID}"
UPDATE_SNAP="${MV_RUN_DIR}/k8s/update-computeinstancegroupmanager-${IGM_ID}.json"

mv_wait_http update igm "${IGM_URL}" 200 60
UPDATE_IGM_JSON="${MV_RUN_DIR}/cloud/update-igm.json"

UPDATED_TARGET_SIZE="$(jq -r '.spec.targetSize // empty' "${UPDATE_SNAP}")"
if [[ -n "${UPDATED_TARGET_SIZE}" ]]; then
  mv_expect_jq update "cloud targetSize updated" \
    "${UPDATE_IGM_JSON}" '.targetSize' "${UPDATED_TARGET_SIZE}"
fi

UPDATED_DISK_A_AUTO_DELETE="$(jq -r '.spec.statefulPolicy.preservedState.disks["disk-a"].autoDelete // empty' "${UPDATE_SNAP}")"
if [[ -n "${UPDATED_DISK_A_AUTO_DELETE}" ]]; then
  mv_expect_jq update "cloud statefulPolicy disk-a autoDelete updated" \
    "${UPDATE_IGM_JSON}" '.statefulPolicy.preservedState.disks["disk-a"].autoDelete' "${UPDATED_DISK_A_AUTO_DELETE}"
fi

UPDATED_TARGET_POOL="$(jq -r '.spec.targetPools[0].name // empty' "${UPDATE_SNAP}")"
if [[ -n "${UPDATED_TARGET_POOL}" ]]; then
  mv_expect_jq update "cloud targetPools preserved after update" \
    "${UPDATE_IGM_JSON}" '[(.targetPools[]? | endswith("/'"${UPDATED_TARGET_POOL}"'"))] | any | tostring' "true"
fi

# Functional check after update: verify instances count matches new targetSize
# Note: wait for resize to complete
mv_log "waiting for managed instance group to converge to updated targetSize ${UPDATED_TARGET_SIZE}..."
for i in {1..30}; do
  mv_cli update "gcloud-list-instances-try-${i}" -- gcloud compute instance-groups managed list-instances "${IGM_ID}" ${GCLOUD_LOC_FLAG} --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list-instances-try-${i}.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list-instances-try-${i}.json"
  COUNT="$(jq 'length' "${MV_RUN_DIR}/cloud/update-gcloud-list-instances-try-${i}.json" 2>/dev/null || echo 0)"
  if [[ "${COUNT}" == "${UPDATED_TARGET_SIZE}" ]]; then
    break
  fi
  sleep 5
done
mv_cli update gcloud-list-instances -- gcloud compute instance-groups managed list-instances "${IGM_ID}" ${GCLOUD_LOC_FLAG} --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list-instances.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list-instances.json"
mv_expect_jq update "managed instance group instances count matches updated targetSize" \
  "${MV_RUN_DIR}/cloud/update-gcloud-list-instances.json" 'length' "${UPDATED_TARGET_SIZE}"

# -----------------------------------------------------------------------------
# Steady
# -----------------------------------------------------------------------------
sleep 20
mv_snapshot steady ComputeInstanceGroupManager "${IGM_ID}"
STEADY_SNAP="${MV_RUN_DIR}/k8s/steady-computeinstancegroupmanager-${IGM_ID}.json"
mv_expect_jq steady "still Ready, observedGeneration == generation" \
  "${STEADY_SNAP}" '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# -----------------------------------------------------------------------------
# Delete
# -----------------------------------------------------------------------------
mv_delete delete ComputeInstanceGroupManager "${IGM_ID}" 600
mv_wait_http delete igm-gone "${IGM_URL}" 404 120

# Audit log check: verify admin activity calls on the IGM
mv_expect_audit delete "audit log write calls on ${IGM_ID}" \
  "instanceGroupManagers/${IGM_ID}" \
  "insert,patch,delete"

# -----------------------------------------------------------------------------
# Teardown dependencies
# -----------------------------------------------------------------------------
if [[ "${HAS_TARGETPOOL}" == "true" ]]; then
  mv_delete teardown ComputeTargetPool "${TARGETPOOL_ID}" 300
  mv_wait_http teardown targetpool-gone "${TARGETPOOL_URL}" 404 60
fi

mv_delete teardown ComputeInstanceTemplate "${TEMPLATE_ID}" 300
mv_wait_http teardown template-gone "${TEMPLATE_URL}" 404 60

mv_delete teardown ComputeHealthCheck "${HEALTHCHECK_ID}" 300
mv_wait_http teardown healthcheck-gone "${HEALTHCHECK_URL}" 404 60

mv_delete teardown ComputeNetwork "${NETWORK_ID}" 300
if [[ "${NETWORK_ABANDONED}" == "true" ]]; then
  gcloud compute networks delete "${NETWORK_ID}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true
fi
mv_wait_http teardown network-gone "${NETWORK_URL}" 404 60

if grep -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
