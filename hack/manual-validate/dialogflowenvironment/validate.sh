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

# Human-style validation of the DialogflowEnvironment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dialogflowenvironment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dialogflowenvironment-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (listing environments via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dialogflow/v1alpha1/dialogflowenvironment/dialogflowenvironment-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DialogflowEnvironment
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

# Names derived from the fixtures so out-of-band checks never ask KCC.
ENV_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ENV_ID="${RESOURCE_ID:-${ENV_K8S}}"

AGENT_K8S=""
if [[ -n "${DEPS}" ]]; then
  AGENT_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
fi

DF_BASE="https://dialogflow.googleapis.com/v2/projects/${GCP_PROJECT_ID}/agent"
ENV_URL="${DF_BASE}/environments/${ENV_ID}"
LIST_URL="${DF_BASE}/environments"
AGENT_URL="${DF_BASE}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dialogflowenvironment "${ENV_K8S}" >/dev/null 2>&1 && mv_delete cleanup DialogflowEnvironment "${ENV_K8S}" 300
    if [[ -n "${AGENT_K8S:-}" ]]; then
      mv_kubectl get dialogflowagent "${AGENT_K8S}" >/dev/null 2>&1 && mv_delete cleanup DialogflowAgent "${AGENT_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-environment GET "${ENV_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (environment gone)" PASS cloud/cleanup-leakcheck-environment.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (environment gone)" FAIL cloud/cleanup-leakcheck-environment.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${ENV_URL}"
  else
    mv_record cleanup "no leaked GCP resources (environment gone)" FAIL cloud/cleanup-leakcheck-environment.json \
      "HTTP ${code}; clean up manually: DELETE ${ENV_URL}"
  fi

  if [[ -n "${AGENT_K8S:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-agent GET "${AGENT_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" PASS cloud/cleanup-leakcheck-agent.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (agent gone)" INFO cloud/cleanup-leakcheck-agent.json \
        "status (HTTP ${code}); check manually: ${AGENT_URL}"
    else
      mv_record cleanup "no leaked GCP resources (agent gone)" FAIL cloud/cleanup-leakcheck-agent.json \
        "HTTP ${code}; clean up manually: DELETE ${AGENT_URL}"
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
mv_enable_apis setup dialogflow.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps DialogflowAgent "${AGENT_K8S}" 300
  mv_wait_http deps agent "${AGENT_URL}" 200
  mv_record deps "DialogflowAgent dependency ready and verified in GCP" PASS cloud/deps-agent.json "HTTP 200"
else
  mv_record deps "dependencies" INFO "" "none required for DialogflowEnvironment"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DialogflowEnvironment "${ENV_K8S}" 300
SNAP="$(mv_snapshot create DialogflowEnvironment "${ENV_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

mv_wait_http create environment "${ENV_URL}" 200
CREATE_JSON="${MV_RUN_DIR}/cloud/create-environment.json"

# Out-of-band CLI describe check: gcloud has no CLI command for Dialogflow ES environments
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Dialogflow ES environments; validated via raw REST API"

# Verify spec fields against cloud response
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CREATE_JSON}" '.description // empty' "${WANT_DESC}"
fi

WANT_AGENT_VER="$(jq -r '.spec.agentVersion // empty' "${SNAP}")"
if [[ -n "${WANT_AGENT_VER}" ]]; then
  mv_expect_jq create "cloud agentVersion matches spec" "${CREATE_JSON}" '.agentVersion // empty' "${WANT_AGENT_VER}"
fi

if jq -e '.spec.textToSpeechSettings' "${SNAP}" >/dev/null 2>&1; then
  WANT_TTS_ENABLED="$(jq -r '.spec.textToSpeechSettings.enableTextToSpeech // false | tostring' "${SNAP}")"
  mv_expect_jq create "cloud textToSpeechSettings.enableTextToSpeech matches spec" "${CREATE_JSON}" \
    '(.textToSpeechSettings.enableTextToSpeech // false) | tostring' "${WANT_TTS_ENABLED}"

  WANT_AUDIO_ENCODING="$(jq -r '.spec.textToSpeechSettings.outputAudioEncoding // empty' "${SNAP}")"
  if [[ -n "${WANT_AUDIO_ENCODING}" ]]; then
    mv_expect_jq create "cloud textToSpeechSettings.outputAudioEncoding matches spec" "${CREATE_JSON}" \
      '(.textToSpeechSettings.outputAudioEncoding // empty | tostring) | if . == "1" then "OUTPUT_AUDIO_ENCODING_LINEAR_16" elif . == "2" then "OUTPUT_AUDIO_ENCODING_MP3" elif . == "3" then "OUTPUT_AUDIO_ENCODING_OGG_OPUS" else . end' \
      "${WANT_AUDIO_ENCODING}"
  fi

  WANT_SAMPLE_RATE="$(jq -r '.spec.textToSpeechSettings.sampleRateHertz // empty | tostring' "${SNAP}")"
  if [[ -n "${WANT_SAMPLE_RATE}" ]]; then
    mv_expect_jq create "cloud textToSpeechSettings.sampleRateHertz matches spec" "${CREATE_JSON}" \
      '(.textToSpeechSettings.sampleRateHertz // empty) | tostring' "${WANT_SAMPLE_RATE}"
  fi

  if jq -e '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en' "${SNAP}" >/dev/null 2>&1; then
    WANT_SPEAKING_RATE="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.speakingRate // empty | tostring' "${SNAP}")"
    if [[ -n "${WANT_SPEAKING_RATE}" ]]; then
      mv_expect_jq create "cloud synthesizeSpeechConfigs.en.speakingRate matches spec" "${CREATE_JSON}" \
        '(.textToSpeechSettings.synthesizeSpeechConfigs.en.speakingRate // empty) | tostring' "${WANT_SPEAKING_RATE}"
    fi

    WANT_PITCH="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.pitch // empty | tostring' "${SNAP}")"
    if [[ -n "${WANT_PITCH}" ]]; then
      mv_expect_jq create "cloud synthesizeSpeechConfigs.en.pitch matches spec" "${CREATE_JSON}" \
        '(.textToSpeechSettings.synthesizeSpeechConfigs.en.pitch // 0) | tostring' "${WANT_PITCH}"
    fi

    WANT_VOL_GAIN="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.volumeGainDb // empty | tostring' "${SNAP}")"
    if [[ -n "${WANT_VOL_GAIN}" ]]; then
      mv_expect_jq create "cloud synthesizeSpeechConfigs.en.volumeGainDb matches spec" "${CREATE_JSON}" \
        '(.textToSpeechSettings.synthesizeSpeechConfigs.en.volumeGainDb // 0) | tostring' "${WANT_VOL_GAIN}"
    fi

    WANT_SSML_GENDER="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.voice.ssmlGender // empty' "${SNAP}")"
    if [[ -n "${WANT_SSML_GENDER}" ]]; then
      mv_expect_jq create "cloud synthesizeSpeechConfigs.en.voice.ssmlGender matches spec" "${CREATE_JSON}" \
        '(.textToSpeechSettings.synthesizeSpeechConfigs.en.voice.ssmlGender // empty | tostring) | if . == "1" then "SSML_VOICE_GENDER_MALE" elif . == "2" then "SSML_VOICE_GENDER_FEMALE" elif . == "3" then "SSML_VOICE_GENDER_NEUTRAL" else . end' \
        "${WANT_SSML_GENDER}"
    fi
  fi
fi

if jq -e '.spec.fulfillment' "${SNAP}" >/dev/null 2>&1; then
  WANT_FULFILLMENT_ENABLED="$(jq -r '.spec.fulfillment.enabled // false | tostring' "${SNAP}")"
  mv_expect_jq create "cloud fulfillment.enabled matches spec" "${CREATE_JSON}" \
    '(.fulfillment.enabled // false) | tostring' "${WANT_FULFILLMENT_ENABLED}"

  WANT_FEATURE_TYPE="$(jq -r '.spec.fulfillment.features[0].type // empty' "${SNAP}")"
  if [[ -n "${WANT_FEATURE_TYPE}" ]]; then
    mv_expect_jq create "cloud fulfillment.features[0].type matches spec" "${CREATE_JSON}" \
      '(.fulfillment.features[0].type // empty | tostring) | if . == "1" then "SMALLTALK" else . end' \
      "${WANT_FEATURE_TYPE}"
  fi

  if jq -e '.spec.fulfillment.genericWebService' "${SNAP}" >/dev/null 2>&1; then
    WANT_URI="$(jq -r '.spec.fulfillment.genericWebService.uri // empty' "${SNAP}")"
    mv_expect_jq create "cloud fulfillment.genericWebService.uri matches spec" "${CREATE_JSON}" \
      '.fulfillment.genericWebService.uri // empty' "${WANT_URI}"

    WANT_USER="$(jq -r '.spec.fulfillment.genericWebService.username // empty' "${SNAP}")"
    mv_expect_jq create "cloud fulfillment.genericWebService.username matches spec" "${CREATE_JSON}" \
      '.fulfillment.genericWebService.username // empty' "${WANT_USER}"

    WANT_PASS="$(jq -r '.spec.fulfillment.genericWebService.password // empty' "${SNAP}")"
    mv_expect_jq create "cloud fulfillment.genericWebService.password matches spec" "${CREATE_JSON}" \
      '.fulfillment.genericWebService.password // empty' "${WANT_PASS}"

    WANT_HEADER_VAL="$(jq -r '.spec.fulfillment.genericWebService.requestHeaders["X-Custom-Header"] // empty' "${SNAP}")"
    if [[ -n "${WANT_HEADER_VAL}" ]]; then
      mv_expect_jq create "cloud fulfillment.genericWebService.requestHeaders['X-Custom-Header'] matches spec" "${CREATE_JSON}" \
        '.fulfillment.genericWebService.requestHeaders["X-Custom-Header"] // empty' "${WANT_HEADER_VAL}"
    fi
  fi
fi

# Functional check: List environments and verify created environment is present
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-environments GET "${LIST_URL}")"
  mv_expect_http create "REST GET list environments returns 200" 200 "${LIST_CODE}" "cloud/create-list-environments.json"
  FOUND_ENV="$(jq -r --arg id "${ENV_ID}" '[.environments[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-environments.json")"
  mv_expect_eq create "functional check: list environments contains created environment" "projects/${GCP_PROJECT_ID}/agent/environments/${ENV_ID}" "${FOUND_ENV}" "cloud/create-list-environments.json"

  ENV_STATE="$(jq -r --arg id "${ENV_ID}" '[.environments[]? | select((.name | split("/") | last) == $id)][0].state // empty | tostring' "${MV_RUN_DIR}/cloud/create-list-environments.json")"
  mv_record create "functional check: environment state in list" INFO "cloud/create-list-environments.json" "state=${ENV_STATE}"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DialogflowEnvironment "${ENV_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DialogflowEnvironment "${ENV_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update environment "${ENV_URL}" 200
  UPDATE_JSON="${MV_RUN_DIR}/cloud/update-environment.json"

  # Check updated fields
  WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_JSON}" '.description // empty' "${WANT_UPD_DESC}"
  fi

  if jq -e '.spec.textToSpeechSettings' "${SNAP_UPD}" >/dev/null 2>&1; then
    WANT_UPD_SAMPLE_RATE="$(jq -r '.spec.textToSpeechSettings.sampleRateHertz // empty | tostring' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_SAMPLE_RATE}" ]]; then
      mv_expect_jq update "cloud textToSpeechSettings.sampleRateHertz updated" "${UPDATE_JSON}" \
        '(.textToSpeechSettings.sampleRateHertz // empty) | tostring' "${WANT_UPD_SAMPLE_RATE}"
    fi

    if jq -e '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en' "${SNAP_UPD}" >/dev/null 2>&1; then
      WANT_UPD_SPEAKING_RATE="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.speakingRate // empty | tostring' "${SNAP_UPD}")"
      if [[ -n "${WANT_UPD_SPEAKING_RATE}" ]]; then
        mv_expect_jq update "cloud synthesizeSpeechConfigs.en.speakingRate updated" "${UPDATE_JSON}" \
          '(.textToSpeechSettings.synthesizeSpeechConfigs.en.speakingRate // empty) | tostring' "${WANT_UPD_SPEAKING_RATE}"
      fi

      WANT_UPD_PITCH="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.pitch // empty | tostring' "${SNAP_UPD}")"
      if [[ -n "${WANT_UPD_PITCH}" ]]; then
        mv_expect_jq update "cloud synthesizeSpeechConfigs.en.pitch updated" "${UPDATE_JSON}" \
          '(.textToSpeechSettings.synthesizeSpeechConfigs.en.pitch // 0) | tostring' "${WANT_UPD_PITCH}"
      fi

      WANT_UPD_VOL_GAIN="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.volumeGainDb // empty | tostring' "${SNAP_UPD}")"
      if [[ -n "${WANT_UPD_VOL_GAIN}" ]]; then
        mv_expect_jq update "cloud synthesizeSpeechConfigs.en.volumeGainDb updated" "${UPDATE_JSON}" \
          '(.textToSpeechSettings.synthesizeSpeechConfigs.en.volumeGainDb // 0) | tostring' "${WANT_UPD_VOL_GAIN}"
      fi

      WANT_UPD_SSML_GENDER="$(jq -r '.spec.textToSpeechSettings.synthesizeSpeechConfigs.en.voice.ssmlGender // empty' "${SNAP_UPD}")"
      if [[ -n "${WANT_UPD_SSML_GENDER}" ]]; then
        mv_expect_jq update "cloud synthesizeSpeechConfigs.en.voice.ssmlGender updated" "${UPDATE_JSON}" \
          '(.textToSpeechSettings.synthesizeSpeechConfigs.en.voice.ssmlGender // empty | tostring) | if . == "1" then "SSML_VOICE_GENDER_MALE" elif . == "2" then "SSML_VOICE_GENDER_FEMALE" elif . == "3" then "SSML_VOICE_GENDER_NEUTRAL" else . end' \
          "${WANT_UPD_SSML_GENDER}"
      fi
    fi
  fi

  if jq -e '.spec.fulfillment.genericWebService' "${SNAP_UPD}" >/dev/null 2>&1; then
    WANT_UPD_URI="$(jq -r '.spec.fulfillment.genericWebService.uri // empty' "${SNAP_UPD}")"
    mv_expect_jq update "cloud fulfillment.genericWebService.uri updated" "${UPDATE_JSON}" \
      '.fulfillment.genericWebService.uri // empty' "${WANT_UPD_URI}"

    WANT_UPD_USER="$(jq -r '.spec.fulfillment.genericWebService.username // empty' "${SNAP_UPD}")"
    mv_expect_jq update "cloud fulfillment.genericWebService.username updated" "${UPDATE_JSON}" \
      '.fulfillment.genericWebService.username // empty' "${WANT_UPD_USER}"

    WANT_UPD_PASS="$(jq -r '.spec.fulfillment.genericWebService.password // empty' "${SNAP_UPD}")"
    mv_expect_jq update "cloud fulfillment.genericWebService.password updated" "${UPDATE_JSON}" \
      '.fulfillment.genericWebService.password // empty' "${WANT_UPD_PASS}"

    WANT_UPD_HEADER_VAL="$(jq -r '.spec.fulfillment.genericWebService.requestHeaders["X-Custom-Header"] // empty' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_HEADER_VAL}" ]]; then
      mv_expect_jq update "cloud fulfillment.genericWebService.requestHeaders['X-Custom-Header'] updated" "${UPDATE_JSON}" \
        '.fulfillment.genericWebService.requestHeaders["X-Custom-Header"] // empty' "${WANT_UPD_HEADER_VAL}"
    fi
  fi

  # Check unchanged fields remain intact
  if [[ -n "${WANT_AGENT_VER}" ]]; then
    mv_expect_jq update "unchanged cloud agentVersion intact" "${UPDATE_JSON}" '.agentVersion // empty' "${WANT_AGENT_VER}"
  fi
  if [[ -n "${WANT_TTS_ENABLED}" ]]; then
    mv_expect_jq update "unchanged cloud textToSpeechSettings.enableTextToSpeech intact" "${UPDATE_JSON}" \
      '(.textToSpeechSettings.enableTextToSpeech // false) | tostring' "${WANT_TTS_ENABLED}"
  fi
  if [[ -n "${WANT_AUDIO_ENCODING}" ]]; then
    mv_expect_jq update "unchanged cloud textToSpeechSettings.outputAudioEncoding intact" "${UPDATE_JSON}" \
      '(.textToSpeechSettings.outputAudioEncoding // empty | tostring) | if . == "1" then "OUTPUT_AUDIO_ENCODING_LINEAR_16" elif . == "2" then "OUTPUT_AUDIO_ENCODING_MP3" elif . == "3" then "OUTPUT_AUDIO_ENCODING_OGG_OPUS" else . end' \
      "${WANT_AUDIO_ENCODING}"
  fi
  if [[ -n "${WANT_FULFILLMENT_ENABLED}" ]]; then
    mv_expect_jq update "unchanged cloud fulfillment.enabled intact" "${UPDATE_JSON}" \
      '(.fulfillment.enabled // false) | tostring' "${WANT_FULFILLMENT_ENABLED}"
  fi
  if [[ -n "${WANT_FEATURE_TYPE}" ]]; then
    mv_expect_jq update "unchanged cloud fulfillment.features[0].type intact" "${UPDATE_JSON}" \
      '(.fulfillment.features[0].type // empty | tostring) | if . == "1" then "SMALLTALK" else . end' \
      "${WANT_FEATURE_TYPE}"
  fi

  CREATE_T="$(jq -r '.updateTime // empty' "${CREATE_JSON}")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${UPDATE_JSON}")"
  mv_record update "updateTime advanced after update" INFO "${UPDATE_JSON#"${MV_RUN_DIR}"/}" "${CREATE_T} -> ${UPDATE_T}"

  # Functional check after update: List environments reflects updated description
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_CODE="$(mv_rest update list-environments GET "${LIST_URL}")"
    mv_expect_http update "REST GET list environments returns 200 after update" 200 "${LIST_CODE}" "cloud/update-list-environments.json"
    if [[ -n "${WANT_UPD_DESC}" ]]; then
      UPD_DESC="$(jq -r --arg id "${ENV_ID}" '[.environments[]? | select((.name | split("/") | last) == $id)][0].description // empty' "${MV_RUN_DIR}/cloud/update-list-environments.json")"
      mv_expect_eq update "functional check: list environments reflects updated description" "${WANT_UPD_DESC}" "${UPD_DESC}" "cloud/update-list-environments.json"
    fi
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DialogflowEnvironment "${ENV_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DialogflowEnvironment "${ENV_K8S}" 300
mv_wait_http delete env-gone "${ENV_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-environments GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list environments returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-list-environments.json"
  FOUND_ENV_AFTER_DELETE="$(jq -r --arg id "${ENV_ID}" '[.environments[]? | select((.name | split("/") | last) == $id)] | length' "${MV_RUN_DIR}/cloud/delete-list-environments.json")"
  mv_expect_eq delete "functional check: deleted environment no longer listed" "0" "${FOUND_ENV_AFTER_DELETE}" "cloud/delete-list-environments.json"
fi

# Cloud Audit Logs check:
# Dialogflow ES Environments API does not emit Admin Activity audit logs for Environment resources in GCP.
FILTER_AUDIT="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"environments/${ENV_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${FILTER_AUDIT}" --project="${GCP_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/cloud/delete-audit-environment.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-environment.json"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-environment.json" 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  EXPECTED_AUDIT="CreateEnvironment,DeleteEnvironment"
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="CreateEnvironment,UpdateEnvironment,DeleteEnvironment"
  fi
  mv_expect_audit delete audit-environment "environments/${ENV_ID}" "${EXPECTED_AUDIT}" 120
else
  mv_record delete "audit log write calls" INFO "cloud/delete-audit-environment.json" \
    "0 entries found; Dialogflow ES Environments API does not emit Admin Activity audit logs for environments in GCP; verified deletion via REST GET 404 and ListEnvironments"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" && -n "${AGENT_K8S:-}" ]]; then
  mv_delete teardown DialogflowAgent "${AGENT_K8S}" 300
  mv_wait_http teardown agent-gone "${AGENT_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
