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

# Human-style validation of the TranslateDataset controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/translatedataset/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the translatedataset-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (REST list datasets)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/translate/v1alpha1/translatedataset/translatedataset-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TranslateDataset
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

DATASET_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get translatedataset "${DATASET_K8S}" >/dev/null 2>&1 && mv_delete cleanup TranslateDataset "${DATASET_K8S}" 300
  fi

  if [[ -n "${DATASET_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-dataset GET "${DATASET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" PASS cloud/cleanup-leakcheck-dataset.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "could not verify (HTTP ${code}); check manually via REST GET ${DATASET_URL}"
    else
      mv_record cleanup "no leaked GCP resources (dataset gone)" FAIL cloud/cleanup-leakcheck-dataset.json \
        "HTTP ${code}; clean up manually via REST DELETE ${DATASET_URL}"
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
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup translate.googleapis.com logging.googleapis.com
mv_up

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create TranslateDataset "${DATASET_K8S}" 300
SNAP="$(mv_snapshot create TranslateDataset "${DATASET_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
[[ -n "${EXTERNAL_REF}" ]] || mv_die "status.externalRef was not populated"

DATASET_ID="$(echo "${EXTERNAL_REF}" | awk -F'/' '{print $NF}')"
DATASET_URL="https://translate.googleapis.com/v3/${EXTERNAL_REF}"
DATASET_LIST_URL="https://translate.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/datasets"

mv_wait_http create dataset "${DATASET_URL}" 200

# Spec field assertions against cloud state
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_SOURCE_LANG="$(jq -r '.spec.sourceLanguageCode // empty' "${SNAP}")"
if [[ -n "${WANT_SOURCE_LANG}" ]]; then
  mv_expect_jq create "cloud sourceLanguageCode matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.sourceLanguageCode' "${WANT_SOURCE_LANG}"
fi

WANT_TARGET_LANG="$(jq -r '.spec.targetLanguageCode // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_LANG}" ]]; then
  mv_expect_jq create "cloud targetLanguageCode matches spec" "${MV_RUN_DIR}/cloud/create-dataset.json" '.targetLanguageCode' "${WANT_TARGET_LANG}"
fi

# Functional check: REST GET list datasets
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create rest-list GET "${DATASET_LIST_URL}")"
  mv_expect_http create "REST GET list datasets returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg id "${DATASET_ID}" '[.datasets[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  if [[ -n "${FOUND_NAME}" ]]; then
    mv_record create "functional check: REST list returns created dataset" PASS cloud/create-rest-list.json "found dataset ${DATASET_ID} in list"
  else
    mv_record create "functional check: REST list returns created dataset" FAIL cloud/create-rest-list.json "dataset ${DATASET_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update TranslateDataset "${DATASET_K8S}" 300
  SNAP="$(mv_snapshot update TranslateDataset "${DATASET_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update dataset "${DATASET_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "" \
    "TranslateDataset is immutable in GCP (datasets cannot be updated in place); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady TranslateDataset "${DATASET_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TranslateDataset "${DATASET_K8S}" 300
mv_wait_http delete dataset-gone "${DATASET_URL}" 404

# Audit logs check: DeleteDataset has resourceName matching datasets/${DATASET_ID},
# while CreateDataset has resourceName matching parent location (locations/${LOCATION}).
mv_expect_audit delete audit-dataset "datasets/${DATASET_ID}" "DeleteDataset"

CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"translate.googleapis.com\" AND protoPayload.methodName=\"google.cloud.translation.v3.TranslationService.CreateDataset\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
  >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
mv_expect_eq delete "audit log CreateDataset called" "CreateDataset" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete rest-list GET "${DATASET_LIST_URL}")"
  mv_expect_http delete "REST GET list datasets after delete returns 200" 200 "${LIST_CODE}" "cloud/delete-rest-list.json"
  FOUND_NAME="$(jq -r --arg id "${DATASET_ID}" '[.datasets[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list.json")"
  if [[ -z "${FOUND_NAME}" ]]; then
    mv_record delete "functional check: dataset no longer listed in location" PASS cloud/delete-rest-list.json "dataset confirmed absent"
  else
    mv_record delete "functional check: dataset no longer listed in location" FAIL cloud/delete-rest-list.json "dataset still in list"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
