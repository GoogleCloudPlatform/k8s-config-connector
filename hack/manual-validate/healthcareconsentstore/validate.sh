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

# Human-style validation of the HealthcareConsentStore controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/healthcareconsentstore/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/healthcare/v1alpha1/healthcareconsentstore/healthcareconsentstorebasic)
#   FUNCTIONAL=1     run functional check (list stores via gcloud and query consents endpoint)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/healthcare/v1alpha1/healthcareconsentstore/healthcareconsentstorebasic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init HealthcareConsentStore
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

# Resource identifiers derived from fixture manifests
DATASET_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}')"
DATASET_RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
DATASET_ID="${DATASET_RESOURCE_ID:-${DATASET_K8S}}"

STORE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
STORE_RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
STORE_ID="${STORE_RESOURCE_ID:-${STORE_K8S}}"

DATASET_PATH="$(grep -m1 '^[[:space:]]*dataset:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

HC_V1="https://healthcare.googleapis.com/v1"
DATASET_URL="${HC_V1}/${DATASET_PATH}"
STORE_URL="${DATASET_URL}/consentStores/${STORE_ID}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get healthcareconsentstore "${STORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup HealthcareConsentStore "${STORE_K8S}" 300
    mv_kubectl get healthcaredataset "${DATASET_K8S}" >/dev/null 2>&1 && mv_delete cleanup HealthcareDataset "${DATASET_K8S}" 300
  fi

  local store_code
  store_code="$(mv_rest cleanup leakcheck-store GET "${STORE_URL}")"
  if [[ "${store_code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (consent store gone)" PASS cloud/cleanup-leakcheck-store.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (consent store gone)" FAIL cloud/cleanup-leakcheck-store.json \
      "HTTP ${store_code}; clean up manually: gcloud healthcare consent-stores delete ${STORE_ID} --dataset=${DATASET_ID} --location=${LOCATION}"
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
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup healthcare.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps HealthcareDataset "${DATASET_K8S}" 300
  mv_wait_http deps dataset "${DATASET_URL}" 200
  mv_cli deps gcloud-dataset-describe -- gcloud healthcare datasets describe "${DATASET_ID}" --location="${LOCATION}" --format=json
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create HealthcareConsentStore "${STORE_K8S}" 300
SNAP="$(mv_snapshot create HealthcareConsentStore "${STORE_K8S}")"
mv_record create "status.observedGeneration" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.observedGeneration // "<none>"' "${SNAP}")"
WANT_DEFAULT_TTL="$(jq -r '.spec.defaultConsentTtl // empty' "${SNAP}")"
WANT_ENABLE_CREATE_ON_UPDATE="$(jq -r '.spec | if has("enableConsentCreateOnUpdate") then (.enableConsentCreateOnUpdate | tostring) else empty end' "${SNAP}")"

mv_wait_http create store "${STORE_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-store.json" '.name' "${DATASET_PATH}/consentStores/${STORE_ID}"
if [[ -n "${WANT_DEFAULT_TTL}" ]]; then
  mv_expect_jq create "cloud defaultConsentTtl matches spec" "${MV_RUN_DIR}/cloud/create-store.json" '.defaultConsentTtl' "${WANT_DEFAULT_TTL}"
fi
if [[ -n "${WANT_ENABLE_CREATE_ON_UPDATE}" ]]; then
  mv_expect_jq create "cloud enableConsentCreateOnUpdate matches spec" "${MV_RUN_DIR}/cloud/create-store.json" '(.enableConsentCreateOnUpdate // false | tostring)' "${WANT_ENABLE_CREATE_ON_UPDATE}"
fi

mv_cli create gcloud-describe -- gcloud healthcare consent-stores describe "${STORE_ID}" \
  --dataset="${DATASET_ID}" --location="${LOCATION}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -n "${WANT_DEFAULT_TTL}" ]]; then
  mv_expect_jq create "gcloud describe defaultConsentTtl matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.defaultConsentTtl' "${WANT_DEFAULT_TTL}"
fi
if [[ -n "${WANT_ENABLE_CREATE_ON_UPDATE}" ]]; then
  mv_expect_jq create "gcloud describe enableConsentCreateOnUpdate matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '(.enableConsentCreateOnUpdate // false | tostring)' "${WANT_ENABLE_CREATE_ON_UPDATE}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud healthcare consent-stores list \
    --dataset="${DATASET_ID}" --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${DATASET_PATH}/consentStores/${STORE_ID}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created consent store" PASS cloud/create-gcloud-list.json "found ${STORE_ID}"
  else
    mv_record create "gcloud list includes created consent store" FAIL cloud/create-gcloud-list.json "consent store ${STORE_ID} not found in list"
  fi

  # Functional check: query consents endpoint on the newly created consent store
  LIST_CONSENTS_CODE="$(mv_rest create list-consents GET "${STORE_URL}/consents")"
  mv_expect_http create "REST GET consents on store returns 200" 200 "${LIST_CONSENTS_CODE}" "cloud/create-list-consents.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update HealthcareConsentStore "${STORE_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update HealthcareConsentStore "${STORE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"
  WANT_UPDATED_TTL="$(jq -r '.spec.defaultConsentTtl // empty' "${SNAP_UPDATE}")"
  WANT_UPDATED_ENABLE_CREATE_ON_UPDATE="$(jq -r '.spec | if has("enableConsentCreateOnUpdate") then (.enableConsentCreateOnUpdate | tostring) else empty end' "${SNAP_UPDATE}")"

  mv_wait_http update store "${STORE_URL}" 200
  if [[ -n "${WANT_UPDATED_TTL}" ]]; then
    mv_expect_jq update "cloud defaultConsentTtl updated to new spec" "${MV_RUN_DIR}/cloud/update-store.json" '.defaultConsentTtl' "${WANT_UPDATED_TTL}"
  fi
  if [[ -n "${WANT_UPDATED_ENABLE_CREATE_ON_UPDATE}" ]]; then
    mv_expect_jq update "cloud enableConsentCreateOnUpdate updated to new spec" "${MV_RUN_DIR}/cloud/update-store.json" '(.enableConsentCreateOnUpdate // false | tostring)' "${WANT_UPDATED_ENABLE_CREATE_ON_UPDATE}"
  fi

  mv_cli update gcloud-describe -- gcloud healthcare consent-stores describe "${STORE_ID}" \
    --dataset="${DATASET_ID}" --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPDATED_TTL}" ]]; then
    mv_expect_jq update "gcloud describe defaultConsentTtl matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.defaultConsentTtl' "${WANT_UPDATED_TTL}"
  fi
  if [[ -n "${WANT_UPDATED_ENABLE_CREATE_ON_UPDATE}" ]]; then
    mv_expect_jq update "gcloud describe enableConsentCreateOnUpdate matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '(.enableConsentCreateOnUpdate // false | tostring)' "${WANT_UPDATED_ENABLE_CREATE_ON_UPDATE}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady HealthcareConsentStore "${STORE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete HealthcareConsentStore "${STORE_K8S}" 300
mv_wait_http delete store-gone "${STORE_URL}" 404

# In Cloud Healthcare API, CreateConsentStore logs with resourceName set to parent dataset
# (with consentStoreId in request/response), while UpdateConsentStore and DeleteConsentStore log
# with resourceName set to consentStores/${STORE_ID}.
EXPECTED_AUDIT="DeleteConsentStore"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateConsentStore,DeleteConsentStore"
fi
mv_expect_audit delete audit-store-update-delete "consentStores/${STORE_ID}" "${EXPECTED_AUDIT}"

CREATE_AUDIT_OUT="cloud/delete-audit-store-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"healthcare.googleapis.com\" AND protoPayload.methodName=\"google.cloud.healthcare.v1.consent.ConsentService.CreateConsentStore\" AND (protoPayload.request.consentStoreId=\"${STORE_ID}\" OR protoPayload.response.name:\"${STORE_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateConsentStore" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateConsentStore called" "CreateConsentStore" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud healthcare consent-stores list \
    --dataset="${DATASET_ID}" --location="${LOCATION}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${DATASET_PATH}/consentStores/${STORE_ID}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "gcloud list no longer includes deleted consent store" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "gcloud list no longer includes deleted consent store" FAIL cloud/delete-gcloud-list.json "consent store still listed in gcloud output"
  fi

  # Functional check: GET consents returns 404 after store deletion
  LIST_CONSENTS_AFTER_DELETE="$(mv_rest delete list-consents-after-delete GET "${STORE_URL}/consents")"
  mv_expect_http delete "REST GET consents returns 404 after delete" 404 "${LIST_CONSENTS_AFTER_DELETE}" "cloud/delete-list-consents-after-delete.json"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown HealthcareDataset "${DATASET_K8S}" 300
  mv_wait_http teardown dataset-gone "${DATASET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
