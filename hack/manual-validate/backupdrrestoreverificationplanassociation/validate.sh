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

# Human-style validation of the BackupDRRestoreVerificationPlanAssociation controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/backupdrrestoreverificationplanassociation/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the backupdrrestoreverificationplanassociation-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing restore verification plan associations via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/backupdr/v1alpha1/backupdrrestoreverificationplanassociation/backupdrrestoreverificationplanassociation-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BackupDRRestoreVerificationPlanAssociation
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture so out-of-band checks never ask KCC
ASSOC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ASSOC_ID="${RESOURCE_ID:-${ASSOC_K8S}}"

PLAN_K8S="$( (grep -A 5 'kind:[[:space:]]*BackupDRRestoreVerificationPlan' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}') || true)"
RESOURCE_ID="$( (grep -A 10 'kind:[[:space:]]*BackupDRRestoreVerificationPlan' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}') || true)"
PLAN_ID="${RESOURCE_ID:-${PLAN_K8S}}"

TEMPLATE_K8S="$( (grep -A 5 'kind:[[:space:]]*BackupDRRestoreTemplate' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}') || true)"
RESOURCE_ID="$( (grep -A 10 'kind:[[:space:]]*BackupDRRestoreTemplate' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}') || true)"
TEMPLATE_ID="${RESOURCE_ID:-${TEMPLATE_K8S}}"

LOCATION="$( (grep -A 10 'kind:[[:space:]]*BackupDRRestoreVerificationPlan' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*location:[[:space:]]*' | awk '{print $2}') || true)"
LOCATION="${LOCATION:-us-central1}"

if [[ -z "${PLAN_K8S}" ]]; then
  PLAN_K8S="$(grep -A 5 'parentRef:' "${CREATE}" 2>/dev/null | grep -m1 'name:' | awk '{print $2}' || true)"
  if [[ -z "${PLAN_ID}" ]]; then
    PLAN_ID="${PLAN_K8S}"
  fi
fi
if [[ -z "${TEMPLATE_K8S}" ]]; then
  TEMPLATE_K8S="$(grep -A 5 'restoreTemplateRef:' "${CREATE}" 2>/dev/null | grep -m1 'name:' | awk '{print $2}' || true)"
  if [[ -z "${TEMPLATE_ID}" ]]; then
    TEMPLATE_ID="${TEMPLATE_K8S}"
  fi
fi

API_BASE="https://backupdr.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
PLAN_URL="${API_BASE}/${PARENT}/restoreVerificationPlans/${PLAN_ID}"
TEMPLATE_URL="${API_BASE}/${PARENT}/restoreTemplates/${TEMPLATE_ID}"
ASSOC_URL="${PLAN_URL}/associations/${ASSOC_ID}"
ASSOC_LIST_URL="${PLAN_URL}/associations"
EXPECTED_ASSOC_NAME="${PARENT}/restoreVerificationPlans/${PLAN_ID}/associations/${ASSOC_ID}"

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
    mv_kubectl get backupdrrestoreverificationplanassociation "${ASSOC_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}" 300
    if [[ -n "${TEMPLATE_K8S:-}" ]]; then
      mv_kubectl get backupdrrestoretemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
    fi
    if [[ -n "${PLAN_K8S:-}" ]]; then
      mv_kubectl get backupdrrestoreverificationplan "${PLAN_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-association GET "${ASSOC_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (restore verification plan association gone)" PASS cloud/cleanup-leakcheck-association.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (restore verification plan association gone)" FAIL cloud/cleanup-leakcheck-association.json \
      "could not verify (HTTP ${code}); check manually: gcloud backup-dr restore-verification-plan-associations describe ${ASSOC_ID} --restore-verification-plan=${PLAN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (restore verification plan association gone)" FAIL cloud/cleanup-leakcheck-association.json \
      "HTTP ${code}; clean up manually: gcloud backup-dr restore-verification-plan-associations delete ${ASSOC_ID} --restore-verification-plan=${PLAN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${TEMPLATE_URL:-}" && -n "${TEMPLATE_K8S:-}" ]]; then
    local tcode
    tcode="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
    if [[ "${tcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (restore template gone)" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
    elif [[ "${tcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (restore template gone)" FAIL cloud/cleanup-leakcheck-template.json \
        "could not verify (HTTP ${tcode}); check manually: gcloud backup-dr restore-templates describe ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (restore template gone)" FAIL cloud/cleanup-leakcheck-template.json \
        "HTTP ${tcode}; clean up manually: gcloud backup-dr restore-templates delete ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${PLAN_URL:-}" && -n "${PLAN_K8S:-}" ]]; then
    local pcode
    pcode="$(mv_rest cleanup leakcheck-plan GET "${PLAN_URL}")"
    if [[ "${pcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (restore verification plan gone)" PASS cloud/cleanup-leakcheck-plan.json "HTTP 404"
    elif [[ "${pcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (restore verification plan gone)" FAIL cloud/cleanup-leakcheck-plan.json \
        "could not verify (HTTP ${pcode}); check manually: gcloud backup-dr restore-verification-plans describe ${PLAN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (restore verification plan gone)" FAIL cloud/cleanup-leakcheck-plan.json \
        "HTTP ${pcode}; clean up manually: gcloud backup-dr restore-verification-plans delete ${PLAN_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup backupdr.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${PLAN_K8S:-}" ]]; then
    mv_wait_ready deps BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
    mv_wait_http deps dep-plan "${PLAN_URL}" 200
  fi
  if [[ -n "${TEMPLATE_K8S:-}" ]]; then
    mv_wait_ready deps BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
    mv_wait_http deps dep-template "${TEMPLATE_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}" 300
SNAP="$(mv_snapshot create BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_RESOURCE_TYPE="$(jq -r '.spec.resourceType // empty' "${SNAP}")"
WANT_SPEC_LABEL="$(jq -r '.spec.labels["test-label"] // empty' "${SNAP}")"
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"

mv_wait_http create association "${ASSOC_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches expected full resource name" "${MV_RUN_DIR}/cloud/create-association.json" '.name' "${EXPECTED_ASSOC_NAME}"

if [[ -n "${LOCATION}" ]]; then
  mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-association.json" '(.name | split("/")[3])' "${LOCATION}"
fi
if [[ -n "${PLAN_ID}" ]]; then
  mv_expect_jq create "cloud plan ID matches parentRef" "${MV_RUN_DIR}/cloud/create-association.json" '(.name | split("/")[5])' "${PLAN_ID}"
fi
if [[ -n "${WANT_RESOURCE_ID}" ]]; then
  mv_expect_jq create "cloud resource ID matches spec.resourceID" "${MV_RUN_DIR}/cloud/create-association.json" '(.name | split("/")[7])' "${WANT_RESOURCE_ID}"
else
  WANT_NAME="$(jq -r '.metadata.name' "${SNAP}")"
  mv_expect_jq create "cloud resource ID matches metadata.name default" "${MV_RUN_DIR}/cloud/create-association.json" '(.name | split("/")[7])' "${WANT_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-association.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_RESOURCE_TYPE}" ]]; then
  mv_expect_jq create "cloud resourceType matches spec" "${MV_RUN_DIR}/cloud/create-association.json" '.resourceType' "${WANT_RESOURCE_TYPE}"
fi
if [[ -n "${WANT_SPEC_LABEL}" ]]; then
  mv_expect_jq create "cloud test-label label matches spec.labels" "${MV_RUN_DIR}/cloud/create-association.json" '.labels["test-label"]' "${WANT_SPEC_LABEL}"
fi
if [[ -n "${TEMPLATE_ID}" ]]; then
  mv_expect_jq create "cloud restoreTemplate matches spec template ID" \
    "${MV_RUN_DIR}/cloud/create-association.json" \
    "(.restoreTemplate | endswith(\"/restoreTemplates/${TEMPLATE_ID}\") | tostring)" "true"
  ACTUAL_TEMPLATE="$(jq -r '.restoreTemplate // empty' "${MV_RUN_DIR}/cloud/create-association.json")"
  mv_record create "cloud restoreTemplate" INFO cloud/create-association.json "${ACTUAL_TEMPLATE}"
fi

STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-association.json")"
mv_record create "cloud state" INFO cloud/create-association.json "${STATE}"

# Out of band gcloud describe
mv_cli create gcloud-describe -- gcloud backup-dr restore-verification-plan-associations describe "${ASSOC_ID}" \
  --restore-verification-plan="${PLAN_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_ASSOC_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_RESOURCE_TYPE}" ]]; then
  mv_expect_jq create "gcloud describe resourceType matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.resourceType' "${WANT_RESOURCE_TYPE}"
fi

# Functional check: ListRestoreVerificationPlanAssociations via REST and gcloud
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud backup-dr restore-verification-plan-associations list \
    --restore-verification-plan="${PLAN_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_ASSOC_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created association" PASS cloud/create-gcloud-list.json "found ${ASSOC_ID} in list"
  else
    mv_record create "gcloud list includes created association" FAIL cloud/create-gcloud-list.json "association ${ASSOC_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${ASSOC_LIST_URL}")"
  mv_expect_http create "REST GET list associations returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_ASSOC_NAME}" '[.restoreVerificationPlanAssociations[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list associations contains created association" "${EXPECTED_ASSOC_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}" 300
  SNAP="$(mv_snapshot update BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "BackupDRRestoreVerificationPlanAssociation is immutable in GCP; update manifest verifies steady state reconciliation"
  mv_wait_http update association "${ASSOC_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "BackupDRRestoreVerificationPlanAssociation is immutable in GCP (there is no UpdateRestoreVerificationPlanAssociation RPC); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BackupDRRestoreVerificationPlanAssociation "${ASSOC_K8S}" 300
mv_wait_http delete association-gone "${ASSOC_URL}" 404

mv_expect_audit delete audit-association "associations/${ASSOC_ID}" \
  "CreateRestoreVerificationPlanAssociation,DeleteRestoreVerificationPlanAssociation"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud backup-dr restore-verification-plan-associations list \
    --restore-verification-plan="${PLAN_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_ASSOC_NAME}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "association removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "association removed from gcloud list" FAIL cloud/delete-gcloud-list.json "association still listed in gcloud output"
  fi

  LIST_CODE="$(mv_rest delete rest-list-after-delete GET "${ASSOC_LIST_URL}")"
  mv_expect_http delete "REST GET list associations returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-rest-list-after-delete.json"
  FOUND_DELETED="$(jq -r --arg name "${EXPECTED_ASSOC_NAME}" '[.restoreVerificationPlanAssociations[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list-after-delete.json")"
  mv_expect_eq delete "REST list associations no longer contains deleted association" "" "${FOUND_DELETED}" cloud/delete-rest-list-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  if [[ -n "${TEMPLATE_K8S:-}" ]]; then
    mv_delete teardown BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
    mv_wait_http teardown template-gone "${TEMPLATE_URL}" 404
  fi
  if [[ -n "${PLAN_K8S:-}" ]]; then
    mv_delete teardown BackupDRRestoreVerificationPlan "${PLAN_K8S}" 300
    mv_wait_http teardown plan-gone "${PLAN_URL}" 404
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
