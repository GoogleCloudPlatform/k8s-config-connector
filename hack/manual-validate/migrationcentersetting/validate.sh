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

# Human-style validation of the MigrationCenterSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/migrationcentersetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the migrationcentersetting-maximal test fixture)
#   FUNCTIONAL=1     run functional check (query preference sets and verify active preference set)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/migrationcenter/v1alpha1/migrationcentersetting/migrationcentersetting-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MigrationCenterSetting
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

# Derive names from the rendered manifests so out-of-band checks never ask KCC.
SETTING_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
SETTING_K8S="${SETTING_K8S:-migrationcentersetting-${MV_UNIQUE_ID}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
LOCATION="${LOCATION:-us-central1}"

MC_BASE="https://migrationcenter.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
SETTINGS_URL="${MC_BASE}/settings"
PREFSET_URL_PREFIX="${MC_BASE}/preferenceSets"

# Extract dependency preference set names if present
PREFSET_NAMES=()
if [[ -n "${DEPS}" ]]; then
  mapfile -t PREFSET_NAMES < <(grep -E '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" )
fi
PREFSET1_K8S="${PREFSET_NAMES[0]:-prefset1-${MV_UNIQUE_ID}}"
PREFSET2_K8S="${PREFSET_NAMES[1]:-prefset2-${MV_UNIQUE_ID}}"
PREFSET1_URL="${PREFSET_URL_PREFIX}/${PREFSET1_K8S}"
PREFSET2_URL="${PREFSET_URL_PREFIX}/${PREFSET2_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get migrationcentersetting "${SETTING_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup MigrationCenterSetting "${SETTING_K8S}" 300
    for (( i=${#PREFSET_NAMES[@]}-1; i>=0; i-- )); do
      local p_name="${PREFSET_NAMES[i]}"
      mv_kubectl get migrationcenterpreferenceset "${p_name}" >/dev/null 2>&1 && \
        mv_delete cleanup MigrationCenterPreferenceSet "${p_name}" 300
    done
  fi

  # Leak check singleton settings: should return HTTP 200, but preferenceSet should be empty/null
  local scode
  scode="$(mv_rest cleanup leakcheck-settings GET "${SETTINGS_URL}")"
  if [[ "${scode}" == "200" ]]; then
    local pset
    pset="$(jq -r '.preferenceSet // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-settings.json")"
    if [[ -z "${pset}" ]]; then
      mv_record cleanup "no leaked GCP resources (preferenceSet cleared on singleton settings)" PASS cloud/cleanup-leakcheck-settings.json "HTTP 200; preferenceSet is empty"
    else
      mv_record cleanup "no leaked GCP resources (preferenceSet cleared on singleton settings)" FAIL cloud/cleanup-leakcheck-settings.json "preferenceSet still set to ${pset}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (settings endpoint check)" FAIL cloud/cleanup-leakcheck-settings.json "HTTP ${scode}"
  fi

  # Leak check dependency preference sets
  for p_name in "${PREFSET_NAMES[@]}"; do
    local p_url="${PREFSET_URL_PREFIX}/${p_name}"
    local pcode
    pcode="$(mv_rest cleanup "leakcheck-${p_name}" GET "${p_url}")"
    if [[ "${pcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (${p_name} gone)" PASS "cloud/cleanup-leakcheck-${p_name}.json" "HTTP 404"
    elif [[ "${pcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (${p_name} gone)" FAIL "cloud/cleanup-leakcheck-${p_name}.json" "could not verify (HTTP ${pcode}); check manually: ${p_url}"
    else
      mv_record cleanup "no leaked GCP resources (${p_name} gone)" FAIL "cloud/cleanup-leakcheck-${p_name}.json" "HTTP ${pcode}; clean up manually: DELETE ${p_url}"
    fi
  done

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
mv_enable_apis setup migrationcenter.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  for p_name in "${PREFSET_NAMES[@]}"; do
    mv_wait_ready deps MigrationCenterPreferenceSet "${p_name}" 300
    mv_wait_http deps "${p_name}" "${PREFSET_URL_PREFIX}/${p_name}" 200
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create MigrationCenterSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create MigrationCenterSetting "${SETTING_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create settings "${SETTINGS_URL}" 200

# Compare spec fields to cloud settings
mv_expect_jq create "cloud settings name matches project and location" \
  "${MV_RUN_DIR}/cloud/create-settings.json" \
  "(.name // \"\" | endswith(\"/locations/${LOCATION}/settings\")) | tostring" "true"

WANT_PREFSET_NAME="$(jq -r '.spec.preferenceSetRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_PREFSET_NAME}" ]]; then
  mv_expect_jq create "cloud preferenceSet ends with ${WANT_PREFSET_NAME}" \
    "${MV_RUN_DIR}/cloud/create-settings.json" \
    "(.preferenceSet // \"\" | endswith(\"/preferenceSets/${WANT_PREFSET_NAME}\")) | tostring" "true"
else
  mv_expect_jq create "cloud preferenceSet is empty when not specified in spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" \
    "(.preferenceSet // \"\")" ""
fi

mv_record create "gcloud CLI surface" INFO "" "GCP does not provide a gcloud CLI surface for Migration Center Settings; verified via REST GET"

# Functional check: verify the active preference set in settings can be retrieved and matches expectations
if [[ "${FUNCTIONAL}" == "1" && -n "${WANT_PREFSET_NAME}" ]]; then
  ACTUAL_PREFSET="$(jq -r '.preferenceSet // empty' "${MV_RUN_DIR}/cloud/create-settings.json")"
  fcode="$(mv_rest create get-active-prefset GET "https://migrationcenter.googleapis.com/v1/${ACTUAL_PREFSET}")"
  mv_expect_http create "REST GET active preferenceSet from settings responds 200" 200 "${fcode}" "cloud/create-get-active-prefset.json"
  mv_expect_jq create "active preferenceSet displayName matches dependency" \
    "${MV_RUN_DIR}/cloud/create-get-active-prefset.json" '.displayName' "Preference Set 1"

  lcode="$(mv_rest create list-prefsets GET "${PREFSET_URL_PREFIX}")"
  mv_expect_http create "REST GET list preferenceSets responds 200" 200 "${lcode}" "cloud/create-list-prefsets.json"
  mv_expect_jq create "active preferenceSet exists in list of preferenceSets" \
    "${MV_RUN_DIR}/cloud/create-list-prefsets.json" \
    "([.preferenceSets[]? | select(.name==\"${ACTUAL_PREFSET}\")] | length > 0) | tostring" "true"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update MigrationCenterSetting "${SETTING_K8S}" 300
  SNAP_UPD="$(mv_snapshot update MigrationCenterSetting "${SETTING_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update settings "${SETTINGS_URL}" 200

  UPD_PREFSET_NAME="$(jq -r '.spec.preferenceSetRef.name // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_PREFSET_NAME}" ]]; then
    mv_expect_jq update "cloud preferenceSet ends with ${UPD_PREFSET_NAME}" \
      "${MV_RUN_DIR}/cloud/update-settings.json" \
      "(.preferenceSet // \"\" | endswith(\"/preferenceSets/${UPD_PREFSET_NAME}\")) | tostring" "true"

    if [[ "${FUNCTIONAL}" == "1" ]]; then
      UPD_PREFSET="$(jq -r '.preferenceSet // empty' "${MV_RUN_DIR}/cloud/update-settings.json")"
      fcode_upd="$(mv_rest update get-active-prefset GET "https://migrationcenter.googleapis.com/v1/${UPD_PREFSET}")"
      mv_expect_http update "REST GET updated preferenceSet from settings responds 200" 200 "${fcode_upd}" "cloud/update-get-active-prefset.json"
      mv_expect_jq update "updated preferenceSet displayName matches dependency" \
        "${MV_RUN_DIR}/cloud/update-get-active-prefset.json" '.displayName' "Preference Set 2"
      mv_record update "preferenceSet changed from prefset1 to prefset2" PASS "cloud/update-settings.json" "${ACTUAL_PREFSET} -> ${UPD_PREFSET}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady MigrationCenterSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MigrationCenterSetting "${SETTING_K8S}" 300

del_code="$(mv_rest delete settings GET "${SETTINGS_URL}")"
mv_expect_http delete "REST GET settings responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-settings.json"
mv_expect_jq delete "preferenceSet cleared on settings in GCP" \
  "${MV_RUN_DIR}/cloud/delete-settings.json" "(.preferenceSet // \"\")" ""
mv_record delete "MigrationCenterSetting deletion lifecycle in GCP" INFO "cloud/delete-settings.json" \
  "GCP Migration Center API does not support deleting Settings (singleton resource). KCC clears preference_set on deletion."

EXPECTED_AUDIT="UpdateSettings,UpdateSettings"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  EXPECTED_AUDIT="UpdateSettings,UpdateSettings,UpdateSettings"
fi
mv_expect_audit delete audit-settings "locations/${LOCATION}/settings" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  for (( i=${#PREFSET_NAMES[@]}-1; i>=0; i-- )); do
    p_name="${PREFSET_NAMES[i]}"
    mv_delete teardown MigrationCenterPreferenceSet "${p_name}" 300
    mv_wait_http teardown "${p_name}" "${PREFSET_URL_PREFIX}/${p_name}" 404
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
