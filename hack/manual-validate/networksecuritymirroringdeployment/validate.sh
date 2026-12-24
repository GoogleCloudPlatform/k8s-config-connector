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

# Human-style validation of the NetworkSecurityMirroringDeployment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networksecuritymirroringdeployment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: networksecuritymirroringdeployment-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing mirroring deployments via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networksecurity/v1alpha1/networksecuritymirroringdeployment/networksecuritymirroringdeployment-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkSecurityMirroringDeployment
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhance mv_wait_ready to log periodic progress so tool runners do not hit inactivity timeouts
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-120}" start json gen ogen ready reason msg elapsed
  start=$(date +%s)
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    elapsed=$(($(date +%s) - start))
    if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after ${elapsed}s reason=${reason}"
      return 0
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    if ((elapsed % 15 == 0 && elapsed > 0)); then
      mv_log "waiting for ${kind}/${name} (elapsed ${elapsed}s, ready=${ready:-unknown}, gen=${gen:-unknown}, ogen=${ogen:-unknown}, reason=${reason:-none})..."
    fi
    sleep 5
  done
}

# Pre-render manifests to derive resource IDs
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1-a}"

# MirroringDeployments in GCP are strictly zonal (e.g. us-central1-a).
# If the manifest specified a region (e.g. us-central1), append -a to form a valid zone name.
if [[ "${LOCATION}" =~ ^[a-z]+-[a-z]+[0-9]+$ ]]; then
  sed -i "s/location: ${LOCATION}/location: ${LOCATION}-a/" "${CREATE}"
  [[ -n "${UPDATE}" ]] && sed -i "s/location: ${LOCATION}/location: ${LOCATION}-a/" "${UPDATE}"
  LOCATION="${LOCATION}-a"
fi
REGION="$(echo "${LOCATION}" | sed 's/-[a-z]$//')"

MD_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
MD_ID="${RESOURCE_ID:-${MD_K8S}}"

EXPECTED_MD_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/mirroringDeployments/${MD_ID}"
MD_URL="https://networksecurity.googleapis.com/v1/${EXPECTED_MD_NAME}"

# Dependencies:
# MirroringDeployment requires:
# 1. A global NetworkSecurityMirroringDeploymentGroup on a ComputeNetwork
# 2. A regional ComputeForwardingRule (with isMirroringCollector: true, loadBalancingScheme: INTERNAL, ipProtocol: UDP)
#    fronting an internal UDP ComputeBackendService with a ComputeHealthCheck in the matching region.
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
else
  FR_REF="$(grep -oE 'forwardingRules/[^"'\''[:space:]]+' "${CREATE}" | head -1 | cut -d/ -f2 || true)"
  FR_NAME="${FR_REF:-my-fr-${MV_UNIQUE_ID}}"
  DG_REF="$(grep -oE 'mirroringDeploymentGroups/[^"'\''[:space:]]+' "${CREATE}" | head -1 | cut -d/ -f2 || true)"
  DG_NAME="${DG_REF:-my-dg-${MV_UNIQUE_ID}}"
  NET_ID="network-${MV_UNIQUE_ID}"
  SUBNET_ID="subnet-${MV_UNIQUE_ID}"
  BS_ID="bs-${MV_UNIQUE_ID}"
  HC_ID="hc-${MV_UNIQUE_ID}"

  cat <<EOF >"${MV_RUN_DIR}/rendered/dependencies.yaml"
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeNetwork
metadata:
  name: ${NET_ID}
spec:
  autoCreateSubnetworks: false
---
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeSubnetwork
metadata:
  name: ${SUBNET_ID}
spec:
  ipCidrRange: 10.0.0.0/24
  region: ${REGION}
  networkRef:
    name: ${NET_ID}
---
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeHealthCheck
metadata:
  name: ${HC_ID}
spec:
  location: ${REGION}
  checkIntervalSec: 5
  timeoutSec: 5
  tcpHealthCheck:
    port: 80
---
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeBackendService
metadata:
  name: ${BS_ID}
spec:
  location: ${REGION}
  loadBalancingScheme: INTERNAL
  protocol: UDP
  healthChecks:
    - healthCheckRef:
        name: ${HC_ID}
  networkRef:
    name: ${NET_ID}
---
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeForwardingRule
metadata:
  name: ${FR_NAME}
spec:
  location: ${REGION}
  loadBalancingScheme: INTERNAL
  networkRef:
    name: ${NET_ID}
  subnetworkRef:
    name: ${SUBNET_ID}
  backendServiceRef:
    name: ${BS_ID}
  ipProtocol: UDP
  allPorts: true
  isMirroringCollector: true
---
apiVersion: networksecurity.cnrm.cloud.google.com/v1alpha1
kind: NetworkSecurityMirroringDeploymentGroup
metadata:
  name: ${DG_NAME}
spec:
  projectRef:
    external: "projects/${GCP_PROJECT_ID}"
  location: global
  networkRef:
    name: ${NET_ID}
EOF
  DEPS="${MV_RUN_DIR}/rendered/dependencies.yaml"
fi

NET_K8S="$(grep -A2 'kind:[[:space:]]*ComputeNetwork' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"
SUBNET_K8S="$(grep -A2 'kind:[[:space:]]*ComputeSubnetwork' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
SUBNET_ID="${SUBNET_K8S}"
HC_K8S="$(grep -A2 'kind:[[:space:]]*ComputeHealthCheck' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
HC_ID="${HC_K8S}"
BS_K8S="$(grep -A2 'kind:[[:space:]]*ComputeBackendService' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
BS_ID="${BS_K8S}"
FR_K8S="$(grep -A2 'kind:[[:space:]]*ComputeForwardingRule' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
FR_NAME="${FR_K8S}"
DG_K8S="$(grep -A2 'kind:[[:space:]]*NetworkSecurityMirroringDeploymentGroup' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
DG_NAME="${DG_K8S}"

NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
SUBNET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${REGION}/subnetworks/${SUBNET_ID}"
HC_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${REGION}/healthChecks/${HC_ID}"
BS_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${REGION}/backendServices/${BS_ID}"
FR_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${REGION}/forwardingRules/${FR_NAME}"
DG_URL="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/mirroringDeploymentGroups/${DG_NAME}"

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
    if [[ -n "${MD_K8S:-}" ]]; then
      if mv_kubectl get networksecuritymirroringdeployment "${MD_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup NetworkSecurityMirroringDeployment "${MD_K8S}" 30 || true
        mv_kubectl patch networksecuritymirroringdeployment "${MD_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "${DG_K8S:-}" ]]; then
      if mv_kubectl get networksecuritymirroringdeploymentgroup "${DG_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup NetworkSecurityMirroringDeploymentGroup "${DG_K8S}" 60 || true
        mv_kubectl patch networksecuritymirroringdeploymentgroup "${DG_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "${FR_K8S:-}" ]]; then
      if mv_kubectl get computeforwardingrule "${FR_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup ComputeForwardingRule "${FR_K8S}" 60 || true
        mv_kubectl patch computeforwardingrule "${FR_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "${BS_K8S:-}" ]]; then
      if mv_kubectl get computebackendservice "${BS_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup ComputeBackendService "${BS_K8S}" 60 || true
        mv_kubectl patch computebackendservice "${BS_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "${HC_K8S:-}" ]]; then
      if mv_kubectl get computehealthcheck "${HC_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup ComputeHealthCheck "${HC_K8S}" 60 || true
        mv_kubectl patch computehealthcheck "${HC_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "${SUBNET_K8S:-}" ]]; then
      if mv_kubectl get computesubnetwork "${SUBNET_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup ComputeSubnetwork "${SUBNET_K8S}" 60 || true
        mv_kubectl patch computesubnetwork "${SUBNET_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "${NET_K8S:-}" ]]; then
      if mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1; then
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 60 || true
        mv_kubectl patch computenetwork "${NET_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      fi
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-md GET "${MD_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (mirroring deployment gone)" PASS cloud/cleanup-leakcheck-md.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (mirroring deployment gone)" FAIL cloud/cleanup-leakcheck-md.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-security mirroring-deployments describe ${MD_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (mirroring deployment gone)" FAIL cloud/cleanup-leakcheck-md.json \
      "HTTP ${code}; clean up manually: gcloud network-security mirroring-deployments delete ${MD_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${DG_NAME:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-dg GET "${DG_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (mirroring deployment group gone)" PASS cloud/cleanup-leakcheck-dg.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (mirroring deployment group gone)" FAIL cloud/cleanup-leakcheck-dg.json \
        "could not verify (HTTP ${code}); check manually: gcloud network-security mirroring-deployment-groups describe ${DG_NAME} --location=global --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (mirroring deployment group gone)" FAIL cloud/cleanup-leakcheck-dg.json \
        "HTTP ${code}; clean up manually: gcloud network-security mirroring-deployment-groups delete ${DG_NAME} --location=global --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${FR_NAME:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-fr GET "${FR_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (forwarding rule gone)" PASS cloud/cleanup-leakcheck-fr.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (forwarding rule gone)" FAIL cloud/cleanup-leakcheck-fr.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute forwarding-rules describe ${FR_NAME} --region=${REGION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (forwarding rule gone)" FAIL cloud/cleanup-leakcheck-fr.json \
        "HTTP ${code}; clean up manually: gcloud compute forwarding-rules delete ${FR_NAME} --region=${REGION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${BS_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-bs GET "${BS_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (backend service gone)" PASS cloud/cleanup-leakcheck-bs.json "HTTP 404"
    fi
  fi

  if [[ -n "${HC_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-hc GET "${HC_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (health check gone)" PASS cloud/cleanup-leakcheck-hc.json "HTTP 404"
    fi
  fi

  if [[ -n "${SUBNET_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-subnet GET "${SUBNET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (subnetwork gone)" PASS cloud/cleanup-leakcheck-subnet.json "HTTP 404"
    fi
  fi

  if [[ -n "${NET_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (compute network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (compute network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute networks describe ${NET_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (compute network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "HTTP ${code}; clean up manually: gcloud compute networks delete ${NET_ID} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup networksecurity.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${NET_K8S:-}" ]]; then
    mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
    mv_wait_http deps network "${NET_URL}" 200
  fi
  if [[ -n "${SUBNET_K8S:-}" ]]; then
    mv_wait_ready deps ComputeSubnetwork "${SUBNET_K8S}" 300
    mv_wait_http deps subnet "${SUBNET_URL}" 200
  fi
  if [[ -n "${HC_K8S:-}" ]]; then
    mv_wait_ready deps ComputeHealthCheck "${HC_K8S}" 300
    mv_wait_http deps hc "${HC_URL}" 200
  fi
  if [[ -n "${BS_K8S:-}" ]]; then
    mv_wait_ready deps ComputeBackendService "${BS_K8S}" 300
    mv_wait_http deps bs "${BS_URL}" 200
  fi
  if [[ -n "${FR_K8S:-}" ]]; then
    mv_wait_ready deps ComputeForwardingRule "${FR_K8S}" 300
    mv_wait_http deps fr "${FR_URL}" 200
  fi
  if [[ -n "${DG_K8S:-}" ]]; then
    mv_wait_ready deps NetworkSecurityMirroringDeploymentGroup "${DG_K8S}" 300
    mv_wait_http deps dg "${DG_URL}" 200
    mv_cli deps gcloud-describe-dg -- gcloud network-security mirroring-deployment-groups describe "${DG_NAME}" --location=global --project="${GCP_PROJECT_ID}" --format=json
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkSecurityMirroringDeployment "${MD_K8S}" 60 || true
SNAP="$(mv_snapshot create NetworkSecurityMirroringDeployment "${MD_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
WANT_FR="$(jq -r '.spec.forwardingRuleRef.external // empty' "${SNAP}")"
WANT_DG="$(jq -r '.spec.mirroringDeploymentGroupRef.external // empty' "${SNAP}")"

MD_CODE="$(mv_rest create md GET "${MD_URL}")"
mv_expect_http create "REST GET mirroring deployment returns 200" 200 "${MD_CODE}" "cloud/create-md.json"

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-md.json" '.name' "${EXPECTED_MD_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-md.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_FR}" ]]; then
  mv_expect_jq create "cloud forwardingRule matches spec" "${MV_RUN_DIR}/cloud/create-md.json" '.forwardingRule' "${WANT_FR}"
fi
if [[ -n "${WANT_DG}" ]]; then
  mv_expect_jq create "cloud mirroringDeploymentGroup matches spec" "${MV_RUN_DIR}/cloud/create-md.json" '.mirroringDeploymentGroup' "${WANT_DG}"
fi
if [[ "${WANT_LABELS}" != "{}" ]]; then
  GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-md.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-md.json
fi
mv_expect_jq create "cloud state is ACTIVE" "${MV_RUN_DIR}/cloud/create-md.json" '.state' "ACTIVE"

# Describe via gcloud CLI
mv_cli create gcloud-describe-md -- gcloud network-security mirroring-deployments describe "${MD_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-md.txt" "${MV_RUN_DIR}/cloud/create-gcloud-md.json"
if jq -e . "${MV_RUN_DIR}/cloud/create-gcloud-md.json" >/dev/null 2>&1; then
  mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-md.json" '.name' "${EXPECTED_MD_NAME}"
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-md.json" '.description' "${WANT_DESCRIPTION}"
  fi
else
  mv_record create "gcloud describe name matches expected" FAIL cloud/create-gcloud-describe-md.txt "gcloud describe failed: $(head -n 2 "${MV_RUN_DIR}/cloud/create-gcloud-describe-md.txt")"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list mirroring-deployments contains created deployment
  mv_cli create gcloud-list-md -- gcloud network-security mirroring-deployments list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-md.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-md.json"
  FOUND_MD="$(jq -r --arg name "${EXPECTED_MD_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list-md.json")"
  mv_expect_eq create "gcloud list mirroring-deployments contains created deployment" "${EXPECTED_MD_NAME}" "${FOUND_MD}" cloud/create-gcloud-list-md.json

  # Functional check 2: parent mirroringDeploymentGroup reflects the deployment location
  mv_rest create get-parent-dg GET "${DG_URL}"
  FOUND_LOC="$(jq -r --arg loc "${LOCATION}" '[.locations[]? | select(.location==$loc)][0].location // empty' "${MV_RUN_DIR}/cloud/create-get-parent-dg.json")"
  mv_expect_eq create "parent deployment group reflects deployment location" "${LOCATION}" "${FOUND_LOC}" cloud/create-get-parent-dg.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkSecurityMirroringDeployment "${MD_K8S}" 60 || true
  SNAP="$(mv_snapshot update NetworkSecurityMirroringDeployment "${MD_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"

  UPD_CODE="$(mv_rest update md GET "${MD_URL}")"
  mv_expect_http update "REST GET mirroring deployment on update returns 200" 200 "${UPD_CODE}" "cloud/update-md.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-md.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ "${WANT_UPDATED_LABELS}" != "{}" ]]; then
    GOT_UPDATED_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-md.json")"
    mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-md.json
  fi
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-md.json" '.name' "${EXPECTED_MD_NAME}"
  if [[ -n "${WANT_FR}" ]]; then
    mv_expect_jq update "cloud forwardingRule unchanged" "${MV_RUN_DIR}/cloud/update-md.json" '.forwardingRule' "${WANT_FR}"
  fi
  if [[ -n "${WANT_DG}" ]]; then
    mv_expect_jq update "cloud mirroringDeploymentGroup unchanged" "${MV_RUN_DIR}/cloud/update-md.json" '.mirroringDeploymentGroup' "${WANT_DG}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkSecurityMirroringDeployment "${MD_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkSecurityMirroringDeployment "${MD_K8S}" 30 || true
mv_kubectl patch networksecuritymirroringdeployment "${MD_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true

DEL_CODE="$(mv_rest delete md-gone GET "${MD_URL}")"
mv_expect_http delete "mirroring deployment gone from GCP (HTTP 404)" 404 "${DEL_CODE}" "cloud/delete-md-gone.json"

mv_expect_audit delete audit-md "mirroringDeployments/${MD_ID}" \
  "CreateMirroringDeployment,UpdateMirroringDeployment,DeleteMirroringDeployment" 60 || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list mirroring-deployments no longer contains deployment
  mv_cli delete gcloud-list-md -- gcloud network-security mirroring-deployments list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-md.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-md.json"
  FOUND_MD="$(jq -r --arg name "${EXPECTED_MD_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list-md.json")"
  mv_expect_eq delete "deployment removed from gcloud list" "" "${FOUND_MD}" cloud/delete-gcloud-list-md.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DG_K8S:-}" ]]; then
  mv_delete teardown NetworkSecurityMirroringDeploymentGroup "${DG_K8S}" 300
  mv_wait_http teardown dg-gone "${DG_URL}" 404
fi
if [[ -n "${FR_K8S:-}" ]]; then
  mv_delete teardown ComputeForwardingRule "${FR_K8S}" 300
  mv_wait_http teardown fr-gone "${FR_URL}" 404
fi
if [[ -n "${BS_K8S:-}" ]]; then
  mv_delete teardown ComputeBackendService "${BS_K8S}" 300
  mv_wait_http teardown bs-gone "${BS_URL}" 404
fi
if [[ -n "${HC_K8S:-}" ]]; then
  mv_delete teardown ComputeHealthCheck "${HC_K8S}" 300
  mv_wait_http teardown hc-gone "${HC_URL}" 404
fi
if [[ -n "${SUBNET_K8S:-}" ]]; then
  mv_delete teardown ComputeSubnetwork "${SUBNET_K8S}" 300
  mv_wait_http teardown subnet-gone "${SUBNET_URL}" 404
fi
if [[ -n "${NET_K8S:-}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network-gone "${NET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
