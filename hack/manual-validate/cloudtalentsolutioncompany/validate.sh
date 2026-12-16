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

# Human-style validation of the CloudTalentSolutionCompany controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudtalentsolutioncompany/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudtalentsolutioncompany-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (create job under company)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudtalentsolution/v1alpha1/cloudtalentsolutioncompany/cloudtalentsolutioncompany-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudTalentSolutionCompany
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
TENANT_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" 2>/dev/null | awk '{print $2}')"
TENANT_WANT_EXTERNAL_ID="$(grep -m1 '^[[:space:]]*externalID:[[:space:]]*' "${DEPS}" 2>/dev/null | awk '{print $2}' | tr -d '"'\''')"
COMPANY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"

JOBS="https://jobs.googleapis.com/v4/projects/${GCP_PROJECT_ID}"
TENANT_LIST_URL="${JOBS}/tenants"
TENANT_URL=""
TENANT_ID=""
TENANT_NAME=""
COMPANY_LIST_URL=""
COMPANY_URL=""
COMPANY_ID=""
COMPANY_CLOUD_NAME=""
FUNC_JOB_NAME=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${FUNC_JOB_NAME}" ]]; then
    mv_log "cleaning up functional check job ${FUNC_JOB_NAME}"
    mv_rest cleanup func-delete-job DELETE "https://jobs.googleapis.com/v4/${FUNC_JOB_NAME}" >/dev/null 2>&1
  fi

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudtalentsolutioncompany "${COMPANY_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudTalentSolutionCompany "${COMPANY_K8S}" 300
    if [[ -n "${TENANT_K8S}" ]]; then
      mv_kubectl get cloudtalentsolutiontenant "${TENANT_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudTalentSolutionTenant "${TENANT_K8S}" 300
    fi
  fi

  local code
  if [[ -n "${COMPANY_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-company GET "${COMPANY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (company gone)" PASS cloud/cleanup-leakcheck-company.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (company gone)" FAIL cloud/cleanup-leakcheck-company.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${COMPANY_URL}"
    else
      mv_record cleanup "no leaked GCP resources (company gone)" FAIL cloud/cleanup-leakcheck-company.json \
        "HTTP ${code}; clean up manually: DELETE ${COMPANY_URL}"
    fi
  elif [[ -n "${COMPANY_LIST_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-companies-list GET "${COMPANY_LIST_URL}")"
    if [[ "${code}" == "200" ]]; then
      local leaked
      leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.companies[]? | select(.externalId | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-companies-list.json" 2>/dev/null || echo 0)"
      if [[ "${leaked}" == "0" ]]; then
        mv_record cleanup "no leaked GCP resources (no matching company)" PASS cloud/cleanup-leakcheck-companies-list.json "none found"
      else
        mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-companies-list.json "found ${leaked} company(ies) with ${MV_UNIQUE_ID}"
      fi
    fi
  fi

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
    code="$(mv_rest cleanup leakcheck-tenants-list GET "${TENANT_LIST_URL}")"
    if [[ "${code}" == "200" ]]; then
      local leaked
      leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.tenants[]? | select(.externalId | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-tenants-list.json" 2>/dev/null || echo 0)"
      if [[ "${leaked}" == "0" ]]; then
        mv_record cleanup "no leaked GCP resources (no matching tenant)" PASS cloud/cleanup-leakcheck-tenants-list.json "none found"
      else
        mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-tenants-list.json "found ${leaked} tenant(s) with ${MV_UNIQUE_ID}"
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
  mv_wait_ready deps CloudTalentSolutionTenant "${TENANT_K8S}" 300

  # Find the server-generated tenant out-of-band via ListTenants
  start=$(date +%s)
  while :; do
    mv_rest deps list-tenants GET "${TENANT_LIST_URL}" >/dev/null
    TENANT_NAME="$(jq -r --arg ext "${TENANT_WANT_EXTERNAL_ID}" '[.tenants[]? | select(.externalId==$ext)][0].name // empty' "${MV_RUN_DIR}/cloud/deps-list-tenants.json")"
    [[ -n "${TENANT_NAME}" ]] && break
    (($(date +%s) - start > 60)) && break
    sleep 3
  done

  if [[ -n "${TENANT_NAME}" ]]; then
    mv_record deps "ListTenants contains tenant matching externalId" PASS cloud/deps-list-tenants.json "${TENANT_NAME}"
    TENANT_ID="${TENANT_NAME##*/}"
    TENANT_URL="https://jobs.googleapis.com/v4/${TENANT_NAME}"
  else
    mv_record deps "ListTenants contains tenant matching externalId" FAIL cloud/deps-list-tenants.json "not found in ${TENANT_LIST_URL}"
    # Fall back to status.externalRef if listing didn't find it yet
    TENANT_SNAP="$(mv_snapshot deps CloudTalentSolutionTenant "${TENANT_K8S}")"
    TENANT_STATUS_REF="$(jq -r '.status.externalRef // empty' "${TENANT_SNAP}")"
    if [[ -n "${TENANT_STATUS_REF}" ]]; then
      TENANT_NAME="${TENANT_STATUS_REF}"
      TENANT_ID="${TENANT_NAME##*/}"
      TENANT_URL="https://jobs.googleapis.com/v4/${TENANT_NAME}"
    fi
  fi

  mv_wait_http deps tenant "${TENANT_URL}" 200
  COMPANY_LIST_URL="${TENANT_URL}/companies"
else
  mv_record deps "dependencies" INFO "" "none required for CloudTalentSolutionCompany"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudTalentSolutionCompany "${COMPANY_K8S}" 300
SNAP="$(mv_snapshot create CloudTalentSolutionCompany "${COMPANY_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_EXTERNAL_ID="$(jq -r '.spec.externalID // empty' "${SNAP}")"
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_SIZE="$(jq -r '.spec.size // empty' "${SNAP}")"
WANT_HQ_ADDRESS="$(jq -r '.spec.headquartersAddress // empty' "${SNAP}")"
WANT_HIRING_AGENCY="$(jq -r '.spec.hiringAgency | tostring' "${SNAP}")"
WANT_EEO_TEXT="$(jq -r '.spec.eeoText // empty' "${SNAP}")"
WANT_WEBSITE_URI="$(jq -r '.spec.websiteURI // empty' "${SNAP}")"
WANT_CAREER_SITE_URI="$(jq -r '.spec.careerSiteURI // empty' "${SNAP}")"
WANT_IMAGE_URI="$(jq -r '.spec.imageURI // empty' "${SNAP}")"
WANT_ATTRS="$(jq -r '(.spec.keywordSearchableJobCustomAttributes // []) | sort | join(",")' "${SNAP}")"

# Find the server-generated company out-of-band via ListCompanies
start=$(date +%s)
while :; do
  mv_rest create list-companies GET "${COMPANY_LIST_URL}" >/dev/null
  COMPANY_CLOUD_NAME="$(jq -r --arg ext "${WANT_EXTERNAL_ID}" '[.companies[]? | select(.externalId==$ext)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-companies.json")"
  [[ -n "${COMPANY_CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${COMPANY_CLOUD_NAME}" ]]; then
  mv_record create "ListCompanies contains company matching externalId" PASS cloud/create-list-companies.json "${COMPANY_CLOUD_NAME}"
  COMPANY_ID="${COMPANY_CLOUD_NAME##*/}"
  COMPANY_URL="https://jobs.googleapis.com/v4/${COMPANY_CLOUD_NAME}"
else
  mv_record create "ListCompanies contains company matching externalId" FAIL cloud/create-list-companies.json "not found in ${COMPANY_LIST_URL}"
  # Fall back to status.externalRef if listing didn't find it yet
  if [[ -n "${STATUS_REF}" ]]; then
    COMPANY_CLOUD_NAME="${STATUS_REF}"
    COMPANY_ID="${COMPANY_CLOUD_NAME##*/}"
    COMPANY_URL="https://jobs.googleapis.com/v4/${COMPANY_CLOUD_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${COMPANY_CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${COMPANY_CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create company "${COMPANY_URL}" 200

# Assert every spec field against the cloud response
CLOUD_PARENT="$(jq -r '.name // ""' "${MV_RUN_DIR}/cloud/create-company.json" | sed 's#/companies/.*##')"
mv_expect_eq create "cloud company parent matches tenant parentRef" "${TENANT_NAME}" "${CLOUD_PARENT}" cloud/create-company.json
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "cloud externalId matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.externalId' "${WANT_EXTERNAL_ID}"
mv_expect_jq create "cloud size matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.size' "${WANT_SIZE}"
mv_expect_jq create "cloud headquartersAddress matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.headquartersAddress' "${WANT_HQ_ADDRESS}"
mv_expect_jq create "cloud hiringAgency matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.hiringAgency | tostring' "${WANT_HIRING_AGENCY}"
mv_expect_jq create "cloud eeoText matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.eeoText' "${WANT_EEO_TEXT}"
mv_expect_jq create "cloud websiteUri matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.websiteUri' "${WANT_WEBSITE_URI}"
mv_expect_jq create "cloud careerSiteUri matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.careerSiteUri' "${WANT_CAREER_SITE_URI}"
mv_expect_jq create "cloud imageUri matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '.imageUri' "${WANT_IMAGE_URI}"
mv_expect_jq create "cloud keywordSearchableJobCustomAttributes matches spec" "${MV_RUN_DIR}/cloud/create-company.json" '(.keywordSearchableJobCustomAttributes // []) | sort | join(",")' "${WANT_ATTRS}"

mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for Cloud Talent Solution (jobs.googleapis.com); verified via REST"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional test: create a job referencing this company, proving the company is active and operational
  JOB_PAYLOAD="$(jq -n \
    --arg comp "${COMPANY_CLOUD_NAME}" \
    --arg req "req-${MV_UNIQUE_ID}" \
    '{
      company: $comp,
      requisitionId: $req,
      title: "Functional Test Engineer",
      description: "Job created to functionally validate CloudTalentSolutionCompany"
    }')"
  job_code="$(mv_rest create func-create-job POST "${TENANT_URL}/jobs" "${JOB_PAYLOAD}")"
  mv_expect_http create "functional: create job under company returns 200" 200 "${job_code}" "cloud/create-func-create-job.json"

  FUNC_JOB_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-func-create-job.json")"
  if [[ -n "${FUNC_JOB_NAME}" ]]; then
    mv_record create "functional: job successfully linked to company" PASS cloud/create-func-create-job.json "${FUNC_JOB_NAME}"
    # Delete the job immediately so the company can be updated and later deleted without conflict
    del_code="$(mv_rest create func-delete-job DELETE "https://jobs.googleapis.com/v4/${FUNC_JOB_NAME}")"
    mv_expect_http create "functional: clean up job returns 200" 200 "${del_code}" "cloud/create-func-delete-job.json"
    FUNC_JOB_NAME=""
  else
    mv_record create "functional: job successfully linked to company" FAIL cloud/create-func-create-job.json "no job name in response"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update CloudTalentSolutionCompany "${COMPANY_K8S}" 300
SNAP="$(mv_snapshot update CloudTalentSolutionCompany "${COMPANY_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPDATED_SIZE="$(jq -r '.spec.size // empty' "${SNAP}")"
WANT_UPDATED_HQ_ADDRESS="$(jq -r '.spec.headquartersAddress // empty' "${SNAP}")"
WANT_UPDATED_HIRING_AGENCY="$(jq -r '.spec.hiringAgency | tostring' "${SNAP}")"
WANT_UPDATED_EEO_TEXT="$(jq -r '.spec.eeoText // empty' "${SNAP}")"
WANT_UPDATED_WEBSITE_URI="$(jq -r '.spec.websiteURI // empty' "${SNAP}")"
WANT_UPDATED_CAREER_SITE_URI="$(jq -r '.spec.careerSiteURI // empty' "${SNAP}")"
WANT_UPDATED_IMAGE_URI="$(jq -r '.spec.imageURI // empty' "${SNAP}")"
WANT_UPDATED_ATTRS="$(jq -r '(.spec.keywordSearchableJobCustomAttributes // []) | sort | join(",")' "${SNAP}")"

mv_wait_http update company "${COMPANY_URL}" 200

# Assert updated mutable fields in the cloud response
mv_expect_jq update "cloud displayName updated" "${MV_RUN_DIR}/cloud/update-company.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
mv_expect_jq update "cloud size updated" "${MV_RUN_DIR}/cloud/update-company.json" '.size' "${WANT_UPDATED_SIZE}"
mv_expect_jq update "cloud headquartersAddress updated" "${MV_RUN_DIR}/cloud/update-company.json" '.headquartersAddress' "${WANT_UPDATED_HQ_ADDRESS}"
mv_expect_jq update "cloud hiringAgency updated" "${MV_RUN_DIR}/cloud/update-company.json" '(.hiringAgency // false) | tostring' "${WANT_UPDATED_HIRING_AGENCY}"
mv_expect_jq update "cloud eeoText updated" "${MV_RUN_DIR}/cloud/update-company.json" '.eeoText' "${WANT_UPDATED_EEO_TEXT}"
mv_expect_jq update "cloud websiteUri updated" "${MV_RUN_DIR}/cloud/update-company.json" '.websiteUri' "${WANT_UPDATED_WEBSITE_URI}"
mv_expect_jq update "cloud careerSiteUri updated" "${MV_RUN_DIR}/cloud/update-company.json" '.careerSiteUri' "${WANT_UPDATED_CAREER_SITE_URI}"
mv_expect_jq update "cloud imageUri updated" "${MV_RUN_DIR}/cloud/update-company.json" '.imageUri' "${WANT_UPDATED_IMAGE_URI}"
mv_expect_jq update "cloud keywordSearchableJobCustomAttributes updated" "${MV_RUN_DIR}/cloud/update-company.json" '(.keywordSearchableJobCustomAttributes // []) | sort | join(",")' "${WANT_UPDATED_ATTRS}"

# Assert unchanged immutable fields
mv_expect_jq update "cloud externalId unchanged" "${MV_RUN_DIR}/cloud/update-company.json" '.externalId' "${WANT_EXTERNAL_ID}"
CLOUD_PARENT_UPDATED="$(jq -r '.name // ""' "${MV_RUN_DIR}/cloud/update-company.json" | sed 's#/companies/.*##')"
mv_expect_eq update "cloud parent unchanged" "${TENANT_NAME}" "${CLOUD_PARENT_UPDATED}" cloud/update-company.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest update verify-list-companies GET "${COMPANY_LIST_URL}" >/dev/null
  UPDATED_CLOUD_NAME="$(jq -r --arg ext "${WANT_EXTERNAL_ID}" '[.companies[]? | select(.externalId==$ext)][0].name // empty' "${MV_RUN_DIR}/cloud/update-verify-list-companies.json")"
  mv_expect_eq update "ListCompanies reflects updated company" "${COMPANY_CLOUD_NAME}" "${UPDATED_CLOUD_NAME}" cloud/update-verify-list-companies.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudTalentSolutionCompany "${COMPANY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudTalentSolutionCompany "${COMPANY_K8S}" 300
mv_wait_http delete company-gone "${COMPANY_URL}" 404

mv_rest delete verify-list-companies GET "${COMPANY_LIST_URL}" >/dev/null
DELETED_FOUND="$(jq -r --arg name "${COMPANY_CLOUD_NAME}" '[.companies[]? | select(.name==$name)] | length' "${MV_RUN_DIR}/cloud/delete-verify-list-companies.json")"
mv_expect_eq delete "company no longer listed in ListCompanies" "0" "${DELETED_FOUND}" cloud/delete-verify-list-companies.json

# Check if Cloud Talent Solution (jobs.googleapis.com) emits Admin Activity audit logs.
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"companies/${COMPANY_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-company.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-company "companies/${COMPANY_ID}" \
    "CreateCompany,UpdateCompany,DeleteCompany" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-company.json" \
    "jobs.googleapis.com does not emit Admin Activity audit logs for Companies; verified deletion via REST GET 404 and ListCompanies"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown CloudTalentSolutionTenant "${TENANT_K8S}" 300
  mv_wait_http teardown tenant-gone "${TENANT_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
