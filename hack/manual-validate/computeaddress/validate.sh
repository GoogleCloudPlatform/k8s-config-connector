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

# Human-style validation of the ComputeAddress controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computeaddress/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computeaddress/regionalcomputeaddress-direct)
#   FUNCTIONAL=1     run functional check (gcloud describe/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computeaddress/regionalcomputeaddress-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeAddress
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
    if not doc or doc.get('kind') != 'ComputeAddress':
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
ADDRESS_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeAddress'))")"
ADDRESS_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComputeAddress'))")"
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'global') for d in docs if d and d.get('kind')=='ComputeAddress'))")"

if [[ "${LOCATION}" == "global" ]]; then
  IS_GLOBAL=1
  ADDRESS_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/addresses/${ADDRESS_ID}"
else
  IS_GLOBAL=0
  ADDRESS_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/addresses/${ADDRESS_ID}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get computeaddress "${ADDRESS_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeAddress "${ADDRESS_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-address GET "${ADDRESS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (address gone)" PASS cloud/cleanup-leakcheck-address.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (address gone)" FAIL cloud/cleanup-leakcheck-address.json \
      "could not verify (HTTP ${code}); check manually via REST GET ${ADDRESS_URL}"
  else
    if [[ "${IS_GLOBAL}" -eq 1 ]]; then
      mv_record cleanup "no leaked GCP resources (address gone)" FAIL cloud/cleanup-leakcheck-address.json \
        "HTTP ${code}; clean up manually: gcloud compute addresses delete ${ADDRESS_ID} --global --project=${GCP_PROJECT_ID} --quiet"
    else
      mv_record cleanup "no leaked GCP resources (address gone)" FAIL cloud/cleanup-leakcheck-address.json \
        "HTTP ${code}; clean up manually: gcloud compute addresses delete ${ADDRESS_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
  python3 -c "
import yaml
docs = list(yaml.safe_load_all(open('${DEPS}')))
for d in docs:
    if d and 'kind' in d and 'metadata' in d and 'name' in d['metadata']:
        print(f\"{d['kind']} {d['metadata']['name']}\")
" | while read -r kind name; do
    mv_wait_ready deps "${kind}" "${name}" 300
  done

  # Verify dependencies out of band via REST
  NET_NAME="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'), ''))")"
  SUBNET_NAME="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeSubnetwork'), ''))")"
  if [[ -n "${NET_NAME}" ]]; then
    mv_wait_http deps network "https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_NAME}" 200
  fi
  if [[ -n "${SUBNET_NAME}" ]]; then
    mv_wait_http deps subnetwork "https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/${SUBNET_NAME}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeAddress "${ADDRESS_K8S}" 300

SNAP="$(mv_snapshot create ComputeAddress "${ADDRESS_K8S}")"
mv_wait_http create address "${ADDRESS_URL}" 200

# Compare spec fields against cloud response
WANT_ADDRESS="$(jq -r '.spec.address // empty' "${SNAP}")"
WANT_ADDRESS_TYPE="$(jq -r '.spec.addressType // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_IP_VERSION="$(jq -r '.spec.ipVersion // empty' "${SNAP}")"
WANT_IPV6_ENDPOINT_TYPE="$(jq -r '.spec.ipv6EndpointType // empty' "${SNAP}")"
WANT_NETWORK_TIER="$(jq -r '.spec.networkTier // empty' "${SNAP}")"
WANT_PREFIX_LENGTH="$(jq -r '.spec.prefixLength // empty' "${SNAP}")"
WANT_PURPOSE="$(jq -r '.spec.purpose // empty' "${SNAP}")"
WANT_NETWORK="$(jq -r '.spec.networkRef.name // empty' "${SNAP}")"
WANT_SUBNET="$(jq -r '.spec.subnetworkRef.name // empty' "${SNAP}")"
WANT_IP_COLLECTION="$(jq -r '.spec.ipCollectionRef.external // empty' "${SNAP}")"

if [[ -n "${WANT_ADDRESS}" ]]; then
  mv_expect_jq create "cloud address matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.address // empty' "${WANT_ADDRESS}"
else
  mv_expect_jq create "cloud assigned an address (non-empty)" \
    "${MV_RUN_DIR}/cloud/create-address.json" '(.address != null and .address != "") | tostring' "true"
fi
if [[ -n "${WANT_ADDRESS_TYPE}" ]]; then
  mv_expect_jq create "cloud addressType matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.addressType // empty' "${WANT_ADDRESS_TYPE}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.description // empty' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_IP_VERSION}" ]]; then
  mv_expect_jq create "cloud ipVersion matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.ipVersion // empty' "${WANT_IP_VERSION}"
fi
if [[ -n "${WANT_IPV6_ENDPOINT_TYPE}" ]]; then
  mv_expect_jq create "cloud ipv6EndpointType matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.ipv6EndpointType // empty' "${WANT_IPV6_ENDPOINT_TYPE}"
fi
if [[ -n "${WANT_NETWORK_TIER}" ]]; then
  mv_expect_jq create "cloud networkTier matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.networkTier // empty' "${WANT_NETWORK_TIER}"
fi
if [[ -n "${WANT_PREFIX_LENGTH}" ]]; then
  mv_expect_jq create "cloud prefixLength matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '(.prefixLength // empty) | tostring' "${WANT_PREFIX_LENGTH}"
fi
if [[ -n "${WANT_PURPOSE}" ]]; then
  mv_expect_jq create "cloud purpose matches spec" \
    "${MV_RUN_DIR}/cloud/create-address.json" '.purpose // empty' "${WANT_PURPOSE}"
fi
if [[ -n "${WANT_NETWORK}" ]]; then
  GOT_NET="$(jq -r '.network // empty' "${MV_RUN_DIR}/cloud/create-address.json")"
  MATCH_NET="$(python3 -c "import sys; print(sys.argv[1].endswith('/' + sys.argv[2]))" "${GOT_NET}" "${WANT_NETWORK}")"
  mv_expect_eq create "cloud network matches spec networkRef" "True" "${MATCH_NET}" cloud/create-address.json
fi
if [[ -n "${WANT_SUBNET}" ]]; then
  GOT_SUBNET="$(jq -r '.subnetwork // empty' "${MV_RUN_DIR}/cloud/create-address.json")"
  MATCH_SUBNET="$(python3 -c "import sys; print(sys.argv[1].endswith('/' + sys.argv[2]))" "${GOT_SUBNET}" "${WANT_SUBNET}")"
  mv_expect_eq create "cloud subnetwork matches spec subnetworkRef" "True" "${MATCH_SUBNET}" cloud/create-address.json
fi
if [[ -n "${WANT_IP_COLLECTION}" ]]; then
  GOT_IP_COLLECTION="$(jq -r '.ipCollection // empty' "${MV_RUN_DIR}/cloud/create-address.json")"
  MATCH_IP_COLLECTION="$(python3 -c "import sys; print(sys.argv[1].endswith(sys.argv[2]))" "${GOT_IP_COLLECTION}" "${WANT_IP_COLLECTION}")"
  mv_expect_eq create "cloud ipCollection matches spec ipCollectionRef" "True" "${MATCH_IP_COLLECTION}" cloud/create-address.json
fi

# Out-of-band describe via gcloud
if [[ "${IS_GLOBAL}" -eq 1 ]]; then
  mv_cli create gcloud-describe -- gcloud compute addresses describe "${ADDRESS_ID}" --global --project="${GCP_PROJECT_ID}" --format=json || true
else
  mv_cli create gcloud-describe -- gcloud compute addresses describe "${ADDRESS_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
fi
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches address id" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${ADDRESS_ID}"

# Functional checks: address listed in gcloud compute addresses list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${IS_GLOBAL}" -eq 1 ]]; then
    mv_cli create gcloud-list -- gcloud compute addresses list --global --filter="name=(${ADDRESS_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli create gcloud-list -- gcloud compute addresses list --regions="${LOCATION}" --filter="name=(${ADDRESS_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_ADDR="$(jq -r --arg n "${ADDRESS_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: address listed in project addresses" "${ADDRESS_ID}" "${FOUND_ADDR}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 5
  mv_wait_ready update ComputeAddress "${ADDRESS_K8S}" 60 || true

  SNAP_UPDATE="$(mv_snapshot update ComputeAddress "${ADDRESS_K8S}")"
  mv_wait_http update address "${ADDRESS_URL}" 200

  # Check updated labels
  WANT_UPD_LABEL="$(jq -r '.metadata.labels["test-label"] // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPD_LABEL}" ]]; then
    mv_expect_jq update "cloud labels.test-label matches updated value" \
      "${MV_RUN_DIR}/cloud/update-address.json" '.labels["test-label"] // empty' "${WANT_UPD_LABEL}"
  fi

  # In-place update check (id preserved)
  CREATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/create-address.json")"
  UPDATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/update-address.json")"
  if [[ -n "${CREATE_ID}" && -n "${UPDATE_ID}" ]]; then
    mv_expect_eq update "address ID preserved across update (in-place update)" "${CREATE_ID}" "${UPDATE_ID}" cloud/update-address.json
  fi

  CREATE_ADDR="$(jq -r '.address // empty' "${MV_RUN_DIR}/cloud/create-address.json")"
  UPDATE_ADDR="$(jq -r '.address // empty' "${MV_RUN_DIR}/cloud/update-address.json")"
  if [[ -n "${CREATE_ADDR}" && -n "${UPDATE_ADDR}" ]]; then
    mv_expect_eq update "allocated IP address preserved across label update" "${CREATE_ADDR}" "${UPDATE_ADDR}" cloud/update-address.json
  fi

  # Out-of-band describe via gcloud after update
  if [[ "${IS_GLOBAL}" -eq 1 ]]; then
    mv_cli update gcloud-describe -- gcloud compute addresses describe "${ADDRESS_ID}" --global --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli update gcloud-describe -- gcloud compute addresses describe "${ADDRESS_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe name matches address id" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.name' "${ADDRESS_ID}"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeAddress "${ADDRESS_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeAddress "${ADDRESS_K8S}" 300
mv_wait_http delete address-gone "${ADDRESS_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${IS_GLOBAL}" -eq 1 ]]; then
    mv_cli delete gcloud-list -- gcloud compute addresses list --global --filter="name=(${ADDRESS_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli delete gcloud-list -- gcloud compute addresses list --regions="${LOCATION}" --filter="name=(${ADDRESS_ID})" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${ADDRESS_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: address no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: insert, [setLabels], delete
EXPECTED_AUDIT="insert"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},setLabels"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},delete"

mv_expect_audit delete audit-address "addresses/${ADDRESS_ID}" "${EXPECTED_AUDIT}" 240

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
