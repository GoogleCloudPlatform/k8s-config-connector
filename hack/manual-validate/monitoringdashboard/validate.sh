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

# Human-style validation of the MonitoringDashboard controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/monitoringdashboard/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: basic monitoringdashboard test fixture)
#   FUNCTIONAL=1     run functional check (gcloud list and describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/monitoring/v1beta1/monitoringdashboard/monitoringdashboardbasic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MonitoringDashboard
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command, exit_code lines, and gcloud warnings to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '/^\$ /d' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING/d' -e '/^Using endpoint/d' "${src}" >"${dst}"
}

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

DASHBOARD_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"

DASHBOARD_ID=""
DASHBOARD_NAME=""
DASHBOARD_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get monitoringdashboard "${DASHBOARD_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup MonitoringDashboard "${DASHBOARD_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies if any exist
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  # Leak check: verify GCP resource is deleted
  if [[ -n "${DASHBOARD_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-dashboard GET "${DASHBOARD_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (dashboard gone)" PASS cloud/cleanup-leakcheck-dashboard.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (dashboard gone)" FAIL cloud/cleanup-leakcheck-dashboard.json \
        "could not verify (HTTP ${code}); check manually: gcloud monitoring dashboards describe '${DASHBOARD_ID}' --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (dashboard gone)" FAIL cloud/cleanup-leakcheck-dashboard.json \
        "HTTP ${code}; clean up manually: gcloud monitoring dashboards delete '${DASHBOARD_ID}' --project=${GCP_PROJECT_ID} --quiet"
    fi
  elif [[ -n "${DASHBOARD_ID}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-dashboard GET "https://monitoring.googleapis.com/v1/projects/${GCP_PROJECT_ID}/dashboards/${DASHBOARD_ID}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (dashboard gone)" PASS cloud/cleanup-leakcheck-dashboard.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (dashboard gone)" FAIL cloud/cleanup-leakcheck-dashboard.json "HTTP ${code}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (no dashboard created)" PASS "" "no dashboard ID"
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
# Setup APIs and environment
# ---------------------------------------------------------------------------
mv_enable_apis setup monitoring.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for any dependency resources if specified
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create MonitoringDashboard "${DASHBOARD_K8S}" 300
SNAP="$(mv_snapshot create MonitoringDashboard "${DASHBOARD_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"

DASHBOARD_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
STATUS_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"

if [[ -z "${DASHBOARD_ID}" && -n "${STATUS_EXT_REF}" ]]; then
  DASHBOARD_ID="${STATUS_EXT_REF##*/}"
fi

if [[ -z "${DASHBOARD_ID}" ]]; then
  mv_record create "dashboard ID discovered" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "unable to determine dashboard ID"
  exit 1
fi
mv_record create "dashboard ID discovered" PASS "${SNAP#"${MV_RUN_DIR}"/}" "dashboardID=${DASHBOARD_ID}"

# URL for REST calls (projects/${GCP_PROJECT_ID}/dashboards/${DASHBOARD_ID})
DASHBOARD_URL="https://monitoring.googleapis.com/v1/projects/${GCP_PROJECT_ID}/dashboards/${DASHBOARD_ID}"
EXPECTED_EXT_REF="projects/${GCP_PROJECT_ID}/dashboards/${DASHBOARD_ID}"

# Verify status.externalRef matches canonical resource format
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_EXT_REF:-<none>}"
mv_expect_eq create "status.externalRef matches canonical format" "${EXPECTED_EXT_REF}" "${STATUS_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Verify cloud REST GET returns 200
mv_wait_http create dashboard "${DASHBOARD_URL}" 200 120

# Spec field comparisons against cloud REST response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-dashboard.json" \
    '.displayName' "${WANT_DISPLAY_NAME}"
fi

# Compare column layout widget titles and types if present
if jq -e '.spec.columnLayout.columns[0].widgets' "${SNAP}" >/dev/null 2>&1; then
  WANT_WIDGET_COUNT="$(jq '.spec.columnLayout.columns[0].widgets | length' "${SNAP}")"
  mv_expect_jq create "cloud columnLayout widget count matches spec" "${MV_RUN_DIR}/cloud/create-dashboard.json" \
    '(.columnLayout.columns[0].widgets // []) | length' "${WANT_WIDGET_COUNT}"

  WANT_WIDGET1_TITLE="$(jq -r '.spec.columnLayout.columns[0].widgets[0].title // empty' "${SNAP}")"
  if [[ -n "${WANT_WIDGET1_TITLE}" ]]; then
    mv_expect_jq create "cloud widget 1 title matches spec" "${MV_RUN_DIR}/cloud/create-dashboard.json" \
      '.columnLayout.columns[0].widgets[0].title' "${WANT_WIDGET1_TITLE}"
  fi
fi

# Compare grid layout widgets if present
if jq -e '.spec.gridLayout.widgets' "${SNAP}" >/dev/null 2>&1; then
  WANT_GRID_COUNT="$(jq '.spec.gridLayout.widgets | length' "${SNAP}")"
  mv_expect_jq create "cloud gridLayout widget count matches spec" "${MV_RUN_DIR}/cloud/create-dashboard.json" \
    '(.gridLayout.widgets // []) | length' "${WANT_GRID_COUNT}"
fi

# Compare row layout if present
if jq -e '.spec.rowLayout.rows' "${SNAP}" >/dev/null 2>&1; then
  WANT_ROW_COUNT="$(jq '.spec.rowLayout.rows | length' "${SNAP}")"
  mv_expect_jq create "cloud rowLayout row count matches spec" "${MV_RUN_DIR}/cloud/create-dashboard.json" \
    '(.rowLayout.rows // []) | length' "${WANT_ROW_COUNT}"
fi

# Out of band gcloud describe
mv_cli create gcloud-describe -- gcloud monitoring dashboards describe "${DASHBOARD_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -s "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ]]; then
  mv_expect_jq create "gcloud describe displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

# Functional check: gcloud monitoring dashboards list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud monitoring dashboards list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  mv_expect_jq create "functional check: gcloud list includes dashboard ID" \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
    "([.[] | select(.name | endswith(\"/${DASHBOARD_ID}\"))] | length > 0) | tostring" "true"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update MonitoringDashboard "${DASHBOARD_K8S}" 300
  SNAP_UP="$(mv_snapshot update MonitoringDashboard "${DASHBOARD_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UP}" '.metadata.generation' "${WANT_GEN}"

  STATUS_EXT_REF_UP="$(jq -r '.status.externalRef // empty' "${SNAP_UP}")"
  mv_record update "status.externalRef" INFO "${SNAP_UP#"${MV_RUN_DIR}"/}" "${STATUS_EXT_REF_UP:-<none>}"
  mv_expect_eq update "status.externalRef preserved on update" "${EXPECTED_EXT_REF}" "${STATUS_EXT_REF_UP}" "${SNAP_UP#"${MV_RUN_DIR}"/}"

  mv_wait_http update dashboard "${DASHBOARD_URL}" 200 120

  WANT_DISPLAY_NAME_UPD="$(jq -r '.spec.displayName // empty' "${SNAP_UP}")"
  if [[ -n "${WANT_DISPLAY_NAME_UPD}" ]]; then
    mv_expect_jq update "cloud displayName updated to spec" "${MV_RUN_DIR}/cloud/update-dashboard.json" \
      '.displayName' "${WANT_DISPLAY_NAME_UPD}"
  fi

  # Verify via gcloud describe
  mv_cli update gcloud-describe -- gcloud monitoring dashboards describe "${DASHBOARD_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -s "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" ]]; then
    mv_expect_jq update "gcloud describe displayName reflects update" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME_UPD}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-list -- gcloud monitoring dashboards list --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list.json"
    mv_expect_jq update "functional check: gcloud list finds updated displayName" \
      "${MV_RUN_DIR}/cloud/update-gcloud-list.json" \
      "([.[] | select((.name | endswith(\"/${DASHBOARD_ID}\")) and (.displayName == \"${WANT_DISPLAY_NAME_UPD}\"))] | length > 0) | tostring" "true"
  fi
fi

# --- Phase: steady state (no flapping, observedGeneration == generation) -----
sleep 20
SNAP_STEADY="$(mv_snapshot steady MonitoringDashboard "${DASHBOARD_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MonitoringDashboard "${DASHBOARD_K8S}" 300
mv_wait_http delete dashboard-gone "${DASHBOARD_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud monitoring dashboards list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  mv_expect_jq delete "functional check: gcloud list confirms dashboard is gone" \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" \
    "([.[] | select(.name | endswith(\"/${DASHBOARD_ID}\"))] | length == 0) | tostring" "true"
fi

# Audit log check: verify admin-activity audit-log write calls on this dashboard.
# In Monitoring API, CreateDashboard sets protoPayload.resourceName to the parent project
# ("projects/{project}"), while response.name contains "dashboards/{dashboardID}".
# UpdateDashboard and DeleteDashboard set protoPayload.resourceName to "projects/{project}/dashboards/{dashboardID}".
# Also, after CreateDashboard, KCC acquires spec.resourceID, bumping generation and causing an
# initial UpdateDashboard reconciliation (as documented in changedetection.go).
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateDashboard,UpdateDashboard,UpdateDashboard,DeleteDashboard"
else
  EXPECTED_AUDIT="CreateDashboard,UpdateDashboard,DeleteDashboard"
fi

AUDIT_SUBSTR="dashboards/${DASHBOARD_ID}\" OR protoPayload.response.name:\"dashboards/${DASHBOARD_ID}"
mv_expect_audit delete audit-dashboard "${AUDIT_SUBSTR}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply teardown "${DEPS}"
  # Delete dependencies if any exist
fi
