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

# Human-style validation of the AdvisoryNotificationsSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/advisorynotificationssetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the advisorynotificationssetting-maximal test fixture)
#   FUNCTIONAL=0     skip the notification list check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/advisorynotifications/v1alpha1/advisorynotificationssetting/advisorynotificationssetting-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AdvisoryNotificationsSetting
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Names derived from the fixture and project number so out-of-band checks never ask KCC.
API_BASE="https://advisorynotifications.googleapis.com/v1"
SETTINGS_URL="${API_BASE}/projects/${GCP_PROJECT_NUMBER}/locations/global/settings"
NOTIFICATIONS_URL="${API_BASE}/projects/${GCP_PROJECT_NUMBER}/locations/global/notifications"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get advisorynotificationssetting "${SETTING_K8S}" >/dev/null 2>&1 && mv_delete cleanup AdvisoryNotificationsSetting "${SETTING_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-settings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    # settings is a singleton resource in GCP Advisory Notifications that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton settings intact)" PASS cloud/cleanup-leakcheck-settings.json "HTTP 200 (singleton settings)"
  else
    mv_record cleanup "no leaked GCP resources (settings endpoint check)" FAIL cloud/cleanup-leakcheck-settings.json "HTTP ${code}"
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
mv_enable_apis setup advisorynotifications.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
SETTING_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SETTING_K8S="${SETTING_K8S:-advisorynotificationssetting-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create AdvisoryNotificationsSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create AdvisoryNotificationsSetting "${SETTING_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.etag" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.etag // "<none>"' "${SNAP}")"

mv_wait_http create settings "${SETTINGS_URL}" 200

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud settings name contains location ${WANT_LOCATION}" "${MV_RUN_DIR}/cloud/create-settings.json" "(.name | contains(\"/locations/${WANT_LOCATION}/settings\")) | tostring" "true"
fi
mv_expect_jq create "cloud settings name contains project number" "${MV_RUN_DIR}/cloud/create-settings.json" "(.name | contains(\"projects/${GCP_PROJECT_NUMBER}/\")) | tostring" "true"

KEYS="$(jq -r '.spec.notificationSettings // {} | keys[]' "${SNAP}")"
for k in ${KEYS}; do
  WANT_ENABLED="$(jq -r --arg k "${k}" '(.spec.notificationSettings[$k].enabled // false) | tostring' "${SNAP}")"
  GOT_ENABLED="$(jq -r --arg k "${k}" '(.notificationSettings[$k].enabled // false) | tostring' "${MV_RUN_DIR}/cloud/create-settings.json")"
  mv_expect_eq create "cloud notificationSettings[${k}].enabled matches spec" "${WANT_ENABLED}" "${GOT_ENABLED}" cloud/create-settings.json
done

mv_record create "gcloud CLI surface" INFO "" "GCP does not provide a gcloud CLI surface for Advisory Notifications; verified via REST GET"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  code="$(mv_rest create functional-list-notifications GET "${NOTIFICATIONS_URL}")"
  mv_expect_http create "functional check: list notifications responds 200" 200 "${code}" "cloud/create-functional-list-notifications.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AdvisoryNotificationsSetting "${SETTING_K8S}" 300
  SNAP="$(mv_snapshot update AdvisoryNotificationsSetting "${SETTING_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update settings "${SETTINGS_URL}" 200

  if [[ -n "${WANT_LOCATION}" ]]; then
    mv_expect_jq update "cloud settings name contains location ${WANT_LOCATION}" "${MV_RUN_DIR}/cloud/update-settings.json" "(.name | contains(\"/locations/${WANT_LOCATION}/settings\")) | tostring" "true"
  fi
  mv_expect_jq update "cloud settings name contains project number" "${MV_RUN_DIR}/cloud/update-settings.json" "(.name | contains(\"projects/${GCP_PROJECT_NUMBER}/\")) | tostring" "true"

  KEYS="$(jq -r '.spec.notificationSettings // {} | keys[]' "${SNAP}")"
  for k in ${KEYS}; do
    WANT_ENABLED="$(jq -r --arg k "${k}" '(.spec.notificationSettings[$k].enabled // false) | tostring' "${SNAP}")"
    GOT_ENABLED="$(jq -r --arg k "${k}" '(.notificationSettings[$k].enabled // false) | tostring' "${MV_RUN_DIR}/cloud/update-settings.json")"
    mv_expect_eq update "cloud notificationSettings[${k}].enabled matches updated spec" "${WANT_ENABLED}" "${GOT_ENABLED}" cloud/update-settings.json
  done

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    code="$(mv_rest update functional-list-notifications GET "${NOTIFICATIONS_URL}")"
    mv_expect_http update "functional check: list notifications responds 200" 200 "${code}" "cloud/update-functional-list-notifications.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AdvisoryNotificationsSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AdvisoryNotificationsSetting "${SETTING_K8S}" 300
mv_record delete "AdvisoryNotificationsSetting deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Advisory Notifications API does not support deleting Settings (singleton resource). KCC removes finalizer without calling GCP Delete."

CREATE_HAS_SETTINGS="$(jq -r '.spec.notificationSettings // empty' "${MV_RUN_DIR}/k8s/create-advisorynotificationssetting-${SETTING_K8S}.json" 2>/dev/null || true)"
UPDATE_HAS_SETTINGS="$(jq -r '.spec.notificationSettings // empty' "${MV_RUN_DIR}/k8s/update-advisorynotificationssetting-${SETTING_K8S}.json" 2>/dev/null || true)"

EXPECTED_AUDIT="UpdateSettings"
if [[ -n "${CREATE_HAS_SETTINGS}" && -n "${UPDATE_HAS_SETTINGS}" ]]; then
  EXPECTED_AUDIT="UpdateSettings,UpdateSettings"
fi

mv_expect_audit delete audit-settings "locations/global/settings" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
