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

# Human-style validation of the BigQueryAnalyticsHubSubscription controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigqueryanalyticshubsubscription/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigqueryanalyticshubsubscription-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (seeding and querying linked dataset)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigqueryanalyticshub/v1alpha1/bigqueryanalyticshubsubscription/bigqueryanalyticshubsubscription-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryAnalyticsHubSubscription
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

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

DS_K8S="bigquerydataset${MV_UNIQUE_ID}"
DE_K8S="bigqueryanalyticshubdataexchange${MV_UNIQUE_ID}"
LISTING_K8S="bigqueryanalyticshublisting${MV_UNIQUE_ID}"
SUB_K8S="bigqueryanalyticshubsubscription${MV_UNIQUE_ID}"

DS_ID="${DS_K8S}"
DE_ID="${DE_K8S}"
LISTING_ID="${LISTING_K8S}"
DST_DATASET_ID="dst_${MV_UNIQUE_ID}"
LOCATION="US"

BQ_BASE="https://bigquery.googleapis.com/bigquery/v2/projects/${GCP_PROJECT_ID}"
AH_BASE="https://analyticshub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"

DS_URL="${BQ_BASE}/datasets/${DS_ID}"
DE_URL="${AH_BASE}/dataExchanges/${DE_ID}"
LISTING_URL="${DE_URL}/listings/${LISTING_ID}"
DST_DATASET_URL="${BQ_BASE}/datasets/${DST_DATASET_ID}"
LIST_SUBS_URL="${AH_BASE}/subscriptions"

SUB_ID=""
SUB_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ "${FUNCTIONAL:-1}" == "1" ]]; then
    bq --project_id="${GCP_PROJECT_ID}" rm -f -t "${GCP_PROJECT_ID}:${DS_ID}.tbl" 2>/dev/null || true
  fi
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigqueryanalyticshubsubscription "${SUB_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryAnalyticsHubSubscription "${SUB_K8S}" 300
    mv_kubectl get bigqueryanalyticshublisting "${LISTING_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryAnalyticsHubListing "${LISTING_K8S}" 300
    mv_kubectl get bigqueryanalyticshubdataexchange "${DE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryAnalyticsHubDataExchange "${DE_K8S}" 300
    mv_kubectl get bigquerydataset "${DS_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigQueryDataset "${DS_K8S}" 300
  fi

  local code
  if [[ -n "${SUB_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-sub GET "${SUB_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked subscription (HTTP 404)" PASS cloud/cleanup-leakcheck-sub.json "HTTP 404"
    else
      mv_record cleanup "no leaked subscription (HTTP 404)" FAIL cloud/cleanup-leakcheck-sub.json "HTTP ${code}"
    fi
  else
    mv_rest cleanup leakcheck-subs-list GET "${LIST_SUBS_URL}" >/dev/null 2>&1 || true
    local leaked_subs
    leaked_subs="$(jq -r --arg did "${DST_DATASET_ID}" '[.subscriptions[]? | select(.destinationDataset.datasetReference.datasetId==$did)] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-subs-list.json" 2>/dev/null || echo "0")"
    if [[ "${leaked_subs}" == "0" ]]; then
      mv_record cleanup "no leaked subscription in list" PASS cloud/cleanup-leakcheck-subs-list.json "0 matching subscriptions"
    else
      mv_record cleanup "no leaked subscription in list" FAIL cloud/cleanup-leakcheck-subs-list.json "${leaked_subs} subscriptions leaked"
    fi
  fi

  code="$(mv_rest cleanup leakcheck-dst-dataset GET "${DST_DATASET_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked destination dataset (HTTP 404)" PASS cloud/cleanup-leakcheck-dst-dataset.json "HTTP 404"
  else
    mv_record cleanup "no leaked destination dataset (HTTP 404)" FAIL cloud/cleanup-leakcheck-dst-dataset.json "HTTP ${code}; clean up manually: bq rm -r -f -d ${GCP_PROJECT_ID}:${DST_DATASET_ID}"
  fi

  code="$(mv_rest cleanup leakcheck-listing GET "${LISTING_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked listing (HTTP 404)" PASS cloud/cleanup-leakcheck-listing.json "HTTP 404"
  else
    mv_record cleanup "no leaked listing (HTTP 404)" FAIL cloud/cleanup-leakcheck-listing.json "HTTP ${code}"
  fi

  code="$(mv_rest cleanup leakcheck-dataexchange GET "${DE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked data exchange (HTTP 404)" PASS cloud/cleanup-leakcheck-dataexchange.json "HTTP 404"
  else
    mv_record cleanup "no leaked data exchange (HTTP 404)" FAIL cloud/cleanup-leakcheck-dataexchange.json "HTTP ${code}"
  fi

  code="$(mv_rest cleanup leakcheck-dataset GET "${DS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked source dataset (HTTP 404)" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
  else
    mv_record cleanup "no leaked source dataset (HTTP 404)" FAIL cloud/cleanup-leakcheck-dataset.json "HTTP ${code}; clean up manually: bq rm -r -f -d ${GCP_PROJECT_ID}:${DS_ID}"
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
mv_enable_apis setup analyticshub.googleapis.com bigquery.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BigQueryDataset "${DS_K8S}" 300
  mv_wait_ready deps BigQueryAnalyticsHubDataExchange "${DE_K8S}" 300
  mv_wait_ready deps BigQueryAnalyticsHubListing "${LISTING_K8S}" 300
  mv_wait_http deps dataset "${DS_URL}" 200
  mv_wait_http deps dataexchange "${DE_URL}" 200
  mv_wait_http deps listing "${LISTING_URL}" 200
  mv_cli deps bq-show-source-dataset -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DS_ID}" || true
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Seed data into the source dataset so subscriber can query it through the linked dataset.
  mv_cli deps seed-table -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query --use_legacy_sql=false \
    "CREATE TABLE \`${GCP_PROJECT_ID}.${DS_ID}.tbl\` (msg STRING); INSERT INTO \`${GCP_PROJECT_ID}.${DS_ID}.tbl\` VALUES ('hello-analyticshub');" &&
    mv_record deps "seeded table tbl via bq DML" PASS cloud/deps-seed-table.txt "" ||
    mv_record deps "seeded table tbl via bq DML" FAIL cloud/deps-seed-table.txt "see file"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryAnalyticsHubSubscription "${SUB_K8S}" 300
SNAP="$(mv_snapshot create BigQueryAnalyticsHubSubscription "${SUB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

SUB_ID="${STATUS_REF##*/}"
SUB_URL="${AH_BASE}/subscriptions/${SUB_ID}"

mv_wait_http create sub "${SUB_URL}" 200
mv_wait_http create dst-dataset "${DST_DATASET_URL}" 200

# Verify ListSubscriptions returns the created subscription
mv_rest create list-subs GET "${LIST_SUBS_URL}" >/dev/null
LIST_FOUND="$(jq -r --arg sid "${SUB_ID}" '[.subscriptions[]? | select(.name | endswith("/" + $sid))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-subs.json")"
mv_expect_eq create "ListSubscriptions includes subscription" "projects/${GCP_PROJECT_ID}/locations/${LOCATION,,}/subscriptions/${SUB_ID}" "${LIST_FOUND,,}" cloud/create-list-subs.json

# Read expected values from applied object spec
WANT_DST_DATASET_ID="$(jq -r '.spec.destinationDataset.datasetReference.datasetID' "${SNAP}")"
WANT_DST_PROJECT_ID="$(jq -r '.spec.destinationDataset.datasetReference.projectID' "${SNAP}")"
WANT_FRIENDLY_NAME="$(jq -r '.spec.destinationDataset.friendlyName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.destinationDataset.description // empty' "${SNAP}")"
WANT_LABEL_ENV="$(jq -r '.spec.destinationDataset.labels.env // empty' "${SNAP}")"
WANT_LOCATION="$(jq -r '.spec.destinationDataset.location // empty' "${SNAP}")"

# Verify cloud values against spec
mv_expect_jq create "cloud destination dataset ID matches spec" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.destinationDataset.datasetReference.datasetId' "${WANT_DST_DATASET_ID}"

mv_expect_jq create "cloud destination dataset projectID matches spec" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.destinationDataset.datasetReference.projectId' "${WANT_DST_PROJECT_ID}"

mv_expect_jq create "cloud destination dataset friendlyName matches spec" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.destinationDataset.friendlyName' "${WANT_FRIENDLY_NAME}"

mv_expect_jq create "cloud destination dataset description matches spec" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.destinationDataset.description' "${WANT_DESCRIPTION}"

mv_expect_jq create "cloud destination dataset label env matches spec" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.destinationDataset.labels.env' "${WANT_LABEL_ENV}"

mv_expect_jq create "cloud destination dataset location matches spec" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.destinationDataset.location | ascii_downcase' "${WANT_LOCATION,,}"

mv_expect_jq create "cloud subscription state is STATE_ACTIVE" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.state' "STATE_ACTIVE"

mv_expect_jq create "cloud subscription resourceType is BIGQUERY_DATASET" \
  "${MV_RUN_DIR}/cloud/create-sub.json" '.resourceType' "BIGQUERY_DATASET"

# Check destination dataset out-of-band via bq show
mv_cli create bq-show-dst-dataset -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson "${GCP_PROJECT_ID}:${DST_DATASET_ID}" || true
mv_expect_jq create "destination dataset in BigQuery is type LINKED" \
  "${MV_RUN_DIR}/cloud/create-dst-dataset.json" '.type' "LINKED"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Query through the linked destination dataset
  mv_cli create query-linked-dataset -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
    --use_legacy_sql=false --format=json \
    "SELECT msg FROM \`${GCP_PROJECT_ID}.${DST_DATASET_ID}.tbl\`" || true
  GOT_MSG="$(grep -m1 '^\[' "${MV_RUN_DIR}/cloud/create-query-linked-dataset.txt" | jq -r '.[0].msg' 2>/dev/null || echo "<unparseable>")"
  mv_expect_eq create "query through linked destination dataset returns seeded data" "hello-analyticshub" "${GOT_MSG}" cloud/create-query-linked-dataset.txt
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryAnalyticsHubSubscription "${SUB_K8S}" 300
  SNAP_UPD="$(mv_snapshot update BigQueryAnalyticsHubSubscription "${SUB_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture (BigQueryAnalyticsHubSubscription is immutable in GCP API; update not supported)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady BigQueryAnalyticsHubSubscription "${SUB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryAnalyticsHubSubscription "${SUB_K8S}" 300
mv_wait_http delete sub-gone "${SUB_URL}" 404
mv_wait_http delete dst-dataset-gone "${DST_DATASET_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: destination dataset is gone, query fails
  if mv_cli delete query-after-delete -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" query \
    --use_legacy_sql=false --format=json \
    "SELECT msg FROM \`${GCP_PROJECT_ID}.${DST_DATASET_ID}.tbl\`"; then
    mv_record delete "functional check: querying destination dataset after delete fails" FAIL cloud/delete-query-after-delete.txt "query succeeded but dataset should be deleted"
  else
    mv_record delete "functional check: querying destination dataset after delete fails" PASS cloud/delete-query-after-delete.txt "query failed as expected"
  fi
fi

# Audit logs check: verify DeleteSubscription in Cloud Audit Logs
mv_expect_audit delete audit-sub "${SUB_ID}" "DeleteSubscription" 180 || true

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown BigQueryAnalyticsHubListing "${LISTING_K8S}" 300
  mv_wait_http teardown listing-gone "${LISTING_URL}" 404
  mv_delete teardown BigQueryAnalyticsHubDataExchange "${DE_K8S}" 300
  mv_wait_http teardown dataexchange-gone "${DE_URL}" 404
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli teardown drop-seed-table -- bq --project_id="${GCP_PROJECT_ID}" --location="${LOCATION}" rm -f -t "${GCP_PROJECT_ID}:${DS_ID}.tbl" || true
  fi
  mv_delete teardown BigQueryDataset "${DS_K8S}" 300
  mv_wait_http teardown dataset-gone "${DS_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
