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

# Human-style validation of the SQLSSLCert controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/sqlsslcert/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: sqlsslcert basic test fixture)
#   FUNCTIONAL=1     run functional check (describe cert via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/sql/v1beta1/sqlsslcert"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SQLSSLCert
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

INST_K8S="$(grep -m1 'name:' "${DEPS}" | awk '{print $2}' || true)"
INST_K8S="${INST_K8S:-sqlinstance-${MV_UNIQUE_ID}}"

CERT_K8S="$(grep -m1 'name:' "${CREATE}" | awk '{print $2}' || true)"
CERT_K8S="${CERT_K8S:-sqlsslcert-${MV_UNIQUE_ID}}"

INST_REST_URL="https://sqladmin.googleapis.com/sql/v1beta4/projects/${GCP_PROJECT_ID}/instances/${INST_K8S}"
CERTS_LIST_URL="https://sqladmin.googleapis.com/sql/v1beta4/projects/${GCP_PROJECT_ID}/instances/${INST_K8S}/sslCerts"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get sqlsslcert "${CERT_K8S}" >/dev/null 2>&1 && mv_delete cleanup SQLSSLCert "${CERT_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_delete cleanup -f "${DEPS}" 600 || true
    fi
  fi

  if [[ -n "${INST_REST_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-instance GET "${INST_REST_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code}); check manually: gcloud sql instances describe ${INST_K8S} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code}; clean up manually: gcloud sql instances delete ${INST_K8S} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (instance never created)" PASS "" "INST_REST_URL unset"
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
mv_enable_apis setup sqladmin.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps SQLInstance "${INST_K8S}" 900
  mv_wait_http deps instance-rest "${INST_REST_URL}" 200 900
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create SQLSSLCert "${CERT_K8S}" 300
SNAP="$(mv_snapshot create SQLSSLCert "${CERT_K8S}")"

FINGERPRINT="$(jq -r '.status.sha1Fingerprint // empty' "${SNAP}")"
if [[ -z "${FINGERPRINT}" ]]; then
  mv_record create "status.sha1Fingerprint set on K8s object" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty sha1Fingerprint"
else
  mv_record create "status.sha1Fingerprint set on K8s object" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${FINGERPRINT}"

  CERT_REST_URL="${CERTS_LIST_URL}/${FINGERPRINT}"
  mv_wait_http create cert-rest "${CERT_REST_URL}" 200 300
  CREATE_RESP="${MV_RUN_DIR}/cloud/create-cert-rest.json"

  WANT_COMMON_NAME="$(jq -r '.spec.commonName' "${SNAP}")"
  mv_expect_jq create "cloud commonName matches spec" "${CREATE_RESP}" '.commonName' "${WANT_COMMON_NAME}"
  mv_expect_jq create "cloud instance matches spec" "${CREATE_RESP}" '.instance' "${INST_K8S}"
  mv_expect_jq create "cloud sha1Fingerprint matches status" "${CREATE_RESP}" '.sha1Fingerprint' "${FINGERPRINT}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli create gcloud-ssl-describe -- gcloud sql ssl-certs describe "${FINGERPRINT}" --instance="${INST_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true
    if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-ssl-describe.json" ]]; then
      mv_expect_jq create "gcloud described commonName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-ssl-describe.json" '.commonName' "${WANT_COMMON_NAME}"
    fi
  fi
fi

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SQLSSLCert "${CERT_K8S}" 300
  SNAP="$(mv_snapshot update SQLSSLCert "${CERT_K8S}")"
  mv_expect_jq update "k8s generation advanced" "${SNAP}" '.metadata.generation' "2"
  if [[ -n "${FINGERPRINT}" ]]; then
    mv_wait_http update cert-rest "${CERT_REST_URL}" 200 300
    UPDATE_RESP="${MV_RUN_DIR}/cloud/update-cert-rest.json"
    WANT_COMMON_NAME="$(jq -r '.spec.commonName' "${SNAP}")"
    mv_expect_jq update "cloud commonName matches updated spec" "${UPDATE_RESP}" '.commonName' "${WANT_COMMON_NAME}"
  fi
else
  # Annotate object to trigger KCC re-reconciliation update cycle on immutable resource
  mv_kubectl annotate sqlsslcert "${CERT_K8S}" manual-validate-test=true --overwrite
  sleep 2
  mv_wait_ready update SQLSSLCert "${CERT_K8S}" 300
  SNAP="$(mv_snapshot update SQLSSLCert "${CERT_K8S}")"
  mv_expect_jq update "k8s generation advanced" "${SNAP}" '.metadata.generation' "2"
  if [[ -n "${FINGERPRINT}" ]]; then
    mv_wait_http update cert-rest "${CERT_REST_URL}" 200 300
    UPDATE_RESP="${MV_RUN_DIR}/cloud/update-cert-rest.json"
    WANT_COMMON_NAME="$(jq -r '.spec.commonName' "${SNAP}")"
    mv_expect_jq update "cloud commonName remains intact" "${UPDATE_RESP}" '.commonName' "${WANT_COMMON_NAME}"
  fi
fi

# --- Phase: steady state ---
sleep 20
SNAP="$(mv_snapshot steady SQLSSLCert "${CERT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete ---
mv_delete delete SQLSSLCert "${CERT_K8S}" 300
if [[ -n "${FINGERPRINT}" ]]; then
  mv_wait_http delete cert-gone "${CERT_REST_URL}" 404
fi
mv_expect_audit delete audit-cert "instances/${INST_K8S}" "create,delete" 240 || true

# --- Phase: dependency teardown ---
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown SQLInstance "${INST_K8S}" 600
  mv_wait_http teardown instance-gone "${INST_REST_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
