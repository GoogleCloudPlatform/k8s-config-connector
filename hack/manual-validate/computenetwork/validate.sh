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

# Human-style validation of the ComputeNetwork controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computenetwork/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computenetwork/computenetworkbasic)
#   FUNCTIONAL=1     run functional check (gcloud describe/list and routes check)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computenetwork/computenetworkbasic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeNetwork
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
    if not doc or doc.get('kind') != 'ComputeNetwork':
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
NETWORK_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'))")"
NETWORK_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComputeNetwork'))")"

NETWORK_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NETWORK_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get computenetwork "${NETWORK_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NETWORK_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-network GET "${NETWORK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
      "could not verify (HTTP ${code}); check manually: gcloud compute networks describe ${NETWORK_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
      "HTTP ${code}; clean up manually: gcloud compute networks delete ${NETWORK_ID} --project=${GCP_PROJECT_ID} --quiet"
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
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeNetwork "${NETWORK_K8S}" 300

SNAP="$(mv_snapshot create ComputeNetwork "${NETWORK_K8S}")"
mv_wait_http create network "${NETWORK_URL}" 200

# Compare spec fields against cloud response
WANT_BGP_MODE="$(jq -r '.spec.bgpBestPathSelectionMode // empty' "${SNAP}")"
WANT_ROUTING_MODE="$(jq -r '.spec.routingMode // empty' "${SNAP}")"
WANT_AUTO_SUBNETS="$(jq -r '.spec.autoCreateSubnetworks // empty' "${SNAP}")"
WANT_ENABLE_ULA_IPV6="$(jq -r '.spec.enableUlaInternalIpv6 // empty' "${SNAP}")"
WANT_NETWORK_PROFILE="$(jq -r '.spec.networkProfile // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_MTU="$(jq -r '.spec.mtu // empty' "${SNAP}")"
WANT_FIREWALL_ORDER="$(jq -r '.spec.networkFirewallPolicyEnforcementOrder // empty' "${SNAP}")"

if [[ -n "${WANT_BGP_MODE}" ]]; then
  mv_expect_jq create "cloud routingConfig.bgpBestPathSelectionMode matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '.routingConfig.bgpBestPathSelectionMode // empty' "${WANT_BGP_MODE}"
fi
if [[ -n "${WANT_ROUTING_MODE}" ]]; then
  mv_expect_jq create "cloud routingConfig.routingMode matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '.routingConfig.routingMode // empty' "${WANT_ROUTING_MODE}"
fi
if [[ -n "${WANT_AUTO_SUBNETS}" ]]; then
  mv_expect_jq create "cloud autoCreateSubnetworks matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '.autoCreateSubnetworks | tostring' "${WANT_AUTO_SUBNETS}"
fi
if [[ -n "${WANT_ENABLE_ULA_IPV6}" ]]; then
  mv_expect_jq create "cloud enableUlaInternalIpv6 matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '(.enableUlaInternalIpv6 // false) | tostring' "${WANT_ENABLE_ULA_IPV6}"
fi
if [[ -n "${WANT_NETWORK_PROFILE}" ]]; then
  GOT_NP="$(jq -r '.networkProfile // empty' "${MV_RUN_DIR}/cloud/create-network.json")"
  MATCH_NP="$(python3 -c "import sys; print(sys.argv[1].endswith(sys.argv[2]))" "${GOT_NP}" "${WANT_NETWORK_PROFILE}")"
  mv_expect_eq create "cloud networkProfile matches spec" "True" "${MATCH_NP}" cloud/create-network.json
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '.description // empty' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_MTU}" ]]; then
  mv_expect_jq create "cloud mtu matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '.mtu | tostring' "${WANT_MTU}"
fi
if [[ -n "${WANT_FIREWALL_ORDER}" ]]; then
  mv_expect_jq create "cloud networkFirewallPolicyEnforcementOrder matches spec" \
    "${MV_RUN_DIR}/cloud/create-network.json" '.networkFirewallPolicyEnforcementOrder // empty' "${WANT_FIREWALL_ORDER}"
fi

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud compute networks describe "${NETWORK_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches network id" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${NETWORK_ID}"

# Functional checks: network listed in gcloud compute networks list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud compute networks list --filter="name=(${NETWORK_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_NETWORK="$(jq -r --arg n "${NETWORK_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: network listed in project networks" "${NETWORK_ID}" "${FOUND_NETWORK}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update ComputeNetwork "${NETWORK_K8S}" 300

  SNAP_UPDATE="$(mv_snapshot update ComputeNetwork "${NETWORK_K8S}")"
  mv_wait_http update network "${NETWORK_URL}" 200

  # Check updated fields
  WANT_UPD_BGP_MODE="$(jq -r '.spec.bgpBestPathSelectionMode // empty' "${SNAP_UPDATE}")"
  WANT_UPD_ROUTING_MODE="$(jq -r '.spec.routingMode // empty' "${SNAP_UPDATE}")"
  WANT_UPD_AUTO_SUBNETS="$(jq -r '.spec.autoCreateSubnetworks // empty' "${SNAP_UPDATE}")"
  WANT_UPD_ENABLE_ULA_IPV6="$(jq -r '.spec.enableUlaInternalIpv6 // empty' "${SNAP_UPDATE}")"
  WANT_UPD_NETWORK_PROFILE="$(jq -r '.spec.networkProfile // empty' "${SNAP_UPDATE}")"
  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPDATE}")"
  WANT_UPD_MTU="$(jq -r '.spec.mtu // empty' "${SNAP_UPDATE}")"
  WANT_UPD_FIREWALL_ORDER="$(jq -r '.spec.networkFirewallPolicyEnforcementOrder // empty' "${SNAP_UPDATE}")"

  if [[ -n "${WANT_UPD_BGP_MODE}" ]]; then
    mv_expect_jq update "cloud routingConfig.bgpBestPathSelectionMode matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '.routingConfig.bgpBestPathSelectionMode // empty' "${WANT_UPD_BGP_MODE}"
  fi
  if [[ -n "${WANT_UPD_ROUTING_MODE}" ]]; then
    mv_expect_jq update "cloud routingConfig.routingMode matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '.routingConfig.routingMode // empty' "${WANT_UPD_ROUTING_MODE}"
  fi
  if [[ -n "${WANT_UPD_AUTO_SUBNETS}" ]]; then
    mv_expect_jq update "cloud autoCreateSubnetworks matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '.autoCreateSubnetworks | tostring' "${WANT_UPD_AUTO_SUBNETS}"
  fi
  if [[ -n "${WANT_UPD_ENABLE_ULA_IPV6}" ]]; then
    mv_expect_jq update "cloud enableUlaInternalIpv6 matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '(.enableUlaInternalIpv6 // false) | tostring' "${WANT_UPD_ENABLE_ULA_IPV6}"
  fi
  if [[ -n "${WANT_UPD_NETWORK_PROFILE}" ]]; then
    GOT_NP="$(jq -r '.networkProfile // empty' "${MV_RUN_DIR}/cloud/update-network.json")"
    MATCH_NP="$(python3 -c "import sys; print(sys.argv[1].endswith(sys.argv[2]))" "${GOT_NP}" "${WANT_UPD_NETWORK_PROFILE}")"
    mv_expect_eq update "cloud networkProfile matches spec" "True" "${MATCH_NP}" cloud/update-network.json
  fi
  if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '.description // empty' "${WANT_UPD_DESCRIPTION}"
  fi
  if [[ -n "${WANT_UPD_MTU}" ]]; then
    mv_expect_jq update "cloud mtu matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '.mtu | tostring' "${WANT_UPD_MTU}"
  fi
  if [[ -n "${WANT_UPD_FIREWALL_ORDER}" ]]; then
    mv_expect_jq update "cloud networkFirewallPolicyEnforcementOrder matches spec" \
      "${MV_RUN_DIR}/cloud/update-network.json" '.networkFirewallPolicyEnforcementOrder // empty' "${WANT_UPD_FIREWALL_ORDER}"
  fi

  # In-place update check (id preserved)
  CREATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/create-network.json")"
  UPDATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/update-network.json")"
  if [[ -n "${CREATE_ID}" && -n "${UPDATE_ID}" ]]; then
    mv_expect_eq update "network ID preserved across update (in-place update)" "${CREATE_ID}" "${UPDATE_ID}" cloud/update-network.json
  fi

  # Out-of-band describe via gcloud after update
  mv_cli update gcloud-describe -- gcloud compute networks describe "${NETWORK_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe name matches network id" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.name' "${NETWORK_ID}"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeNetwork "${NETWORK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeNetwork "${NETWORK_K8S}" 300
mv_wait_http delete network-gone "${NETWORK_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud compute networks list --filter="name=(${NETWORK_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${NETWORK_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: network no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: insert, [patch,patch], delete,delete
# In Compute Engine API, patch and delete emit an authorization entry (without operation.id)
# followed by the asynchronous operation entry (with operation.id), resulting in two entries
# per call under mv_audit_calls.
EXPECTED_AUDIT="insert"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},patch,patch"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},delete,delete"

mv_expect_audit delete audit-network "networks/${NETWORK_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
