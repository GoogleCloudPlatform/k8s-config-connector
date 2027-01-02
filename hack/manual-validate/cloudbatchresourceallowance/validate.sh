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

# Human-style validation of the CloudBatchResourceAllowance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudbatchresourceallowance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudbatchresourceallowance-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing resource allowances via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/batch/v1alpha1/cloudbatchresourceallowance/cloudbatchresourceallowance-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudBatchResourceAllowance
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Strip mv_cli command and exit_code lines to get clean JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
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

# Resource identifiers derived from fixture so out-of-band checks never ask KCC
ALLOWANCE_K8S="$( (grep -A 10 'kind:[[:space:]]*CloudBatchResourceAllowance' "${CREATE}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true)"
ALLOWANCE_K8S="${ALLOWANCE_K8S:-$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )}"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
ALLOWANCE_ID="${RESOURCE_ID:-${ALLOWANCE_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us-central1}"

TOPIC_K8S=""
TOPIC_ID=""
if [[ -n "${DEPS:-}" ]]; then
  TOPIC_K8S="$( (grep -A 10 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true)"
  TOPIC_K8S="${TOPIC_K8S:-$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" )}"
  TOPIC_RES_ID="$( (grep -A 10 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true)"
  TOPIC_ID="${TOPIC_RES_ID:-${TOPIC_K8S}}"
fi

BATCH_BASE="https://batch.googleapis.com/v1alpha"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ALLOWANCE_URL="${BATCH_BASE}/${PARENT}/resourceAllowances/${ALLOWANCE_ID}"
LIST_URL="${BATCH_BASE}/${PARENT}/resourceAllowances"
EXPECTED_ALLOWANCE_NAME="${PARENT}/resourceAllowances/${ALLOWANCE_ID}"

PUBSUB_BASE="https://pubsub.googleapis.com/v1"
TOPIC_URL="${PUBSUB_BASE}/projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"
EXPECTED_TOPIC_NAME="projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudbatchresourceallowance "${ALLOWANCE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudBatchResourceAllowance "${ALLOWANCE_K8S}" 300
    if [[ -n "${TOPIC_K8S:-}" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-allowance GET "${ALLOWANCE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (resource allowance gone)" PASS cloud/cleanup-leakcheck-allowance.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (resource allowance gone)" FAIL cloud/cleanup-leakcheck-allowance.json \
      "could not verify (HTTP ${code}); check manually: gcloud alpha batch resource-allowances describe ${ALLOWANCE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (resource allowance gone)" FAIL cloud/cleanup-leakcheck-allowance.json \
      "HTTP ${code}; clean up manually: gcloud alpha batch resource-allowances delete ${ALLOWANCE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${TOPIC_ID:-}" ]]; then
    local code_topic
    code_topic="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
    if [[ "${code_topic}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (pubsub topic gone)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
    elif [[ "${code_topic}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (pubsub topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
        "could not verify (HTTP ${code_topic}); check manually: gcloud pubsub topics describe ${TOPIC_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (pubsub topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
        "HTTP ${code_topic}; clean up manually: gcloud pubsub topics delete ${TOPIC_ID} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leaked
    leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.resourceAllowances[]? | select(.name | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
    if [[ "${leaked}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (no allowances with uniqueId in name)" PASS cloud/cleanup-leakcheck-list.json "none found"
    else
      mv_record cleanup "no leaked GCP resources (no allowances with uniqueId in name)" FAIL cloud/cleanup-leakcheck-list.json \
        "found ${leaked} leaked allowances in ${LIST_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (no allowances with uniqueId in name)" FAIL cloud/cleanup-leakcheck-list.json \
      "could not verify (HTTP ${code}); check manually: gcloud alpha batch resource-allowances list --location=${LOCATION} --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup batch.googleapis.com pubsub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http deps topic "${TOPIC_URL}" 200
  mv_cli deps gcloud-topic-describe -- gcloud pubsub topics describe "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-topic-describe.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-topic-describe.json"
  if jq -e . "${MV_RUN_DIR}/cloud/deps-gcloud-topic-describe.json" >/dev/null 2>&1; then
    mv_expect_jq deps "gcloud describe topic name matches expected" "${MV_RUN_DIR}/cloud/deps-gcloud-topic-describe.json" '.name' "${EXPECTED_TOPIC_NAME}"
  else
    mv_record deps "gcloud describe topic name matches expected" FAIL cloud/deps-gcloud-topic-describe.txt "gcloud describe failed to return JSON"
  fi
else
  mv_record deps "dependencies" INFO "" "none required for CloudBatchResourceAllowance"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudBatchResourceAllowance "${ALLOWANCE_K8S}" 300
SNAP="$(mv_snapshot create CloudBatchResourceAllowance "${ALLOWANCE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create allowance "${ALLOWANCE_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-allowance.json" '.name' "${EXPECTED_ALLOWANCE_NAME}"

WANT_TYPE="$(jq -r '.spec.usageResourceAllowance.spec.type // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud usageResourceAllowance spec type matches spec" "${MV_RUN_DIR}/cloud/create-allowance.json" '.usageResourceAllowance.spec.type' "${WANT_TYPE}"
fi

WANT_LIMIT="$(jq -r '.spec.usageResourceAllowance.spec.limit.limit // empty' "${SNAP}")"
if [[ -n "${WANT_LIMIT}" ]]; then
  ACTUAL_LIMIT="$(jq -r '.usageResourceAllowance.spec.limit.limit // empty' "${MV_RUN_DIR}/cloud/create-allowance.json")"
  if [[ -n "${ACTUAL_LIMIT}" ]] && jq -n -e --argjson want "${WANT_LIMIT}" --argjson got "${ACTUAL_LIMIT}" '($want | tonumber) == ($got | tonumber)' >/dev/null 2>&1; then
    mv_record create "cloud limit matches spec" PASS cloud/create-allowance.json "${ACTUAL_LIMIT}"
  else
    mv_record create "cloud limit matches spec" FAIL cloud/create-allowance.json "want '${WANT_LIMIT}', got '${ACTUAL_LIMIT:-<empty>}'"
  fi
fi

WANT_CALENDAR_PERIOD="$(jq -r '.spec.usageResourceAllowance.spec.limit.calendarPeriod // empty' "${SNAP}")"
if [[ -n "${WANT_CALENDAR_PERIOD}" ]]; then
  mv_expect_jq create "cloud calendarPeriod matches spec" "${MV_RUN_DIR}/cloud/create-allowance.json" '.usageResourceAllowance.spec.limit.calendarPeriod' "${WANT_CALENDAR_PERIOD}"
fi

if [[ -n "${TOPIC_ID:-}" ]]; then
  ACTUAL_TOPIC="$(jq -r '.notifications[0].pubsubTopic // empty' "${MV_RUN_DIR}/cloud/create-allowance.json")"
  mv_expect_eq create "cloud notification pubsubTopic matches referenced topic" "${EXPECTED_TOPIC_NAME}" "${ACTUAL_TOPIC}" cloud/create-allowance.json
fi

WANT_SPEC_LABEL="$(jq -r '.spec.labels["spec-label-key"] // empty' "${SNAP}")"
if [[ -n "${WANT_SPEC_LABEL}" ]]; then
  mv_expect_jq create "cloud label spec-label-key matches spec.labels" "${MV_RUN_DIR}/cloud/create-allowance.json" '.labels["spec-label-key"]' "${WANT_SPEC_LABEL}"
fi

WANT_LABEL="$(jq -r '.metadata.labels["gcp-label"] // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL}" ]]; then
  mv_expect_jq create "cloud label gcp-label matches metadata.labels" "${MV_RUN_DIR}/cloud/create-allowance.json" '.labels["gcp-label"]' "${WANT_LABEL}"
fi

mv_expect_jq create "cloud label managed-by-cnrm is true" "${MV_RUN_DIR}/cloud/create-allowance.json" '.labels["managed-by-cnrm"]' "true"

# Out-of-band check via gcloud alpha batch resource-allowances describe
mv_cli create gcloud-describe -- gcloud alpha batch resource-allowances describe "${ALLOWANCE_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if jq -e . "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" >/dev/null 2>&1; then
  mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_ALLOWANCE_NAME}"
else
  mv_record create "gcloud describe name matches expected" FAIL cloud/create-gcloud-describe.txt "gcloud describe failed to return JSON"
fi

# Functional check: List contains the created allowance
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud alpha batch resource-allowances list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if ! jq -e . "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created allowance" FAIL cloud/create-gcloud-list.txt "gcloud list failed to return JSON"
  elif jq -e --arg name "${EXPECTED_ALLOWANCE_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list contains created allowance" PASS cloud/create-gcloud-list.json "${EXPECTED_ALLOWANCE_NAME}"
  else
    mv_record create "gcloud list contains created allowance" FAIL cloud/create-gcloud-list.json "not found in list output"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudBatchResourceAllowance "${ALLOWANCE_K8S}" 300
  SNAP="$(mv_snapshot update CloudBatchResourceAllowance "${ALLOWANCE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update allowance "${ALLOWANCE_URL}" 200

  # Check updated fields
  WANT_UPD_LIMIT="$(jq -r '.spec.usageResourceAllowance.spec.limit.limit // empty' "${SNAP}")"
  if [[ -n "${WANT_UPD_LIMIT}" ]]; then
    ACTUAL_UPD_LIMIT="$(jq -r '.usageResourceAllowance.spec.limit.limit // empty' "${MV_RUN_DIR}/cloud/update-allowance.json")"
    if [[ -n "${ACTUAL_UPD_LIMIT}" ]] && jq -n -e --argjson want "${WANT_UPD_LIMIT}" --argjson got "${ACTUAL_UPD_LIMIT}" '($want | tonumber) == ($got | tonumber)' >/dev/null 2>&1; then
      mv_record update "cloud limit updated to new spec" PASS cloud/update-allowance.json "${ACTUAL_UPD_LIMIT}"
    else
      mv_record update "cloud limit updated to new spec" FAIL cloud/update-allowance.json "want '${WANT_UPD_LIMIT}', got '${ACTUAL_UPD_LIMIT:-<empty>}'"
    fi
  fi

  WANT_UPD_SPEC_LABEL="$(jq -r '.spec.labels["spec-label-key"] // empty' "${SNAP}")"
  if [[ -n "${WANT_UPD_SPEC_LABEL}" ]]; then
    mv_expect_jq update "cloud label spec-label-key updated to new spec" "${MV_RUN_DIR}/cloud/update-allowance.json" '.labels["spec-label-key"]' "${WANT_UPD_SPEC_LABEL}"
  fi

  WANT_UPD_LABEL="$(jq -r '.metadata.labels["gcp-label"] // empty' "${SNAP}")"
  if [[ -n "${WANT_UPD_LABEL}" ]]; then
    mv_expect_jq update "cloud label gcp-label updated to new spec" "${MV_RUN_DIR}/cloud/update-allowance.json" '.labels["gcp-label"]' "${WANT_UPD_LABEL}"
  fi

  mv_expect_jq update "cloud label managed-by-cnrm is true" "${MV_RUN_DIR}/cloud/update-allowance.json" '.labels["managed-by-cnrm"]' "true"

  # Verify unchanged fields remain intact
  if [[ -n "${WANT_TYPE}" ]]; then
    mv_expect_jq update "cloud usageResourceAllowance spec type unchanged" "${MV_RUN_DIR}/cloud/update-allowance.json" '.usageResourceAllowance.spec.type' "${WANT_TYPE}"
  fi
  if [[ -n "${WANT_CALENDAR_PERIOD}" ]]; then
    mv_expect_jq update "cloud calendarPeriod unchanged" "${MV_RUN_DIR}/cloud/update-allowance.json" '.usageResourceAllowance.spec.limit.calendarPeriod' "${WANT_CALENDAR_PERIOD}"
  fi
  if [[ -n "${TOPIC_ID:-}" ]]; then
    ACTUAL_UPD_TOPIC="$(jq -r '.notifications[0].pubsubTopic // empty' "${MV_RUN_DIR}/cloud/update-allowance.json")"
    mv_expect_eq update "cloud notification pubsubTopic unchanged" "${EXPECTED_TOPIC_NAME}" "${ACTUAL_UPD_TOPIC}" cloud/update-allowance.json
  fi

  mv_cli update gcloud-describe -- gcloud alpha batch resource-allowances describe "${ALLOWANCE_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if jq -e . "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" >/dev/null 2>&1; then
    mv_expect_jq update "gcloud describe name matches expected after update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.name' "${EXPECTED_ALLOWANCE_NAME}"
  else
    mv_record update "gcloud describe name matches expected after update" FAIL cloud/update-gcloud-describe.txt "gcloud describe failed to return JSON"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-list -- gcloud alpha batch resource-allowances list \
      --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-list.txt" "${MV_RUN_DIR}/cloud/update-gcloud-list.json"
    if ! jq -e . "${MV_RUN_DIR}/cloud/update-gcloud-list.json" >/dev/null 2>&1; then
      mv_record update "gcloud list still contains updated allowance" FAIL cloud/update-gcloud-list.txt "gcloud list failed to return JSON"
    elif jq -e --arg name "${EXPECTED_ALLOWANCE_NAME}" 'map(select(.name == $name)) | length > 0' \
      "${MV_RUN_DIR}/cloud/update-gcloud-list.json" >/dev/null 2>&1; then
      mv_record update "gcloud list still contains updated allowance" PASS cloud/update-gcloud-list.json "${EXPECTED_ALLOWANCE_NAME}"
    else
      mv_record update "gcloud list still contains updated allowance" FAIL cloud/update-gcloud-list.json "not found in list output"
    fi
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudBatchResourceAllowance "${ALLOWANCE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudBatchResourceAllowance "${ALLOWANCE_K8S}" 300
mv_wait_http delete allowance-gone "${ALLOWANCE_URL}" 404
EXPECTED_AUDIT="CreateResourceAllowance,DeleteResourceAllowance"
if [[ -n "${UPDATE:-}" ]]; then
  EXPECTED_AUDIT="CreateResourceAllowance,UpdateResourceAllowance,DeleteResourceAllowance"
fi
mv_expect_audit delete audit-allowance "resourceAllowances/${ALLOWANCE_ID}" "${EXPECTED_AUDIT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud alpha batch resource-allowances list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if ! jq -e . "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "gcloud list no longer contains deleted allowance" FAIL cloud/delete-gcloud-list.txt "gcloud list failed to return JSON"
  elif jq -e --arg name "${EXPECTED_ALLOWANCE_NAME}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "gcloud list no longer contains deleted allowance" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "gcloud list no longer contains deleted allowance" FAIL cloud/delete-gcloud-list.json "still found in list output"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${TOPIC_K8S:-}" ]]; then
  mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http teardown topic-gone "${TOPIC_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
