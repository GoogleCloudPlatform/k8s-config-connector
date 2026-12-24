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

# Human-style validation of the ComputeVPNGateway controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computevpngateway/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computevpngateway)
#   FUNCTIONAL=1     run functional check (gcloud describe/list and get-status)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computevpngateway"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeVPNGateway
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
    if not doc or doc.get('kind') != 'ComputeVPNGateway':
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

# Resource identifiers derived from fixture
VPN_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeVPNGateway'))")"
VPN_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComputeVPNGateway'))")"
VPN_REGION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('region') for d in docs if d and d.get('kind')=='ComputeVPNGateway'))")"

VPN_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${VPN_REGION}/vpnGateways/${VPN_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get computevpngateway "${VPN_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeVPNGateway "${VPN_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-vpngateway GET "${VPN_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (VPN gateway gone)" PASS cloud/cleanup-leakcheck-vpngateway.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (VPN gateway gone)" FAIL cloud/cleanup-leakcheck-vpngateway.json \
      "could not verify (HTTP ${code}); check manually: gcloud compute vpn-gateways describe ${VPN_ID} --region=${VPN_REGION}"
  else
    mv_record cleanup "no leaked GCP resources (VPN gateway gone)" FAIL cloud/cleanup-leakcheck-vpngateway.json \
      "HTTP ${code}; clean up manually: gcloud compute vpn-gateways delete ${VPN_ID} --region=${VPN_REGION} --quiet"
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
  DEP_NETWORKS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'))")"
  for dep in ${DEP_NETWORKS}; do
    mv_wait_ready deps ComputeNetwork "${dep}" 300
  done
else
  mv_record deps "dependencies" INFO "" "none required by this fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeVPNGateway "${VPN_K8S}" 300

SNAP="$(mv_snapshot create ComputeVPNGateway "${VPN_K8S}")"
mv_wait_http create vpngateway "${VPN_URL}" 200

# Compare every spec field against cloud response
WANT_REGION="$(jq -r '.spec.region // empty' "${SNAP}")"
if [[ -n "${WANT_REGION}" ]]; then
  mv_expect_jq create "cloud region matches spec" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
    '.region | split("/") | last' "${WANT_REGION}"
fi

WANT_NETWORK="$(jq -r '.spec.networkRef.name // .spec.networkRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_NETWORK}" ]]; then
  mv_expect_jq create "cloud network matches spec" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
    '.network | split("/") | last' "${WANT_NETWORK}"
fi

mv_expect_jq create "cloud name matches spec/resourceID" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
  '.name' "${VPN_ID}"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
    '.description // empty' "${WANT_DESC}"
fi

WANT_STACK="$(jq -r '.spec.stackType // empty' "${SNAP}")"
if [[ -n "${WANT_STACK}" ]]; then
  mv_expect_jq create "cloud stackType matches spec" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
    '.stackType // empty' "${WANT_STACK}"
else
  mv_expect_jq create "cloud default stackType is IPV4_ONLY" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
    '.stackType // empty' "IPV4_ONLY"
fi

# Verify HA VPN gateway automatically allocated 2 interfaces
mv_expect_jq create "cloud vpnInterfaces has 2 interfaces" "${MV_RUN_DIR}/cloud/create-vpngateway.json" \
  '.vpnInterfaces | length' "2"

# Functional checks: gcloud describe, get-status, and list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-describe -- gcloud compute vpn-gateways describe "${VPN_ID}" --region="${VPN_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
  mv_expect_jq create "functional check: gcloud describe returns correct name" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
    '.name' "${VPN_ID}"

  mv_cli create gcloud-get-status -- gcloud compute vpn-gateways get-status "${VPN_ID}" --region="${VPN_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-get-status.txt" "${MV_RUN_DIR}/cloud/create-gcloud-get-status.json"
  mv_expect_jq create "functional check: gcloud get-status returns status object" "${MV_RUN_DIR}/cloud/create-gcloud-get-status.json" \
    '.result != null' "true"

  mv_cli create gcloud-list -- gcloud compute vpn-gateways list --regions="${VPN_REGION}" --project="${GCP_PROJECT_ID}" --filter="name=(${VPN_ID})" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_VPN="$(jq -r --arg n "${VPN_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: VPN gateway listed in project vpn-gateways" "${VPN_ID}" "${FOUND_VPN}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update ComputeVPNGateway "${VPN_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update ComputeVPNGateway "${VPN_K8S}")"
  mv_wait_http update vpngateway "${VPN_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "ComputeVPNGateway is immutable in GCP API (VPN Gateways cannot be updated in place); update phase skipped"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeVPNGateway "${VPN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeVPNGateway "${VPN_K8S}" 300
mv_wait_http delete vpngateway-gone "${VPN_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud compute vpn-gateways list --regions="${VPN_REGION}" --project="${GCP_PROJECT_ID}" --filter="name=(${VPN_ID})" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${VPN_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: VPN gateway no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: insert, delete
EXPECTED_AUDIT="insert,delete"
mv_expect_audit delete audit-vpngateway "vpnGateways/${VPN_ID}" "${EXPECTED_AUDIT}" 240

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
