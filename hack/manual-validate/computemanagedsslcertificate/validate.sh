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

# Human-style validation of the ComputeManagedSSLCertificate controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computemanagedsslcertificate/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computemanagedsslcertificate)
#   FUNCTIONAL=1     run functional checks (gcloud describe/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computemanagedsslcertificate"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeManagedSSLCertificate
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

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

# Ensure direct reconciler annotation is set on rendered manifests
ensure_direct_reconciler() {
  local file="$1"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or doc.get('kind') != 'ComputeManagedSSLCertificate':
        continue
    if 'metadata' not in doc or not doc['metadata']:
        doc['metadata'] = {}
    if 'annotations' not in doc['metadata'] or not doc['metadata']['annotations']:
        doc['metadata']['annotations'] = {}
    doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'
with open(sys.argv[1], 'w') as f:
    yaml.safe_dump_all(docs, f)
" "${file}"
}

ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi
if [[ -n "${DEPS}" ]]; then
  ensure_direct_reconciler "${DEPS}"
fi

# Resource identifiers derived from fixture
CERT_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeManagedSSLCertificate'))")"
CERT_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComputeManagedSSLCertificate'))")"

CERT_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/sslCertificates/${CERT_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get computemanagedsslcertificate "${CERT_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeManagedSSLCertificate "${CERT_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-cert GET "${CERT_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (certificate gone)" PASS cloud/cleanup-leakcheck-cert.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (certificate gone)" FAIL cloud/cleanup-leakcheck-cert.json \
      "could not verify (HTTP ${code}); check manually: gcloud compute ssl-certificates describe ${CERT_ID} --global --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (certificate gone)" FAIL cloud/cleanup-leakcheck-cert.json \
      "HTTP ${code}; clean up manually: gcloud compute ssl-certificates delete ${CERT_ID} --global --project=${GCP_PROJECT_ID} --quiet"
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
  DEP_CERTS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeManagedSSLCertificate'))")"
  for dep in ${DEP_CERTS}; do
    mv_wait_ready deps ComputeManagedSSLCertificate "${dep}" 300
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeManagedSSLCertificate "${CERT_K8S}" 300

SNAP="$(mv_snapshot create ComputeManagedSSLCertificate "${CERT_K8S}")"
mv_wait_http create cert "${CERT_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches cert id" \
  "${MV_RUN_DIR}/cloud/create-cert.json" '.name // empty' "${CERT_ID}"

mv_expect_jq create "cloud type is MANAGED" \
  "${MV_RUN_DIR}/cloud/create-cert.json" '.type // empty' "MANAGED"

WANT_DOMAINS="$(jq -c '[.spec.managed.domains[]? | rtrimstr(".")] | sort' "${SNAP}")"
GOT_DOMAINS="$(jq -c '[.managed.domains[]? | rtrimstr(".")] | sort' "${MV_RUN_DIR}/cloud/create-cert.json")"
mv_expect_eq create "cloud managed domains match spec" "${WANT_DOMAINS}" "${GOT_DOMAINS}" cloud/create-cert.json

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-cert.json" '.description // empty' "${WANT_DESC}"
fi

# Verify status.externalRef is populated with canonical resource path (change from PR #19128)
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
WANT_REF="projects/${GCP_PROJECT_ID}/global/sslCertificates/${CERT_ID}"
mv_expect_eq create "status.externalRef matches expected resource path" "${WANT_REF}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud compute ssl-certificates describe "${CERT_ID}" --global --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches cert id" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name // empty' "${CERT_ID}"
mv_expect_jq create "gcloud describe type is MANAGED" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.type // empty' "MANAGED"

# Functional check: gcloud compute ssl-certificates list includes the certificate
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud compute ssl-certificates list --global --filter="name=(${CERT_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_CERT="$(jq -r --arg n "${CERT_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: certificate listed in project ssl-certificates" "${CERT_ID}" "${FOUND_CERT}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update ComputeManagedSSLCertificate "${CERT_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update ComputeManagedSSLCertificate "${CERT_K8S}")"
  mv_wait_http update cert "${CERT_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "ComputeManagedSSLCertificate is immutable in GCP API (Compute Engine SslCertificates cannot be updated in place); update phase skipped"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeManagedSSLCertificate "${CERT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeManagedSSLCertificate "${CERT_K8S}" 300
mv_wait_http delete cert-gone "${CERT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud compute ssl-certificates list --global --filter="name=(${CERT_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${CERT_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: certificate no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: insert, delete
# In Compute Engine API, creation logs insert; deletion logs delete.
EXPECTED_AUDIT="insert,delete"
mv_expect_audit delete audit-cert "sslCertificates/${CERT_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
