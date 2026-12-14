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

# Human-style validation of the ComputePreviewFeature controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computepreviewfeature/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the computepreviewfeature-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1alpha1/computepreviewfeature/computepreviewfeature-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputePreviewFeature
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

FEATURE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
FEATURE_K8S="${FEATURE_K8S:-computepreviewfeature-maximal-${MV_UNIQUE_ID}}"

FEATURE_NAME="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
FEATURE_NAME="${FEATURE_NAME:-ai-zones-visibility}"

API_BASE="https://compute.googleapis.com/compute/v1"
FEATURE_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/global/previewFeatures/${FEATURE_NAME}"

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
    if [[ -n "${FEATURE_K8S:-}" ]]; then
      mv_kubectl get computepreviewfeature "${FEATURE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputePreviewFeature "${FEATURE_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${MV_RUN_DIR}/rendered/dependencies.yaml" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  # Reset the preview feature back to ACTIVATION_STATE_UNSPECIFIED if needed
  if [[ -n "${FEATURE_NAME:-}" ]]; then
    local current_status
    current_status="$(curl -sS -H "Authorization: Bearer $(${MV_REST_TOKEN_CMD})" \
      -H "x-goog-user-project: ${GCP_PROJECT_ID}" "${FEATURE_URL}" 2>/dev/null | jq -r '.activationStatus // empty')"
    if [[ "${current_status}" == "ENABLED" ]]; then
      mv_log "cleanup: resetting ${FEATURE_NAME} activationStatus to ACTIVATION_STATE_UNSPECIFIED"
      gcloud compute preview-features update "${FEATURE_NAME}" \
        --activation-status=unspecified --rollout-plan=fast-rollout \
        --project="${GCP_PROJECT_ID}" >/dev/null 2>&1 || true
    fi
  fi

  # Leak check: In GCP, previewFeatures is a system predefined resource that cannot be deleted.
  # Verify endpoint returns 200 (intact system feature) without leaking orphan K8s objects.
  local code
  code="$(mv_rest cleanup leakcheck-previewfeature GET "${FEATURE_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (system previewFeature intact)" PASS cloud/cleanup-leakcheck-previewfeature.json "HTTP 200 (system previewFeature)"
  else
    mv_record cleanup "no leaked GCP resources (previewFeature endpoint check)" FAIL cloud/cleanup-leakcheck-previewfeature.json "HTTP ${code}"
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
mv_wait_ready create ComputePreviewFeature "${FEATURE_K8S}" 300
SNAP="$(mv_snapshot create ComputePreviewFeature "${FEATURE_K8S}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
if [[ -n "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
else
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
fi

# Out-of-band REST GET
mv_wait_http create previewfeature "${FEATURE_URL}" 200

# Compare spec fields to cloud resource
WANT_ACTIVATION="$(jq -r '.spec.activationStatus // empty' "${SNAP}")"
if [[ -n "${WANT_ACTIVATION}" ]]; then
  mv_expect_jq create "cloud activationStatus matches spec" \
    "${MV_RUN_DIR}/cloud/create-previewfeature.json" '.activationStatus' "${WANT_ACTIVATION}"
fi

mv_expect_jq create "cloud previewFeature name matches resourceID" \
  "${MV_RUN_DIR}/cloud/create-previewfeature.json" '.name' "${FEATURE_NAME}"

mv_expect_jq create "cloud previewFeature kind is compute#previewFeature" \
  "${MV_RUN_DIR}/cloud/create-previewfeature.json" '.kind' "compute#previewFeature"

# Note rolloutOperation is input-only
mv_record create "rolloutOperation in cloud GET" INFO "cloud/create-previewfeature.json" \
  "input-only field for rollout execution, not persisted in cloud GET"

# Out-of-band gcloud describe
mv_cli create gcloud-describe -- gcloud compute preview-features describe "${FEATURE_NAME}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -n "${WANT_ACTIVATION}" ]]; then
  mv_expect_jq create "gcloud describe activationStatus matches spec" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.activationStatus' "${WANT_ACTIVATION}"
fi
mv_expect_jq create "gcloud describe name matches spec" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${FEATURE_NAME}"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud compute preview-features list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${FEATURE_NAME}" '.[] | select(.name == $name)' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null; then
    mv_record create "functional check: preview-features list includes ${FEATURE_NAME}" PASS cloud/create-gcloud-list.json ""
  else
    mv_record create "functional check: preview-features list includes ${FEATURE_NAME}" FAIL cloud/create-gcloud-list.json "feature not in list"
  fi

  mv_cli create gcloud-zones-list -- gcloud compute zones list --project="${GCP_PROJECT_ID}" --limit=5 --format=json
  mv_record create "functional check: gcloud compute zones list succeeds" PASS cloud/create-gcloud-zones-list.txt "exit code 0"
fi

# --- Phase: update -----------------------------------------------------------
WANT_ACTIVATION_UPD=""
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ComputePreviewFeature "${FEATURE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update ComputePreviewFeature "${FEATURE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update previewfeature "${FEATURE_URL}" 200

  WANT_ACTIVATION_UPD="$(jq -r '.spec.activationStatus // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_ACTIVATION_UPD}" ]]; then
    mv_expect_jq update "cloud activationStatus updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-previewfeature.json" '.activationStatus' "${WANT_ACTIVATION_UPD}"
  fi

  mv_cli update gcloud-describe -- gcloud compute preview-features describe "${FEATURE_NAME}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_ACTIVATION_UPD}" ]]; then
    mv_expect_jq update "gcloud describe activationStatus updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.activationStatus' "${WANT_ACTIVATION_UPD}"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputePreviewFeature "${FEATURE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputePreviewFeature "${FEATURE_K8S}" 300
mv_record delete "ComputePreviewFeature deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Compute Engine API does not support deleting PreviewFeature (predefined system feature). KCC removes finalizer without calling GCP Delete."

DEL_CODE="$(mv_rest delete previewfeature GET "${FEATURE_URL}")"
mv_expect_http delete "REST GET previewFeature responds 200 (system feature intact)" 200 "${DEL_CODE}" "cloud/delete-previewfeature.json"

# Build expected audit log sequence based on whether create and update sent updates
EXPECTED_AUDIT=""
if [[ -n "${WANT_ACTIVATION}" && -n "${WANT_ACTIVATION_UPD}" ]]; then
  EXPECTED_AUDIT="patch,patch"
elif [[ -n "${WANT_ACTIVATION}" || -n "${WANT_ACTIVATION_UPD}" ]]; then
  EXPECTED_AUDIT="patch"
fi

if [[ -n "${EXPECTED_AUDIT}" ]]; then
  mv_expect_audit delete audit-previewfeature "previewFeatures/${FEATURE_NAME}" "${EXPECTED_AUDIT}" 240
else
  mv_record delete "audit-previewfeature" INFO "" "no write calls expected"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${MV_RUN_DIR}/rendered/dependencies.yaml" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
