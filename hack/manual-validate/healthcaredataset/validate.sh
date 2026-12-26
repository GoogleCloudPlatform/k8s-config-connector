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

# Human-style validation of the HealthcareDataset controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/healthcaredataset/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/healthcare/v1alpha1/healthcaredataset/healthcaredatasetautogen)
#   FUNCTIONAL=1     run functional check (list datasets via gcloud, get-iam-policy, list child stores)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/healthcare/v1alpha1/healthcaredataset/healthcaredatasetautogen"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init HealthcareDataset
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests so resource identifiers and paths are derived without asking KCC
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
path = sys.argv[1]
with open(path, 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if 'annotations:' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    with open(path, 'w') as f:
        f.write(content)
" "${manifest}"
}

if [[ -n "${DEPS}" ]]; then
  ensure_direct_reconciler "${DEPS}"
fi
ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi

# Resource identifiers derived from fixture manifests
DATASET_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
DATASET_RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DATASET_ID="${DATASET_RESOURCE_ID:-${DATASET_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

HC_V1="https://healthcare.googleapis.com/v1"
DATASET_PATH="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/datasets/${DATASET_ID}"
DATASET_URL="${HC_V1}/${DATASET_PATH}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get healthcaredataset "${DATASET_K8S}" >/dev/null 2>&1 && mv_delete cleanup HealthcareDataset "${DATASET_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  local ds_code
  ds_code="$(mv_rest cleanup leakcheck-dataset GET "${DATASET_URL}")"
  if [[ "${ds_code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (dataset gone)" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
  elif [[ "${ds_code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
      "could not verify (HTTP ${ds_code}); check manually: gcloud healthcare datasets describe ${DATASET_ID} --location=${LOCATION}"
  else
    mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
      "HTTP ${ds_code}; clean up manually: gcloud healthcare datasets delete ${DATASET_ID} --location=${LOCATION}"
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
# Every API the controller, dependencies, and out-of-band checks call.
mv_enable_apis setup healthcare.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create HealthcareDataset "${DATASET_K8S}" 300
SNAP="$(mv_snapshot create HealthcareDataset "${DATASET_K8S}")"
mv_record create "status.observedGeneration" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedGeneration // "<none>"' "${SNAP}")"
WANT_TIMEZONE="$(jq -r '.spec.timeZone // empty' "${SNAP}")"

mv_wait_http create dataset "${DATASET_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-dataset.json" '.name' "${DATASET_PATH}"
if [[ -n "${WANT_TIMEZONE}" ]]; then
  mv_expect_jq create "cloud timeZone matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.timeZone' "${WANT_TIMEZONE}"
fi

mv_cli create gcloud-describe -- gcloud healthcare datasets describe "${DATASET_ID}" \
  --location="${LOCATION}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${DATASET_PATH}"
if [[ -n "${WANT_TIMEZONE}" ]]; then
  mv_expect_jq create "gcloud describe timeZone matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.timeZone' "${WANT_TIMEZONE}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud healthcare datasets list \
    --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${DATASET_PATH}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created dataset" PASS cloud/create-gcloud-list.json "found ${DATASET_ID}"
  else
    mv_record create "gcloud list includes created dataset" FAIL cloud/create-gcloud-list.json "dataset ${DATASET_ID} not found in list"
  fi

  mv_cli create gcloud-get-iam -- gcloud healthcare datasets get-iam-policy "${DATASET_ID}" \
    --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-get-iam.txt" "${MV_RUN_DIR}/cloud/create-gcloud-get-iam.json"
  if jq -e '.etag' "${MV_RUN_DIR}/cloud/create-gcloud-get-iam.json" >/dev/null 2>&1; then
    mv_record create "gcloud get-iam-policy returns valid policy" PASS cloud/create-gcloud-get-iam.json "etag present"
  else
    mv_record create "gcloud get-iam-policy returns valid policy" FAIL cloud/create-gcloud-get-iam.json "etag not found in policy"
  fi

  # Functional check: query child collections (consentStores) on the newly created dataset
  LIST_STORES_CODE="$(mv_rest create list-consent-stores GET "${DATASET_URL}/consentStores")"
  mv_expect_http create "REST GET consentStores on dataset returns 200" 200 "${LIST_STORES_CODE}" "cloud/create-list-consent-stores.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update HealthcareDataset "${DATASET_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update HealthcareDataset "${DATASET_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"
  WANT_UPDATED_TIMEZONE="$(jq -r '.spec.timeZone // empty' "${SNAP_UPDATE}")"

  mv_wait_http update dataset "${DATASET_URL}" 200
  if [[ -n "${WANT_UPDATED_TIMEZONE}" ]]; then
    mv_expect_jq update "cloud timeZone updated to new spec" "${MV_RUN_DIR}/cloud/update-dataset.json" '.timeZone' "${WANT_UPDATED_TIMEZONE}"
  fi

  mv_cli update gcloud-describe -- gcloud healthcare datasets describe "${DATASET_ID}" \
    --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPDATED_TIMEZONE}" ]]; then
    mv_expect_jq update "gcloud describe timeZone matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.timeZone' "${WANT_UPDATED_TIMEZONE}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady HealthcareDataset "${DATASET_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete HealthcareDataset "${DATASET_K8S}" 300
mv_wait_http delete dataset-gone "${DATASET_URL}" 404

# Audit logs check:
# In Cloud Healthcare API, dataset mutations log under the dataset resource or parent location.
# UpdateDataset and DeleteDataset log with resourceName matching datasets/${DATASET_ID}.
EXPECTED_AUDIT="DeleteDataset"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateDataset,DeleteDataset"
fi

# First try matching all three methods under datasets/${DATASET_ID} if CreateDataset logs with dataset resourceName.
# If CreateDataset logs under locations/${LOCATION}, we also poll for CreateDataset explicitly.
mv_expect_audit delete audit-dataset-update-delete "datasets/${DATASET_ID}" "${EXPECTED_AUDIT}" || true

CREATE_AUDIT_OUT="cloud/delete-audit-dataset-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"healthcare.googleapis.com\" AND protoPayload.methodName=\"google.cloud.healthcare.v1.dataset.DatasetService.CreateDataset\" AND (protoPayload.request.datasetId=\"${DATASET_ID}\" OR protoPayload.response.name:\"${DATASET_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
GOT_CREATE=""
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateDataset" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateDataset called" "CreateDataset" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud healthcare datasets list \
    --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${DATASET_PATH}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "gcloud list no longer includes deleted dataset" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "gcloud list no longer includes deleted dataset" FAIL cloud/delete-gcloud-list.json "dataset still listed in gcloud output"
  fi

  # Functional check: GET consentStores returns 404 after dataset deletion
  LIST_STORES_AFTER_DELETE="$(mv_rest delete list-stores-after-delete GET "${DATASET_URL}/consentStores")"
  mv_expect_http delete "REST GET consentStores returns 404 after delete" 404 "${LIST_STORES_AFTER_DELETE}" "cloud/delete-list-stores-after-delete.json"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_kubectl delete -f "${DEPS}" --wait=true >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
