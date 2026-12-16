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

# Human-style validation of the BigQueryModel controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigquerymodel/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigquerymodel-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (evaluating model via ML.PREDICT)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigquery/v1alpha1/bigquerymodel/bigquerymodel-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryModel
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests so resource IDs and names can be derived without asking KCC.
DEPS_FILE=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS_FILE="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE_FILE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE_FILE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE_FILE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

DS_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS_FILE}'))); print(next(d['metadata']['name'] for d in docs if d['kind'] == 'BigQueryDataset'))")"
DS_ID="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS_FILE}'))); print(next(d.get('spec', {}).get('resourceID', d['metadata']['name']) for d in docs if d['kind'] == 'BigQueryDataset'))")"
JOB_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS_FILE}'))); print(next(d['metadata']['name'] for d in docs if d['kind'] == 'BigQueryJob'))")"
MODEL_K8S="$(python3 -c "import yaml; d = yaml.safe_load(open('${CREATE_FILE}')); print(d['metadata']['name'])")"
MODEL_ID="$(python3 -c "import yaml; d = yaml.safe_load(open('${CREATE_FILE}')); print(d.get('spec', {}).get('resourceID', d['metadata']['name']))")"
LOCATION="US"

BQ="https://bigquery.googleapis.com/bigquery/v2/projects/${GCP_PROJECT_ID}"
DS_URL="${BQ}/datasets/${DS_ID}"
MODEL_URL="${DS_URL}/models/${MODEL_ID}"
JOB_URL="${BQ}/jobs/${JOB_K8S}?location=${LOCATION}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigquerymodel "${MODEL_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryModel "${MODEL_K8S}" 300
    mv_kubectl get bigqueryjob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryJob "${JOB_K8S}" 300
    mv_kubectl get bigquerydataset "${DS_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryDataset "${DS_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-model GET "${MODEL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP model" PASS cloud/cleanup-leakcheck-model.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP model" FAIL cloud/cleanup-leakcheck-model.json \
      "could not verify (HTTP ${code}); check manually: bq show -m ${GCP_PROJECT_ID}:${DS_ID}.${MODEL_ID}"
  else
    mv_record cleanup "no leaked GCP model" FAIL cloud/cleanup-leakcheck-model.json \
      "HTTP ${code}; clean up manually: bq rm -m -f ${GCP_PROJECT_ID}:${DS_ID}.${MODEL_ID}"
  fi

  code="$(mv_rest cleanup leakcheck-dataset GET "${DS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP dataset" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP dataset" FAIL cloud/cleanup-leakcheck-dataset.json \
      "could not verify (HTTP ${code}); check manually: bq show ${GCP_PROJECT_ID}:${DS_ID}"
  else
    mv_record cleanup "no leaked GCP dataset" FAIL cloud/cleanup-leakcheck-dataset.json \
      "HTTP ${code}; clean up manually: bq rm -r -f -d ${GCP_PROJECT_ID}:${DS_ID}"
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

# Polls GCP BigQuery Jobs REST API until status.state == DONE
wait_job_done() {
  local phase="$1" label="$2" url="$3" timeout="${4:-300}" start state
  start=$(date +%s)
  while :; do
    mv_rest "${phase}" "${label}" GET "${url}" >/dev/null
    state="$(jq -r '.status.state // empty' "${MV_RUN_DIR}/cloud/${phase}-${label}.json")"
    [[ "${state}" == "DONE" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
  if [[ "${state}" == "DONE" ]]; then
    mv_record "${phase}" "BigQueryJob ${JOB_K8S} state is DONE" PASS "cloud/${phase}-${label}.json" "after $(($(date +%s) - start))s"
  else
    mv_record "${phase}" "BigQueryJob ${JOB_K8S} state is DONE" FAIL "cloud/${phase}-${label}.json" "state=${state} after $(($(date +%s) - start))s"
    return 1
  fi
}

# Functional check: evaluate the model using BigQuery ML.PREDICT SQL.
predict_label() {
  local phase="$1" label="$2" f1_val="${3:-2.0}"
  mv_cli "${phase}" "${label}" -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
    --use_legacy_sql=false --format=json \
    "SELECT round(predicted_label, 1) as pred FROM ML.PREDICT(MODEL \`${GCP_PROJECT_ID}.${DS_ID}.${MODEL_ID}\`, (SELECT ${f1_val} AS f1))" || true
  local rows
  rows="$(grep -m1 '^\[' "${MV_RUN_DIR}/cloud/${phase}-${label}.txt" || true)"
  echo "${rows:-[]}" | jq -r '.[0].pred // "<unparseable>"' 2>/dev/null || echo "<unparseable>"
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup bigquery.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
mv_apply deps "${DEPS_FILE}"
mv_wait_ready deps BigQueryDataset "${DS_K8S}" 300
mv_wait_ready deps BigQueryJob "${JOB_K8S}" 300
# The BigQueryJob controller reports Ready: True when submitted, but model training
# runs asynchronously in GCP. Poll the GCP job until status.state == DONE so the model
# is fully created before BigQueryModel acquires and patches it.
wait_job_done deps wait-job "${JOB_URL}" 300
mv_wait_http deps dataset "${DS_URL}" 200
mv_wait_http deps model "${MODEL_URL}" 200
mv_cli deps bq-show-dataset -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}" || true
mv_cli deps bq-show-model -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson -m "${GCP_PROJECT_ID}:${DS_ID}.${MODEL_ID}" || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_expect_eq deps "baseline ML.PREDICT returns expected label" "1.0" "$(predict_label deps query-baseline 2.0)" cloud/deps-query-baseline.txt
fi

# --- Phase: create -----------------------------------------------------------
# BigQueryModel acquires the pre-created model and applies initial spec fields (e.g. description, friendlyName, labels).
mv_apply create "${CREATE_FILE}"
mv_wait_ready create BigQueryModel "${MODEL_K8S}" 300
SNAP="$(mv_snapshot create BigQueryModel "${MODEL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create model "${MODEL_URL}" 200
mv_expect_jq create "cloud model ID matches expected" "${MV_RUN_DIR}/cloud/create-model.json" '.modelReference.modelId' "${MODEL_ID}"
mv_expect_jq create "cloud dataset ID matches expected" "${MV_RUN_DIR}/cloud/create-model.json" '.modelReference.datasetId' "${DS_ID}"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-model.json" '.description' "${WANT_DESC}"
fi

WANT_NAME="$(jq -r '.spec.friendlyName // empty' "${SNAP}")"
if [[ -n "${WANT_NAME}" ]]; then
  mv_expect_jq create "cloud friendlyName matches spec" "${MV_RUN_DIR}/cloud/create-model.json" '.friendlyName' "${WANT_NAME}"
fi

for k in $(jq -r '.spec.labels // {} | keys[]' "${SNAP}"); do
  val="$(jq -r ".spec.labels[\"${k}\"]" "${SNAP}")"
  mv_expect_jq create "cloud label ${k} matches spec" "${MV_RUN_DIR}/cloud/create-model.json" ".labels[\"${k}\"]" "${val}"
done

WANT_EXP="$(jq -r '.spec.expirationTime // empty' "${SNAP}")"
if [[ -n "${WANT_EXP}" ]]; then
  mv_expect_jq create "cloud expirationTime matches spec" "${MV_RUN_DIR}/cloud/create-model.json" '.expirationTime' "${WANT_EXP}"
fi

HAS_CREATE_PATCH=0
if [[ -n "${WANT_DESC}" || -n "${WANT_NAME}" || -n "${WANT_EXP}" ]] || [[ "$(jq -r '.spec.labels // {} | length' "${SNAP}")" -gt 0 ]]; then
  HAS_CREATE_PATCH=1
fi

mv_cli create bq-ls-models -- bq --project_id="${GCP_PROJECT_ID}" ls --models --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}" || true
if grep -q "\"${MODEL_ID}\"" "${MV_RUN_DIR}/cloud/create-bq-ls-models.txt"; then
  mv_record create "bq ls --models lists the model" PASS cloud/create-bq-ls-models.txt ""
else
  mv_record create "bq ls --models lists the model" FAIL cloud/create-bq-ls-models.txt "model ID not found"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_expect_eq create "ML.PREDICT with f1=3.0 returns 2.0" "2.0" "$(predict_label create query-predict 3.0)" cloud/create-query-predict.txt
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE_FILE}" ]]; then
  mv_apply update "${UPDATE_FILE}"
  sleep 2
  mv_wait_ready update BigQueryModel "${MODEL_K8S}" 300
  SNAP="$(mv_snapshot update BigQueryModel "${MODEL_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update model "${MODEL_URL}" 200
  WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-model.json" '.description' "${WANT_DESC}"
  fi

  WANT_NAME="$(jq -r '.spec.friendlyName // empty' "${SNAP}")"
  if [[ -n "${WANT_NAME}" ]]; then
    mv_expect_jq update "cloud friendlyName updated to new spec" "${MV_RUN_DIR}/cloud/update-model.json" '.friendlyName' "${WANT_NAME}"
  fi

  for k in $(jq -r '.spec.labels // {} | keys[]' "${SNAP}"); do
    val="$(jq -r ".spec.labels[\"${k}\"]" "${SNAP}")"
    mv_expect_jq update "cloud label ${k} updated to new spec" "${MV_RUN_DIR}/cloud/update-model.json" ".labels[\"${k}\"]" "${val}"
  done

  WANT_EXP="$(jq -r '.spec.expirationTime // empty' "${SNAP}")"
  if [[ -n "${WANT_EXP}" ]]; then
    mv_expect_jq update "cloud expirationTime updated to new spec" "${MV_RUN_DIR}/cloud/update-model.json" '.expirationTime' "${WANT_EXP}"
  fi

  CREATE_T="$(jq -r '.creationTime // empty' "${MV_RUN_DIR}/cloud/create-model.json")"
  UPDATE_T="$(jq -r '.creationTime // empty' "${MV_RUN_DIR}/cloud/update-model.json")"
  mv_record update "creationTime before/after update" INFO cloud/update-model.json "${CREATE_T} -> ${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_expect_eq update "ML.PREDICT still works after update" "1.0" "$(predict_label update query-predict 2.0)" cloud/update-query-predict.txt
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigQueryModel "${MODEL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryModel "${MODEL_K8S}" 300
mv_wait_http delete model-gone "${MODEL_URL}" 404

# Verify Cloud Audit Logs for calls on the model:
# 1. The query job creates the model in GCP (JobService.InsertJob logs model creation).
# 2. If create manifest sets mutable fields, KCC patches them on acquisition (ModelService.PatchModel).
# 3. KCC updates description/friendlyName/labels on spec update (ModelService.PatchModel).
# 4. KCC deletes the model (ModelService.DeleteModel).
WANT_AUDIT="InsertJob"
if [[ "${HAS_CREATE_PATCH}" -eq 1 ]]; then
  WANT_AUDIT="${WANT_AUDIT},PatchModel"
fi
if [[ -n "${UPDATE_FILE}" ]]; then
  WANT_AUDIT="${WANT_AUDIT},PatchModel"
fi
WANT_AUDIT="${WANT_AUDIT},DeleteModel"
mv_expect_audit delete audit-model "models/${MODEL_ID}" "${WANT_AUDIT}" 240

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query --use_legacy_sql=false \
    "SELECT * FROM ML.PREDICT(MODEL \`${GCP_PROJECT_ID}.${DS_ID}.${MODEL_ID}\`, (SELECT 2.0 AS f1))" >/dev/null 2>&1; then
    mv_record delete "ML.PREDICT fails after model deletion" FAIL cloud/delete-predict-after-delete.txt "model still responds to predict"
  else
    mv_record delete "ML.PREDICT fails after model deletion" PASS cloud/delete-predict-after-delete.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown BigQueryJob "${JOB_K8S}" 300
mv_delete teardown BigQueryDataset "${DS_K8S}" 300
mv_wait_http teardown dataset-gone "${DS_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
