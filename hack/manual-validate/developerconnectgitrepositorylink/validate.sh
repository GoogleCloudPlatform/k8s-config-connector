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

# Human-style validation of the DeveloperConnectGitRepositoryLink controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/developerconnectgitrepositorylink/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: developerconnectgitrepositorylink-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/developerconnect/v1alpha1/developerconnectgitrepositorylink/developerconnectgitrepositorylink-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init DeveloperConnectGitRepositoryLink
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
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
LINK_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LINK_K8S="${LINK_K8S:-developerconnectgitrepositorylink-${MV_UNIQUE_ID}}"
RESOURCE_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LINK_ID="${RESOURCE_ID:-${LINK_K8S}}"

# Extract connection and location from parentRef
PARENT_REF_EXT="$( (grep -A 2 '^[[:space:]]*parentRef:' "${CREATE}" | grep '^[[:space:]]*external:' | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$(echo "${PARENT_REF_EXT}" | sed -n 's|.*/locations/\([^/]*\)/.*|\1|p')"
LOCATION="${LOCATION:-us-central1}"
CONNECTION="$(echo "${PARENT_REF_EXT}" | sed -n 's|.*/connections/\([^/]*\).*|\1|p')"
if [[ -z "${CONNECTION}" ]]; then
  PARENT_REF_NAME="$( (grep -A 2 '^[[:space:]]*parentRef:' "${CREATE}" | grep '^[[:space:]]*name:' | awk '{print $2}' | tr -d "\"'" ) || true )"
  CONNECTION="${PARENT_REF_NAME:-kcc-e2e-devconnect-conn}"
fi

CONN_URL="https://developerconnect.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONNECTION}"
LINK_URL="${CONN_URL}/gitRepositoryLinks/${LINK_ID}"

# Helper to extract clean JSON from mv_cli output
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get developerconnectgitrepositorylink "${LINK_K8S}" >/dev/null 2>&1 && mv_delete cleanup DeveloperConnectGitRepositoryLink "${LINK_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  if [[ -n "${LINK_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-gitrepositorylink GET "${LINK_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (gitRepositoryLink gone)" PASS cloud/cleanup-leakcheck-gitrepositorylink.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (gitRepositoryLink gone)" FAIL cloud/cleanup-leakcheck-gitrepositorylink.json \
        "could not verify (HTTP ${code}); check manually: gcloud developer-connect connections git-repository-links describe ${LINK_ID} --connection=${CONNECTION} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (gitRepositoryLink gone)" FAIL cloud/cleanup-leakcheck-gitrepositorylink.json \
        "HTTP ${code}; clean up manually: gcloud developer-connect connections git-repository-links delete ${LINK_ID} --connection=${CONNECTION} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (gitRepositoryLink never created)" PASS "" "LINK_URL unset"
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

# Enable required APIs
mv_enable_apis setup developerconnect.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi
# Verify parent connection exists in GCP out-of-band
PARENT_CODE="$(mv_rest deps parent-connection-rest GET "${CONN_URL}")"
if [[ "${PARENT_CODE}" == "200" ]]; then
  mv_record deps "parent connection exists in GCP" PASS cloud/deps-parent-connection-rest.json "HTTP 200: ${CONNECTION}"
else
  mv_record deps "parent connection exists in GCP" FAIL cloud/deps-parent-connection-rest.json "HTTP ${PARENT_CODE}: ${CONN_URL}"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create DeveloperConnectGitRepositoryLink "${LINK_K8S}" 300
SNAP="$(mv_snapshot create DeveloperConnectGitRepositoryLink "${LINK_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

mv_wait_http create gitrepositorylink-rest "${LINK_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-gitrepositorylink-rest.json"

# Check every spec field against cloud response:
# 1. parentRef: verified by resource being created under parent connection URL
WANT_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/connections/${CONNECTION}/gitRepositoryLinks/${LINK_ID}"
mv_expect_jq create "parentRef and resourceID match cloud resource name" "${CREATE_RESP}" '.name' "${WANT_NAME}"

# 2. cloneURI
WANT_CLONE_URI="$(jq -r '.spec.cloneURI // empty' "${SNAP}")"
if [[ -n "${WANT_CLONE_URI}" ]]; then
  mv_expect_jq create "cloneURI matches spec" "${CREATE_RESP}" '.cloneUri' "${WANT_CLONE_URI}"
fi

# 3. labels
if [[ "$(jq '.spec.labels != null' "${SNAP}")" == "true" ]]; then
  for k in $(jq -r '.spec.labels | keys[]' "${SNAP}"); do
    want="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP}")"
    mv_expect_jq create "labels[${k}] matches spec" "${CREATE_RESP}" ".labels[\"${k}\"]" "${want}"
  done
fi

# 4. annotations
if [[ "$(jq '.spec.annotations != null' "${SNAP}")" == "true" ]]; then
  for k in $(jq -r '.spec.annotations | keys[]' "${SNAP}"); do
    want="$(jq -r --arg k "$k" '.spec.annotations[$k]' "${SNAP}")"
    mv_expect_jq create "annotations[${k}] matches spec" "${CREATE_RESP}" ".annotations[\"${k}\"]" "${want}"
  done
fi

# Verify removed fields are not present in applied spec
HAS_LOCATION="$(jq -r 'has("location")' <(jq .spec "${SNAP}"))"
mv_expect_eq create "spec does not have removed location field" "false" "${HAS_LOCATION}" "${SNAP#"${MV_RUN_DIR}"/}"
HAS_PROJECT_REF="$(jq -r 'has("projectRef")' <(jq .spec "${SNAP}"))"
mv_expect_eq create "spec does not have removed projectRef field" "false" "${HAS_PROJECT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Out-of-band checks: gcloud describe, list, and fetch-read-token
mv_cli create gcloud-describe -- gcloud developer-connect connections git-repository-links describe "${LINK_ID}" \
  --connection="${CONNECTION}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
DESC_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" 2>/dev/null || true)"
if [[ "${DESC_NAME}" == *"gitRepositoryLinks/${LINK_ID}"* ]]; then
  mv_record create "gcloud developer-connect connections git-repository-links describe succeeded" PASS cloud/create-gcloud-describe.json "${DESC_NAME}"
else
  mv_record create "gcloud developer-connect connections git-repository-links describe succeeded" FAIL cloud/create-gcloud-describe.txt "link not described: ${DESC_NAME}"
fi

mv_cli create gcloud-list -- gcloud developer-connect connections git-repository-links list \
  --connection="${CONNECTION}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
LIST_LINKS="$(jq -r '[.[].name] | join(",")' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" 2>/dev/null || true)"
if [[ "${LIST_LINKS}" == *"gitRepositoryLinks/${LINK_ID}"* ]]; then
  mv_record create "gcloud developer-connect connections git-repository-links list contains link" PASS cloud/create-gcloud-list.json "${LINK_ID}"
else
  mv_record create "gcloud developer-connect connections git-repository-links list contains link" FAIL cloud/create-gcloud-list.txt "link not in list"
fi

# Functional check: fetch-read-token proves the link is usable to talk to the repo
mv_cli create gcloud-fetch-read-token -- gcloud developer-connect connections git-repository-links fetch-read-token "${LINK_ID}" \
  --connection="${CONNECTION}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-fetch-read-token.txt" "${MV_RUN_DIR}/cloud/create-gcloud-fetch-read-token.json"
TOKEN="$(jq -r '.token // empty' "${MV_RUN_DIR}/cloud/create-gcloud-fetch-read-token.json" 2>/dev/null || true)"
if [[ -n "${TOKEN}" ]]; then
  mv_record create "functional: fetch-read-token returned git access token" PASS cloud/create-gcloud-fetch-read-token.json "token acquired"
else
  mv_record create "functional: fetch-read-token returned git access token" FAIL cloud/create-gcloud-fetch-read-token.txt "token empty"
fi

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DeveloperConnectGitRepositoryLink "${LINK_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DeveloperConnectGitRepositoryLink "${LINK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update gitrepositorylink-rest "${LINK_URL}" 200 60
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-gitrepositorylink-rest.json"

  # Check in-place update (createTime unchanged)
  CREATE_T="$(jq -r '.createTime // empty' "${CREATE_RESP}")"
  UPDATE_T="$(jq -r '.createTime // empty' "${UPDATE_RESP}")"
  mv_expect_eq update "createTime unchanged on update (updated in place)" "${CREATE_T}" "${UPDATE_T}" cloud/update-gitrepositorylink-rest.json
else
  mv_record update "update" INFO "" "no update.yaml provided (DeveloperConnectGitRepositoryLink does not support update in GCP API)"
fi

# --- Phase: steady state ---
sleep 20
SNAP_STEADY="$(mv_snapshot steady DeveloperConnectGitRepositoryLink "${LINK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete ---
mv_delete delete DeveloperConnectGitRepositoryLink "${LINK_K8S}" 300
mv_wait_http delete link-gone "${LINK_URL}" 404 120

mv_cli delete gcloud-list -- gcloud developer-connect connections git-repository-links list \
  --connection="${CONNECTION}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
DEL_LINKS="$(jq -r '[.[].name] | join(",")' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" 2>/dev/null || true)"
if [[ "${DEL_LINKS}" == *"gitRepositoryLinks/${LINK_ID}"* ]]; then
  mv_record delete "gcloud developer-connect connections git-repository-links list no longer contains link" FAIL cloud/delete-gcloud-list.json "link still present in list"
else
  mv_record delete "gcloud developer-connect connections git-repository-links list no longer contains link" PASS cloud/delete-gcloud-list.json ""
fi

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-gitlink "gitRepositoryLinks/${LINK_ID}" "CreateGitRepositoryLink,UpdateGitRepositoryLink,DeleteGitRepositoryLink"
else
  mv_expect_audit delete audit-gitlink "gitRepositoryLinks/${LINK_ID}" "CreateGitRepositoryLink,DeleteGitRepositoryLink"
fi

# --- Phase: teardown ---
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
