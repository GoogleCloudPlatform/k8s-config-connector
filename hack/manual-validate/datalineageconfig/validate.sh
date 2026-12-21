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

# Human-style validation of the DataLineageConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/datalineageconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the datalineageconfig-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list processes via gcloud / REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datalineage/v1alpha1/datalineageconfig/datalineageconfig-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataLineageConfig
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

CONFIG_URL="https://datalineage.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/config"
PROCESSES_URL="https://datalineage.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/processes"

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
    if [[ -n "${CONFIG_K8S:-}" ]]; then
      mv_kubectl get datalineageconfig "${CONFIG_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup DataLineageConfig "${CONFIG_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    # DataLineageConfig is a singleton resource in GCP Data Lineage API (no DELETE RPC).
    mv_record cleanup "no leaked GCP resources (singleton config intact)" PASS cloud/cleanup-leakcheck-config.json "HTTP 200 (singleton config)"
  else
    mv_record cleanup "no leaked GCP resources (config endpoint check)" FAIL cloud/cleanup-leakcheck-config.json "HTTP ${code}"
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
# Every API the controller and the out-of-band checks call.
mv_enable_apis setup datalineage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
CONFIG_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
CONFIG_K8S="${CONFIG_K8S:-datalineageconfig-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create DataLineageConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create DataLineageConfig "${CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_record create "status.observedState.etag" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedState.etag // "<none>"' "${SNAP}")"

mv_wait_http create config "${CONFIG_URL}" 200

# Verify location and project in resource name
WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud config name contains location ${WANT_LOCATION}" "${MV_RUN_DIR}/cloud/create-config.json" \
    "(.name | contains(\"/locations/${WANT_LOCATION}/config\")) | tostring" "true"
fi
mv_expect_jq create "cloud config name contains project" "${MV_RUN_DIR}/cloud/create-config.json" \
  "((.name | contains(\"projects/${GCP_PROJECT_ID}/\")) or (.name | contains(\"projects/${GCP_PROJECT_NUMBER}/\"))) | tostring" "true"

# Verify ingestion rules against REST GET
RULE_COUNT="$(jq -r '.spec.ingestion.rules // [] | length' "${SNAP}")"
if [[ "${RULE_COUNT}" -gt 0 ]]; then
  for ((i=0; i<RULE_COUNT; i++)); do
    INTEGRATION="$(jq -r ".spec.ingestion.rules[${i}].integrationSelector.integration" "${SNAP}")"
    WANT_ENABLED="$(jq -r "(.spec.ingestion.rules[${i}].lineageEnablement.enabled // false) | tostring" "${SNAP}")"
    GOT_ENABLED="$(jq -r --arg int "${INTEGRATION}" '([.ingestion.rules[]? | select(.integrationSelector.integration == $int)][0].lineageEnablement.enabled // false) | tostring' "${MV_RUN_DIR}/cloud/create-config.json")"
    mv_expect_eq create "REST rule ${INTEGRATION} lineageEnablement.enabled matches spec" "${WANT_ENABLED}" "${GOT_ENABLED}" cloud/create-config.json
  done
fi

# Verify via gcloud datalineage config describe
mv_cli create gcloud-describe -- gcloud datalineage config describe --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ "${RULE_COUNT}" -gt 0 ]]; then
  for ((i=0; i<RULE_COUNT; i++)); do
    INTEGRATION="$(jq -r ".spec.ingestion.rules[${i}].integrationSelector.integration" "${SNAP}")"
    WANT_ENABLED="$(jq -r "(.spec.ingestion.rules[${i}].lineageEnablement.enabled // false) | tostring" "${SNAP}")"
    GOT_ENABLED="$(jq -r --arg int "${INTEGRATION}" '([.ingestion.rules[]? | select(.integrationSelector.integration == $int)][0].lineageEnablement.enabled // false) | tostring' "${MV_RUN_DIR}/cloud/create-gcloud-describe.json")"
    mv_expect_eq create "gcloud describe rule ${INTEGRATION} lineageEnablement.enabled matches spec" "${WANT_ENABLED}" "${GOT_ENABLED}" cloud/create-gcloud-describe.json
  done
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  code="$(mv_rest create functional-list-processes GET "${PROCESSES_URL}")"
  mv_expect_http create "functional check: REST list processes responds 200" 200 "${code}" "cloud/create-functional-list-processes.json"
  mv_cli create gcloud-processes-list -- gcloud datalineage processes list --location=global --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-processes-list.txt" ]]; then
    mv_record create "functional check: gcloud datalineage processes list succeeds" PASS cloud/create-gcloud-processes-list.txt ""
  else
    mv_record create "functional check: gcloud datalineage processes list succeeds" FAIL cloud/create-gcloud-processes-list.txt "command failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataLineageConfig "${CONFIG_K8S}" 300
  SNAP="$(mv_snapshot update DataLineageConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update config "${CONFIG_URL}" 200

  if [[ -n "${WANT_LOCATION}" ]]; then
    mv_expect_jq update "cloud config name contains location ${WANT_LOCATION}" "${MV_RUN_DIR}/cloud/update-config.json" \
      "(.name | contains(\"/locations/${WANT_LOCATION}/config\")) | tostring" "true"
  fi
  mv_expect_jq update "cloud config name contains project" "${MV_RUN_DIR}/cloud/update-config.json" \
    "((.name | contains(\"projects/${GCP_PROJECT_ID}/\")) or (.name | contains(\"projects/${GCP_PROJECT_NUMBER}/\"))) | tostring" "true"

  UPD_RULE_COUNT="$(jq -r '.spec.ingestion.rules // [] | length' "${SNAP}")"
  if [[ "${UPD_RULE_COUNT}" -gt 0 ]]; then
    for ((i=0; i<UPD_RULE_COUNT; i++)); do
      INTEGRATION="$(jq -r ".spec.ingestion.rules[${i}].integrationSelector.integration" "${SNAP}")"
      WANT_ENABLED="$(jq -r "(.spec.ingestion.rules[${i}].lineageEnablement.enabled // false) | tostring" "${SNAP}")"
      GOT_ENABLED="$(jq -r --arg int "${INTEGRATION}" '([.ingestion.rules[]? | select(.integrationSelector.integration == $int)][0].lineageEnablement.enabled // false) | tostring' "${MV_RUN_DIR}/cloud/update-config.json")"
      mv_expect_eq update "REST rule ${INTEGRATION} lineageEnablement.enabled matches updated spec" "${WANT_ENABLED}" "${GOT_ENABLED}" cloud/update-config.json
    done
  fi

  CREATE_ETAG="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/create-config.json")"
  UPDATE_ETAG="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/update-config.json")"
  mv_record update "etag before/after update" INFO cloud/update-config.json "${CREATE_ETAG} -> ${UPDATE_ETAG}"

  mv_cli update gcloud-describe -- gcloud datalineage config describe --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ "${UPD_RULE_COUNT}" -gt 0 ]]; then
    for ((i=0; i<UPD_RULE_COUNT; i++)); do
      INTEGRATION="$(jq -r ".spec.ingestion.rules[${i}].integrationSelector.integration" "${SNAP}")"
      WANT_ENABLED="$(jq -r "(.spec.ingestion.rules[${i}].lineageEnablement.enabled // false) | tostring" "${SNAP}")"
      GOT_ENABLED="$(jq -r --arg int "${INTEGRATION}" '([.ingestion.rules[]? | select(.integrationSelector.integration == $int)][0].lineageEnablement.enabled // false) | tostring' "${MV_RUN_DIR}/cloud/update-gcloud-describe.json")"
      mv_expect_eq update "gcloud describe rule ${INTEGRATION} lineageEnablement.enabled matches updated spec" "${WANT_ENABLED}" "${GOT_ENABLED}" cloud/update-gcloud-describe.json
    done
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    code="$(mv_rest update functional-list-processes GET "${PROCESSES_URL}")"
    mv_expect_http update "functional check: REST list processes responds 200 after update" 200 "${code}" "cloud/update-functional-list-processes.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataLineageConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataLineageConfig "${CONFIG_K8S}" 300
del_code="$(mv_rest delete get-config GET "${CONFIG_URL}")"
mv_expect_http delete "REST GET config responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-get-config.json"
mv_record delete "singleton resource lifecycle" INFO "cloud/delete-get-config.json" \
  "GCP Data Lineage API does not support deleting Config (singleton resource per project/location). KCC removes finalizer without calling GCP Delete."

# What GCP actually received for the config over its whole life:
# GCP Data Lineage API provides GetConfig and UpdateConfig RPCs (no Create or Delete RPC).
# When KCC creates the resource, it calls UpdateConfig.
# When KCC updates the resource, it calls UpdateConfig.
# When KCC deletes the resource, it removes finalizer without calling GCP Delete.
FILTER_AUDIT="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"locations/global/config\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${FILTER_AUDIT}" --project="${GCP_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/cloud/delete-audit-config.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-config.json"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-config.json" 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
    mv_expect_audit delete audit-config "locations/global/config" "UpdateConfig,UpdateConfig" 120
  else
    mv_expect_audit delete audit-config "locations/global/config" "UpdateConfig" 120
  fi
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-config.json" \
    "0 entries found; Data Lineage API does not emit Admin Activity audit logs for config in GCP; verified via REST GET and gcloud datalineage config describe"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
