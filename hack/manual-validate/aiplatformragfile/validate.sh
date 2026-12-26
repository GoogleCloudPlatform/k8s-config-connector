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

# Human-style validation of the AIPlatformRAGFile controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformragfile/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformragfile-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformragfile/aiplatformragfile-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformRAGFile
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

RAGFILE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
RAGFILE_K8S="${RAGFILE_K8S:-aiplatformragfile-${MV_UNIQUE_ID}}"

CORPUS_K8S=""
if [[ -n "${DEPS}" ]]; then
  CORPUS_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" || true)"
fi
CORPUS_K8S="${CORPUS_K8S:-ragcorpus-${MV_UNIQUE_ID}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${DEPS:-${CREATE}}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-us-central1}"

RAGFILE_DISPLAY_NAME="$(grep -m1 '^[[:space:]]*displayName:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
RAGFILE_DISPLAY_NAME="${RAGFILE_DISPLAY_NAME:-ragfile-${MV_UNIQUE_ID}}"

API_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1"
CORPORA_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/ragCorpora"

# Wait for a resource to become Ready while logging progress periodically to keep output alive
wait_ready_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-120}"
  (
    while :; do
      sleep 15
      local s
      s="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='ready={.status.conditions[?(@.type=="Ready")].status} reason={.status.conditions[?(@.type=="Ready")].reason} msg={.status.conditions[?(@.type=="Ready")].message}' 2>/dev/null || true)"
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

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformragfile "${RAGFILE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformRAGFile "${RAGFILE_K8S}" 300
    if [[ -n "${CORPUS_K8S}" ]]; then
      mv_kubectl get aiplatformragcorpus "${CORPUS_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformRAGCorpus "${CORPUS_K8S}" 300
    fi
  fi

  # Leak check: Verify RAG file is gone
  if [[ -n "${RAGFILE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-ragfile GET "${RAGFILE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (RAG file gone)" PASS cloud/cleanup-leakcheck-ragfile.json "HTTP 404"
    elif [[ "${code}" == "200" ]]; then
      mv_record cleanup "no leaked GCP resources (RAG file gone)" FAIL cloud/cleanup-leakcheck-ragfile.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${RAGFILE_URL}'"
    else
      mv_record cleanup "no leaked GCP resources (RAG file endpoint check)" INFO cloud/cleanup-leakcheck-ragfile.json "HTTP ${code}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (RAG file never created)" PASS "" "RAG file was never created in GCP"
  fi

  # Leak check: Verify RAG corpus is gone
  if [[ -n "${CORPUS_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-ragcorpus GET "${CORPUS_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (RAG corpus gone)" PASS cloud/cleanup-leakcheck-ragcorpus.json "HTTP 404"
    elif [[ "${code}" == "200" ]]; then
      mv_record cleanup "no leaked GCP resources (RAG corpus gone)" FAIL cloud/cleanup-leakcheck-ragcorpus.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${CORPUS_URL}'"
    else
      mv_record cleanup "no leaked GCP resources (RAG corpus endpoint check)" INFO cloud/cleanup-leakcheck-ragcorpus.json "HTTP ${code}"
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
mv_enable_apis setup aiplatform.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  wait_ready_with_progress deps AIPlatformRAGCorpus "${CORPUS_K8S}" 300
  SNAP_CORPUS="$(mv_snapshot deps AIPlatformRAGCorpus "${CORPUS_K8S}")"
  CORPUS_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP_CORPUS}")"
  CORPUS_ID="${CORPUS_EXT_REF##*/}"
  [[ -n "${CORPUS_ID}" ]] || mv_die "could not determine corpus ID from status.externalRef: ${CORPUS_EXT_REF}"
  CORPUS_URL="${CORPORA_URL}/${CORPUS_ID}"
  RAGFILES_LIST_URL="${CORPUS_URL}/ragFiles"
  mv_wait_http deps corpus "${CORPUS_URL}" 200
  mv_record deps "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for Vertex AI RagCorpus; verified via REST"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
# Allow wait_ready_with_progress to record PASS or FAIL without aborting the script
wait_ready_with_progress create AIPlatformRAGFile "${RAGFILE_K8S}" 120 || true
SNAP="$(mv_snapshot create AIPlatformRAGFile "${RAGFILE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

RAGFILE_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
if [[ -n "${RAGFILE_EXT_REF}" ]]; then
  RAGFILE_ID="${RAGFILE_EXT_REF##*/}"
  RAGFILE_URL="${CORPUS_URL}/ragFiles/${RAGFILE_ID}"
else
  RAGFILE_ID=""
  RAGFILE_URL=""
fi

# Functional check: REST GET list ragFiles under the parent corpus
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-ragfiles GET "${RAGFILES_LIST_URL}")"
  mv_expect_http create "REST GET list ragFiles returns 200" 200 "${LIST_CODE}" "cloud/create-list-ragfiles.json"
  if [[ -n "${RAGFILE_ID}" ]]; then
    FOUND_FILE="$(jq -r --arg id "${RAGFILE_ID}" '[.ragFiles[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-ragfiles.json")"
  else
    FOUND_FILE="$(jq -r --arg name "${RAGFILE_DISPLAY_NAME}" '[.ragFiles[]? | select(.displayName == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-ragfiles.json")"
    if [[ -n "${FOUND_FILE}" ]]; then
      RAGFILE_ID="${FOUND_FILE##*/}"
      RAGFILE_URL="${CORPUS_URL}/ragFiles/${RAGFILE_ID}"
    fi
  fi

  if [[ -n "${FOUND_FILE}" ]]; then
    mv_record create "functional check: REST list ragFiles returns created file" PASS cloud/create-list-ragfiles.json "found ragFile ${FOUND_FILE} in list"
  else
    mv_record create "functional check: REST list ragFiles returns created file" FAIL cloud/create-list-ragfiles.json "ragFile not found in list"
  fi
fi

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI RagFile
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for Vertex AI RagFile; verified via REST"

# Out-of-band REST check and spec field comparisons
if [[ -n "${RAGFILE_URL}" ]]; then
  mv_wait_http create ragfile "${RAGFILE_URL}" 200

  # Verify cloud resource name matches expected format and status.externalRef
  GOT_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-ragfile.json")"
  if [[ "${GOT_NAME}" =~ ^projects/.*/locations/${LOCATION}/ragCorpora/${CORPUS_ID}/ragFiles/${RAGFILE_ID}$ ]]; then
    mv_record create "cloud resource name matches expected format" PASS cloud/create-ragfile.json "${GOT_NAME}"
  else
    mv_record create "cloud resource name matches expected format" FAIL cloud/create-ragfile.json "got ${GOT_NAME}"
  fi
  mv_expect_eq create "status.externalRef matches cloud resource name" "${GOT_NAME}" "${RAGFILE_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

  # Compare spec fields against cloud response
  WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-ragfile.json" '.displayName' "${WANT_DISPLAY_NAME}"
  fi

  WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-ragfile.json" '.description' "${WANT_DESCRIPTION}"
  fi

  # Verify state in cloud
  mv_expect_jq create "cloud fileStatus.state is ACTIVE" "${MV_RUN_DIR}/cloud/create-ragfile.json" '.fileStatus.state' "ACTIVE"
else
  # RAG file was not created in GCP
  mv_record create "REST GET ragfile" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "RAG file was not created in GCP (controller failed to upload file)"
  mv_record create "cloud resource name matches expected format" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "resource not created in GCP"
  mv_record create "status.externalRef matches cloud resource name" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "status.externalRef not populated"
  WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_record create "cloud displayName matches spec" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "resource not created in GCP"
  fi
  WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_record create "cloud description matches spec" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "resource not created in GCP"
  fi
  mv_record create "cloud fileStatus.state is ACTIVE" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "resource not created in GCP"
fi

# --- Phase: update (AIPlatformRAGFile is immutable in GCP API) ---------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  wait_ready_with_progress update AIPlatformRAGFile "${RAGFILE_K8S}" 300 || true
  SNAP_UPD="$(mv_snapshot update AIPlatformRAGFile "${RAGFILE_K8S}")"
  if [[ -n "${RAGFILE_URL}" ]]; then
    mv_wait_http update ragfile "${RAGFILE_URL}" 200
  fi
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "AIPlatformRAGFile is immutable in GCP (there is no UpdateRagFile RPC); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AIPlatformRAGFile "${RAGFILE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformRAGFile "${RAGFILE_K8S}" 300
if [[ -n "${RAGFILE_URL}" ]]; then
  mv_wait_http delete ragfile-gone "${RAGFILE_URL}" 404
else
  mv_record delete "REST GET ragfile-gone returns 404" PASS "" "RAG file was never created in GCP"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  DEL_LIST_CODE="$(mv_rest delete list-ragfiles GET "${RAGFILES_LIST_URL}")"
  mv_expect_http delete "REST GET list ragFiles after delete returns 200" 200 "${DEL_LIST_CODE}" "cloud/delete-list-ragfiles.json"
  if [[ -n "${RAGFILE_ID}" ]]; then
    FOUND_FILE_DEL="$(jq -r --arg id "${RAGFILE_ID}" '[.ragFiles[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-ragfiles.json")"
  else
    FOUND_FILE_DEL="$(jq -r --arg name "${RAGFILE_DISPLAY_NAME}" '[.ragFiles[]? | select(.displayName == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-ragfiles.json")"
  fi
  if [[ -z "${FOUND_FILE_DEL}" ]]; then
    mv_record delete "functional check: ragFile no longer listed in corpus" PASS cloud/delete-list-ragfiles.json "ragFile confirmed absent from corpus"
  else
    mv_record delete "functional check: ragFile no longer listed in corpus" FAIL cloud/delete-list-ragfiles.json "ragFile still present in corpus list"
  fi
fi

# Cloud Audit Logs check
if [[ -n "${RAGFILE_ID}" ]]; then
  mv_expect_audit delete audit-ragfile "ragFiles/${RAGFILE_ID}" "DeleteRagFile" 180
else
  mv_record delete "audit log write calls on ragfile" INFO "" "RAG file was never created in GCP; audit check skipped"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CORPUS_K8S}" ]]; then
  mv_delete teardown AIPlatformRAGCorpus "${CORPUS_K8S}" 300
  mv_wait_http teardown corpus-gone "${CORPUS_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
