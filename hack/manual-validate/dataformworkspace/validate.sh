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

# Human-style validation of the DataformWorkspace controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataformworkspace/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dataform/v1alpha1/dataformworkspace/dataformworkspace-maximal)
#   FUNCTIONAL=1     run functional check (write file, read file, fetch git statuses in workspace)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataform/v1alpha1/dataformworkspace/dataformworkspace-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataformWorkspace
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

# Derive names so out-of-band checks never ask KCC status.
REPO_K8S="$(grep -A 5 'kind:[[:space:]]*DataformRepository' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}')"
REPO_ID="$(grep -A 10 'kind:[[:space:]]*DataformRepository' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
REPO_ID="${REPO_ID:-${REPO_K8S}}"
LOCATION="$(grep -A 10 'kind:[[:space:]]*DataformRepository' "${DEPS}" | grep -m1 '^[[:space:]]*region:[[:space:]]*' | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

WS_K8S="$(grep -A 5 'kind:[[:space:]]*DataformWorkspace' "${CREATE}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}')"
WS_ID="$(grep -A 10 'kind:[[:space:]]*DataformWorkspace' "${CREATE}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
WS_ID="${WS_ID:-${WS_K8S}}"

REPO_PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/repositories/${REPO_ID}"
REPO_URL="https://dataform.googleapis.com/v1beta1/${REPO_PARENT}"
WS_URL="https://dataform.googleapis.com/v1/${REPO_PARENT}/workspaces/${WS_ID}"
WS_LIST_URL="https://dataform.googleapis.com/v1/${REPO_PARENT}/workspaces"
EXPECTED_NAME="${REPO_PARENT}/workspaces/${WS_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataformworkspace "${WS_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataformWorkspace "${WS_K8S}" 300
    mv_kubectl get dataformrepository "${REPO_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataformRepository "${REPO_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-workspace GET "${WS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (workspace gone)" PASS cloud/cleanup-leakcheck-workspace.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (workspace gone)" FAIL cloud/cleanup-leakcheck-workspace.json \
      "could not verify (HTTP ${code}); check manually: curl ${WS_URL}"
  else
    mv_record cleanup "no leaked GCP resources (workspace gone)" FAIL cloud/cleanup-leakcheck-workspace.json \
      "HTTP ${code}; clean up manually: DELETE ${WS_URL}"
  fi

  code="$(mv_rest cleanup leakcheck-repository GET "${REPO_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (repository gone)" PASS cloud/cleanup-leakcheck-repository.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (repository gone)" FAIL cloud/cleanup-leakcheck-repository.json \
      "could not verify (HTTP ${code}); check manually: curl ${REPO_URL}"
  else
    mv_record cleanup "no leaked GCP resources (repository gone)" FAIL cloud/cleanup-leakcheck-repository.json \
      "HTTP ${code}; clean up manually: DELETE ${REPO_URL}"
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
# APIs required: dataform.googleapis.com for the resources, logging.googleapis.com for audit logs.
mv_enable_apis setup dataform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DataformRepository "${REPO_K8S}" 300
  mv_wait_http deps repository "${REPO_URL}" 200
  mv_expect_jq deps "cloud repository name matches expected" "${MV_RUN_DIR}/cloud/deps-repository.json" '.name' "${REPO_PARENT}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataformWorkspace "${WS_K8S}" 300
SNAP="$(mv_snapshot create DataformWorkspace "${WS_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create workspace "${WS_URL}" 200

# 1. Spec fields check against cloud response:
# parentRef & resourceID: reflected in full resource name
mv_expect_jq create "cloud workspace name matches spec parentRef and name" \
  "${MV_RUN_DIR}/cloud/create-workspace.json" '.name' "${EXPECTED_NAME}"

# disableMoves
WANT_DISABLE_MOVES="$(jq -r '.spec.disableMoves // false' "${SNAP}")"
mv_expect_jq create "cloud disableMoves matches spec" \
  "${MV_RUN_DIR}/cloud/create-workspace.json" '(.disableMoves // false | tostring)' "${WANT_DISABLE_MOVES}"

# 2. Out-of-band ListWorkspaces check
LIST_CODE="$(mv_rest create list-workspaces GET "${WS_LIST_URL}")"
mv_expect_http create "REST GET list-workspaces returns 200" 200 "${LIST_CODE}" "cloud/create-list-workspaces.json"
FOUND_IN_LIST="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.workspaces[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-workspaces.json")"
mv_expect_eq create "ListWorkspaces contains created workspace" "${EXPECTED_NAME}" "${FOUND_IN_LIST}" cloud/create-list-workspaces.json

# 3. gcloud CLI surface
mv_record create "gcloud CLI surface" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
  "no gcloud CLI command for dataform workspaces; REST GET and list used out of band"

# 4. Functional check: write a file to the workspace, read it back, and fetch git statuses
if [[ "${FUNCTIONAL}" == "1" ]]; then
  TEST_CONTENT_B64="aGVsbG8gd29ybGQ=" # "hello world"
  WRITE_CODE="$(mv_rest create functional-write-file POST "${WS_URL}:writeFile" "{\"path\": \"validation.txt\", \"contents\": \"${TEST_CONTENT_B64}\"}")"
  mv_expect_http create "REST POST writeFile returns 200" 200 "${WRITE_CODE}" "cloud/create-functional-write-file.json"

  READ_CODE="$(mv_rest create functional-read-file GET "${WS_URL}:readFile?path=validation.txt")"
  mv_expect_http create "REST GET readFile returns 200" 200 "${READ_CODE}" "cloud/create-functional-read-file.json"
  READ_CONTENT="$(jq -r '.fileContents // empty' "${MV_RUN_DIR}/cloud/create-functional-read-file.json")"
  mv_expect_eq create "readFile contents match written payload" "${TEST_CONTENT_B64}" "${READ_CONTENT}" cloud/create-functional-read-file.json

  STATUS_CODE="$(mv_rest create functional-git-statuses GET "${WS_URL}:fetchFileGitStatuses")"
  mv_expect_http create "REST GET fetchFileGitStatuses returns 200" 200 "${STATUS_CODE}" "cloud/create-functional-git-statuses.json"
  STATUS_PATH="$(jq -r '[.uncommittedFileChanges[]? | select(.path=="validation.txt")][0].path // empty' "${MV_RUN_DIR}/cloud/create-functional-git-statuses.json")"
  mv_expect_eq create "fetchFileGitStatuses shows written file as uncommitted" "validation.txt" "${STATUS_PATH}" cloud/create-functional-git-statuses.json
fi

# --- Phase: update (DataformWorkspace is immutable in GCP API) ---------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataformWorkspace "${WS_K8S}" 300
  SNAP="$(mv_snapshot update DataformWorkspace "${WS_K8S}")"
  mv_wait_http update workspace "${WS_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "DataformWorkspace has no Update RPC in GCP API; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataformWorkspace "${WS_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataformWorkspace "${WS_K8S}" 300
mv_wait_http delete ws-gone "${WS_URL}" 404

# Out-of-band ListWorkspaces check after delete
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-workspaces GET "${WS_LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-workspaces returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-workspaces.json"
  FOUND_DELETED="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.workspaces[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-workspaces.json")"
  mv_expect_eq delete "ListWorkspaces no longer contains deleted workspace" "" "${FOUND_DELETED}" cloud/delete-verify-list-workspaces.json
fi

mv_expect_audit delete audit-workspace "workspaces/${WS_ID}" "CreateWorkspace,DeleteWorkspace"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${REPO_K8S}" ]]; then
  mv_delete teardown DataformRepository "${REPO_K8S}" 300
  mv_wait_http teardown repo-gone "${REPO_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
