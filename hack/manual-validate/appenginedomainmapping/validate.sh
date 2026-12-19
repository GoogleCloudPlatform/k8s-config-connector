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

# Human-style validation of the AppEngineDomainMapping controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/appenginedomainmapping/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/appengine/v1alpha1/appenginedomainmapping/appenginedomainmappingautogen)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/appengine/v1alpha1/appenginedomainmapping/appenginedomainmappingautogen}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi

mv_init AppEngineDomainMapping
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from manifests so out-of-band checks never ask KCC.
DOMAIN_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
DOMAIN_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
DOMAIN_ID="${DOMAIN_ID:-${DOMAIN_K8S}}"

DOMAIN_URL="https://appengine.googleapis.com/v1/apps/${GCP_PROJECT_ID}/domainMappings/${DOMAIN_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${DOMAIN_K8S:-}" ]]; then
      mv_kubectl get appenginedomainmapping "${DOMAIN_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup AppEngineDomainMapping "${DOMAIN_K8S}" 60
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_delete cleanup dependencies "${FIXTURE_DIR}/dependencies.yaml" 60 2>/dev/null || true
    fi
  fi

  if [[ -n "${DOMAIN_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-domainmapping GET "${DOMAIN_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (domain mapping gone)" PASS cloud/cleanup-leakcheck-domainmapping.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (domain mapping gone)" FAIL cloud/cleanup-leakcheck-domainmapping.json \
        "could not verify (HTTP ${code}); check manually: gcloud app domain-mappings describe ${DOMAIN_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (domain mapping gone)" FAIL cloud/cleanup-leakcheck-domainmapping.json \
        "HTTP ${code}; clean up manually: gcloud app domain-mappings delete ${DOMAIN_ID} --project=${GCP_PROJECT_ID}"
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

# Enable required APIs
mv_enable_apis setup appengine.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AppEngineDomainMapping "${DOMAIN_K8S}" 60 || true

SNAP="$(mv_snapshot create AppEngineDomainMapping "${DOMAIN_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_SSL_TYPE="$(jq -r '.spec.sslSettings.sslManagementType // "<none>"' "${SNAP}")"

CODE="$(mv_rest create get-domainmapping GET "${DOMAIN_URL}")"
if [[ "${CODE}" == "200" ]]; then
  mv_record create "REST GET domainMapping" PASS cloud/create-get-domainmapping.json "HTTP 200"
  if [[ "${WANT_SSL_TYPE}" != "<none>" ]]; then
    mv_expect_jq create "cloud sslManagementType matches spec" "${MV_RUN_DIR}/cloud/create-get-domainmapping.json" '.sslSettings.sslManagementType' "${WANT_SSL_TYPE}"
  fi
else
  mv_record create "REST GET domainMapping" FAIL cloud/create-get-domainmapping.json "HTTP ${CODE}"
fi

mv_cli create gcloud-describe -- gcloud app domain-mappings describe "${DOMAIN_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AppEngineDomainMapping "${DOMAIN_K8S}" 60 || true
  SNAP_UPD="$(mv_snapshot update AppEngineDomainMapping "${DOMAIN_K8S}")"
  WANT_SSL_TYPE_UPD="$(jq -r '.spec.sslSettings.sslManagementType // "<none>"' "${SNAP_UPD}")"

  CODE_UPD="$(mv_rest update get-domainmapping GET "${DOMAIN_URL}")"
  if [[ "${CODE_UPD}" == "200" ]]; then
    mv_record update "REST GET domainMapping" PASS cloud/update-get-domainmapping.json "HTTP 200"
    if [[ "${WANT_SSL_TYPE_UPD}" != "<none>" ]]; then
      mv_expect_jq update "cloud sslManagementType matches updated spec" "${MV_RUN_DIR}/cloud/update-get-domainmapping.json" '.sslSettings.sslManagementType' "${WANT_SSL_TYPE_UPD}"
    fi
  else
    mv_record update "REST GET domainMapping" FAIL cloud/update-get-domainmapping.json "HTTP ${CODE_UPD}"
  fi
  mv_cli update gcloud-describe -- gcloud app domain-mappings describe "${DOMAIN_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: steady -----------------------------------------------------------
mv_log "steady: sleeping 20s to verify controller stability"
sleep 20
mv_snapshot steady AppEngineDomainMapping "${DOMAIN_K8S}" >/dev/null

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AppEngineDomainMapping "${DOMAIN_K8S}" 60
mv_wait_http delete leakcheck-domainmapping "${DOMAIN_URL}" 404

# Audit log check
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-domainmapping "domainMappings/${DOMAIN_ID}" "CreateDomainMapping,UpdateDomainMapping,DeleteDomainMapping" || true
else
  mv_expect_audit delete audit-domainmapping "domainMappings/${DOMAIN_ID}" "CreateDomainMapping,DeleteDomainMapping" || true
fi
