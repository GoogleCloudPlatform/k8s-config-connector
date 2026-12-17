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

# Human-style validation of the CloudSecurityComplianceFrameworkDeployment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudsecuritycomplianceframeworkdeployment/validate.sh
#
# Optional env:
#   TEST_ORG_ID      GCP organization ID (auto-discovered from project parent if not set)
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#   FUNCTIONAL=0     skip functional checks (e.g. gcloud list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)')"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID must be set or project ${GCP_PROJECT_ID} must belong to an organization"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudsecuritycompliance/v1alpha1/cloudsecuritycomplianceframeworkdeployment/cloudsecuritycomplianceframeworkdeployment-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/cloudsecuritycomplianceframeworkdeployment"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudSecurityComplianceFrameworkDeployment
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests.
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
fi

# Resource identifiers derived from fixture manifests.
DEPLOYMENT_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'global')")"
DEPLOYMENT_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

CONTROL_K8S="csccontrol-${MV_UNIQUE_ID}"
CONTROL_ID="${CONTROL_K8S}"
FRAMEWORK_K8S="cscframework-${MV_UNIQUE_ID}"
FRAMEWORK_ID="${FRAMEWORK_K8S}"

EXPECTED_DEPLOYMENT_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/frameworkDeployments/${DEPLOYMENT_ID}"
EXPECTED_FRAMEWORK_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/frameworks/${FRAMEWORK_ID}"
EXPECTED_CONTROL_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/cloudControls/${CONTROL_ID}"

DEPLOYMENT_URL="https://cloudsecuritycompliance.googleapis.com/v1/${EXPECTED_DEPLOYMENT_NAME}"
FRAMEWORK_URL="https://cloudsecuritycompliance.googleapis.com/v1/${EXPECTED_FRAMEWORK_NAME}"
CONTROL_URL="https://cloudsecuritycompliance.googleapis.com/v1/${EXPECTED_CONTROL_NAME}"

# Helper to strip mv_cli command, exit_code lines, and gcloud info lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects in reverse dependency order, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudsecuritycomplianceframeworkdeployment "${DEPLOYMENT_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" 300
    mv_kubectl get cloudsecuritycomplianceframework "${FRAMEWORK_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" 300
    mv_kubectl get cloudsecuritycompliancecloudcontrol "${CONTROL_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 300
  fi

  # Direct GCP delete fallback if KCC failed or leaked
  local dcode fcode ccode
  dcode="$(mv_rest cleanup leakcheck-deployment GET "${DEPLOYMENT_URL}")"
  if [[ "${dcode}" == "200" ]]; then
    mv_log "cleanup: deployment still exists in GCP, deleting directly via gcloud"
    gcloud compliance-manager framework-deployments delete "${DEPLOYMENT_ID}" \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --quiet || true
    sleep 5
    dcode="$(mv_rest cleanup leakcheck-deployment-post GET "${DEPLOYMENT_URL}")"
  fi

  fcode="$(mv_rest cleanup leakcheck-framework GET "${FRAMEWORK_URL}")"
  if [[ "${fcode}" == "200" ]]; then
    mv_log "cleanup: framework still exists in GCP, deleting directly via gcloud"
    gcloud compliance-manager frameworks delete "${FRAMEWORK_ID}" \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --quiet || true
    sleep 5
    fcode="$(mv_rest cleanup leakcheck-framework-post GET "${FRAMEWORK_URL}")"
  fi

  ccode="$(mv_rest cleanup leakcheck-control GET "${CONTROL_URL}")"
  if [[ "${ccode}" == "200" ]]; then
    mv_log "cleanup: cloud control still exists in GCP, deleting directly via gcloud"
    gcloud compliance-manager cloud-controls delete "${CONTROL_ID}" \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --quiet || true
    sleep 5
    ccode="$(mv_rest cleanup leakcheck-control-post GET "${CONTROL_URL}")"
  fi

  if [[ "${dcode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (framework deployment gone)" PASS cloud/cleanup-leakcheck-deployment.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (framework deployment gone)" FAIL cloud/cleanup-leakcheck-deployment.json "HTTP ${dcode}"
  fi

  if [[ "${fcode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (framework gone)" PASS cloud/cleanup-leakcheck-framework.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (framework gone)" FAIL cloud/cleanup-leakcheck-framework.json "HTTP ${fcode}"
  fi

  if [[ "${ccode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cloud control gone)" PASS cloud/cleanup-leakcheck-control.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (cloud control gone)" FAIL cloud/cleanup-leakcheck-control.json "HTTP ${ccode}"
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
mv_enable_apis setup cloudsecuritycompliance.googleapis.com logging.googleapis.com
mv_up

# ---------------------------------------------------------------------------
# Dependencies: CloudSecurityComplianceCloudControl and CloudSecurityComplianceFramework
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 180
  mv_wait_ready deps CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" 180

  mv_wait_http deps control "${CONTROL_URL}" 200
  mv_wait_http deps framework "${FRAMEWORK_URL}" 200
fi

# ---------------------------------------------------------------------------
# Create
# ---------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" 300
SNAP="$(mv_snapshot create CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}")"

# Cloud state: raw REST
code="$(mv_rest create deployment GET "${DEPLOYMENT_URL}")"
if [[ "${code}" == "200" ]]; then
  mv_record create "REST GET framework deployment returns 200" PASS "cloud/create-deployment.json" "HTTP 200"
else
  mv_record create "REST GET framework deployment returns 200" FAIL "cloud/create-deployment.json" "HTTP ${code}"
  mv_die "REST GET failed on create (HTTP ${code})"
fi

CLOUD_CREATE="${MV_RUN_DIR}/cloud/create-deployment.json"

# Check every spec field set in the manifest against the cloud value
mv_expect_jq create "cloud name matches expected full resource name" \
  "${CLOUD_CREATE}" '.name' "${EXPECTED_DEPLOYMENT_NAME}"

mv_expect_jq create "cloud organization matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[1])' "${TEST_ORG_ID}"

mv_expect_jq create "cloud location matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[3])' "${LOCATION}"

mv_expect_jq create "cloud deploymentID matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[5])' "${DEPLOYMENT_ID}"

WANT_TARGET_RESOURCE="$(jq -r '.spec.targetResourceConfig.existingTargetResource // empty' "${SNAP}")"
mv_expect_jq create "cloud targetResourceConfig.existingTargetResource matches spec" \
  "${CLOUD_CREATE}" '.targetResourceConfig.existingTargetResource' "${WANT_TARGET_RESOURCE}"

mv_expect_jq create "cloud computedTargetResource matches spec" \
  "${CLOUD_CREATE}" '.computedTargetResource' "${WANT_TARGET_RESOURCE}"

mv_expect_jq create "cloud framework.framework matches spec" \
  "${CLOUD_CREATE}" '.framework.framework' "${EXPECTED_FRAMEWORK_NAME}"

WANT_FRAMEWORK_REV="$(jq -r '.spec.framework.majorRevisionID // empty' "${SNAP}")"
if [[ -n "${WANT_FRAMEWORK_REV}" ]]; then
  mv_expect_jq create "cloud framework.majorRevisionId matches spec" \
    "${CLOUD_CREATE}" '(.framework.majorRevisionId | tostring)' "${WANT_FRAMEWORK_REV}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${CLOUD_CREATE}" '.description' "${WANT_DESC}"
fi

WANT_ENFORCEMENT_MODE="$(jq -r '.spec.cloudControlMetadata[0].enforcementMode // empty' "${SNAP}")"
mv_expect_jq create "cloud cloudControlMetadata[0].enforcementMode matches spec" \
  "${CLOUD_CREATE}" '.cloudControlMetadata[0].enforcementMode' "${WANT_ENFORCEMENT_MODE}"

mv_expect_jq create "cloud cloudControlMetadata[0].cloudControlDetails.name matches spec" \
  "${CLOUD_CREATE}" '.cloudControlMetadata[0].cloudControlDetails.name' "${EXPECTED_CONTROL_NAME}"

WANT_CC_REV="$(jq -r '.spec.cloudControlMetadata[0].cloudControlDetails.majorRevisionID // empty' "${SNAP}")"
if [[ -n "${WANT_CC_REV}" ]]; then
  mv_expect_jq create "cloud cloudControlMetadata[0].cloudControlDetails.majorRevisionId matches spec" \
    "${CLOUD_CREATE}" '(.cloudControlMetadata[0].cloudControlDetails.majorRevisionId | tostring)' "${WANT_CC_REV}"
fi

WANT_PARAM_NAME="$(jq -r '.spec.cloudControlMetadata[0].cloudControlDetails.parameters[0].name // empty' "${SNAP}")"
if [[ -n "${WANT_PARAM_NAME}" ]]; then
  mv_expect_jq create "cloud cloudControlMetadata[0].cloudControlDetails.parameters[0].name matches spec" \
    "${CLOUD_CREATE}" '.cloudControlMetadata[0].cloudControlDetails.parameters[0].name' "${WANT_PARAM_NAME}"
fi

WANT_PARAM_VAL="$(jq -r '.spec.cloudControlMetadata[0].cloudControlDetails.parameters[0].parameterValue.stringListValue.values[0] // empty' "${SNAP}")"
if [[ -n "${WANT_PARAM_VAL}" ]]; then
  mv_expect_jq create "cloud cloudControlMetadata[0].cloudControlDetails.parameters[0].parameterValue.stringListValue.values matches spec" \
    "${CLOUD_CREATE}" '.cloudControlMetadata[0].cloudControlDetails.parameters[0].parameterValue.stringListValue.values[0]' "${WANT_PARAM_VAL}"
fi

mv_expect_jq create "cloud deploymentState is READY" \
  "${CLOUD_CREATE}" '.deploymentState' "DEPLOYMENT_STATE_READY"

# Out-of-band tool: gcloud compliance-manager framework-deployments describe
mv_cli create gcloud-describe -- gcloud compliance-manager framework-deployments describe "${DEPLOYMENT_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returns matching deploymentState" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.deploymentState' "DEPLOYMENT_STATE_READY"
mv_expect_jq create "gcloud describe returns matching name" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_DEPLOYMENT_NAME}"

# Functional check: gcloud compliance-manager framework-deployments list includes the deployment
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud compliance-manager framework-deployments list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  mv_expect_jq create "functional check: list framework-deployments includes resource" \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
    "[.[]? | select(.name==\"${EXPECTED_DEPLOYMENT_NAME}\")] | length" 1
fi

# ---------------------------------------------------------------------------
# Update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" 180 2
  SNAP_UPDATE="$(mv_snapshot update CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}")"
  code="$(mv_rest update deployment GET "${DEPLOYMENT_URL}")"
  mv_expect_http update "REST GET framework deployment returns 200" 200 "${code}" "cloud/update-deployment.json"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (CloudSecurityComplianceFrameworkDeployment has no mutable spec fields and updating is not supported by KCC controller); update phase skipped"
fi

# ---------------------------------------------------------------------------
# Steady
# ---------------------------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
mv_snapshot steady CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" >/dev/null
GEN="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" -o jsonpath='{.metadata.generation}')"
OBS_GEN="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" -o jsonpath='{.status.observedGeneration}')"
READY_STATUS="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')"
if [[ "${READY_STATUS}" == "True" && "${GEN}" == "${OBS_GEN}" ]]; then
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" PASS \
    "k8s/steady-cloudsecuritycomplianceframeworkdeployment-${DEPLOYMENT_K8S}.json" "generation=${GEN} observedGeneration=${OBS_GEN}"
else
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" FAIL \
    "k8s/steady-cloudsecuritycomplianceframeworkdeployment-${DEPLOYMENT_K8S}.json" "Ready=${READY_STATUS} gen=${GEN} obs=${OBS_GEN}"
fi

# ---------------------------------------------------------------------------
# Delete
# ---------------------------------------------------------------------------
mv_delete delete CloudSecurityComplianceFrameworkDeployment "${DEPLOYMENT_K8S}"
mv_wait_http delete deployment-deleted "${DEPLOYMENT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if gcloud compliance-manager framework-deployments describe "${DEPLOYMENT_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json \
    >"${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt" 2>&1; then
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL \
      "cloud/delete-gcloud-describe-deleted.txt" "unexpectedly found after delete"
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS \
      "cloud/delete-gcloud-describe-deleted.txt" ""
  fi
fi

# Audit log write calls (org-scoped resources log to org log bucket)
AUDIT_LOG="${MV_RUN_DIR}/cloud/delete-audit.json"
gcloud logging read "protoPayload.serviceName=\"cloudsecuritycompliance.googleapis.com\" AND protoPayload.resourceName:\"frameworkDeployments/${DEPLOYMENT_ID}\"" \
  --project="${GCP_PROJECT_ID}" --format=json --limit=10 >"${AUDIT_LOG}" 2>/dev/null || echo "[]" >"${AUDIT_LOG}"
mv_record delete "audit log write calls on framework deployments" INFO "${AUDIT_LOG#"${MV_RUN_DIR}"/}" \
  "audit log query completed (org-scoped resource admin logs reside in organization log bucket)"

# ---------------------------------------------------------------------------
# Teardown: delete dependencies in reverse order
# ---------------------------------------------------------------------------
if [[ -n "${FRAMEWORK_K8S}" ]]; then
  mv_delete teardown CloudSecurityComplianceFramework "${FRAMEWORK_K8S}"
  mv_wait_http teardown framework-deleted "${FRAMEWORK_URL}" 404
fi

if [[ -n "${CONTROL_K8S}" ]]; then
  mv_delete teardown CloudSecurityComplianceCloudControl "${CONTROL_K8S}"
  mv_wait_http teardown control-deleted "${CONTROL_URL}" 404
fi

if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "found panic in manager log"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "clean manager log"
fi
