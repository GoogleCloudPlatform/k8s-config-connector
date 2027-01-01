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

# Human-style validation of the APIHubAPI controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apihubapi/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apihub/v1alpha1/apihubapi/apihubapi-maximal)
#   FUNCTIONAL=1     run functional check (gcloud describe, list and versions query)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apihub/v1alpha1/apihubapi/apihubapi-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIHubAPI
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
API_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='APIHubAPI'))")"
RESOURCE_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', '') for d in docs if d and d.get('kind')=='APIHubAPI'))")"
API_ID="${RESOURCE_ID:-${API_K8S}}"
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'us-central1') for d in docs if d and d.get('kind')=='APIHubAPI'))")"
LOCATION="${LOCATION:-us-central1}"

API_URL="https://apihub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/apis/${API_ID}"
EXPECTED_API_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/apis/${API_ID}"
VERSIONS_URL="${API_URL}/versions"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${API_K8S:-}" ]]; then
      mv_kubectl get apihubapi "${API_K8S}" >/dev/null 2>&1 && mv_delete cleanup APIHubAPI "${API_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      # Delete dependencies in reverse order if any
      tac "${DEPS}" | grep '^[[:space:]]*kind:[[:space:]]*' | awk '{print $2}' | while read -r dep_kind; do
        mv_kubectl delete "${dep_kind}" --all >/dev/null 2>&1 || true
      done
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-api GET "${API_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (api gone)" PASS cloud/cleanup-leakcheck-api.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (api gone)" FAIL cloud/cleanup-leakcheck-api.json \
      "could not verify (HTTP ${code}); check manually: gcloud apihub apis describe ${API_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (api gone)" FAIL cloud/cleanup-leakcheck-api.json \
      "HTTP ${code}; clean up manually: gcloud apihub apis delete ${API_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup apihub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create APIHubAPI "${API_K8S}" 300
SNAP="$(mv_snapshot create APIHubAPI "${API_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Out-of-band cloud verification via REST
mv_wait_http create api "${API_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-api.json" '.name' "${EXPECTED_API_NAME}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-api.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-api.json" '.description // empty' "${WANT_DESCRIPTION}"
fi

WANT_DOC_URI="$(jq -r '.spec.documentation.externalURI // empty' "${SNAP}")"
if [[ -n "${WANT_DOC_URI}" ]]; then
  mv_expect_jq create "cloud documentation.externalUri matches spec" "${MV_RUN_DIR}/cloud/create-api.json" '.documentation.externalUri // empty' "${WANT_DOC_URI}"
fi

WANT_OWNER_NAME="$(jq -r '.spec.owner.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_OWNER_NAME}" ]]; then
  mv_expect_jq create "cloud owner.displayName matches spec" "${MV_RUN_DIR}/cloud/create-api.json" '.owner.displayName // empty' "${WANT_OWNER_NAME}"
fi

WANT_OWNER_EMAIL="$(jq -r '.spec.owner.email // empty' "${SNAP}")"
if [[ -n "${WANT_OWNER_EMAIL}" ]]; then
  mv_expect_jq create "cloud owner.email matches spec" "${MV_RUN_DIR}/cloud/create-api.json" '.owner.email // empty' "${WANT_OWNER_EMAIL}"
fi

# Out-of-band gcloud describe
mv_cli create gcloud-describe -- gcloud apihub apis describe "${API_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "\"name\": \"${EXPECTED_API_NAME}\"" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud apihub apis describe finds the API" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud apihub apis describe finds the API" FAIL cloud/create-gcloud-describe.txt "API name not found in gcloud describe output"
fi

# Functional checks:
# 1. gcloud apihub apis list filtered by name
# 2. Querying the child versions subresource via gcloud and REST
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud apihub apis list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --filter="name:${API_ID}" --format=json || true
  if grep -q "\"name\": \"${EXPECTED_API_NAME}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
    mv_record create "gcloud apihub apis list finds the API" PASS cloud/create-gcloud-list.txt ""
  else
    mv_record create "gcloud apihub apis list finds the API" FAIL cloud/create-gcloud-list.txt "API not listed"
  fi

  mv_cli create gcloud-versions-list -- gcloud apihub apis versions list --api="${API_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" || true
  if grep -qi 'error\|NOT_FOUND' "${MV_RUN_DIR}/cloud/create-gcloud-versions-list.txt"; then
    mv_record create "gcloud apihub apis versions list succeeds on active API" FAIL cloud/create-gcloud-versions-list.txt "error returned"
  else
    mv_record create "gcloud apihub apis versions list succeeds on active API" PASS cloud/create-gcloud-versions-list.txt ""
  fi

  VERSIONS_CODE="$(mv_rest create api-versions GET "${VERSIONS_URL}")"
  mv_expect_http create "REST GET child versions returns 200" 200 "${VERSIONS_CODE}" "cloud/create-api-versions.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  # Give the apiserver a moment to bump generation before polling for Ready.
  sleep 2
  mv_wait_ready update APIHubAPI "${API_K8S}" 300
  SNAP="$(mv_snapshot update APIHubAPI "${API_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update api "${API_URL}" 200

  WANT_UPDATE_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATE_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated" "${MV_RUN_DIR}/cloud/update-api.json" '.displayName // empty' "${WANT_UPDATE_DISPLAY_NAME}"
  fi

  WANT_UPDATE_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATE_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated" "${MV_RUN_DIR}/cloud/update-api.json" '.description // empty' "${WANT_UPDATE_DESCRIPTION}"
  fi

  WANT_UPDATE_DOC_URI="$(jq -r '.spec.documentation.externalURI // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATE_DOC_URI}" ]]; then
    mv_expect_jq update "cloud documentation.externalUri updated" "${MV_RUN_DIR}/cloud/update-api.json" '.documentation.externalUri // empty' "${WANT_UPDATE_DOC_URI}"
  fi

  WANT_UPDATE_OWNER_NAME="$(jq -r '.spec.owner.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATE_OWNER_NAME}" ]]; then
    mv_expect_jq update "cloud owner.displayName updated" "${MV_RUN_DIR}/cloud/update-api.json" '.owner.displayName // empty' "${WANT_UPDATE_OWNER_NAME}"
  fi

  WANT_UPDATE_OWNER_EMAIL="$(jq -r '.spec.owner.email // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATE_OWNER_EMAIL}" ]]; then
    mv_expect_jq update "cloud owner.email updated" "${MV_RUN_DIR}/cloud/update-api.json" '.owner.email // empty' "${WANT_UPDATE_OWNER_EMAIL}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-api.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-api.json")"
  mv_record update "createTime preserved across update" INFO cloud/update-api.json "createTime=${CREATE_T} updateTime=${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" && -n "${WANT_UPDATE_DISPLAY_NAME}" ]]; then
    mv_cli update gcloud-describe -- gcloud apihub apis describe "${API_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
    if grep -q "\"displayName\": \"${WANT_UPDATE_DISPLAY_NAME}\"" "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt"; then
      mv_record update "gcloud apihub apis describe shows updated displayName" PASS cloud/update-gcloud-describe.txt ""
    else
      mv_record update "gcloud apihub apis describe shows updated displayName" FAIL cloud/update-gcloud-describe.txt "displayName not updated in gcloud output"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady APIHubAPI "${API_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIHubAPI "${API_K8S}" 300
mv_wait_http delete api-gone "${API_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-gone -- gcloud apihub apis describe "${API_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -qi 'NOT_FOUND' "${MV_RUN_DIR}/cloud/delete-gcloud-describe-gone.txt"; then
    mv_record delete "gcloud apihub apis describe returns NOT_FOUND after deletion" PASS cloud/delete-gcloud-describe-gone.txt ""
  else
    mv_record delete "gcloud apihub apis describe returns NOT_FOUND after deletion" FAIL cloud/delete-gcloud-describe-gone.txt "resource still described"
  fi

  VERSIONS_GONE_CODE="$(mv_rest delete api-versions-gone GET "${VERSIONS_URL}")"
  mv_expect_http delete "REST GET child versions returns 404 after deletion" 404 "${VERSIONS_GONE_CODE}" "cloud/delete-api-versions-gone.json"
fi

# Audit log write calls: check CreateApi, UpdateApi, DeleteApi if audit logs are emitted in this project
AUDIT_LOG_CALLS="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${EXPECTED_API_NAME}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
AUDIT_COUNT="$(echo "${AUDIT_LOG_CALLS}" | jq 'length' 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="CreateApi,UpdateApi,DeleteApi"
  else
    EXPECTED_AUDIT="CreateApi,DeleteApi"
  fi
  mv_expect_audit delete audit-api "apis/${API_ID}" "${EXPECTED_AUDIT}" 240
else
  mv_record delete "audit log write calls on api" INFO "" "no audit logs emitted for APIHubAPI in this project"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  # Teardown any dependencies
  tac "${DEPS}" | grep '^[[:space:]]*kind:[[:space:]]*' | awk '{print $2}' | while read -r dep_kind; do
    mv_kubectl delete "${dep_kind}" --all >/dev/null 2>&1 || true
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
