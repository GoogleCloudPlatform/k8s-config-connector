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

# Human-style validation of the BigQueryTable direct controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigquerytable/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/bigquery/v1beta1/bigquerytable/bigquerytable-full-direct)
#   FUNCTIONAL=1     run functional check (insert rows + query via bq CLI)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigquery/v1beta1/bigquerytable/bigquerytable-full-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryTable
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
TBL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
TBL_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TBL_ID="${TBL_ID:-${TBL_K8S}}"

LOCATION="us-central1"
BQ="https://bigquery.googleapis.com/bigquery/v2/projects/${GCP_PROJECT_ID}"
BT_ADMIN="https://bigtableadmin.googleapis.com/v2/projects/${GCP_PROJECT_ID}"

KEYRING_K8S=""
CRYPTOKEY_K8S=""
SVCID_K8S=""
IAMPOLICY_K8S=""
IAMSA_K8S=""
DS_K8S=""
DS_ID=""
REF_TBL_K8S=""
REF_TBL_ID=""
BT_INSTANCE_K8S=""
BT_INSTANCE_ID=""
BT_TABLE_K8S=""
BT_TABLE_ID=""

if [[ -n "${DEPS}" ]]; then
  KEYRING_K8S="$(grep -A 5 'kind:[[:space:]]*KMSKeyRing' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  CRYPTOKEY_K8S="$(grep -A 5 'kind:[[:space:]]*KMSCryptoKey' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  SVCID_K8S="$(grep -A 5 'kind:[[:space:]]*ServiceIdentity' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  IAMPOLICY_K8S="$(grep -A 5 'kind:[[:space:]]*IAMPolicy' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  IAMSA_K8S="$(grep -A 5 'kind:[[:space:]]*IAMServiceAccount' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  DS_K8S="$(grep -A 5 'kind:[[:space:]]*BigQueryDataset' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  DS_ID="$(grep -A 10 'kind:[[:space:]]*BigQueryDataset' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
  DS_ID="${DS_ID:-${DS_K8S}}"
  REF_TBL_K8S="$(grep -A 5 'kind:[[:space:]]*BigQueryTable' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  REF_TBL_ID="$(grep -A 10 'kind:[[:space:]]*BigQueryTable' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
  REF_TBL_ID="${REF_TBL_ID:-${REF_TBL_K8S}}"
  BT_INSTANCE_K8S="$(grep -A 5 'kind:[[:space:]]*BigtableInstance' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  BT_INSTANCE_ID="$(grep -A 10 'kind:[[:space:]]*BigtableInstance' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
  BT_INSTANCE_ID="${BT_INSTANCE_ID:-${BT_INSTANCE_K8S}}"
  BT_TABLE_K8S="$(grep -A 5 'kind:[[:space:]]*BigtableTable' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  BT_TABLE_ID="$(grep -A 10 'kind:[[:space:]]*BigtableTable' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
  BT_TABLE_ID="${BT_TABLE_ID:-${BT_TABLE_K8S}}"
fi

DS_URL="${BQ}/datasets/${DS_ID}"
TBL_URL="${DS_URL}/tables/${TBL_ID}"
REF_TBL_URL="${DS_URL}/tables/${REF_TBL_ID}"

BT_INSTANCE_URL=""
BT_TABLE_URL=""
if [[ -n "${BT_INSTANCE_ID}" ]]; then
  BT_INSTANCE_URL="${BT_ADMIN}/instances/${BT_INSTANCE_ID}"
fi
if [[ -n "${BT_TABLE_ID}" && -n "${BT_INSTANCE_ID}" ]]; then
  BT_TABLE_URL="${BT_INSTANCE_URL}/tables/${BT_TABLE_ID}"
fi

KMS_BASE="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
KEYRING_URL="${KMS_BASE}/keyRings/${KEYRING_K8S}"
CRYPTOKEY_URL="${KEYRING_URL}/cryptoKeys/${CRYPTOKEY_K8S}"
EXPECTED_KMS_KEY="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${CRYPTOKEY_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigquerytable "${TBL_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryTable "${TBL_K8S}" 300
    if [[ -n "${REF_TBL_K8S}" ]]; then
      mv_kubectl get bigquerytable "${REF_TBL_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryTable "${REF_TBL_K8S}" 300
    fi
    if [[ -n "${DS_K8S}" ]]; then
      mv_kubectl get bigquerydataset "${DS_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryDataset "${DS_K8S}" 300
    fi
    if [[ -n "${BT_TABLE_K8S}" ]]; then
      mv_kubectl get bigtabletable "${BT_TABLE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableTable "${BT_TABLE_K8S}" 300
    fi
    if [[ -n "${BT_INSTANCE_K8S}" ]]; then
      mv_kubectl get bigtableinstance "${BT_INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableInstance "${BT_INSTANCE_K8S}" 300
    fi
    if [[ -n "${IAMSA_K8S}" ]]; then
      mv_kubectl get iamserviceaccount "${IAMSA_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMServiceAccount "${IAMSA_K8S}" 300
    fi
    if [[ -n "${IAMPOLICY_K8S}" ]]; then
      mv_kubectl get iampolicy "${IAMPOLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicy "${IAMPOLICY_K8S}" 300
    fi
    if [[ -n "${SVCID_K8S}" ]]; then
      mv_kubectl get serviceidentity "${SVCID_K8S}" >/dev/null 2>&1 && mv_delete cleanup ServiceIdentity "${SVCID_K8S}" 300
    fi
    if [[ -n "${CRYPTOKEY_K8S}" ]]; then
      mv_kubectl get kmscryptokey "${CRYPTOKEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    fi
    if [[ -n "${KEYRING_K8S}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-table GET "${TBL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (table gone)" PASS cloud/cleanup-leakcheck-table.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (table gone)" FAIL cloud/cleanup-leakcheck-table.json \
      "could not verify (HTTP ${code}); check manually: bq show ${GCP_PROJECT_ID}:${DS_ID}.${TBL_ID}"
  else
    mv_record cleanup "no leaked GCP resources (table gone)" FAIL cloud/cleanup-leakcheck-table.json \
      "HTTP ${code}; clean up manually: bq rm -f -t ${GCP_PROJECT_ID}:${DS_ID}.${TBL_ID}"
  fi

  if [[ -n "${REF_TBL_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-ref-table GET "${REF_TBL_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (ref table gone)" PASS cloud/cleanup-leakcheck-ref-table.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (ref table gone)" FAIL cloud/cleanup-leakcheck-ref-table.json \
        "could not verify (HTTP ${code}); check manually: bq show ${GCP_PROJECT_ID}:${DS_ID}.${REF_TBL_ID}"
    else
      mv_record cleanup "no leaked GCP resources (ref table gone)" FAIL cloud/cleanup-leakcheck-ref-table.json \
        "HTTP ${code}; clean up manually: bq rm -f -t ${GCP_PROJECT_ID}:${DS_ID}.${REF_TBL_ID}"
    fi
  fi

  if [[ -n "${DS_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-dataset GET "${DS_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "could not verify (HTTP ${code}); check manually: bq show ${GCP_PROJECT_ID}:${DS_ID}"
    else
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "HTTP ${code}; clean up manually: bq rm -r -f -d ${GCP_PROJECT_ID}:${DS_ID}"
    fi
  fi

  if [[ -n "${BT_TABLE_K8S}" && -n "${BT_TABLE_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-bigtable-table GET "${BT_TABLE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bigtable table gone)" PASS cloud/cleanup-leakcheck-bigtable-table.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bigtable table gone)" FAIL cloud/cleanup-leakcheck-bigtable-table.json \
        "could not verify (HTTP ${code}); check manually: gcloud bigtable instances tables describe ${BT_TABLE_ID} --instance=${BT_INSTANCE_ID}"
    else
      mv_record cleanup "no leaked GCP resources (bigtable table gone)" FAIL cloud/cleanup-leakcheck-bigtable-table.json \
        "HTTP ${code}; clean up manually: gcloud bigtable instances tables delete ${BT_TABLE_ID} --instance=${BT_INSTANCE_ID} --quiet"
    fi
  fi

  if [[ -n "${BT_INSTANCE_K8S}" && -n "${BT_INSTANCE_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-bigtable-instance GET "${BT_INSTANCE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bigtable instance gone)" PASS cloud/cleanup-leakcheck-bigtable-instance.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bigtable instance gone)" FAIL cloud/cleanup-leakcheck-bigtable-instance.json \
        "could not verify (HTTP ${code}); check manually: gcloud bigtable instances describe ${BT_INSTANCE_ID}"
    else
      mv_record cleanup "no leaked GCP resources (bigtable instance gone)" FAIL cloud/cleanup-leakcheck-bigtable-instance.json \
        "HTTP ${code}; clean up manually: gcloud bigtable instances delete ${BT_INSTANCE_ID} --quiet"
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

# Functional check helper: query the table via bq CLI
query_row() {
  local phase="$1" label="$2"
  local rpf
  rpf="$(jq -r '.spec.requirePartitionFilter // false' "${SNAP}")"
  local query="SELECT name FROM \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\`"
  if [[ "${rpf}" == "true" ]]; then
    query="${query} WHERE date = CURRENT_DATE()"
  fi
  mv_cli "${phase}" "${label}" -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
    --use_legacy_sql=false --format=json "${query}" || true
  local rows
  rows="$(grep -m1 '^\[' "${MV_RUN_DIR}/cloud/${phase}-${label}.txt" || true)"
  echo "${rows:-[]}" | jq -r '.[0].name // "<none>"' 2>/dev/null || echo "<unparseable>"
}

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup bigquery.googleapis.com cloudkms.googleapis.com iam.googleapis.com serviceusage.googleapis.com logging.googleapis.com bigtable.googleapis.com bigtableadmin.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${SVCID_K8S}" ]]; then
    mv_wait_ready deps ServiceIdentity "${SVCID_K8S}" 300
  fi
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
    mv_wait_http deps keyring "${KEYRING_URL}" 200
  fi
  if [[ -n "${CRYPTOKEY_K8S}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    mv_wait_http deps cryptokey "${CRYPTOKEY_URL}" 200
  fi
  if [[ -n "${IAMPOLICY_K8S}" ]]; then
    mv_wait_ready deps IAMPolicy "${IAMPOLICY_K8S}" 300
  fi
  if [[ -n "${IAMSA_K8S}" ]]; then
    mv_wait_ready deps IAMServiceAccount "${IAMSA_K8S}" 300
  fi
  if [[ -n "${DS_K8S}" ]]; then
    mv_wait_ready deps BigQueryDataset "${DS_K8S}" 300
    mv_wait_http deps dataset "${DS_URL}" 200
  fi
  if [[ -n "${REF_TBL_K8S}" ]]; then
    mv_wait_ready deps BigQueryTable "${REF_TBL_K8S}" 300
    mv_wait_http deps ref-table "${REF_TBL_URL}" 200
  fi
  if [[ -n "${BT_INSTANCE_K8S}" ]]; then
    mv_wait_ready deps BigtableInstance "${BT_INSTANCE_K8S}" 300
    mv_wait_http deps bt-instance "${BT_INSTANCE_URL}" 200
  fi
  if [[ -n "${BT_TABLE_K8S}" ]]; then
    mv_wait_ready deps BigtableTable "${BT_TABLE_K8S}" 300
    mv_wait_http deps bt-table "${BT_TABLE_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryTable "${TBL_K8S}" 300
SNAP="$(mv_snapshot create BigQueryTable "${TBL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create table "${TBL_URL}" 200
mv_expect_jq create "cloud tableId matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.tableReference.tableId' "${TBL_ID}"
mv_expect_jq create "cloud datasetId matches datasetRef" "${MV_RUN_DIR}/cloud/create-table.json" '.tableReference.datasetId' "${DS_ID}"

WANT_FN="$(jq -r '.spec.friendlyName // empty' "${SNAP}")"
if [[ -n "${WANT_FN}" ]]; then
  mv_expect_jq create "cloud friendlyName matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.friendlyName' "${WANT_FN}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.description' "${WANT_DESC}"
fi

WANT_L1="$(jq -r '.spec.labels["spec-label-key1"] // empty' "${SNAP}")"
if [[ -n "${WANT_L1}" ]]; then
  mv_expect_jq create "cloud label spec-label-key1 matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.labels["spec-label-key1"]' "${WANT_L1}"
fi
WANT_L2="$(jq -r '.spec.labels["spec-label-key2"] // empty' "${SNAP}")"
if [[ -n "${WANT_L2}" ]]; then
  mv_expect_jq create "cloud label spec-label-key2 matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.labels["spec-label-key2"]' "${WANT_L2}"
fi

WANT_TP_TYPE="$(jq -r '.spec.timePartitioning.type // empty' "${SNAP}")"
if [[ -n "${WANT_TP_TYPE}" ]]; then
  mv_expect_jq create "cloud timePartitioning.type matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.timePartitioning.type' "${WANT_TP_TYPE}"
  WANT_TP_FIELD="$(jq -r '.spec.timePartitioning.field // empty' "${SNAP}")"
  if [[ -n "${WANT_TP_FIELD}" ]]; then
    mv_expect_jq create "cloud timePartitioning.field matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.timePartitioning.field' "${WANT_TP_FIELD}"
  fi
  WANT_TP_EXP="$(jq -r '(.spec.timePartitioning.expirationMs // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_TP_EXP}" ]]; then
    mv_expect_jq create "cloud timePartitioning.expirationMs matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.timePartitioning.expirationMs' "${WANT_TP_EXP}"
  fi
fi

WANT_RPF="$(jq -r '(.spec.requirePartitionFilter // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_RPF}" ]]; then
  mv_expect_jq create "cloud requirePartitionFilter matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '(.requirePartitionFilter // false) | tostring' "${WANT_RPF}"
fi

WANT_CLUSTERING="$(jq -r '[.spec.clustering[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_CLUSTERING}" ]]; then
  GOT_CLUSTERING="$(jq -r '[.clustering.fields[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-table.json")"
  mv_expect_eq create "cloud clustering fields match spec" "${WANT_CLUSTERING}" "${GOT_CLUSTERING}" cloud/create-table.json
fi

# Encryption: verify KMS key is configured (either explicitly or inherited from dataset)
if [[ -n "${CRYPTOKEY_K8S}" ]]; then
  mv_expect_jq create "cloud encryptionConfiguration.kmsKeyName matches KMS key" \
    "${MV_RUN_DIR}/cloud/create-table.json" '.encryptionConfiguration.kmsKeyName' "${EXPECTED_KMS_KEY}"
fi

WANT_EXP="$(jq -r '(.spec.expirationTime // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_EXP}" ]]; then
  mv_expect_jq create "cloud expirationTime matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '(.expirationTime // empty) | tostring' "${WANT_EXP}"
fi

WANT_PK="$(jq -r '[.spec.tableConstraints.primaryKey.columns[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_PK}" ]]; then
  GOT_PK="$(jq -r '[.tableConstraints.primaryKey.columns[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-table.json")"
  mv_expect_eq create "cloud tableConstraints primaryKey matches spec" "${WANT_PK}" "${GOT_PK}" cloud/create-table.json
fi

WANT_FK_COUNT="$(jq -r '[(.spec.tableConstraints.foreignKeys // [])[]] | length' "${SNAP}")"
if [[ "${WANT_FK_COUNT}" -gt 0 ]]; then
  mv_expect_jq create "cloud foreignKey count matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '[(.tableConstraints.foreignKeys // [])[]] | length' "${WANT_FK_COUNT}"
  WANT_FK_NAME="$(jq -r '.spec.tableConstraints.foreignKeys[0].name' "${SNAP}")"
  mv_expect_jq create "cloud foreignKey name matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.tableConstraints.foreignKeys[0].name' "${WANT_FK_NAME}"
fi

WANT_SCHEMA="$(jq -r '.spec.schema // empty' "${SNAP}")"
if [[ -n "${WANT_SCHEMA}" ]]; then
  WANT_FIELDS_COUNT="$(jq -r '[(.spec.schema | fromjson)[]] | length' "${SNAP}")"
  mv_expect_jq create "cloud schema field count matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '[(.schema.fields // [])[]] | length' "${WANT_FIELDS_COUNT}"
  WANT_FIRST_FIELD="$(jq -r '[(.spec.schema | fromjson)[0].name] | .[0]' "${SNAP}")"
  mv_expect_jq create "cloud first schema field name matches spec" "${MV_RUN_DIR}/cloud/create-table.json" '.schema.fields[0].name' "${WANT_FIRST_FIELD}"
fi

# External data configuration and Bigtable options (#18941)
HAS_BT_OPTS="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions then "true" else "false" end' "${SNAP}")"
if [[ "${HAS_BT_OPTS}" == "true" ]]; then
  mv_expect_jq create "cloud externalDataConfiguration sourceFormat is BIGTABLE" \
    "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.sourceFormat' "BIGTABLE"

  WANT_IU="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.ignoreUnspecifiedColumnFamilies != null then (.spec.externalDataConfiguration.bigtableOptions.ignoreUnspecifiedColumnFamilies | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_IU}" ]]; then
    mv_expect_jq create "cloud bigtableOptions ignoreUnspecifiedColumnFamilies matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.ignoreUnspecifiedColumnFamilies // false) | tostring' "${WANT_IU}"
  fi

  WANT_RR="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.readRowkeyAsString != null then (.spec.externalDataConfiguration.bigtableOptions.readRowkeyAsString | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_RR}" ]]; then
    mv_expect_jq create "cloud bigtableOptions readRowkeyAsString matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.readRowkeyAsString // false) | tostring' "${WANT_RR}"
  fi

  WANT_OC="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.outputColumnFamiliesAsJson != null then (.spec.externalDataConfiguration.bigtableOptions.outputColumnFamiliesAsJson | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_OC}" ]]; then
    mv_expect_jq create "cloud bigtableOptions outputColumnFamiliesAsJson matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.outputColumnFamiliesAsJson // false) | tostring' "${WANT_OC}"
  fi

  WANT_CF_COUNT="$(jq -r '[(.spec.externalDataConfiguration.bigtableOptions.columnFamilies // [])[]] | length' "${SNAP}")"
  mv_expect_jq create "cloud bigtableOptions columnFamilies count matches spec" \
    "${MV_RUN_DIR}/cloud/create-table.json" '[(.externalDataConfiguration.bigtableOptions.columnFamilies // [])[]] | length' "${WANT_CF_COUNT}"

  # Family 1
  WANT_CF1_ID="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].familyID' "${SNAP}")"
  mv_expect_jq create "cloud bigtableOptions family1 familyId matches spec" \
    "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].familyId' "${WANT_CF1_ID}"
  WANT_CF1_TYPE="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].type // empty' "${SNAP}")"
  if [[ -n "${WANT_CF1_TYPE}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 type matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].type' "${WANT_CF1_TYPE}"
  fi
  WANT_CF1_ENC="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].encoding // empty' "${SNAP}")"
  if [[ -n "${WANT_CF1_ENC}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 encoding matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].encoding' "${WANT_CF1_ENC}"
  fi
  WANT_CF1_ORL="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].onlyReadLatest | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_CF1_ORL}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 onlyReadLatest matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[0].onlyReadLatest // false) | tostring' "${WANT_CF1_ORL}"
  fi

  # Family 1 Columns
  WANT_COL1_QE="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].qualifierEncoded // empty' "${SNAP}")"
  if [[ -n "${WANT_COL1_QE}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col1 qualifierEncoded matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].qualifierEncoded' "${WANT_COL1_QE}"
  fi
  WANT_COL1_FN="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].fieldName // empty' "${SNAP}")"
  if [[ -n "${WANT_COL1_FN}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col1 fieldName matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].fieldName' "${WANT_COL1_FN}"
  fi
  WANT_COL1_TYPE="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].type // empty' "${SNAP}")"
  if [[ -n "${WANT_COL1_TYPE}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col1 type matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].type' "${WANT_COL1_TYPE}"
  fi
  WANT_COL1_ENC="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].encoding // empty' "${SNAP}")"
  if [[ -n "${WANT_COL1_ENC}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col1 encoding matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].encoding' "${WANT_COL1_ENC}"
  fi
  WANT_COL1_ORL="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].onlyReadLatest | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_COL1_ORL}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col1 onlyReadLatest matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].onlyReadLatest // false) | tostring' "${WANT_COL1_ORL}"
  fi

  WANT_COL2_QS="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].qualifierString // empty' "${SNAP}")"
  if [[ -n "${WANT_COL2_QS}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col2 qualifierString matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].qualifierString' "${WANT_COL2_QS}"
  fi
  WANT_COL2_FN="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].fieldName // empty' "${SNAP}")"
  if [[ -n "${WANT_COL2_FN}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col2 fieldName matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].fieldName' "${WANT_COL2_FN}"
  fi
  WANT_COL2_TYPE="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].type // empty' "${SNAP}")"
  if [[ -n "${WANT_COL2_TYPE}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col2 type matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].type' "${WANT_COL2_TYPE}"
  fi
  WANT_COL2_ENC="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].encoding // empty' "${SNAP}")"
  if [[ -n "${WANT_COL2_ENC}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col2 encoding matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].encoding' "${WANT_COL2_ENC}"
  fi
  WANT_COL2_ORL="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].onlyReadLatest | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_COL2_ORL}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family1 col2 onlyReadLatest matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].onlyReadLatest // false) | tostring' "${WANT_COL2_ORL}"
  fi

  # Family 2
  WANT_CF2_ID="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].familyID' "${SNAP}")"
  mv_expect_jq create "cloud bigtableOptions family2 familyId matches spec" \
    "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[1].familyId' "${WANT_CF2_ID}"
  WANT_CF2_TYPE="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].type // empty' "${SNAP}")"
  if [[ -n "${WANT_CF2_TYPE}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family2 type matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[1].type' "${WANT_CF2_TYPE}"
  fi
  WANT_CF2_ENC="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].encoding // empty' "${SNAP}")"
  if [[ -n "${WANT_CF2_ENC}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family2 encoding matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[1].encoding' "${WANT_CF2_ENC}"
  fi
  WANT_CF2_ORL="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].onlyReadLatest | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_CF2_ORL}" ]]; then
    mv_expect_jq create "cloud bigtableOptions family2 onlyReadLatest matches spec" \
      "${MV_RUN_DIR}/cloud/create-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[1].onlyReadLatest // false) | tostring' "${WANT_CF2_ORL}"
  fi
fi

# Out-of-band CLI describe via bq
mv_cli create bq-show -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}.${TBL_ID}" || true
if grep -q "\"${TBL_ID}\"" "${MV_RUN_DIR}/cloud/create-bq-show.txt"; then
  mv_record create "bq show returns table json" PASS cloud/create-bq-show.txt ""
else
  mv_record create "bq show returns table json" FAIL cloud/create-bq-show.txt "table ID not found in bq show output"
fi

# Functional check: insert a row via bq DML (native tables) or query table (external tables)
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${HAS_BT_OPTS}" == "true" ]]; then
    mv_cli create bq-query -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
      --use_legacy_sql=false "SELECT count(*) FROM \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\`" && \
      mv_record create "queried external table via bq" PASS cloud/create-bq-query.txt "" || \
      mv_record create "queried external table via bq" FAIL cloud/create-bq-query.txt "see file"
  else
    rpf="$(jq -r '.spec.requirePartitionFilter // false' "${SNAP}")"
    insert_sql="INSERT INTO \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\` (name) VALUES ('test-user')"
    if [[ "${rpf}" == "true" ]]; then
      insert_sql="INSERT INTO \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\` (name, post_abbr, date) VALUES ('test-user', 'CA', CURRENT_DATE())"
    fi
    mv_cli create insert-row -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
      --use_legacy_sql=false "${insert_sql}" && \
      mv_record create "inserted test row via bq DML" PASS cloud/create-insert-row.txt "" || \
      mv_record create "inserted test row via bq DML" FAIL cloud/create-insert-row.txt "see file"
    mv_expect_eq create "functional check: row queryable via bq" "test-user" "$(query_row create query-created)" cloud/create-query-created.txt
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryTable "${TBL_K8S}" 300
  SNAP="$(mv_snapshot update BigQueryTable "${TBL_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update table "${TBL_URL}" 200

  WANT_FN_U="$(jq -r '.spec.friendlyName // empty' "${SNAP}")"
  if [[ -n "${WANT_FN_U}" ]]; then
    mv_expect_jq update "cloud friendlyName updated to new spec" "${MV_RUN_DIR}/cloud/update-table.json" '.friendlyName' "${WANT_FN_U}"
  fi

  WANT_DESC_U="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_DESC_U}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-table.json" '.description' "${WANT_DESC_U}"
  fi

  WANT_L1_U="$(jq -r '.spec.labels["spec-label-key1"] // empty' "${SNAP}")"
  if [[ -n "${WANT_L1_U}" ]]; then
    mv_expect_jq update "cloud label spec-label-key1 updated" "${MV_RUN_DIR}/cloud/update-table.json" '.labels["spec-label-key1"]' "${WANT_L1_U}"
  fi
  WANT_L2_U="$(jq -r '.spec.labels["spec-label-key2"] // empty' "${SNAP}")"
  if [[ -n "${WANT_L2_U}" ]]; then
    mv_expect_jq update "cloud label spec-label-key2 updated" "${MV_RUN_DIR}/cloud/update-table.json" '.labels["spec-label-key2"]' "${WANT_L2_U}"
  fi

  WANT_FK_COUNT_U="$(jq -r '[(.spec.tableConstraints.foreignKeys // [])[]] | length' "${SNAP}")"
  if [[ "${WANT_FK_COUNT_U}" -gt 0 ]]; then
    mv_expect_jq update "cloud foreignKey count updated to new spec" "${MV_RUN_DIR}/cloud/update-table.json" '[(.tableConstraints.foreignKeys // [])[]] | length' "${WANT_FK_COUNT_U}"
  fi

  # Behaviour verification (#17494): KMS encryption must remain preserved on update
  if [[ -n "${CRYPTOKEY_K8S}" ]]; then
    mv_expect_jq update "cloud encryptionConfiguration.kmsKeyName preserved on update" \
      "${MV_RUN_DIR}/cloud/update-table.json" '.encryptionConfiguration.kmsKeyName' "${EXPECTED_KMS_KEY}"
  fi

  # Bigtable options update verification (#18941)
  HAS_BT_OPTS_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions then "true" else "false" end' "${SNAP}")"
  if [[ "${HAS_BT_OPTS_U}" == "true" ]]; then
    WANT_IU_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.ignoreUnspecifiedColumnFamilies != null then (.spec.externalDataConfiguration.bigtableOptions.ignoreUnspecifiedColumnFamilies | tostring) else empty end' "${SNAP}")"
    if [[ -n "${WANT_IU_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions ignoreUnspecifiedColumnFamilies updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '(.externalDataConfiguration.bigtableOptions.ignoreUnspecifiedColumnFamilies // false) | tostring' "${WANT_IU_U}"
    fi

    WANT_RR_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.readRowkeyAsString != null then (.spec.externalDataConfiguration.bigtableOptions.readRowkeyAsString | tostring) else empty end' "${SNAP}")"
    if [[ -n "${WANT_RR_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions readRowkeyAsString updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '(.externalDataConfiguration.bigtableOptions.readRowkeyAsString // false) | tostring' "${WANT_RR_U}"
    fi

    WANT_CF1_TYPE_U="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].type // empty' "${SNAP}")"
    if [[ -n "${WANT_CF1_TYPE_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family1 type updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[0].type' "${WANT_CF1_TYPE_U}"
    fi
    WANT_CF1_ORL_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].onlyReadLatest | tostring) else empty end' "${SNAP}")"
    if [[ -n "${WANT_CF1_ORL_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family1 onlyReadLatest updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[0].onlyReadLatest // false) | tostring' "${WANT_CF1_ORL_U}"
    fi

    WANT_COL1_ORL_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].onlyReadLatest | tostring) else empty end' "${SNAP}")"
    if [[ -n "${WANT_COL1_ORL_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family1 col1 onlyReadLatest updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[0].onlyReadLatest // false) | tostring' "${WANT_COL1_ORL_U}"
    fi
    WANT_COL2_ORL_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].onlyReadLatest | tostring) else empty end' "${SNAP}")"
    if [[ -n "${WANT_COL2_ORL_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family1 col2 onlyReadLatest updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[0].columns[1].onlyReadLatest // false) | tostring' "${WANT_COL2_ORL_U}"
    fi

    WANT_CF2_TYPE_U="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].type // empty' "${SNAP}")"
    if [[ -n "${WANT_CF2_TYPE_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family2 type updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[1].type' "${WANT_CF2_TYPE_U}"
    fi
    WANT_CF2_ENC_U="$(jq -r '.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].encoding // empty' "${SNAP}")"
    if [[ -n "${WANT_CF2_ENC_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family2 encoding updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '.externalDataConfiguration.bigtableOptions.columnFamilies[1].encoding' "${WANT_CF2_ENC_U}"
    fi
    WANT_CF2_ORL_U="$(jq -r 'if .spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].onlyReadLatest != null then (.spec.externalDataConfiguration.bigtableOptions.columnFamilies[1].onlyReadLatest | tostring) else empty end' "${SNAP}")"
    if [[ -n "${WANT_CF2_ORL_U}" ]]; then
      mv_expect_jq update "cloud bigtableOptions family2 onlyReadLatest updated" \
        "${MV_RUN_DIR}/cloud/update-table.json" '(.externalDataConfiguration.bigtableOptions.columnFamilies[1].onlyReadLatest // false) | tostring' "${WANT_CF2_ORL_U}"
    fi
  fi

  # Functional check: row still accessible after update (native) or query still succeeds (external)
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    if [[ "${HAS_BT_OPTS_U}" == "true" ]]; then
      mv_cli update bq-query -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
        --use_legacy_sql=false "SELECT count(*) FROM \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\`" && \
        mv_record update "functional check: external table still queryable via bq" PASS cloud/update-bq-query.txt "" || \
        mv_record update "functional check: external table still queryable via bq" FAIL cloud/update-bq-query.txt "see file"
    else
      mv_expect_eq update "functional check: row still queryable after update" "test-user" "$(query_row update query-updated)" cloud/update-query-updated.txt
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigQueryTable "${TBL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryTable "${TBL_K8S}" 300
mv_wait_http delete table-gone "${TBL_URL}" 404

# Ordered admin-activity audit-log calls: InsertTable,update,UpdateTable,delete,DeleteTable
# BigQuery logs dual methods (legacy tableservice.* and v2 TableService.*) on update and delete.
mv_expect_audit delete audit-table "tables/${TBL_ID}" "InsertTable,update,UpdateTable,delete,DeleteTable"

# Functional check: table query fails after deletion
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query --use_legacy_sql=false \
    "SELECT count(*) FROM \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\`" >/dev/null 2>&1; then
    mv_record delete "functional check: table query fails after deletion" FAIL cloud/delete-query.txt "table still responds"
  else
    mv_record delete "functional check: table query fails after deletion" PASS cloud/delete-query.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${REF_TBL_K8S}" ]]; then
  mv_delete teardown BigQueryTable "${REF_TBL_K8S}" 300
  mv_wait_http teardown ref-table-gone "${REF_TBL_URL}" 404
fi
if [[ -n "${DS_K8S}" ]]; then
  mv_delete teardown BigQueryDataset "${DS_K8S}" 300
  mv_wait_http teardown dataset-gone "${DS_URL}" 404
fi
if [[ -n "${BT_TABLE_K8S}" ]]; then
  mv_delete teardown BigtableTable "${BT_TABLE_K8S}" 300
  mv_wait_http teardown bt-table-gone "${BT_TABLE_URL}" 404
fi
if [[ -n "${BT_INSTANCE_K8S}" ]]; then
  mv_delete teardown BigtableInstance "${BT_INSTANCE_K8S}" 300
  mv_wait_http teardown bt-instance-gone "${BT_INSTANCE_URL}" 404
fi
if [[ -n "${IAMSA_K8S}" ]]; then
  mv_delete teardown IAMServiceAccount "${IAMSA_K8S}" 300
fi
if [[ -n "${IAMPOLICY_K8S}" ]]; then
  mv_delete teardown IAMPolicy "${IAMPOLICY_K8S}" 300
fi
if [[ -n "${SVCID_K8S}" ]]; then
  mv_delete teardown ServiceIdentity "${SVCID_K8S}" 300
fi
if [[ -n "${CRYPTOKEY_K8S}" ]]; then
  mv_delete teardown KMSCryptoKey "${CRYPTOKEY_K8S}" 300
fi
if [[ -n "${KEYRING_K8S}" ]]; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
