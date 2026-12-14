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

# Human-style validation of the CloudBuildRepository controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudbuildrepository/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudbuildrepository-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (list repositories / describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudbuild/v1alpha1/cloudbuildrepository/cloudbuildrepository-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

mv_init CloudBuildRepository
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

REPO_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
REPO_K8S="${REPO_K8S:-cloudbuildrepository-max-${MV_UNIQUE_ID}}"

# Extract connection from parentRef
# Example external: projects/${projectId}/locations/us-central1/connections/kcc-e2e-test-conn
PARENT_REF_EXT="$( (grep -A 2 '^[[:space:]]*parentRef:' "${CREATE}" | grep '^[[:space:]]*external:' | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$(echo "${PARENT_REF_EXT}" | sed -n 's|.*/locations/\([^/]*\)/.*|\1|p')"
LOCATION="${LOCATION:-us-central1}"
CONNECTION="$(echo "${PARENT_REF_EXT}" | sed -n 's|.*/connections/\([^/]*\).*|\1|p')"
CONNECTION="${CONNECTION:-kcc-e2e-test-conn}"

REPO_ID="${REPO_K8S}"
REPO_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONNECTION}/repositories/${REPO_ID}"
REPO_URL="https://cloudbuild.googleapis.com/v2/${REPO_NAME}"
LIST_URL="https://cloudbuild.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONNECTION}/repositories"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${REPO_K8S:-}" ]]; then
      mv_kubectl get cloudbuildrepository "${REPO_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup CloudBuildRepository "${REPO_K8S}" 300
    fi
  fi

  # Leak check: repository should be gone in GCP
  local code
  code="$(mv_rest cleanup leakcheck-repository GET "${REPO_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (repository gone)" PASS cloud/cleanup-leakcheck-repository.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (repository gone)" FAIL cloud/cleanup-leakcheck-repository.json \
      "could not verify (HTTP ${code}); check manually: gcloud builds repositories describe ${REPO_ID} --connection=${CONNECTION} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (repository gone)" FAIL cloud/cleanup-leakcheck-repository.json \
      "HTTP ${code}; clean up manually: gcloud builds repositories delete ${REPO_ID} --connection=${CONNECTION} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup cloudbuild.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudBuildRepository "${REPO_K8S}" 300
SNAP="$(mv_snapshot create CloudBuildRepository "${REPO_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_PARENT_REF="$(jq -r '.spec.parentRef.external // empty' "${SNAP}")"
WANT_REMOTE_URI="$(jq -r '.spec.remoteURI // empty' "${SNAP}")"
WANT_ANNOTATIONS="$(jq -S -c '.spec.annotations // empty' "${SNAP}")"

mv_wait_http create repository "${REPO_URL}" 200
REPO_RESP="${MV_RUN_DIR}/cloud/create-repository.json"

# Check spec fields against cloud response
mv_expect_jq create "cloud name matches expected resource path" "${REPO_RESP}" '.name' "${REPO_NAME}"
mv_expect_jq create "cloud remoteUri matches spec.remoteURI" "${REPO_RESP}" '.remoteUri' "${WANT_REMOTE_URI}"

if [[ -n "${WANT_ANNOTATIONS}" && "${WANT_ANNOTATIONS}" != "null" ]]; then
  mv_expect_eq create "cloud annotations match spec.annotations" "${WANT_ANNOTATIONS}" \
    "$(jq -S -c '.annotations // {}' "${REPO_RESP}")" "${REPO_RESP}"
fi

# CLI check: gcloud builds repositories describe
mv_cli create gcloud-describe -- gcloud builds repositories describe "${REPO_ID}" \
  --connection="${CONNECTION}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"

if [[ -s "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ]]; then
  DESCRIBE_REMOTE_URI="$(jq -r '.remoteUri // empty' "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" 2>/dev/null || true)"
  if [[ "${DESCRIBE_REMOTE_URI}" == "${WANT_REMOTE_URI}" ]]; then
    mv_record create "gcloud builds repositories describe shows correct remoteUri" PASS cloud/create-gcloud-describe.json "${DESCRIBE_REMOTE_URI}"
  else
    mv_record create "gcloud builds repositories describe shows correct remoteUri" FAIL cloud/create-gcloud-describe.json "got ${DESCRIBE_REMOTE_URI}, want ${WANT_REMOTE_URI}"
  fi
else
  mv_record create "gcloud builds repositories describe" FAIL cloud/create-gcloud-describe.txt "command output was empty"
fi

# Functional check: ListRepositories includes our repository
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-repositories GET "${LIST_URL}")"
  mv_expect_http create "REST list repositories in connection returns 200" 200 "${LIST_CODE}" "cloud/create-list-repositories.json"
  if grep -q "${REPO_NAME}" "${MV_RUN_DIR}/cloud/create-list-repositories.json"; then
    mv_record create "ListRepositories contains the created repository" PASS cloud/create-list-repositories.json "${REPO_NAME}"
  else
    mv_record create "ListRepositories contains the created repository" FAIL cloud/create-list-repositories.json "repository not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
# CloudBuildRepository is immutable in GCP API (no UpdateRepository RPC).
# If an update.yaml is provided, apply and verify. Otherwise record skip.
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudBuildRepository "${REPO_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (CloudBuildRepository is immutable in GCP API); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudBuildRepository "${REPO_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudBuildRepository "${REPO_K8S}" 300
mv_wait_http delete repo-gone "${REPO_URL}" 404

# Cloud Audit Logs check:
# Verify exact CreateRepository,DeleteRepository methods in Cloud Audit Logs.
mv_expect_audit delete audit-repo "repositories/${REPO_ID}" \
  "CreateRepository,DeleteRepository" 300

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify ListRepositories no longer contains the deleted repository
  CODE="$(mv_rest delete list-repositories-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST list repositories after delete returns 200" 200 "${CODE}" "cloud/delete-list-repositories-after-delete.json"
  if grep -q "${REPO_NAME}" "${MV_RUN_DIR}/cloud/delete-list-repositories-after-delete.json"; then
    mv_record delete "ListRepositories after delete does not contain repository" FAIL cloud/delete-list-repositories-after-delete.json "repository still in list"
  else
    mv_record delete "ListRepositories after delete does not contain repository" PASS cloud/delete-list-repositories-after-delete.json "repository gone from list"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown CloudBuildRepository "${REPO_K8S}" 300 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
