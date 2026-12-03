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

# Human-style validation of the DiscoveryEngineACLConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/discoveryengineaclconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the discoveryengineaclconfig-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/discoveryengine/v1alpha1/discoveryengineaclconfig/discoveryengineaclconfig-maximal}"

mv_init DiscoveryEngineACLConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource parameters
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

ACL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ACL_K8S="${ACL_K8S:-discoveryengineaclconfig-${MV_UNIQUE_ID}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

API_BASE="https://discoveryengine.googleapis.com/v1"
ACL_CONFIG_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/aclConfig"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get discoveryengineaclconfig "${ACL_K8S}" >/dev/null 2>&1 && mv_delete cleanup DiscoveryEngineACLConfig "${ACL_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-aclconfig GET "${ACL_CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    # aclConfig is a singleton resource in GCP Discovery Engine that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton aclConfig intact)" PASS cloud/cleanup-leakcheck-aclconfig.json "HTTP 200 (singleton aclConfig)"
  else
    mv_record cleanup "no leaked GCP resources (aclConfig endpoint check)" FAIL cloud/cleanup-leakcheck-aclconfig.json "HTTP ${code}"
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
mv_enable_apis setup discoveryengine.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DiscoveryEngineACLConfig "${ACL_K8S}" 300
SNAP="$(mv_snapshot create DiscoveryEngineACLConfig "${ACL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create aclconfig "${ACL_CONFIG_URL}" 200

WANT_IDP_TYPE="$(jq -r '.spec.idpConfig.idpType // empty' "${SNAP}")"
WANT_WORKFORCE_POOL="$(jq -r '.spec.idpConfig.externalIdpConfig.workforcePoolName // empty' "${SNAP}")"

if [[ -n "${WANT_IDP_TYPE}" ]]; then
  mv_expect_jq create "cloud idpType matches spec" "${MV_RUN_DIR}/cloud/create-aclconfig.json" '.idpConfig.idpType' "${WANT_IDP_TYPE}"
fi
if [[ -n "${WANT_WORKFORCE_POOL}" ]]; then
  mv_expect_jq create "cloud workforcePoolName matches spec" "${MV_RUN_DIR}/cloud/create-aclconfig.json" '.idpConfig.externalIdpConfig.workforcePoolName' "${WANT_WORKFORCE_POOL}"
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DiscoveryEngineACLConfig "${ACL_K8S}" 300
SNAP="$(mv_snapshot update DiscoveryEngineACLConfig "${ACL_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update aclconfig "${ACL_CONFIG_URL}" 200

WANT_IDP_TYPE="$(jq -r '.spec.idpConfig.idpType // empty' "${SNAP}")"
WANT_WORKFORCE_POOL="$(jq -r '.spec.idpConfig.externalIdpConfig.workforcePoolName // empty' "${SNAP}")"

if [[ -n "${WANT_IDP_TYPE}" ]]; then
  mv_expect_jq update "cloud idpType matches spec" "${MV_RUN_DIR}/cloud/update-aclconfig.json" '.idpConfig.idpType' "${WANT_IDP_TYPE}"
fi
if [[ -n "${WANT_WORKFORCE_POOL}" ]]; then
  mv_expect_jq update "cloud workforcePoolName matches spec" "${MV_RUN_DIR}/cloud/update-aclconfig.json" '.idpConfig.externalIdpConfig.workforcePoolName' "${WANT_WORKFORCE_POOL}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DiscoveryEngineACLConfig "${ACL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DiscoveryEngineACLConfig "${ACL_K8S}" 300
mv_record delete "DiscoveryEngineACLConfig deletion lifecycle in GCP" INFO "cloud/delete-aclconfig-lifecycle.json" \
  "GCP Discovery Engine API does not support deleting AclConfig (singleton resource). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs record UpdateAclConfig for create and update operations if spec fields are set.
CREATE_HAS_IDP="$(jq -r '.spec.idpConfig // empty' "${MV_RUN_DIR}/k8s/create-discoveryengineaclconfig-${ACL_K8S}.json")"
UPDATE_HAS_IDP="$(jq -r '.spec.idpConfig // empty' "${MV_RUN_DIR}/k8s/update-discoveryengineaclconfig-${ACL_K8S}.json")"

EXPECTED_AUDIT="UpdateAclConfig"
if [[ -n "${CREATE_HAS_IDP}" && -n "${UPDATE_HAS_IDP}" ]]; then
  EXPECTED_AUDIT="UpdateAclConfig,UpdateAclConfig"
fi

mv_expect_audit delete audit-aclconfig "locations/${LOCATION}/aclConfig" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
