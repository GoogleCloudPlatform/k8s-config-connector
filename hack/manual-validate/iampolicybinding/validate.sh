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

# Human-style validation of the IAMPolicyBinding controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iampolicybinding/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: iampolicybinding-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/iam/v1alpha1/iampolicybinding/iampolicybinding-maximal}"

# If TEST_ORG_ID is not set in the environment, discover it from the GCP project's parent.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi

mv_init IAMPolicyBinding
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID:-none}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
# Note: lib.sh mv_render substitutes ${TEST_ORG_ID} with "${TEST_ORG_ID}".
# In YAML string values like organizations/${TEST_ORG_ID}, that produces organizations/"123",
# which causes YAML parse errors. Strip redundant quotes around TEST_ORG_ID.
render_manifest() {
  local src="$1" name="$2" rendered
  rendered="$(mv_render "${src}" "${name}")"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${rendered}"
  fi
  echo "${rendered}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"

# K8s resource names from rendered manifests
BINDING_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
WIP_K8S="$(grep -A 10 'kind:[[:space:]]*IAMWorkloadIdentityPool' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}')"
PAB_K8S="$(grep -A 10 'kind:[[:space:]]*IAMPrincipalAccessBoundaryPolicy' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}')"

LOCATION="global"
IAM_V1="https://iam.googleapis.com/v1"
IAM_V3="https://iam.googleapis.com/v3"

WIP_URL="${IAM_V1}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/workloadIdentityPools/${WIP_K8S}"
PAB_URL="${IAM_V3}/organizations/${TEST_ORG_ID}/locations/${LOCATION}/principalAccessBoundaryPolicies/${PAB_K8S}"
BINDING_URL="${IAM_V3}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/policyBindings/${BINDING_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get iampolicybinding "${BINDING_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyBinding "${BINDING_K8S}" 300
    mv_kubectl get iamprincipalaccessboundarypolicy "${PAB_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300
    mv_kubectl get iamworkloadidentitypool "${WIP_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMWorkloadIdentityPool "${WIP_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-binding GET "${BINDING_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (policyBinding gone)" PASS cloud/cleanup-leakcheck-binding.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (policyBinding gone)" FAIL cloud/cleanup-leakcheck-binding.json \
      "could not verify (HTTP ${code}); check manually: gcloud beta iam policy-bindings describe ${BINDING_K8S} --project=${GCP_PROJECT_ID} --location=${LOCATION}"
  else
    mv_record cleanup "no leaked GCP resources (policyBinding gone)" FAIL cloud/cleanup-leakcheck-binding.json \
      "HTTP ${code}; clean up manually: gcloud beta iam policy-bindings delete ${BINDING_K8S} --project=${GCP_PROJECT_ID} --location=${LOCATION}"
  fi

  code="$(mv_rest cleanup leakcheck-pab GET "${PAB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (principalAccessBoundaryPolicy gone)" PASS cloud/cleanup-leakcheck-pab.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (principalAccessBoundaryPolicy gone)" FAIL cloud/cleanup-leakcheck-pab.json \
      "could not verify (HTTP ${code}); check manually: gcloud beta iam principal-access-boundary-policies describe ${PAB_K8S} --organization=${TEST_ORG_ID} --location=${LOCATION}"
  else
    mv_record cleanup "no leaked GCP resources (principalAccessBoundaryPolicy gone)" FAIL cloud/cleanup-leakcheck-pab.json \
      "HTTP ${code}; clean up manually: gcloud beta iam principal-access-boundary-policies delete ${PAB_K8S} --organization=${TEST_ORG_ID} --location=${LOCATION}"
  fi

  # WorkloadIdentityPool uses soft-delete in GCP IAM API (stays in DELETED state with expireTime until 30-day purge).
  code="$(mv_rest cleanup leakcheck-wip GET "${WIP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (workloadIdentityPool gone)" PASS cloud/cleanup-leakcheck-wip.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    local wip_state
    wip_state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-wip.json")"
    if [[ "${wip_state}" == "DELETED" ]]; then
      mv_record cleanup "no leaked GCP resources (workloadIdentityPool in DELETED state)" PASS cloud/cleanup-leakcheck-wip.json "state: DELETED"
    else
      mv_record cleanup "no leaked GCP resources (workloadIdentityPool gone)" FAIL cloud/cleanup-leakcheck-wip.json \
        "state is ${wip_state}; clean up manually: gcloud iam workload-identity-pools delete ${WIP_K8S} --project=${GCP_PROJECT_ID} --location=${LOCATION}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (workloadIdentityPool gone)" FAIL cloud/cleanup-leakcheck-wip.json \
      "could not verify (HTTP ${code}); check manually: gcloud iam workload-identity-pools describe ${WIP_K8S} --project=${GCP_PROJECT_ID} --location=${LOCATION}"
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
mv_enable_apis setup iam.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps IAMWorkloadIdentityPool "${WIP_K8S}" 300
  mv_wait_ready deps IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300

  mv_wait_http deps wip "${WIP_URL}" 200
  mv_wait_http deps pab "${PAB_URL}" 200

  mv_cli deps gcloud-describe-wip -- gcloud iam workload-identity-pools describe "${WIP_K8S}" \
    --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
  mv_cli deps gcloud-describe-pab -- gcloud beta iam principal-access-boundary-policies describe "${PAB_K8S}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAMPolicyBinding "${BINDING_K8S}" 300
SNAP="$(mv_snapshot create IAMPolicyBinding "${BINDING_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create binding "${BINDING_URL}" 200
mv_cli create gcloud-describe-binding -- gcloud beta iam policy-bindings describe "${BINDING_K8S}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
mv_cli create gcloud-list-bindings -- gcloud beta iam policy-bindings list \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true

# Verify every spec field from applied object against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_TARGET_PRINCIPAL_SET="$(jq -r '.spec.target.principalSet // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_PRINCIPAL_SET}" ]]; then
  mv_expect_jq create "cloud target.principalSet matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.target.principalSet' "${WANT_TARGET_PRINCIPAL_SET}"
fi

WANT_TARGET_RESOURCE="$(jq -r '.spec.target.resource // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_RESOURCE}" ]]; then
  mv_expect_jq create "cloud target.resource matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.target.resource' "${WANT_TARGET_RESOURCE}"
fi

WANT_POLICY="$(jq -r '.spec.policy // empty' "${SNAP}")"
if [[ -n "${WANT_POLICY}" ]]; then
  mv_expect_jq create "cloud policy matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.policy' "${WANT_POLICY}"
fi

WANT_COND_EXPR="$(jq -r '.spec.condition.expression // empty' "${SNAP}")"
if [[ -n "${WANT_COND_EXPR}" ]]; then
  mv_expect_jq create "cloud condition.expression matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.condition.expression' "${WANT_COND_EXPR}"
fi

WANT_COND_TITLE="$(jq -r '.spec.condition.title // empty' "${SNAP}")"
if [[ -n "${WANT_COND_TITLE}" ]]; then
  mv_expect_jq create "cloud condition.title matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.condition.title' "${WANT_COND_TITLE}"
fi

WANT_COND_DESC="$(jq -r '.spec.condition.description // empty' "${SNAP}")"
if [[ -n "${WANT_COND_DESC}" ]]; then
  mv_expect_jq create "cloud condition.description matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.condition.description' "${WANT_COND_DESC}"
fi

WANT_ANNOTATIONS="$(jq -r '.spec.annotations // empty' "${SNAP}")"
if [[ -n "${WANT_ANNOTATIONS}" && "${WANT_ANNOTATIONS}" != "{}" ]]; then
  for k in $(jq -r '.spec.annotations | keys[]' "${SNAP}"); do
    want_v="$(jq -r ".spec.annotations[\"${k}\"]" "${SNAP}")"
    mv_expect_jq create "cloud annotation ${k} matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" ".annotations[\"${k}\"]" "${want_v}"
  done
fi

# Functional check: Search target policy bindings returns this binding
if [[ -n "${WANT_TARGET_PRINCIPAL_SET}" ]]; then
  SEARCH_URL="${IAM_V3}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/policyBindings:searchTargetPolicyBindings?target=$(jq -rn --arg t "${WANT_TARGET_PRINCIPAL_SET}" '$t|@uri')"
  mv_wait_http create search-target "${SEARCH_URL}" 200
  if grep -q "${BINDING_K8S}" "${MV_RUN_DIR}/cloud/create-search-target.json"; then
    mv_record create "searchTargetPolicyBindings finds the binding for target" PASS cloud/create-search-target.json ""
  else
    mv_record create "searchTargetPolicyBindings finds the binding for target" FAIL cloud/create-search-target.json "binding name not in results"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
# Give the apiserver a moment to bump generation before polling for Ready.
sleep 2
mv_wait_ready update IAMPolicyBinding "${BINDING_K8S}" 300
SNAP="$(mv_snapshot update IAMPolicyBinding "${BINDING_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update binding "${BINDING_URL}" 200
mv_cli update gcloud-describe-binding -- gcloud beta iam policy-bindings describe "${BINDING_K8S}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true

# Verify updated spec fields against cloud response
NEW_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${NEW_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-binding.json" '.displayName' "${NEW_DISPLAY_NAME}"
fi

NEW_COND_TITLE="$(jq -r '.spec.condition.title // empty' "${SNAP}")"
if [[ -n "${NEW_COND_TITLE}" ]]; then
  mv_expect_jq update "cloud condition.title updated to new spec" "${MV_RUN_DIR}/cloud/update-binding.json" '.condition.title' "${NEW_COND_TITLE}"
fi

NEW_COND_DESC="$(jq -r '.spec.condition.description // empty' "${SNAP}")"
if [[ -n "${NEW_COND_DESC}" ]]; then
  mv_expect_jq update "cloud condition.description updated to new spec" "${MV_RUN_DIR}/cloud/update-binding.json" '.condition.description' "${NEW_COND_DESC}"
fi

NEW_ANNOTATIONS="$(jq -r '.spec.annotations // empty' "${SNAP}")"
if [[ -n "${NEW_ANNOTATIONS}" && "${NEW_ANNOTATIONS}" != "{}" ]]; then
  for k in $(jq -r '.spec.annotations | keys[]' "${SNAP}"); do
    want_v="$(jq -r ".spec.annotations[\"${k}\"]" "${SNAP}")"
    mv_expect_jq update "cloud annotation ${k} matches updated spec" "${MV_RUN_DIR}/cloud/update-binding.json" ".annotations[\"${k}\"]" "${want_v}"
  done
fi

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-binding.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-binding.json")"
mv_record update "createTime preserved across update" INFO cloud/update-binding.json "${CREATE_T} -> ${UPDATE_T}"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady IAMPolicyBinding "${BINDING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAMPolicyBinding "${BINDING_K8S}" 300
mv_wait_http delete binding-gone "${BINDING_URL}" 404

# Functional check: Search target policy bindings no longer returns this binding
if [[ -n "${WANT_TARGET_PRINCIPAL_SET}" ]]; then
  SEARCH_URL="${IAM_V3}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/policyBindings:searchTargetPolicyBindings?target=$(jq -rn --arg t "${WANT_TARGET_PRINCIPAL_SET}" '$t|@uri')"
  mv_wait_http delete search-target "${SEARCH_URL}" 200
  if grep -q "${BINDING_K8S}" "${MV_RUN_DIR}/cloud/delete-search-target.json"; then
    mv_record delete "searchTargetPolicyBindings no longer finds the binding" FAIL cloud/delete-search-target.json "binding name still in results"
  else
    mv_record delete "searchTargetPolicyBindings no longer finds the binding" PASS cloud/delete-search-target.json ""
  fi
fi

# Audit-log verification: In Cloud Audit Logs, PolicyBindings audit entries log the target
# (workloadIdentityPools/${WIP_K8S}) as protoPayload.resourceName.
# Filter matches the target WIP to capture CreatePolicyBinding, UpdatePolicyBinding, DeletePolicyBinding.
mv_expect_audit delete audit-binding "workloadIdentityPools/${WIP_K8S}" \
  "CreatePolicyBinding,UpdatePolicyBinding,DeletePolicyBinding"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300
  mv_wait_http teardown pab-gone "${PAB_URL}" 404

  mv_delete teardown IAMWorkloadIdentityPool "${WIP_K8S}" 300
  # WorkloadIdentityPool uses soft-delete in GCP IAM API, returning HTTP 200 with state: DELETED.
  code="$(mv_rest teardown wip-state GET "${WIP_URL}")"
  wip_state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/teardown-wip-state.json")"
  if [[ "${code}" == "404" || "${wip_state}" == "DELETED" ]]; then
    mv_record teardown "REST GET wip in DELETED state (soft-deleted) or 404" PASS cloud/teardown-wip-state.json "HTTP ${code}, state: ${wip_state:-none}"
  else
    mv_record teardown "REST GET wip in DELETED state (soft-deleted) or 404" FAIL cloud/teardown-wip-state.json "HTTP ${code}, state: ${wip_state}"
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
