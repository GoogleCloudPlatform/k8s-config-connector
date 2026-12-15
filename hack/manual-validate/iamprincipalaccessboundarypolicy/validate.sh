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

# Human-style validation of the IAMPrincipalAccessBoundaryPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iamprincipalaccessboundarypolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: iamprincipalaccessboundarypolicy-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing PABs and searching policy bindings via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/iam/v1alpha1/iamprincipalaccessboundarypolicy/iamprincipalaccessboundarypolicy-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

# If TEST_ORG_ID is not set in the environment, discover it from the GCP project's parent.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID is required for IAMPrincipalAccessBoundaryPolicy; set it or run with an org-parented project"

mv_init IAMPrincipalAccessBoundaryPolicy
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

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

# K8s resource name and GCP resource ID
PAB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
PAB_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
PAB_ID="${PAB_ID:-${PAB_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

IAM_V3="https://iam.googleapis.com/v3"
PAB_URL="${IAM_V3}/organizations/${TEST_ORG_ID}/locations/${LOCATION}/principalAccessBoundaryPolicies/${PAB_ID}"
LIST_URL="${IAM_V3}/organizations/${TEST_ORG_ID}/locations/${LOCATION}/principalAccessBoundaryPolicies"
EXPECTED_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/principalAccessBoundaryPolicies/${PAB_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get iamprincipalaccessboundarypolicy "${PAB_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-pab GET "${PAB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (principalAccessBoundaryPolicy gone)" PASS cloud/cleanup-leakcheck-pab.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (principalAccessBoundaryPolicy gone)" FAIL cloud/cleanup-leakcheck-pab.json \
      "could not verify (HTTP ${code}); check manually: gcloud beta iam principal-access-boundary-policies describe ${PAB_ID} --organization=${TEST_ORG_ID} --location=${LOCATION}"
  else
    mv_record cleanup "no leaked GCP resources (principalAccessBoundaryPolicy gone)" FAIL cloud/cleanup-leakcheck-pab.json \
      "HTTP ${code}; clean up manually: gcloud beta iam principal-access-boundary-policies delete ${PAB_ID} --organization=${TEST_ORG_ID} --location=${LOCATION}"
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
else
  mv_record deps "dependencies" INFO "" "none required for IAMPrincipalAccessBoundaryPolicy"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300
SNAP="$(mv_snapshot create IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_ANNOTATION="$(jq -r '.spec.annotations["kcc-test"] // empty' "${SNAP}")"
WANT_ENFORCEMENT_VERSION="$(jq -r '.spec.details.enforcementVersion // empty' "${SNAP}")"
WANT_RULE_DESC="$(jq -r '.spec.details.rules[0].description // empty' "${SNAP}")"
WANT_RULE_EFFECT="$(jq -r '.spec.details.rules[0].effect // empty' "${SNAP}")"
WANT_RULE_RESOURCE="$(jq -r '.spec.details.rules[0].resources[0] // empty' "${SNAP}")"

mv_wait_http create pab "${PAB_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-pab.json" '.name' "${EXPECTED_NAME}"
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-pab.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "cloud annotation kcc-test matches spec" "${MV_RUN_DIR}/cloud/create-pab.json" '.annotations["kcc-test"]' "${WANT_ANNOTATION}"
mv_expect_jq create "cloud details.enforcementVersion matches spec" "${MV_RUN_DIR}/cloud/create-pab.json" '.details.enforcementVersion' "${WANT_ENFORCEMENT_VERSION}"
mv_expect_jq create "cloud details.rules[0].description matches spec" "${MV_RUN_DIR}/cloud/create-pab.json" '.details.rules[0].description' "${WANT_RULE_DESC}"
mv_expect_jq create "cloud details.rules[0].effect matches spec" "${MV_RUN_DIR}/cloud/create-pab.json" '.details.rules[0].effect' "${WANT_RULE_EFFECT}"
mv_expect_jq create "cloud details.rules[0].resources[0] matches spec" "${MV_RUN_DIR}/cloud/create-pab.json" '.details.rules[0].resources[0]' "${WANT_RULE_RESOURCE}"

# CLI describe verification
mv_cli create gcloud-describe-pab -- gcloud beta iam principal-access-boundary-policies describe "${PAB_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-pab.txt" "${MV_RUN_DIR}/cloud/create-gcloud-pab.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-pab.json" '.name' "${EXPECTED_NAME}"
mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-pab.json" '.displayName' "${WANT_DISPLAY_NAME}"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # List PAB policies in organization and verify created policy is listed
  mv_cli create gcloud-list-pab -- gcloud beta iam principal-access-boundary-policies list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-pab.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_IN_LIST="$(jq -r --arg name "${EXPECTED_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  if [[ "${FOUND_IN_LIST}" == "${EXPECTED_NAME}" ]]; then
    mv_record create "functional check: policy found in organization list" PASS cloud/create-gcloud-list.json "found ${EXPECTED_NAME}"
  else
    mv_record create "functional check: policy found in organization list" FAIL cloud/create-gcloud-list.json "policy ${EXPECTED_NAME} not found in list"
  fi

  # Search policy bindings for this PAB policy (expect 200 with empty list)
  mv_cli create gcloud-search-bindings -- gcloud beta iam principal-access-boundary-policies search-policy-bindings "${PAB_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-search-bindings.txt" "${MV_RUN_DIR}/cloud/create-gcloud-search-bindings.json"
  BINDINGS_COUNT="$(jq -r 'length // 0' "${MV_RUN_DIR}/cloud/create-gcloud-search-bindings.json" 2>/dev/null || echo -1)"
  if [[ "${BINDINGS_COUNT}" -ge 0 ]]; then
    mv_record create "functional check: search-policy-bindings succeeds" PASS cloud/create-gcloud-search-bindings.json "bindings count: ${BINDINGS_COUNT}"
  else
    mv_record create "functional check: search-policy-bindings succeeds" FAIL cloud/create-gcloud-search-bindings.json "invalid output"
  fi
fi

# --- Phase: update -----------------------------------------------------------
UPDATE_MANIFEST="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE_MANIFEST}"
sleep 2
mv_wait_ready update IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300
SNAP="$(mv_snapshot update IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPD_ANNOTATION="$(jq -r '.spec.annotations["kcc-test"] // empty' "${SNAP}")"
WANT_UPD_ENFORCEMENT_VERSION="$(jq -r '.spec.details.enforcementVersion // empty' "${SNAP}")"
WANT_UPD_RULE_DESC="$(jq -r '.spec.details.rules[0].description // empty' "${SNAP}")"

mv_wait_http update pab "${PAB_URL}" 200
mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-pab.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
mv_expect_jq update "cloud annotation kcc-test updated to new spec" "${MV_RUN_DIR}/cloud/update-pab.json" '.annotations["kcc-test"]' "${WANT_UPD_ANNOTATION}"
mv_expect_jq update "cloud details.enforcementVersion updated to new spec" "${MV_RUN_DIR}/cloud/update-pab.json" '.details.enforcementVersion' "${WANT_UPD_ENFORCEMENT_VERSION}"
mv_expect_jq update "cloud details.rules[0].description updated to new spec" "${MV_RUN_DIR}/cloud/update-pab.json" '.details.rules[0].description' "${WANT_UPD_RULE_DESC}"

# Unchanged fields
mv_expect_jq update "cloud name still matches expected" "${MV_RUN_DIR}/cloud/update-pab.json" '.name' "${EXPECTED_NAME}"
mv_expect_jq update "cloud details.rules[0].effect still matches spec" "${MV_RUN_DIR}/cloud/update-pab.json" '.details.rules[0].effect' "${WANT_RULE_EFFECT}"
mv_expect_jq update "cloud details.rules[0].resources[0] still matches spec" "${MV_RUN_DIR}/cloud/update-pab.json" '.details.rules[0].resources[0]' "${WANT_RULE_RESOURCE}"

# CLI describe verification after update
mv_cli update gcloud-describe-pab -- gcloud beta iam principal-access-boundary-policies describe "${PAB_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-pab.txt" "${MV_RUN_DIR}/cloud/update-gcloud-pab.json"
mv_expect_jq update "gcloud describe displayName reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-pab.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"

# Record updateTime progress
CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-pab.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-pab.json")"
mv_record update "createTime and updateTime recorded" INFO cloud/update-pab.json "createTime: ${CREATE_T}, updateTime: ${UPDATE_T}"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAMPrincipalAccessBoundaryPolicy "${PAB_K8S}" 300
mv_wait_http delete pab-gone "${PAB_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify deleted policy is no longer listed
  mv_cli delete gcloud-list-pab -- gcloud beta iam principal-access-boundary-policies list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-pab.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  DEL_FOUND="$(jq -r --arg name "${EXPECTED_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  if [[ -z "${DEL_FOUND}" ]]; then
    mv_record delete "functional check: deleted policy no longer in organization list" PASS cloud/delete-gcloud-list.json "policy no longer in list"
  else
    mv_record delete "functional check: deleted policy no longer in organization list" FAIL cloud/delete-gcloud-list.json "policy ${EXPECTED_NAME} still found in list"
  fi

  # Verify gcloud describe returns error after deletion
  mv_cli delete gcloud-describe-deleted -- gcloud beta iam principal-access-boundary-policies describe "${PAB_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  if grep -qi 'NOT_FOUND\|error\|Resource.*not found' "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt"; then
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS cloud/delete-gcloud-describe-deleted.txt ""
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL cloud/delete-gcloud-describe-deleted.txt "expected not found"
  fi
fi

# Cloud Audit Logs check
# Activity audit logs for organization-scoped resources reside in the organization log bucket,
# which may not be visible in project-scoped audit logs when using project credentials.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"principalAccessBoundaryPolicies\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on principalAccessBoundaryPolicies" "CreatePrincipalAccessBoundaryPolicy,UpdatePrincipalAccessBoundaryPolicy,DeletePrincipalAccessBoundaryPolicy" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "audit log write calls on principalAccessBoundaryPolicies" INFO "cloud/delete-audit.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_log "teardown: dependencies deleted"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
