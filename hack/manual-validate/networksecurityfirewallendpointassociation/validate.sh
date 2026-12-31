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

# Human-style validation of the NetworkSecurityFirewallEndpointAssociation controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networksecurityfirewallendpointassociation/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: firewallendpointassociation-basic test fixture)
#   FUNCTIONAL=0     skip functional checks (listing firewall endpoint associations via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networksecurity/v1alpha1/networksecurityfirewallendpointassociation/firewallendpointassociation-basic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkSecurityFirewallEndpointAssociation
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

# Enhance mv_delete to log periodic progress so tool runners do not hit inactivity timeouts
mv_delete() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}" start elapsed
  start=$(date +%s)
  mv_kubectl delete "${kind}" "${name}" --wait=false >>"${MV_RUN_DIR}/k8s/${phase}-delete.txt" 2>&1 || true
  mv_trace "kubectl -n ${MV_NAMESPACE} delete ${kind} ${name} --wait=false" "requested" "k8s/${phase}-delete.txt"
  while mv_kubectl get "${kind}" "${name}" >/dev/null 2>&1; do
    elapsed=$(($(date +%s) - start))
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} removed from k8s" FAIL "k8s/${phase}-delete.txt" "still present after ${timeout}s (finalizer stuck?)"
      return 1
    fi
    if ((elapsed % 15 == 0 && elapsed > 0)); then
      mv_log "waiting for ${kind}/${name} to be removed from k8s (elapsed ${elapsed}s)..."
    fi
    sleep 5
  done
  mv_record "${phase}" "${kind}/${name} removed from k8s" PASS "k8s/${phase}-delete.txt" "after $(($(date +%s) - start))s"
}

# Pre-render manifests to derive resource IDs
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
FWEA_K8S="$(python3 -c "import yaml; d=yaml.safe_load(open('${CREATE}')); print(d['metadata']['name'])")"
RESOURCE_ID="$(python3 -c "import yaml; d=yaml.safe_load(open('${CREATE}')); print(d['spec'].get('resourceID', ''))")"
FWEA_ID="${RESOURCE_ID:-${FWEA_K8S}}"

LOCATION="$(python3 -c "import yaml; d=yaml.safe_load(open('${CREATE}')); print(d['spec'].get('location', 'us-central1-a'))")"
LOCATION="${LOCATION:-us-central1-a}"

# Dependencies: ComputeNetwork and NetworkSecurityFirewallEndpoint
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"

NET_K8S="$(python3 -c "import yaml; docs=yaml.safe_load_all(open('${DEPS}')); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'), ''))")"
NET_ID="${NET_K8S}"
FWE_K8S="$(python3 -c "import yaml; docs=yaml.safe_load_all(open('${DEPS}')); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='NetworkSecurityFirewallEndpoint'), ''))")"
FWE_ID="${FWE_K8S}"

EXPECTED_FWEA_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/firewallEndpointAssociations/${FWEA_ID}"
FWEA_URL="https://networksecurity.googleapis.com/v1/${EXPECTED_FWEA_NAME}"

EXPECTED_FWE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/firewallEndpoints/${FWE_ID}"
FWE_URL="https://networksecurity.googleapis.com/v1/${EXPECTED_FWE_NAME}"

NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"

# Helper to strip mv_cli command, exit_code lines, and gcloud info lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING:/d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${FWEA_K8S:-}" ]]; then
      mv_kubectl get networksecurityfirewallendpointassociation "${FWEA_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}" 600
    fi
    if [[ -n "${FWE_K8S:-}" ]]; then
      mv_kubectl get networksecurityfirewallendpoint "${FWE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityFirewallEndpoint "${FWE_K8S}" 2400
    fi
    if [[ -n "${NET_K8S:-}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-fwea GET "${FWEA_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (firewall endpoint association gone)" PASS cloud/cleanup-leakcheck-fwea.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (firewall endpoint association gone)" FAIL cloud/cleanup-leakcheck-fwea.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-security firewall-endpoint-associations describe ${FWEA_ID} --zone=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (firewall endpoint association gone)" FAIL cloud/cleanup-leakcheck-fwea.json \
      "HTTP ${code}; clean up manually: gcloud network-security firewall-endpoint-associations delete ${FWEA_ID} --zone=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${FWE_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-fwe GET "${FWE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (firewall endpoint gone)" PASS cloud/cleanup-leakcheck-fwe.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (firewall endpoint gone)" FAIL cloud/cleanup-leakcheck-fwe.json \
        "could not verify (HTTP ${code}); check manually: gcloud network-security firewall-endpoints describe ${EXPECTED_FWE_NAME}"
    else
      mv_record cleanup "no leaked GCP resources (firewall endpoint gone)" FAIL cloud/cleanup-leakcheck-fwe.json \
        "HTTP ${code}; clean up manually: gcloud network-security firewall-endpoints delete ${EXPECTED_FWE_NAME} --quiet"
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
mv_apply deps "${DEPS}"
mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
mv_wait_ready deps NetworkSecurityFirewallEndpoint "${FWE_K8S}" 2400

mv_wait_http deps network "${NET_URL}" 200
mv_expect_jq deps "cloud network name matches expected" "${MV_RUN_DIR}/cloud/deps-network.json" '.name' "${NET_ID}"

mv_wait_http deps endpoint "${FWE_URL}" 200
mv_expect_jq deps "cloud firewall endpoint name matches expected" "${MV_RUN_DIR}/cloud/deps-endpoint.json" '.name' "${EXPECTED_FWE_NAME}"

# Describe dependency network via gcloud
mv_cli deps gcloud-describe-network -- gcloud compute networks describe "${NET_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-describe-network.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-network.json"
mv_expect_jq deps "gcloud describe network name matches expected" "${MV_RUN_DIR}/cloud/deps-gcloud-network.json" '.name' "${NET_ID}"

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}" 2400
SNAP="$(mv_snapshot create NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}")"

# Record status.externalRef and observedState
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.state" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.state // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_DISABLED="$(jq -r '(.spec.disabled // false) | tostring' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
WANT_NETWORK="projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"
WANT_ENDPOINT="${EXPECTED_FWE_NAME}"

mv_wait_http create fwea "${FWEA_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-fwea.json" '.name' "${EXPECTED_FWEA_NAME}"
mv_expect_jq create "cloud disabled matches spec" "${MV_RUN_DIR}/cloud/create-fwea.json" '(.disabled // false) | tostring' "${WANT_DISABLED}"
mv_expect_jq create "cloud network matches spec" "${MV_RUN_DIR}/cloud/create-fwea.json" '.network' "${WANT_NETWORK}"
mv_expect_jq create "cloud firewallEndpoint matches spec" "${MV_RUN_DIR}/cloud/create-fwea.json" '.firewallEndpoint' "${WANT_ENDPOINT}"
if [[ "${WANT_LABELS}" != "{}" ]]; then
  GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-fwea.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-fwea.json
fi
mv_expect_jq create "cloud state is ACTIVE when disabled is false" "${MV_RUN_DIR}/cloud/create-fwea.json" '.state' "ACTIVE"

# Describe via gcloud CLI
mv_cli create gcloud-describe-fwea -- gcloud network-security firewall-endpoint-associations describe "${FWEA_ID}" --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-fwea.txt" "${MV_RUN_DIR}/cloud/create-gcloud-fwea.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-fwea.json" '.name' "${EXPECTED_FWEA_NAME}"
mv_expect_jq create "gcloud describe network matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-fwea.json" '.network' "${WANT_NETWORK}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list firewall-endpoint-associations contains created association
  mv_cli create gcloud-list-fwea -- gcloud network-security firewall-endpoint-associations list --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-fwea.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_FWEA="$(jq -r --arg name "${EXPECTED_FWEA_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list firewall-endpoint-associations contains created association" "${EXPECTED_FWEA_NAME}" "${FOUND_FWEA}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}" 600
  SNAP="$(mv_snapshot update NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPDATED_DISABLED="$(jq -r '(.spec.disabled // false) | tostring' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"

  mv_wait_http update fwea "${FWEA_URL}" 200

  mv_expect_jq update "cloud disabled updated to new spec" "${MV_RUN_DIR}/cloud/update-fwea.json" '(.disabled // false) | tostring' "${WANT_UPDATED_DISABLED}"
  if [[ "${WANT_UPDATED_LABELS}" != "{}" ]]; then
    GOT_UPDATED_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-fwea.json")"
    mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-fwea.json
  fi
  mv_expect_jq update "cloud state is INACTIVE when disabled is true" "${MV_RUN_DIR}/cloud/update-fwea.json" '.state' "INACTIVE"

  # Verify unchanged fields
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-fwea.json" '.name' "${EXPECTED_FWEA_NAME}"
  mv_expect_jq update "cloud network unchanged" "${MV_RUN_DIR}/cloud/update-fwea.json" '.network' "${WANT_NETWORK}"
  mv_expect_jq update "cloud firewallEndpoint unchanged" "${MV_RUN_DIR}/cloud/update-fwea.json" '.firewallEndpoint' "${WANT_ENDPOINT}"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkSecurityFirewallEndpointAssociation "${FWEA_K8S}" 600
mv_wait_http delete fwea-gone "${FWEA_URL}" 404 300
mv_expect_audit delete audit-fwea "firewallEndpointAssociations/${FWEA_ID}" \
  "CreateFirewallEndpointAssociation,UpdateFirewallEndpointAssociation,DeleteFirewallEndpointAssociation" 300

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list firewall-endpoint-associations no longer contains association
  mv_cli delete gcloud-list-fwea -- gcloud network-security firewall-endpoint-associations list --zone="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-fwea.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_FWEA="$(jq -r --arg name "${EXPECTED_FWEA_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "association removed from gcloud list" "" "${FOUND_FWEA}" cloud/delete-gcloud-list.json
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown NetworkSecurityFirewallEndpoint "${FWE_K8S}" 2400
mv_wait_http teardown fwe-gone "${FWE_URL}" 404 300

mv_delete teardown ComputeNetwork "${NET_K8S}" 300
mv_wait_http teardown network-gone "${NET_URL}" 404 300

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
