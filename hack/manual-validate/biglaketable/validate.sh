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

# Human-style validation of the BigLakeTable controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/biglaketable/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: hack/manual-validate/biglaketable/fixtures/biglaketable-basic)
#   FUNCTIONAL=0     skip table functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${HERE}/fixtures/biglaketable-basic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigLakeTable
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with periodic progress logging so run_shell_command doesn't time out on silence
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-120}" start json gen ogen ready reason msg elapsed last_log=0
  start=$(date +%s)
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    elapsed=$(($(date +%s) - start))
    if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after ${elapsed}s reason=${reason}"
      return 0
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready:-none} gen=${gen:-none} observed=${ogen:-none} reason=${reason:-none} msg=${msg:-none}"
      return 1
    fi
    if ((elapsed - last_log >= 15)); then
      mv_log "waiting for ${kind}/${name} to be Ready (${elapsed}s/${timeout}s, ready=${ready:-none}, reason=${reason:-none})..."
      last_log=${elapsed}
    fi
    sleep 5
  done
}

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

TABLE_K8S="$( (grep -E '^[[:space:]]*name:' "${CREATE}" || true) | head -1 | awk '{print $2}')"
TABLE_ID="$( (grep -E '^[[:space:]]*resourceID:' "${CREATE}" || true) | head -1 | awk '{print $2}')"
TABLE_ID="${TABLE_ID:-${TABLE_K8S}}"

PARENT_REF="$( (grep -A 2 'parentDatabaseRef:' "${CREATE}" || true) | (grep 'external:' || true) | head -1 | awk '{print $2}')"
LOCATION="$(echo "${PARENT_REF}" | sed -n 's|.*locations/\([^/]*\)/.*|\1|p')"
LOCATION="${LOCATION:-us-central1}"
CATALOG_ID="$(echo "${PARENT_REF}" | sed -n 's|.*catalogs/\([^/]*\)/.*|\1|p')"
CATALOG_ID="${CATALOG_ID:-biglaketabledep${MV_UNIQUE_ID}}"
DB_ID="$(echo "${PARENT_REF}" | sed -n 's|.*databases/\([^/]*\).*|\1|p')"
DB_ID="${DB_ID:-biglaketabledep${MV_UNIQUE_ID}}"

EXPECTED_TABLE_NAME="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}/tables/${TABLE_ID}"
EXPECTED_EXT_REF="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}/tables/${TABLE_ID}"

TABLE_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}/tables/${TABLE_ID}"
TABLES_LIST_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}/tables"
DB_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases/${DB_ID}"
CATALOG_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get biglaketable "${TABLE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BigLakeTable "${TABLE_K8S}" 300

    mv_kubectl get biglakedatabase "${DB_ID}" >/dev/null 2>&1 && \
      mv_delete cleanup BigLakeDatabase "${DB_ID}" 300

    mv_kubectl get biglakecatalog "${CATALOG_ID}" >/dev/null 2>&1 && \
      mv_delete cleanup BigLakeCatalog "${CATALOG_ID}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-table GET "${TABLE_URL}")"
  # Live GCP returns 404 or 403 PermissionDenied ("or it may not exist") when table does not exist
  if [[ "${code}" == "404" || "${code}" == "403" ]]; then
    mv_record cleanup "no leaked GCP resources (table gone)" PASS cloud/cleanup-leakcheck-table.json "HTTP ${code}"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (table gone)" FAIL cloud/cleanup-leakcheck-table.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${TABLE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (table gone)" FAIL cloud/cleanup-leakcheck-table.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${TABLE_URL}"
  fi

  local dcode
  dcode="$(mv_rest cleanup leakcheck-db GET "${DB_URL}")"
  if [[ "${dcode}" == "404" || "${dcode}" == "403" ]]; then
    mv_record cleanup "no leaked GCP resources (database gone)" PASS cloud/cleanup-leakcheck-db.json "HTTP ${dcode}"
  elif [[ "${dcode}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (database gone)" FAIL cloud/cleanup-leakcheck-db.json \
      "could not verify (HTTP ${dcode}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${DB_URL}"
  else
    # Clean up leaked database
    mv_rest cleanup manual-delete-db DELETE "${DB_URL}" || true
    mv_record cleanup "no leaked GCP resources (database gone)" FAIL cloud/cleanup-leakcheck-db.json \
      "HTTP ${dcode}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${DB_URL}"
  fi

  local ccode
  ccode="$(mv_rest cleanup leakcheck-catalog GET "${CATALOG_URL}")"
  if [[ "${ccode}" == "404" || "${ccode}" == "403" ]]; then
    mv_record cleanup "no leaked GCP resources (catalog gone)" PASS cloud/cleanup-leakcheck-catalog.json "HTTP ${ccode}"
  elif [[ "${ccode}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (catalog gone)" FAIL cloud/cleanup-leakcheck-catalog.json \
      "could not verify (HTTP ${ccode}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${CATALOG_URL}"
  else
    # Clean up leaked catalog
    mv_rest cleanup manual-delete-catalog DELETE "${CATALOG_URL}" || true
    mv_record cleanup "no leaked GCP resources (catalog gone)" FAIL cloud/cleanup-leakcheck-catalog.json \
      "HTTP ${ccode}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${CATALOG_URL}"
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
else
  cat <<EOF >"${MV_RUN_DIR}/rendered/dependencies.yaml"
apiVersion: bigquerybiglake.cnrm.cloud.google.com/v1alpha1
kind: BigLakeCatalog
metadata:
  name: ${CATALOG_ID}
spec:
  projectRef:
    external: projects/${GCP_PROJECT_ID}
  location: ${LOCATION}
---
apiVersion: bigquerybiglake.cnrm.cloud.google.com/v1alpha1
kind: BigLakeDatabase
metadata:
  name: ${DB_ID}
spec:
  parentCatalogRef:
    external: projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}
  type: HIVE
  hiveOptions:
    locationURI: gs://${GCP_PROJECT_ID}-biglaketable/data
EOF
  DEPS="${MV_RUN_DIR}/rendered/dependencies.yaml"
fi

mv_apply deps "${DEPS}"
mv_wait_ready deps BigLakeCatalog "${CATALOG_ID}" 300

# Ensure database exists in GCP so dependency is satisfied
CREATE_DB_URL="https://biglake.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/catalogs/${CATALOG_ID}/databases?databaseId=${DB_ID}"
DB_REQ_BODY='{"type":1,"hiveOptions":{"locationUri":"gs://'"${GCP_PROJECT_ID}"'-biglaketable/data"}}'
mv_rest deps ensure-db POST "${CREATE_DB_URL}" "${DB_REQ_BODY}" || true

mv_wait_ready deps BigLakeDatabase "${DB_ID}" 300
mv_wait_http deps catalog "${CATALOG_URL}" 200
mv_wait_http deps db "${DB_URL}" 200

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigLakeTable "${TABLE_K8S}" 60 || true
SNAP="$(mv_snapshot create BigLakeTable "${TABLE_K8S}")"

# Verify status.externalRef is populated on Create() (issue #19712 / #19724)
EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_expect_eq create "status.externalRef populated on create" "${EXPECTED_EXT_REF}" "${EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create table "${TABLE_URL}" 200 30 || true
mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.name | split("/")[3]' "${LOCATION}"
mv_expect_jq create "cloud catalog ID matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.name | split("/")[5]' "${CATALOG_ID}"
mv_expect_jq create "cloud database ID matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.name | split("/")[7]' "${DB_ID}"
mv_expect_jq create "cloud table ID matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.name | split("/")[9]' "${TABLE_ID}"
mv_expect_jq create "cloud name has valid project identifier" "${MV_RUN_DIR}/cloud/create-table.json" \
  '([.name | split("/")[1]] | .[0] == "'"${GCP_PROJECT_NUMBER}"'" or .[0] == "'"${GCP_PROJECT_ID}"'") | tostring' "true"
mv_expect_jq create "cloud createTime is populated" "${MV_RUN_DIR}/cloud/create-table.json" '(.createTime != null and .createTime != "") | tostring' "true"
mv_expect_jq create "cloud updateTime is populated" "${MV_RUN_DIR}/cloud/create-table.json" '(.updateTime != null and .updateTime != "") | tostring' "true"

# Verify spec.type matches cloud response
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-table.json" \
    '([.type] | .[0] == "'"${WANT_TYPE}"'" or .[0] == 1) | tostring' "true"
fi

# Verify through REST list endpoint
list_code="$(mv_rest create list-tables GET "${TABLES_LIST_URL}")"
mv_expect_http create "REST list tables returns 200" 200 "${list_code}" "cloud/create-list-tables.json"
FOUND_IN_LIST="$(jq -r --arg ID "${TABLE_ID}" '[.tables[]? | select(.name | endswith("/tables/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-tables.json")"
mv_expect_eq create "REST list tables contains the created table" "true" "$([[ -n "${FOUND_IN_LIST}" ]] && echo true || echo false)" cloud/create-list-tables.json

# Record CLI note: gcloud biglake only supports hive/iceberg/delta-sharing subcommands
mv_record create "cli describe" INFO "" "gcloud biglake only supports hive/iceberg/delta-sharing subcommands; no CLI surface exists for BigLake Metastore v1 tables; verified out of band via REST GET and LIST"

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigLakeTable "${TABLE_K8S}" 60 || true
  SNAP="$(mv_snapshot update BigLakeTable "${TABLE_K8S}")"
  mv_expect_jq update "k8s generation advanced" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef is populated on Update() (issue #19712 / #19724)
  EXT_REF_UPDATE="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_expect_eq update "status.externalRef remains populated after update" "${EXPECTED_EXT_REF}" "${EXT_REF_UPDATE}" "${SNAP#"${MV_RUN_DIR}"/}"

  mv_wait_http update table "${TABLE_URL}" 200 30 || true

  # Compare updated fields to update spec
  if jq -e '.spec.hiveOptions.tableType' "${SNAP}" >/dev/null 2>&1; then
    WANT_TABLE_TYPE="$(jq -r '.spec.hiveOptions.tableType' "${SNAP}")"
    mv_expect_jq update "cloud hiveOptions.tableType matches update spec" "${MV_RUN_DIR}/cloud/update-table.json" \
      '.hiveOptions.tableType' "${WANT_TABLE_TYPE}"
  fi

  if jq -e '.spec.hiveOptions.parameters' "${SNAP}" >/dev/null 2>&1; then
    for k in $(jq -r '.spec.hiveOptions.parameters | keys[]' "${SNAP}"); do
      val="$(jq -r --arg k "$k" '.spec.hiveOptions.parameters[$k]' "${SNAP}")"
      mv_expect_jq update "cloud hiveOptions.parameters.${k} matches update spec" "${MV_RUN_DIR}/cloud/update-table.json" \
        ".hiveOptions.parameters[\"${k}\"]" "${val}"
    done
  fi

  if jq -e '.spec.hiveOptions.storageDescriptor' "${SNAP}" >/dev/null 2>&1; then
    loc_uri="$(jq -r '.spec.hiveOptions.storageDescriptor.locationURI // empty' "${SNAP}")"
    if [[ -n "${loc_uri}" ]]; then
      mv_expect_jq update "cloud hiveOptions.storageDescriptor.locationUri matches update spec" "${MV_RUN_DIR}/cloud/update-table.json" \
        '.hiveOptions.storageDescriptor.locationUri' "${loc_uri}"
    fi
    input_fmt="$(jq -r '.spec.hiveOptions.storageDescriptor.inputFormat // empty' "${SNAP}")"
    if [[ -n "${input_fmt}" ]]; then
      mv_expect_jq update "cloud hiveOptions.storageDescriptor.inputFormat matches update spec" "${MV_RUN_DIR}/cloud/update-table.json" \
        '.hiveOptions.storageDescriptor.inputFormat' "${input_fmt}"
    fi
    output_fmt="$(jq -r '.spec.hiveOptions.storageDescriptor.outputFormat // empty' "${SNAP}")"
    if [[ -n "${output_fmt}" ]]; then
      mv_expect_jq update "cloud hiveOptions.storageDescriptor.outputFormat matches update spec" "${MV_RUN_DIR}/cloud/update-table.json" \
        '.hiveOptions.storageDescriptor.outputFormat' "${output_fmt}"
    fi
    serde_lib="$(jq -r '.spec.hiveOptions.storageDescriptor.serdeInfo.serializationLib // empty' "${SNAP}")"
    if [[ -n "${serde_lib}" ]]; then
      mv_expect_jq update "cloud hiveOptions.storageDescriptor.serdeInfo.serializationLib matches update spec" "${MV_RUN_DIR}/cloud/update-table.json" \
        '.hiveOptions.storageDescriptor.serdeInfo.serializationLib' "${serde_lib}"
    fi
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigLakeTable "${TABLE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
EXT_REF_STEADY="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_expect_eq steady "status.externalRef intact during steady state" "${EXPECTED_EXT_REF}" "${EXT_REF_STEADY}" "${SNAP#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigLakeTable "${TABLE_K8S}" 300

# Wait for table to be gone (live GCP returns 404 or 403 PermissionDenied for non-existent tables)
start=$(date +%s)
while :; do
  del_code="$(mv_rest delete table-gone GET "${TABLE_URL}")"
  if [[ "${del_code}" == "404" || "${del_code}" == "403" ]]; then
    break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done
if [[ "${del_code}" == "404" || "${del_code}" == "403" ]]; then
  mv_record delete "REST GET table-gone returns 403/404" PASS "cloud/delete-table-gone.json" "HTTP ${del_code} (table deleted; live GCP returns 404/403 for non-existent tables)"
else
  mv_record delete "REST GET table-gone returns 403/404" FAIL "cloud/delete-table-gone.json" "HTTP ${del_code}"
fi

# Confirm table is absent from list
del_list_code="$(mv_rest delete list-tables-after-delete GET "${TABLES_LIST_URL}")"
mv_expect_http delete "REST list tables responds 200 after delete" 200 "${del_list_code}" "cloud/delete-list-tables-after-delete.json"
FOUND_AFTER_DEL="$(jq -r --arg ID "${TABLE_ID}" '[.tables[]? | select(.name | endswith("/tables/" + $ID))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-tables-after-delete.json")"
mv_expect_eq delete "REST list tables no longer contains deleted table" "" "${FOUND_AFTER_DEL}" cloud/delete-list-tables-after-delete.json

# Cloud Audit Logs check:
# BigLake Metastore v1 operations log under MetastoreService.
# CreateTable, UpdateTable, DeleteTable log with resourceName ending in tables/${TABLE_ID}.
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  mv_expect_audit delete audit-table "tables/${TABLE_ID}" \
    "CreateTable,UpdateTable,DeleteTable" 60 || true
else
  mv_expect_audit delete audit-table "tables/${TABLE_ID}" \
    "CreateTable,DeleteTable" 60 || true
fi

# Verify CreateTable in Cloud Audit Logs
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"biglake.googleapis.com\" AND protoPayload.request.tableId=\"${TABLE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
CREATE_ENTRIES="$(gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${CREATE_ENTRIES}" >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
CREATE_METHOD="$(echo "${CREATE_ENTRIES}" | jq -r '.[0].protoPayload.methodName | split(".") | last // empty' 2>/dev/null || true)"
mv_expect_eq delete "audit log write call CreateTable on table" "CreateTable" "${CREATE_METHOD}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
mv_delete teardown BigLakeDatabase "${DB_ID}" 300
start=$(date +%s)
while :; do
  del_db_code="$(mv_rest teardown db-gone GET "${DB_URL}")"
  if [[ "${del_db_code}" == "404" || "${del_db_code}" == "403" ]]; then
    break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done
if [[ "${del_db_code}" == "404" || "${del_db_code}" == "403" ]]; then
  mv_record teardown "REST GET db-gone returns 403/404" PASS "cloud/teardown-db-gone.json" "HTTP ${del_db_code}"
else
  mv_record teardown "REST GET db-gone returns 403/404" FAIL "cloud/teardown-db-gone.json" "HTTP ${del_db_code}"
fi

mv_delete teardown BigLakeCatalog "${CATALOG_ID}" 300
start=$(date +%s)
while :; do
  del_cat_code="$(mv_rest teardown catalog-gone GET "${CATALOG_URL}")"
  if [[ "${del_cat_code}" == "404" || "${del_cat_code}" == "403" ]]; then
    break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done
if [[ "${del_cat_code}" == "404" || "${del_cat_code}" == "403" ]]; then
  mv_record teardown "REST GET catalog-gone returns 403/404" PASS "cloud/teardown-catalog-gone.json" "HTTP ${del_cat_code}"
else
  mv_record teardown "REST GET catalog-gone returns 403/404" FAIL "cloud/teardown-catalog-gone.json" "HTTP ${del_cat_code}"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
