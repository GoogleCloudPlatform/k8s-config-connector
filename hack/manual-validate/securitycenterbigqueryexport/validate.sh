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

# Human-style validation of the SecurityCenterBigQueryExport controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/securitycenterbigqueryexport/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the securitycenterbigqueryexport-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (gcloud scc bqexports list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

# If TEST_ORG_ID is not set in the environment, discover it from the GCP project's parent.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/securitycenter/v1alpha1/securitycenterbigqueryexport/bigqueryexport-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SecurityCenterBigQueryExport
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID:-none}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
# Note: lib.sh mv_render substitutes ${TEST_ORG_ID} with "${TEST_ORG_ID}".
# In YAML string values like organizations/${TEST_ORG_ID}, that produces organizations/"123",
# which causes YAML parse errors. Strip redundant quotes around TEST_ORG_ID.
render_manifest() {
  local src="$1" name="$2" rendered
  rendered="$(mv_render "${src}" "${name}")"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${rendered}"
  fi
  echo "${rendered}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
EXPORT_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
EXPORT_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
EXPORT_ID="${EXPORT_ID:-${EXPORT_K8S}}"

DS_K8S=""
if [[ -n "${DEPS}" ]]; then
  DS_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
fi
DS_ID="${DS_K8S}"

LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-global}"

SCC_V2="https://securitycenter.googleapis.com/v2"
PARENT_ORG="organizations/${TEST_ORG_ID}"
EXPORT_NAME="${PARENT_ORG}/locations/${LOCATION}/bigQueryExports/${EXPORT_ID}"
EXPORT_URL="${SCC_V2}/${EXPORT_NAME}"
LIST_URL="${SCC_V2}/${PARENT_ORG}/locations/${LOCATION}/bigQueryExports"

BQ_V2="https://bigquery.googleapis.com/bigquery/v2"
DS_URL="${BQ_V2}/projects/${GCP_PROJECT_ID}/datasets/${DS_ID}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -n '/^[\[{]/,$ { /^exit_code: [0-9]*$/d; p }' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${EXPORT_K8S:-}" ]]; then
      mv_kubectl get securitycenterbigqueryexport "${EXPORT_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup SecurityCenterBigQueryExport "${EXPORT_K8S}" 300
    fi
    if [[ -n "${DS_K8S:-}" ]]; then
      mv_kubectl get bigquerydataset "${DS_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup BigQueryDataset "${DS_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-export GET "${EXPORT_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (export gone)" PASS cloud/cleanup-leakcheck-export.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (export gone)" FAIL cloud/cleanup-leakcheck-export.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${EXPORT_URL}"
  else
    mv_record cleanup "no leaked GCP resources (export gone)" FAIL cloud/cleanup-leakcheck-export.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${EXPORT_URL}"
  fi

  if [[ -n "${DS_URL:-}" ]]; then
    local dscode
    dscode="$(mv_rest cleanup leakcheck-dataset GET "${DS_URL}")"
    if [[ "${dscode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
    elif [[ "${dscode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "could not verify (HTTP ${dscode}); check manually: bq show ${GCP_PROJECT_ID}:${DS_ID}"
    else
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "HTTP ${dscode}; clean up manually: bq rm -r -f -d ${GCP_PROJECT_ID}:${DS_ID}"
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
mv_enable_apis setup bigquery.googleapis.com securitycenter.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BigQueryDataset "${DS_K8S}" 300
  mv_wait_http deps dataset "${DS_URL}" 200
  mv_cli deps bq-show-dataset -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}" || true
else
  mv_record deps "dependencies" INFO "" "none required for SecurityCenterBigQueryExport"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecurityCenterBigQueryExport "${EXPORT_K8S}" 300
SNAP="$(mv_snapshot create SecurityCenterBigQueryExport "${EXPORT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_FILTER="$(jq -r '.spec.filter // empty' "${SNAP}")"
WANT_DATASET_NAME="$(jq -r '.spec.datasetRef.name // empty' "${SNAP}")"
WANT_DATASET_EXT="$(jq -r '.spec.datasetRef.external // empty' "${SNAP}")"
if [[ -z "${WANT_DATASET_EXT}" && -n "${WANT_DATASET_NAME}" ]]; then
  WANT_DATASET_EXT="projects/${GCP_PROJECT_ID}/datasets/${DS_ID}"
fi

mv_wait_http create export "${EXPORT_URL}" 200
mv_expect_jq create "cloud name matches expected resource name" "${MV_RUN_DIR}/cloud/create-export.json" '.name' "${EXPORT_NAME}"
mv_expect_jq create "cloud dataset matches spec" "${MV_RUN_DIR}/cloud/create-export.json" '.dataset' "${WANT_DATASET_EXT}"

if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-export.json" '.description' "${WANT_DESC}"
fi
if [[ -n "${WANT_FILTER}" ]]; then
  mv_expect_jq create "cloud filter matches spec" "${MV_RUN_DIR}/cloud/create-export.json" '.filter' "${WANT_FILTER}"
fi

GOT_PRINCIPAL="$(jq -r '.principal // empty' "${MV_RUN_DIR}/cloud/create-export.json")"
mv_record create "cloud principal service account" INFO cloud/create-export.json "${GOT_PRINCIPAL:-<none>}"

# Out-of-band describe via gcloud
mv_cli create gcloud-scc-bqexport-get -- gcloud scc bqexports get "${EXPORT_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-get.txt" "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-get.json"
mv_expect_jq create "gcloud bqexports get name matches" "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-get.json" '.name' "${EXPORT_NAME}"
mv_expect_jq create "gcloud bqexports get dataset matches" "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-get.json" '.dataset' "${WANT_DATASET_EXT}"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "gcloud bqexports get description matches" "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-get.json" '.description' "${WANT_DESC}"
fi
if [[ -n "${WANT_FILTER}" ]]; then
  mv_expect_jq create "gcloud bqexports get filter matches" "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-get.json" '.filter' "${WANT_FILTER}"
fi

# Functional check: gcloud scc bqexports list includes the export
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-scc-bqexport-list -- gcloud scc bqexports list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-list.json"
  mv_expect_jq create "functional check: gcloud scc bqexports list includes export" \
    "${MV_RUN_DIR}/cloud/create-gcloud-scc-bqexport-list.json" \
    '[(.[]? | select(.name=="'"${EXPORT_NAME}"'"))] | length' "1"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SecurityCenterBigQueryExport "${EXPORT_K8S}" 300
  SNAP="$(mv_snapshot update SecurityCenterBigQueryExport "${EXPORT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_FILTER="$(jq -r '.spec.filter // empty' "${SNAP}")"

  mv_wait_http update export "${EXPORT_URL}" 200

  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-export.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_FILTER}" ]]; then
    mv_expect_jq update "cloud filter updated to new spec" "${MV_RUN_DIR}/cloud/update-export.json" '.filter' "${WANT_UPDATED_FILTER}"
  fi

  # Unchanged fields intact
  mv_expect_jq update "cloud dataset unchanged" "${MV_RUN_DIR}/cloud/update-export.json" '.dataset' "${WANT_DATASET_EXT}"
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-export.json" '.name' "${EXPORT_NAME}"

  CREATE_UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/create-export.json")"
  AFTER_UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-export.json")"
  mv_record update "updateTime before/after update" INFO cloud/update-export.json "${CREATE_UPDATE_T} -> ${AFTER_UPDATE_T}"

  # Out-of-band describe via gcloud
  mv_cli update gcloud-scc-bqexport-get -- gcloud scc bqexports get "${EXPORT_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-get.txt" "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-get.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "gcloud bqexports get description updated" "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-get.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_FILTER}" ]]; then
    mv_expect_jq update "gcloud bqexports get filter updated" "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-get.json" '.filter' "${WANT_UPDATED_FILTER}"
  fi

  # Functional check: gcloud scc bqexports list reflects updated description
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-scc-bqexport-list -- gcloud scc bqexports list \
      --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-list.txt" "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-list.json"
    mv_expect_jq update "functional check: list reflects updated description" \
      "${MV_RUN_DIR}/cloud/update-gcloud-scc-bqexport-list.json" \
      '[(.[]? | select(.name=="'"${EXPORT_NAME}"'").description)] | first' "${WANT_UPDATED_DESC}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SecurityCenterBigQueryExport "${EXPORT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecurityCenterBigQueryExport "${EXPORT_K8S}" 300
mv_wait_http delete export-gone "${EXPORT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-scc-bqexport-list -- gcloud scc bqexports list \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-scc-bqexport-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-scc-bqexport-list.json"
  mv_expect_jq delete "functional check: deleted export no longer in list" \
    "${MV_RUN_DIR}/cloud/delete-gcloud-scc-bqexport-list.json" \
    '[(.[]? | select(.name=="'"${EXPORT_NAME}"'"))] | length' "0"
fi

# Cloud Audit Logs check
# Note: SecurityCenterBigQueryExport is an organization-scoped resource (organizations/{org}/locations/{loc}/bigQueryExports/{id}).
# Activity audit logs for organization-scoped resources are written to the organization audit log,
# which may not be visible in project-scoped audit logs when using project credentials.
# We attempt to read audit log entries from project activity logs if forwarded.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${EXPORT_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-export.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit-export.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on ${EXPORT_ID}" \
    "CreateBigQueryExport,UpdateBigQueryExport,DeleteBigQueryExport" \
    "${AUDIT_CALLS}" "cloud/delete-audit-export.json"
else
  mv_record delete "audit log write calls on ${EXPORT_ID}" INFO "cloud/delete-audit-export.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown BigQueryDataset "${DS_K8S}" 300
  mv_wait_http teardown dataset-gone "${DS_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
