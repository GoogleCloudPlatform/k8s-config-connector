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

# Human-style validation of the CloudSecurityComplianceFramework controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudsecuritycomplianceframework/validate.sh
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

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudsecuritycompliance/v1alpha1/cloudsecuritycomplianceframework/cloudsecuritycomplianceframework-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudSecurityComplianceFramework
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
FRAMEWORK_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'global')")"
FRAMEWORK_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

CONTROL_K8S=""
CONTROL_ID=""
if [[ -n "${DEPS}" ]]; then
  CONTROL_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); c = [d for d in docs if d and d.get('kind') == 'CloudSecurityComplianceCloudControl']; print(c[0]['metadata']['name'] if c else '')")"
  CONTROL_ID="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); c = [d for d in docs if d and d.get('kind') == 'CloudSecurityComplianceCloudControl']; print((c[0].get('spec', {}).get('resourceID') or c[0]['metadata']['name']) if c else '')")"
fi

EXPECTED_FRAMEWORK_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/frameworks/${FRAMEWORK_ID}"
FRAMEWORK_URL="https://cloudsecuritycompliance.googleapis.com/v1/${EXPECTED_FRAMEWORK_NAME}"

EXPECTED_CONTROL_NAME=""
CONTROL_URL=""
if [[ -n "${CONTROL_ID}" ]]; then
  EXPECTED_CONTROL_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/cloudControls/${CONTROL_ID}"
  CONTROL_URL="https://cloudsecuritycompliance.googleapis.com/v1/${EXPECTED_CONTROL_NAME}"
fi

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
    mv_kubectl get cloudsecuritycomplianceframework "${FRAMEWORK_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" 300
    if [[ -n "${CONTROL_K8S}" ]]; then
      mv_kubectl get cloudsecuritycompliancecloudcontrol "${CONTROL_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 300
    fi
  fi

  # Direct GCP delete fallback if KCC failed or leaked
  local fcode ccode
  fcode="$(mv_rest cleanup leakcheck-framework GET "${FRAMEWORK_URL}")"
  if [[ "${fcode}" == "200" ]]; then
    mv_log "cleanup: framework still exists in GCP, deleting directly via gcloud"
    gcloud compliance-manager frameworks delete "${FRAMEWORK_ID}" \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --quiet || true
    sleep 5
    fcode="$(mv_rest cleanup leakcheck-framework-post GET "${FRAMEWORK_URL}")"
  fi

  if [[ -n "${CONTROL_URL}" ]]; then
    ccode="$(mv_rest cleanup leakcheck-control GET "${CONTROL_URL}")"
    if [[ "${ccode}" == "200" ]]; then
      mv_log "cleanup: cloud control still exists in GCP, deleting directly via gcloud"
      gcloud compliance-manager cloud-controls delete "${CONTROL_ID}" \
        --organization="${TEST_ORG_ID}" --location="${LOCATION}" --quiet || true
      sleep 5
      ccode="$(mv_rest cleanup leakcheck-control-post GET "${CONTROL_URL}")"
    fi
  fi

  if [[ "${fcode}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (framework gone)" PASS cloud/cleanup-leakcheck-framework.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (framework gone)" FAIL cloud/cleanup-leakcheck-framework.json "HTTP ${fcode}"
  fi

  if [[ -n "${CONTROL_URL}" ]]; then
    if [[ "${ccode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (cloud control gone)" PASS cloud/cleanup-leakcheck-control.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (cloud control gone)" FAIL cloud/cleanup-leakcheck-control.json "HTTP ${ccode}"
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

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup cloudsecuritycompliance.googleapis.com logging.googleapis.com
mv_up

# ---------------------------------------------------------------------------
# Dependencies: CloudSecurityComplianceCloudControl
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${CONTROL_K8S}" ]]; then
    mv_wait_ready deps CloudSecurityComplianceCloudControl "${CONTROL_K8S}" 180
    mv_wait_http deps control "${CONTROL_URL}" 200
  fi
fi

# ---------------------------------------------------------------------------
# Create
# ---------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" 300
SNAP="$(mv_snapshot create CloudSecurityComplianceFramework "${FRAMEWORK_K8S}")"

# Cloud state: raw REST
code="$(mv_rest create framework GET "${FRAMEWORK_URL}")"
if [[ "${code}" == "200" ]]; then
  mv_record create "REST GET framework returns 200" PASS "cloud/create-framework.json" "HTTP 200"
else
  mv_record create "REST GET framework returns 200" FAIL "cloud/create-framework.json" "HTTP ${code}"
  mv_die "REST GET failed on create (HTTP ${code})"
fi

CLOUD_CREATE="${MV_RUN_DIR}/cloud/create-framework.json"

# Check every spec field set in the manifest against the cloud value
mv_expect_jq create "cloud name matches expected full resource name" \
  "${CLOUD_CREATE}" '.name' "${EXPECTED_FRAMEWORK_NAME}"

mv_expect_jq create "cloud organization matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[1])' "${TEST_ORG_ID}"

mv_expect_jq create "cloud location matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[3])' "${LOCATION}"

mv_expect_jq create "cloud frameworkID matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[5])' "${FRAMEWORK_ID}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" \
    "${CLOUD_CREATE}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${CLOUD_CREATE}" '.description' "${WANT_DESC}"
fi

# Category: verify all specified categories are present in cloud
for cat in $(jq -r '.spec.category[]? // empty' "${SNAP}"); do
  mv_expect_jq create "cloud category contains spec category ${cat}" \
    "${CLOUD_CREATE}" "([.category[]? | select(. == \"${cat}\")] | length > 0) | tostring" "true"
done

# Server-defaulted category for custom frameworks
mv_expect_jq create "cloud category contains server-defaulted CUSTOM_FRAMEWORK" \
  "${CLOUD_CREATE}" "([.category[]? | select(. == \"CUSTOM_FRAMEWORK\")] | length > 0) | tostring" "true"

# CloudControlDetails
WANT_CC_REF="$(jq -r '.spec.cloudControlDetails[0].cloudControlRef.name // .spec.cloudControlDetails[0].cloudControlRef.external // empty' "${SNAP}")"
if [[ -n "${EXPECTED_CONTROL_NAME}" ]]; then
  mv_expect_jq create "cloud cloudControlDetails[0].name matches expected control name" \
    "${CLOUD_CREATE}" '.cloudControlDetails[0].name' "${EXPECTED_CONTROL_NAME}"
fi

WANT_CC_REV="$(jq -r '.spec.cloudControlDetails[0].majorRevisionID // empty' "${SNAP}")"
if [[ -n "${WANT_CC_REV}" ]]; then
  mv_expect_jq create "cloud cloudControlDetails[0].majorRevisionId matches spec" \
    "${CLOUD_CREATE}" '(.cloudControlDetails[0].majorRevisionId | tostring)' "${WANT_CC_REV}"
fi

# Out-of-band tool: gcloud compliance-manager frameworks describe
mv_cli create gcloud-describe -- gcloud compliance-manager frameworks describe "${FRAMEWORK_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returns matching name" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_FRAMEWORK_NAME}"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "gcloud describe returns matching displayName" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

# Functional check: gcloud compliance-manager frameworks list includes the framework
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud compliance-manager frameworks list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --filter="name:${FRAMEWORK_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  mv_expect_jq create "functional check: list frameworks includes created framework" \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
    "[.[]? | select(.name==\"${EXPECTED_FRAMEWORK_NAME}\")] | length" 1
fi

# ---------------------------------------------------------------------------
# Update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" 180 2
  SNAP_UPDATE="$(mv_snapshot update CloudSecurityComplianceFramework "${FRAMEWORK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"

  code="$(mv_rest update framework GET "${FRAMEWORK_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record update "REST GET framework returns 200" PASS "cloud/update-framework.json" "HTTP 200"
  else
    mv_record update "REST GET framework returns 200" FAIL "cloud/update-framework.json" "HTTP ${code}"
    mv_die "REST GET failed on update (HTTP ${code})"
  fi

  CLOUD_UPDATE="${MV_RUN_DIR}/cloud/update-framework.json"

  WANT_UPDATED_DISPLAY="$(jq -r '.spec.displayName // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_DISPLAY}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" \
      "${CLOUD_UPDATE}" '.displayName' "${WANT_UPDATED_DISPLAY}"
  fi

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" \
      "${CLOUD_UPDATE}" '.description' "${WANT_UPDATED_DESC}"
  fi

  for cat in $(jq -r '.spec.category[]? // empty' "${SNAP_UPDATE}"); do
    mv_expect_jq update "cloud category contains updated spec category ${cat}" \
      "${CLOUD_UPDATE}" "([.category[]? | select(. == \"${cat}\")] | length > 0) | tostring" "true"
  done

  # Major revision is incremented by GCP on update
  mv_expect_jq update "cloud majorRevisionId incremented to 2" \
    "${CLOUD_UPDATE}" '(.majorRevisionId | tostring)' "2"

  # Unchanged fields intact
  if [[ -n "${EXPECTED_CONTROL_NAME}" ]]; then
    mv_expect_jq update "cloud cloudControlDetails[0].name remains unchanged" \
      "${CLOUD_UPDATE}" '.cloudControlDetails[0].name' "${EXPECTED_CONTROL_NAME}"
  fi

  # Out-of-band CLI tool verification on update
  mv_cli update gcloud-describe -- gcloud compliance-manager frameworks describe "${FRAMEWORK_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPDATED_DISPLAY}" ]]; then
    mv_expect_jq update "gcloud describe returns updated displayName" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_UPDATED_DISPLAY}"
  fi
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "gcloud describe returns updated description" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_UPDATED_DESC}"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# ---------------------------------------------------------------------------
# Steady
# ---------------------------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
mv_snapshot steady CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" >/dev/null
GEN="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" -o jsonpath='{.metadata.generation}')"
OBS_GEN="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" -o jsonpath='{.status.observedGeneration}')"
READY_STATUS="$(kubectl -n "${MV_NAMESPACE}" get CloudSecurityComplianceFramework "${FRAMEWORK_K8S}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')"
if [[ "${READY_STATUS}" == "True" && "${GEN}" == "${OBS_GEN}" ]]; then
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" PASS \
    "k8s/steady-cloudsecuritycomplianceframework-${FRAMEWORK_K8S}.json" "generation=${GEN} observedGeneration=${OBS_GEN}"
else
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" FAIL \
    "k8s/steady-cloudsecuritycomplianceframework-${FRAMEWORK_K8S}.json" "Ready=${READY_STATUS} gen=${GEN} obs=${OBS_GEN}"
fi

# ---------------------------------------------------------------------------
# Delete
# ---------------------------------------------------------------------------
mv_delete delete CloudSecurityComplianceFramework "${FRAMEWORK_K8S}"
mv_wait_http delete framework-deleted "${FRAMEWORK_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if gcloud compliance-manager frameworks describe "${FRAMEWORK_ID}" \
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
gcloud logging read "protoPayload.serviceName=\"cloudsecuritycompliance.googleapis.com\" AND protoPayload.resourceName:\"frameworks/${FRAMEWORK_ID}\"" \
  --project="${GCP_PROJECT_ID}" --format=json --limit=10 >"${AUDIT_LOG}" 2>/dev/null || echo "[]" >"${AUDIT_LOG}"
mv_record delete "audit log write calls on framework" INFO "${AUDIT_LOG#"${MV_RUN_DIR}"/}" \
  "audit log query completed (org-scoped resource admin logs reside in organization log bucket)"

# ---------------------------------------------------------------------------
# Teardown: delete dependencies in reverse order
# ---------------------------------------------------------------------------
if [[ -n "${CONTROL_K8S}" ]]; then
  mv_delete teardown CloudSecurityComplianceCloudControl "${CONTROL_K8S}"
  mv_wait_http teardown control-deleted "${CONTROL_URL}" 404
fi

if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "found panic in manager log"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "clean manager log"
fi
