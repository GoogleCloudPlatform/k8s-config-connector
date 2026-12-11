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

# Human-style validation of the ManagedIdentitiesDomain controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/managedidentitiesdomain/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: managedidentitiesdomain-maximal test fixture)
#   FUNCTIONAL=1     run functional checks (gcloud list and out-of-band verification)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/managedidentities/v1alpha1/managedidentitiesdomain/managedidentitiesdomain-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ManagedIdentitiesDomain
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

DOMAIN_K8S="$(grep -m1 'name:' "${CREATE}" | awk '{print $2}' || true)"
DOMAIN_K8S="${DOMAIN_K8S:-ad.max-${MV_UNIQUE_ID}.com}"
DOMAIN_NAME="${DOMAIN_K8S}"
DOMAIN_URL="https://managedidentities.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/domains/${DOMAIN_NAME}"

NET_K8S=""
NET_URL=""
if [[ -n "${DEPS}" ]]; then
  NET_K8S="$(grep -m1 'name:' "${DEPS}" | awk '{print $2}' || true)"
  if [[ -n "${NET_K8S}" ]]; then
    NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
  fi
fi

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
    mv_kubectl get managedidentitiesdomain "${DOMAIN_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup ManagedIdentitiesDomain "${DOMAIN_K8S}" 3600
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 600
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-domain GET "${DOMAIN_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (domain gone)" PASS cloud/cleanup-leakcheck-domain.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (domain gone)" FAIL cloud/cleanup-leakcheck-domain.json \
      "could not verify (HTTP ${code}); check manually: gcloud active-directory domains describe ${DOMAIN_NAME} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (domain gone)" FAIL cloud/cleanup-leakcheck-domain.json \
      "HTTP ${code}; clean up manually: gcloud active-directory domains delete ${DOMAIN_NAME} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${NET_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute networks describe ${NET_K8S} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "HTTP ${code}; clean up manually: gcloud compute networks delete ${NET_K8S} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup managedidentities.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_http deps computenetwork "${NET_URL}" 200 300
  mv_cli deps gcloud-compute-networks-describe -- gcloud compute networks describe "${NET_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-compute-networks-describe.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-compute-networks-describe.json"
  mv_expect_jq deps "gcloud describe reports compute network" "${MV_RUN_DIR}/cloud/deps-gcloud-compute-networks-describe.json" '.name' "${NET_K8S}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ManagedIdentitiesDomain "${DOMAIN_K8S}" 3600
SNAP="$(mv_snapshot create ManagedIdentitiesDomain "${DOMAIN_K8S}")"
STATUS_NAME="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"

mv_wait_http create domain "${DOMAIN_URL}" 200 600

# Check every spec field against out-of-band REST cloud response
WANT_ADMIN="$(jq -r '.spec.admin // empty' "${SNAP}")"
if [[ -n "${WANT_ADMIN}" ]]; then
  mv_expect_jq create "cloud admin matches spec" "${MV_RUN_DIR}/cloud/create-domain.json" '.admin' "${WANT_ADMIN}"
fi

WANT_RESERVED_IP_RANGE="$(jq -r '.spec.reservedIPRange // empty' "${SNAP}")"
if [[ -n "${WANT_RESERVED_IP_RANGE}" ]]; then
  mv_expect_jq create "cloud reservedIpRange matches spec" "${MV_RUN_DIR}/cloud/create-domain.json" '.reservedIpRange' "${WANT_RESERVED_IP_RANGE}"
fi

WANT_LOCATIONS="$(jq -r '[.spec.locations[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_LOCATIONS}" ]]; then
  GOT_LOCATIONS="$(jq -r '[.locations[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-domain.json")"
  mv_expect_eq create "cloud locations match spec" "${WANT_LOCATIONS}" "${GOT_LOCATIONS}" cloud/create-domain.json
fi

for key in $(jq -r '.spec.labels // {} | keys[]' "${SNAP}"); do
  want_val="$(jq -r --arg k "${key}" '.spec.labels[$k]' "${SNAP}")"
  mv_expect_jq create "cloud label ${key} matches spec" "${MV_RUN_DIR}/cloud/create-domain.json" ".labels[\"${key}\"]" "${want_val}"
done

if [[ -n "${NET_K8S}" ]]; then
  WANT_NETWORK="projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
  mv_expect_jq create "cloud authorizedNetworks contains VPC" "${MV_RUN_DIR}/cloud/create-domain.json" '.authorizedNetworks[0]' "${WANT_NETWORK}"
fi

mv_expect_jq create "cloud fqdn matches domain name" "${MV_RUN_DIR}/cloud/create-domain.json" '.fqdn' "${DOMAIN_NAME}"
mv_expect_jq create "cloud state is READY" "${MV_RUN_DIR}/cloud/create-domain.json" '.state' "READY"

# Describe and list via gcloud CLI
mv_cli create gcloud-ad-domains-describe -- gcloud active-directory domains describe "${DOMAIN_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-ad-domains-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-ad-domains-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-ad-domains-describe.json" '.name' "projects/${GCP_PROJECT_ID}/locations/global/domains/${DOMAIN_NAME}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-ad-domains-list -- gcloud active-directory domains list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-ad-domains-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-ad-domains-list.json"
  FOUND_DOMAIN="$(jq -r --arg name "${DOMAIN_NAME}" '[.[]? | select((.name | split("/") | last) == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-ad-domains-list.json")"
  mv_expect_eq create "gcloud list active-directory domains contains created domain" "projects/${GCP_PROJECT_ID}/locations/global/domains/${DOMAIN_NAME}" "${FOUND_DOMAIN}" cloud/create-gcloud-ad-domains-list.json

  mv_record create "functional check (in-VPC directory query)" INFO "" "AD domain controllers are private within peered VPC; direct LDAP/Kerberos queries require an in-VPC VM"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ManagedIdentitiesDomain "${DOMAIN_K8S}" 600
  SNAP="$(mv_snapshot update ManagedIdentitiesDomain "${DOMAIN_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update domain "${DOMAIN_URL}" 200 300

  for key in $(jq -r '.spec.labels // {} | keys[]' "${SNAP}"); do
    want_val="$(jq -r --arg k "${key}" '.spec.labels[$k]' "${SNAP}")"
    mv_expect_jq update "cloud label ${key} matches spec" "${MV_RUN_DIR}/cloud/update-domain.json" ".labels[\"${key}\"]" "${want_val}"
  done

  # Unchanged fields intact
  if [[ -n "${WANT_ADMIN}" ]]; then
    mv_expect_jq update "cloud admin unchanged" "${MV_RUN_DIR}/cloud/update-domain.json" '.admin' "${WANT_ADMIN}"
  fi
  if [[ -n "${WANT_RESERVED_IP_RANGE}" ]]; then
    mv_expect_jq update "cloud reservedIpRange unchanged" "${MV_RUN_DIR}/cloud/update-domain.json" '.reservedIpRange' "${WANT_RESERVED_IP_RANGE}"
  fi
  if [[ -n "${NET_K8S}" ]]; then
    mv_expect_jq update "cloud authorizedNetworks unchanged" "${MV_RUN_DIR}/cloud/update-domain.json" '.authorizedNetworks[0]' "${WANT_NETWORK}"
  fi

  CREATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/create-domain.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-domain.json")"
  mv_record update "updateTime before/after update" INFO cloud/update-domain.json "${CREATE_T} -> ${UPDATE_T}"

  # Describe via gcloud after update
  mv_cli update gcloud-ad-domains-describe -- gcloud active-directory domains describe "${DOMAIN_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-ad-domains-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-ad-domains-describe.json"
  mv_expect_jq update "gcloud describe reports updated label env" "${MV_RUN_DIR}/cloud/update-gcloud-ad-domains-describe.json" '.labels.env' "updated"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ManagedIdentitiesDomain "${DOMAIN_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ManagedIdentitiesDomain "${DOMAIN_K8S}" 3600
mv_wait_http delete domain-gone "${DOMAIN_URL}" 404 600

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-ad-domains-list -- gcloud active-directory domains list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-ad-domains-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-ad-domains-list.json"
  FOUND_DELETED="$(jq -r --arg name "${DOMAIN_NAME}" '[.[]? | select((.name | split("/") | last) == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-ad-domains-list.json")"
  mv_expect_eq delete "gcloud list active-directory domains no longer contains deleted domain" "" "${FOUND_DELETED}" cloud/delete-gcloud-ad-domains-list.json
fi

# Audit log check: exactly Create, Update, Delete
EXPECTED_AUDIT="CreateMicrosoftAdDomain,UpdateDomain,DeleteDomain"
if [[ -z "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateMicrosoftAdDomain,DeleteDomain"
fi
mv_expect_audit delete audit-domain "domains/${DOMAIN_NAME}" "${EXPECTED_AUDIT}" 300

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${NET_K8S}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 600
  mv_wait_http teardown network-gone "${NET_URL}" 404 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
