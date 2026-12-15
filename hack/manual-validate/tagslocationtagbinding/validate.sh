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

# Human-style validation of the TagsLocationTagBinding controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/tagslocationtagbinding/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: tagslocationtagbinding_sqlinstance test fixture)
#   FUNCTIONAL=0     skip functional checks (listing TagBindings via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

# If TEST_ORG_ID is not set in the environment, discover it from the GCP project's parent.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi

DEFAULT_FIXTURE="${HERE}/fixtures/default"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TagsLocationTagBinding
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
if [[ -n "${TEST_ORG_ID:-}" ]]; then
  echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"
fi

# Helper to wait for a resource to be deleted when GCP returns 403 or 404.
# Resource Manager v3 returns HTTP 403 PERMISSION_DENIED ("or it may not exist") on deleted tagValues/tagKeys.
mv_wait_http_gone() {
  local phase="$1" label="$2" url="$3" timeout="${4:-120}" start code
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${url}")"
    [[ "${code}" == "403" || "${code}" == "404" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
  if [[ "${code}" == "403" || "${code}" == "404" ]]; then
    mv_record "${phase}" "REST GET ${label} returns 403 or 404" PASS "cloud/${phase}-${label}.json" "HTTP ${code}"
  else
    mv_record "${phase}" "REST GET ${label} returns 403 or 404" FAIL "cloud/${phase}-${label}.json" "want 403 or 404, got ${code}"
  fi
}

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
  fi
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -n "${TEST_ORG_ID:-}" ]]; then
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"
fi
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
  fi
fi

# Resource identifiers derived from fixture
TAG_BINDING_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="${LOCATION:-us-central1}"
TAG_KEY_K8S="tagstagkey-${MV_UNIQUE_ID}"
TAG_VAL_K8S="tagstagvalue-${MV_UNIQUE_ID}"
SQL_INSTANCE_K8S="sqlinstance-${MV_UNIQUE_ID}"

SQL_PARENT="//sqladmin.googleapis.com/projects/${GCP_PROJECT_ID}/instances/${SQL_INSTANCE_K8S}"
SQL_URL="https://sqladmin.googleapis.com/sql/v1beta4/projects/${GCP_PROJECT_ID}/instances/${SQL_INSTANCE_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get tagslocationtagbinding "${TAG_BINDING_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsLocationTagBinding "${TAG_BINDING_K8S}" 300
    mv_kubectl get sqlinstance "${SQL_INSTANCE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup SQLInstance "${SQL_INSTANCE_K8S}" 600
    mv_kubectl get tagstagvalue "${TAG_VAL_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagValue "${TAG_VAL_K8S}" 300
    mv_kubectl get tagstagkey "${TAG_KEY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagKey "${TAG_KEY_K8S}" 300
  fi

  # Leak check: list TagBindings on SQL_PARENT at regional endpoint
  local encoded_parent
  encoded_parent="$(python3 -c "import urllib.parse; print(urllib.parse.quote('${SQL_PARENT}', safe=''))")"
  local code
  code="$(mv_rest cleanup leakcheck-tagbindings GET "https://${LOCATION}-cloudresourcemanager.googleapis.com/v3/tagBindings?parent=${encoded_parent}")"
  local remaining_count=0
  if [[ "${code}" == "200" ]]; then
    remaining_count="$(jq '(.tagBindings // []) | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-tagbindings.json" 2>/dev/null || echo 0)"
  fi

  if [[ "${remaining_count}" -eq 0 ]]; then
    mv_record cleanup "no leaked GCP resources (location tag binding gone)" PASS cloud/cleanup-leakcheck-tagbindings.json "remaining: 0 (HTTP ${code})"
  else
    mv_record cleanup "no leaked GCP resources (location tag binding gone)" FAIL cloud/cleanup-leakcheck-tagbindings.json \
      "HTTP ${code}, remaining bindings: ${remaining_count}; check manually: gcloud resource-manager tags bindings list --location=${LOCATION} --parent='${SQL_PARENT}'"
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

# Custom audit log check for TagsLocationTagBinding:
# When creating/deleting a TagBinding, Cloud Audit Logs emits an
# entry where protoPayload.authorizationInfo.permission is 'resourcemanager.tagValueBindings.create'
# or 'resourcemanager.tagValueBindings.delete' on the tagValue resource.
expect_locationtagbinding_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-180}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.authorizationInfo.permission:\"resourcemanager.tagValueBindings.\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls for LocationTagBinding" "${want}" "${got}" "${out}"
}

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup cloudresourcemanager.googleapis.com sqladmin.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps TagsTagKey "${TAG_KEY_K8S}" 300
  mv_wait_ready deps TagsTagValue "${TAG_VAL_K8S}" 300
  # SQLInstance creation can take several minutes on real GCP
  mv_wait_ready deps SQLInstance "${SQL_INSTANCE_K8S}" 1200

  SNAP_KEY="$(mv_snapshot deps TagsTagKey "${TAG_KEY_K8S}")"
  TAG_KEY_ID="$(jq -r '.status.name // (.status.externalRef // "" | split("/")[1]) // empty' "${SNAP_KEY}")"
  mv_record deps "tagKey id" INFO "${SNAP_KEY#"${MV_RUN_DIR}"/}" "${TAG_KEY_ID}"

  SNAP_VAL="$(mv_snapshot deps TagsTagValue "${TAG_VAL_K8S}")"
  TAG_VAL_ID="$(jq -r '.status.name // (.status.externalRef // "" | split("/")[1]) // empty' "${SNAP_VAL}")"
  mv_record deps "tagValue id" INFO "${SNAP_VAL#"${MV_RUN_DIR}"/}" "${TAG_VAL_ID}"

  # Verify dependencies out of band via REST
  if [[ -n "${TAG_KEY_ID}" ]]; then
    mv_wait_http deps tagkey "https://cloudresourcemanager.googleapis.com/v3/tagKeys/${TAG_KEY_ID}" 200
  fi
  if [[ -n "${TAG_VAL_ID}" ]]; then
    mv_wait_http deps tagvalue "https://cloudresourcemanager.googleapis.com/v3/tagValues/${TAG_VAL_ID}" 200
  fi
  mv_wait_http deps sqlinstance "${SQL_URL}" 200
  mv_cli deps gcloud-sql-describe -- gcloud sql instances describe "${SQL_INSTANCE_K8S}" --project="${GCP_PROJECT_ID}" --format=json
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create TagsLocationTagBinding "${TAG_BINDING_K8S}" 300
SNAP="$(mv_snapshot create TagsLocationTagBinding "${TAG_BINDING_K8S}")"

EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXT_REF:-<none>}"

LEGACY_NAME="$(jq -r '.status.name // empty' "${SNAP}")"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${LEGACY_NAME:-<none>}"

# Extract spec fields
WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_PARENT_KIND="$(jq -r '.spec.parentRef.kind // empty' "${SNAP}")"
WANT_PARENT_NAME="$(jq -r '.spec.parentRef.name // empty' "${SNAP}")"
WANT_PARENT_EXT="$(jq -r '.spec.parentRef.external // empty' "${SNAP}")"
WANT_TAG_VALUE_NAME="$(jq -r '.spec.tagValueRef.name // empty' "${SNAP}")"
WANT_TAG_VALUE_EXT="$(jq -r '.spec.tagValueRef.external // empty' "${SNAP}")"

# Verify out-of-band via REST list on parent at regional endpoint
ENCODED_PARENT="$(python3 -c "import urllib.parse; print(urllib.parse.quote('${SQL_PARENT}', safe=''))")"
LIST_BINDINGS_URL="https://${LOCATION}-cloudresourcemanager.googleapis.com/v3/tagBindings?parent=${ENCODED_PARENT}"
mv_wait_http create list-bindings "${LIST_BINDINGS_URL}" 200

# Compare spec fields against cloud response
EXPECTED_TAG_VALUE_NAME="tagValues/${TAG_VAL_ID}"
FOUND_BINDING="$(jq -r --arg tv "${EXPECTED_TAG_VALUE_NAME}" '[.tagBindings[]? | select(.tagValue == $tv)][0] // empty' "${MV_RUN_DIR}/cloud/create-list-bindings.json")"

if [[ -n "${FOUND_BINDING}" ]]; then
  mv_record create "cloud LocationTagBinding exists for parent and tagValue" PASS cloud/create-list-bindings.json "found binding"
else
  mv_record create "cloud LocationTagBinding exists for parent and tagValue" FAIL cloud/create-list-bindings.json "binding with tagValue ${EXPECTED_TAG_VALUE_NAME} not found"
fi

CLOUD_PARENT="$(echo "${FOUND_BINDING}" | jq -r '.parent // empty')"
CLOUD_TAG_VALUE="$(echo "${FOUND_BINDING}" | jq -r '.tagValue // empty')"
CLOUD_BINDING_NAME="$(echo "${FOUND_BINDING}" | jq -r '.name // empty')"

mv_expect_eq create "cloud parent matches expected SQLInstance" "${SQL_PARENT}" "${CLOUD_PARENT}" cloud/create-list-bindings.json
mv_expect_eq create "cloud tagValue matches dependency TagValue ID" "${EXPECTED_TAG_VALUE_NAME}" "${CLOUD_TAG_VALUE}" cloud/create-list-bindings.json

# If status.externalRef is populated, verify it matches cloud binding name
if [[ -n "${EXT_REF}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud name" "${CLOUD_BINDING_NAME}" "${EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# Out of band gcloud describe/list
mv_cli create gcloud-list-bindings -- gcloud resource-manager tags bindings list \
  --location="${LOCATION}" --parent="${SQL_PARENT}" --format=json
sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/create-gcloud-list-bindings.txt" >"${MV_RUN_DIR}/cloud/create-gcloud-list-bindings.json"

GCLOUD_HAS_BINDING="$(jq -e --arg tv "${EXPECTED_TAG_VALUE_NAME}" 'map(select(.tagValue == $tv)) | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list-bindings.json" 2>/dev/null || echo "false")"
if [[ "${GCLOUD_HAS_BINDING}" == "true" ]]; then
  mv_record create "gcloud list includes created LocationTagBinding" PASS cloud/create-gcloud-list-bindings.json "binding present in gcloud list"
else
  mv_record create "gcloud list includes created LocationTagBinding" FAIL cloud/create-gcloud-list-bindings.json "binding not found in gcloud list output"
fi

# Spec field checks from applied manifest
mv_expect_eq create "spec.location matches created location" "${LOCATION}" "${WANT_LOCATION}" "${SNAP#"${MV_RUN_DIR}"/}"
if [[ -n "${WANT_PARENT_EXT}" ]]; then
  mv_expect_eq create "spec.parentRef.external matches SQL_PARENT" "${SQL_PARENT}" "${WANT_PARENT_EXT}" "${SNAP#"${MV_RUN_DIR}"/}"
fi
if [[ -n "${WANT_PARENT_NAME}" ]]; then
  mv_expect_eq create "spec.parentRef.name matches SQL_INSTANCE_K8S" "${SQL_INSTANCE_K8S}" "${WANT_PARENT_NAME}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# --- Phase: update (immutable check) -----------------------------------------
# TagsLocationTagBinding is immutable after creation.
# If an update fixture is provided, apply it; otherwise, verify immutability by
# attempting to update a spec field (or verifying steady state if no update is configured).
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update TagsLocationTagBinding "${TAG_BINDING_K8S}" 300
else
  mv_log "TagsLocationTagBinding fields (location, parentRef, tagValueRef) are immutable; skipping update phase"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady TagsLocationTagBinding "${TAG_BINDING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TagsLocationTagBinding "${TAG_BINDING_K8S}" 300

# Wait until TagBinding no longer returned in list
start=$(date +%s)
while :; do
  code="$(mv_rest delete list-bindings GET "${LIST_BINDINGS_URL}")"
  cnt="$(jq --arg tv "${EXPECTED_TAG_VALUE_NAME}" '[.tagBindings[]? | select(.tagValue == $tv)] | length' "${MV_RUN_DIR}/cloud/delete-list-bindings.json" 2>/dev/null || echo 0)"
  [[ "${cnt}" -eq 0 ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 5
done

if [[ "${cnt}" -eq 0 ]]; then
  mv_record delete "REST list tagBindings no longer contains deleted binding" PASS cloud/delete-list-bindings.json "binding removed"
else
  mv_record delete "REST list tagBindings no longer contains deleted binding" FAIL cloud/delete-list-bindings.json "binding still present after delete"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-bindings -- gcloud resource-manager tags bindings list \
    --location="${LOCATION}" --parent="${SQL_PARENT}" --format=json
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/delete-gcloud-list-bindings.txt" >"${MV_RUN_DIR}/cloud/delete-gcloud-list-bindings.json"
  GCLOUD_DELETED="$(jq -e --arg tv "${EXPECTED_TAG_VALUE_NAME}" 'map(select(.tagValue == $tv)) | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-bindings.json" 2>/dev/null || echo "false")"
  if [[ "${GCLOUD_DELETED}" == "true" ]]; then
    mv_record delete "gcloud list confirms LocationTagBinding removed" PASS cloud/delete-gcloud-list-bindings.json "binding removed"
  else
    mv_record delete "gcloud list confirms LocationTagBinding removed" FAIL cloud/delete-gcloud-list-bindings.json "binding still listed in gcloud output"
  fi
fi

# Audit log verification:
# Verify CreateTagBinding and DeleteTagBinding on TagBinding
expect_locationtagbinding_audit delete audit-tagbinding "CreateTagBinding,DeleteTagBinding" 120

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown SQLInstance "${SQL_INSTANCE_K8S}" 600
  mv_wait_http teardown sqlinstance-gone "${SQL_URL}" 404
  mv_delete teardown TagsTagValue "${TAG_VAL_K8S}" 300
  if [[ -n "${TAG_VAL_ID}" ]]; then
    mv_wait_http_gone teardown tagvalue-gone "https://cloudresourcemanager.googleapis.com/v3/tagValues/${TAG_VAL_ID}"
  fi
  mv_delete teardown TagsTagKey "${TAG_KEY_K8S}" 300
  if [[ -n "${TAG_KEY_ID}" ]]; then
    mv_wait_http_gone teardown tagkey-gone "https://cloudresourcemanager.googleapis.com/v3/tagKeys/${TAG_KEY_ID}"
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
