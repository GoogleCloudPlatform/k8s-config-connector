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

# Human-style validation of the DatastreamPrivateConnection controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/datastreamprivateconnection/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the datastreamprivateconnection-minimal test fixture)
#   FUNCTIONAL=0     skip functional checks (gcloud list private connections)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datastream/v1alpha1/datastreamprivateconnection/datastreamprivateconnection-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

# Datastream private connection LROs take ~5-7 minutes.
# Wrap waiting functions to emit heartbeat logs every 30s so tool runners do not time out on inactivity.
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}" start last_log json gen ogen ready reason msg elapsed
  start=$(date +%s)
  last_log=${start}
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after $(($(date +%s) - start))s reason=${reason}"
      return 0
    fi
    elapsed=$(($(date +%s) - start))
    if (( $(date +%s) - last_log >= 30 )); then
      mv_log "${phase}: waiting for ${kind}/${name} to be Ready... (${elapsed}s elapsed, ready=${ready:-False}, reason=${reason:-Creating})"
      last_log=$(date +%s)
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    sleep 5
  done
}

mv_delete() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}" start last_log elapsed
  start=$(date +%s)
  last_log=${start}
  mv_kubectl delete "${kind}" "${name}" --wait=false >>"${MV_RUN_DIR}/k8s/${phase}-delete.txt" 2>&1 || true
  mv_trace "kubectl -n ${MV_NAMESPACE} delete ${kind} ${name} --wait=false" "requested" "k8s/${phase}-delete.txt"
  while mv_kubectl get "${kind}" "${name}" >/dev/null 2>&1; do
    elapsed=$(($(date +%s) - start))
    if (( $(date +%s) - last_log >= 30 )); then
      mv_log "${phase}: waiting for ${kind}/${name} to be deleted... (${elapsed}s elapsed)"
      last_log=$(date +%s)
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} removed from k8s" FAIL "k8s/${phase}-delete.txt" "still present after ${timeout}s (finalizer stuck?)"
      return 1
    fi
    sleep 3
  done
  mv_record "${phase}" "${kind}/${name} removed from k8s" PASS "k8s/${phase}-delete.txt" "after $(($(date +%s) - start))s"
}

mv_wait_http() {
  local phase="$1" label="$2" url="$3" want="$4" timeout="${5:-180}" start last_log code elapsed
  start=$(date +%s)
  last_log=${start}
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${url}")"
    [[ "${code}" == "${want}" ]] && break
    elapsed=$(($(date +%s) - start))
    if (( $(date +%s) - last_log >= 30 )); then
      mv_log "${phase}: waiting for HTTP GET ${label} to return ${want}... (${elapsed}s elapsed, got ${code})"
      last_log=$(date +%s)
    fi
    ((elapsed > timeout)) && break
    sleep 5
  done
  mv_expect_http "${phase}" "REST GET ${label} returns ${want}" "${want}" "${code}" "cloud/${phase}-${label}.json"
}

mv_expect_audit() {
  local phase="$1" label="$2" substr="$3" want="$4" timeout="${5:-300}" start last_log got out filter elapsed
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${substr}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  last_log=${start}
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    elapsed=$(($(date +%s) - start))
    if (( $(date +%s) - last_log >= 30 )); then
      mv_log "${phase}: waiting for audit log on ${substr} (want: ${want})... (${elapsed}s elapsed, got: '${got}')"
      last_log=$(date +%s)
    fi
    ((elapsed > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${substr##*/}" "${want}" "${got}" "${out}"
}

mv_init DatastreamPrivateConnection
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

cli_json() {
  local file="$1"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${file}"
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

# Resource identifiers derived from fixture
PC_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"
RESOURCE_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
PC_ID="${RESOURCE_ID:-${PC_K8S}}"

NET_K8S=""
if [[ -n "${DEPS}" ]]; then
  NET_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
fi

PC_URL="https://datastream.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/privateConnections/${PC_ID}"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/privateConnections/${PC_ID}"

NET_URL=""
EXPECTED_VPC_NAME=""
if [[ -n "${NET_K8S}" ]]; then
  NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
  EXPECTED_VPC_NAME="projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get datastreamprivateconnection "${PC_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DatastreamPrivateConnection "${PC_K8S}" 600
    if [[ -n "${NET_K8S}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  if [[ -n "${PC_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-pc GET "${PC_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (privateConnection gone)" PASS cloud/cleanup-leakcheck-pc.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (privateConnection gone)" FAIL cloud/cleanup-leakcheck-pc.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${PC_URL}"
    else
      mv_record cleanup "no leaked GCP resources (privateConnection gone)" FAIL cloud/cleanup-leakcheck-pc.json \
        "HTTP ${code}; clean up manually: gcloud datastream private-connections delete ${PC_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    fi
  fi

  if [[ -n "${NET_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${NET_URL}"
    else
      mv_record cleanup "no leaked GCP resources (network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "HTTP ${code}; clean up manually: gcloud compute networks delete ${NET_K8S} --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup datastream.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_http deps network "${NET_URL}" 200 120
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DatastreamPrivateConnection "${PC_K8S}" 600
SNAP="$(mv_snapshot create DatastreamPrivateConnection "${PC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "status.externalRef matches expected" "${SNAP}" ".status.externalRef" "${EXPECTED_NAME}"

mv_wait_http create privateconnection "${PC_URL}" 200 120
REST_FILE="${MV_RUN_DIR}/cloud/create-privateconnection.json"

mv_expect_jq create "name matches expected" "${REST_FILE}" ".name" "${EXPECTED_NAME}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "displayName matches spec" "${REST_FILE}" ".displayName" "${WANT_DISPLAY_NAME}"
fi

WANT_SUBNET="$(jq -r '.spec.vpcPeeringConfig.subnet // empty' "${SNAP}")"
if [[ -n "${WANT_SUBNET}" ]]; then
  mv_expect_jq create "vpcPeeringConfig.subnet matches spec" "${REST_FILE}" ".vpcPeeringConfig.subnet" "${WANT_SUBNET}"
fi

if [[ -n "${EXPECTED_VPC_NAME}" ]]; then
  mv_expect_jq create "vpcPeeringConfig.vpc matches expected" "${REST_FILE}" ".vpcPeeringConfig.vpc" "${EXPECTED_VPC_NAME}"
fi

# Check labels if specified in spec
WANT_LABELS="$(jq -r '.spec.labels // empty' "${SNAP}")"
if [[ -n "${WANT_LABELS}" && "${WANT_LABELS}" != "null" ]]; then
  for k in $(jq -r '.spec.labels // {} | keys[]' "${SNAP}"); do
    val="$(jq -r --arg k "${k}" '.spec.labels[$k]' "${SNAP}")"
    mv_expect_jq create "labels.${k} matches spec" "${REST_FILE}" ".labels[\"${k}\"]" "${val}"
  done
fi

mv_expect_jq create "state is CREATED" "${REST_FILE}" ".state" "CREATED"

# gcloud CLI describe check
mv_cli create gcloud-describe -- gcloud datastream private-connections describe "${PC_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" >"${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ".name" "${EXPECTED_NAME}"
mv_expect_jq create "gcloud describe state is CREATED" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ".state" "CREATED"

# Functional check: gcloud list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud datastream private-connections list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  HAS_PC="$(cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" | jq -r --arg name "${EXPECTED_NAME}" '[.[] | select(.name==$name)] | length')"
  mv_expect_eq create "gcloud list includes private connection" "1" "${HAS_PC}" "cloud/create-gcloud-list.txt"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DatastreamPrivateConnection "${PC_K8S}" 600
  mv_rest update privateconnection GET "${PC_URL}"
else
  # Re-apply create manifest to verify steady re-reconciliation (exercises controller's Update() without false diffs)
  mv_apply update "${CREATE}"
  mv_wait_ready update DatastreamPrivateConnection "${PC_K8S}" 300
  mv_rest update privateconnection GET "${PC_URL}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
mv_snapshot steady DatastreamPrivateConnection "${PC_K8S}" >/dev/null
STEADY_JSON="$(mv_kubectl get DatastreamPrivateConnection "${PC_K8S}" -o json)"
STEADY_GEN="$(echo "${STEADY_JSON}" | jq -r '.metadata.generation // empty')"
STEADY_OGEN="$(echo "${STEADY_JSON}" | jq -r '.status.observedGeneration // empty')"
STEADY_READY="$(echo "${STEADY_JSON}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"

if [[ "${STEADY_READY}" == "True" && "${STEADY_GEN}" == "${STEADY_OGEN}" ]]; then
  mv_record steady "DatastreamPrivateConnection remains Ready (no flapping)" PASS "k8s/steady-datastreamprivateconnection-${PC_K8S}.json" "gen=${STEADY_GEN}"
else
  mv_record steady "DatastreamPrivateConnection remains Ready (no flapping)" FAIL "k8s/steady-datastreamprivateconnection-${PC_K8S}.json" "ready=${STEADY_READY} gen=${STEADY_GEN} ogen=${STEADY_OGEN}"
fi

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DatastreamPrivateConnection "${PC_K8S}" 600
mv_wait_http delete leakcheck-pc "${PC_URL}" 404 180

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud datastream private-connections list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  GONE_PC="$(cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" | jq -r --arg name "${EXPECTED_NAME}" '[.[] | select(.name==$name)] | length')"
  mv_expect_eq delete "gcloud list shows private connection is gone" "0" "${GONE_PC}" "cloud/delete-gcloud-list.txt"
fi

mv_expect_audit delete audit-pc "privateConnections/${PC_ID}" "CreatePrivateConnection,DeletePrivateConnection" 300

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network "${NET_URL}" 404 180
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
