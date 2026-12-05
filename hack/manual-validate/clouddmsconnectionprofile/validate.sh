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

# Human-style validation of the CloudDMSConnectionProfile controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/clouddmsconnectionprofile/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the clouddmsconnectionprofile-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing connection profiles)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/clouddms/v1alpha1/clouddmsconnectionprofile/clouddmsconnectionprofile-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudDMSConnectionProfile
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
PROFILE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
PROFILE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
PROFILE_ID="${PROFILE_ID:-${PROFILE_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://datamigration.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
PROFILE_URL="${API_BASE}/${PARENT}/connectionProfiles/${PROFILE_ID}"
EXPECTED_NAME="${PARENT}/connectionProfiles/${PROFILE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get clouddmsconnectionprofile "${PROFILE_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudDMSConnectionProfile "${PROFILE_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-profile GET "${PROFILE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (connectionProfile gone)" PASS cloud/cleanup-leakcheck-profile.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (connectionProfile gone)" FAIL cloud/cleanup-leakcheck-profile.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${PROFILE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (connectionProfile gone)" FAIL cloud/cleanup-leakcheck-profile.json \
      "HTTP ${code}; clean up manually: gcloud database-migration connection-profiles delete ${PROFILE_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup datamigration.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudDMSConnectionProfile "${PROFILE_K8S}" 300
SNAP="$(mv_snapshot create CloudDMSConnectionProfile "${PROFILE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create profile "${PROFILE_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud resource name matches expected ID" "${MV_RUN_DIR}/cloud/create-profile.json" '.name' "${EXPECTED_NAME}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
GOT_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud displayName matches spec" "${WANT_DISPLAY_NAME}" "${GOT_DISPLAY_NAME}" cloud/create-profile.json

WANT_PROVIDER="$(jq -r '.spec.provider // empty' "${SNAP}")"
GOT_PROVIDER="$(jq -r '.provider // empty' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud provider matches spec" "${WANT_PROVIDER}" "${GOT_PROVIDER}" cloud/create-profile.json

WANT_HOST="$(jq -r '.spec.mysql.host // empty' "${SNAP}")"
GOT_HOST="$(jq -r '.mysql.host // empty' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud mysql host matches spec" "${WANT_HOST}" "${GOT_HOST}" cloud/create-profile.json

WANT_PORT="$(jq -r '(.spec.mysql.port // empty) | tostring' "${SNAP}")"
GOT_PORT="$(jq -r '(.mysql.port // empty) | tostring' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud mysql port matches spec" "${WANT_PORT}" "${GOT_PORT}" cloud/create-profile.json

WANT_USER="$(jq -r '.spec.mysql.username // empty' "${SNAP}")"
GOT_USER="$(jq -r '.mysql.username // empty' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud mysql username matches spec" "${WANT_USER}" "${GOT_USER}" cloud/create-profile.json

mv_expect_jq create "cloud mysql passwordSet is true" "${MV_RUN_DIR}/cloud/create-profile.json" '.mysql.passwordSet' "true"

WANT_ENV="$(jq -r '.metadata.labels.env // empty' "${SNAP}")"
GOT_ENV="$(jq -r '.labels.env // empty' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud label env matches metadata.labels" "${WANT_ENV}" "${GOT_ENV}" cloud/create-profile.json

mv_expect_jq create "cloud connectionProfile state is READY" "${MV_RUN_DIR}/cloud/create-profile.json" '.state' "READY"

# Describe via gcloud CLI out of band
mv_cli create gcloud-describe -- gcloud database-migration connection-profiles describe "${PROFILE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json && \
  mv_record create "gcloud database-migration connection-profiles describe succeeds" PASS cloud/create-gcloud-describe.txt "" || \
  mv_record create "gcloud database-migration connection-profiles describe succeeds" FAIL cloud/create-gcloud-describe.txt "gcloud describe failed"

# Functional check: ListConnectionProfiles out of band
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-profiles GET "${API_BASE}/${PARENT}/connectionProfiles")"
  mv_expect_http create "REST GET list-profiles returns 200" 200 "${LIST_CODE}" "cloud/create-list-profiles.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.connectionProfiles[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-profiles.json")"
  mv_expect_eq create "ListConnectionProfiles returns created profile" "${EXPECTED_NAME}" "${FOUND_NAME}" cloud/create-list-profiles.json
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update CloudDMSConnectionProfile "${PROFILE_K8S}" 300
SNAP="$(mv_snapshot update CloudDMSConnectionProfile "${PROFILE_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update profile "${PROFILE_URL}" 200

# Compare updated spec fields against cloud response
WANT_DISPLAY_NAME_UPDATE="$(jq -r '.spec.displayName' "${SNAP}")"
GOT_DISPLAY_NAME_UPDATE="$(jq -r '.displayName' "${MV_RUN_DIR}/cloud/update-profile.json")"
mv_expect_eq update "cloud displayName updated to new spec" "${WANT_DISPLAY_NAME_UPDATE}" "${GOT_DISPLAY_NAME_UPDATE}" cloud/update-profile.json

WANT_ENV_UPDATE="$(jq -r '.metadata.labels.env' "${SNAP}")"
GOT_ENV_UPDATE="$(jq -r '.labels.env' "${MV_RUN_DIR}/cloud/update-profile.json")"
mv_expect_eq update "cloud label env updated to new spec" "${WANT_ENV_UPDATE}" "${GOT_ENV_UPDATE}" cloud/update-profile.json

# Verify unchanged fields intact
mv_expect_eq update "cloud provider preserved" "${WANT_PROVIDER}" "$(jq -r '.provider // empty' "${MV_RUN_DIR}/cloud/update-profile.json")" cloud/update-profile.json
mv_expect_eq update "cloud mysql host preserved" "${WANT_HOST}" "$(jq -r '.mysql.host // empty' "${MV_RUN_DIR}/cloud/update-profile.json")" cloud/update-profile.json
mv_expect_eq update "cloud mysql port preserved" "${WANT_PORT}" "$(jq -r '(.mysql.port // empty) | tostring' "${MV_RUN_DIR}/cloud/update-profile.json")" cloud/update-profile.json
mv_expect_eq update "cloud mysql username preserved" "${WANT_USER}" "$(jq -r '.mysql.username // empty' "${MV_RUN_DIR}/cloud/update-profile.json")" cloud/update-profile.json

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-profile.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-profile.json")"
mv_record update "createTime preserved, updateTime updated" INFO cloud/update-profile.json "createTime=${CREATE_T} updateTime=${UPDATE_T}"

mv_cli update gcloud-describe -- gcloud database-migration connection-profiles describe "${PROFILE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json && \
  mv_record update "gcloud database-migration connection-profiles describe succeeds after update" PASS cloud/update-gcloud-describe.txt "" || \
  mv_record update "gcloud database-migration connection-profiles describe succeeds after update" FAIL cloud/update-gcloud-describe.txt "gcloud describe failed"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudDMSConnectionProfile "${PROFILE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudDMSConnectionProfile "${PROFILE_K8S}" 300
mv_wait_http delete profile-gone "${PROFILE_URL}" 404
mv_expect_audit delete audit-profile "${PROFILE_ID}" \
  "CreateConnectionProfile,UpdateConnectionProfile,DeleteConnectionProfile"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-profiles GET "${API_BASE}/${PARENT}/connectionProfiles")"
  mv_expect_http delete "REST GET list-profiles returns 200" 200 "${LIST_CODE}" "cloud/delete-list-profiles.json"
  FOUND_DELETED="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.connectionProfiles[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-profiles.json")"
  mv_expect_eq delete "ListConnectionProfiles no longer contains deleted profile" "" "${FOUND_DELETED}" cloud/delete-list-profiles.json
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
