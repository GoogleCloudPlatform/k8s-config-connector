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

# Human-style validation of the DataMigrationMappingRule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/datamigrationmappingrule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the datamigrationmappingrule-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datamigration/v1alpha1/datamigrationmappingrule/datamigrationmappingrule-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init DataMigrationMappingRule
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

# Resource identifiers derived from fixture
CW_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
CW_K8S="${CW_K8S:-datamigrationmappingrule-maximal-dep-${MV_UNIQUE_ID}}"

RULE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
RULE_K8S="${RULE_K8S:-datamigrationmappingrule-maximal-${MV_UNIQUE_ID}}"

LOCATION="us-central1"
CW_URL="https://datamigration.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/conversionWorkspaces/${CW_K8S}"
RULE_URL="https://datamigration.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/conversionWorkspaces/${CW_K8S}/mappingRules/${RULE_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get datamigrationmappingrule "${RULE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataMigrationMappingRule "${RULE_K8S}" 300
    mv_kubectl get databasemigrationconversionworkspace "${CW_K8S}" >/dev/null 2>&1 && mv_delete cleanup DatabaseMigrationConversionWorkspace "${CW_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-mappingrule GET "${RULE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (mappingRule gone)" PASS cloud/cleanup-leakcheck-mappingrule.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (mappingRule gone)" FAIL cloud/cleanup-leakcheck-mappingrule.json \
      "could not verify (HTTP ${code}); check manually: curl ${RULE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (mappingRule gone)" FAIL cloud/cleanup-leakcheck-mappingrule.json \
      "HTTP ${code}; clean up manually: curl -X DELETE ${RULE_URL}"
  fi

  code="$(mv_rest cleanup leakcheck-conversionworkspace GET "${CW_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (conversionWorkspace gone)" PASS cloud/cleanup-leakcheck-conversionworkspace.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (conversionWorkspace gone)" FAIL cloud/cleanup-leakcheck-conversionworkspace.json \
      "could not verify (HTTP ${code}); check manually: curl ${CW_URL}"
  else
    mv_record cleanup "no leaked GCP resources (conversionWorkspace gone)" FAIL cloud/cleanup-leakcheck-conversionworkspace.json \
      "HTTP ${code}; clean up manually: curl -X DELETE ${CW_URL}"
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
mv_enable_apis setup datamigration.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DatabaseMigrationConversionWorkspace "${CW_K8S}" 300
  mv_wait_http deps conversionworkspace "${CW_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataMigrationMappingRule "${RULE_K8S}" 300
SNAP="$(mv_snapshot create DataMigrationMappingRule "${RULE_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"

if [[ -z "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
else
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
fi

RULE_URL="https://datamigration.googleapis.com/v1/${EXTERNAL_REF}"
mv_wait_http create mappingrule "${RULE_URL}" 200

# Verify spec fields on created GCP resource
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_STATE="$(jq -r '.spec.state // empty' "${SNAP}")"
WANT_RULE_SCOPE="$(jq -r '.spec.ruleScope // empty' "${SNAP}")"
WANT_RULE_ORDER="$(jq -r '.spec.ruleOrder // empty' "${SNAP}")"
WANT_ENTITIES="$(jq -r '[.spec.filter.entities[]?] | sort | join(",")' "${SNAP}")"
WANT_SINGLE_ENTITY_RENAME="$(jq -r '.spec.singleEntityRename.newName // empty' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-mappingrule.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_STATE}" ]]; then
  mv_expect_jq create "cloud state matches spec" "${MV_RUN_DIR}/cloud/create-mappingrule.json" '.state' "${WANT_STATE}"
fi
if [[ -n "${WANT_RULE_SCOPE}" ]]; then
  mv_expect_jq create "cloud ruleScope matches spec" "${MV_RUN_DIR}/cloud/create-mappingrule.json" '.ruleScope' "${WANT_RULE_SCOPE}"
fi
if [[ -n "${WANT_RULE_ORDER}" ]]; then
  mv_expect_jq create "cloud ruleOrder matches spec" "${MV_RUN_DIR}/cloud/create-mappingrule.json" '.ruleOrder | tonumber | tostring' "${WANT_RULE_ORDER}"
fi
if [[ -n "${WANT_ENTITIES}" ]]; then
  ACTUAL_ENTITIES="$(jq -r '[.filter.entities[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-mappingrule.json")"
  mv_expect_eq create "cloud filter.entities matches spec" "${WANT_ENTITIES}" "${ACTUAL_ENTITIES}" "${MV_RUN_DIR}/cloud/create-mappingrule.json"
fi
if [[ -n "${WANT_SINGLE_ENTITY_RENAME}" ]]; then
  mv_expect_jq create "cloud singleEntityRename.newName matches spec" "${MV_RUN_DIR}/cloud/create-mappingrule.json" '.singleEntityRename.newName' "${WANT_SINGLE_ENTITY_RENAME}"
fi

# Out-of-band CLI check
mv_cli create gcloud-list-mappingrules -- gcloud database-migration conversion-workspaces mapping-rules list \
  --conversion-workspace="${CW_K8S}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${RULE_K8S}" "${MV_RUN_DIR}/cloud/create-gcloud-list-mappingrules.txt"; then
  mv_record create "gcloud mapping-rules list includes rule" PASS cloud/create-gcloud-list-mappingrules.txt ""
else
  mv_record create "gcloud mapping-rules list includes rule" FAIL cloud/create-gcloud-list-mappingrules.txt "rule ID not found in list"
fi

# --- Phase: update -----------------------------------------------------------
# Cloud DMS MappingRule is immutable (no UpdateMappingRule API).
# If an update.yaml is provided, re-apply it (or re-apply create.yaml to test idempotent re-reconciliation).
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
else
  mv_apply update "${CREATE}"
fi
mv_wait_ready update DataMigrationMappingRule "${RULE_K8S}" 300

# --- Phase: steady -----------------------------------------------------------
mv_sleep steady "waiting for steady state" 20
mv_wait_ready steady DataMigrationMappingRule "${RULE_K8S}" 60

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataMigrationMappingRule "${RULE_K8S}" 300
mv_wait_http delete mappingrule "${RULE_URL}" 404
mv_expect_audit delete audit-mappingrule "mappingRules/${RULE_K8S}" "CreateMappingRule,DeleteMappingRule"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown DatabaseMigrationConversionWorkspace "${CW_K8S}" 300
  mv_wait_http teardown conversionworkspace "${CW_URL}" 404
fi
