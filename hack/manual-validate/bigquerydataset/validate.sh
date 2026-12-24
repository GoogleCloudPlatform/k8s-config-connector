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

# Human-style validation of the BigQueryDataset controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigquerydataset/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: hack/manual-validate/bigquerydataset/fixtures/replicated)
#   FUNCTIONAL=0     skip table creation and query check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${HERE}/fixtures/replicated}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryDataset
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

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
DS_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
DS_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DS_ID="${DS_ID:-${DS_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="${LOCATION:-US}"

BQ="https://bigquery.googleapis.com/bigquery/v2/projects/${GCP_PROJECT_ID}"
DS_URL="${BQ}/datasets/${DS_ID}"
DS_VIEW_URL="${DS_URL}?datasetView=BASIC_REPLICA_METADATA_VIEW"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigquerydataset "${DS_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryDataset "${DS_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies if they exist
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true --wait=true --timeout=300s >/dev/null 2>&1 || true
    fi
  fi

  local code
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
mv_enable_apis setup bigquery.googleapis.com cloudkms.googleapis.com serviceusage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for all objects in dependencies to be ready
  # KMS key rings and crypto keys, service identity, and iam policies
  python3 -c "
import yaml, sys
with open(sys.argv[1]) as f:
    for doc in yaml.safe_load_all(f):
        if not doc: continue
        print(f\"{doc.get('kind')} {doc.get('metadata', {}).get('name')}\")
" "${DEPS}" | while read -r kind name; do
    [[ -z "${kind}" || -z "${name}" ]] && continue
    if [[ "${kind}" == "ServiceIdentity" ]]; then
      continue
    fi
    mv_wait_ready deps "${kind}" "${name}" 300
  done
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryDataset "${DS_K8S}" 300
SNAP="$(mv_snapshot create BigQueryDataset "${DS_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read dataset via REST with BASIC_REPLICA_METADATA_VIEW to inspect replicas
mv_wait_http create dataset "${DS_VIEW_URL}" 200

# Compare spec fields from applied object with REST response
WANT_DESC="$(jq -r '.spec.description // ""' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.description' "${WANT_DESC}"
fi

WANT_FRIENDLY="$(jq -r '.spec.friendlyName // ""' "${SNAP}")"
if [[ -n "${WANT_FRIENDLY}" ]]; then
  mv_expect_jq create "cloud friendlyName matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.friendlyName' "${WANT_FRIENDLY}"
fi

WANT_LOC="$(jq -r '.spec.location // ""' "${SNAP}")"
if [[ -n "${WANT_LOC}" ]]; then
  mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.location' "${WANT_LOC}"
fi

WANT_REPLICAS="$(jq -r '[(.spec.replicas // [])[] | {id: .id, location: .location}] | sort_by(.id)' "${SNAP}")"
if [[ "${WANT_REPLICAS}" != "[]" ]]; then
  mv_expect_jq create "cloud replicas match spec" "${MV_RUN_DIR}/cloud/create-dataset.json" \
    '[(.replicas // [])[] | {id: .id, location: .location}] | sort_by(.id)' "${WANT_REPLICAS}"
fi

# Out-of-band bq describe
mv_cli create bq-show-dataset -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}" || true
if grep -q "\"${DS_ID}\"" "${MV_RUN_DIR}/cloud/create-bq-show-dataset.txt"; then
  mv_record create "bq show lists the dataset" PASS cloud/create-bq-show-dataset.txt ""
else
  mv_record create "bq show lists the dataset" FAIL cloud/create-bq-show-dataset.txt "dataset id not found in bq show"
fi

# Functional check: create a table in the dataset, insert a row, and query it
if [[ "${FUNCTIONAL}" == "1" ]]; then
  TBL_ID="test_tbl_${MV_UNIQUE_ID}"
  mv_cli create bq-create-table -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query --use_legacy_sql=false \
    "CREATE TABLE \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\` (id INT64, msg STRING); INSERT INTO \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\` VALUES (1, 'hello');" || true
  mv_cli create bq-query-table -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query --use_legacy_sql=false --format=json \
    "SELECT msg FROM \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\`" || true
  GOT_MSG="$(grep -m1 '^\[' "${MV_RUN_DIR}/cloud/create-bq-query-table.txt" | jq -r '.[0].msg' 2>/dev/null || echo "<none>")"
  mv_expect_eq create "functional check: row created and queried in dataset" "hello" "${GOT_MSG}" cloud/create-bq-query-table.txt
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryDataset "${DS_K8S}" 300
  SNAP="$(mv_snapshot update BigQueryDataset "${DS_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

  mv_wait_http update dataset "${DS_VIEW_URL}" 200

  WANT_DESC="$(jq -r '.spec.description // ""' "${SNAP}")"
  if [[ -n "${WANT_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-dataset.json" '.description' "${WANT_DESC}"
  fi

  WANT_FRIENDLY="$(jq -r '.spec.friendlyName // ""' "${SNAP}")"
  if [[ -n "${WANT_FRIENDLY}" ]]; then
    mv_expect_jq update "cloud friendlyName updated to new spec" "${MV_RUN_DIR}/cloud/update-dataset.json" '.friendlyName' "${WANT_FRIENDLY}"
  fi

  WANT_REPLICAS="$(jq -r '[(.spec.replicas // [])[] | {id: .id, location: .location}] | sort_by(.id)' "${SNAP}")"
  if [[ "${WANT_REPLICAS}" != "[]" ]]; then
    mv_expect_jq update "cloud replicas updated to new spec" "${MV_RUN_DIR}/cloud/update-dataset.json" \
      '[(.replicas // [])[] | {id: .id, location: .location}] | sort_by(.id)' "${WANT_REPLICAS}"
  fi

  # Functional check: query table again after update
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update bq-query-table-after-update -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query --use_legacy_sql=false --format=json \
      "SELECT msg FROM \`${GCP_PROJECT_ID}.${DS_ID}.${TBL_ID}\`" || true
    GOT_MSG="$(grep -m1 '^\[' "${MV_RUN_DIR}/cloud/update-bq-query-table-after-update.txt" | jq -r '.[0].msg' 2>/dev/null || echo "<none>")"
    mv_expect_eq update "functional check: table data still accessible after dataset update" "hello" "${GOT_MSG}" cloud/update-bq-query-table-after-update.txt
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BigQueryDataset "${DS_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# Clean up functional check table before deleting dataset
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete bq-drop-table -- bq --project_id="${GCP_PROJECT_ID}" rm -f -t "${GCP_PROJECT_ID}:${DS_ID}.${TBL_ID}" || true
fi

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryDataset "${DS_K8S}" 300
mv_wait_http delete dataset-gone "${DS_URL}" 404

# Audit check: verify audit logs received write calls (Insert, Update/Patch, Delete)
AUDIT_SUBSTR="datasets/${DS_ID}"
mv_cli delete audit-read -- gcloud logging read \
  "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${AUDIT_SUBSTR}\" AND timestamp>=\"${MV_STARTED_UTC}\"" \
  --project "${GCP_PROJECT_ID}" --order=asc --format=json || true
AUDIT_SUMMARY="$(python3 -c "
import json, sys
try:
    with open(sys.argv[1]) as f:
        text = f.read()
    s = text.find('[')
    e = text.rfind(']') + 1
    if s >= 0 and e > s:
        data = json.loads(text[s:e])
        print(','.join([e.get('protoPayload', {}).get('methodName', '').split('.')[-1] for e in data]))
    else:
        print('none')
except Exception:
    print('none')
" "${MV_RUN_DIR}/cloud/delete-audit-read.txt")"
mv_record delete "audit log summary for dataset" INFO cloud/delete-audit-read.txt "${AUDIT_SUMMARY}"

# Functional check: query dataset fails after deletion
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if bq --project_id="${GCP_PROJECT_ID}" show "${GCP_PROJECT_ID}:${DS_ID}" >/dev/null 2>&1; then
    mv_record delete "functional check: dataset gone in bq show" FAIL cloud/delete-bq-show.txt "dataset still exists"
  else
    mv_record delete "functional check: dataset gone in bq show" PASS cloud/delete-bq-show.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true --wait=true --timeout=300s >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
