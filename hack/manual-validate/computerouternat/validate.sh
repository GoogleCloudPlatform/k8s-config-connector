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

# Human-style validation of the ComputeRouterNAT controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computerouternat/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computerouternat/computerouternatbasic-direct)
#   FUNCTIONAL=1     run functional check (gcloud describe/list and get-status)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computerouternat/computerouternatbasic-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeRouterNAT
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
    if not doc or doc.get('kind') != 'ComputeRouterNAT':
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

# Derive resource identifiers from manifests
read -r NAT_K8S NAT_ID ROUTER_REGION ROUTER_ID < <(python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
nat_doc = next(d for d in docs if d and d.get('kind') == 'ComputeRouterNAT')
meta = nat_doc.get('metadata', {})
spec = nat_doc.get('spec', {})
nat_name = meta.get('name', '')
nat_id = spec.get('resourceID', nat_name)
region = spec.get('region', '')
router_ref = spec.get('routerRef', {})
router_val = router_ref.get('name') or router_ref.get('external', '')
if '/' in router_val:
    router_val = router_val.split('/')[-1]
print(f'{nat_name} {nat_id} {region} {router_val}')
" "${CREATE}")

NETWORK_ID=""
if [[ -n "${DEPS}" ]]; then
  NETWORK_ID="$(python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for d in docs:
    if d and d.get('kind') == 'ComputeNetwork':
        print(d.get('spec', {}).get('resourceID', d.get('metadata', {}).get('name', '')))
        break
" "${DEPS}" 2>/dev/null || true)"
fi

ROUTER_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${ROUTER_REGION}/routers/${ROUTER_ID}"
NETWORK_URL=""
if [[ -n "${NETWORK_ID}" ]]; then
  NETWORK_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NETWORK_ID}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${NAT_K8S:-}" ]]; then
      mv_kubectl get computerouternat "${NAT_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeRouterNAT "${NAT_K8S}" 300
    fi
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-router GET "${ROUTER_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (parent router gone)" PASS cloud/cleanup-leakcheck-router.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    local remaining_nats
    remaining_nats="$(jq -r --arg n "${NAT_ID}" '[.nats[]? | select(.name==$n)] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-router.json" 2>/dev/null || echo "0")"
    if [[ "${remaining_nats}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (NAT removed from router)" PASS cloud/cleanup-leakcheck-router.json "NAT ${NAT_ID} absent from router"
    else
      mv_record cleanup "no leaked GCP resources (NAT removed from router)" FAIL cloud/cleanup-leakcheck-router.json \
        "NAT ${NAT_ID} still present on router; clean up manually: gcloud compute routers nats delete ${NAT_ID} --router=${ROUTER_ID} --region=${ROUTER_REGION} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (router check)" FAIL cloud/cleanup-leakcheck-router.json "HTTP ${code}"
  fi

  if [[ -n "${NETWORK_URL}" ]]; then
    local net_code
    net_code="$(mv_rest cleanup leakcheck-network GET "${NETWORK_URL}")"
    if [[ "${net_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (network check)" INFO cloud/cleanup-leakcheck-network.json "HTTP ${net_code}"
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
mv_enable_apis setup compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mapfile -t DEP_ITEMS < <(python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if doc and 'kind' in doc and 'metadata' in doc:
        print(f\"{doc['kind']} {doc['metadata'].get('name', '')}\")
" "${DEPS}")
  for item in "${DEP_ITEMS[@]}"; do
    read -r dep_kind dep_name <<< "${item}"
    if [[ -n "${dep_kind}" && -n "${dep_name}" ]]; then
      mv_wait_ready deps "${dep_kind}" "${dep_name}" 300
    fi
  done

  # Out of band verification for parent router and network
  mv_wait_http deps router "${ROUTER_URL}" 200
  if [[ -n "${NETWORK_URL}" ]]; then
    mv_wait_http deps network "${NETWORK_URL}" 200
  fi
else
  mv_record deps "dependencies" INFO "" "none required by this fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeRouterNAT "${NAT_K8S}" 300

SNAP="$(mv_snapshot create ComputeRouterNAT "${NAT_K8S}")"
mv_wait_http create router "${ROUTER_URL}" 200

# Extract cloud NAT from parent router JSON
jq --arg n "${NAT_ID}" '.nats[]? | select(.name == $n)' "${MV_RUN_DIR}/cloud/create-router.json" >"${MV_RUN_DIR}/cloud/create-nat.json"

mv_expect_jq create "cloud NAT exists on router with correct name" "${MV_RUN_DIR}/cloud/create-nat.json" \
  '.name // empty' "${NAT_ID}"

WANT_ALLOC="$(jq -r '.spec.natIpAllocateOption // empty' "${SNAP}")"
if [[ -n "${WANT_ALLOC}" ]]; then
  mv_expect_jq create "cloud natIpAllocateOption matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '.natIpAllocateOption // empty' "${WANT_ALLOC}"
fi

WANT_RANGES="$(jq -r '.spec.sourceSubnetworkIpRangesToNat // empty' "${SNAP}")"
if [[ -n "${WANT_RANGES}" ]]; then
  mv_expect_jq create "cloud sourceSubnetworkIpRangesToNat matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '.sourceSubnetworkIpRangesToNat // empty' "${WANT_RANGES}"
fi

WANT_ICMP="$(jq -r '.spec.icmpIdleTimeoutSec // empty' "${SNAP}")"
if [[ -n "${WANT_ICMP}" ]]; then
  mv_expect_jq create "cloud icmpIdleTimeoutSec matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.icmpIdleTimeoutSec // empty) | tostring' "${WANT_ICMP}"
else
  mv_expect_jq create "cloud default icmpIdleTimeoutSec is 30" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.icmpIdleTimeoutSec // empty) | tostring' "30"
fi

WANT_TCP="$(jq -r '.spec.tcpEstablishedIdleTimeoutSec // empty' "${SNAP}")"
if [[ -n "${WANT_TCP}" ]]; then
  mv_expect_jq create "cloud tcpEstablishedIdleTimeoutSec matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.tcpEstablishedIdleTimeoutSec // empty) | tostring' "${WANT_TCP}"
else
  mv_expect_jq create "cloud default tcpEstablishedIdleTimeoutSec is 1200" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.tcpEstablishedIdleTimeoutSec // empty) | tostring' "1200"
fi

WANT_TCP_TRANS="$(jq -r '.spec.tcpTransitoryIdleTimeoutSec // empty' "${SNAP}")"
if [[ -n "${WANT_TCP_TRANS}" ]]; then
  mv_expect_jq create "cloud tcpTransitoryIdleTimeoutSec matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.tcpTransitoryIdleTimeoutSec // empty) | tostring' "${WANT_TCP_TRANS}"
else
  mv_expect_jq create "cloud default tcpTransitoryIdleTimeoutSec is 30" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.tcpTransitoryIdleTimeoutSec // empty) | tostring' "30"
fi

WANT_TCP_WAIT="$(jq -r '.spec.tcpTimeWaitTimeoutSec // empty' "${SNAP}")"
if [[ -n "${WANT_TCP_WAIT}" ]]; then
  mv_expect_jq create "cloud tcpTimeWaitTimeoutSec matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.tcpTimeWaitTimeoutSec // empty) | tostring' "${WANT_TCP_WAIT}"
else
  mv_expect_jq create "cloud default tcpTimeWaitTimeoutSec is 120" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.tcpTimeWaitTimeoutSec // empty) | tostring' "120"
fi

WANT_UDP="$(jq -r '.spec.udpIdleTimeoutSec // empty' "${SNAP}")"
if [[ -n "${WANT_UDP}" ]]; then
  mv_expect_jq create "cloud udpIdleTimeoutSec matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.udpIdleTimeoutSec // empty) | tostring' "${WANT_UDP}"
else
  mv_expect_jq create "cloud default udpIdleTimeoutSec is 30" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.udpIdleTimeoutSec // empty) | tostring' "30"
fi

WANT_EIM="$(jq -r 'if .spec.enableEndpointIndependentMapping != null then (.spec.enableEndpointIndependentMapping | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_EIM}" ]]; then
  mv_expect_jq create "cloud enableEndpointIndependentMapping matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.enableEndpointIndependentMapping // empty) | tostring' "${WANT_EIM}"
else
  mv_expect_jq create "cloud default enableEndpointIndependentMapping is true" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.enableEndpointIndependentMapping // empty) | tostring' "true"
fi

WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '.type // empty' "${WANT_TYPE}"
else
  mv_expect_jq create "cloud default type is PUBLIC" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '.type // empty' "PUBLIC"
fi

WANT_MIN_PORTS="$(jq -r '.spec.minPortsPerVm // empty' "${SNAP}")"
if [[ -n "${WANT_MIN_PORTS}" ]]; then
  mv_expect_jq create "cloud minPortsPerVm matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.minPortsPerVm // empty) | tostring' "${WANT_MIN_PORTS}"
fi

WANT_MAX_PORTS="$(jq -r '.spec.maxPortsPerVm // empty' "${SNAP}")"
if [[ -n "${WANT_MAX_PORTS}" ]]; then
  mv_expect_jq create "cloud maxPortsPerVm matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.maxPortsPerVm // empty) | tostring' "${WANT_MAX_PORTS}"
fi

WANT_DPA="$(jq -r 'if .spec.enableDynamicPortAllocation != null then (.spec.enableDynamicPortAllocation | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_DPA}" ]]; then
  mv_expect_jq create "cloud enableDynamicPortAllocation matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.enableDynamicPortAllocation // empty) | tostring' "${WANT_DPA}"
fi

WANT_LOG_ENABLE="$(jq -r 'if .spec.logConfig.enable != null then (.spec.logConfig.enable | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_LOG_ENABLE}" ]]; then
  mv_expect_jq create "cloud logConfig.enable matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.logConfig.enable // empty) | tostring' "${WANT_LOG_ENABLE}"
fi
WANT_LOG_FILTER="$(jq -r '.spec.logConfig.filter // empty' "${SNAP}")"
if [[ -n "${WANT_LOG_FILTER}" ]]; then
  mv_expect_jq create "cloud logConfig.filter matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '.logConfig.filter // empty' "${WANT_LOG_FILTER}"
fi

WANT_IPS_LEN="$(jq -r '(.spec.natIps // []) | length' "${SNAP}")"
if [[ "${WANT_IPS_LEN}" -gt 0 ]]; then
  mv_expect_jq create "cloud natIps count matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.natIps // []) | length' "${WANT_IPS_LEN}"
fi

WANT_RULES_LEN="$(jq -r '(.spec.rules // []) | length' "${SNAP}")"
if [[ "${WANT_RULES_LEN}" -gt 0 ]]; then
  mv_expect_jq create "cloud rules count matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.rules // []) | length' "${WANT_RULES_LEN}"
fi

WANT_SUBNET_LEN="$(jq -r '(.spec.subnetwork // []) | length' "${SNAP}")"
if [[ "${WANT_SUBNET_LEN}" -gt 0 ]]; then
  mv_expect_jq create "cloud subnetwork count matches spec" "${MV_RUN_DIR}/cloud/create-nat.json" \
    '(.subnetworks // []) | length' "${WANT_SUBNET_LEN}"
fi

# Functional checks: gcloud describe, list, and get-status
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-describe -- gcloud compute routers nats describe "${NAT_ID}" --router="${ROUTER_ID}" --region="${ROUTER_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
  mv_expect_jq create "functional check: gcloud describe returns correct name" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
    '.name' "${NAT_ID}"

  mv_cli create gcloud-list -- gcloud compute routers nats list --router="${ROUTER_ID}" --region="${ROUTER_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  mv_expect_jq create "functional check: gcloud list contains NAT" "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
    '[.[]? | select(.name=="'${NAT_ID}'")] | length' "1"

  mv_cli create gcloud-get-status -- gcloud compute routers get-status "${ROUTER_ID}" --region="${ROUTER_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-get-status.txt" "${MV_RUN_DIR}/cloud/create-gcloud-get-status.json"
  mv_expect_jq create "functional check: gcloud get-status returns router status" "${MV_RUN_DIR}/cloud/create-gcloud-get-status.json" \
    '.result.network != null' "true"

  mv_cli create gcloud-nat-mapping -- gcloud compute routers get-nat-mapping-info "${ROUTER_ID}" --nat-name="${NAT_ID}" --region="${ROUTER_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-nat-mapping.txt" "${MV_RUN_DIR}/cloud/create-gcloud-nat-mapping.json"
  mv_expect_jq create "functional check: gcloud get-nat-mapping-info succeeds" "${MV_RUN_DIR}/cloud/create-gcloud-nat-mapping.json" \
    'type == "array"' "true"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update ComputeRouterNAT "${NAT_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update ComputeRouterNAT "${NAT_K8S}")"
  mv_wait_http update router "${ROUTER_URL}" 200

  jq --arg n "${NAT_ID}" '.nats[]? | select(.name == $n)' "${MV_RUN_DIR}/cloud/update-router.json" >"${MV_RUN_DIR}/cloud/update-nat.json"

  WANT_ICMP_UPDATED="$(jq -r '.spec.icmpIdleTimeoutSec // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_ICMP_UPDATED}" ]]; then
    mv_expect_jq update "cloud icmpIdleTimeoutSec matches updated spec" "${MV_RUN_DIR}/cloud/update-nat.json" \
      '(.icmpIdleTimeoutSec // empty) | tostring' "${WANT_ICMP_UPDATED}"
  fi

  # Check unchanged field still matches
  WANT_ALLOC_UPDATED="$(jq -r '.spec.natIpAllocateOption // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_ALLOC_UPDATED}" ]]; then
    mv_expect_jq update "cloud natIpAllocateOption unchanged after update" "${MV_RUN_DIR}/cloud/update-nat.json" \
      '.natIpAllocateOption // empty' "${WANT_ALLOC_UPDATED}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud compute routers nats describe "${NAT_ID}" --router="${ROUTER_ID}" --region="${ROUTER_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    if [[ -n "${WANT_ICMP_UPDATED}" ]]; then
      mv_expect_jq update "functional check: gcloud describe returns updated icmpIdleTimeoutSec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
        '(.icmpIdleTimeoutSec // empty) | tostring' "${WANT_ICMP_UPDATED}"
    fi
  fi
else
  mv_record update "update manifest not provided" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "No update.yaml found in fixture; update phase skipped"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeRouterNAT "${NAT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeRouterNAT "${NAT_K8S}" 300

# Out-of-band: verify NAT is absent from router
mv_wait_http delete router "${ROUTER_URL}" 200
NAT_REMAINING="$(jq -r --arg n "${NAT_ID}" '[.nats[]? | select(.name == $n)] | length' "${MV_RUN_DIR}/cloud/delete-router.json")"
mv_expect_eq delete "NAT removed from parent router in GCP" "0" "${NAT_REMAINING}" cloud/delete-router.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe -- gcloud compute routers nats describe "${NAT_ID}" --router="${ROUTER_ID}" --region="${ROUTER_REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  EXIT_CODE="$(sed -n 's/^exit_code: //p' "${MV_RUN_DIR}/cloud/delete-gcloud-describe.txt")"
  if [[ "${EXIT_CODE}" != "0" ]]; then
    mv_record delete "functional check: gcloud describe fails for deleted NAT" PASS cloud/delete-gcloud-describe.txt "exit_code ${EXIT_CODE}"
  else
    mv_record delete "functional check: gcloud describe fails for deleted NAT" FAIL cloud/delete-gcloud-describe.txt "exit_code ${EXIT_CODE} (expected failure)"
  fi
fi

# Audit log check: write calls on the router
# Creating router is 'insert', creating NAT is 'patch', updating NAT is 'patch', deleting NAT is 'update' (when last NAT)
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="insert,patch,patch,update"
else
  EXPECTED_AUDIT="insert,patch,update"
fi
mv_expect_audit delete audit-router "routers/${ROUTER_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""

  mv_wait_http teardown router-gone "${ROUTER_URL}" 404 180
  if [[ -n "${NETWORK_URL}" ]]; then
    mv_wait_http teardown network-gone "${NETWORK_URL}" 404 180
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
