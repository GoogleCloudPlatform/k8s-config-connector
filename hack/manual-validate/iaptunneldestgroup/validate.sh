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

# Human-style validation of the IAPTunnelDestGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iaptunneldestgroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/destgroup)
#   FUNCTIONAL=0     skip functional checks (listing destination groups via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/iap/v1alpha1/iaptunneldestgroup/iaptunneldestgroup-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/destgroup"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init IAPTunnelDestGroup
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
DESTGROUP_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DESTGROUP_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DESTGROUP_ID="${DESTGROUP_ID:-${DESTGROUP_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

IAP_BASE="https://iap.googleapis.com/v1/projects/${GCP_PROJECT_ID}/iap_tunnel/locations/${LOCATION}"
DESTGROUP_URL="${IAP_BASE}/destGroups/${DESTGROUP_ID}"
LIST_URL="${IAP_BASE}/destGroups"
EXPECTED_CLOUD_NAME="projects/${GCP_PROJECT_NUMBER}/iap_tunnel/locations/${LOCATION}/destGroups/${DESTGROUP_ID}"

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
    mv_kubectl get iaptunneldestgroup "${DESTGROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAPTunnelDestGroup "${DESTGROUP_K8S}" 300
  fi
  local code
  code="$(mv_rest cleanup leakcheck-destgroup GET "${DESTGROUP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (destGroup gone)" PASS cloud/cleanup-leakcheck-destgroup.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (destGroup gone)" FAIL cloud/cleanup-leakcheck-destgroup.json \
      "could not verify (HTTP ${code}); check manually: gcloud iap tcp dest-groups describe ${DESTGROUP_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (destGroup gone)" FAIL cloud/cleanup-leakcheck-destgroup.json \
      "HTTP ${code}; clean up manually: gcloud iap tcp dest-groups delete ${DESTGROUP_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup iap.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAPTunnelDestGroup "${DESTGROUP_K8S}" 300
SNAP="$(mv_snapshot create IAPTunnelDestGroup "${DESTGROUP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_CIDRS="$(jq -r '[.spec.cidrs[]?] | sort | join(",")' "${SNAP}")"
WANT_FQDNS="$(jq -r '[.spec.fqdns[]?] | sort | join(",")' "${SNAP}")"

mv_wait_http create destgroup "${DESTGROUP_URL}" 200
mv_expect_jq create "cloud destGroup name matches expected ID" "${MV_RUN_DIR}/cloud/create-destgroup.json" '.name' "${EXPECTED_CLOUD_NAME}"

GOT_CIDRS="$(jq -r '[.cidrs[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-destgroup.json")"
mv_expect_eq create "cloud cidrs match spec" "${WANT_CIDRS}" "${GOT_CIDRS}" cloud/create-destgroup.json

GOT_FQDNS="$(jq -r '[.fqdns[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-destgroup.json")"
mv_expect_eq create "cloud fqdns match spec" "${WANT_FQDNS}" "${GOT_FQDNS}" cloud/create-destgroup.json

mv_cli create gcloud-describe -- gcloud iap tcp dest-groups describe "${DESTGROUP_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe cidrs match spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '([.cidrs[]?] | sort | join(","))' "${WANT_CIDRS}"
mv_expect_jq create "gcloud describe fqdns match spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '([.fqdns[]?] | sort | join(","))' "${WANT_FQDNS}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud iap tcp dest-groups list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${DESTGROUP_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created dest-group" PASS cloud/create-gcloud-list.json "found ${DESTGROUP_ID} in list"
  else
    mv_record create "gcloud list contains created dest-group" FAIL cloud/create-gcloud-list.json "dest-group ${DESTGROUP_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update IAPTunnelDestGroup "${DESTGROUP_K8S}" 300
  SNAP="$(mv_snapshot update IAPTunnelDestGroup "${DESTGROUP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_CIDRS="$(jq -r '[.spec.cidrs[]?] | sort | join(",")' "${SNAP}")"
  WANT_FQDNS="$(jq -r '[.spec.fqdns[]?] | sort | join(",")' "${SNAP}")"

  mv_wait_http update destgroup "${DESTGROUP_URL}" 200
  GOT_CIDRS="$(jq -r '[.cidrs[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-destgroup.json")"
  mv_expect_eq update "cloud cidrs updated to new spec" "${WANT_CIDRS}" "${GOT_CIDRS}" cloud/update-destgroup.json

  GOT_FQDNS="$(jq -r '[.fqdns[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-destgroup.json")"
  mv_expect_eq update "cloud fqdns updated to new spec" "${WANT_FQDNS}" "${GOT_FQDNS}" cloud/update-destgroup.json

  mv_cli update gcloud-describe -- gcloud iap tcp dest-groups describe "${DESTGROUP_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe cidrs updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '([.cidrs[]?] | sort | join(","))' "${WANT_CIDRS}"
  mv_expect_jq update "gcloud describe fqdns updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '([.fqdns[]?] | sort | join(","))' "${WANT_FQDNS}"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady IAPTunnelDestGroup "${DESTGROUP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAPTunnelDestGroup "${DESTGROUP_K8S}" 300
mv_wait_http delete destgroup-gone "${DESTGROUP_URL}" 404
mv_record delete "audit logs" INFO "" "iap.googleapis.com does not emit admin activity audit logs for destGroups"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud iap tcp dest-groups list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${DESTGROUP_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "dest-group removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "dest-group removed from gcloud list" FAIL cloud/delete-gcloud-list.txt "dest-group ${DESTGROUP_ID} still listed"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
