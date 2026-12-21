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

# Human-style validation of the AccessApprovalSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/accessapprovalsetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the accessapprovalsetting-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (service account and approval requests)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/accessapproval/v1alpha1/accessapprovalsetting/accessapprovalsetting-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AccessApprovalSetting
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

SETTING_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SETTING_K8S="${SETTING_K8S:-accessapprovalsetting-maximal-${MV_UNIQUE_ID}}"

SETTINGS_URL="https://accessapproval.googleapis.com/v1/projects/${GCP_PROJECT_ID}/accessApprovalSettings"
SERVICE_ACCOUNT_URL="https://accessapproval.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccount"
REQUESTS_URL="https://accessapproval.googleapis.com/v1/projects/${GCP_PROJECT_ID}/approvalRequests"

cli_json() {
  local file="$1"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${file}"
}

wait_for_settings() {
  local phase="$1" label="$2" want_emails="$3" timeout="${4:-120}" start code got
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${SETTINGS_URL}")"
    if [[ "${code}" == "200" ]]; then
      got="$(jq -r '[.notificationEmails[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/${phase}-${label}.json" 2>/dev/null || echo '')"
      if [[ "${want_emails}" == "<cleared>" ]]; then
        if [[ "${got}" != *"${MV_UNIQUE_ID}"* ]]; then
          break
        fi
      else
        if [[ "${got}" == "${want_emails}" ]]; then
          break
        fi
      fi
    fi
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
}

wait_for_gcloud_settings() {
  local phase="$1" label="$2" want_emails="$3" timeout="${4:-60}" start got
  start=$(date +%s)
  while :; do
    mv_cli "${phase}" "${label}" -- gcloud access-approval settings get --project="${GCP_PROJECT_ID}" --format=json || true
    got="$(cli_json "${MV_RUN_DIR}/cloud/${phase}-${label}.txt" | jq -r '[.notificationEmails[]?] | sort | join(",")' 2>/dev/null || echo '')"
    if [[ "${want_emails}" == "<cleared>" ]]; then
      if [[ "${got}" != *"${MV_UNIQUE_ID}"* ]]; then
        break
      fi
    else
      if [[ "${got}" == "${want_emails}" ]]; then
        break
      fi
    fi
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get accessapprovalsetting "${SETTING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup AccessApprovalSetting "${SETTING_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  wait_for_settings cleanup leakcheck-settings "<cleared>" 60
  local leak_emails
  leak_emails="$(jq -r '[.notificationEmails[]?] | join(",")' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-settings.json" 2>/dev/null || echo '')"
  if [[ "${leak_emails}" == *"${MV_UNIQUE_ID}"* ]]; then
    mv_record cleanup "no leaked GCP resources (settings clean)" FAIL cloud/cleanup-leakcheck-settings.json \
      "settings still contain test emails: ${leak_emails}; clean up manually: gcloud access-approval settings delete --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (settings clean)" PASS cloud/cleanup-leakcheck-settings.json "settings contain no test emails"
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
mv_enable_apis setup accessapproval.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AccessApprovalSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create AccessApprovalSetting "${SETTING_K8S}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
if [[ -n "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
else
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
fi
mv_expect_eq create "status.externalRef matches project settings path" "projects/${GCP_PROJECT_ID}/accessApprovalSettings" "${EXTERNAL_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

WANT_EMAILS="$(jq -r '[.spec.notificationEmails[]?] | sort | join(",")' "${SNAP}")"
wait_for_settings create settings "${WANT_EMAILS}" 120
del_code="$(tail -n1 "${MV_RUN_DIR}/cloud/requests.txt" | awk '{print $NF}' || echo 200)"
mv_expect_http create "REST GET settings returns 200" 200 "${del_code}" "cloud/create-settings.json"

# Compare spec fields to cloud settings
mv_expect_jq create "cloud settings name matches project" "${MV_RUN_DIR}/cloud/create-settings.json" '.name' "projects/${GCP_PROJECT_ID}/accessApprovalSettings"

GOT_EMAILS="$(jq -r '[.notificationEmails[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-settings.json")"
mv_expect_eq create "cloud notificationEmails matches spec" "${WANT_EMAILS}" "${GOT_EMAILS}" cloud/create-settings.json

WANT_PRODUCT="$(jq -r '.spec.enrolledServices[0].cloudProduct // empty' "${SNAP}")"
if [[ -n "${WANT_PRODUCT}" ]]; then
  GOT_PRODUCT="$(jq -r '.enrolledServices[0].cloudProduct // empty' "${MV_RUN_DIR}/cloud/create-settings.json")"
  mv_expect_eq create "cloud enrolledServices[0].cloudProduct matches spec" "${WANT_PRODUCT}" "${GOT_PRODUCT}" cloud/create-settings.json
fi

WANT_LEVEL="$(jq -r '.spec.enrolledServices[0].enrollmentLevel // empty' "${SNAP}")"
if [[ -n "${WANT_LEVEL}" ]]; then
  GOT_LEVEL="$(jq -r '.enrolledServices[0].enrollmentLevel // empty' "${MV_RUN_DIR}/cloud/create-settings.json")"
  mv_expect_eq create "cloud enrolledServices[0].enrollmentLevel matches spec" "${WANT_LEVEL}" "${GOT_LEVEL}" cloud/create-settings.json
fi

# gcloud describe check (polling with bounded timeout for eventual consistency)
wait_for_gcloud_settings create gcloud-settings-get "${WANT_EMAILS}" 60
GOT_GCLOUD_EMAILS="$(cli_json "${MV_RUN_DIR}/cloud/create-gcloud-settings-get.txt" | jq -r '[.notificationEmails[]?] | sort | join(",")' 2>/dev/null || echo '')"
mv_expect_eq create "gcloud access-approval settings get notificationEmails match spec" "${WANT_EMAILS}" "${GOT_GCLOUD_EMAILS}" cloud/create-gcloud-settings-get.txt

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  sa_code="$(mv_rest create get-service-account GET "${SERVICE_ACCOUNT_URL}")"
  mv_expect_http create "REST get access approval service account responds 200" 200 "${sa_code}" "cloud/create-get-service-account.json"
  mv_expect_jq create "service account email is populated" "${MV_RUN_DIR}/cloud/create-get-service-account.json" '(.accountEmail | length > 0) | tostring' "true"

  mv_cli create gcloud-service-account-get -- gcloud access-approval service-account get --project="${GCP_PROJECT_ID}" --format=json
  WANT_SA_EMAIL="$(jq -r '.accountEmail // empty' "${MV_RUN_DIR}/cloud/create-get-service-account.json")"
  GOT_GCLOUD_SA_EMAIL="$(cli_json "${MV_RUN_DIR}/cloud/create-gcloud-service-account-get.txt" | jq -r '.accountEmail // empty' 2>/dev/null || echo '')"
  mv_expect_eq create "gcloud service account matches REST service account" "${WANT_SA_EMAIL}" "${GOT_GCLOUD_SA_EMAIL}" cloud/create-gcloud-service-account-get.txt

  req_code="$(mv_rest create list-approval-requests GET "${REQUESTS_URL}")"
  mv_expect_http create "REST list approval requests responds 200" 200 "${req_code}" "cloud/create-list-approval-requests.json"

  mv_cli create gcloud-requests-list -- gcloud access-approval requests list --project="${GCP_PROJECT_ID}" --format=json
  GOT_GCLOUD_REQ_TYPE="$(cli_json "${MV_RUN_DIR}/cloud/create-gcloud-requests-list.txt" | jq -r 'type == "array" | tostring' 2>/dev/null || echo '')"
  mv_expect_eq create "gcloud requests list responds with array" "true" "${GOT_GCLOUD_REQ_TYPE}" cloud/create-gcloud-requests-list.txt
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AccessApprovalSetting "${SETTING_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AccessApprovalSetting "${SETTING_K8S}")"

  GEN="$(jq -r '.metadata.generation' "${SNAP_UPD}")"
  OBS_GEN="$(jq -r '.status.observedGeneration' "${SNAP_UPD}")"
  if [[ "${GEN}" -gt 1 && "${GEN}" == "${OBS_GEN}" ]]; then
    mv_record update "generation advanced and reconciled" PASS "${SNAP_UPD#"${MV_RUN_DIR}"/}" "generation=${GEN}"
  else
    mv_record update "generation advanced and reconciled" FAIL "${SNAP_UPD#"${MV_RUN_DIR}"/}" "gen=${GEN}, obsGen=${OBS_GEN}"
  fi

  WANT_UPD_EMAILS="$(jq -r '[.spec.notificationEmails[]?] | sort | join(",")' "${SNAP_UPD}")"
  wait_for_settings update settings "${WANT_UPD_EMAILS}" 120
  del_code="$(tail -n1 "${MV_RUN_DIR}/cloud/requests.txt" | awk '{print $NF}' || echo 200)"
  mv_expect_http update "REST GET settings returns 200" 200 "${del_code}" "cloud/update-settings.json"

  GOT_UPD_EMAILS="$(jq -r '[.notificationEmails[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-settings.json")"
  mv_expect_eq update "cloud notificationEmails updated to new spec" "${WANT_UPD_EMAILS}" "${GOT_UPD_EMAILS}" cloud/update-settings.json

  if [[ "${GOT_UPD_EMAILS}" != "${GOT_EMAILS}" ]]; then
    mv_record update "cloud notificationEmails changed between create and update" PASS cloud/update-settings.json "${GOT_EMAILS} -> ${GOT_UPD_EMAILS}"
  else
    mv_record update "cloud notificationEmails changed between create and update" FAIL cloud/update-settings.json "did not change: ${GOT_EMAILS}"
  fi

  if [[ -n "${WANT_PRODUCT}" ]]; then
    mv_expect_eq update "cloud enrolledServices[0].cloudProduct still matches spec" "${WANT_PRODUCT}" \
      "$(jq -r '.enrolledServices[0].cloudProduct // empty' "${MV_RUN_DIR}/cloud/update-settings.json")" cloud/update-settings.json
  fi
  if [[ -n "${WANT_LEVEL}" ]]; then
    mv_expect_eq update "cloud enrolledServices[0].enrollmentLevel still matches spec" "${WANT_LEVEL}" \
      "$(jq -r '.enrolledServices[0].enrollmentLevel // empty' "${MV_RUN_DIR}/cloud/update-settings.json")" cloud/update-settings.json
  fi

  wait_for_gcloud_settings update gcloud-settings-get "${WANT_UPD_EMAILS}" 60
  GOT_GCLOUD_UPD_EMAILS="$(cli_json "${MV_RUN_DIR}/cloud/update-gcloud-settings-get.txt" | jq -r '[.notificationEmails[]?] | sort | join(",")' 2>/dev/null || echo '')"
  mv_expect_eq update "gcloud access-approval settings get matches updated notificationEmails" \
    "${WANT_UPD_EMAILS}" \
    "${GOT_GCLOUD_UPD_EMAILS}" \
    cloud/update-gcloud-settings-get.txt

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    req_up_code="$(mv_rest update list-approval-requests GET "${REQUESTS_URL}")"
    mv_expect_http update "REST list approval requests responds 200 after update" 200 "${req_up_code}" "cloud/update-list-approval-requests.json"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AccessApprovalSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AccessApprovalSetting "${SETTING_K8S}" 300

wait_for_settings delete settings "<cleared>" 120
del_code="$(tail -n1 "${MV_RUN_DIR}/cloud/requests.txt" | awk '{print $NF}' || echo 200)"
mv_expect_http delete "REST GET settings responds 200 after delete" 200 "${del_code}" "cloud/delete-settings.json"

REMAINING_EMAILS="$(jq -r '[.notificationEmails[]?] | join(",")' "${MV_RUN_DIR}/cloud/delete-settings.json" 2>/dev/null || echo '')"
if [[ "${REMAINING_EMAILS}" == *"${MV_UNIQUE_ID}"* ]]; then
  mv_record delete "cloud notificationEmails cleared after delete" FAIL cloud/delete-settings.json "still has: ${REMAINING_EMAILS}"
else
  mv_record delete "cloud notificationEmails cleared after delete" PASS cloud/delete-settings.json "notificationEmails cleared"
fi

# Audit logs check: verify exact ordered Admin Activity methods
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateAccessApprovalSettings,UpdateAccessApprovalSettings,DeleteAccessApprovalSettings"
else
  EXPECTED_AUDIT="UpdateAccessApprovalSettings,DeleteAccessApprovalSettings"
fi
mv_expect_audit delete audit-settings "projects/${GCP_PROJECT_ID}/accessApprovalSettings" "${EXPECTED_AUDIT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  req_del_code="$(mv_rest delete list-approval-requests GET "${REQUESTS_URL}")"
  mv_expect_http delete "REST list approval requests responds 200 after delete" 200 "${req_del_code}" "cloud/delete-list-approval-requests.json"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
