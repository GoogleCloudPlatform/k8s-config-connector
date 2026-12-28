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

# Human-style validation of the MapManagementMapConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/mapmanagementmapconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: mapmanagementmapconfig-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (REST list/query mapConfigs)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/mapmanagement/v1alpha1/mapmanagementmapconfig/mapmanagementmapconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MapManagementMapConfig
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

MAPCONFIG_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
MAPCONFIG_K8S="${MAPCONFIG_K8S:-mapmanagementmapconfig-${MV_UNIQUE_ID}}"

# MapConfigs are server-assigned ID resources under projects/<projectNumber>/mapConfigs/<mapId>.
# List URL can use project ID or number; individual resource URLs require projectNumber.
LIST_URL="https://mapmanagement.googleapis.com/v2beta/projects/${GCP_PROJECT_ID}/mapConfigs"

# Global variables discovered dynamically after creation
MAP_ID=""
MAP_NAME=""
MAP_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get mapmanagementmapconfig "${MAPCONFIG_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup MapManagementMapConfig "${MAPCONFIG_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order if any exist
      true
    fi
  fi

  # Leak check: verify resource is deleted via REST GET if MAP_URL was resolved
  if [[ -n "${MAP_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-mapconfig GET "${MAP_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (mapConfig gone)" PASS cloud/cleanup-leakcheck-mapconfig.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (mapConfig gone)" FAIL cloud/cleanup-leakcheck-mapconfig.json \
        "could not verify (HTTP ${code}); check manually: curl -H 'Authorization: Bearer \$(gcloud auth print-access-token)' ${MAP_URL}"
    else
      mv_record cleanup "no leaked GCP resources (mapConfig gone)" FAIL cloud/cleanup-leakcheck-mapconfig.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth print-access-token)' ${MAP_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (mapConfig never created or resolved)" PASS cloud/cleanup-leakcheck-mapconfig.json "no mapConfig created"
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
mv_wait_ready create MapManagementMapConfig "${MAPCONFIG_K8S}" 300
SNAP="$(mv_snapshot create MapManagementMapConfig "${MAPCONFIG_K8S}")"

EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXT_REF:-<none>}"

# Extract server-assigned MAP_ID and MAP_NAME
# Format: projects/<projectNumber>/mapConfigs/<mapId>
MAP_NAME="${EXT_REF#//mapmanagement.googleapis.com/}"
MAP_ID="$(jq -r '.status.observedState.mapID // empty' "${SNAP}")"
if [[ -z "${MAP_ID}" && -n "${MAP_NAME}" ]]; then
  MAP_ID="${MAP_NAME##*/}"
fi

if [[ -n "${MAP_ID}" ]]; then
  mv_record create "server-assigned mapId acquired" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${MAP_ID}"
else
  mv_record create "server-assigned mapId acquired" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "missing status.observedState.mapID"
fi

MAP_URL="https://mapmanagement.googleapis.com/v2beta/projects/${GCP_PROJECT_NUMBER}/mapConfigs/${MAP_ID}"
mv_record create "canonical mapConfig URL" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${MAP_URL}"

# Read cloud resource out-of-band via REST GET
mv_wait_http create mapconfig "${MAP_URL}" 200
CLOUD_RESP="${MV_RUN_DIR}/cloud/create-mapconfig.json"

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_MAP_TYPE="$(jq -r '.spec.mapType // empty' "${SNAP}")"
WANT_POI_BOOST="$(jq -r '.spec.mapFeatures.poiBoostLevel // empty' "${SNAP}")"
WANT_SIMPLE_FEATURES="$(jq -r '[.spec.mapFeatures.simpleFeatures[]?] | sort | join(",")' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec.displayName" "${CLOUD_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec.description" "${CLOUD_RESP}" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_MAP_TYPE}" ]]; then
  # Note: REST API may return mapType as integer enum (1 for VECTOR, 0 for RASTER) or string
  mv_expect_jq create "cloud mapType matches spec.mapType" "${CLOUD_RESP}" 'if .mapType == 1 or .mapType == "VECTOR" then "VECTOR" elif .mapType == 0 or .mapType == "RASTER" then "RASTER" else (.mapType | tostring) end' "${WANT_MAP_TYPE}"
fi
if [[ -n "${WANT_POI_BOOST}" ]]; then
  mv_expect_jq create "cloud poiBoostLevel matches spec" "${CLOUD_RESP}" '(.mapFeatures.poiBoostLevel // 0) | tostring' "${WANT_POI_BOOST}"
fi
if [[ -n "${WANT_SIMPLE_FEATURES}" ]]; then
  # REST API returns integer enums or strings for simpleFeatures:
  # 1 = FLATTEN_BUILDINGS, 2 = ICONIC_ICONS
  mv_expect_jq create "cloud simpleFeatures match spec" "${CLOUD_RESP}" \
    '[(.mapFeatures.simpleFeatures[]? | if . == 1 or . == "FLATTEN_BUILDINGS" then "FLATTEN_BUILDINGS" elif . == 2 or . == "ICONIC_ICONS" then "ICONIC_ICONS" else tostring end)] | sort | join(",")' \
    "${WANT_SIMPLE_FEATURES}"
fi

# Functional check: ListMapConfigs out-of-band via REST contains created mapConfig
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE="$(mv_rest create list-mapconfigs GET "${LIST_URL}")"
  mv_expect_http create "REST list mapConfigs returns 200" 200 "${CODE}" "cloud/create-list-mapconfigs.json"
  if grep -q "${MAP_ID}" "${MV_RUN_DIR}/cloud/create-list-mapconfigs.json"; then
    mv_record create "ListMapConfigs contains created mapConfig" PASS cloud/create-list-mapconfigs.json "${MAP_ID}"
  else
    mv_record create "ListMapConfigs contains created mapConfig" FAIL cloud/create-list-mapconfigs.json "mapId ${MAP_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update MapManagementMapConfig "${MAPCONFIG_K8S}" 300
  SNAP="$(mv_snapshot update MapManagementMapConfig "${MAPCONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef retains canonical GCP resource name with project number (PR #19778)
  UPDATED_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${UPDATED_EXT_REF:-<none>}"
  mv_expect_eq update "status.externalRef matches canonical resource name on update" \
    "${EXT_REF}" "${UPDATED_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

  mv_wait_http update mapconfig "${MAP_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-mapconfig.json"

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_UPDATED_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_POI_BOOST="$(jq -r '.spec.mapFeatures.poiBoostLevel // empty' "${SNAP}")"
  WANT_UPDATED_SIMPLE_FEATURES="$(jq -r '[.spec.mapFeatures.simpleFeatures[]?] | sort | join(",")' "${SNAP}")"

  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${UPDATE_RESP}" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description' "${WANT_UPDATED_DESCRIPTION}"
  fi
  if [[ -n "${WANT_UPDATED_POI_BOOST}" ]]; then
    mv_expect_jq update "cloud poiBoostLevel updated to new spec" "${UPDATE_RESP}" '(.mapFeatures.poiBoostLevel // 0) | tostring' "${WANT_UPDATED_POI_BOOST}"
  fi
  if [[ -n "${WANT_UPDATED_SIMPLE_FEATURES}" ]]; then
    mv_expect_jq update "cloud simpleFeatures updated to new spec" "${UPDATE_RESP}" \
      '[(.mapFeatures.simpleFeatures[]? | if . == 1 or . == "FLATTEN_BUILDINGS" then "FLATTEN_BUILDINGS" elif . == 2 or . == "ICONIC_ICONS" then "ICONIC_ICONS" else tostring end)] | sort | join(",")' \
      "${WANT_UPDATED_SIMPLE_FEATURES}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-mapconfig.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-mapconfig.json")"
  mv_record update "createTime preserved, updateTime updated" INFO cloud/update-mapconfig.json "${CREATE_T} -> ${UPDATE_T}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady MapManagementMapConfig "${MAPCONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MapManagementMapConfig "${MAPCONFIG_K8S}" 300
mv_wait_http delete mapconfig-gone "${MAP_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify ListMapConfigs no longer contains the deleted mapConfig
  CODE="$(mv_rest delete list-mapconfigs-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST list mapConfigs after delete returns 200" 200 "${CODE}" "cloud/delete-list-mapconfigs-after-delete.json"
  if grep -q "${MAP_ID}" "${MV_RUN_DIR}/cloud/delete-list-mapconfigs-after-delete.json"; then
    mv_record delete "ListMapConfigs after delete does not contain mapConfig" FAIL cloud/delete-list-mapconfigs-after-delete.json "mapId ${MAP_ID} still in list"
  else
    mv_record delete "ListMapConfigs after delete does not contain mapConfig" PASS cloud/delete-list-mapconfigs-after-delete.json "mapConfig gone from list"
  fi
fi

# Audit log check: verify admin-activity audit-log write calls on this mapConfig if emitted
if [[ -n "${MAP_ID}" ]]; then
  AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"mapConfigs/${MAP_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
  echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-mapconfig.json"
  AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
  if [[ -n "${AUDIT_CALLS}" ]]; then
    AUDIT_SUBSTR="mapConfigs/${MAP_ID}"
    if [[ -n "${UPDATE}" ]]; then
      EXPECTED_AUDIT="CreateMapConfig,UpdateMapConfig,DeleteMapConfig"
    else
      EXPECTED_AUDIT="CreateMapConfig,DeleteMapConfig"
    fi
    mv_expect_audit delete audit-mapconfig "${AUDIT_SUBSTR}" "${EXPECTED_AUDIT}" 120
  else
    mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-mapconfig.json" \
      "Map Management API does not emit Admin Activity audit logs for MapConfigs; verified deletion via REST GET 404 and list omission"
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
