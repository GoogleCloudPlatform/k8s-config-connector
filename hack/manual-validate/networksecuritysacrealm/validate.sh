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

# Human-style validation of the NetworkSecuritySACRealm controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networksecuritysacrealm/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: networksecuritysacrealm-full test fixture)
#   FUNCTIONAL=0     skip functional checks (listing SAC realms via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networksecurity/v1alpha1/networksecuritysacrealm/networksecuritysacrealm-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkSecuritySACRealm
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
# SACRealm in GCP only supports location "global". Test fixtures recorded against mockgcp
# may specify regional locations like us-central1, which GCP rejects with "Invalid location in resource URL path".
sed -i -E 's/location: [a-z0-9-]+/location: global/' "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  sed -i -E 's/location: [a-z0-9-]+/location: global/' "${UPDATE}"
fi

# Resource identifiers derived from fixture
REALM_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
REALM_ID="${RESOURCE_ID:-${REALM_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

REALM_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/sacRealms"
REALM_URL="${REALM_BASE}/${REALM_ID}"
EXPECTED_REALM_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/sacRealms/${REALM_ID}"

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
    if [[ -n "${REALM_K8S:-}" ]]; then
      mv_kubectl get networksecuritysacrealm "${REALM_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecuritySACRealm "${REALM_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-realm GET "${REALM_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (sac realm gone)" PASS cloud/cleanup-leakcheck-realm.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (sac realm gone)" FAIL cloud/cleanup-leakcheck-realm.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-security secure-access-connect realms describe ${REALM_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (sac realm gone)" FAIL cloud/cleanup-leakcheck-realm.json \
      "HTTP ${code}; clean up manually: gcloud network-security secure-access-connect realms delete ${REALM_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller and out-of-band checks call.
mv_enable_apis setup networksecurity.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
# NetworkSecuritySACRealm has no dependencies.

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkSecuritySACRealm "${REALM_K8S}" 300
SNAP="$(mv_snapshot create NetworkSecuritySACRealm "${REALM_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_SECURITY_SERVICE="$(jq -r '.spec.securityService // empty' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"

mv_wait_http create realm "${REALM_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-realm.json" '.name' "${EXPECTED_REALM_NAME}"
if [[ -n "${WANT_SECURITY_SERVICE}" ]]; then
  mv_expect_jq create "cloud securityService matches spec" "${MV_RUN_DIR}/cloud/create-realm.json" '.securityService' "${WANT_SECURITY_SERVICE}"
fi
GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-realm.json")"
mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-realm.json
mv_expect_jq create "cloud state is PENDING_PARTNER_ATTACHMENT" "${MV_RUN_DIR}/cloud/create-realm.json" '.state' "PENDING_PARTNER_ATTACHMENT"

GOT_KEY="$(jq -r '.pairingKey.key // empty' "${MV_RUN_DIR}/cloud/create-realm.json")"
if [[ -n "${GOT_KEY}" ]]; then
  mv_record create "cloud pairingKey.key is generated" PASS cloud/create-realm.json "key: ${GOT_KEY}"
else
  mv_record create "cloud pairingKey.key is generated" FAIL cloud/create-realm.json "key is empty"
fi

# Describe via gcloud CLI
mv_cli create gcloud-describe-realm -- gcloud network-security secure-access-connect realms describe "${REALM_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-realm.txt" "${MV_RUN_DIR}/cloud/create-gcloud-realm.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-realm.json" '.name' "${EXPECTED_REALM_NAME}"
if [[ -n "${WANT_SECURITY_SERVICE}" ]]; then
  mv_expect_jq create "gcloud describe securityService matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-realm.json" '.securityService' "${WANT_SECURITY_SERVICE}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list realms contains created realm
  mv_cli create gcloud-list-realms -- gcloud network-security secure-access-connect realms list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-realms.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_REALM="$(jq -r --arg name "${EXPECTED_REALM_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list realms contains created realm" "${EXPECTED_REALM_NAME}" "${FOUND_REALM}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkSecuritySACRealm "${REALM_K8S}" 300
  SNAP="$(mv_snapshot update NetworkSecuritySACRealm "${REALM_K8S}")"
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "NetworkSecuritySACRealm has no Update RPC in GCP API; update manifest verifies steady state reconciliation"

  mv_wait_http update realm "${REALM_URL}" 200
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-realm.json" '.name' "${EXPECTED_REALM_NAME}"
  if [[ -n "${WANT_SECURITY_SERVICE}" ]]; then
    mv_expect_jq update "cloud securityService remains unchanged" "${MV_RUN_DIR}/cloud/update-realm.json" '.securityService' "${WANT_SECURITY_SERVICE}"
  fi
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "NetworkSecuritySACRealm is immutable in GCP API (no Update RPC in SSERealmService); update phase skipped"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkSecuritySACRealm "${REALM_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkSecuritySACRealm "${REALM_K8S}" 300
mv_wait_http delete realm-gone "${REALM_URL}" 404
mv_expect_audit delete audit-sacrealm "sacRealms/${REALM_ID}" \
  "CreateSACRealm,DeleteSACRealm"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list realms no longer contains realm
  mv_cli delete gcloud-list-realms -- gcloud network-security secure-access-connect realms list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-realms.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_REALM="$(jq -r --arg name "${EXPECTED_REALM_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "realm removed from gcloud list" "" "${FOUND_REALM}" cloud/delete-gcloud-list.json
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
