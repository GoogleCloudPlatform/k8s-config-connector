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

# Human-style validation of the ModelArmorTemplate controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/modelarmortemplate/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the modelarmortemplate-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (sanitize-user-prompt)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/modelarmor/v1alpha1/modelarmortemplate/modelarmortemplate-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ModelArmorTemplate
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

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

TEMPLATE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
TEMPLATE_ID="${TEMPLATE_K8S}"
RESOURCE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/templates/${TEMPLATE_ID}"

# Model Armor requires regional rep endpoints for REST resource inspection
BASE_URL="https://modelarmor.${LOCATION}.rep.googleapis.com/v1"
LIST_URL="${BASE_URL}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/templates"
TEMPLATE_URL="${LIST_URL}/${TEMPLATE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get modelarmortemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ModelArmorTemplate "${TEMPLATE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      :
    fi
  fi

  # Leak check ModelArmorTemplate via REST
  local code
  code="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (template gone)" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TEMPLATE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "HTTP ${code}; clean up manually: gcloud model-armor templates delete ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup modelarmor.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for ModelArmorTemplate"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ModelArmorTemplate "${TEMPLATE_K8S}" 300
SNAP="$(mv_snapshot create ModelArmorTemplate "${TEMPLATE_K8S}")"
CREATE_SNAP="${SNAP}"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

# Verify via REST GET
mv_wait_http create template "${TEMPLATE_URL}" 200
TEMPLATE_RESP="${MV_RUN_DIR}/cloud/create-template.json"

# Compare resource name
mv_expect_jq create "cloud name matches resourceID" "${TEMPLATE_RESP}" '.name // empty' "${RESOURCE_NAME}"

# Compare labels if set in spec
if jq -e '.spec.labels' "${SNAP}" >/dev/null 2>&1; then
  while IFS= read -r key; do
    want_val="$(jq -r --arg k "${key}" '.spec.labels[$k]' "${SNAP}")"
    mv_expect_jq create "cloud label ${key} matches spec" "${TEMPLATE_RESP}" "(.labels[\"${key}\"] // empty)" "${want_val}"
  done < <(jq -r '.spec.labels | keys[]' "${SNAP}")
fi

# Compare templateMetadata fields if set in spec
if jq -e '.spec.templateMetadata' "${SNAP}" >/dev/null 2>&1; then
  # customPromptSafetyErrorCode
  if jq -e '.spec.templateMetadata.customPromptSafetyErrorCode' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.customPromptSafetyErrorCode) | tostring' "${SNAP}")"
    mv_expect_jq create "cloud customPromptSafetyErrorCode matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.customPromptSafetyErrorCode // empty) | tostring' "${want_val}"
  fi
  # customPromptSafetyErrorMessage
  if jq -e '.spec.templateMetadata.customPromptSafetyErrorMessage' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.templateMetadata.customPromptSafetyErrorMessage' "${SNAP}")"
    mv_expect_jq create "cloud customPromptSafetyErrorMessage matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.customPromptSafetyErrorMessage // empty)' "${want_val}"
  fi
  # customLlmResponseSafetyErrorCode
  if jq -e '.spec.templateMetadata.customLlmResponseSafetyErrorCode' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.customLlmResponseSafetyErrorCode) | tostring' "${SNAP}")"
    mv_expect_jq create "cloud customLlmResponseSafetyErrorCode matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.customLlmResponseSafetyErrorCode // empty) | tostring' "${want_val}"
  fi
  # customLlmResponseSafetyErrorMessage
  if jq -e '.spec.templateMetadata.customLlmResponseSafetyErrorMessage' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.templateMetadata.customLlmResponseSafetyErrorMessage' "${SNAP}")"
    mv_expect_jq create "cloud customLlmResponseSafetyErrorMessage matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.customLlmResponseSafetyErrorMessage // empty)' "${want_val}"
  fi
  # enforcementType
  if jq -e '.spec.templateMetadata.enforcementType' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.templateMetadata.enforcementType' "${SNAP}")"
    mv_expect_jq create "cloud enforcementType matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.enforcementType // empty)' "${want_val}"
  fi
  # ignorePartialInvocationFailures
  if jq -e '.spec.templateMetadata.ignorePartialInvocationFailures' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.ignorePartialInvocationFailures) | tostring' "${SNAP}")"
    mv_expect_jq create "cloud ignorePartialInvocationFailures matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.ignorePartialInvocationFailures // empty) | tostring' "${want_val}"
  fi
  # logTemplateOperations
  if jq -e '.spec.templateMetadata.logTemplateOperations' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.logTemplateOperations) | tostring' "${SNAP}")"
    mv_expect_jq create "cloud logTemplateOperations matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.logTemplateOperations // empty) | tostring' "${want_val}"
  fi
  # logSanitizeOperations
  if jq -e '.spec.templateMetadata.logSanitizeOperations' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.logSanitizeOperations) | tostring' "${SNAP}")"
    mv_expect_jq create "cloud logSanitizeOperations matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.logSanitizeOperations // empty) | tostring' "${want_val}"
  fi
  # multiLanguageDetection.enableMultiLanguageDetection
  if jq -e '.spec.templateMetadata.multiLanguageDetection.enableMultiLanguageDetection' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.multiLanguageDetection.enableMultiLanguageDetection) | tostring' "${SNAP}")"
    mv_expect_jq create "cloud multiLanguageDetection matches spec" "${TEMPLATE_RESP}" '(.templateMetadata.multiLanguageDetection.enableMultiLanguageDetection // empty) | tostring' "${want_val}"
  fi
fi

# Compare filterConfig fields if set in spec
if jq -e '.spec.filterConfig' "${SNAP}" >/dev/null 2>&1; then
  # piAndJailbreakFilterSettings
  if jq -e '.spec.filterConfig.piAndJailbreakFilterSettings' "${SNAP}" >/dev/null 2>&1; then
    if jq -e '.spec.filterConfig.piAndJailbreakFilterSettings.filterEnforcement' "${SNAP}" >/dev/null 2>&1; then
      want_val="$(jq -r '.spec.filterConfig.piAndJailbreakFilterSettings.filterEnforcement' "${SNAP}")"
      mv_expect_jq create "cloud piAndJailbreak filterEnforcement matches spec" "${TEMPLATE_RESP}" '(.filterConfig.piAndJailbreakFilterSettings.filterEnforcement // empty)' "${want_val}"
    fi
    if jq -e '.spec.filterConfig.piAndJailbreakFilterSettings.confidenceLevel' "${SNAP}" >/dev/null 2>&1; then
      want_val="$(jq -r '.spec.filterConfig.piAndJailbreakFilterSettings.confidenceLevel' "${SNAP}")"
      mv_expect_jq create "cloud piAndJailbreak confidenceLevel matches spec" "${TEMPLATE_RESP}" '(.filterConfig.piAndJailbreakFilterSettings.confidenceLevel // empty)' "${want_val}"
    fi
  fi
  # maliciousUriFilterSettings
  if jq -e '.spec.filterConfig.maliciousURIFilterSettings' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.filterConfig.maliciousURIFilterSettings.filterEnforcement' "${SNAP}")"
    mv_expect_jq create "cloud maliciousUri filterEnforcement matches spec" "${TEMPLATE_RESP}" '(.filterConfig.maliciousUriFilterSettings.filterEnforcement // empty)' "${want_val}"
  fi
  # sdpSettings.basicConfig
  if jq -e '.spec.filterConfig.sdpSettings.basicConfig' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.filterConfig.sdpSettings.basicConfig.filterEnforcement' "${SNAP}")"
    mv_expect_jq create "cloud sdp basicConfig filterEnforcement matches spec" "${TEMPLATE_RESP}" '(.filterConfig.sdpSettings.basicConfig.filterEnforcement // empty)' "${want_val}"
  fi
  # raiSettings
  if jq -e '.spec.filterConfig.raiSettings.raiFilters' "${SNAP}" >/dev/null 2>&1; then
    want_len="$(jq -r '(.spec.filterConfig.raiSettings.raiFilters // []) | length' "${SNAP}")"
    mv_expect_jq create "cloud raiFilters count matches spec" "${TEMPLATE_RESP}" '(.filterConfig.raiSettings.raiFilters // []) | length' "${want_len}"
    while IFS= read -r filter_type; do
      want_conf="$(jq -r --arg ft "${filter_type}" '([.spec.filterConfig.raiSettings.raiFilters[] | select(.filterType==$ft)][0].confidenceLevel // empty)' "${SNAP}")"
      if [[ -n "${want_conf}" ]]; then
        mv_expect_jq create "cloud raiFilter ${filter_type} confidenceLevel matches spec" "${TEMPLATE_RESP}" "([.filterConfig.raiSettings.raiFilters[]? | select(.filterType==\"${filter_type}\")][0].confidenceLevel // empty)" "${want_conf}"
      fi
    done < <(jq -r '.spec.filterConfig.raiSettings.raiFilters[].filterType' "${SNAP}")
  fi
fi

# Out-of-band CLI checks
mv_cli create gcloud-describe -- gcloud model-armor templates describe "${TEMPLATE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches resourceID" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name // empty' "${RESOURCE_NAME}"

mv_cli create gcloud-list -- gcloud model-armor templates list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
if jq -e --arg id "${TEMPLATE_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
  mv_record create "gcloud model-armor templates list lists the template" PASS cloud/create-gcloud-list.json ""
else
  mv_record create "gcloud model-armor templates list lists the template" FAIL cloud/create-gcloud-list.json "template id not found in list"
fi

# Functional check: sanitize user prompt through the template
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if mv_cli create sanitize-user-prompt -- gcloud model-armor templates sanitize-user-prompt "${TEMPLATE_ID}" \
      --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --user-prompt-data-text="Hello safe world" --format=json; then
    SAN_RESULT="$(jq -r '.sanitizationResult.filterMatchState // .sanitizationResult // empty' "${MV_RUN_DIR}/cloud/create-sanitize-user-prompt.txt" 2>/dev/null || echo "ok")"
    mv_record create "functional check: sanitize-user-prompt succeeds" PASS cloud/create-sanitize-user-prompt.txt "result: ${SAN_RESULT}"
  else
    mv_record create "functional check: sanitize-user-prompt succeeds" FAIL cloud/create-sanitize-user-prompt.txt "command failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ModelArmorTemplate "${TEMPLATE_K8S}" 300
  SNAP="$(mv_snapshot update ModelArmorTemplate "${TEMPLATE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update template "${TEMPLATE_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-template.json"

  # Verify updated and added labels
  if jq -e '.spec.labels' "${SNAP}" >/dev/null 2>&1; then
    while IFS= read -r key; do
      want_val="$(jq -r --arg k "${key}" '.spec.labels[$k]' "${SNAP}")"
      mv_expect_jq update "cloud label ${key} updated" "${UPDATE_RESP}" "(.labels[\"${key}\"] // empty)" "${want_val}"
    done < <(jq -r '.spec.labels | keys[]' "${SNAP}")
  fi

  # Verify removed labels from create phase are no longer present
  if [[ -n "${CREATE_SNAP}" ]] && jq -e '.spec.labels' "${CREATE_SNAP}" >/dev/null 2>&1; then
    while IFS= read -r old_key; do
      if ! jq -e --arg k "${old_key}" '.spec.labels[$k]' "${SNAP}" >/dev/null 2>&1; then
        mv_expect_jq update "cloud label ${old_key} removed" "${UPDATE_RESP}" "(.labels[\"${old_key}\"] // \"unset\")" "unset"
      fi
    done < <(jq -r '.spec.labels | keys[]' "${CREATE_SNAP}")
  fi

  # Verify updated templateMetadata fields
  if jq -e '.spec.templateMetadata.customPromptSafetyErrorCode' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.customPromptSafetyErrorCode) | tostring' "${SNAP}")"
    mv_expect_jq update "cloud customPromptSafetyErrorCode updated" "${UPDATE_RESP}" '(.templateMetadata.customPromptSafetyErrorCode // empty) | tostring' "${want_val}"
  fi
  if jq -e '.spec.templateMetadata.customPromptSafetyErrorMessage' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.templateMetadata.customPromptSafetyErrorMessage' "${SNAP}")"
    mv_expect_jq update "cloud customPromptSafetyErrorMessage updated" "${UPDATE_RESP}" '(.templateMetadata.customPromptSafetyErrorMessage // empty)' "${want_val}"
  fi

  # Verify unchanged fields remain intact
  if jq -e '.spec.templateMetadata.customLlmResponseSafetyErrorCode' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '(.spec.templateMetadata.customLlmResponseSafetyErrorCode) | tostring' "${SNAP}")"
    mv_expect_jq update "cloud customLlmResponseSafetyErrorCode intact" "${UPDATE_RESP}" '(.templateMetadata.customLlmResponseSafetyErrorCode // empty) | tostring' "${want_val}"
  fi
  if jq -e '.spec.templateMetadata.enforcementType' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.templateMetadata.enforcementType' "${SNAP}")"
    mv_expect_jq update "cloud enforcementType intact" "${UPDATE_RESP}" '(.templateMetadata.enforcementType // empty)' "${want_val}"
  fi
  if jq -e '.spec.filterConfig.piAndJailbreakFilterSettings.filterEnforcement' "${SNAP}" >/dev/null 2>&1; then
    want_val="$(jq -r '.spec.filterConfig.piAndJailbreakFilterSettings.filterEnforcement' "${SNAP}")"
    mv_expect_jq update "cloud piAndJailbreak filterEnforcement intact" "${UPDATE_RESP}" '(.filterConfig.piAndJailbreakFilterSettings.filterEnforcement // empty)' "${want_val}"
  fi

  # Functional check after update
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    if mv_cli update sanitize-user-prompt -- gcloud model-armor templates sanitize-user-prompt "${TEMPLATE_ID}" \
        --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --user-prompt-data-text="Hello updated safe world" --format=json; then
      mv_record update "functional check: sanitize-user-prompt after update succeeds" PASS cloud/update-sanitize-user-prompt.txt ""
    else
      mv_record update "functional check: sanitize-user-prompt after update succeeds" FAIL cloud/update-sanitize-user-prompt.txt "command failed"
    fi
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady ModelArmorTemplate "${TEMPLATE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ModelArmorTemplate "${TEMPLATE_K8S}" 300
mv_wait_http delete template-gone "${TEMPLATE_URL}" 404

# Audit check:
# In Model Armor, CreateTemplate logs with resourceName set to parent location (locations/${LOCATION})
# and templateId in protoPayload.request.templateId, while UpdateTemplate and DeleteTemplate log with
# resourceName set to templates/${TEMPLATE_ID}.
# Note: GCP Model Armor API emits two audit log entries for UpdateTemplate (one per authorization scope).
EXPECTED_AUDIT="UpdateTemplate,UpdateTemplate,DeleteTemplate"
if [[ -z "${UPDATE}" ]]; then
  EXPECTED_AUDIT="DeleteTemplate"
fi
mv_expect_audit delete audit-template "templates/${TEMPLATE_ID}" "${EXPECTED_AUDIT}" 120

CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"modelarmor.googleapis.com\" AND protoPayload.request.templateId=\"${TEMPLATE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateTemplate" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateTemplate called" "CreateTemplate" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# Functional check: deleted template cannot sanitize prompts
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if mv_cli delete sanitize-user-prompt-deleted -- gcloud model-armor templates sanitize-user-prompt "${TEMPLATE_ID}" \
      --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --user-prompt-data-text="Hello safe world" --format=json; then
    mv_record delete "functional check: deleted template rejected by sanitize-user-prompt" FAIL cloud/delete-sanitize-user-prompt-deleted.txt "expected command failure, but it succeeded"
  else
    mv_record delete "functional check: deleted template rejected by sanitize-user-prompt" PASS cloud/delete-sanitize-user-prompt-deleted.txt "command failed as expected (template not found)"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
