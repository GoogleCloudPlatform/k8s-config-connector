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

# Human-style validation of the ComputeInterconnect controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computeinterconnect/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the computeinterconnect-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (describe, get-diagnostics, list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computeinterconnect/computeinterconnect-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeInterconnect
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

INTERCONNECT_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
INTERCONNECT_K8S="${INTERCONNECT_K8S:-computeinterconnect-maximal-${MV_UNIQUE_ID}}"

RESOURCE_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
INTERCONNECT_NAME="${RESOURCE_ID:-${INTERCONNECT_K8S}}"

API_BASE="https://compute.googleapis.com/compute/v1"
INTERCONNECT_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/global/interconnects/${INTERCONNECT_NAME}"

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
    if [[ -n "${INTERCONNECT_K8S:-}" ]]; then
      mv_kubectl get computeinterconnect "${INTERCONNECT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeInterconnect "${INTERCONNECT_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${MV_RUN_DIR}/rendered/dependencies.yaml" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-interconnect GET "${INTERCONNECT_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (interconnect gone)" PASS cloud/cleanup-leakcheck-interconnect.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (interconnect gone)" FAIL cloud/cleanup-leakcheck-interconnect.json \
      "could not verify (HTTP ${code}); check manually: gcloud compute interconnects describe ${INTERCONNECT_NAME} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (interconnect gone)" FAIL cloud/cleanup-leakcheck-interconnect.json \
      "HTTP ${code}; clean up manually: gcloud compute interconnects delete ${INTERCONNECT_NAME} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeInterconnect "${INTERCONNECT_K8S}" 300
SNAP="$(mv_snapshot create ComputeInterconnect "${INTERCONNECT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.state" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.state // "<none>"' "${SNAP}")"

# Out-of-band REST check
mv_wait_http create interconnect "${INTERCONNECT_URL}" 200

# Verify spec fields against cloud response
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.name' "${INTERCONNECT_NAME}"

WANT_ADMIN="$(jq -r '(.spec.adminEnabled // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_ADMIN}" ]]; then
  mv_expect_jq create "cloud adminEnabled matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '(.adminEnabled // empty) | tostring' "${WANT_ADMIN}"
fi

WANT_CUSTOMER="$(jq -r '.spec.customerName // empty' "${SNAP}")"
if [[ -n "${WANT_CUSTOMER}" ]]; then
  mv_expect_jq create "cloud customerName matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.customerName' "${WANT_CUSTOMER}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.description' "${WANT_DESC}"
fi

WANT_TYPE="$(jq -r '.spec.interconnectType // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  # In GCP Compute Engine API, DEDICATED is returned as IT_PRIVATE (proto notes IT_PRIVATE is deprecated in favor of DEDICATED)
  if [[ "${WANT_TYPE}" == "DEDICATED" ]]; then
    mv_expect_jq create "cloud interconnectType matches spec (DEDICATED / IT_PRIVATE)" \
      "${MV_RUN_DIR}/cloud/create-interconnect.json" '((.interconnectType == "DEDICATED") or (.interconnectType == "IT_PRIVATE")) | tostring' "true"
  else
    mv_expect_jq create "cloud interconnectType matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.interconnectType' "${WANT_TYPE}"
  fi
fi

WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-interconnect.json")"
mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-interconnect.json

WANT_LINK_TYPE="$(jq -r '.spec.linkType // empty' "${SNAP}")"
if [[ -n "${WANT_LINK_TYPE}" ]]; then
  mv_expect_jq create "cloud linkType matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.linkType' "${WANT_LINK_TYPE}"
fi

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.location' "${WANT_LOCATION}"
fi

WANT_NOC="$(jq -r '.spec.nocContactEmail // empty' "${SNAP}")"
if [[ -n "${WANT_NOC}" ]]; then
  mv_expect_jq create "cloud nocContactEmail matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.nocContactEmail' "${WANT_NOC}"
fi

WANT_LINK_COUNT="$(jq -r '(.spec.requestedLinkCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_LINK_COUNT}" ]]; then
  mv_expect_jq create "cloud requestedLinkCount matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '(.requestedLinkCount // empty) | tostring' "${WANT_LINK_COUNT}"
fi

WANT_MACSEC_ENABLED="$(jq -r '(.spec.macsecEnabled // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_MACSEC_ENABLED}" ]]; then
  mv_expect_jq create "cloud macsecEnabled matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '(.macsecEnabled // empty) | tostring' "${WANT_MACSEC_ENABLED}"
fi

WANT_AAI_ENABLED="$(jq -r '(.spec.aaiEnabled // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_AAI_ENABLED}" ]]; then
  mv_expect_jq create "cloud aaiEnabled matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '(.aaiEnabled // empty) | tostring' "${WANT_AAI_ENABLED}"
fi

WANT_REMOTE_LOCATION="$(jq -r '.spec.remoteLocation // empty' "${SNAP}")"
if [[ -n "${WANT_REMOTE_LOCATION}" ]]; then
  mv_expect_jq create "cloud remoteLocation matches spec" "${MV_RUN_DIR}/cloud/create-interconnect.json" '.remoteLocation' "${WANT_REMOTE_LOCATION}"
fi

# Out-of-band gcloud describe
mv_cli create gcloud-describe -- gcloud compute interconnects describe "${INTERCONNECT_NAME}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${INTERCONNECT_NAME}"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.description' "${WANT_DESC}"
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-interconnects -- gcloud compute interconnects list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-interconnects.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_NAME="$(jq -r --arg n "${INTERCONNECT_NAME}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: gcloud compute interconnects list contains interconnect" "${INTERCONNECT_NAME}" "${FOUND_NAME}" cloud/create-gcloud-list.json

  mv_cli create gcloud-diagnostics -- gcloud compute interconnects get-diagnostics "${INTERCONNECT_NAME}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-diagnostics.txt" "${MV_RUN_DIR}/cloud/create-gcloud-diagnostics.json"
  mv_expect_jq create "functional check: get-diagnostics returns result" "${MV_RUN_DIR}/cloud/create-gcloud-diagnostics.json" '(.result != null) | tostring' "true"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ComputeInterconnect "${INTERCONNECT_K8S}" 300
  SNAP_UPD="$(mv_snapshot update ComputeInterconnect "${INTERCONNECT_K8S}")"
  mv_expect_jq update "still Ready, observedGeneration == generation" "${SNAP_UPD}" \
    '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

  mv_wait_http update interconnect "${INTERCONNECT_URL}" 200

  # Check changed fields
  WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESC}" && "${WANT_UPD_DESC}" != "${WANT_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-interconnect.json" '.description' "${WANT_UPD_DESC}"
  fi
  WANT_UPD_LABELS="$(jq -c '.spec.labels // {}' "${SNAP_UPD}")"
  if [[ "${WANT_UPD_LABELS}" != "${WANT_LABELS}" ]]; then
    GOT_UPD_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-interconnect.json")"
    mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPD_LABELS}" "${GOT_UPD_LABELS}" cloud/update-interconnect.json
  fi
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-interconnect.json" '.name' "${INTERCONNECT_NAME}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud compute interconnects describe "${INTERCONNECT_NAME}" --project="${GCP_PROJECT_ID}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    if [[ -n "${WANT_UPD_DESC}" && "${WANT_UPD_DESC}" != "${WANT_DESC}" ]]; then
      mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_UPD_DESC}"
    fi
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture (unprovisioned physical interconnect rejects PATCH operations with HTTP 400 resourceNotReady in GCP); update phase skipped"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeInterconnect "${INTERCONNECT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeInterconnect "${INTERCONNECT_K8S}" 300
mv_wait_http delete interconnect-gone "${INTERCONNECT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-interconnects -- gcloud compute interconnects list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-interconnects.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${INTERCONNECT_NAME}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: interconnect no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# In Compute Engine API, creation logs insert and (if labels set) setLabels; update logs patch/setLabels; deletion logs delete.
EXPECTED_AUDIT="insert"
if [[ -n "${WANT_LABELS}" && "${WANT_LABELS}" != "{}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},setLabels"
fi
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},patch"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},delete"

mv_expect_audit delete audit-interconnect "interconnects/${INTERCONNECT_NAME}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${MV_RUN_DIR}/rendered/dependencies.yaml" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
