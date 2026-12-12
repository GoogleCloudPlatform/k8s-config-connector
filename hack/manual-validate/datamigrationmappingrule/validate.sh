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
#                    (default: fixtures/mappingrule)
#   FUNCTIONAL=0     skip functional checks (gcloud list and REST list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datamigration/v1alpha1/datamigrationmappingrule/datamigrationmappingrule-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/mappingrule"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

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
RULE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
RULE_ID="${RESOURCE_ID:-${RULE_K8S}}"

CW_K8S="$(grep -E '^[[:space:]]*name:[[:space:]]*databasemigrationconversionworkspace-' "${DEPS}" 2>/dev/null | head -1 | awk '{print $2}' || true)"
CW_RESOURCE_ID="$(grep -A 10 '^[[:space:]]*name:[[:space:]]*databasemigrationconversionworkspace-' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
CW_ID="${CW_RESOURCE_ID:-${CW_K8S}}"

LOCATION="$(grep -A 5 '^[[:space:]]*name:[[:space:]]*databasemigrationconversionworkspace-' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*location:[[:space:]]*' | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

DMS_BASE="https://datamigration.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CW_URL="${DMS_BASE}/conversionWorkspaces/${CW_ID}"
RULE_BASE="${CW_URL}/mappingRules"
RULE_URL="${RULE_BASE}/${RULE_ID}"
EXPECTED_RULE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/conversionWorkspaces/${CW_ID}/mappingRules/${RULE_ID}"
EXPECTED_CW_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/conversionWorkspaces/${CW_ID}"

# Helper to convert mv_cli output to pure JSON for jq
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get datamigrationmappingrule "${RULE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DataMigrationMappingRule "${RULE_K8S}" 300
    if [[ -n "${CW_K8S}" ]]; then
      mv_kubectl get databasemigrationconversionworkspace "${CW_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup DatabaseMigrationConversionWorkspace "${CW_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-rule GET "${RULE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (mappingRule gone)" PASS cloud/cleanup-leakcheck-rule.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (mappingRule gone)" FAIL cloud/cleanup-leakcheck-rule.json \
      "could not verify (HTTP ${code}); check manually: curl -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' ${RULE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (mappingRule gone)" FAIL cloud/cleanup-leakcheck-rule.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' ${RULE_URL}"
  fi

  if [[ -n "${CW_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-cw GET "${CW_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (conversionWorkspace gone)" PASS cloud/cleanup-leakcheck-cw.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (conversionWorkspace gone)" FAIL cloud/cleanup-leakcheck-cw.json \
        "could not verify (HTTP ${code}); check manually: gcloud database-migration conversion-workspaces describe ${CW_ID} --region=${LOCATION}"
    else
      mv_record cleanup "no leaked GCP resources (conversionWorkspace gone)" FAIL cloud/cleanup-leakcheck-cw.json \
        "HTTP ${code}; clean up manually: gcloud database-migration conversion-workspaces delete ${CW_ID} --region=${LOCATION} --quiet"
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
mv_enable_apis setup datamigration.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DatabaseMigrationConversionWorkspace "${CW_K8S}" 300
  mv_wait_http deps cw "${CW_URL}" 200
  mv_cli deps gcloud-describe-cw -- gcloud database-migration conversion-workspaces describe "${CW_ID}" --region="${LOCATION}" --format=json || true
  mv_expect_jq deps "cloud conversionWorkspace matches expected name" "${MV_RUN_DIR}/cloud/deps-cw.json" '.name' "${EXPECTED_CW_NAME}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataMigrationMappingRule "${RULE_K8S}" 300
SNAP="$(mv_snapshot create DataMigrationMappingRule "${RULE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_RULE_ORDER="$(jq -r '.spec.ruleOrder // empty' "${SNAP}")"
WANT_RULE_SCOPE="$(jq -r '.spec.ruleScope // empty' "${SNAP}")"
WANT_STATE="$(jq -r '.spec.state // empty' "${SNAP}")"
WANT_FILTER_PREFIX="$(jq -r '.spec.filter.entityNamePrefix // empty' "${SNAP}")"
WANT_FILTER_ENTITIES="$(jq -r '[.spec.filter.entities[]?] | sort | join(",")' "${SNAP}")"
WANT_RENAME="$(jq -r '.spec.singleEntityRename.newName // empty' "${SNAP}")"

mv_wait_http create rule "${RULE_URL}" 200

# GCP DMS omits .name in GET /mappingRules/{id} responses; resource identity and hierarchy
# are proven by the REST GET 200 at ${RULE_URL} under ${EXPECTED_CW_NAME}.
GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-rule.json")"
if [[ -n "${GOT_NAME}" ]]; then
  mv_expect_eq create "cloud mapping rule name matches expected" "${EXPECTED_RULE_NAME}" "${GOT_NAME}" cloud/create-rule.json
  IS_CHILD="$(jq -r --arg prefix "${EXPECTED_CW_NAME}/mappingRules/" '.name | startswith($prefix) | tostring' "${MV_RUN_DIR}/cloud/create-rule.json")"
  mv_expect_eq create "cloud mapping rule is nested under parent conversion workspace" "true" "${IS_CHILD}" cloud/create-rule.json
else
  mv_record create "cloud mapping rule resource path" PASS cloud/create-rule.json \
    "verified via REST GET 200 at ${RULE_URL} under parent ${EXPECTED_CW_NAME}"
fi

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-rule.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

if [[ -n "${WANT_RULE_ORDER}" ]]; then
  mv_expect_jq create "cloud ruleOrder matches spec" "${MV_RUN_DIR}/cloud/create-rule.json" '(.ruleOrder | tostring)' "${WANT_RULE_ORDER}"
fi

if [[ -n "${WANT_RULE_SCOPE}" ]]; then
  # GCP REST returns either DATABASE_ENTITY_TYPE_SCHEMA or SCHEMA
  GOT_SCOPE="$(jq -r '.ruleScope // empty' "${MV_RUN_DIR}/cloud/create-rule.json")"
  if [[ "${GOT_SCOPE}" == "${WANT_RULE_SCOPE}" || "DATABASE_ENTITY_TYPE_${GOT_SCOPE}" == "${WANT_RULE_SCOPE}" || "${GOT_SCOPE}" == "DATABASE_ENTITY_TYPE_${WANT_RULE_SCOPE}" ]]; then
    mv_record create "cloud ruleScope matches spec" PASS cloud/create-rule.json "${GOT_SCOPE}"
  else
    mv_record create "cloud ruleScope matches spec" FAIL cloud/create-rule.json "expected ${WANT_RULE_SCOPE}, got ${GOT_SCOPE}"
  fi
fi

if [[ -n "${WANT_FILTER_PREFIX}" ]]; then
  mv_expect_jq create "cloud filter entityNamePrefix matches spec" "${MV_RUN_DIR}/cloud/create-rule.json" '.filter.entityNamePrefix' "${WANT_FILTER_PREFIX}"
fi

if [[ -n "${WANT_FILTER_ENTITIES}" ]]; then
  GOT_FILTER_ENTITIES="$(jq -r '[.filter.entities[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-rule.json")"
  mv_expect_eq create "cloud filter entities match spec" "${WANT_FILTER_ENTITIES}" "${GOT_FILTER_ENTITIES}" cloud/create-rule.json
fi

if [[ -n "${WANT_RENAME}" ]]; then
  mv_expect_jq create "cloud singleEntityRename newName matches spec" "${MV_RUN_DIR}/cloud/create-rule.json" '.singleEntityRename.newName' "${WANT_RENAME}"
fi

if [[ -n "${WANT_STATE}" ]]; then
  # GCP REST returns either STATE_ENABLED or ENABLED
  GOT_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-rule.json")"
  if [[ "${GOT_STATE}" == "${WANT_STATE}" || "STATE_${GOT_STATE}" == "${WANT_STATE}" || "${GOT_STATE}" == "STATE_${WANT_STATE}" ]]; then
    mv_record create "cloud state matches spec" PASS cloud/create-rule.json "${GOT_STATE}"
  else
    mv_record create "cloud state matches spec" FAIL cloud/create-rule.json "expected ${WANT_STATE}, got ${GOT_STATE}"
  fi
fi

# Verify generated revision ID in GCP
mv_record create "revisionId generated in cloud response" INFO cloud/create-rule.json \
  "revisionId=$(jq -r '.revisionId // "<none>"' "${MV_RUN_DIR}/cloud/create-rule.json") revisionCreateTime=$(jq -r '.revisionCreateTime // "<none>"' "${MV_RUN_DIR}/cloud/create-rule.json")"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud database-migration conversion-workspaces mapping-rules list
  mv_cli create gcloud-ls-mapping-rules -- gcloud database-migration conversion-workspaces mapping-rules list \
    --conversion-workspace="${CW_ID}" --region="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-ls-mapping-rules.txt" "${MV_RUN_DIR}/cloud/create-gcloud-ls-mapping-rules.json"
  FOUND_CLI="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.[]? | select(.displayName==$dn)][0].displayName // empty' "${MV_RUN_DIR}/cloud/create-gcloud-ls-mapping-rules.json")"
  mv_expect_eq create "gcloud mapping-rules list contains created rule" "${WANT_DISPLAY_NAME}" "${FOUND_CLI}" cloud/create-gcloud-ls-mapping-rules.json

  # Functional check 2: REST list on parent conversion workspace mappingRules collection
  LIST_CODE="$(mv_rest create rest-list GET "${RULE_BASE}")"
  mv_expect_http create "REST GET list mappingRules returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_REST="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.mappingRules[]? | select(.displayName==$dn)][0].displayName // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list mappingRules contains created rule" "${WANT_DISPLAY_NAME}" "${FOUND_REST}" cloud/create-rest-list.json
fi

# --- Phase: update (DataMigrationMappingRule is immutable in GCP API) --------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataMigrationMappingRule "${RULE_K8S}" 300
  SNAP="$(mv_snapshot update DataMigrationMappingRule "${RULE_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "DataMigrationMappingRule has no Update/Patch RPC in GCP API; update manifest verifies steady state reconciliation"

  mv_wait_http update rule "${RULE_URL}" 200
  GOT_UPDATE_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/update-rule.json")"
  if [[ -n "${GOT_UPDATE_NAME}" ]]; then
    mv_expect_eq update "cloud mapping rule name still matches" "${EXPECTED_RULE_NAME}" "${GOT_UPDATE_NAME}" cloud/update-rule.json
  fi
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName remains unchanged" "${MV_RUN_DIR}/cloud/update-rule.json" '.displayName' "${WANT_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_RENAME}" ]]; then
    mv_expect_jq update "cloud singleEntityRename newName remains unchanged" "${MV_RUN_DIR}/cloud/update-rule.json" '.singleEntityRename.newName' "${WANT_RENAME}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady DataMigrationMappingRule "${RULE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataMigrationMappingRule "${RULE_K8S}" 300
mv_wait_http delete rule-gone "${RULE_URL}" 404
mv_expect_audit delete audit-rule "mappingRules/${RULE_ID}" "DeleteMappingRule"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-ls-mapping-rules -- gcloud database-migration conversion-workspaces mapping-rules list \
    --conversion-workspace="${CW_ID}" --region="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-ls-mapping-rules.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-ls-mapping-rules.json"
  FOUND_CLI="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.[]? | select(.displayName==$dn)][0].displayName // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-ls-mapping-rules.json")"
  mv_expect_eq delete "gcloud mapping-rules list no longer contains deleted rule" "" "${FOUND_CLI}" cloud/delete-gcloud-ls-mapping-rules.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CW_K8S}" ]]; then
  mv_delete teardown DatabaseMigrationConversionWorkspace "${CW_K8S}" 300
  mv_wait_http teardown cw-gone "${CW_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
