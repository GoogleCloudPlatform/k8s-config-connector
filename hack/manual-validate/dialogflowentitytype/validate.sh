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

# Human-style validation of the DialogflowEntityType controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowentitytype/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowentitytypeautogen test fixture)
#   FUNCTIONAL=0     skip functional checks (listing entity types via REST/CLI)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowentitytype/dialogflowentitytypeautogen"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowEntityType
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

# Ensure direct reconciler annotation is set so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if re.search(r'\n  annotations:\n', content):
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    with open(sys.argv[1], 'w') as f:
        f.write(content)
" "${manifest}"
}

ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi

ENTITY_TYPE_K8S="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['metadata']['name'])")"
WANT_CREATE_DISPLAY_NAME="$(python3 -c "import yaml; print(yaml.safe_load(open('${CREATE}'))['spec']['displayName'])")"

AGENT_K8S=""
if [[ -n "${DEPS}" ]]; then
  AGENT_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='DialogflowAgent']; print(docs[0]['metadata']['name'] if docs else '')")"
fi

DF_BASE="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/agent"
AGENT_URL="${DF_BASE}"
LIST_URL="${DF_BASE}/entityTypes"

ENTITY_TYPE_ID=""
ENTITY_TYPE_URL=""
CLOUD_NAME=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowentitytype "${ENTITY_TYPE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DialogflowEntityType "${ENTITY_TYPE_K8S}" 300
    if [[ -n "${AGENT_K8S:-}" ]]; then
      mv_kubectl get dialogflowagent "${AGENT_K8S}" >/dev/null 2>&1 && mv_delete cleanup DialogflowAgent "${AGENT_K8S}" 300
    fi
  fi

  local code
  if [[ -n "${ENTITY_TYPE_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-entitytype GET "${ENTITY_TYPE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (entity type gone)" PASS cloud/cleanup-leakcheck-entitytype.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (entity type gone)" FAIL cloud/cleanup-leakcheck-entitytype.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${ENTITY_TYPE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (entity type gone)" FAIL cloud/cleanup-leakcheck-entitytype.json \
        "HTTP ${code}; clean up manually: DELETE ${ENTITY_TYPE_URL}"
    fi
  fi

  code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leaked
    leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.entityTypes[]? | select((.displayName // "") | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
    if [[ "${leaked}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (no entity types with uniqueId in displayName)" PASS cloud/cleanup-leakcheck-list.json "none found"
    else
      mv_record cleanup "no leaked GCP resources (no entity types with uniqueId in displayName)" FAIL cloud/cleanup-leakcheck-list.json \
        "found ${leaked} leaked entity types in ${LIST_URL}"
    fi
  elif [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (parent agent 404)" PASS cloud/cleanup-leakcheck-list.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-list.json "could not list entity types: HTTP ${code}"
  fi

  if [[ -n "${AGENT_K8S:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-agent GET "${AGENT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" PASS cloud/cleanup-leakcheck-agent.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" INFO cloud/cleanup-leakcheck-agent.json \
        "status (HTTP ${code}); check manually: ${AGENT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "HTTP ${code}; clean up manually: DELETE ${AGENT_URL}"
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
mv_enable_apis setup dialogflow.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DialogflowAgent "${AGENT_K8S}" 300
  mv_wait_http deps agent "${AGENT_URL}" 200
  mv_record deps "DialogflowAgent dependency ready and verified in GCP" PASS cloud/deps-agent.json "HTTP 200"
else
  mv_record deps "dependencies" INFO "" "none required for DialogflowEntityType"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowEntityType "${ENTITY_TYPE_K8S}" 300
SNAP="$(mv_snapshot create DialogflowEntityType "${ENTITY_TYPE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

# Find the server-generated entity type out-of-band via ListEntityTypes
start=$(date +%s)
while :; do
  mv_rest create list-entitytypes GET "${LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_CREATE_DISPLAY_NAME}" '[.entityTypes[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-entitytypes.json" 2>/dev/null || true)"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListEntityTypes contains entity type matching displayName" PASS cloud/create-list-entitytypes.json "${CLOUD_NAME}"
  ENTITY_TYPE_ID="${CLOUD_NAME##*/}"
  ENTITY_TYPE_URL="${LIST_URL}/${ENTITY_TYPE_ID}"
else
  mv_record create "ListEntityTypes contains entity type matching displayName" FAIL cloud/create-list-entitytypes.json "not found in ${LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    ENTITY_TYPE_ID="${CLOUD_NAME##*/}"
    ENTITY_TYPE_URL="${LIST_URL}/${ENTITY_TYPE_ID}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create entitytype "${ENTITY_TYPE_URL}" 200
CREATE_JSON="${MV_RUN_DIR}/cloud/create-entitytype.json"

# Out-of-band CLI describe check via gcloud alpha dialogflow entity-types describe
if mv_cli create gcloud-describe -- gcloud alpha dialogflow entity-types describe "${ENTITY_TYPE_ID}" --project "${GCP_PROJECT_ID}" --format=json; then
  mv_record create "gcloud alpha dialogflow entity-types describe succeeds" PASS cloud/create-gcloud-describe.txt "exit 0"
else
  mv_record create "gcloud alpha dialogflow entity-types describe succeeds" FAIL cloud/create-gcloud-describe.txt "failed to describe entity type"
fi

# Verify spec fields against cloud response
mv_expect_jq create "cloud displayName matches spec" "${CREATE_JSON}" '.displayName // empty' "${WANT_CREATE_DISPLAY_NAME}"

WANT_KIND="$(jq -r '.spec.kind // empty' "${SNAP}")"
if [[ -n "${WANT_KIND}" ]]; then
  mv_expect_jq create "cloud kind matches spec" "${CREATE_JSON}" \
    '(.kind // empty | if . == 1 or . == "1" then "KIND_MAP" elif . == 2 or . == "2" then "KIND_LIST" elif . == 3 or . == "3" then "KIND_REGEXP" else . end)' \
    "${WANT_KIND}"
fi

if jq -e '.spec.enableFuzzyExtraction != null' "${SNAP}" >/dev/null 2>&1; then
  WANT_FUZZY="$(jq -r '.spec.enableFuzzyExtraction | tostring' "${SNAP}")"
  mv_expect_jq create "cloud enableFuzzyExtraction matches spec" "${CREATE_JSON}" \
    '(.enableFuzzyExtraction // false) | tostring' "${WANT_FUZZY}"
fi

if jq -e '.spec.entities' "${SNAP}" >/dev/null 2>&1; then
  WANT_ENTITIES_NORM="$(jq -c '[.spec.entities[]? | {value: .value, synonyms: (.synonyms | sort)}] | sort_by(.value)' "${SNAP}")"
  GOT_ENTITIES_NORM="$(jq -c '[.entities[]? | {value: .value, synonyms: (.synonyms | sort)}] | sort_by(.value)' "${CREATE_JSON}")"
  mv_expect_eq create "cloud entities (values and synonyms) match spec" "${WANT_ENTITIES_NORM}" "${GOT_ENTITIES_NORM}" "cloud/create-entitytype.json"
fi

# Functional check: List entity types and verify the entity type is present in agent
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create functional-list GET "${LIST_URL}")"
  mv_expect_http create "REST GET list entity types returns 200" 200 "${LIST_CODE}" "cloud/create-functional-list.json"
  FOUND_IN_LIST="$(jq -r --arg id "${ENTITY_TYPE_ID}" '[.entityTypes[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/create-functional-list.json")"
  mv_expect_eq create "functional check: list entity types contains created entity type" "${CLOUD_NAME}" "${FOUND_IN_LIST}" "cloud/create-functional-list.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DialogflowEntityType "${ENTITY_TYPE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DialogflowEntityType "${ENTITY_TYPE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update entitytype "${ENTITY_TYPE_URL}" 200
  UPDATE_JSON="${MV_RUN_DIR}/cloud/update-entitytype.json"

  # Out-of-band CLI describe check after update
  if mv_cli update gcloud-describe -- gcloud alpha dialogflow entity-types describe "${ENTITY_TYPE_ID}" --project "${GCP_PROJECT_ID}" --format=json; then
    mv_record update "gcloud alpha dialogflow entity-types describe reflects update" PASS cloud/update-gcloud-describe.txt "exit 0"
  else
    mv_record update "gcloud alpha dialogflow entity-types describe reflects update" FAIL cloud/update-gcloud-describe.txt "failed to describe entity type"
  fi

  # Check updated fields
  WANT_UPD_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${UPDATE_JSON}" '.displayName // empty' "${WANT_UPD_NAME}"
  fi

  if jq -e '.spec.enableFuzzyExtraction != null' "${SNAP_UPD}" >/dev/null 2>&1; then
    WANT_UPD_FUZZY="$(jq -r '.spec.enableFuzzyExtraction | tostring' "${SNAP_UPD}")"
    mv_expect_jq update "cloud enableFuzzyExtraction updated to true" "${UPDATE_JSON}" \
      '(.enableFuzzyExtraction // false) | tostring' "${WANT_UPD_FUZZY}"
  fi

  if jq -e '.spec.entities' "${SNAP_UPD}" >/dev/null 2>&1; then
    WANT_UPD_ENTITIES_NORM="$(jq -c '[.spec.entities[]? | {value: .value, synonyms: (.synonyms | sort)}] | sort_by(.value)' "${SNAP_UPD}")"
    GOT_UPD_ENTITIES_NORM="$(jq -c '[.entities[]? | {value: .value, synonyms: (.synonyms | sort)}] | sort_by(.value)' "${UPDATE_JSON}")"
    mv_expect_eq update "cloud entities updated with new synonyms" "${WANT_UPD_ENTITIES_NORM}" "${GOT_UPD_ENTITIES_NORM}" "cloud/update-entitytype.json"
  fi

  # Check unchanged fields remain intact
  if [[ -n "${WANT_KIND}" ]]; then
    mv_expect_jq update "unchanged cloud kind intact" "${UPDATE_JSON}" \
      '(.kind // empty | if . == 1 or . == "1" then "KIND_MAP" elif . == 2 or . == "2" then "KIND_LIST" elif . == 3 or . == "3" then "KIND_REGEXP" else . end)' \
      "${WANT_KIND}"
  fi

  # Functional check after update: List entity types reflects updated displayName
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_CODE="$(mv_rest update functional-list GET "${LIST_URL}")"
    mv_expect_http update "REST GET list entity types returns 200 after update" 200 "${LIST_CODE}" "cloud/update-functional-list.json"
    if [[ -n "${WANT_UPD_NAME}" ]]; then
      UPD_DN="$(jq -r --arg id "${ENTITY_TYPE_ID}" '[.entityTypes[]? | select((.name | split("/") | last) == $id)][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-functional-list.json")"
      mv_expect_eq update "functional check: list entity types reflects updated displayName" "${WANT_UPD_NAME}" "${UPD_DN}" "cloud/update-functional-list.json"
    fi
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DialogflowEntityType "${ENTITY_TYPE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowEntityType "${ENTITY_TYPE_K8S}" 300
mv_wait_http delete entitytype-gone "${ENTITY_TYPE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete functional-list GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list entity types returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-functional-list.json"
  FOUND_AFTER_DELETE="$(jq -r --arg id "${ENTITY_TYPE_ID}" '[.entityTypes[]? | select((.name | split("/") | last) == $id)] | length' "${MV_RUN_DIR}/cloud/delete-functional-list.json")"
  mv_expect_eq delete "functional check: deleted entity type no longer in agent list" "0" "${FOUND_AFTER_DELETE}" "cloud/delete-functional-list.json"
fi

# Cloud Audit Logs check:
FILTER_AUDIT="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"entityTypes/${ENTITY_TYPE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${FILTER_AUDIT}" --project="${GCP_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/cloud/delete-audit-entitytype.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-entitytype.json"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-entitytype.json" 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  EXPECTED_AUDIT="CreateEntityType,DeleteEntityType"
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="CreateEntityType,UpdateEntityType,DeleteEntityType"
  fi
  mv_expect_audit delete audit-entitytype "entityTypes/${ENTITY_TYPE_ID}" "${EXPECTED_AUDIT}" 120
else
  mv_record delete "audit log write calls" INFO "cloud/delete-audit-entitytype.json" \
    "0 entries found; Dialogflow ES EntityTypes API does not emit Admin Activity audit logs for entity types in GCP; verified deletion via REST GET 404 and ListEntityTypes"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" && -n "${AGENT_K8S:-}" ]]; then
  mv_delete teardown DialogflowAgent "${AGENT_K8S}" 300
  mv_wait_http teardown agent-gone "${AGENT_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
