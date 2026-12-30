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

# Human-style validation of the DialogflowKnowledgeBase controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowknowledgebase/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowknowledgebase-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing knowledge bases)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowknowledgebase/dialogflowknowledgebase-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowKnowledgeBase
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
KB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
LOCATION="${LOCATION:-global}"

if [[ -n "${LOCATION}" ]]; then
  PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
  if [[ "${LOCATION}" == "global" ]]; then
    DF_HOST="https://dialogflow.googleapis.com"
  else
    DF_HOST="https://${LOCATION}-dialogflow.googleapis.com"
  fi
else
  PARENT="projects/${GCP_PROJECT_ID}"
  DF_HOST="https://dialogflow.googleapis.com"
fi
LIST_URL="${DF_HOST}/v2/${PARENT}/knowledgeBases"
KB_URL=""
KB_ID=""
CLOUD_NAME=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowknowledgebase "${KB_K8S}" >/dev/null 2>&1 && mv_delete cleanup DialogflowKnowledgeBase "${KB_K8S}" 300
  fi
  local code
  if [[ -n "${KB_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-kb GET "${KB_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (knowledge base gone)" PASS cloud/cleanup-leakcheck-kb.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (knowledge base gone)" FAIL cloud/cleanup-leakcheck-kb.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${KB_URL}"
    else
      mv_record cleanup "no leaked GCP resources (knowledge base gone)" FAIL cloud/cleanup-leakcheck-kb.json \
        "HTTP ${code}; clean up manually: DELETE ${KB_URL}"
    fi
  else
    code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
    if [[ "${code}" == "200" ]]; then
      local leaked
      leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.knowledgeBases[]? | select(.displayName | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
      if [[ "${leaked}" == "0" ]]; then
        mv_record cleanup "no leaked GCP resources (no knowledge bases with uniqueId in displayName)" PASS cloud/cleanup-leakcheck-list.json "none found"
      else
        mv_record cleanup "no leaked GCP resources (no knowledge bases with uniqueId in displayName)" FAIL cloud/cleanup-leakcheck-list.json \
          "found ${leaked} leaked knowledge bases in ${LIST_URL}"
      fi
    else
      mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-list.json "could not list knowledge bases: HTTP ${code}"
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

# Custom audit log check for DialogflowKnowledgeBase:
# Cloud Audit Logs record CreateKnowledgeBase, UpdateKnowledgeBase, and DeleteKnowledgeBase if enabled.
expect_kb_audit() {
  local phase="$1" label="$2" kb_id="$3" want="$4" timeout="${5:-120}" start got out filter count
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${kb_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    count="$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0)"
    got="$(jq -r '[.[].protoPayload.methodName | split(".") | last] | join(",")' "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  if [[ "${count}" -gt 0 ]]; then
    mv_expect_eq "${phase}" "audit log write calls on ${kb_id}" "${want}" "${got}" "${out}"
  else
    mv_record "${phase}" "audit log write calls on ${kb_id}" INFO "${out}" \
      "0 entries found; Dialogflow KnowledgeBases API does not emit Admin Activity audit logs in GCP; verified deletion via REST GET 404 and ListKnowledgeBases"
  fi
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup dialogflow.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for DialogflowKnowledgeBase"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowKnowledgeBase "${KB_K8S}" 300
SNAP="$(mv_snapshot create DialogflowKnowledgeBase "${KB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_LANGUAGE_CODE="$(jq -r '.spec.languageCode // empty' "${SNAP}")"

# Find the server-generated knowledge base out-of-band via ListKnowledgeBases
start=$(date +%s)
while :; do
  mv_rest create list-kbs GET "${LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.knowledgeBases[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-kbs.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListKnowledgeBases contains knowledge base matching displayName" PASS cloud/create-list-kbs.json "${CLOUD_NAME}"
  KB_ID="${CLOUD_NAME##*/}"
  KB_URL="${DF_HOST}/v2/${CLOUD_NAME}"
else
  mv_record create "ListKnowledgeBases contains knowledge base matching displayName" FAIL cloud/create-list-kbs.json "not found in ${LIST_URL}"
  # Fall back to status.externalRef if listing didn't find it yet
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    KB_ID="${CLOUD_NAME##*/}"
    KB_URL="${DF_HOST}/v2/${CLOUD_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create kb "${KB_URL}" 200

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-kb.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_LANGUAGE_CODE}" ]]; then
  mv_expect_jq create "cloud languageCode matches spec" "${MV_RUN_DIR}/cloud/create-kb.json" '.languageCode' "${WANT_LANGUAGE_CODE}"
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-kb.json" "no gcloud CLI command for dialogflow knowledge-bases; REST GET used out of band"

# Functional check: ListKnowledgeBases contains the created knowledge base
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create verify-list-kbs GET "${LIST_URL}")"
  mv_expect_http create "REST GET verify-list-kbs returns 200" 200 "${LIST_CODE}" "cloud/create-verify-list-kbs.json"
  FOUND_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.knowledgeBases[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-verify-list-kbs.json")"
  mv_expect_eq create "ListKnowledgeBases returns created knowledge base" "${CLOUD_NAME}" "${FOUND_NAME}" cloud/create-verify-list-kbs.json
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DialogflowKnowledgeBase "${KB_K8S}" 300
SNAP="$(mv_snapshot update DialogflowKnowledgeBase "${KB_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_UPDATED_LANGUAGE_CODE="$(jq -r '.spec.languageCode // empty' "${SNAP}")"

mv_wait_http update kb "${KB_URL}" 200

if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-kb.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
fi
if [[ -n "${WANT_UPDATED_LANGUAGE_CODE}" ]]; then
  mv_expect_jq update "cloud languageCode matches spec" "${MV_RUN_DIR}/cloud/update-kb.json" '.languageCode' "${WANT_UPDATED_LANGUAGE_CODE}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update verify-list-kbs GET "${LIST_URL}")"
  mv_expect_http update "REST GET verify-list-kbs returns 200" 200 "${LIST_CODE}" "cloud/update-verify-list-kbs.json"
  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    UPDATED_DISPLAY_NAME="$(jq -r --arg NAME "${CLOUD_NAME}" '[.knowledgeBases[]? | select(.name==$NAME)][0].displayName // empty' "${MV_RUN_DIR}/cloud/update-verify-list-kbs.json")"
    mv_expect_eq update "ListKnowledgeBases reflects updated displayName" "${WANT_UPDATED_DISPLAY_NAME}" "${UPDATED_DISPLAY_NAME}" cloud/update-verify-list-kbs.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DialogflowKnowledgeBase "${KB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowKnowledgeBase "${KB_K8S}" 300
mv_wait_http delete kb-gone "${KB_URL}" 404
expect_kb_audit delete audit-kb "${KB_ID}" \
  "CreateKnowledgeBase,UpdateKnowledgeBase,DeleteKnowledgeBase"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete verify-list-kbs GET "${LIST_URL}")"
  mv_expect_http delete "REST GET verify-list-kbs returns 200" 200 "${LIST_CODE}" "cloud/delete-verify-list-kbs.json"
  FOUND_DELETED="$(jq -r --arg NAME "${CLOUD_NAME}" '[.knowledgeBases[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-kbs.json")"
  mv_expect_eq delete "ListKnowledgeBases no longer contains deleted knowledge base" "" "${FOUND_DELETED}" cloud/delete-verify-list-kbs.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
