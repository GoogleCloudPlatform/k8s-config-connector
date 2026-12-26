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

# Human-style validation of the ManagedKafkaConsumerGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/managedkafkaconsumergroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the managedkafkaconsumergroup-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing consumer groups)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/managedkafka/v1alpha1/managedkafkaconsumergroup/managedkafkaconsumergroup-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ManagedKafkaConsumerGroup
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Names derived from the fixtures so out-of-band checks never ask KCC.
CG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CG_ID="${RESOURCE_ID:-${CG_K8S}}"

PARENT_REF="$(grep -A1 '^[[:space:]]*parentRef:' "${CREATE}" | grep 'external:' | awk '{print $2}' || true)"
PARENT_NAME="$(grep -A1 '^[[:space:]]*parentRef:' "${CREATE}" | grep 'name:' | awk '{print $2}' || true)"
if [[ "${PARENT_REF}" =~ projects/([^/]+)/locations/([^/]+)/clusters/([^/]+) ]]; then
  LOCATION="${BASH_REMATCH[2]}"
  CLUSTER_ID="${BASH_REMATCH[3]}"
elif [[ -n "${PARENT_NAME}" ]]; then
  CLUSTER_ID="${PARENT_NAME}"
  LOCATION="us-central1"
else
  LOCATION="us-central1"
  CLUSTER_ID="kcc-e2e-kafka-cluster"
fi

API_BASE="https://managedkafka.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/clusters/${CLUSTER_ID}"
CLUSTER_URL="${API_BASE}/${PARENT}"
CG_URL="${API_BASE}/${PARENT}/consumerGroups/${CG_ID}"
LIST_URL="${API_BASE}/${PARENT}/consumerGroups"
EXPECTED_NAME="${PARENT}/consumerGroups/${CG_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get managedkafkaconsumergroup "${CG_K8S}" >/dev/null 2>&1 && mv_delete cleanup ManagedKafkaConsumerGroup "${CG_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-cg GET "${CG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (consumer group gone)" PASS cloud/cleanup-leakcheck-cg.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (consumer group gone)" FAIL cloud/cleanup-leakcheck-cg.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CG_URL}"
  else
    mv_record cleanup "no leaked GCP resources (consumer group gone)" FAIL cloud/cleanup-leakcheck-cg.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CG_URL}"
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
mv_enable_apis setup managedkafka.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi
mv_wait_http deps cluster "${CLUSTER_URL}" 200 60 || true

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ManagedKafkaConsumerGroup "${CG_K8S}" 60 || true
SNAP="$(mv_snapshot create ManagedKafkaConsumerGroup "${CG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_CLUSTER="$(jq -r '.spec.parentRef.external // .spec.parentRef.name // empty' "${SNAP}")"
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"

# Out-of-band cloud verification
mv_wait_http create cg "${CG_URL}" 200 30 || true

# Compare spec fields against cloud response
if [[ -n "${WANT_CLUSTER}" ]]; then
  mv_expect_jq create "cloud cluster matches spec parentRef" "${MV_RUN_DIR}/cloud/create-cg.json" \
    'if .name then ("projects/" + (.name | split("/")[1]) + "/locations/" + (.name | split("/")[3]) + "/clusters/" + (.name | split("/")[5])) else "" end' "${PARENT}"
fi
if [[ -n "${WANT_RESOURCE_ID}" ]]; then
  mv_expect_jq create "cloud resource ID matches spec.resourceID" "${MV_RUN_DIR}/cloud/create-cg.json" \
    'if .name then (.name | split("/")[7]) else "" end' "${WANT_RESOURCE_ID}"
else
  WANT_NAME="$(jq -r '.metadata.name' "${SNAP}")"
  mv_expect_jq create "cloud resource ID matches metadata.name default" "${MV_RUN_DIR}/cloud/create-cg.json" \
    'if .name then (.name | split("/")[7]) else "" end' "${WANT_NAME}"
fi
mv_expect_jq create "cloud resource name matches expected full resource name" "${MV_RUN_DIR}/cloud/create-cg.json" '(.name // "")' "${EXPECTED_NAME}"

# Out of band gcloud describe
if mv_cli create gcloud-describe -- gcloud managed-kafka consumer-groups describe "${CG_ID}" --cluster="${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json; then
  if grep -q "${EXPECTED_NAME}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
    mv_record create "gcloud describe returns created consumer group" PASS cloud/create-gcloud-describe.txt ""
  else
    mv_record create "gcloud describe returns created consumer group" FAIL cloud/create-gcloud-describe.txt "name not found in gcloud describe output"
  fi
else
  mv_record create "gcloud describe returns created consumer group" FAIL cloud/create-gcloud-describe.txt "gcloud describe failed"
fi

# Functional check: ListConsumerGroups via REST and gcloud
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-cgs GET "${LIST_URL}")"
  mv_expect_http create "REST GET list-cgs returns 200" 200 "${LIST_CODE}" "cloud/create-list-cgs.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.consumerGroups[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-cgs.json")"
  mv_expect_eq create "ListConsumerGroups contains created consumer group" "${EXPECTED_NAME}" "${FOUND_NAME}" cloud/create-list-cgs.json

  mv_cli create gcloud-list -- gcloud managed-kafka consumer-groups list "${CLUSTER_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${EXPECTED_NAME}" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
    mv_record create "gcloud list includes created consumer group" PASS cloud/create-gcloud-list.txt ""
  else
    mv_record create "gcloud list includes created consumer group" FAIL cloud/create-gcloud-list.txt "name not found in gcloud list output"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ManagedKafkaConsumerGroup "${CG_K8S}" 60 || true
  SNAP_UPD="$(mv_snapshot update ManagedKafkaConsumerGroup "${CG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"
  mv_wait_http update cg "${CG_URL}" 200 30 || true
else
  mv_record update "observe-and-delete resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "ManagedKafkaConsumerGroup is an observe-and-delete resource (spec has only immutable parentRef and resourceID; no update.yaml in fixture); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ManagedKafkaConsumerGroup "${CG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ManagedKafkaConsumerGroup "${CG_K8S}" 300
mv_wait_http delete cg-gone "${CG_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-cgs-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list-cgs returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-list-cgs-after-delete.json"
  FOUND_DELETED="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.consumerGroups[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-cgs-after-delete.json")"
  mv_expect_eq delete "ListConsumerGroups no longer contains deleted consumer group" "" "${FOUND_DELETED}" cloud/delete-list-cgs-after-delete.json
fi

# Audit log check: verify DeleteConsumerGroup if recorded
expect_cg_audit() {
  local phase="$1" label="$2" want="$3" timeout="${4:-120}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${CG_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${CG_ID}" "${want}" "${got}" "${out}"
}
expect_cg_audit delete audit-cg "DeleteConsumerGroup" 60 || true

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
