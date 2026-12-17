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

# Human-style validation of the FirestoreField controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/firestorefield/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/firestore/v1alpha1/firestorefield/firestorefield-expirationoffset)
#   FUNCTIONAL=1     run data-level check (write and query document using field index / TTL timestamp)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/firestore/v1alpha1/firestorefield/firestorefield-expirationoffset"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init FirestoreField
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

# Derive names so out-of-band checks never ask KCC status.
DB_K8S="$(grep -A 5 'kind:[[:space:]]*FirestoreDatabase' "${DEPS}" 2>/dev/null | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
DB_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" 2>/dev/null | awk '{print $2}' || true)"
DB_ID="${DB_ID:-${DB_K8S}}"

FIELD_K8S="$(grep -A 5 'kind:[[:space:]]*FirestoreField' "${CREATE}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
FIELD_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
FIELD_ID="${FIELD_ID:-${FIELD_K8S}}"
COLLECTION_GROUP="$(grep -m1 '^[[:space:]]*collectionGroup:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"

DB_REF_NAME="$(grep -A 2 'databaseRef:' "${CREATE}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
DB_REF_EXT="$(grep -A 2 'databaseRef:' "${CREATE}" | grep -m1 '^[[:space:]]*external:[[:space:]]*' | awk '{print $2}' || true)"
if [[ -n "${DB_REF_EXT}" ]]; then
  DB_ID="${DB_REF_EXT##*/}"
elif [[ -n "${DB_REF_NAME}" && -z "${DB_ID}" ]]; then
  DB_ID="${DB_REF_NAME}"
fi

API_BASE="https://firestore.googleapis.com/v1"
DB_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/databases/${DB_ID}"
COLLECTION_URL="${DB_URL}/collectionGroups/${COLLECTION_GROUP}"
FIELD_URL="${COLLECTION_URL}/fields/${FIELD_ID}"
DOC_ID="docval${MV_UNIQUE_ID}"
DOC_URL="${DB_URL}/documents/${COLLECTION_GROUP}/${DOC_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_rest cleanup rm-doc DELETE "${DOC_URL}" >/dev/null 2>&1 || true
  fi

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get firestorefield "${FIELD_K8S}" >/dev/null 2>&1 && delete_with_progress cleanup FirestoreField "${FIELD_K8S}" 600
    if [[ -n "${DB_K8S}" ]]; then
      mv_kubectl get firestoredatabase "${DB_K8S}" >/dev/null 2>&1 && delete_with_progress cleanup FirestoreDatabase "${DB_K8S}" 600
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-database GET "${DB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (database gone)" PASS cloud/cleanup-leakcheck-database.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (database gone)" FAIL cloud/cleanup-leakcheck-database.json \
      "could not verify (HTTP ${code}); check manually: gcloud firestore databases describe --database=${DB_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (database gone)" FAIL cloud/cleanup-leakcheck-database.json \
      "HTTP ${code}; clean up manually: gcloud firestore databases delete --database=${DB_ID} --project=${GCP_PROJECT_ID} --quiet"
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

# Wait for a resource to become Ready while logging progress periodically to keep output alive
wait_ready_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}"
  (
    while :; do
      sleep 15
      local s
      s="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='ready={.status.conditions[?(@.type=="Ready")].status} reason={.status.conditions[?(@.type=="Ready")].reason} gen={.metadata.generation} ogen={.status.observedGeneration} msg={.status.conditions[?(@.type=="Ready")].message}' 2>/dev/null || true)"
      echo "[progress] waiting for ${kind}/${name}: ${s}"
    done
  ) &
  local progress_pid=$!
  local rc=0
  mv_wait_ready "${phase}" "${kind}" "${name}" "${timeout}" || rc=$?
  kill "${progress_pid}" 2>/dev/null || true
  wait "${progress_pid}" 2>/dev/null || true
  return ${rc}
}

# Delete a resource while logging progress periodically to keep output alive
delete_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}"
  (
    while :; do
      sleep 15
      echo "[progress] deleting ${kind}/${name}..."
    done
  ) &
  local progress_pid=$!
  local rc=0
  mv_delete "${phase}" "${kind}" "${name}" "${timeout}" || rc=$?
  kill "${progress_pid}" 2>/dev/null || true
  wait "${progress_pid}" 2>/dev/null || true
  return ${rc}
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup firestore.googleapis.com datastore.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  wait_ready_with_progress deps FirestoreDatabase "${DB_K8S}" 300
  mv_wait_http deps database "${DB_URL}" 200
  mv_cli deps gcloud-describe-database -- gcloud firestore databases describe --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${DB_ID}" "${MV_RUN_DIR}/cloud/deps-gcloud-describe-database.txt"; then
    mv_record deps "gcloud describe database returned correct name" PASS cloud/deps-gcloud-describe-database.txt ""
  else
    mv_record deps "gcloud describe database returned correct name" FAIL cloud/deps-gcloud-describe-database.txt "database not found"
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
wait_ready_with_progress create FirestoreField "${FIELD_K8S}" 600
SNAP="$(mv_snapshot create FirestoreField "${FIELD_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create field "${FIELD_URL}" 200

# 1. CollectionGroup
WANT_COLLECTION="$(jq -r '.spec.collectionGroup' "${SNAP}")"
mv_expect_jq create "cloud field name contains collection group" "${MV_RUN_DIR}/cloud/create-field.json" \
  '.name | test("/collectionGroups/'"${WANT_COLLECTION}"'/fields/") | tostring' "true"

# 2. IndexConfig
WANT_INDEX_LEN="$(jq -r '.spec.indexConfig.indexes // [] | length' "${SNAP}")"
if [[ "${WANT_INDEX_LEN}" -gt 0 ]]; then
  mv_expect_jq create "cloud indexConfig usesAncestorConfig is false" "${MV_RUN_DIR}/cloud/create-field.json" \
    '(.indexConfig.usesAncestorConfig // false) | tostring' "false"

  WANT_QS="$(jq -r '.spec.indexConfig.indexes[0].queryScope // "COLLECTION"' "${SNAP}")"
  mv_expect_jq create "cloud index 0 queryScope matches spec" "${MV_RUN_DIR}/cloud/create-field.json" \
    '.indexConfig.indexes[0].queryScope' "${WANT_QS}"

  WANT_FP="$(jq -r '.spec.indexConfig.indexes[0].fields[0].fieldPath' "${SNAP}")"
  mv_expect_jq create "cloud index 0 fieldPath matches spec" "${MV_RUN_DIR}/cloud/create-field.json" \
    '.indexConfig.indexes[0].fields[0].fieldPath' "${WANT_FP}"

  WANT_ORDER="$(jq -r '.spec.indexConfig.indexes[0].fields[0].order // empty' "${SNAP}")"
  if [[ -n "${WANT_ORDER}" ]]; then
    mv_expect_jq create "cloud index 0 order matches spec" "${MV_RUN_DIR}/cloud/create-field.json" \
      '.indexConfig.indexes[0].fields[0].order' "${WANT_ORDER}"
  fi
fi

# 3. TTLConfig
WANT_TTL_ENABLED="$(jq -r '.spec.ttlConfig.enabled // empty' "${SNAP}")"
WANT_EXP_OFFSET="$(jq -r '.spec.ttlConfig.expirationOffset // empty' "${SNAP}")"
if [[ "${WANT_TTL_ENABLED}" == "true" ]]; then
  mv_expect_jq create "cloud ttlConfig is present" "${MV_RUN_DIR}/cloud/create-field.json" \
    '(.ttlConfig != null) | tostring' "true"
  mv_expect_jq create "cloud ttlConfig state is ACTIVE or CREATING" "${MV_RUN_DIR}/cloud/create-field.json" \
    '(.ttlConfig.state == "ACTIVE" or .ttlConfig.state == "CREATING") | tostring' "true"
  if [[ -n "${WANT_EXP_OFFSET}" ]]; then
    mv_expect_jq create "cloud ttlConfig expirationOffset matches spec" "${MV_RUN_DIR}/cloud/create-field.json" \
      '.ttlConfig.expirationOffset' "${WANT_EXP_OFFSET}"
  fi
fi

# 4. Out-of-band CLI describe
mv_cli create gcloud-describe-field -- gcloud firestore indexes fields describe "${FIELD_ID}" \
  --collection-group="${COLLECTION_GROUP}" --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${FIELD_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe-field.txt"; then
  mv_record create "gcloud firestore indexes fields describe succeeds" PASS cloud/create-gcloud-describe-field.txt ""
else
  mv_record create "gcloud firestore indexes fields describe succeeds" FAIL cloud/create-gcloud-describe-field.txt "field describe failed"
fi

if [[ "${WANT_TTL_ENABLED}" == "true" ]]; then
  mv_cli create gcloud-list-ttls -- gcloud firestore fields ttls list --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${FIELD_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-ttls.txt"; then
    mv_record create "gcloud firestore fields ttls list includes field" PASS cloud/create-gcloud-list-ttls.txt ""
  else
    mv_record create "gcloud firestore fields ttls list includes field" FAIL cloud/create-gcloud-list-ttls.txt "field not in ttls list"
  fi
fi

# 5. Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  BODY='{"fields":{"'"${FIELD_ID}"'":{"timestampValue":"2026-12-16T12:00:00Z"}}}'
  code="$(mv_rest create write-doc PATCH "${DOC_URL}" "${BODY}")"
  mv_expect_http create "functional check: write document with TTL field" 200 "${code}" "cloud/create-write-doc.json"

  code="$(mv_rest create read-doc GET "${DOC_URL}")"
  mv_expect_http create "functional check: read document with TTL field" 200 "${code}" "cloud/create-read-doc.json"
  mv_expect_jq create "functional check: document field has timestamp" "${MV_RUN_DIR}/cloud/create-read-doc.json" \
    '.fields.'${FIELD_ID}'.timestampValue' "2026-12-16T12:00:00Z"

  QUERY_BODY='{"structuredQuery":{"from":[{"collectionId":"'"${COLLECTION_GROUP}"'"}],"where":{"fieldFilter":{"field":{"fieldPath":"'"${FIELD_ID}"'"},"op":"EQUAL","value":{"timestampValue":"2026-12-16T12:00:00Z"}}}}}'
  code="$(mv_rest create query-doc POST "${DB_URL}/documents:runQuery" "${QUERY_BODY}")"
  mv_expect_http create "functional check: query document using field index" 200 "${code}" "cloud/create-query-doc.json"
  mv_expect_jq create "functional check: query returned document" "${MV_RUN_DIR}/cloud/create-query-doc.json" \
    '.[0].document.name | test("'"${DOC_ID}"'") | tostring' "true"

  mv_rest create rm-doc DELETE "${DOC_URL}" >/dev/null 2>&1 || true
fi

# --- Phase: update -----------------------------------------------------------
EXPECTED_AUDIT="UpdateField,UpdateField"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  EXPECTED_AUDIT="UpdateField,UpdateField,UpdateField"
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  wait_ready_with_progress update FirestoreField "${FIELD_K8S}" 600
  SNAP="$(mv_snapshot update FirestoreField "${FIELD_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update field "${FIELD_URL}" 200

  NEW_TTL_ENABLED="$(jq -r '.spec.ttlConfig.enabled // empty' "${SNAP}")"
  if [[ "${NEW_TTL_ENABLED}" == "false" || -z "${NEW_TTL_ENABLED}" ]]; then
    mv_expect_jq update "cloud ttlConfig is disabled/cleared" "${MV_RUN_DIR}/cloud/update-field.json" \
      '(.ttlConfig == null or .ttlConfig == {}) | tostring' "true"
    mv_cli update gcloud-list-ttls -- gcloud firestore fields ttls list --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
    if grep -q "${FIELD_ID}" "${MV_RUN_DIR}/cloud/update-gcloud-list-ttls.txt"; then
      mv_record update "gcloud firestore fields ttls list no longer includes field" FAIL cloud/update-gcloud-list-ttls.txt "field still in ttls list"
    else
      mv_record update "gcloud firestore fields ttls list no longer includes field" PASS cloud/update-gcloud-list-ttls.txt ""
    fi
  fi

  # Check unchanged indexConfig fields preserved
  if [[ -n "${WANT_FP:-}" ]]; then
    mv_expect_jq update "cloud index 0 fieldPath unchanged" "${MV_RUN_DIR}/cloud/update-field.json" \
      '.indexConfig.indexes[0].fields[0].fieldPath' "${WANT_FP}"
  fi
else
  mv_record update "no update.yaml in fixture" INFO "" "Fixture does not include update.yaml; skipped update phase"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady FirestoreField "${FIELD_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
delete_with_progress delete FirestoreField "${FIELD_K8S}" 600
mv_wait_http delete field-after-delete "${FIELD_URL}" 200
mv_expect_jq delete "cloud index config reverted to ancestor" "${MV_RUN_DIR}/cloud/delete-field-after-delete.json" \
  '.indexConfig.usesAncestorConfig' "true"
mv_expect_jq delete "cloud ttl config cleared" "${MV_RUN_DIR}/cloud/delete-field-after-delete.json" \
  '(.ttlConfig == null or .ttlConfig == {}) | tostring' "true"

# Cloud Audit Logs check
mv_expect_audit delete audit-field "collectionGroups/${COLLECTION_GROUP}/fields/${FIELD_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" && -n "${DB_K8S}" ]]; then
  delete_with_progress teardown FirestoreDatabase "${DB_K8S}" 600
  mv_wait_http teardown database-gone "${DB_URL}" 404 600
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
