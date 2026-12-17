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

# Human-style validation of the CloudSecurityComplianceCloudControl controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudsecuritycompliancecloudcontrol/validate.sh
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

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudsecuritycompliance/v1alpha1/cloudsecuritycompliancecloudcontrol/cloudsecuritycompliancecloudcontrol-basic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudSecurityComplianceCloudControl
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
CONTROL_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'global')")"
CONTROL_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

EXPECTED_CONTROL_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/cloudControls/${CONTROL_ID}"
CONTROL_URL="https://cloudsecuritycompliance.googleapis.com/v1/${EXPECTED_CONTROL_NAME}"

# Helper to strip mv_cli command, exit_code lines, and gcloud info lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudsecuritycompliancecloudcontrol "${CONTROL_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 300
  fi

  # Direct GCP delete fallback if KCC failed or leaked
  local ccode
  ccode="$(mv_rest cleanup leakcheck-control GET "${CONTROL_URL}")"
  if [[ "${ccode}" == "200" ]]; then
    mv_log "cleanup: cloud control still exists in GCP, deleting directly via gcloud"
    gcloud compliance-manager cloud-controls delete "${CONTROL_ID}" \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --quiet || true
    sleep 5
    ccode="$(mv_rest cleanup leakcheck-control-post GET "${CONTROL_URL}")"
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
# Every API the controller and out-of-band checks call.
# ---------------------------------------------------------------------------
mv_enable_apis setup cloudsecuritycompliance.googleapis.com logging.googleapis.com
mv_up

# ---------------------------------------------------------------------------
# Phase: dependencies
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# ---------------------------------------------------------------------------
# Phase: create
# ---------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 300
SNAP="$(mv_snapshot create CloudSecurityComplianceCloudControl "${CONTROL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create control "${CONTROL_URL}" 200

# Verify applied spec fields against live cloud state
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.description' "${WANT_DESCRIPTION}"
fi

WANT_SEVERITY="$(jq -r '.spec.severity // empty' "${SNAP}")"
if [[ -n "${WANT_SEVERITY}" ]]; then
  mv_expect_jq create "cloud severity matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.severity' "${WANT_SEVERITY}"
fi

WANT_RULE_DESC="$(jq -r '.spec.rules[0].description // empty' "${SNAP}")"
if [[ -n "${WANT_RULE_DESC}" ]]; then
  mv_expect_jq create "cloud rules[0].description matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.rules[0].description' "${WANT_RULE_DESC}"
fi

WANT_RULE_ACTION="$(jq -r '.spec.rules[0].ruleActionTypes[0] // empty' "${SNAP}")"
if [[ -n "${WANT_RULE_ACTION}" ]]; then
  mv_expect_jq create "cloud rules[0].ruleActionTypes matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.rules[0].ruleActionTypes[0]' "${WANT_RULE_ACTION}"
fi

WANT_RULE_EXPR="$(jq -r '.spec.rules[0].celExpression.expression // empty' "${SNAP}")"
if [[ -n "${WANT_RULE_EXPR}" ]]; then
  mv_expect_jq create "cloud rules[0].celExpression.expression matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.rules[0].celExpression.expression' "${WANT_RULE_EXPR}"
fi

WANT_RULE_RES_VAL="$(jq -r '.spec.rules[0].celExpression.resourceTypesValues.values[0] // empty' "${SNAP}")"
if [[ -n "${WANT_RULE_RES_VAL}" ]]; then
  mv_expect_jq create "cloud rules[0].celExpression.resourceTypesValues.values matches spec" "${MV_RUN_DIR}/cloud/create-control.json" '.rules[0].celExpression.resourceTypesValues.values[0]' "${WANT_RULE_RES_VAL}"
fi

mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-control.json" '.name' "${EXPECTED_CONTROL_NAME}"
mv_expect_jq create "cloud majorRevisionId is 1 on create" "${MV_RUN_DIR}/cloud/create-control.json" '(.majorRevisionId | tostring)' "1"
mv_expect_jq create "cloud findingCategory server-defaulted to displayName" "${MV_RUN_DIR}/cloud/create-control.json" '.findingCategory' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "cloud supportedCloudProviders server-defaulted to GCP" "${MV_RUN_DIR}/cloud/create-control.json" '.supportedCloudProviders[0]' "GCP"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud compliance-manager cloud-controls describe "${CONTROL_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returns matching displayName" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "gcloud describe returns matching name" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_CONTROL_NAME}"

# Functional check: gcloud list includes the created control
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud compliance-manager cloud-controls list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --filter="name:${EXPECTED_CONTROL_NAME}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  mv_expect_jq create "functional check: list cloud-controls includes created control" \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
    "[.[]? | select(.name==\"${EXPECTED_CONTROL_NAME}\")] | length" 1
fi

# ---------------------------------------------------------------------------
# Phase: update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 300
  SNAP_UPD="$(mv_snapshot update CloudSecurityComplianceCloudControl "${CONTROL_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update control "${CONTROL_URL}" 200

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-control.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi

  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-control.json" '.description' "${WANT_UPD_DESCRIPTION}"
  fi

  WANT_UPD_SEVERITY="$(jq -r '.spec.severity // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_SEVERITY}" ]]; then
    mv_expect_jq update "cloud severity updated to new spec" "${MV_RUN_DIR}/cloud/update-control.json" '.severity' "${WANT_UPD_SEVERITY}"
  fi

  WANT_UPD_RULE_DESC="$(jq -r '.spec.rules[0].description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_RULE_DESC}" ]]; then
    mv_expect_jq update "cloud rules[0].description updated to new spec" "${MV_RUN_DIR}/cloud/update-control.json" '.rules[0].description' "${WANT_UPD_RULE_DESC}"
  fi

  # Verification of the PR #18568 fix:
  # GCP increments majorRevisionId to 2 on update and preserves server-defaulted findingCategory and supportedCloudProviders
  mv_expect_jq update "cloud majorRevisionId incremented to 2 on update" "${MV_RUN_DIR}/cloud/update-control.json" '(.majorRevisionId | tostring)' "2"
  mv_expect_jq update "cloud supportedCloudProviders preserved across update" "${MV_RUN_DIR}/cloud/update-control.json" '.supportedCloudProviders[0]' "GCP"

  # Out of band gcloud describe after update
  mv_cli update gcloud-describe -- gcloud compliance-manager cloud-controls describe "${CONTROL_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "gcloud describe reflects updated displayName" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UPD_SEVERITY}" ]]; then
    mv_expect_jq update "gcloud describe reflects updated severity" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.severity' "${WANT_UPD_SEVERITY}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-list -- gcloud compliance-manager cloud-controls list \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --filter="name:${EXPECTED_CONTROL_NAME}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list.json"
    mv_expect_jq update "functional check: list cloud-controls reflects updated displayName" \
      "${MV_RUN_DIR}/cloud/update-gcloud-list.json" \
      "[.[]? | select(.name==\"${EXPECTED_CONTROL_NAME}\")][0].displayName" "${WANT_UPD_DISPLAY_NAME}"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# ---------------------------------------------------------------------------
# Phase: steady state (no spurious writes after Ready)
# ---------------------------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
mv_snapshot steady CloudSecurityComplianceCloudControl "${CONTROL_K8S}" >/dev/null
GEN="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceCloudControl "${CONTROL_K8S}" -o jsonpath='{.metadata.generation}')"
OBS_GEN="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceCloudControl "${CONTROL_K8S}" -o jsonpath='{.status.observedGeneration}')"
READY_STATUS="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceCloudControl "${CONTROL_K8S}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')"
if [[ "${READY_STATUS}" == "True" && "${GEN}" == "${OBS_GEN}" ]]; then
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" PASS \
    "k8s/steady-cloudsecuritycompliancecloudcontrol-${CONTROL_K8S}.json" "generation=${GEN} observedGeneration=${OBS_GEN}"
else
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" FAIL \
    "k8s/steady-cloudsecuritycompliancecloudcontrol-${CONTROL_K8S}.json" "Ready=${READY_STATUS} gen=${GEN} obs=${OBS_GEN}"
fi

# ---------------------------------------------------------------------------
# Phase: delete
# ---------------------------------------------------------------------------
mv_delete delete CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 300
mv_wait_http delete control-deleted "${CONTROL_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if gcloud compliance-manager cloud-controls describe "${CONTROL_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json \
    >"${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt" 2>&1; then
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL \
      "cloud/delete-gcloud-describe-deleted.txt" "unexpectedly found after delete"
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS \
      "cloud/delete-gcloud-describe-deleted.txt" ""
  fi

  mv_cli delete gcloud-list-deleted -- gcloud compliance-manager cloud-controls list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --filter="name:${EXPECTED_CONTROL_NAME}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-deleted.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-deleted.json"
  mv_expect_jq delete "functional check: list cloud-controls does not contain deleted control" \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list-deleted.json" \
    "[.[]? | select(.name==\"${EXPECTED_CONTROL_NAME}\")] | length" 0
fi

# Audit log write calls (org-scoped resources log to org log bucket)
AUDIT_LOG="${MV_RUN_DIR}/cloud/delete-audit.json"
gcloud logging read "protoPayload.serviceName=\"cloudsecuritycompliance.googleapis.com\" AND protoPayload.resourceName:\"cloudControls/${CONTROL_ID}\"" \
  --project="${GCP_PROJECT_ID}" --format=json --limit=10 >"${AUDIT_LOG}" 2>/dev/null || echo "[]" >"${AUDIT_LOG}"
mv_record delete "audit log write calls on cloud controls" INFO "${AUDIT_LOG#"${MV_RUN_DIR}"/}" \
  "audit log query completed (org-scoped resource admin logs reside in organization log bucket)"

# ---------------------------------------------------------------------------
# Phase: teardown
# ---------------------------------------------------------------------------
if grep -i 'panic:\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "$(grep -m1 -i 'panic:\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "clean manager log"
fi
