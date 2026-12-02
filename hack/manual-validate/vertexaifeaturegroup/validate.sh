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

# Human-style validation of the VertexAIFeatureGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vertexaifeaturegroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the vertexaifeaturegroup-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing feature groups/features via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/vertexai/v1alpha1/vertexaifeaturegroup/vertexaifeaturegroup-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VertexAIFeatureGroup
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# K8s object names and IDs derived from manifests
FG_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
FG_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"

DS_K8S=""
DS_ID=""
TBL_K8S=""
TBL_ID=""
if [[ -n "${DEPS:-}" ]]; then
  DS_K8S="$(python3 -c "import yaml; docs = [d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind') == 'BigQueryDataset']; print(docs[0]['metadata']['name'] if docs else '')")"
  DS_ID="$(python3 -c "import yaml; docs = [d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind') == 'BigQueryDataset']; print(docs[0].get('spec', {}).get('resourceID') or (docs[0]['metadata']['name'] if docs else ''))")"
  TBL_K8S="$(python3 -c "import yaml; docs = [d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind') == 'BigQueryTable']; print(docs[0]['metadata']['name'] if docs else '')")"
  TBL_ID="$(python3 -c "import yaml; docs = [d for d in yaml.safe_load_all(open('${DEPS}')) if d and d.get('kind') == 'BigQueryTable']; print(docs[0].get('spec', {}).get('resourceID') or (docs[0]['metadata']['name'] if docs else ''))")"
fi

BQ="https://bigquery.googleapis.com/bigquery/v2/projects/${GCP_PROJECT_ID}"
DS_URL="${BQ}/datasets/${DS_ID}"
TBL_URL="${DS_URL}/tables/${TBL_ID}"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
FG_URL="${AI_BASE}/featureGroups/${FG_ID}"
FG_LIST_URL="${AI_BASE}/featureGroups"
FEATURES_URL="${FG_URL}/features"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get vertexaifeaturegroup "${FG_K8S}" >/dev/null 2>&1 && mv_delete cleanup VertexAIFeatureGroup "${FG_K8S}" 300
    if [[ -n "${TBL_K8S}" ]]; then
      mv_kubectl get bigquerytable "${TBL_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryTable "${TBL_K8S}" 300
    fi
    if [[ -n "${DS_K8S}" ]]; then
      mv_kubectl get bigquerydataset "${DS_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryDataset "${DS_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-fg GET "${FG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (feature group gone)" PASS cloud/cleanup-leakcheck-fg.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (feature group gone)" FAIL cloud/cleanup-leakcheck-fg.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${FG_URL}"
  else
    mv_record cleanup "no leaked GCP resources (feature group gone)" FAIL cloud/cleanup-leakcheck-fg.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${FG_URL}"
  fi

  if [[ -n "${DS_ID}" ]]; then
    local code_ds
    code_ds="$(mv_rest cleanup leakcheck-dataset GET "${DS_URL}")"
    if [[ "${code_ds}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
    elif [[ "${code_ds}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "could not verify (HTTP ${code_ds}); check manually: bq show ${GCP_PROJECT_ID}:${DS_ID}"
    else
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "HTTP ${code_ds}; clean up manually: bq rm -r -f -d ${GCP_PROJECT_ID}:${DS_ID}"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com bigquery.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BigQueryDataset "${DS_K8S}" 300
  mv_wait_ready deps BigQueryTable "${TBL_K8S}" 300
  mv_wait_http deps dataset "${DS_URL}" 200
  mv_wait_http deps table "${TBL_URL}" 200
  mv_cli deps bq-show-table -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}.${TBL_ID}" || true
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create VertexAIFeatureGroup "${FG_K8S}" 300
SNAP="$(mv_snapshot create VertexAIFeatureGroup "${FG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create fg "${FG_URL}" 200
FG_RESP="${MV_RUN_DIR}/cloud/create-fg.json"

# Note on gcloud CLI support:
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI FeatureGroups; validated via raw REST API"

# Verify all spec fields out-of-band
# 1. Project & Location
WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
GOT_CLOUD_NAME="$(jq -r '.name // empty' "${FG_RESP}")"
if [[ "${GOT_CLOUD_NAME}" =~ ^projects/[^/]+/locations/${WANT_LOCATION}/featureGroups/${FG_ID}$ ]]; then
  mv_record create "cloud resource name matches project, location, and FG_ID" PASS cloud/create-fg.json "${GOT_CLOUD_NAME}"
else
  mv_record create "cloud resource name matches project, location, and FG_ID" FAIL cloud/create-fg.json "got ${GOT_CLOUD_NAME}"
fi

# 2. Description
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${FG_RESP}" '.description // empty' "${WANT_DESC}"
fi

# 3. Labels
if jq -e '.spec.labels' "${SNAP}" >/dev/null 2>&1; then
  for k in $(jq -r '.spec.labels | keys[]' "${SNAP}"); do
    val="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP}")"
    mv_expect_jq create "cloud label ${k} matches spec" "${FG_RESP}" ".labels[\"${k}\"] // empty" "${val}"
  done
fi

# 4. ServiceAgentType
WANT_SA_TYPE="$(jq -r '.spec.serviceAgentType // empty' "${SNAP}")"
if [[ -n "${WANT_SA_TYPE}" ]]; then
  GOT_SA_TYPE="$(jq -r 'if .serviceAgentType == 1 or .serviceAgentType == "1" then "SERVICE_AGENT_TYPE_PROJECT" else (.serviceAgentType // "") end' "${FG_RESP}")"
  mv_expect_eq create "cloud serviceAgentType matches spec" "${WANT_SA_TYPE}" "${GOT_SA_TYPE}" cloud/create-fg.json
fi

# 5. BigQuery Source
WANT_BQ_URI="$(jq -r '.spec.bigQuery.bigQuerySource.inputURI // empty' "${SNAP}")"
if [[ -n "${WANT_BQ_URI}" ]]; then
  mv_expect_jq create "cloud bigQuery.bigQuerySource.inputUri matches spec" "${FG_RESP}" '.bigQuery.bigQuerySource.inputUri // empty' "${WANT_BQ_URI}"
fi

# 6. EntityIDColumns
if jq -e '.spec.bigQuery.entityIDColumns' "${SNAP}" >/dev/null 2>&1; then
  WANT_ENTITY_COLS="$(jq -c '.spec.bigQuery.entityIDColumns' "${SNAP}")"
  GOT_ENTITY_COLS="$(jq -c '.bigQuery.entityIdColumns // []' "${FG_RESP}")"
  mv_expect_eq create "cloud bigQuery.entityIdColumns matches spec" "${WANT_ENTITY_COLS}" "${GOT_ENTITY_COLS}" cloud/create-fg.json
fi

# 7. Dense
if jq -e '.spec.bigQuery.dense != null' "${SNAP}" >/dev/null 2>&1; then
  WANT_DENSE="$(jq -r '.spec.bigQuery.dense | tostring' "${SNAP}")"
  mv_expect_jq create "cloud bigQuery.dense matches spec" "${FG_RESP}" '(.bigQuery.dense // false) | tostring' "${WANT_DENSE}"
fi

# 8. StaticDataSource
if jq -e '.spec.bigQuery.staticDataSource != null' "${SNAP}" >/dev/null 2>&1; then
  WANT_STATIC="$(jq -r '.spec.bigQuery.staticDataSource | tostring' "${SNAP}")"
  mv_expect_jq create "cloud bigQuery.staticDataSource matches spec" "${FG_RESP}" '(.bigQuery.staticDataSource // false) | tostring' "${WANT_STATIC}"
fi

# 9. TimeSeries timestampColumn
WANT_TS_COL="$(jq -r '.spec.bigQuery.timeSeries.timestampColumn // empty' "${SNAP}")"
if [[ -n "${WANT_TS_COL}" ]]; then
  mv_expect_jq create "cloud bigQuery.timeSeries.timestampColumn matches spec" "${FG_RESP}" '.bigQuery.timeSeries.timestampColumn // empty' "${WANT_TS_COL}"
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE="$(mv_rest create functional-list-features GET "${FEATURES_URL}")"
  mv_expect_http create "functional check: ListFeatures on new feature group returns 200" 200 "${CODE}" "cloud/create-functional-list-features.json"

  CODE_LIST="$(mv_rest create functional-list-fg GET "${FG_LIST_URL}")"
  mv_expect_http create "functional check: ListFeatureGroups returns 200" 200 "${CODE_LIST}" "cloud/create-functional-list-fg.json"
  FG_COUNT="$(jq --arg id "${FG_ID}" '[.featureGroups[]? | select(.name | endswith("/featureGroups/" + $id))] | length' "${MV_RUN_DIR}/cloud/create-functional-list-fg.json")"
  if [[ "${FG_COUNT}" -ge 1 ]]; then
    mv_record create "functional check: feature group present in ListFeatureGroups" PASS cloud/create-functional-list-fg.json "found ${FG_COUNT} matching feature group"
  else
    mv_record create "functional check: feature group present in ListFeatureGroups" FAIL cloud/create-functional-list-fg.json "feature group ${FG_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update VertexAIFeatureGroup "${FG_K8S}" 300
SNAP_UPD="$(mv_snapshot update VertexAIFeatureGroup "${FG_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

mv_wait_http update fg "${FG_URL}" 200
UPD_RESP="${MV_RUN_DIR}/cloud/update-fg.json"

# Check updated description
WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
if [[ -n "${WANT_UPD_DESC}" ]]; then
  mv_expect_jq update "cloud description updated to new spec" "${UPD_RESP}" '.description // empty' "${WANT_UPD_DESC}"
fi

# Check updated labels
if jq -e '.spec.labels' "${SNAP_UPD}" >/dev/null 2>&1; then
  for k in $(jq -r '.spec.labels | keys[]' "${SNAP_UPD}"); do
    val="$(jq -r --arg k "$k" '.spec.labels[$k]' "${SNAP_UPD}")"
    mv_expect_jq update "cloud label ${k} updated to new spec" "${UPD_RESP}" ".labels[\"${k}\"] // empty" "${val}"
  done
fi

# Verify unchanged immutable fields remain intact
if [[ -n "${WANT_BQ_URI}" ]]; then
  mv_expect_jq update "cloud bigQuery.bigQuerySource.inputUri unchanged" "${UPD_RESP}" '.bigQuery.bigQuerySource.inputUri // empty' "${WANT_BQ_URI}"
fi
if [[ -n "${WANT_TS_COL}" ]]; then
  mv_expect_jq update "cloud bigQuery.timeSeries.timestampColumn unchanged" "${UPD_RESP}" '.bigQuery.timeSeries.timestampColumn // empty' "${WANT_TS_COL}"
fi

# Prove in-place update (createTime unchanged)
CREATE_TIME="$(jq -r '.createTime // empty' "${FG_RESP}")"
UPDATE_CREATE_TIME="$(jq -r '.createTime // empty' "${UPD_RESP}")"
mv_expect_eq update "createTime unchanged after update (in-place update)" "${CREATE_TIME}" "${UPDATE_CREATE_TIME}" cloud/update-fg.json

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady VertexAIFeatureGroup "${FG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VertexAIFeatureGroup "${FG_K8S}" 300
mv_wait_http delete fg-gone "${FG_URL}" 404

# Cloud Audit Logs check: CreateFeatureGroup, UpdateFeatureGroup, DeleteFeatureGroup
# In Vertex AI Feature Registry, CreateFeatureGroup logs with resourceName set to parent location
# (locations/${LOCATION}), with featureGroupId in protoPayload.request.featureGroupId,
# while UpdateFeatureGroup and DeleteFeatureGroup log with resourceName set to featureGroups/${FG_ID}.
mv_expect_audit delete audit-fg "featureGroups/${FG_ID}" \
  "UpdateFeatureGroup,DeleteFeatureGroup"

CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.request.featureGroupId=\"${FG_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateFeatureGroup" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateFeatureGroup called" "CreateFeatureGroup" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE="$(mv_rest delete functional-list-features-after-delete GET "${FEATURES_URL}")"
  mv_expect_http delete "functional check: ListFeatures on deleted feature group returns 404" 404 "${CODE}" "cloud/delete-functional-list-features-after-delete.json"

  CODE_LIST="$(mv_rest delete functional-list-fg-after-delete GET "${FG_LIST_URL}")"
  mv_expect_http delete "functional check: ListFeatureGroups returns 200 after delete" 200 "${CODE_LIST}" "cloud/delete-functional-list-fg-after-delete.json"
  FOUND_DELETED="$(jq -r --arg id "${FG_ID}" '[.featureGroups[]? | select(.name | endswith("/featureGroups/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-functional-list-fg-after-delete.json")"
  mv_expect_eq delete "functional check: ListFeatureGroups no longer contains deleted feature group" "" "${FOUND_DELETED}" cloud/delete-functional-list-fg-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${TBL_K8S}" ]]; then
  mv_delete teardown BigQueryTable "${TBL_K8S}" 300
  mv_wait_http teardown table-gone "${TBL_URL}" 404
fi
if [[ -n "${DS_K8S}" ]]; then
  mv_delete teardown BigQueryDataset "${DS_K8S}" 300
  mv_wait_http teardown dataset-gone "${DS_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
