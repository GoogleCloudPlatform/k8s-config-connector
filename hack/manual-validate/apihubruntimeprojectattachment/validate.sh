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

# Human-style validation of the APIHubRuntimeProjectAttachment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apihubruntimeprojectattachment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the apihubruntimeprojectattachment-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (gcloud apihub runtime-project-attachments lookup)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apihub/v1alpha1/apihubruntimeprojectattachment/apihubruntimeprojectattachment-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
# Ensure relative path for recording in env.yaml
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR#/}"
# Ensure FIXTURE_DIR is absolute for script file operations
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIHubRuntimeProjectAttachment
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Set required test environment variables if not already provided
TEST_DEPENDENT_ORG_PROJECT_ID="${TEST_DEPENDENT_ORG_PROJECT_ID:-cnrm-barni-2}"
export TEST_DEPENDENT_ORG_PROJECT_ID

if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  TEST_ORG_ID="${TEST_ORG_ID:-128653134652}"
fi
export TEST_ORG_ID

if [[ -z "${TEST_BILLING_ACCOUNT_ID:-}" ]]; then
  BILLING_NAME="$(gcloud billing projects describe "${GCP_PROJECT_ID}" --format='value(billingAccountName)' 2>/dev/null || true)"
  TEST_BILLING_ACCOUNT_ID="${BILLING_NAME#billingAccounts/}"
  TEST_BILLING_ACCOUNT_ID="${TEST_BILLING_ACCOUNT_ID:-01BD15-3BAB95-35F231}"
fi
export TEST_BILLING_ACCOUNT_ID

# Manifest rendering helper that handles dependent project variables before lib.sh mv_render
render_manifest() {
  local src="$1" name="$2"
  local pre="${MV_RUN_DIR}/rendered/pre_${name}"
  sed -e "s|\${TEST_DEPENDENT_ORG_PROJECT_ID_WITHOUT_QUOTATION}|${TEST_DEPENDENT_ORG_PROJECT_ID}|g" \
      -e "s|\${TEST_DEPENDENT_ORG_PROJECT_ID}|${TEST_DEPENDENT_ORG_PROJECT_ID}|g" \
      "${src}" >"${pre}"
  local rendered
  rendered="$(mv_render "${pre}" "${name}")"
  sed -i "s/\"\"${TEST_ORG_ID}\"\"/\"${TEST_ORG_ID}\"/g" "${rendered}" 2>/dev/null || true
  echo "${rendered}"
}

# Pre-render manifests to derive resource IDs
DEPS=""
PROJECT_K8S=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  PROJECT_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc['metadata']['name'])" 2>/dev/null || true)"
fi

CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

ATTACHMENT_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
ATTACHMENT_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

RUNTIME_PROJECT_NUMBER="$(gcloud projects describe "${TEST_DEPENDENT_ORG_PROJECT_ID}" --format='value(projectNumber)')"

ATTACHMENT_URL="https://apihub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/runtimeProjectAttachments/${ATTACHMENT_ID}"

cleanup() {
  local rc=$?
  trap - EXIT
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${ATTACHMENT_K8S:-}" && -n "${MV_NAMESPACE:-}" ]]; then
      mv_kubectl get apihubruntimeprojectattachment "${ATTACHMENT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup APIHubRuntimeProjectAttachment "${ATTACHMENT_K8S}" 300
    fi
    if [[ -n "${PROJECT_K8S:-}" && -n "${MV_NAMESPACE:-}" ]]; then
      mv_kubectl get project "${PROJECT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup Project "${PROJECT_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-attachment GET "${ATTACHMENT_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (attachment gone)" PASS cloud/cleanup-leakcheck-attachment.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (attachment gone)" FAIL cloud/cleanup-leakcheck-attachment.json \
      "HTTP ${code}; clean up manually: gcloud apihub runtime-project-attachments delete ${ATTACHMENT_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup apihub.googleapis.com cloudresourcemanager.googleapis.com cloudbilling.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${PROJECT_K8S:-}" ]]; then
    mv_wait_ready deps Project "${PROJECT_K8S}" 300
  fi
  mv_wait_http deps dependent-project "https://cloudresourcemanager.googleapis.com/v1/projects/${TEST_DEPENDENT_ORG_PROJECT_ID}" 200
  mv_expect_jq deps "dependent project in ACTIVE state" "${MV_RUN_DIR}/cloud/deps-dependent-project.json" '.lifecycleState' "ACTIVE"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create APIHubRuntimeProjectAttachment "${ATTACHMENT_K8S}" 300
SNAP="$(mv_snapshot create APIHubRuntimeProjectAttachment "${ATTACHMENT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.createTime" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.createTime // "<none>"' "${SNAP}")"

# Out-of-band REST check
mv_wait_http create attachment "${ATTACHMENT_URL}" 200

# Verify every spec field against values read from cloud REST response
mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-attachment.json" '.name | split("/")[3]' "${LOCATION}"
mv_expect_jq create "cloud attachment id matches spec" "${MV_RUN_DIR}/cloud/create-attachment.json" '.name | split("/") | last' "${ATTACHMENT_ID}"
mv_expect_jq create "cloud runtimeProject matches spec" "${MV_RUN_DIR}/cloud/create-attachment.json" '.runtimeProject' "projects/${RUNTIME_PROJECT_NUMBER}"

# Out-of-band gcloud describe and list
mv_cli create gcloud-describe -- gcloud apihub runtime-project-attachments describe "${ATTACHMENT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "runtimeProjectAttachments/${ATTACHMENT_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud describe confirms attachment id" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud describe confirms attachment id" FAIL cloud/create-gcloud-describe.txt "attachment id not found"
fi

mv_cli create gcloud-list -- gcloud apihub runtime-project-attachments list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "runtimeProjectAttachments/${ATTACHMENT_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
  mv_record create "gcloud list confirms attachment present" PASS cloud/create-gcloud-list.txt ""
else
  mv_record create "gcloud list confirms attachment present" FAIL cloud/create-gcloud-list.txt "attachment id not in list"
fi

# Functional check: lookup attachment via gcloud lookup
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-lookup -- gcloud apihub runtime-project-attachments lookup --service-project="${ATTACHMENT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "\"projects/${RUNTIME_PROJECT_NUMBER}\"" "${MV_RUN_DIR}/cloud/create-gcloud-lookup.txt"; then
    mv_record create "gcloud lookup finds attachment for runtime project" PASS cloud/create-gcloud-lookup.txt ""
  else
    mv_record create "gcloud lookup finds attachment for runtime project" FAIL cloud/create-gcloud-lookup.txt "lookup did not match runtime project number"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update APIHubRuntimeProjectAttachment "${ATTACHMENT_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (APIHubRuntimeProjectAttachment has no mutable spec fields and GCP API does not support update); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady APIHubRuntimeProjectAttachment "${ATTACHMENT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIHubRuntimeProjectAttachment "${ATTACHMENT_K8S}" 300
mv_wait_http delete attachment-gone "${ATTACHMENT_URL}" 404

# Out-of-band gcloud describe confirms resource is gone (exits non-zero)
mv_cli delete gcloud-describe-gone -- gcloud apihub runtime-project-attachments describe "${ATTACHMENT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -qi "not found\|NOT_FOUND\|exit_code: 1" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-gone.txt"; then
  mv_record delete "gcloud describe confirms attachment is gone" PASS cloud/delete-gcloud-describe-gone.txt ""
else
  mv_record delete "gcloud describe confirms attachment is gone" FAIL cloud/delete-gcloud-describe-gone.txt "attachment still returned by describe"
fi

# Functional check: lookup returns empty object {} once detached
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-lookup-gone -- gcloud apihub runtime-project-attachments lookup --service-project="${ATTACHMENT_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if ! grep -q "runtimeProjectAttachment" "${MV_RUN_DIR}/cloud/delete-gcloud-lookup-gone.txt"; then
    mv_record delete "gcloud lookup confirms attachment is gone" PASS cloud/delete-gcloud-lookup-gone.txt ""
  else
    mv_record delete "gcloud lookup confirms attachment is gone" FAIL cloud/delete-gcloud-lookup-gone.txt "attachment still returned by lookup"
  fi
fi

# Audit logs:
# Delete operation is logged in the parent project cnrm-barni-4 on runtimeProjectAttachments/${ATTACHMENT_ID}.
# Create operation is logged in the attached runtime project cnrm-barni-2 on projects/${TEST_DEPENDENT_ORG_PROJECT_ID}.
mv_expect_audit delete audit-rpa-delete "runtimeProjectAttachments/${ATTACHMENT_ID}" "DeleteRuntimeProjectAttachment"

DEP_AUDIT_OUT="cloud/delete-audit-rpa-create.json"
DEP_FILTER="logName=\"projects/${TEST_DEPENDENT_ORG_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.methodName:\"CreateRuntimeProjectAttachment\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${DEP_FILTER}" --project "${TEST_DEPENDENT_ORG_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/${DEP_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${DEP_AUDIT_OUT}"
DEP_GOT="$(mv_audit_calls "${MV_RUN_DIR}/${DEP_AUDIT_OUT}" 2>/dev/null || true)"
mv_expect_eq delete "audit log create call on attached project ${TEST_DEPENDENT_ORG_PROJECT_ID}" "CreateRuntimeProjectAttachment" "${DEP_GOT}" "${DEP_AUDIT_OUT}"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${PROJECT_K8S:-}" ]]; then
  mv_delete teardown Project "${PROJECT_K8S}" 300
  mv_wait_http teardown project-intact "https://cloudresourcemanager.googleapis.com/v1/projects/${TEST_DEPENDENT_ORG_PROJECT_ID}" 200
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
