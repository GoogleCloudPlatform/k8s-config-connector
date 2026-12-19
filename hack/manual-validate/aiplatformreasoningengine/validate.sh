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

# Human-style validation of the AIPlatformReasoningEngine controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformreasoningengine/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformreasoningengine-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list reasoning engines via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformreasoningengine/aiplatformreasoningengine-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformReasoningEngine
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests so resource IDs / names can be extracted without asking KCC
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

RE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
AI_BASE_V1="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
LIST_URL="${AI_BASE_V1}/reasoningEngines"
RE_ID=""
RE_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformreasoningengine "${RE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformReasoningEngine "${RE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      :
    fi
  fi

  if [[ -n "${RE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-re GET "${RE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (reasoning engine gone)" PASS cloud/cleanup-leakcheck-re.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (reasoning engine gone)" FAIL cloud/cleanup-leakcheck-re.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${RE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (reasoning engine gone)" FAIL cloud/cleanup-leakcheck-re.json \
        "HTTP ${code}; clean up manually: DELETE ${RE_URL}"
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leaked
    leaked="$(jq -r --arg uid "${MV_UNIQUE_ID}" '[.reasoningEngines[]? | select(.displayName | contains($uid))] | length' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || echo 0)"
    if [[ "${leaked}" == "0" ]]; then
      mv_record cleanup "no leaked GCP resources (no reasoning engines with uniqueId in displayName)" PASS cloud/cleanup-leakcheck-list.json "none found"
    else
      mv_record cleanup "no leaked GCP resources (no reasoning engines with uniqueId in displayName)" FAIL cloud/cleanup-leakcheck-list.json \
        "found ${leaked} leaked reasoning engines in ${LIST_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-list.json "could not list reasoning engines: HTTP ${code}"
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

# In Cloud Audit Logs:
# - CreateReasoningEngine request parent is projects/.../locations/..., and operation.id contains the engine ID.
# - UpdateReasoningEngine request resourceName is projects/.../locations/.../reasoningEngines/{id}.
# - DeleteReasoningEngine request resourceName is projects/.../locations/.../reasoningEngines/{id}.
# Querying for the unique numeric RE_ID captures Create, Update, and Delete calls.
expect_reasoningengine_audit() {
  local phase="$1" label="$2" re_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND \"${re_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 10
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on reasoning engine ${re_id}" "${want}" "${got}" "${out}"
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for AIPlatformReasoningEngine"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformReasoningEngine "${RE_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformReasoningEngine "${RE_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"

if [[ -z "${EXTERNAL_REF}" ]]; then
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
else
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
fi

RE_ID="${EXTERNAL_REF##*/}"
RE_URL="${AI_BASE_V1}/reasoningEngines/${RE_ID}"

mv_wait_http create re "${RE_URL}" 200
RE_RESP="${MV_RUN_DIR}/cloud/create-re.json"

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI Reasoning Engines
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI Reasoning Engines; validated via raw REST API"

# Functional check: ListReasoningEngines contains created reasoning engine
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE_LIST="$(mv_rest create list-re GET "${LIST_URL}")"
  mv_expect_http create "REST GET list reasoning engines" 200 "${CODE_LIST}" "cloud/create-list-re.json"
  if jq -e --arg id "${RE_ID}" '[.reasoningEngines[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-re.json" >/dev/null; then
    mv_record create "functional check: ListReasoningEngines contains created engine" PASS cloud/create-list-re.json "found engine ${RE_ID} in list"
  else
    mv_record create "functional check: ListReasoningEngines contains created engine" FAIL cloud/create-list-re.json "engine ${RE_ID} not found in list"
  fi
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${RE_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${RE_RESP}" '.description' "${WANT_DESCRIPTION}"
fi

WANT_LABELS="$(jq -r '.spec.labels // empty | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"
if [[ -n "${WANT_LABELS}" ]]; then
  mv_expect_jq create "cloud labels match spec" "${RE_RESP}" \
    '(.labels // {}) | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${WANT_LABELS}"
fi

WANT_FRAMEWORK="$(jq -r '.spec.spec.agentFramework // empty' "${SNAP}")"
if [[ -n "${WANT_FRAMEWORK}" ]]; then
  mv_expect_jq create "cloud agentFramework matches spec" "${RE_RESP}" '.spec.agentFramework' "${WANT_FRAMEWORK}"
fi

WANT_IMAGE_URI="$(jq -r '.spec.spec.containerSpec.imageURI // empty' "${SNAP}")"
if [[ -n "${WANT_IMAGE_URI}" ]]; then
  mv_expect_jq create "cloud containerSpec.imageUri matches spec" "${RE_RESP}" '.spec.containerSpec.imageUri' "${WANT_IMAGE_URI}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformReasoningEngine "${RE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AIPlatformReasoningEngine "${RE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update re "${RE_URL}" 200
  RE_UPD_RESP="${MV_RUN_DIR}/cloud/update-re.json"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${RE_UPD_RESP}" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi

  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${RE_UPD_RESP}" '.description' "${WANT_UPD_DESCRIPTION}"
  fi

  WANT_UPD_LABELS="$(jq -r '.spec.labels // empty | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_LABELS}" ]]; then
    mv_expect_jq update "cloud labels updated to new spec" "${RE_UPD_RESP}" \
      '(.labels // {}) | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${WANT_UPD_LABELS}"
  fi

  WANT_UPD_FRAMEWORK="$(jq -r '.spec.spec.agentFramework // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_FRAMEWORK}" ]]; then
    mv_expect_jq update "cloud agentFramework matches spec after update" "${RE_UPD_RESP}" '.spec.agentFramework' "${WANT_UPD_FRAMEWORK}"
  fi

  WANT_UPD_IMAGE_URI="$(jq -r '.spec.spec.containerSpec.imageURI // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_IMAGE_URI}" ]]; then
    mv_expect_jq update "cloud containerSpec.imageUri updated to new spec" "${RE_UPD_RESP}" '.spec.containerSpec.imageUri' "${WANT_UPD_IMAGE_URI}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AIPlatformReasoningEngine "${RE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformReasoningEngine "${RE_K8S}" 300
mv_wait_http delete re-gone "${RE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE_DEL_LIST="$(mv_rest delete list-re-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list reasoning engines after delete" 200 "${CODE_DEL_LIST}" "cloud/delete-list-re-after-delete.json"
  if jq -e --arg id "${RE_ID}" '[.reasoningEngines[]? | select(.name | endswith("/" + $id))] | length == 0' "${MV_RUN_DIR}/cloud/delete-list-re-after-delete.json" >/dev/null; then
    mv_record delete "functional check: ListReasoningEngines no longer contains deleted engine" PASS cloud/delete-list-re-after-delete.json "engine ${RE_ID} not found in list"
  else
    mv_record delete "functional check: ListReasoningEngines no longer contains deleted engine" FAIL cloud/delete-list-re-after-delete.json "engine ${RE_ID} still in list"
  fi
fi

expect_reasoningengine_audit delete audit-re "${RE_ID}" \
  "CreateReasoningEngine,UpdateReasoningEngine,DeleteReasoningEngine"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  :
else
  mv_record teardown "dependencies" INFO "" "none to tear down"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
