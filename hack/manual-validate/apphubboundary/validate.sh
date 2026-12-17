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

# Human-style validation of the AppHubBoundary controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apphubboundary/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the apphubboundary-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (list discovered-services)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apphub/v1alpha1/apphubboundary/apphubboundary-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AppHubBoundary
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource parameters
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

BOUNDARY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
BOUNDARY_K8S="${BOUNDARY_K8S:-apphubboundary-${MV_UNIQUE_ID}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

API_BASE="https://apphub.googleapis.com/v1"
BOUNDARY_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/boundary"
DISCOVERED_SERVICES_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/discoveredServices"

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
    mv_kubectl get apphubboundary "${BOUNDARY_K8S}" >/dev/null 2>&1 && mv_delete cleanup AppHubBoundary "${BOUNDARY_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-boundary GET "${BOUNDARY_URL}")"
  if [[ "${code}" == "200" ]]; then
    # boundary is a singleton resource in GCP AppHub that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton boundary intact)" PASS cloud/cleanup-leakcheck-boundary.json "HTTP 200 (singleton boundary)"
  else
    mv_record cleanup "no leaked GCP resources (boundary endpoint check)" FAIL cloud/cleanup-leakcheck-boundary.json "HTTP ${code}"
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
mv_enable_apis setup apphub.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AppHubBoundary "${BOUNDARY_K8S}" 300
SNAP="$(mv_snapshot create AppHubBoundary "${BOUNDARY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create boundary "${BOUNDARY_URL}" 200

# AppHubBoundary identity format: projects/{project}/locations/{location}/boundary
WANT_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/boundary"
mv_expect_jq create "cloud boundary name matches parent location" "${MV_RUN_DIR}/cloud/create-boundary.json" '.name' "${WANT_NAME}"

# Verify crmNodeRef if set
WANT_CRM_NODE="$(jq -r '.spec.crmNodeRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_CRM_NODE}" ]]; then
  mv_expect_jq create "cloud crmNode matches spec crmNodeRef" "${MV_RUN_DIR}/cloud/create-boundary.json" '.crmNode' "${WANT_CRM_NODE}"
fi

# gcloud describe out-of-band check
mv_cli create gcloud-describe -- gcloud apphub boundary describe --location="${LOCATION}" --format=json || true
if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" ]]; then
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-boundary.json"
  mv_expect_jq create "gcloud apphub boundary describe matches cloud boundary" "${MV_RUN_DIR}/cloud/create-gcloud-boundary.json" '.name' "${WANT_NAME}"
  if [[ -n "${WANT_CRM_NODE}" ]]; then
    mv_expect_jq create "gcloud apphub boundary describe crmNode matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-boundary.json" '.crmNode' "${WANT_CRM_NODE}"
  fi
fi

# Functional check: listing discovered services within the AppHub boundary
if [[ "${FUNCTIONAL}" == "1" ]]; then
  code="$(mv_rest create functional-list-discovered-services GET "${DISCOVERED_SERVICES_URL}?pageSize=5")"
  mv_expect_http create "functional check: list discovered services responds 200" 200 "${code}" "cloud/create-functional-list-discovered-services.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AppHubBoundary "${BOUNDARY_K8S}" 300
  SNAP="$(mv_snapshot update AppHubBoundary "${BOUNDARY_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update boundary "${BOUNDARY_URL}" 200

  # Verify updated crmNodeRef
  WANT_CRM_NODE_UPDATED="$(jq -r '.spec.crmNodeRef.external // empty' "${SNAP}")"
  if [[ -n "${WANT_CRM_NODE_UPDATED}" ]]; then
    mv_expect_jq update "cloud crmNode matches updated spec crmNodeRef" "${MV_RUN_DIR}/cloud/update-boundary.json" '.crmNode' "${WANT_CRM_NODE_UPDATED}"
  fi

  # gcloud describe out-of-band check after update
  mv_cli update gcloud-describe -- gcloud apphub boundary describe --location="${LOCATION}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" ]]; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-boundary.json"
    if [[ -n "${WANT_CRM_NODE_UPDATED}" ]]; then
      mv_expect_jq update "gcloud apphub boundary describe matches updated crmNode" "${MV_RUN_DIR}/cloud/update-gcloud-boundary.json" '.crmNode' "${WANT_CRM_NODE_UPDATED}"
    fi
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    code="$(mv_rest update functional-list-discovered-services GET "${DISCOVERED_SERVICES_URL}?pageSize=5")"
    mv_expect_http update "functional check: list discovered services responds 200" 200 "${code}" "cloud/update-functional-list-discovered-services.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AppHubBoundary "${BOUNDARY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AppHubBoundary "${BOUNDARY_K8S}" 300
mv_record delete "AppHubBoundary deletion lifecycle in GCP" INFO "cloud/delete-boundary-lifecycle.json" \
  "GCP AppHub API does not support deleting Boundary (singleton resource). KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs check:
# Note: AppHub Boundary API (UpdateBoundary) is an asynchronous LRO and GCP AppHub may or may not emit Admin Activity audit logs depending on organization audit logging config.
# If audit logging is enabled, UpdateBoundary is logged on actuation/update.
AUDIT_LOG_CALLS="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"boundary\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
AUDIT_COUNT="$(echo "${AUDIT_LOG_CALLS}" | jq 'length' 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  mv_expect_audit delete audit-boundary "boundary" "UpdateBoundary,UpdateBoundary"
else
  mv_record delete "audit log write calls on boundary" INFO "" "no audit logs emitted for AppHub Boundary in this project"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
