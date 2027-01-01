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

# Human-style validation of the VMwareEngineManagementDNSZoneBinding controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vmwareenginemanagementdnszonebinding/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: hack/manual-validate/vmwareenginemanagementdnszonebinding/fixtures/default)
#   FUNCTIONAL=0     skip functional checks (describe via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${HERE}/fixtures/default"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VMwareEngineManagementDNSZoneBinding
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource IDs and K8s names derived from rendered manifests
BINDING_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='VMwareEngineManagementDNSZoneBinding'))")"
BINDING_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='VMwareEngineManagementDNSZoneBinding'))")"

# Dependency K8s names
PC_K8S=""
VPC_K8S=""
VMW_NET_K8S=""
PC_LOCATION="us-west2-a"
if [[ -n "${DEPS}" ]]; then
  PC_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='VMwareEnginePrivateCloud'), ''))")"
  VPC_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'), ''))")"
  VMW_NET_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='VMwareEngineNetwork'), ''))")"
fi

PC_ID="${PC_K8S}"
VPC_ID="${VPC_K8S}"
VMW_NET_ID="${VMW_NET_K8S}"

BASE_URL="https://vmwareengine.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${PC_LOCATION}/privateClouds/${PC_ID}"
BINDING_URL="${BASE_URL}/managementDnsZoneBindings/${BINDING_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${BINDING_K8S}" ]]; then
      mv_kubectl get vmwareenginemanagementdnszonebinding "${BINDING_K8S}" >/dev/null 2>&1 && mv_delete cleanup VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}" 300
    fi
    if [[ -n "${PC_K8S}" ]]; then
      mv_kubectl get vmwareengineprivatecloud "${PC_K8S}" >/dev/null 2>&1 && mv_delete cleanup VMwareEnginePrivateCloud "${PC_K8S}" 600
    fi
    if [[ -n "${VMW_NET_K8S}" ]]; then
      mv_kubectl get vmwareenginenetwork "${VMW_NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup VMwareEngineNetwork "${VMW_NET_K8S}" 300
    fi
    if [[ -n "${VPC_K8S}" ]]; then
      mv_kubectl get computenetwork "${VPC_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${VPC_K8S}" 300
    fi
  fi

  # Leak check binding via REST
  local code
  code="$(mv_rest cleanup leakcheck-binding GET "${BINDING_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (management DNS zone binding gone)" PASS cloud/cleanup-leakcheck-binding.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (management DNS zone binding gone)" FAIL cloud/cleanup-leakcheck-binding.json \
      "could not verify (HTTP ${code}); check manually: gcloud vmware private-clouds management-dns-zone-bindings describe ${BINDING_ID} --project=${GCP_PROJECT_ID} --location=${PC_LOCATION} --private-cloud=${PC_ID}"
  else
    mv_record cleanup "no leaked GCP resources (management DNS zone binding gone)" FAIL cloud/cleanup-leakcheck-binding.json \
      "HTTP ${code}; clean up manually: gcloud vmware private-clouds management-dns-zone-bindings delete ${BINDING_ID} --project=${GCP_PROJECT_ID} --location=${PC_LOCATION} --private-cloud=${PC_ID} --quiet"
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
# APIs required for the controller, dependencies, and out-of-band checks
mv_enable_apis setup vmwareengine.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${VPC_K8S}" ]]; then
    mv_wait_ready deps ComputeNetwork "${VPC_K8S}" 300
    mv_wait_http deps vpc "https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${VPC_ID}" 200
  fi
  if [[ -n "${VMW_NET_K8S}" ]]; then
    mv_wait_ready deps VMwareEngineNetwork "${VMW_NET_K8S}" 300
    mv_wait_http deps vmw-net "https://vmwareengine.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/vmwareEngineNetworks/${VMW_NET_ID}" 200
  fi
  if [[ -n "${PC_K8S}" ]]; then
    mv_wait_ready deps VMwareEnginePrivateCloud "${PC_K8S}" 180 || true
    mv_wait_http deps private-cloud "${BASE_URL}" 200 30 || true
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}" 60 || true
SNAP="$(mv_snapshot create VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESC="$(jq -r '.spec.description // ""' "${SNAP}")"
WANT_VPC_REF="$(jq -r '.spec.vpcNetworkRef.name // .spec.vpcNetworkRef.external // ""' "${SNAP}")"
WANT_VMW_REF="$(jq -r '.spec.vmwareEngineNetworkRef.name // .spec.vmwareEngineNetworkRef.external // ""' "${SNAP}")"

mv_wait_http create binding "${BINDING_URL}" 200 30 || true

# Verify description matches spec
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.description' "${WANT_DESC}"
fi

# Verify bound network matches spec
if [[ -n "${WANT_VMW_REF}" ]]; then
  WANT_VMW_NETWORK_CANONICAL="projects/${GCP_PROJECT_ID}/locations/global/vmwareEngineNetworks/${VMW_NET_ID}"
  mv_expect_jq create "cloud vmwareEngineNetwork matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.vmwareEngineNetwork' "${WANT_VMW_NETWORK_CANONICAL}"
fi

if [[ -n "${WANT_VPC_REF}" ]]; then
  WANT_VPC_NETWORK_CANONICAL="projects/${GCP_PROJECT_ID}/global/networks/${VPC_ID}"
  mv_expect_jq create "cloud vpcNetwork matches spec" "${MV_RUN_DIR}/cloud/create-binding.json" '.vpcNetwork' "${WANT_VPC_NETWORK_CANONICAL}"
fi

# Out-of-band functional check via gcloud CLI describe
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-describe -- gcloud vmware private-clouds management-dns-zone-bindings describe "${BINDING_ID}" \
    --project="${GCP_PROJECT_ID}" --location="${PC_LOCATION}" --private-cloud="${PC_ID}" --format=json || true
  if grep -q "\"${BINDING_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
    mv_record create "gcloud describes the management DNS zone binding" PASS cloud/create-gcloud-describe.txt ""
  else
    mv_record create "gcloud describes the management DNS zone binding" FAIL cloud/create-gcloud-describe.txt "binding id not found in describe output"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}" 60 || true
  SNAP_UPDATE="$(mv_snapshot update VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"

  WANT_DESC_UPDATED="$(jq -r '.spec.description // ""' "${SNAP_UPDATE}")"
  mv_wait_http update binding "${BINDING_URL}" 200 30 || true
  mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-binding.json" '.description' "${WANT_DESC_UPDATED}"

  # Unchanged network binding remains intact
  if [[ -n "${WANT_VMW_REF}" ]]; then
    mv_expect_jq update "cloud vmwareEngineNetwork intact after update" "${MV_RUN_DIR}/cloud/update-binding.json" '.vmwareEngineNetwork' "${WANT_VMW_NETWORK_CANONICAL}"
  fi
  if [[ -n "${WANT_VPC_REF}" ]]; then
    mv_expect_jq update "cloud vpcNetwork intact after update" "${MV_RUN_DIR}/cloud/update-binding.json" '.vpcNetwork' "${WANT_VPC_NETWORK_CANONICAL}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-binding.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-binding.json")"
  mv_record update "createTime and updateTime" INFO cloud/update-binding.json "${CREATE_T} -> ${UPDATE_T}"
fi

# --- Phase: steady state (no flapping, generation matches) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VMwareEngineManagementDNSZoneBinding "${BINDING_K8S}" 300
mv_wait_http delete binding-gone "${BINDING_URL}" 404 30 || true

# Audit-log verification: exact sequence of Create, Update, Delete
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-binding "managementDnsZoneBindings/${BINDING_ID}" \
    "CreateManagementDnsZoneBinding,UpdateManagementDnsZoneBinding,DeleteManagementDnsZoneBinding"
else
  mv_expect_audit delete audit-binding "managementDnsZoneBindings/${BINDING_ID}" \
    "CreateManagementDnsZoneBinding,DeleteManagementDnsZoneBinding"
fi

# --- Phase: teardown dependencies --------------------------------------------
if [[ -n "${PC_K8S}" ]]; then
  mv_delete teardown VMwareEnginePrivateCloud "${PC_K8S}" 600
  mv_wait_http teardown pc-gone "${BASE_URL}" 404
fi
if [[ -n "${VMW_NET_K8S}" ]]; then
  mv_delete teardown VMwareEngineNetwork "${VMW_NET_K8S}" 300
  mv_wait_http teardown vmw-net-gone "https://vmwareengine.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/vmwareEngineNetworks/${VMW_NET_ID}" 404
fi
if [[ -n "${VPC_K8S}" ]]; then
  mv_delete teardown ComputeNetwork "${VPC_K8S}" 300
  mv_wait_http teardown vpc-gone "https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${VPC_ID}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
