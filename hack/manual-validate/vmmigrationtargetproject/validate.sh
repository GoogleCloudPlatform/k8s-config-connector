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

# Human-style validation of the VMMigrationTargetProject controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vmmigrationtargetproject/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the vmmigrationtargetproject-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (gcloud and REST list target projects)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/vmmigration/v1alpha1/vmmigrationtargetproject/vmmigrationtargetproject-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VMMigrationTargetProject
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

# Resource identifiers derived from fixture
TARGETPROJECT_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-global}"
TARGETPROJECT_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
TARGETPROJECT_ID="${TARGETPROJECT_ID:-${TARGETPROJECT_K8S}}"

TARGETPROJECT_URL="https://vmmigration.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/targetProjects/${TARGETPROJECT_ID}"
TARGETPROJECT_LIST_URL="https://vmmigration.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/targetProjects"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/targetProjects/${TARGETPROJECT_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get vmmigrationtargetproject "${TARGETPROJECT_K8S}" >/dev/null 2>&1 && mv_delete cleanup VMMigrationTargetProject "${TARGETPROJECT_K8S}" 300
  fi

  if [[ -n "${TARGETPROJECT_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-targetproject GET "${TARGETPROJECT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (targetProject gone)" PASS cloud/cleanup-leakcheck-targetproject.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (targetProject gone)" FAIL cloud/cleanup-leakcheck-targetproject.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${TARGETPROJECT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (targetProject gone)" FAIL cloud/cleanup-leakcheck-targetproject.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${TARGETPROJECT_URL}"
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
mv_enable_apis setup vmmigration.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create VMMigrationTargetProject "${TARGETPROJECT_K8S}" 300
SNAP="$(mv_snapshot create VMMigrationTargetProject "${TARGETPROJECT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_PROJECT="$(jq -r '.spec.project // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

mv_wait_http create target-project "${TARGETPROJECT_URL}" 200

# Spec field assertions against cloud state
mv_expect_jq create "cloud name matches expected resource name" "${MV_RUN_DIR}/cloud/create-target-project.json" '.name' "${EXPECTED_NAME}"
if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-target-project.json" '.name | split("/")[3]' "${WANT_LOCATION}"
fi
if [[ -n "${WANT_PROJECT}" ]]; then
  mv_expect_jq create "cloud project matches spec" "${MV_RUN_DIR}/cloud/create-target-project.json" '.project' "${WANT_PROJECT}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-target-project.json" '.description' "${WANT_DESCRIPTION}"
fi

CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-target-project.json")"
UPDATE_TIME="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/create-target-project.json")"
mv_record create "cloud createTime and updateTime" INFO cloud/create-target-project.json "createTime=${CREATE_TIME} updateTime=${UPDATE_TIME}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud migration vms target-projects list
  mv_cli create gcloud-list-target-projects -- gcloud migration vms target-projects list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-target-projects.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-target-projects.json"
  if jq -e --arg name "${EXPECTED_NAME}" '[.[]? | select(.name==$name)] | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list-target-projects.json" >/dev/null 2>&1; then
    mv_record create "gcloud migration vms target-projects list includes target project" PASS cloud/create-gcloud-list-target-projects.json ""
  else
    mv_record create "gcloud migration vms target-projects list includes target project" FAIL cloud/create-gcloud-list-target-projects.json "not found in list"
  fi

  # Functional check 2: REST list target projects
  code="$(mv_rest create list-target-projects GET "${TARGETPROJECT_LIST_URL}")"
  mv_expect_http create "REST list target projects returns 200" 200 "${code}" cloud/create-list-target-projects.json
  if jq -e --arg name "${EXPECTED_NAME}" '[.targetProjects[]? | select(.name==$name)] | length > 0' "${MV_RUN_DIR}/cloud/create-list-target-projects.json" >/dev/null 2>&1; then
    mv_record create "REST list target projects includes target project" PASS cloud/create-list-target-projects.json ""
  else
    mv_record create "REST list target projects includes target project" FAIL cloud/create-list-target-projects.json "not found in REST list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  # Give the apiserver a moment to bump generation before polling for Ready.
  sleep 2
  mv_wait_ready update VMMigrationTargetProject "${TARGETPROJECT_K8S}" 300
  SNAP="$(mv_snapshot update VMMigrationTargetProject "${TARGETPROJECT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_PROJ="$(jq -r '.spec.project // empty' "${SNAP}")"

  mv_wait_http update target-project "${TARGETPROJECT_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-target-project.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_PROJ}" ]]; then
    mv_expect_jq update "cloud project unchanged" "${MV_RUN_DIR}/cloud/update-target-project.json" '.project' "${WANT_UPDATED_PROJ}"
  fi

  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-target-project.json")"
  mv_record update "cloud updateTime advanced" INFO cloud/update-target-project.json "${UPDATE_TIME} -> ${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-list-target-projects -- gcloud migration vms target-projects list \
      --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list-target-projects.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list-target-projects.json"
    GOT_DESC="$(jq -r --arg name "${EXPECTED_NAME}" '.[]? | select(.name==$name) | .description // empty' "${MV_RUN_DIR}/cloud/update-gcloud-list-target-projects.json")"
    mv_expect_eq update "gcloud list target projects reflects updated description" "${WANT_UPDATED_DESC}" "${GOT_DESC}" cloud/update-gcloud-list-target-projects.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady VMMigrationTargetProject "${TARGETPROJECT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VMMigrationTargetProject "${TARGETPROJECT_K8S}" 300
mv_wait_http delete target-project-gone "${TARGETPROJECT_URL}" 404

# What GCP actually received for the target project over its whole life:
# exactly one create, one in-place update, one delete. No recreate, no spurious writes while steady.
mv_expect_audit delete audit-target-project "targetProjects/${TARGETPROJECT_ID}" \
  "CreateTargetProject,UpdateTargetProject,DeleteTargetProject"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-target-projects -- gcloud migration vms target-projects list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-target-projects.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-target-projects.json"
  if jq -e --arg name "${EXPECTED_NAME}" '[.[]? | select(.name==$name)] | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-target-projects.json" >/dev/null 2>&1; then
    mv_record delete "gcloud list target projects no longer includes target project" PASS cloud/delete-gcloud-list-target-projects.json ""
  else
    mv_record delete "gcloud list target projects no longer includes target project" FAIL cloud/delete-gcloud-list-target-projects.json "still present in list"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
