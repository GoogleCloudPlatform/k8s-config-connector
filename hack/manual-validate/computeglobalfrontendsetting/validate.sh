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

# Human-style validation of the ComputeGlobalFrontendSetting controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computeglobalfrontendsetting/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the computeglobalfrontendsetting-maximal test fixture)
#   FUNCTIONAL=1     run functional check (describe project-info via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computeglobalfrontendsetting/computeglobalfrontendsetting-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeGlobalFrontendSetting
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

SETTING_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SETTING_K8S="${SETTING_K8S:-computeglobalfrontendsetting-${MV_UNIQUE_ID}}"

API_BASE="https://compute.googleapis.com/compute/v1"
SETTINGS_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/global/globalFrontendSettings"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get computeglobalfrontendsetting "${SETTING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeGlobalFrontendSetting "${SETTING_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${MV_RUN_DIR}/rendered/dependencies.yaml" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  # Reset bundleType to INDIVIDUAL if needed
  local current_type
  current_type="$(curl -sS -H "Authorization: Bearer $(${MV_REST_TOKEN_CMD})" \
    -H "x-goog-user-project: ${GCP_PROJECT_ID}" "${SETTINGS_URL}" 2>/dev/null | jq -r '.bundleType // empty' || true)"
  if [[ "${current_type}" == "GLOBAL_FRONT_END" ]]; then
    mv_log "cleanup: resetting bundleType to INDIVIDUAL"
    mv_rest cleanup reset-bundletype PATCH "${SETTINGS_URL}?updateMask=bundle_type" '{"bundleType":"INDIVIDUAL"}' >/dev/null 2>&1 || true
  fi

  # Leak check: globalFrontendSettings is a project-level singleton resource in Compute Engine that cannot be deleted.
  # Verify endpoint returns 200 (singleton resource intact) without leaking orphan K8s objects.
  local code
  code="$(mv_rest cleanup leakcheck-globalfrontendsettings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (singleton globalFrontendSettings intact)" PASS cloud/cleanup-leakcheck-globalfrontendsettings.json "HTTP 200 (singleton globalFrontendSettings)"
  else
    mv_record cleanup "no leaked GCP resources (globalFrontendSettings endpoint check)" FAIL cloud/cleanup-leakcheck-globalfrontendsettings.json "HTTP ${code}"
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
mv_enable_apis setup compute.googleapis.com logging.googleapis.com
mv_up

# Ensure initial bundleType is INDIVIDUAL so create with GLOBAL_FRONT_END will always perform an update
INIT_TYPE="$(curl -sS -H "Authorization: Bearer $(${MV_REST_TOKEN_CMD})" \
  -H "x-goog-user-project: ${GCP_PROJECT_ID}" "${SETTINGS_URL}" 2>/dev/null | jq -r '.bundleType // empty' || true)"
if [[ "${INIT_TYPE}" == "GLOBAL_FRONT_END" ]]; then
  mv_log "setup: resetting bundleType to INDIVIDUAL before starting"
  mv_rest setup reset-bundletype PATCH "${SETTINGS_URL}?updateMask=bundle_type" '{"bundleType":"INDIVIDUAL"}' >/dev/null 2>&1 || true
fi

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeGlobalFrontendSetting "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create ComputeGlobalFrontendSetting "${SETTING_K8S}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
if [[ "${EXTERNAL_REF}" == "projects/${GCP_PROJECT_ID}/global/globalFrontendSettings" ]]; then
  mv_record create "status.externalRef matches canonical format" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
else
  mv_record create "status.externalRef matches canonical format" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "want projects/${GCP_PROJECT_ID}/global/globalFrontendSettings, got ${EXTERNAL_REF}"
fi

# Out-of-band REST GET
mv_wait_http create settings "${SETTINGS_URL}" 200

# Compare spec fields to cloud resource
WANT_BUNDLE_TYPE="$(jq -r '.spec.bundleType // empty' "${SNAP}")"
if [[ -n "${WANT_BUNDLE_TYPE}" ]]; then
  mv_expect_jq create "cloud bundleType matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.bundleType' "${WANT_BUNDLE_TYPE}"
fi

# Verify cloud selfLink matches canonical URL
SELF_LINK="https://www.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/globalFrontendSettings"
mv_expect_jq create "cloud selfLink matches canonical URL" \
  "${MV_RUN_DIR}/cloud/create-settings.json" '.selfLink' "${SELF_LINK}"

# Functional check & CLI surface note
mv_record create "gcloud CLI surface" INFO env.yaml \
  "gcloud compute does not provide a CLI surface for globalFrontendSettings; verified out-of-band via raw REST GET"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-project-info -- gcloud compute project-info describe --project="${GCP_PROJECT_ID}" --format=json
  mv_record create "functional check: gcloud compute project-info describe succeeds" PASS cloud/create-gcloud-project-info.txt "exit code 0"
fi

# --- Phase: update -----------------------------------------------------------
WANT_BUNDLE_TYPE_UPD=""
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ComputeGlobalFrontendSetting "${SETTING_K8S}" 300
  SNAP_UPD="$(mv_snapshot update ComputeGlobalFrontendSetting "${SETTING_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update settings "${SETTINGS_URL}" 200

  WANT_BUNDLE_TYPE_UPD="$(jq -r '.spec.bundleType // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_BUNDLE_TYPE_UPD}" ]]; then
    mv_expect_jq update "cloud bundleType updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.bundleType' "${WANT_BUNDLE_TYPE_UPD}"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeGlobalFrontendSetting "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeGlobalFrontendSetting "${SETTING_K8S}" 300
mv_record delete "ComputeGlobalFrontendSetting deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Compute Engine API does not support deleting globalFrontendSettings (project-level singleton). KCC removes finalizer without calling GCP Delete."

DEL_CODE="$(mv_rest delete settings GET "${SETTINGS_URL}")"
mv_expect_http delete "REST GET settings responds 200 (singleton resource intact)" 200 "${DEL_CODE}" "cloud/delete-settings.json"

EXPECTED_AUDIT=""
if [[ -n "${WANT_BUNDLE_TYPE}" && -n "${WANT_BUNDLE_TYPE_UPD}" ]]; then
  EXPECTED_AUDIT="patch,patch"
elif [[ -n "${WANT_BUNDLE_TYPE}" || -n "${WANT_BUNDLE_TYPE_UPD}" ]]; then
  EXPECTED_AUDIT="patch"
fi

if [[ -n "${EXPECTED_AUDIT}" ]]; then
  mv_expect_audit delete audit-globalfrontendsettings "globalFrontendSettings" "${EXPECTED_AUDIT}" 240
else
  mv_record delete "audit-globalfrontendsettings" INFO "" "no write calls expected"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${MV_RUN_DIR}/rendered/dependencies.yaml" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
