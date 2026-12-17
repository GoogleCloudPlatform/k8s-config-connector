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

# Human-style validation of the BigLakeCatalog controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/biglakecatalog/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/bigquerybiglake/v1alpha1/biglakecatalog/biglakecatalog-basic)
#   FUNCTIONAL=0     skip database creation/deletion functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigquerybiglake/v1alpha1/biglakecatalog/biglakecatalog-basic}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigLakeCatalog
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Inspect the fixture's create.yaml to extract naming pattern
CATALOG_K8S="$( (grep -E '^[[:space:]]*name:' "${FIXTURE_DIR}/create.yaml" || true) | head -1 | awk '{print $2}' | sed "s/\${uniqueId}/${MV_UNIQUE_ID}/g")"
CATALOG_ID="$( (grep -E '^[[:space:]]*resourceID:' "${FIXTURE_DIR}/create.yaml" || true) | head -1 | awk '{print $2}' | sed "s/\${uniqueId}/${MV_UNIQUE_ID}/g")"
CATALOG_ID="${CATALOG_ID:-${CATALOG_K8S}}"
LOCATION="$( (grep -E '^[[:space:]]*location:' "${FIXTURE_DIR}/create.yaml" || true) | head -1 | awk '{print $2}' | sed "s/\${uniqueId}/${MV_UNIQUE_ID}/g")"
LOCATION="${LOCATION:-us-central1}"
DB_ID="db_${MV_UNIQUE_ID}"

EXPECTED_CATALOG_NAME="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/catalogs/${CATALOG_ID}"
CATALOG_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}"
CATALOGS_LIST_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs"
DB_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}"
CREATE_DB_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases?databaseId=${DB_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  # Clean up any leftover functional check database if created
  if [[ -n "${DB_ID:-}" ]]; then
    local del_db_url="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}"
    mv_rest cleanup cleanup-func-db DELETE "${del_db_url}" >/dev/null 2>&1 || true
  fi

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get biglakecatalog "${CATALOG_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BigLakeCatalog "${CATALOG_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-catalog GET "${CATALOG_URL}")"
  # Live GCP returns 403 PermissionDenied ("or it may not exist") when catalog does not exist
  if [[ "${code}" == "404" || "${code}" == "403" ]]; then
    mv_record cleanup "no leaked GCP resources (catalog gone)" PASS cloud/cleanup-leakcheck-catalog.json "HTTP ${code}"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (catalog gone)" FAIL cloud/cleanup-leakcheck-catalog.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${CATALOG_URL}"
  else
    mv_record cleanup "no leaked GCP resources (catalog gone)" FAIL cloud/cleanup-leakcheck-catalog.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${CATALOG_URL}"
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
mv_enable_apis setup biglake.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "no dependencies required for BigLakeCatalog"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create BigLakeCatalog "${CATALOG_K8S}" 300
SNAP="$(mv_snapshot create BigLakeCatalog "${CATALOG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create catalog "${CATALOG_URL}" 200
mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-catalog.json" '.name | split("/")[3]' "${LOCATION}"
mv_expect_jq create "cloud catalog ID matches spec" "${MV_RUN_DIR}/cloud/create-catalog.json" '.name | split("/")[5]' "${CATALOG_ID}"
mv_expect_jq create "cloud name has project number" "${MV_RUN_DIR}/cloud/create-catalog.json" \
  '([.name | split("/")[1]] | .[0] == "'"${GCP_PROJECT_NUMBER}"'" or .[0] == "'"${GCP_PROJECT_ID}"'") | tostring' "true"
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-catalog.json" '.name' "${EXPECTED_CATALOG_NAME}"
mv_expect_jq create "cloud createTime is populated" "${MV_RUN_DIR}/cloud/create-catalog.json" '(.createTime != null and .createTime != "") | tostring' "true"
mv_expect_jq create "cloud updateTime is populated" "${MV_RUN_DIR}/cloud/create-catalog.json" '(.updateTime != null and .updateTime != "") | tostring' "true"

# Verify through REST list endpoint
list_code="$(mv_rest create list-catalogs GET "${CATALOGS_LIST_URL}")"
mv_expect_http create "REST list catalogs returns 200" 200 "${list_code}" "cloud/create-list-catalogs.json"
FOUND_IN_LIST="$(jq -r --arg NAME "${EXPECTED_CATALOG_NAME}" '[.catalogs[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-catalogs.json")"
mv_expect_eq create "REST list catalogs contains the created catalog" "${EXPECTED_CATALOG_NAME}" "${FOUND_IN_LIST}" cloud/create-list-catalogs.json

# Record CLI note: gcloud biglake has hive/iceberg/delta-sharing commands but no v1 Metastore catalog CLI
mv_record create "cli describe" INFO "" "gcloud biglake only supports hive/iceberg/delta-sharing subcommands; no CLI surface exists for BigLake Metastore v1 catalogs; verified out of band via REST GET and LIST"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: Create a database in this catalog via BigLake v1 REST API
  DB_REQ_BODY='{"type":1,"hiveOptions":{"locationUri":"gs://validation-bucket/hive-db","parameters":{"env":"manual-validate"}}}'
  create_db_code="$(mv_rest create functional-create-db POST "${CREATE_DB_URL}" "${DB_REQ_BODY}")"
  mv_expect_http create "functional check: REST create database in catalog returns 200" 200 "${create_db_code}" "cloud/create-functional-create-db.json"
  mv_expect_jq create "functional check: database parent catalog matches" "${MV_RUN_DIR}/cloud/create-functional-create-db.json" \
    '.name | split("/")[5]' "${CATALOG_ID}"

  # Verify database can be retrieved from catalog
  get_db_code="$(mv_rest create functional-get-db GET "${DB_URL}")"
  mv_expect_http create "functional check: REST get database returns 200" 200 "${get_db_code}" "cloud/create-functional-get-db.json"

  # Delete the database so the catalog can be deleted later
  del_db_code="$(mv_rest create functional-delete-db DELETE "${DB_URL}")"
  mv_expect_http create "functional check: REST delete database returns 200" 200 "${del_db_code}" "cloud/create-functional-delete-db.json"

  # Wait for functional database to be gone (live GCP returns 403 PermissionDenied for non-existent databases)
  start_db=$(date +%s)
  while :; do
    del_db_poll="$(mv_rest create functional-db-gone GET "${DB_URL}")"
    if [[ "${del_db_poll}" == "403" || "${del_db_poll}" == "404" ]]; then
      break
    fi
    (($(date +%s) - start_db > 120)) && break
    sleep 5
  done
  if [[ "${del_db_poll}" == "403" || "${del_db_poll}" == "404" ]]; then
    mv_record create "functional check: REST GET functional-db-gone returns 403/404" PASS "cloud/create-functional-db-gone.json" "HTTP ${del_db_poll} (database deleted; live GCP returns 403 for non-existent databases)"
  else
    mv_record create "functional check: REST GET functional-db-gone returns 403/404" FAIL "cloud/create-functional-db-gone.json" "HTTP ${del_db_poll}"
  fi

  # Also confirm database is absent from the catalog's database list
  list_dbs_url="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases"
  list_db_code="$(mv_rest create functional-list-dbs GET "${list_dbs_url}")"
  mv_expect_http create "functional check: REST list databases responds 200 after delete" 200 "${list_db_code}" "cloud/create-functional-list-dbs.json"
  found_db="$(jq -r --arg ID "${DB_ID}" '[.databases[]? | select(.name | endswith("/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/create-functional-list-dbs.json")"
  mv_expect_eq create "functional check: database no longer in catalog list" "" "${found_db}" cloud/create-functional-list-dbs.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigLakeCatalog "${CATALOG_K8S}" 300
  SNAP="$(mv_snapshot update BigLakeCatalog "${CATALOG_K8S}")"
  mv_expect_jq update "k8s generation advanced" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update catalog "${CATALOG_URL}" 200
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (BigLakeCatalog has no mutable spec fields and no update method in GCP API); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigLakeCatalog "${CATALOG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigLakeCatalog "${CATALOG_K8S}" 300

# Live GCP returns 403 Forbidden with PermissionDenied for non-existent catalogs
start=$(date +%s)
while :; do
  del_code="$(mv_rest delete catalog-gone GET "${CATALOG_URL}")"
  if [[ "${del_code}" == "403" || "${del_code}" == "404" ]]; then
    break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done
if [[ "${del_code}" == "403" || "${del_code}" == "404" ]]; then
  mv_record delete "REST GET catalog-gone returns 403/404" PASS "cloud/delete-catalog-gone.json" "HTTP ${del_code} (catalog deleted; live GCP returns 403 PermissionDenied for non-existent catalogs)"
else
  mv_record delete "REST GET catalog-gone returns 403/404" FAIL "cloud/delete-catalog-gone.json" "HTTP ${del_code}"
fi

# Also confirm catalog is absent from the catalog list
del_list_code="$(mv_rest delete list-catalogs-after-delete GET "${CATALOGS_LIST_URL}")"
mv_expect_http delete "REST list catalogs responds 200 after delete" 200 "${del_list_code}" "cloud/delete-list-catalogs-after-delete.json"
FOUND_AFTER_DEL="$(jq -r --arg NAME "${EXPECTED_CATALOG_NAME}" '[.catalogs[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-catalogs-after-delete.json")"
mv_expect_eq delete "REST list catalogs no longer contains deleted catalog" "" "${FOUND_AFTER_DEL}" cloud/delete-list-catalogs-after-delete.json

# Cloud Audit Logs check:
# Note: For BigLake v1, DeleteCatalog logs on catalogs/${CATALOG_ID}.
# If functional database check ran, CreateDatabase and DeleteDatabase also log on catalogs/${CATALOG_ID}.
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_expect_audit delete audit-catalog "catalogs/${CATALOG_ID}" \
    "CreateDatabase,DeleteDatabase,DeleteCatalog"
else
  mv_expect_audit delete audit-catalog "catalogs/${CATALOG_ID}" \
    "DeleteCatalog"
fi

# Verify CreateCatalog was logged for this catalog in Cloud Audit Logs
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"biglake.googleapis.com\" AND protoPayload.request.catalogId=\"${CATALOG_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
CREATE_ENTRIES="$(gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${CREATE_ENTRIES}" >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
CREATE_METHOD="$(echo "${CREATE_ENTRIES}" | jq -r '.[0].protoPayload.methodName | split(".") | last // empty' 2>/dev/null || true)"
mv_expect_eq delete "audit log write call CreateCatalog on catalog" "CreateCatalog" "${CREATE_METHOD}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_log "teardown dependencies"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
