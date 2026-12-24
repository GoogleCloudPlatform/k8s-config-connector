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

# Human-style validation of the DNSManagedZone controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dnsmanagedzone/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dns/v1beta1/dnsmanagedzone/dnsmanagedzone)
#   FUNCTIONAL=1     run functional check (create/describe/delete DNS record sets in the zone)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dns/v1beta1/dnsmanagedzone/dnsmanagedzone"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DNSManagedZone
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

# Ensure direct reconciler annotation is set on rendered DNSManagedZone manifests
ensure_direct_reconciler() {
  local file="$1"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or doc.get('kind') != 'DNSManagedZone':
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
ZONE_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='DNSManagedZone'))")"
ZONE_NAME="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='DNSManagedZone'))")"

ZONE_URL="https://dns.googleapis.com/dns/v1/projects/${GCP_PROJECT_ID}/managedZones/${ZONE_NAME}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dnsmanagedzone "${ZONE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DNSManagedZone "${ZONE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-zone GET "${ZONE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (managed zone gone)" PASS cloud/cleanup-leakcheck-zone.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (managed zone gone)" FAIL cloud/cleanup-leakcheck-zone.json \
      "could not verify (HTTP ${code}); check manually: gcloud dns managed-zones describe ${ZONE_NAME}"
  else
    mv_record cleanup "no leaked GCP resources (managed zone gone)" FAIL cloud/cleanup-leakcheck-zone.json \
      "HTTP ${code}; clean up manually: gcloud dns managed-zones delete ${ZONE_NAME} --quiet"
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
mv_enable_apis setup dns.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  DEP_NETWORKS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'))")"
  for net in ${DEP_NETWORKS}; do
    mv_wait_ready deps ComputeNetwork "${net}" 300
    NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${net}"
    mv_wait_http deps "network-${net}" "${NET_URL}" 200
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DNSManagedZone "${ZONE_K8S}" 300
SNAP="$(mv_snapshot create DNSManagedZone "${ZONE_K8S}")"

WANT_DNS_NAME="$(jq -r '.spec.dnsName' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_VISIBILITY="$(jq -r '.spec.visibility // "public"' "${SNAP}")"
WANT_NAME_SERVER_SET="$(jq -r '.spec.nameServerSet // empty' "${SNAP}")"

mv_wait_http create zone "${ZONE_URL}" 200
mv_expect_jq create "cloud name matches resourceID" "${MV_RUN_DIR}/cloud/create-zone.json" '.name' "${ZONE_NAME}"
mv_expect_jq create "cloud dnsName matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.dnsName' "${WANT_DNS_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.description' "${WANT_DESCRIPTION}"
fi
mv_expect_jq create "cloud visibility matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.visibility' "${WANT_VISIBILITY}"

# Verify private visibility configuration if set
HAS_NETWORKS="$(jq -r 'if .spec.privateVisibilityConfig.networks != null then "true" else "false" end' "${SNAP}")"
if [[ "${HAS_NETWORKS}" == "true" ]]; then
  FIRST_NET_REF="$(jq -r '.spec.privateVisibilityConfig.networks[0].networkRef.name // empty' "${SNAP}")"
  if [[ -n "${FIRST_NET_REF}" ]]; then
    EXPECTED_NET_URL="https://www.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${FIRST_NET_REF}"
    mv_expect_jq create "cloud privateVisibilityConfig network matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" \
      '.privateVisibilityConfig.networks[0].networkUrl' "${EXPECTED_NET_URL}"
  fi
fi

# Verify nameServerSet: compared to cloud value if set; otherwise documented as unset
if [[ -n "${WANT_NAME_SERVER_SET}" ]]; then
  mv_expect_jq create "cloud nameServerSet matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.nameServerSet' "${WANT_NAME_SERVER_SET}"
else
  mv_record create "spec.nameServerSet" INFO "${SNAP#"${MV_RUN_DIR}"/}" "unset in fixture (requires account-team provisioned nameServerSet on real GCP)"
fi

CREATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/create-zone.json")"
CREATE_TIME="$(jq -r '.creationTime // empty' "${MV_RUN_DIR}/cloud/create-zone.json")"

# Out-of-band gcloud describe
mv_cli create gcloud-describe-zone -- gcloud dns managed-zones describe "${ZONE_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.json"
mv_expect_jq create "gcloud describes managed zone with correct name" "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.json" \
  '.name' "${ZONE_NAME}"

# Functional checks: verify SOA/NS record sets exist and create a test DNS record
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-records -- gcloud dns record-sets list --zone="${ZONE_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-records.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-records.json"
  HAS_SOA="$(jq -r '[.[]? | select(.type=="SOA")] | length' "${MV_RUN_DIR}/cloud/create-gcloud-list-records.json")"
  HAS_NS="$(jq -r '[.[]? | select(.type=="NS")] | length' "${MV_RUN_DIR}/cloud/create-gcloud-list-records.json")"
  if [[ "${HAS_SOA}" -ge 1 && "${HAS_NS}" -ge 1 ]]; then
    mv_record create "zone automatically contains SOA and NS record sets" PASS cloud/create-gcloud-list-records.json "SOA:${HAS_SOA} NS:${HAS_NS}"
  else
    mv_record create "zone automatically contains SOA and NS record sets" FAIL cloud/create-gcloud-list-records.json "SOA:${HAS_SOA} NS:${HAS_NS}"
  fi

  RECORD_NAME="test.${WANT_DNS_NAME}"
  mv_cli create gcloud-create-record -- gcloud dns record-sets create "${RECORD_NAME}" --zone="${ZONE_NAME}" --type="A" --ttl=300 --rrdatas="10.1.2.3" --project="${GCP_PROJECT_ID}" || true
  mv_cli create gcloud-describe-record -- gcloud dns record-sets describe "${RECORD_NAME}" --zone="${ZONE_NAME}" --type="A" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-record.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-record.json"
  mv_expect_jq create "functional check: created DNS record rrdata matches" "${MV_RUN_DIR}/cloud/create-gcloud-describe-record.json" \
    '.rrdatas[0]' "10.1.2.3"
  mv_cli create gcloud-delete-record -- gcloud dns record-sets delete "${RECORD_NAME}" --zone="${ZONE_NAME}" --type="A" --project="${GCP_PROJECT_ID}" --quiet || true
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DNSManagedZone "${ZONE_K8S}" 300
  SNAP="$(mv_snapshot update DNSManagedZone "${ZONE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  mv_wait_http update zone "${ZONE_URL}" 200

  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-zone.json" '.description' "${WANT_UPD_DESC}"
  fi

  # Verify immutable and unchanged fields remain intact
  mv_expect_jq update "cloud dnsName intact after update" "${MV_RUN_DIR}/cloud/update-zone.json" '.dnsName' "${WANT_DNS_NAME}"
  mv_expect_jq update "cloud visibility intact after update" "${MV_RUN_DIR}/cloud/update-zone.json" '.visibility' "${WANT_VISIBILITY}"
  if [[ -n "${CREATE_ID}" ]]; then
    mv_expect_jq update "cloud zone id intact after update" "${MV_RUN_DIR}/cloud/update-zone.json" '.id' "${CREATE_ID}"
  fi
  if [[ -n "${CREATE_TIME}" ]]; then
    mv_expect_jq update "cloud creationTime intact after update" "${MV_RUN_DIR}/cloud/update-zone.json" '.creationTime' "${CREATE_TIME}"
  fi

  # Out-of-band gcloud describe
  mv_cli update gcloud-describe-zone -- gcloud dns managed-zones describe "${ZONE_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-zone.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-zone.json"
  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "gcloud describes updated zone with new description" "${MV_RUN_DIR}/cloud/update-gcloud-describe-zone.json" \
      '.description' "${WANT_UPD_DESC}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    # Functional check: create a TXT record in the updated zone
    TXT_NAME="update.${WANT_DNS_NAME}"
    mv_cli update gcloud-create-record -- gcloud dns record-sets create "${TXT_NAME}" --zone="${ZONE_NAME}" --type="TXT" --ttl=300 --rrdatas="\"updated-test\"" --project="${GCP_PROJECT_ID}" || true
    mv_cli update gcloud-describe-record -- gcloud dns record-sets describe "${TXT_NAME}" --zone="${ZONE_NAME}" --type="TXT" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-record.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-record.json"
    mv_expect_jq update "functional check: updated zone accepts TXT record" "${MV_RUN_DIR}/cloud/update-gcloud-describe-record.json" \
      '.rrdatas[0]' "\"updated-test\""
    mv_cli update gcloud-delete-record -- gcloud dns record-sets delete "${TXT_NAME}" --zone="${ZONE_NAME}" --type="TXT" --project="${GCP_PROJECT_ID}" --quiet || true
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady DNSManagedZone "${ZONE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DNSManagedZone "${ZONE_K8S}" 300
mv_wait_http delete zone-gone "${ZONE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-records-gone -- gcloud dns record-sets list --zone="${ZONE_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -qi "not found\|notFound\|does not exist" "${MV_RUN_DIR}/cloud/delete-gcloud-list-records-gone.txt"; then
    mv_record delete "functional check: record sets list confirms zone is gone" PASS cloud/delete-gcloud-list-records-gone.txt ""
  else
    mv_record delete "functional check: record sets list confirms zone is gone" FAIL cloud/delete-gcloud-list-records-gone.txt "unexpected output"
  fi
fi

# Audit log check: create,update,delete
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="create,update,delete"
else
  EXPECTED_AUDIT="create,delete"
fi
mv_expect_audit delete audit-zone "managedZones/${ZONE_NAME}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
