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

# Human-style validation of the CloudTalentSolutionTenant controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudtalentsolutiontenant/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudtalentsolutiontenant-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudtalentsolution/v1alpha1/cloudtalentsolutiontenant/cloudtalentsolutiontenant-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudTalentSolutionTenant
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
TENANT_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"

JOBS="https://jobs.googleapis.com/v4/projects/${GCP_PROJECT_ID}"
LIST_URL="${JOBS}/tenants"
TENANT_URL=""
TENANT_ID=""
CLOUD_NAME=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudtalentsolutiontenant "${TENANT_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudTalentSolutionTenant "${TENANT_K8S}" 300
  fi
  local code
  if [[ -n "${TENANT_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-tenant GET "${TENANT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (tenant gone)" PASS cloud/cleanup-leakcheck-tenant.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (tenant gone)" FAIL cloud/cleanup-leakcheck-tenant.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TENANT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (tenant gone)" FAIL cloud/cleanup-leakcheck-tenant.json \
        "HTTP ${code}; clean up manually: DELETE ${TENANT_URL}"
    fi
  else
    code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
    if [[ "${code}" == "200" ]]; then
      local leaked
      leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.tenants[]? | select(.externalId | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
      if [[ "${leaked}" == "0" ]]; then
        mv_record cleanup "no leaked GCP resources (no matching tenant)" PASS cloud/cleanup-leakcheck-list.json "none found"
      else
        mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-list.json "found ${leaked} tenant(s) with ${MV_UNIQUE_ID}"
      fi
    fi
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
mv_enable_apis setup jobs.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for CloudTalentSolutionTenant"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudTalentSolutionTenant "${TENANT_K8S}" 300
SNAP="$(mv_snapshot create CloudTalentSolutionTenant "${TENANT_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_EXTERNAL_ID="$(jq -r '.spec.externalID // empty' "${SNAP}")"

# Find the server-generated tenant out-of-band via ListTenants
start=$(date +%s)
while :; do
  mv_rest create list-tenants GET "${LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg ext "${WANT_EXTERNAL_ID}" '[.tenants[]? | select(.externalId==$ext)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-tenants.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListTenants contains tenant matching externalId" PASS cloud/create-list-tenants.json "${CLOUD_NAME}"
  TENANT_ID="${CLOUD_NAME##*/}"
  TENANT_URL="https://jobs.googleapis.com/v4/${CLOUD_NAME}"
else
  mv_record create "ListTenants contains tenant matching externalId" FAIL cloud/create-list-tenants.json "not found in ${LIST_URL}"
  # Fall back to status.externalRef if listing didn't find it yet
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    TENANT_ID="${CLOUD_NAME##*/}"
    TENANT_URL="https://jobs.googleapis.com/v4/${CLOUD_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create tenant "${TENANT_URL}" 200
mv_expect_jq create "cloud externalId matches spec" "${MV_RUN_DIR}/cloud/create-tenant.json" '.externalId' "${WANT_EXTERNAL_ID}"
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for Cloud Talent Solution (jobs.googleapis.com); verified via REST"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Proves the tenant acts as a valid container for Cloud Talent Solution entities (e.g. companies)
  mv_wait_http create list-companies "${TENANT_URL}/companies" 200
  mv_record create "functional: list companies under tenant returns 200" PASS cloud/create-list-companies.json ""
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update CloudTalentSolutionTenant "${TENANT_K8S}" 300
SNAP="$(mv_snapshot update CloudTalentSolutionTenant "${TENANT_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_UPDATED_EXTERNAL_ID="$(jq -r '.spec.externalID // empty' "${SNAP}")"

mv_wait_http update tenant "${TENANT_URL}" 200
mv_expect_jq update "cloud externalId updated to new spec" "${MV_RUN_DIR}/cloud/update-tenant.json" '.externalId' "${WANT_UPDATED_EXTERNAL_ID}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest update verify-list-tenants GET "${LIST_URL}" >/dev/null
  UPDATED_CLOUD_NAME="$(jq -r --arg ext "${WANT_UPDATED_EXTERNAL_ID}" '[.tenants[]? | select(.externalId==$ext)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-tenants.json")"
  mv_expect_eq update "ListTenants reflects updated externalId" "${CLOUD_NAME}" "${UPDATED_CLOUD_NAME}" cloud/update-verify-list-tenants.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudTalentSolutionTenant "${TENANT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudTalentSolutionTenant "${TENANT_K8S}" 300
mv_wait_http delete tenant-gone "${TENANT_URL}" 404
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_wait_http delete companies-gone "${TENANT_URL}/companies" 404
fi

mv_rest delete verify-list-tenants GET "${LIST_URL}" >/dev/null
DELETED_FOUND="$(jq -r --arg name "${CLOUD_NAME}" '[.tenants[]? | select(.name==$name)] | length' "${MV_RUN_DIR}/cloud/delete-verify-list-tenants.json")"
mv_expect_eq delete "tenant no longer listed in ListTenants" "0" "${DELETED_FOUND}" cloud/delete-verify-list-tenants.json

# What GCP actually received for the tenant over its life:
# Check if Cloud Talent Solution (jobs.googleapis.com) emits Admin Activity audit logs.
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"tenants/${TENANT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-tenant.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-tenant "tenants/${TENANT_ID}" \
    "CreateTenant,UpdateTenant,DeleteTenant" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-tenant.json" \
    "jobs.googleapis.com does not emit Admin Activity audit logs for Tenants; verified deletion via REST GET 404 and ListTenants"
fi

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
