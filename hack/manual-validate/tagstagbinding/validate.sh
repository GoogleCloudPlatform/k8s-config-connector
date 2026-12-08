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

# Human-style validation of the TagsTagBinding controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/tagstagbinding/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: tagbinding_secretmanagersecret-direct test fixture)
#   FUNCTIONAL=0     skip functional checks (listing TagBindings via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/tags/v1beta1/tagstagbinding/tagbinding_secretmanagersecret-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TagsTagBinding
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
TAG_BINDING_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
TAG_KEY_K8S="tagstagkey-${MV_UNIQUE_ID}"
TAG_VAL_K8S="tagstagvalue-${MV_UNIQUE_ID}"
SECRET_K8S="secretmanagersecret-${MV_UNIQUE_ID}"

SECRET_PARENT="//secretmanager.googleapis.com/projects/${GCP_PROJECT_NUMBER}/secrets/${SECRET_K8S}"
SECRET_URL="https://secretmanager.googleapis.com/v1/projects/${GCP_PROJECT_ID}/secrets/${SECRET_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get tagstagbinding "${TAG_BINDING_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagBinding "${TAG_BINDING_K8S}" 300
    mv_kubectl get secretmanagersecret "${SECRET_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup SecretManagerSecret "${SECRET_K8S}" 300
    mv_kubectl get tagstagvalue "${TAG_VAL_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagValue "${TAG_VAL_K8S}" 300
    mv_kubectl get tagstagkey "${TAG_KEY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagKey "${TAG_KEY_K8S}" 300
  fi

  # Leak check: list TagBindings on SECRET_PARENT
  local encoded_parent
  encoded_parent="$(python3 -c "import urllib.parse; print(urllib.parse.quote('${SECRET_PARENT}', safe=''))")"
  local code
  code="$(mv_rest cleanup leakcheck-tagbindings GET "https://cloudresourcemanager.googleapis.com/v3/tagBindings?parent=${encoded_parent}")"
  local remaining_count=0
  if [[ "${code}" == "200" ]]; then
    remaining_count="$(jq '(.tagBindings // []) | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-tagbindings.json" 2>/dev/null || echo 0)"
  fi

  if [[ "${remaining_count}" -eq 0 ]]; then
    mv_record cleanup "no leaked GCP resources (tag binding gone)" PASS cloud/cleanup-leakcheck-tagbindings.json "remaining: 0 (HTTP ${code})"
  else
    mv_record cleanup "no leaked GCP resources (tag binding gone)" FAIL cloud/cleanup-leakcheck-tagbindings.json \
      "HTTP ${code}, remaining bindings: ${remaining_count}; check manually: gcloud resource-manager tags bindings list --parent='${SECRET_PARENT}'"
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

# Custom audit log check for TagsTagBinding:
# When creating/deleting a TagBinding on a Secret Manager secret, Cloud Audit Logs emits an
# entry where protoPayload.authorizationInfo.permission is 'resourcemanager.tagValueBindings.create'
# or 'resourcemanager.tagValueBindings.delete' on the tagValue resource, as well as an entry on the
# secret itself. Filtering by protoPayload.authorizationInfo.permission:"resourcemanager.tagValueBindings."
# isolates the exact TagBinding lifecycle operations without ambiguity from secret creation/deletion.
expect_tagbinding_audit() {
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
  mv_expect_eq "${phase}" "audit log write calls for TagBinding" "${want}" "${got}" "${out}"
}

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup cloudresourcemanager.googleapis.com secretmanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps TagsTagKey "${TAG_KEY_K8S}" 300
  mv_wait_ready deps TagsTagValue "${TAG_VAL_K8S}" 300
  mv_wait_ready deps SecretManagerSecret "${SECRET_K8S}" 300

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
  mv_wait_http deps secret "${SECRET_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create TagsTagBinding "${TAG_BINDING_K8S}" 300
SNAP="$(mv_snapshot create TagsTagBinding "${TAG_BINDING_K8S}")"

EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXT_REF:-<none>}"

LEGACY_NAME="$(jq -r '.status.name // empty' "${SNAP}")"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${LEGACY_NAME:-<none>}"

# Extract spec fields
WANT_PARENT_KIND="$(jq -r '.spec.parentRef.kind // empty' "${SNAP}")"
WANT_PARENT_NAME="$(jq -r '.spec.parentRef.name // empty' "${SNAP}")"
WANT_PARENT_EXT="$(jq -r '.spec.parentRef.external // empty' "${SNAP}")"
WANT_TAG_VALUE_NAME="$(jq -r '.spec.tagValueRef.name // empty' "${SNAP}")"
WANT_TAG_VALUE_EXT="$(jq -r '.spec.tagValueRef.external // empty' "${SNAP}")"

# Verify out-of-band via REST list on parent
ENCODED_PARENT="$(python3 -c "import urllib.parse; print(urllib.parse.quote('${SECRET_PARENT}', safe=''))")"
LIST_BINDINGS_URL="https://cloudresourcemanager.googleapis.com/v3/tagBindings?parent=${ENCODED_PARENT}"
mv_wait_http create list-bindings "${LIST_BINDINGS_URL}" 200

# Compare spec fields against cloud response
EXPECTED_TAG_VALUE_NAME="tagValues/${TAG_VAL_ID}"
FOUND_BINDING="$(jq -r --arg tv "${EXPECTED_TAG_VALUE_NAME}" '[.tagBindings[]? | select(.tagValue == $tv)][0] // empty' "${MV_RUN_DIR}/cloud/create-list-bindings.json")"

if [[ -n "${FOUND_BINDING}" ]]; then
  mv_record create "cloud TagBinding exists for parent and tagValue" PASS cloud/create-list-bindings.json "found binding"
else
  mv_record create "cloud TagBinding exists for parent and tagValue" FAIL cloud/create-list-bindings.json "binding with tagValue ${EXPECTED_TAG_VALUE_NAME} not found"
fi

CLOUD_PARENT="$(echo "${FOUND_BINDING}" | jq -r '.parent // empty')"
CLOUD_TAG_VALUE="$(echo "${FOUND_BINDING}" | jq -r '.tagValue // empty')"
CLOUD_BINDING_NAME="$(echo "${FOUND_BINDING}" | jq -r '.name // empty')"

mv_expect_eq create "cloud parent matches expected Secret Manager secret" "${SECRET_PARENT}" "${CLOUD_PARENT}" cloud/create-list-bindings.json
mv_expect_eq create "cloud tagValue matches dependency TagValue ID" "${EXPECTED_TAG_VALUE_NAME}" "${CLOUD_TAG_VALUE}" cloud/create-list-bindings.json

# If status.externalRef is populated, verify it matches cloud binding name
if [[ -n "${EXT_REF}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud name" "${CLOUD_BINDING_NAME}" "${EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# Out of band gcloud describe/list
mv_cli create gcloud-list-bindings -- gcloud resource-manager tags bindings list \
  --parent="${SECRET_PARENT}" --format=json
sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/create-gcloud-list-bindings.txt" >"${MV_RUN_DIR}/cloud/create-gcloud-list-bindings.json"

GCLOUD_HAS_BINDING="$(jq -e --arg tv "${EXPECTED_TAG_VALUE_NAME}" 'map(select(.tagValue == $tv)) | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list-bindings.json" 2>/dev/null || echo "false")"
if [[ "${GCLOUD_HAS_BINDING}" == "true" ]]; then
  mv_record create "gcloud list includes created TagBinding" PASS cloud/create-gcloud-list-bindings.json "found binding with tagValue ${EXPECTED_TAG_VALUE_NAME}"
else
  mv_record create "gcloud list includes created TagBinding" FAIL cloud/create-gcloud-list-bindings.json "not found in gcloud output"
fi

# Functional check: query effective tags / bindings on parent
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-effective-bindings -- gcloud resource-manager tags bindings list \
    --parent="${SECRET_PARENT}" --effective --format=json
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/create-gcloud-effective-bindings.txt" >"${MV_RUN_DIR}/cloud/create-gcloud-effective-bindings.json"
  GCLOUD_HAS_EFF="$(jq -e --arg tv "${EXPECTED_TAG_VALUE_NAME}" 'map(select(.tagValue == $tv)) | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-effective-bindings.json" 2>/dev/null || echo "false")"
  if [[ "${GCLOUD_HAS_EFF}" == "true" ]]; then
    mv_record create "gcloud effective bindings includes created TagBinding" PASS cloud/create-gcloud-effective-bindings.json "found effective binding"
  else
    mv_record create "gcloud effective bindings includes created TagBinding" FAIL cloud/create-gcloud-effective-bindings.json "not found in effective bindings"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update TagsTagBinding "${TAG_BINDING_K8S}" 300
  SNAP="$(mv_snapshot update TagsTagBinding "${TAG_BINDING_K8S}")"
  mv_wait_http update list-bindings "${LIST_BINDINGS_URL}" 200
else
  mv_record update "TagBinding is immutable in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "TagBindings are immutable after creation in GCP; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady TagsTagBinding "${TAG_BINDING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TagsTagBinding "${TAG_BINDING_K8S}" 300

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
    --parent="${SECRET_PARENT}" --format=json
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/delete-gcloud-list-bindings.txt" >"${MV_RUN_DIR}/cloud/delete-gcloud-list-bindings.json"
  GCLOUD_DELETED="$(jq -e --arg tv "${EXPECTED_TAG_VALUE_NAME}" 'map(select(.tagValue == $tv)) | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-bindings.json" 2>/dev/null || echo "false")"
  if [[ "${GCLOUD_DELETED}" == "true" ]]; then
    mv_record delete "gcloud list confirms TagBinding removed" PASS cloud/delete-gcloud-list-bindings.json "binding removed"
  else
    mv_record delete "gcloud list confirms TagBinding removed" FAIL cloud/delete-gcloud-list-bindings.json "binding still listed in gcloud output"
  fi
fi

# Audit log verification:
# Verify CreateTagBinding and DeleteTagBinding on TagBinding
expect_tagbinding_audit delete audit-tagbinding "CreateTagBinding,DeleteTagBinding" 120

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown SecretManagerSecret "${SECRET_K8S}" 300
  mv_wait_http teardown secret-gone "${SECRET_URL}" 404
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
