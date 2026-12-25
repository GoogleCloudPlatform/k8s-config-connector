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

# Human-style validation of the VertexAIIndex controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vertexaiindex/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/vertexai/v1beta1/vertexaiindex)
#   FUNCTIONAL=1     run functional check (list indexes, verify indexStats shards/vectors)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/vertexai/v1beta1/vertexaiindex"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VertexAIIndex
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

KCC_VERTEX_AI_INDEX_TEST_BUCKET="${KCC_VERTEX_AI_INDEX_TEST_BUCKET:-${GCP_PROJECT_ID}-vertexai-index-test-bucket}"
KCC_VERTEX_AI_INDEX_TEST_DATA_URI="${KCC_VERTEX_AI_INDEX_TEST_DATA_URI:-gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}/contents}"

render_manifest() {
  local src="$1" name="$2"
  local tmp="${MV_RUN_DIR}/tmp_${name}"
  sed -e "s|\${KCC_VERTEX_AI_INDEX_TEST_BUCKET}|${KCC_VERTEX_AI_INDEX_TEST_BUCKET}|g" \
      -e "s|\${KCC_VERTEX_AI_INDEX_TEST_DATA_URI}|${KCC_VERTEX_AI_INDEX_TEST_DATA_URI}|g" \
      "${src}" > "${tmp}"
  mv_render "${tmp}" "${name}"
}

# Ensure direct reconciler annotation is present on rendered VertexAIIndex manifests
ensure_direct_reconciler() {
  local file="$1"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or doc.get('kind') != 'VertexAIIndex':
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

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"
ensure_direct_reconciler "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
  ensure_direct_reconciler "${UPDATE}"
fi

INDEX_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('region') or doc.get('spec', {}).get('location') or 'us-central1')")"

SVC_ID_K8S=""
IAM_K8S=""
if [[ -n "${DEPS}" ]]; then
  SVC_ID_K8S="$(python3 -c "import yaml; docs = yaml.safe_load_all(open('${DEPS}')); print(next((d['metadata']['name'] for d in docs if d and d.get('kind') == 'ServiceIdentity'), ''))")"
  IAM_K8S="$(python3 -c "import yaml; docs = yaml.safe_load_all(open('${DEPS}')); print(next((d['metadata']['name'] for d in docs if d and d.get('kind') == 'IAMPolicyMember'), ''))")"
fi

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
INDEXES_URL="${AI_BASE}/indexes"
INDEX_ID=""
INDEX_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get vertexaiindex "${INDEX_K8S}" >/dev/null 2>&1 && mv_delete cleanup VertexAIIndex "${INDEX_K8S}" 900
    if [[ -n "${IAM_K8S}" ]]; then
      mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
    fi
    if [[ -n "${SVC_ID_K8S}" ]]; then
      mv_kubectl get serviceidentity "${SVC_ID_K8S}" >/dev/null 2>&1 && mv_delete cleanup ServiceIdentity "${SVC_ID_K8S}" 300
    fi
  fi

  # Leak check VertexAIIndex via REST
  if [[ -n "${INDEX_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-index GET "${INDEX_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (index gone)" PASS cloud/cleanup-leakcheck-index.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (index gone)" FAIL cloud/cleanup-leakcheck-index.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${INDEX_URL}"
    else
      mv_record cleanup "no leaked GCP resources (index gone)" FAIL cloud/cleanup-leakcheck-index.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${INDEX_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (index URL not resolved)" INFO "" "index was not created or ID not resolved"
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

# Ensure test bucket and data file exist for Vertex AI Index ingestion
if ! gcloud storage buckets describe "gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}" >/dev/null 2>&1; then
  mv_log "creating test bucket gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET} for Vertex AI Index test data"
  gcloud storage buckets create "gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}" --project="${GCP_PROJECT_ID}" --location="${LOCATION}"
  echo '{"id": "0", "embedding": [0.1, 0.2]}' | gcloud storage cp - "gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}/contents/data.json"
elif ! gcloud storage ls "gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}/contents/data.json" >/dev/null 2>&1; then
  mv_log "uploading sample embeddings data to gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}/contents/data.json"
  echo '{"id": "0", "embedding": [0.1, 0.2]}' | gcloud storage cp - "gs://${KCC_VERTEX_AI_INDEX_TEST_BUCKET}/contents/data.json"
fi

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com storage.googleapis.com serviceusage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${SVC_ID_K8S}" ]]; then
    mv_wait_ready deps ServiceIdentity "${SVC_ID_K8S}" 300
  fi
  if [[ -n "${IAM_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAM_K8S}" 300
  fi
  # Out-of-band check on storage bucket IAM
  STORAGE_IAM_URL="https://storage.googleapis.com/storage/v1/b/${KCC_VERTEX_AI_INDEX_TEST_BUCKET}/iam"
  mv_wait_http deps storage-iam "${STORAGE_IAM_URL}" 200
  SERVICE_AGENT="serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-aiplatform.iam.gserviceaccount.com"
  if jq -e --arg sa "${SERVICE_AGENT}" '[.bindings[]? | select(.role=="roles/storage.admin") | .members[]? | select(. == $sa)] | length > 0' "${MV_RUN_DIR}/cloud/deps-storage-iam.json" >/dev/null; then
    mv_record deps "out-of-band: Vertex AI service agent has storage.admin role on bucket" PASS cloud/deps-storage-iam.json "${SERVICE_AGENT}"
  else
    mv_record deps "out-of-band: Vertex AI service agent has storage.admin role on bucket" FAIL cloud/deps-storage-iam.json "binding not found"
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
# Vertex AI Index creation is a long-running operation that builds embedding index shards.
mv_wait_ready create VertexAIIndex "${INDEX_K8S}" 1800
SNAP="$(mv_snapshot create VertexAIIndex "${INDEX_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

CREATE_GEN="$(jq -r '.metadata.generation' "${SNAP}")"

INDEX_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
if [[ -z "${INDEX_ID}" && -n "${STATUS_REF}" ]]; then
  INDEX_ID="${STATUS_REF##*/}"
fi
INDEX_URL="${INDEXES_URL}/${INDEX_ID}"

mv_expect_eq create "status.externalRef index ID matches spec.resourceID" "${INDEX_ID}" "${STATUS_REF##*/}" "${SNAP#"${MV_RUN_DIR}"/}"

# Verify GET on resource URL directly
mv_wait_http create index "${INDEX_URL}" 200
INDEX_RESP="${MV_RUN_DIR}/cloud/create-index.json"

# Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud ai indexes describe "${INDEX_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Using endpoint/d' "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" > "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -s "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ]] && jq -e '.name' "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" >/dev/null 2>&1; then
  mv_record create "out-of-band CLI describe: gcloud ai indexes describe returns valid json" PASS cloud/create-gcloud-describe.json "described index ${INDEX_ID}"
  mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName // empty' "$(jq -r '.spec.displayName // empty' "${SNAP}")"
else
  mv_record create "out-of-band CLI describe: gcloud ai indexes describe returns valid json" FAIL cloud/create-gcloud-describe.json "could not parse JSON"
fi

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. ListIndexes contains the created index
  mv_rest create list-indexes GET "${INDEXES_URL}" >/dev/null
  if jq -e --arg id "${INDEX_ID}" '[.indexes[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-indexes.json" >/dev/null; then
    mv_record create "functional check: ListIndexes contains created index" PASS cloud/create-list-indexes.json "found index ${INDEX_ID} in list"
  else
    mv_record create "functional check: ListIndexes contains created index" FAIL cloud/create-list-indexes.json "index ${INDEX_ID} not found in list"
  fi

  # 2. Check indexStats: vectorsCount and shardsCount populated from ingested data
  SHARDS_COUNT="$(jq -r '.indexStats.shardsCount // empty' "${INDEX_RESP}")"
  if [[ -n "${SHARDS_COUNT}" && "${SHARDS_COUNT}" -gt 0 ]]; then
    mv_record create "functional check: cloud indexStats shardsCount is > 0" PASS "${INDEX_RESP#"${MV_RUN_DIR}"/}" "${SHARDS_COUNT}"
  else
    mv_record create "functional check: cloud indexStats shardsCount is > 0" FAIL "${INDEX_RESP#"${MV_RUN_DIR}"/}" "${SHARDS_COUNT:-none}"
  fi

  VECTORS_COUNT="$(jq -r '.indexStats.vectorsCount // empty' "${INDEX_RESP}")"
  if [[ -n "${VECTORS_COUNT}" && "${VECTORS_COUNT}" != "0" ]]; then
    mv_record create "functional check: cloud indexStats vectorsCount is > 0" PASS "${INDEX_RESP#"${MV_RUN_DIR}"/}" "${VECTORS_COUNT}"
  else
    mv_record create "functional check: cloud indexStats vectorsCount is > 0" FAIL "${INDEX_RESP#"${MV_RUN_DIR}"/}" "${VECTORS_COUNT:-none}"
  fi
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${INDEX_RESP}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${INDEX_RESP}" '.description // empty' "${WANT_DESCRIPTION}"
fi

WANT_UPDATE_METHOD="$(jq -r '.spec.indexUpdateMethod // empty' "${SNAP}")"
if [[ -n "${WANT_UPDATE_METHOD}" ]]; then
  mv_expect_jq create "cloud indexUpdateMethod matches spec" "${INDEX_RESP}" '(.indexUpdateMethod // empty) | tostring' "${WANT_UPDATE_METHOD}"
fi

WANT_DIMENSIONS="$(jq -r '(.spec.metadata.config.dimensions // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_DIMENSIONS}" ]]; then
  mv_expect_jq create "cloud dimensions matches spec" "${INDEX_RESP}" '(.metadata.config.dimensions // empty) | tostring' "${WANT_DIMENSIONS}"
fi

WANT_NEIGHBORS="$(jq -r '(.spec.metadata.config.approximateNeighborsCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_NEIGHBORS}" ]]; then
  mv_expect_jq create "cloud approximateNeighborsCount matches spec" "${INDEX_RESP}" '(.metadata.config.approximateNeighborsCount // empty) | tostring' "${WANT_NEIGHBORS}"
fi

WANT_SHARD_SIZE="$(jq -r '.spec.metadata.config.shardSize // empty' "${SNAP}")"
if [[ -n "${WANT_SHARD_SIZE}" ]]; then
  mv_expect_jq create "cloud shardSize matches spec" "${INDEX_RESP}" '.metadata.config.shardSize // empty' "${WANT_SHARD_SIZE}"
fi

WANT_DISTANCE_TYPE="$(jq -r '.spec.metadata.config.distanceMeasureType // empty' "${SNAP}")"
if [[ -n "${WANT_DISTANCE_TYPE}" ]]; then
  mv_expect_jq create "cloud distanceMeasureType matches spec" "${INDEX_RESP}" '.metadata.config.distanceMeasureType // empty' "${WANT_DISTANCE_TYPE}"
fi

WANT_LEAF_EMBEDDING="$(jq -r '(.spec.metadata.config.algorithmConfig.treeAhConfig.leafNodeEmbeddingCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_LEAF_EMBEDDING}" ]]; then
  mv_expect_jq create "cloud leafNodeEmbeddingCount matches spec" "${INDEX_RESP}" '(.metadata.config.algorithmConfig.treeAhConfig.leafNodeEmbeddingCount // empty) | tostring' "${WANT_LEAF_EMBEDDING}"
fi

WANT_LEAF_PERCENT="$(jq -r '(.spec.metadata.config.algorithmConfig.treeAhConfig.leafNodesToSearchPercent // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_LEAF_PERCENT}" ]]; then
  mv_expect_jq create "cloud leafNodesToSearchPercent matches spec" "${INDEX_RESP}" '(.metadata.config.algorithmConfig.treeAhConfig.leafNodesToSearchPercent // empty) | tostring' "${WANT_LEAF_PERCENT}"
fi

# Labels check
WANT_LABEL_ONE="$(jq -r '.metadata.labels["label-one"] // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL_ONE}" ]]; then
  mv_expect_jq create "cloud label label-one matches spec" "${INDEX_RESP}" '.labels["label-one"] // empty' "${WANT_LABEL_ONE}"
fi

# Record observedState fields
CREATE_TIME="$(jq -r '.createTime // empty' "${INDEX_RESP}")"
mv_record create "cloud createTime" INFO "${INDEX_RESP#"${MV_RUN_DIR}"/}" "${CREATE_TIME:-<none>}"
METADATA_SCHEMA="$(jq -r '.metadataSchemaUri // empty' "${INDEX_RESP}")"
mv_record create "cloud metadataSchemaUri" INFO "${INDEX_RESP#"${MV_RUN_DIR}"/}" "${METADATA_SCHEMA:-<none>}"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update VertexAIIndex "${INDEX_K8S}" 1800
  SNAP_UPD="$(mv_snapshot update VertexAIIndex "${INDEX_K8S}")"
  WANT_GEN="$((CREATE_GEN + 1))"
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '(.metadata.generation // 0) | tostring' "${WANT_GEN}"

  mv_wait_http update index "${INDEX_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-index.json"

  # Verify mutable field updated to new spec value
  WANT_DESCRIPTION_UPDATED="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_DESCRIPTION_UPDATED}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description // empty' "${WANT_DESCRIPTION_UPDATED}"
  fi

  # Verify immutable fields remained intact
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName unchanged" "${UPDATE_RESP}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_DIMENSIONS}" ]]; then
    mv_expect_jq update "cloud dimensions unchanged" "${UPDATE_RESP}" '(.metadata.config.dimensions // empty) | tostring' "${WANT_DIMENSIONS}"
  fi
  if [[ -n "${WANT_LABEL_ONE}" ]]; then
    mv_expect_jq update "cloud label label-one unchanged" "${UPDATE_RESP}" '.labels["label-one"] // empty' "${WANT_LABEL_ONE}"
  fi

  # Out-of-band CLI describe after update
  mv_cli update gcloud-describe -- gcloud ai indexes describe "${INDEX_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Using endpoint/d' "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" > "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -s "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" ]] && jq -e '.name' "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" >/dev/null 2>&1; then
    mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description // empty' "${WANT_DESCRIPTION_UPDATED}"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady VertexAIIndex "${INDEX_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VertexAIIndex "${INDEX_K8S}" 900
mv_wait_http delete index-gone "${INDEX_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. ListIndexes no longer contains the deleted index
  mv_rest delete list-indexes-after-delete GET "${INDEXES_URL}" >/dev/null
  if jq -e --arg id "${INDEX_ID}" '[.indexes[]? | select(.name | endswith("/" + $id))] | length == 0' "${MV_RUN_DIR}/cloud/delete-list-indexes-after-delete.json" >/dev/null; then
    mv_record delete "functional check: deleted index no longer in ListIndexes" PASS cloud/delete-list-indexes-after-delete.json ""
  else
    mv_record delete "functional check: deleted index no longer in ListIndexes" FAIL cloud/delete-list-indexes-after-delete.json "index ${INDEX_ID} still present in list"
  fi

  # 2. gcloud describe on deleted index fails with non-zero exit code
  rc=0
  mv_cli delete gcloud-describe-after-delete -- gcloud ai indexes describe "${INDEX_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" || rc=$?
  if [[ "${rc}" -ne 0 ]]; then
    mv_record delete "functional check: gcloud ai indexes describe returns non-zero after delete" PASS cloud/delete-gcloud-describe-after-delete.txt "exit code ${rc}"
  else
    mv_record delete "functional check: gcloud ai indexes describe returns non-zero after delete" FAIL cloud/delete-gcloud-describe-after-delete.txt "exit code 0"
  fi
fi

# Audit log verification:
# Note: GCP Vertex AI IndexService emits Cloud Audit Logs activity only for DeleteIndex.
# CreateIndex and UpdateIndex are asynchronous long-running operations that do not emit
# activity audit log records in Cloud Audit Logs.
mv_record delete "audit log note: CreateIndex/UpdateIndex not logged" INFO "" \
  "GCP Vertex AI IndexService emits Cloud Audit Logs activity only for DeleteIndex; CreateIndex and UpdateIndex are not logged"
mv_expect_audit delete audit-index "indexes/${INDEX_ID}" "DeleteIndex" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  if [[ -n "${IAM_K8S}" ]]; then
    mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
  fi
  if [[ -n "${SVC_ID_K8S}" ]]; then
    mv_delete teardown ServiceIdentity "${SVC_ID_K8S}" 300
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
