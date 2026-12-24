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

# Human-style validation of the NetworkServicesEndpointPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networkservicesendpointpolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: networkservicesendpointpolicy test fixture)
#   FUNCTIONAL=1     run functional check (verify list/describe via gcloud CLI)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networkservices/v1beta1/networkservicesendpointpolicy"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkServicesEndpointPolicy
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if 'annotations:' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
with open(sys.argv[1], 'w') as f:
    f.write(content)
" "${manifest}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ensure_direct_reconciler "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  ensure_direct_reconciler "${UPDATE}"
fi

POLICY_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
RESOURCE_ID="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID', ''))")"
POLICY_ID="${RESOURCE_ID:-${POLICY_K8S}}"
LOCATION="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location', 'global'))")"
LOCATION="${LOCATION:-global}"

POLICY_URL="https://networkservices.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/endpointPolicies/${POLICY_ID}"
EXPECTED_POLICY_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/endpointPolicies/${POLICY_ID}"

AUTHZ_K8S=""
SERVER_TLS_K8S=""
CLIENT_TLS_K8S=""

if [[ -n "${DEPS}" ]]; then
  AUTHZ_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='NetworkSecurityAuthorizationPolicy']; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  SERVER_TLS_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='NetworkSecurityServerTLSPolicy']; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
  CLIENT_TLS_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind')=='NetworkSecurityClientTLSPolicy']; print(docs[0]['metadata']['name'] if docs else '')" 2>/dev/null || true)"
fi

AUTHZ_POLICY_URL="https://networksecurity.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/global/authorizationPolicies/${AUTHZ_K8S}"
SERVER_TLS_POLICY_URL="https://networksecurity.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/global/serverTlsPolicies/${SERVER_TLS_K8S}"
CLIENT_TLS_POLICY_URL="https://networksecurity.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/global/clientTlsPolicies/${CLIENT_TLS_K8S}"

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
    if mv_kubectl get networkservicesendpointpolicy "${POLICY_K8S}" >/dev/null 2>&1; then
      mv_delete cleanup NetworkServicesEndpointPolicy "${POLICY_K8S}" 300
      mv_wait_http cleanup endpointpolicy-gone "${POLICY_URL}" 404
    fi
    if [[ -n "${CLIENT_TLS_K8S}" ]]; then
      mv_kubectl get networksecurityclienttlspolicy "${CLIENT_TLS_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityClientTLSPolicy "${CLIENT_TLS_K8S}" 300
    fi
    if [[ -n "${SERVER_TLS_K8S}" ]]; then
      mv_kubectl get networksecurityservertlspolicy "${SERVER_TLS_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityServerTLSPolicy "${SERVER_TLS_K8S}" 300
    fi
    if [[ -n "${AUTHZ_K8S}" ]]; then
      mv_kubectl get networksecurityauthorizationpolicy "${AUTHZ_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityAuthorizationPolicy "${AUTHZ_K8S}" 300
    fi
  fi

  # Leak checks via REST
  local code
  code="$(mv_rest cleanup leakcheck-endpointpolicy GET "${POLICY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (endpointPolicy gone)" PASS cloud/cleanup-leakcheck-endpointpolicy.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (endpointPolicy gone)" FAIL cloud/cleanup-leakcheck-endpointpolicy.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-services endpoint-policies describe ${POLICY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (endpointPolicy gone)" FAIL cloud/cleanup-leakcheck-endpointpolicy.json \
      "HTTP ${code}; clean up manually: gcloud network-services endpoint-policies delete ${POLICY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${CLIENT_TLS_K8S}" ]]; then
    local code_ctls
    code_ctls="$(mv_rest cleanup leakcheck-clienttlspolicy GET "${CLIENT_TLS_POLICY_URL}")"
    if [[ "${code_ctls}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (clientTLSPolicy gone)" PASS cloud/cleanup-leakcheck-clienttlspolicy.json "HTTP 404"
    elif [[ "${code_ctls}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (clientTLSPolicy gone)" FAIL cloud/cleanup-leakcheck-clienttlspolicy.json \
        "could not verify (HTTP ${code_ctls})"
    else
      mv_record cleanup "no leaked GCP resources (clientTLSPolicy gone)" FAIL cloud/cleanup-leakcheck-clienttlspolicy.json \
        "HTTP ${code_ctls}; clean up manually: gcloud network-security client-tls-policies delete ${CLIENT_TLS_K8S} --location=global --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${SERVER_TLS_K8S}" ]]; then
    local code_stls
    code_stls="$(mv_rest cleanup leakcheck-servertlspolicy GET "${SERVER_TLS_POLICY_URL}")"
    if [[ "${code_stls}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (serverTLSPolicy gone)" PASS cloud/cleanup-leakcheck-servertlspolicy.json "HTTP 404"
    elif [[ "${code_stls}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (serverTLSPolicy gone)" FAIL cloud/cleanup-leakcheck-servertlspolicy.json \
        "could not verify (HTTP ${code_stls})"
    else
      mv_record cleanup "no leaked GCP resources (serverTLSPolicy gone)" FAIL cloud/cleanup-leakcheck-servertlspolicy.json \
        "HTTP ${code_stls}; clean up manually: gcloud network-security server-tls-policies delete ${SERVER_TLS_K8S} --location=global --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${AUTHZ_K8S}" ]]; then
    local code_authz
    code_authz="$(mv_rest cleanup leakcheck-authzpolicy GET "${AUTHZ_POLICY_URL}")"
    if [[ "${code_authz}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (authorizationPolicy gone)" PASS cloud/cleanup-leakcheck-authzpolicy.json "HTTP 404"
    elif [[ "${code_authz}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (authorizationPolicy gone)" FAIL cloud/cleanup-leakcheck-authzpolicy.json \
        "could not verify (HTTP ${code_authz})"
    else
      mv_record cleanup "no leaked GCP resources (authorizationPolicy gone)" FAIL cloud/cleanup-leakcheck-authzpolicy.json \
        "HTTP ${code_authz}; clean up manually: gcloud network-security authorization-policies delete ${AUTHZ_K8S} --location=global --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup \
  networkservices.googleapis.com \
  networksecurity.googleapis.com \
  logging.googleapis.com

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  [[ -n "${AUTHZ_K8S}" ]] && mv_wait_ready deps NetworkSecurityAuthorizationPolicy "${AUTHZ_K8S}" 300
  [[ -n "${SERVER_TLS_K8S}" ]] && mv_wait_ready deps NetworkSecurityServerTLSPolicy "${SERVER_TLS_K8S}" 300
  [[ -n "${CLIENT_TLS_K8S}" ]] && mv_wait_ready deps NetworkSecurityClientTLSPolicy "${CLIENT_TLS_K8S}" 300

  [[ -n "${AUTHZ_K8S}" ]] && mv_wait_http deps authzpolicy "${AUTHZ_POLICY_URL}" 200
  [[ -n "${SERVER_TLS_K8S}" ]] && mv_wait_http deps servertlspolicy "${SERVER_TLS_POLICY_URL}" 200
  [[ -n "${CLIENT_TLS_K8S}" ]] && mv_wait_http deps clienttlspolicy "${CLIENT_TLS_POLICY_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkServicesEndpointPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot create NetworkServicesEndpointPolicy "${POLICY_K8S}")"
mv_record create "status.conditions" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
  "$(jq -c '.status.conditions // []' "${SNAP}")"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_AUTHZ="$(jq -r '.spec.authorizationPolicyRef.name // .spec.authorizationPolicyRef.external // empty' "${SNAP}")"
WANT_SERVER_TLS="$(jq -r '.spec.serverTlsPolicyRef.name // .spec.serverTlsPolicyRef.external // empty' "${SNAP}")"
WANT_CLIENT_TLS="$(jq -r '.spec.clientTlsPolicyRef.name // .spec.clientTlsPolicyRef.external // empty' "${SNAP}")"
WANT_CRITERIA="$(jq -r '.spec.endpointMatcher.metadataLabelMatcher.metadataLabelMatchCriteria // empty' "${SNAP}")"
WANT_METADATA_LABELS="$(jq -c '[.spec.endpointMatcher.metadataLabelMatcher.metadataLabels[]?] | sort_by(.labelName)' "${SNAP}")"
WANT_PORTS="$(jq -c '[.spec.trafficPortSelector.ports[]?] | sort' "${SNAP}")"

mv_wait_http create endpointpolicy "${POLICY_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-endpointpolicy.json" '.name' "${EXPECTED_POLICY_NAME}"

if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-endpointpolicy.json" '.description' "${WANT_DESC}"
fi

if [[ -n "${WANT_TYPE}" ]]; then
  GOT_TYPE="$(jq -r 'if .type == "SIDECAR_PROXY" or .type == 1 then "SIDECAR_PROXY" elif .type == "GRPC_SERVER" or .type == 2 then "GRPC_SERVER" else (.type | tostring) end' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  mv_expect_eq create "cloud type matches spec" "${WANT_TYPE}" "${GOT_TYPE}" cloud/create-endpointpolicy.json
fi

if [[ -n "${WANT_AUTHZ}" ]]; then
  GOT_AUTHZ="$(jq -r '.authorizationPolicy // empty' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  if [[ "${GOT_AUTHZ}" == *"${WANT_AUTHZ}"* ]]; then
    mv_record create "cloud authorizationPolicy matches spec" PASS cloud/create-endpointpolicy.json "${GOT_AUTHZ}"
  else
    mv_record create "cloud authorizationPolicy matches spec" FAIL cloud/create-endpointpolicy.json "want containing ${WANT_AUTHZ}, got ${GOT_AUTHZ}"
  fi
fi

if [[ -n "${WANT_SERVER_TLS}" ]]; then
  GOT_SERVER_TLS="$(jq -r '.serverTlsPolicy // empty' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  if [[ "${GOT_SERVER_TLS}" == *"${WANT_SERVER_TLS}"* ]]; then
    mv_record create "cloud serverTlsPolicy matches spec" PASS cloud/create-endpointpolicy.json "${GOT_SERVER_TLS}"
  else
    mv_record create "cloud serverTlsPolicy matches spec" FAIL cloud/create-endpointpolicy.json "want containing ${WANT_SERVER_TLS}, got ${GOT_SERVER_TLS}"
  fi
fi

if [[ -n "${WANT_CLIENT_TLS}" ]]; then
  GOT_CLIENT_TLS="$(jq -r '.clientTlsPolicy // empty' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  if [[ "${GOT_CLIENT_TLS}" == *"${WANT_CLIENT_TLS}"* ]]; then
    mv_record create "cloud clientTlsPolicy matches spec" PASS cloud/create-endpointpolicy.json "${GOT_CLIENT_TLS}"
  else
    mv_record create "cloud clientTlsPolicy matches spec" FAIL cloud/create-endpointpolicy.json "want containing ${WANT_CLIENT_TLS}, got ${GOT_CLIENT_TLS}"
  fi
fi

if [[ -n "${WANT_CRITERIA}" ]]; then
  GOT_CRITERIA="$(jq -r 'if .endpointMatcher.metadataLabelMatcher.metadataLabelMatchCriteria == "MATCH_ANY" or .endpointMatcher.metadataLabelMatcher.metadataLabelMatchCriteria == 1 then "MATCH_ANY" elif .endpointMatcher.metadataLabelMatcher.metadataLabelMatchCriteria == "MATCH_ALL" or .endpointMatcher.metadataLabelMatcher.metadataLabelMatchCriteria == 2 then "MATCH_ALL" else (.endpointMatcher.metadataLabelMatcher.metadataLabelMatchCriteria | tostring) end' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  mv_expect_eq create "cloud metadataLabelMatchCriteria matches spec" "${WANT_CRITERIA}" "${GOT_CRITERIA}" cloud/create-endpointpolicy.json
fi

if [[ "${WANT_METADATA_LABELS}" != "[]" ]]; then
  GOT_METADATA_LABELS="$(jq -c '[.endpointMatcher.metadataLabelMatcher.metadataLabels[]?] | sort_by(.labelName)' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  mv_expect_eq create "cloud metadataLabels match spec" "${WANT_METADATA_LABELS}" "${GOT_METADATA_LABELS}" cloud/create-endpointpolicy.json
fi

if [[ "${WANT_PORTS}" != "[]" ]]; then
  GOT_PORTS="$(jq -c '[.trafficPortSelector.ports[]?] | sort' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  mv_expect_eq create "cloud trafficPortSelector ports match spec" "${WANT_PORTS}" "${GOT_PORTS}" cloud/create-endpointpolicy.json
fi

# Verify user labels applied
GOT_LABEL="$(jq -r '.labels["key-one"] // empty' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
mv_expect_eq create "cloud label key-one matches spec" "value-one" "${GOT_LABEL}" cloud/create-endpointpolicy.json

# Out-of-band gcloud describe
mv_cli create gcloud-describe-endpointpolicy -- gcloud network-services endpoint-policies describe "${POLICY_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-endpointpolicies -- gcloud network-services endpoint-policies list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  LIST_JSON="${MV_RUN_DIR}/cloud/create-gcloud-list-clean.json"
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-endpointpolicies.txt" "${LIST_JSON}"
  FOUND_EP="$(jq -r --arg name "${EXPECTED_POLICY_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${LIST_JSON}")"
  mv_expect_eq create "endpoint policy listed via gcloud" "${EXPECTED_POLICY_NAME}" "${FOUND_EP}" cloud/create-gcloud-list-clean.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkServicesEndpointPolicy "${POLICY_K8S}" 300
  SNAP="$(mv_snapshot update NetworkServicesEndpointPolicy "${POLICY_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPD_METADATA_LABELS="$(jq -c '[.spec.endpointMatcher.metadataLabelMatcher.metadataLabels[]?] | sort_by(.labelName)' "${SNAP}")"
  WANT_UPD_PORTS="$(jq -c '[.spec.trafficPortSelector.ports[]?] | sort' "${SNAP}")"

  mv_wait_http update endpointpolicy "${POLICY_URL}" 200

  # Check changed mutable fields
  if [[ "${WANT_UPD_METADATA_LABELS}" != "[]" ]]; then
    GOT_UPD_METADATA_LABELS="$(jq -c '[.endpointMatcher.metadataLabelMatcher.metadataLabels[]?] | sort_by(.labelName)' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
    mv_expect_eq update "cloud metadataLabels updated to new spec" "${WANT_UPD_METADATA_LABELS}" "${GOT_UPD_METADATA_LABELS}" cloud/update-endpointpolicy.json
  fi

  if [[ "${WANT_UPD_PORTS}" != "[]" ]]; then
    GOT_UPD_PORTS="$(jq -c '[.trafficPortSelector.ports[]?] | sort' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
    mv_expect_eq update "cloud trafficPortSelector ports updated to new spec" "${WANT_UPD_PORTS}" "${GOT_UPD_PORTS}" cloud/update-endpointpolicy.json
  fi

  # Check unchanged fields remain intact after update
  if [[ -n "${WANT_DESC}" ]]; then
    mv_expect_jq update "cloud description intact after update" "${MV_RUN_DIR}/cloud/update-endpointpolicy.json" '.description' "${WANT_DESC}"
  fi
  if [[ -n "${WANT_TYPE}" ]]; then
    GOT_UPD_TYPE="$(jq -r 'if .type == "SIDECAR_PROXY" or .type == 1 then "SIDECAR_PROXY" elif .type == "GRPC_SERVER" or .type == 2 then "GRPC_SERVER" else (.type | tostring) end' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
    mv_expect_eq update "cloud type intact after update" "${WANT_TYPE}" "${GOT_UPD_TYPE}" cloud/update-endpointpolicy.json
  fi
  if [[ -n "${WANT_AUTHZ}" ]]; then
    GOT_UPD_AUTHZ="$(jq -r '.authorizationPolicy // empty' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
    if [[ "${GOT_UPD_AUTHZ}" == *"${WANT_AUTHZ}"* ]]; then
      mv_record update "cloud authorizationPolicy intact after update" PASS cloud/update-endpointpolicy.json "${GOT_UPD_AUTHZ}"
    else
      mv_record update "cloud authorizationPolicy intact after update" FAIL cloud/update-endpointpolicy.json "want containing ${WANT_AUTHZ}, got ${GOT_UPD_AUTHZ}"
    fi
  fi
  if [[ -n "${WANT_SERVER_TLS}" ]]; then
    GOT_UPD_SERVER_TLS="$(jq -r '.serverTlsPolicy // empty' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
    if [[ "${GOT_UPD_SERVER_TLS}" == *"${WANT_SERVER_TLS}"* ]]; then
      mv_record update "cloud serverTlsPolicy intact after update" PASS cloud/update-endpointpolicy.json "${GOT_UPD_SERVER_TLS}"
    else
      mv_record update "cloud serverTlsPolicy intact after update" FAIL cloud/update-endpointpolicy.json "want containing ${WANT_SERVER_TLS}, got ${GOT_UPD_SERVER_TLS}"
    fi
  fi
  if [[ -n "${WANT_CLIENT_TLS}" ]]; then
    GOT_UPD_CLIENT_TLS="$(jq -r '.clientTlsPolicy // empty' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
    if [[ "${GOT_UPD_CLIENT_TLS}" == *"${WANT_CLIENT_TLS}"* ]]; then
      mv_record update "cloud clientTlsPolicy intact after update" PASS cloud/update-endpointpolicy.json "${GOT_UPD_CLIENT_TLS}"
    else
      mv_record update "cloud clientTlsPolicy intact after update" FAIL cloud/update-endpointpolicy.json "want containing ${WANT_CLIENT_TLS}, got ${GOT_UPD_CLIENT_TLS}"
    fi
  fi

  CREATE_TIME_BEFORE="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-endpointpolicy.json")"
  CREATE_TIME_AFTER="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-endpointpolicy.json")"
  mv_expect_eq update "createTime unchanged (in-place update)" "${CREATE_TIME_BEFORE}" "${CREATE_TIME_AFTER}" cloud/update-endpointpolicy.json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkServicesEndpointPolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkServicesEndpointPolicy "${POLICY_K8S}" 300
mv_wait_http delete endpointpolicy-gone "${POLICY_URL}" 404

# Cloud Audit Logs check: Create, Update, Delete
mv_expect_audit delete audit-endpointpolicy "endpointPolicies/${POLICY_ID}" \
  "CreateEndpointPolicy,UpdateEndpointPolicy,DeleteEndpointPolicy"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-endpointpolicies -- gcloud network-services endpoint-policies list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  LIST_DEL_JSON="${MV_RUN_DIR}/cloud/delete-gcloud-list-clean.json"
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-endpointpolicies.txt" "${LIST_DEL_JSON}"
  STILL_FOUND="$(jq -r --arg name "${EXPECTED_POLICY_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${LIST_DEL_JSON}")"
  mv_expect_eq delete "endpoint policy no longer listed via gcloud" "" "${STILL_FOUND}" cloud/delete-gcloud-list-clean.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CLIENT_TLS_K8S}" ]]; then
  mv_delete teardown NetworkSecurityClientTLSPolicy "${CLIENT_TLS_K8S}" 300
  mv_wait_http teardown clienttlspolicy-gone "${CLIENT_TLS_POLICY_URL}" 404
fi
if [[ -n "${SERVER_TLS_K8S}" ]]; then
  mv_delete teardown NetworkSecurityServerTLSPolicy "${SERVER_TLS_K8S}" 300
  mv_wait_http teardown servertlspolicy-gone "${SERVER_TLS_POLICY_URL}" 404
fi
if [[ -n "${AUTHZ_K8S}" ]]; then
  mv_delete teardown NetworkSecurityAuthorizationPolicy "${AUTHZ_K8S}" 300
  mv_wait_http teardown authzpolicy-gone "${AUTHZ_POLICY_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
