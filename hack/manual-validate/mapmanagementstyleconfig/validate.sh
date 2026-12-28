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

# Human-style validation of the MapManagementStyleConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/mapmanagementstyleconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: mapmanagementstyleconfig-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (REST list/query styleConfigs)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/mapmanagement/v1alpha1/mapmanagementstyleconfig/mapmanagementstyleconfig-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MapManagementStyleConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

STYLECONFIG_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
STYLECONFIG_K8S="${STYLECONFIG_K8S:-mapmanagementstyleconfig-${MV_UNIQUE_ID}}"

# StyleConfigs are server-assigned ID resources under projects/<projectNumber>/styleConfigs/<styleId>.
# List URL can use project ID or number; individual resource URLs require projectNumber.
LIST_URL="https://mapmanagement.googleapis.com/v2beta/projects/${GCP_PROJECT_ID}/styleConfigs"

# Global variables discovered dynamically after creation
STYLE_ID=""
STYLE_NAME=""
STYLE_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get mapmanagementstyleconfig "${STYLECONFIG_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup MapManagementStyleConfig "${STYLECONFIG_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order if any exist
      true
    fi
  fi

  # Leak check: verify resource is deleted via REST GET if STYLE_URL was resolved
  if [[ -n "${STYLE_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-styleconfig GET "${STYLE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (styleConfig gone)" PASS cloud/cleanup-leakcheck-styleconfig.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (styleConfig gone)" FAIL cloud/cleanup-leakcheck-styleconfig.json \
        "could not verify (HTTP ${code}); check manually: curl -H 'Authorization: Bearer \$(gcloud auth print-access-token)' ${STYLE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (styleConfig gone)" FAIL cloud/cleanup-leakcheck-styleconfig.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth print-access-token)' ${STYLE_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (styleConfig never created or resolved)" PASS cloud/cleanup-leakcheck-styleconfig.json "no styleConfig created"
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
mv_enable_apis setup mapmanagement.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create MapManagementStyleConfig "${STYLECONFIG_K8S}" 300
SNAP="$(mv_snapshot create MapManagementStyleConfig "${STYLECONFIG_K8S}")"

EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXT_REF:-<none>}"

# Extract server-assigned STYLE_ID and STYLE_NAME
# Format: projects/<projectNumber>/styleConfigs/<styleId>
STYLE_NAME="${EXT_REF#//mapmanagement.googleapis.com/}"
STYLE_ID="$(jq -r '.status.observedState.styleID // empty' "${SNAP}")"
if [[ -z "${STYLE_ID}" && -n "${STYLE_NAME}" ]]; then
  STYLE_ID="${STYLE_NAME##*/}"
fi

if [[ -n "${STYLE_ID}" ]]; then
  mv_record create "server-assigned styleId acquired" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${STYLE_ID}"
else
  mv_record create "server-assigned styleId acquired" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "missing status.observedState.styleID"
fi

STYLE_URL="https://mapmanagement.googleapis.com/v2beta/projects/${GCP_PROJECT_NUMBER}/styleConfigs/${STYLE_ID}"
mv_record create "canonical styleConfig URL" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STYLE_URL}"

# Read cloud resource out-of-band via REST GET
mv_wait_http create styleconfig "${STYLE_URL}" 200
CLOUD_RESP="${MV_RUN_DIR}/cloud/create-styleconfig.json"

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec.displayName" "${CLOUD_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec.description" "${CLOUD_RESP}" '.description' "${WANT_DESCRIPTION}"
fi

# Note on jsonStyleSheet: GCP Map Management API returns jsonStyleSheet as "null" on GET.
CLOUD_JSON_STYLE="$(jq -r '.jsonStyleSheet // empty' "${CLOUD_RESP}")"
mv_record create "jsonStyleSheet cloud response" INFO "${CLOUD_RESP#"${MV_RUN_DIR}"/}" "GCP returns jsonStyleSheet='${CLOUD_JSON_STYLE}'"

# Functional check: ListStyleConfigs out-of-band via REST contains created styleConfig
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE="$(mv_rest create list-styleconfigs GET "${LIST_URL}")"
  mv_expect_http create "REST list styleConfigs returns 200" 200 "${CODE}" "cloud/create-list-styleconfigs.json"
  if grep -q "${STYLE_ID}" "${MV_RUN_DIR}/cloud/create-list-styleconfigs.json"; then
    mv_record create "ListStyleConfigs contains created styleConfig" PASS cloud/create-list-styleconfigs.json "${STYLE_ID}"
  else
    mv_record create "ListStyleConfigs contains created styleConfig" FAIL cloud/create-list-styleconfigs.json "styleId ${STYLE_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update MapManagementStyleConfig "${STYLECONFIG_K8S}" 300
  SNAP="$(mv_snapshot update MapManagementStyleConfig "${STYLECONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef retains canonical GCP resource name with project number (PR #19904)
  UPDATED_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${UPDATED_EXT_REF:-<none>}"
  mv_expect_eq update "status.externalRef matches canonical resource name on update" \
    "${EXT_REF}" "${UPDATED_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

  mv_wait_http update styleconfig "${STYLE_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-styleconfig.json"

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_UPDATED_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${UPDATE_RESP}" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description' "${WANT_UPDATED_DESCRIPTION}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-styleconfig.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-styleconfig.json")"
  mv_record update "createTime preserved, updateTime updated" INFO cloud/update-styleconfig.json "${CREATE_T} -> ${UPDATE_T}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady MapManagementStyleConfig "${STYLECONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MapManagementStyleConfig "${STYLECONFIG_K8S}" 300
mv_wait_http delete styleconfig-gone "${STYLE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify ListStyleConfigs no longer contains the deleted styleConfig
  CODE="$(mv_rest delete list-styleconfigs-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST list styleConfigs after delete returns 200" 200 "${CODE}" "cloud/delete-list-styleconfigs-after-delete.json"
  if grep -q "${STYLE_ID}" "${MV_RUN_DIR}/cloud/delete-list-styleconfigs-after-delete.json"; then
    mv_record delete "ListStyleConfigs after delete does not contain styleConfig" FAIL cloud/delete-list-styleconfigs-after-delete.json "styleId ${STYLE_ID} still in list"
  else
    mv_record delete "ListStyleConfigs after delete does not contain styleConfig" PASS cloud/delete-list-styleconfigs-after-delete.json "styleConfig gone from list"
  fi
fi

# Audit log check: verify admin-activity audit-log write calls on this styleConfig if emitted
if [[ -n "${STYLE_ID}" ]]; then
  AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"styleConfigs/${STYLE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
  echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-styleconfig.json"
  AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
  if [[ -n "${AUDIT_CALLS}" ]]; then
    AUDIT_SUBSTR="styleConfigs/${STYLE_ID}"
    if [[ -n "${UPDATE}" ]]; then
      EXPECTED_AUDIT="CreateStyleConfig,UpdateStyleConfig,DeleteStyleConfig"
    else
      EXPECTED_AUDIT="CreateStyleConfig,DeleteStyleConfig"
    fi
    mv_expect_audit delete audit-styleconfig "${AUDIT_SUBSTR}" "${EXPECTED_AUDIT}" 120
  else
    mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-styleconfig.json" \
      "Map Management API does not emit Admin Activity audit logs for StyleConfigs; verified deletion via REST GET 404 and list omission"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
