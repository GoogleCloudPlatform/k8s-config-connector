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

# Human-style validation of the ManagedKafkaSchemaRegistry controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/managedkafkaschemaregistry/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/schemaregistry)
#   FUNCTIONAL=0     skip functional checks (listing schema registries via gcloud and REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/managedkafka/v1alpha1/managedkafkaschemaregistry/managedkafkaschemaregistry-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/schemaregistry"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ManagedKafkaSchemaRegistry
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

# Resource identifiers derived from fixture
REGISTRY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
REGISTRY_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
REGISTRY_ID="${REGISTRY_ID:-${REGISTRY_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

REGISTRY_BASE="https://managedkafka.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
REGISTRY_URL="${REGISTRY_BASE}/schemaRegistries/${REGISTRY_ID}"
REGISTRY_LIST_URL="${REGISTRY_BASE}/schemaRegistries"
EXPECTED_CLOUD_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/schemaRegistries/${REGISTRY_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Describing /d' "${src}" >"${dst}"
}

# Audit log check: for CreateSchemaRegistry, protoPayload.resourceName is the parent
# location (projects/.../locations/us-central1), while the schemaRegistry ID is in
# protoPayload.response.name. For DeleteSchemaRegistry, protoPayload.resourceName is the
# full schemaRegistry name. Searching for "${registry_id}" catches both calls.
expect_schemaregistry_audit() {
  local phase="$1" label="$2" registry_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"managedkafka.googleapis.com\" AND \"${registry_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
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
  mv_expect_eq "${phase}" "audit log write calls on ${registry_id}" "${want}" "${got}" "${out}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get managedkafkaschemaregistry "${REGISTRY_K8S}" >/dev/null 2>&1 && mv_delete cleanup ManagedKafkaSchemaRegistry "${REGISTRY_K8S}" 300
  fi
  local code
  code="$(mv_rest cleanup leakcheck-schemaregistry GET "${REGISTRY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (schemaRegistry gone)" PASS cloud/cleanup-leakcheck-schemaregistry.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (schemaRegistry gone)" FAIL cloud/cleanup-leakcheck-schemaregistry.json \
      "could not verify (HTTP ${code}); check manually: gcloud beta managed-kafka schema-registries describe ${REGISTRY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (schemaRegistry gone)" FAIL cloud/cleanup-leakcheck-schemaregistry.json \
      "HTTP ${code}; clean up manually: gcloud beta managed-kafka schema-registries delete ${REGISTRY_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ManagedKafkaSchemaRegistry "${REGISTRY_K8S}" 300
SNAP="$(mv_snapshot create ManagedKafkaSchemaRegistry "${REGISTRY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_PROJECT="$(jq -r '.spec.projectRef.external // empty' "${SNAP}")"

mv_wait_http create schemaregistry "${REGISTRY_URL}" 200
mv_expect_jq create "cloud schemaRegistry name matches expected ID" "${MV_RUN_DIR}/cloud/create-schemaregistry.json" '.name' "${EXPECTED_CLOUD_NAME}"

EXPECTED_DEFAULT_CONTEXT="${EXPECTED_CLOUD_NAME}/contexts/."
mv_expect_jq create "cloud schemaRegistry default context exists" "${MV_RUN_DIR}/cloud/create-schemaregistry.json" '.contexts[0]' "${EXPECTED_DEFAULT_CONTEXT}"
mv_expect_jq create "k8s observedState contexts matches cloud contexts" "${SNAP}" '.status.observedState.contexts[0]' "${EXPECTED_DEFAULT_CONTEXT}"

mv_cli create gcloud-describe -- gcloud beta managed-kafka schema-registries describe "${REGISTRY_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json --verbosity=warning
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.schema_registry.name' "${EXPECTED_CLOUD_NAME}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud beta managed-kafka schema-registries list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json --verbosity=warning
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_CLOUD_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created schema-registry" PASS cloud/create-gcloud-list.json "found ${REGISTRY_ID} in list"
  else
    mv_record create "gcloud list contains created schema-registry" FAIL cloud/create-gcloud-list.json "schema-registry ${REGISTRY_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create list-schemaregistries GET "${REGISTRY_LIST_URL}")"
  mv_expect_http create "REST GET list-schemaregistries returns 200" 200 "${LIST_CODE}" "cloud/create-list-schemaregistries.json"
  if jq -e --arg name "${EXPECTED_CLOUD_NAME}" '[.schemaRegistries[]? | select(.name == $name)] | length > 0' \
    "${MV_RUN_DIR}/cloud/create-list-schemaregistries.json" >/dev/null 2>&1; then
    mv_record create "REST list contains created schema-registry" PASS cloud/create-list-schemaregistries.json "found ${REGISTRY_ID} in REST list"
  else
    mv_record create "REST list contains created schema-registry" FAIL cloud/create-list-schemaregistries.json "schema-registry ${REGISTRY_ID} not found in REST list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update ManagedKafkaSchemaRegistry "${REGISTRY_K8S}" 300
  SNAP_UP="$(mv_snapshot update ManagedKafkaSchemaRegistry "${REGISTRY_K8S}")"
  mv_wait_http update schemaregistry "${REGISTRY_URL}" 200
  mv_record update "immutable resource" INFO "${SNAP_UP#"${MV_RUN_DIR}"/}" "ManagedKafkaSchemaRegistry has no mutable spec fields in GCP; update reconciled without changes"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; ManagedKafkaSchemaRegistry has no mutable spec fields"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ManagedKafkaSchemaRegistry "${REGISTRY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ManagedKafkaSchemaRegistry "${REGISTRY_K8S}" 300
mv_wait_http delete schemaregistry-gone "${REGISTRY_URL}" 404
expect_schemaregistry_audit delete audit-schemaregistry "${REGISTRY_ID}" "CreateSchemaRegistry,DeleteSchemaRegistry" 240

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud beta managed-kafka schema-registries list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json --verbosity=warning
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_CLOUD_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "gcloud list no longer contains deleted schema-registry" FAIL cloud/delete-gcloud-list.txt "still found in list output"
  else
    mv_record delete "gcloud list no longer contains deleted schema-registry" PASS cloud/delete-gcloud-list.txt ""
  fi

  LIST_DEL_CODE="$(mv_rest delete list-schemaregistries GET "${REGISTRY_LIST_URL}")"
  mv_expect_http delete "REST GET list-schemaregistries returns 200 after delete" 200 "${LIST_DEL_CODE}" "cloud/delete-list-schemaregistries.json"
  if jq -e --arg name "${EXPECTED_CLOUD_NAME}" '[.schemaRegistries[]? | select(.name == $name)] | length > 0' \
    "${MV_RUN_DIR}/cloud/delete-list-schemaregistries.json" >/dev/null 2>&1; then
    mv_record delete "REST list no longer contains deleted schema-registry" FAIL cloud/delete-list-schemaregistries.json "still found in REST list"
  else
    mv_record delete "REST list no longer contains deleted schema-registry" PASS cloud/delete-list-schemaregistries.json ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
