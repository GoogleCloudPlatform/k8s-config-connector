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

# Human-style validation of the APIHubInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apihubinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the apihubinstance-minimal test fixture)
#   FUNCTIONAL=0     skip the functional check (gcloud apihub apis list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apihub/v1alpha1/apihubinstance/apihubinstance-minimal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIHubInstance
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${INSTANCE_K8S:-}" ]]; then
      mv_kubectl get apihubinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup APIHubInstance "${INSTANCE_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
  if [[ "${code}" == "200" ]]; then
    # APIHubInstance is an acquired project singleton; the abandon deletion policy ensures it is preserved.
    mv_record cleanup "no leaked GCP resources (singleton instance intact)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 200 (singleton instance)"
  else
    mv_record cleanup "no leaked GCP resources (instance check)" FAIL cloud/cleanup-leakcheck-instance.json "HTTP ${code}"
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
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
INSTANCE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
INSTANCE_K8S="${INSTANCE_K8S:-apihub-instance-1}"

# Extract location and project from manifest
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

INSTANCE_URL="https://apihub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/apiHubInstances/${INSTANCE_K8S}"

mv_apply create "${CREATE}"
mv_wait_ready create APIHubInstance "${INSTANCE_K8S}" 300
SNAP="$(mv_snapshot create APIHubInstance "${INSTANCE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.state" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.state // "<none>"' "${SNAP}")"

# Out-of-band REST check
mv_wait_http create instance "${INSTANCE_URL}" 200

# Out-of-band gcloud describe and lookup
mv_cli create gcloud-describe -- gcloud apihub api-hub-instances describe "${INSTANCE_K8S}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_cli create gcloud-lookup -- gcloud apihub api-hub-instances lookup --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

# Validate fields against cloud response
WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud instance name contains location ${WANT_LOCATION}" "${MV_RUN_DIR}/cloud/create-instance.json" "(.name | contains(\"/locations/${WANT_LOCATION}/\")) | tostring" "true"
fi

WANT_VERTEX_LOCATION="$(jq -r '.spec.config.vertexLocation // empty' "${SNAP}")"
if [[ -n "${WANT_VERTEX_LOCATION}" ]]; then
  mv_expect_jq create "cloud config.vertexLocation matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '(.config.vertexLocation // empty) | tostring' "${WANT_VERTEX_LOCATION}"
fi

WANT_ENCRYPTION_TYPE="$(jq -r '.spec.config.encryptionType // empty' "${SNAP}")"
if [[ -n "${WANT_ENCRYPTION_TYPE}" ]]; then
  mv_expect_jq create "cloud config.encryptionType matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '(.config.encryptionType // empty) | tostring' "${WANT_ENCRYPTION_TYPE}"
fi

WANT_DISABLE_SEARCH="$(jq -r '(.spec.config.disableSearch // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_DISABLE_SEARCH}" ]]; then
  mv_expect_jq create "cloud config.disableSearch matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '(.config.disableSearch // empty) | tostring' "${WANT_DISABLE_SEARCH}"
fi

# Verify state is ACTIVE (or 3 in int representation)
mv_expect_jq create "cloud instance state is ACTIVE" "${MV_RUN_DIR}/cloud/create-instance.json" '((.state == "ACTIVE") or (.state == 3)) | tostring' "true"

# Functional check: query an active resource hosted on API Hub (list apis)
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create functional-list-apis -- gcloud apihub apis list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/create-functional-list-apis.txt" ]]; then
    mv_record create "functional check: gcloud apihub apis list succeeds on active instance" PASS cloud/create-functional-list-apis.txt ""
  else
    mv_record create "functional check: gcloud apihub apis list succeeds on active instance" FAIL cloud/create-functional-list-apis.txt "command failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update APIHubInstance "${INSTANCE_K8S}" 300
  SNAP="$(mv_snapshot update APIHubInstance "${INSTANCE_K8S}")"
  mv_expect_jq update "still Ready, observedGeneration == generation" "${SNAP}" \
    '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

  mv_wait_http update instance "${INSTANCE_URL}" 200

  if [[ -n "${WANT_LOCATION}" ]]; then
    mv_expect_jq update "cloud instance name contains location ${WANT_LOCATION}" "${MV_RUN_DIR}/cloud/update-instance.json" "(.name | contains(\"/locations/${WANT_LOCATION}/\")) | tostring" "true"
  fi

  # In update, APIHubInstance is immutable, so fields remain intact
  mv_expect_jq update "cloud instance state is still ACTIVE" "${MV_RUN_DIR}/cloud/update-instance.json" '((.state == "ACTIVE") or (.state == 3)) | tostring' "true"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update functional-list-apis -- gcloud apihub apis list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
    if [[ -f "${MV_RUN_DIR}/cloud/update-functional-list-apis.txt" ]]; then
      mv_record update "functional check: gcloud apihub apis list succeeds after update" PASS cloud/update-functional-list-apis.txt ""
    else
      mv_record update "functional check: gcloud apihub apis list succeeds after update" FAIL cloud/update-functional-list-apis.txt "command failed"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady APIHubInstance "${INSTANCE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIHubInstance "${INSTANCE_K8S}" 300
mv_record delete "APIHubInstance deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "APIHubInstance uses deletion-policy: abandon; KCC removes finalizer without deleting the GCP singleton instance."

# Audit log verification: Verify zero destructive write calls were made against the singleton instance
mv_expect_audit delete audit-instance "locations/${LOCATION}/apiHubInstances/${INSTANCE_K8S}" ""

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
