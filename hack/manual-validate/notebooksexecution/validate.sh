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

# Human-style validation of the NotebooksExecution controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/notebooksexecution/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/notebooks/v1alpha1/notebooksexecution/notebooksexecution-maximal)
#   FUNCTIONAL=0     skip functional checks (REST list executions)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/notebooks/v1alpha1/notebooksexecution/notebooksexecution-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NotebooksExecution
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

EXEC_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
EXEC_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

EXEC_URL="https://notebooks.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/executions/${EXEC_ID}"
EXEC_LIST_URL="https://notebooks.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/executions"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/executions/${EXEC_ID}"

BUCKET_K8S=""
SA_K8S=""
if [[ -n "${DEPS}" ]]; then
  BUCKET_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='StorageBucket'), ''))" 2>/dev/null || true)"
  SA_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='IAMServiceAccount'), ''))" 2>/dev/null || true)"
fi
BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}"
SA_EMAIL=""
if [[ -n "${SA_K8S}" ]]; then
  SA_EMAIL="${SA_K8S}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
  SA_URL="https://iam.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccounts/${SA_EMAIL}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get notebooksexecution "${EXEC_K8S}" >/dev/null 2>&1 && mv_delete cleanup NotebooksExecution "${EXEC_K8S}" 300
    if [[ -n "${SA_K8S}" ]]; then
      mv_kubectl get iamserviceaccount "${SA_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMServiceAccount "${SA_K8S}" 300
    fi
    if [[ -n "${BUCKET_K8S}" ]]; then
      gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-execution GET "${EXEC_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (execution gone)" PASS cloud/cleanup-leakcheck-execution.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (execution gone)" FAIL cloud/cleanup-leakcheck-execution.json \
      "could not verify (HTTP ${code})"
  else
    mv_record cleanup "no leaked GCP resources (execution gone)" FAIL cloud/cleanup-leakcheck-execution.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${EXEC_URL}'"
  fi

  if [[ -n "${BUCKET_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${code})"
    else
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP ${code}; clean up manually: gcloud storage rm --recursive gs://${BUCKET_K8S}"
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
mv_enable_apis setup notebooks.googleapis.com storage.googleapis.com iam.googleapis.com aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  while read -r kind name; do
    [[ -n "${kind}" && -n "${name}" ]] || continue
    mv_wait_ready deps "${kind}" "${name}" 300
  done < <(python3 -c "
import yaml
docs = list(yaml.safe_load_all(open('${DEPS}')))
for doc in docs:
    if doc and 'kind' in doc and 'metadata' in doc:
        print(f\"{doc['kind']} {doc['metadata']['name']}\")
")
  if [[ -n "${BUCKET_K8S}" ]]; then
    mv_wait_http deps bucket "${BUCKET_URL}" 200
  fi
  if [[ -n "${SA_EMAIL}" ]]; then
    mv_wait_http deps sa "${SA_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
( while sleep 30; do echo "[HEARTBEAT] waiting for ${EXEC_K8S} readiness..."; done ) &
HEARTBEAT_PID=$!
mv_wait_ready create NotebooksExecution "${EXEC_K8S}" 360 || true
kill "${HEARTBEAT_PID}" 2>/dev/null || true
SNAP="$(mv_snapshot create NotebooksExecution "${EXEC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create execution "${EXEC_URL}" 200 30 || true
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-execution.json"

# Check out-of-band GCP resource
mv_expect_jq create "cloud name matches expected" "${CLOUD_JSON}" '.name' "${EXPECTED_NAME}"

# Compare spec fields against cloud response
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CLOUD_JSON}" '.description' "${WANT_DESCRIPTION}"
fi

WANT_OUTPUT_FILE="$(jq -r '.spec.outputNotebookFile // empty' "${SNAP}")"
if [[ -n "${WANT_OUTPUT_FILE}" ]]; then
  mv_expect_jq create "cloud outputNotebookFile matches spec" "${CLOUD_JSON}" '.outputNotebookFile' "${WANT_OUTPUT_FILE}"
else
  # Omitted outputNotebookFile: GCP generates and populates outputNotebookFile automatically
  CLOUD_OUTPUT_FILE="$(jq -r '.outputNotebookFile // empty' "${CLOUD_JSON}")"
  if [[ -n "${CLOUD_OUTPUT_FILE}" ]]; then
    mv_record create "cloud outputNotebookFile auto-populated when omitted" PASS "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${CLOUD_OUTPUT_FILE}"
  else
    mv_record create "cloud outputNotebookFile auto-populated when omitted" FAIL "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "expected server-populated outputNotebookFile, got empty"
  fi
fi

WANT_SCALE_TIER="$(jq -r '.spec.executionTemplate.scaleTier // empty' "${SNAP}")"
if [[ -n "${WANT_SCALE_TIER}" ]]; then
  mv_expect_jq create "cloud executionTemplate.scaleTier matches spec" "${CLOUD_JSON}" '.executionTemplate.scaleTier' "${WANT_SCALE_TIER}"
fi

WANT_MASTER_TYPE="$(jq -r '.spec.executionTemplate.masterType // empty' "${SNAP}")"
if [[ -n "${WANT_MASTER_TYPE}" ]]; then
  mv_expect_jq create "cloud executionTemplate.masterType matches spec" "${CLOUD_JSON}" '.executionTemplate.masterType' "${WANT_MASTER_TYPE}"
fi

WANT_INPUT_FILE="$(jq -r '.spec.executionTemplate.inputNotebookFile // empty' "${SNAP}")"
if [[ -n "${WANT_INPUT_FILE}" ]]; then
  mv_expect_jq create "cloud executionTemplate.inputNotebookFile matches spec" "${CLOUD_JSON}" '.executionTemplate.inputNotebookFile' "${WANT_INPUT_FILE}"
fi

WANT_CONTAINER_URI="$(jq -r '.spec.executionTemplate.containerImageURI // empty' "${SNAP}")"
if [[ -n "${WANT_CONTAINER_URI}" ]]; then
  mv_expect_jq create "cloud executionTemplate.containerImageUri matches spec" "${CLOUD_JSON}" '.executionTemplate.containerImageUri' "${WANT_CONTAINER_URI}"
fi

WANT_OUTPUT_FOLDER="$(jq -r '.spec.executionTemplate.outputNotebookFolder // empty' "${SNAP}")"
if [[ -n "${WANT_OUTPUT_FOLDER}" ]]; then
  mv_expect_jq create "cloud executionTemplate.outputNotebookFolder matches spec" "${CLOUD_JSON}" '.executionTemplate.outputNotebookFolder' "${WANT_OUTPUT_FOLDER}"
fi

WANT_PARAMS_YAML="$(jq -r '.spec.executionTemplate.paramsYamlFile // empty' "${SNAP}")"
if [[ -n "${WANT_PARAMS_YAML}" ]]; then
  mv_expect_jq create "cloud executionTemplate.paramsYamlFile matches spec" "${CLOUD_JSON}" '.executionTemplate.paramsYamlFile' "${WANT_PARAMS_YAML}"
fi

WANT_PARAMETERS="$(jq -r '.spec.executionTemplate.parameters // empty' "${SNAP}")"
if [[ -n "${WANT_PARAMETERS}" ]]; then
  mv_expect_jq create "cloud executionTemplate.parameters matches spec" "${CLOUD_JSON}" '.executionTemplate.parameters' "${WANT_PARAMETERS}"
fi

WANT_JOB_TYPE="$(jq -r '.spec.executionTemplate.jobType // empty' "${SNAP}")"
if [[ -n "${WANT_JOB_TYPE}" ]]; then
  mv_expect_jq create "cloud executionTemplate.jobType matches spec" "${CLOUD_JSON}" '.executionTemplate.jobType' "${WANT_JOB_TYPE}"
fi

WANT_KERNEL_SPEC="$(jq -r '.spec.executionTemplate.kernelSpec // empty' "${SNAP}")"
if [[ -n "${WANT_KERNEL_SPEC}" ]]; then
  mv_expect_jq create "cloud executionTemplate.kernelSpec matches spec" "${CLOUD_JSON}" '.executionTemplate.kernelSpec' "${WANT_KERNEL_SPEC}"
fi

WANT_LABEL_VAL="$(jq -r '.spec.executionTemplate.labels["my-label"] // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL_VAL}" ]]; then
  mv_expect_jq create "cloud executionTemplate.labels matches spec" "${CLOUD_JSON}" '.executionTemplate.labels["my-label"]' "${WANT_LABEL_VAL}"
fi

WANT_ENV_VAL="$(jq -r '.spec.executionTemplate.vertexAiParameters.env["MY_VAR"] // empty' "${SNAP}")"
if [[ -n "${WANT_ENV_VAL}" ]]; then
  mv_expect_jq create "cloud executionTemplate.vertexAiParameters.env matches spec" "${CLOUD_JSON}" '.executionTemplate.vertexAiParameters.env["MY_VAR"]' "${WANT_ENV_VAL}"
fi

WANT_ACCEL_TYPE="$(jq -r '.spec.executionTemplate.acceleratorConfig.type // empty' "${SNAP}")"
if [[ -n "${WANT_ACCEL_TYPE}" ]]; then
  mv_expect_jq create "cloud executionTemplate.acceleratorConfig.type matches spec" "${CLOUD_JSON}" '.executionTemplate.acceleratorConfig.type' "${WANT_ACCEL_TYPE}"
fi

WANT_ACCEL_COUNT="$(jq -r '.spec.executionTemplate.acceleratorConfig.coreCount // empty' "${SNAP}")"
if [[ -n "${WANT_ACCEL_COUNT}" ]]; then
  mv_expect_jq create "cloud executionTemplate.acceleratorConfig.coreCount matches spec" "${CLOUD_JSON}" '(.executionTemplate.acceleratorConfig.coreCount // "") | tostring' "${WANT_ACCEL_COUNT}"
fi

if [[ -n "${SA_EMAIL}" ]]; then
  mv_expect_jq create "cloud executionTemplate.serviceAccount matches resolved SA" "${CLOUD_JSON}" '.executionTemplate.serviceAccount' "${SA_EMAIL}"
fi

# Functional check: query executions list via REST
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create rest-list GET "${EXEC_LIST_URL}")"
  mv_expect_http create "REST GET list executions returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  if jq -e --arg name "${EXPECTED_NAME}" '[.executions[]? | select(.name==$name)] | length > 0' "${MV_RUN_DIR}/cloud/create-rest-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: REST list returns created execution" PASS cloud/create-rest-list.json "found ${EXPECTED_NAME} in list"
  else
    mv_record create "functional check: REST list returns created execution" FAIL cloud/create-rest-list.json "execution not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NotebooksExecution "${EXEC_K8S}" 300 || true
else
  # NotebooksExecution is an immutable batch resource in GCP (no UpdateExecution RPC).
  # The direct controller rejects updates with: "NotebooksExecution resource is immutable and cannot be updated".
  # Verify that re-reconciling unchanged spec (such as after acquire or annotate) succeeds without diffs.
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "NotebooksExecution is immutable in GCP API (no UpdateExecution RPC); re-reconciliation without diffs tested in steady state"
fi

# --- Phase: steady state (no spurious writes / no diff on re-reconcile) -------
sleep 20
SNAP="$(mv_snapshot steady NotebooksExecution "${EXEC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NotebooksExecution "${EXEC_K8S}" 300 || true
mv_wait_http delete execution-deleted "${EXEC_URL}" 404 180 || true

# Notebooks API audit logs: CreateExecution and DeleteExecution
mv_expect_audit delete audit-execution "executions/${EXEC_ID}" \
  "CreateExecution,DeleteExecution" 180 || true

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${SA_K8S}" ]] && mv_kubectl get iamserviceaccount "${SA_K8S}" >/dev/null 2>&1; then
  mv_delete teardown IAMServiceAccount "${SA_K8S}" 300
  if [[ -n "${SA_EMAIL}" ]]; then
    mv_wait_http teardown sa-deleted "${SA_URL}" 404 180
  fi
fi
if [[ -n "${BUCKET_K8S}" ]] && mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1; then
  gcloud storage rm --recursive "gs://${BUCKET_K8S}" >/dev/null 2>&1 || true
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-deleted "${BUCKET_URL}" 404 180
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
