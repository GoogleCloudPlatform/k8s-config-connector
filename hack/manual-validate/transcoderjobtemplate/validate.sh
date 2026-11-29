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

# Human-style validation of the TranscoderJobTemplate controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/transcoderjobtemplate/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the transcoderjobtemplate-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (gcloud/REST list job templates)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/transcoder/v1alpha1/transcoderjobtemplate/transcoderjobtemplate-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TranscoderJobTemplate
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

# Resource identifiers derived from fixtures so out-of-band checks never ask KCC.
TOPIC_K8S="$( (grep -A 5 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | tr -d "\"'" ) || true )"
TOPIC_K8S="${TOPIC_K8S:-pubsubtopic-${MV_UNIQUE_ID}}"
TOPIC_ID="${TOPIC_K8S}"

TEMPLATE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
TEMPLATE_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
TEMPLATE_ID="${TEMPLATE_ID:-${TEMPLATE_K8S}}"

LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

TRANSCODER_BASE="https://transcoder.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
TEMPLATE_URL="${TRANSCODER_BASE}/jobTemplates/${TEMPLATE_ID}"
TEMPLATE_LIST_URL="${TRANSCODER_BASE}/jobTemplates"
TOPIC_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"
EXPECTED_NAME="projects/${GCP_PROJECT_NUMBER}/locations/${LOCATION}/jobTemplates/${TEMPLATE_ID}"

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
    mv_kubectl get transcoderjobtemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && mv_delete cleanup TranscoderJobTemplate "${TEMPLATE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (template gone)" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "could not verify (HTTP ${code}); check manually: gcloud transcoder templates describe ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "HTTP ${code}; clean up manually: gcloud transcoder templates delete ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${DEPS}" ]]; then
    code="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (topic gone)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
        "could not verify (HTTP ${code}); check manually: gcloud pubsub topics describe ${TOPIC_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
        "HTTP ${code}; clean up manually: gcloud pubsub topics delete ${TOPIC_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup transcoder.googleapis.com pubsub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http deps topic "${TOPIC_URL}" 200
  mv_cli deps gcloud-describe-topic -- gcloud pubsub topics describe "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create TranscoderJobTemplate "${TEMPLATE_K8S}" 300
SNAP="$(mv_snapshot create TranscoderJobTemplate "${TEMPLATE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create template "${TEMPLATE_URL}" 200

# Name comparison: GCP returns name in projects/{projectNumber}/locations/{location}/jobTemplates/{templateId} format
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-template.json" '.name' "${EXPECTED_NAME}"

# Labels comparison
WANT_LABEL_TEST="$(jq -r '.spec.labels["test-label"] // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL_TEST}" ]]; then
  mv_expect_jq create "cloud label test-label matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.labels["test-label"]' "${WANT_LABEL_TEST}"
fi

# Inputs comparison
WANT_INPUT_KEY="$(jq -r '.spec.config.inputs[0].key // empty' "${SNAP}")"
WANT_INPUT_URI="$(jq -r '.spec.config.inputs[0].uri // empty' "${SNAP}")"
if [[ -n "${WANT_INPUT_KEY}" ]]; then
  mv_expect_jq create "cloud inputs[0].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.inputs[0].key' "${WANT_INPUT_KEY}"
fi
if [[ -n "${WANT_INPUT_URI}" ]]; then
  mv_expect_jq create "cloud inputs[0].uri matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.inputs[0].uri' "${WANT_INPUT_URI}"
fi

# EditList comparison
WANT_EDIT_KEY="$(jq -r '.spec.config.editList[0].key // empty' "${SNAP}")"
WANT_EDIT_INPUT="$(jq -r '.spec.config.editList[0].inputs[0] // empty' "${SNAP}")"
WANT_EDIT_START="$(jq -r '.spec.config.editList[0].startTimeOffset // empty' "${SNAP}")"
WANT_EDIT_END="$(jq -r '.spec.config.editList[0].endTimeOffset // empty' "${SNAP}")"
if [[ -n "${WANT_EDIT_KEY}" ]]; then
  mv_expect_jq create "cloud editList[0].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.editList[0].key' "${WANT_EDIT_KEY}"
  mv_expect_jq create "cloud editList[0].inputs[0] matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.editList[0].inputs[0]' "${WANT_EDIT_INPUT}"
  mv_expect_jq create "cloud editList[0].startTimeOffset matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.editList[0].startTimeOffset' "${WANT_EDIT_START}"
  mv_expect_jq create "cloud editList[0].endTimeOffset matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.editList[0].endTimeOffset' "${WANT_EDIT_END}"
fi

# ElementaryStreams comparison
# Video stream
WANT_VS_KEY="$(jq -r '.spec.config.elementaryStreams[0].key // empty' "${SNAP}")"
WANT_VS_HEIGHT="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.heightPixels // empty) | tostring' "${SNAP}")"
WANT_VS_WIDTH="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.widthPixels // empty) | tostring' "${SNAP}")"
WANT_VS_BITRATE="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.bitrateBps // empty) | tostring' "${SNAP}")"
WANT_VS_FRAMERATE="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.frameRate // empty) | tostring' "${SNAP}")"
WANT_VS_PIXELFORMAT="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.pixelFormat // empty' "${SNAP}")"
WANT_VS_RATECONTROL="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.rateControlMode // empty' "${SNAP}")"
WANT_VS_CRF="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.crfLevel // empty) | tostring' "${SNAP}")"
WANT_VS_TUNE="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.tune // empty' "${SNAP}")"
WANT_VS_PRESET="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.preset // empty' "${SNAP}")"
WANT_VS_PROFILE="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.profile // empty' "${SNAP}")"
WANT_VS_GOP="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.gopDuration // empty' "${SNAP}")"
WANT_VS_VBV_SIZE="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.vbvSizeBits // empty) | tostring' "${SNAP}")"
WANT_VS_VBV_FULL="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.vbvFullnessBits // empty) | tostring' "${SNAP}")"
WANT_VS_ENTROPY="$(jq -r '.spec.config.elementaryStreams[0].videoStream.h264.entropyCoder // empty' "${SNAP}")"
WANT_VS_BPYRAMID="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.bPyramid // empty) | tostring' "${SNAP}")"
WANT_VS_BFRAMES="$(jq -r '(.spec.config.elementaryStreams[0].videoStream.h264.bFrameCount // empty) | tostring' "${SNAP}")"

if [[ -n "${WANT_VS_KEY}" ]]; then
  mv_expect_jq create "cloud elementaryStreams[0].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].key' "${WANT_VS_KEY}"
  mv_expect_jq create "cloud videoStream heightPixels matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.heightPixels | tostring)' "${WANT_VS_HEIGHT}"
  mv_expect_jq create "cloud videoStream widthPixels matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.widthPixels | tostring)' "${WANT_VS_WIDTH}"
  mv_expect_jq create "cloud videoStream bitrateBps matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.bitrateBps | tostring)' "${WANT_VS_BITRATE}"
  mv_expect_jq create "cloud videoStream frameRate matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.frameRate | tostring)' "${WANT_VS_FRAMERATE}"
  mv_expect_jq create "cloud videoStream pixelFormat matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.pixelFormat' "${WANT_VS_PIXELFORMAT}"
  mv_expect_jq create "cloud videoStream rateControlMode matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.rateControlMode' "${WANT_VS_RATECONTROL}"
  mv_expect_jq create "cloud videoStream crfLevel matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.crfLevel | tostring)' "${WANT_VS_CRF}"
  mv_expect_jq create "cloud videoStream tune matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.tune' "${WANT_VS_TUNE}"
  mv_expect_jq create "cloud videoStream preset matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.preset' "${WANT_VS_PRESET}"
  mv_expect_jq create "cloud videoStream profile matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.profile' "${WANT_VS_PROFILE}"
  mv_expect_jq create "cloud videoStream gopDuration matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.gopDuration' "${WANT_VS_GOP}"
  mv_expect_jq create "cloud videoStream vbvSizeBits matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.vbvSizeBits | tostring)' "${WANT_VS_VBV_SIZE}"
  mv_expect_jq create "cloud videoStream vbvFullnessBits matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.vbvFullnessBits | tostring)' "${WANT_VS_VBV_FULL}"
  mv_expect_jq create "cloud videoStream entropyCoder matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[0].videoStream.h264.entropyCoder' "${WANT_VS_ENTROPY}"
  mv_expect_jq create "cloud videoStream bPyramid matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.bPyramid | tostring)' "${WANT_VS_BPYRAMID}"
  mv_expect_jq create "cloud videoStream bFrameCount matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[0].videoStream.h264.bFrameCount | tostring)' "${WANT_VS_BFRAMES}"
fi

# Audio stream
WANT_AS_KEY="$(jq -r '.spec.config.elementaryStreams[1].key // empty' "${SNAP}")"
WANT_AS_CODEC="$(jq -r '.spec.config.elementaryStreams[1].audioStream.codec // empty' "${SNAP}")"
WANT_AS_BITRATE="$(jq -r '(.spec.config.elementaryStreams[1].audioStream.bitrateBps // empty) | tostring' "${SNAP}")"
WANT_AS_CHANNELS="$(jq -r '(.spec.config.elementaryStreams[1].audioStream.channelCount // empty) | tostring' "${SNAP}")"
WANT_AS_RATE="$(jq -r '(.spec.config.elementaryStreams[1].audioStream.sampleRateHertz // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_AS_KEY}" ]]; then
  mv_expect_jq create "cloud elementaryStreams[1].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[1].key' "${WANT_AS_KEY}"
  mv_expect_jq create "cloud audioStream codec matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[1].audioStream.codec' "${WANT_AS_CODEC}"
  mv_expect_jq create "cloud audioStream bitrateBps matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[1].audioStream.bitrateBps | tostring)' "${WANT_AS_BITRATE}"
  mv_expect_jq create "cloud audioStream channelCount matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[1].audioStream.channelCount | tostring)' "${WANT_AS_CHANNELS}"
  mv_expect_jq create "cloud audioStream sampleRateHertz matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.elementaryStreams[1].audioStream.sampleRateHertz | tostring)' "${WANT_AS_RATE}"
fi

# Text stream
WANT_TS_KEY="$(jq -r '.spec.config.elementaryStreams[2].key // empty' "${SNAP}")"
WANT_TS_CODEC="$(jq -r '.spec.config.elementaryStreams[2].textStream.codec // empty' "${SNAP}")"
if [[ -n "${WANT_TS_KEY}" ]]; then
  mv_expect_jq create "cloud elementaryStreams[2].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[2].key' "${WANT_TS_KEY}"
  mv_expect_jq create "cloud textStream codec matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.elementaryStreams[2].textStream.codec' "${WANT_TS_CODEC}"
fi

# MuxStreams comparison
WANT_MUX0_KEY="$(jq -r '.spec.config.muxStreams[0].key // empty' "${SNAP}")"
WANT_MUX0_CONTAINER="$(jq -r '.spec.config.muxStreams[0].container // empty' "${SNAP}")"
WANT_MUX0_FILENAME="$(jq -r '.spec.config.muxStreams[0].fileName // empty' "${SNAP}")"
WANT_MUX0_ENC_ID="$(jq -r '.spec.config.muxStreams[0].encryptionID // empty' "${SNAP}")"
WANT_MUX0_DURATION="$(jq -r '.spec.config.muxStreams[0].segmentSettings.segmentDuration // empty' "${SNAP}")"
if [[ -n "${WANT_MUX0_KEY}" ]]; then
  mv_expect_jq create "cloud muxStreams[0].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[0].key' "${WANT_MUX0_KEY}"
  mv_expect_jq create "cloud muxStreams[0].container matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[0].container' "${WANT_MUX0_CONTAINER}"
  mv_expect_jq create "cloud muxStreams[0].fileName matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[0].fileName' "${WANT_MUX0_FILENAME}"
  mv_expect_jq create "cloud muxStreams[0].encryptionId matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[0].encryptionId' "${WANT_MUX0_ENC_ID}"
  mv_expect_jq create "cloud muxStreams[0].segmentDuration matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[0].segmentSettings.segmentDuration' "${WANT_MUX0_DURATION}"
fi

WANT_MUX1_KEY="$(jq -r '.spec.config.muxStreams[1].key // empty' "${SNAP}")"
WANT_MUX1_CONTAINER="$(jq -r '.spec.config.muxStreams[1].container // empty' "${SNAP}")"
WANT_MUX1_FILENAME="$(jq -r '.spec.config.muxStreams[1].fileName // empty' "${SNAP}")"
if [[ -n "${WANT_MUX1_KEY}" ]]; then
  mv_expect_jq create "cloud muxStreams[1].key matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[1].key' "${WANT_MUX1_KEY}"
  mv_expect_jq create "cloud muxStreams[1].container matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[1].container' "${WANT_MUX1_CONTAINER}"
  mv_expect_jq create "cloud muxStreams[1].fileName matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.muxStreams[1].fileName' "${WANT_MUX1_FILENAME}"
fi

# Encryptions comparison
WANT_ENC_ID="$(jq -r '.spec.config.encryptions[0].id // empty' "${SNAP}")"
WANT_ENC_SECRET="$(jq -r '.spec.config.encryptions[0].secretManagerKeySource.secretVersionRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_ENC_ID}" ]]; then
  mv_expect_jq create "cloud encryptions[0].id matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.encryptions[0].id' "${WANT_ENC_ID}"
  mv_expect_jq create "cloud encryptions[0] aes128 present" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.encryptions[0].aes128 != null) | tostring' "true"
  mv_expect_jq create "cloud encryptions[0] drmSystems.clearkey present" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.encryptions[0].drmSystems.clearkey != null) | tostring' "true"
  mv_expect_jq create "cloud encryptions[0] secretManagerKeySource matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.encryptions[0].secretManagerKeySource.secretVersion' "${WANT_ENC_SECRET}"
fi

# Manifests comparison
WANT_MANIFEST_FILENAME="$(jq -r '.spec.config.manifests[0].fileName // empty' "${SNAP}")"
WANT_MANIFEST_MUX="$(jq -r '.spec.config.manifests[0].muxStreams[0] // empty' "${SNAP}")"
if [[ -n "${WANT_MANIFEST_FILENAME}" ]]; then
  mv_expect_jq create "cloud manifests[0].fileName matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.manifests[0].fileName' "${WANT_MANIFEST_FILENAME}"
  mv_expect_jq create "cloud manifests[0].type is HLS" "${MV_RUN_DIR}/cloud/create-template.json" 'if .config.manifests[0].type == 1 or .config.manifests[0].type == "HLS" then "HLS" else (.config.manifests[0].type | tostring) end' "HLS"
  mv_expect_jq create "cloud manifests[0].muxStreams[0] matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.manifests[0].muxStreams[0]' "${WANT_MANIFEST_MUX}"
fi

# Output comparison
WANT_OUTPUT_URI="$(jq -r '.spec.config.output.uri // empty' "${SNAP}")"
if [[ -n "${WANT_OUTPUT_URI}" ]]; then
  mv_expect_jq create "cloud output.uri matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.output.uri' "${WANT_OUTPUT_URI}"
fi

# AdBreaks comparison
WANT_ADBREAK_START="$(jq -r '.spec.config.adBreaks[0].startTimeOffset // empty' "${SNAP}")"
if [[ -n "${WANT_ADBREAK_START}" ]]; then
  mv_expect_jq create "cloud adBreaks[0].startTimeOffset matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.adBreaks[0].startTimeOffset' "${WANT_ADBREAK_START}"
fi

# PubSubDestination comparison
if [[ -n "${DEPS}" ]]; then
  EXPECTED_PUB_TOPIC="projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"
  mv_expect_jq create "cloud pubsubDestination.topic matches topic" "${MV_RUN_DIR}/cloud/create-template.json" '.config.pubsubDestination.topic' "${EXPECTED_PUB_TOPIC}"
fi

# SpriteSheets comparison
WANT_SPRITE_PREFIX="$(jq -r '.spec.config.spriteSheets[0].filePrefix // empty' "${SNAP}")"
WANT_SPRITE_FORMAT="$(jq -r '.spec.config.spriteSheets[0].format // empty' "${SNAP}")"
WANT_SPRITE_WIDTH="$(jq -r '(.spec.config.spriteSheets[0].spriteWidthPixels // empty) | tostring' "${SNAP}")"
WANT_SPRITE_HEIGHT="$(jq -r '(.spec.config.spriteSheets[0].spriteHeightPixels // empty) | tostring' "${SNAP}")"
WANT_SPRITE_COLS="$(jq -r '(.spec.config.spriteSheets[0].columnCount // empty) | tostring' "${SNAP}")"
WANT_SPRITE_ROWS="$(jq -r '(.spec.config.spriteSheets[0].rowCount // empty) | tostring' "${SNAP}")"
WANT_SPRITE_TOTAL="$(jq -r '(.spec.config.spriteSheets[0].totalCount // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_SPRITE_PREFIX}" ]]; then
  mv_expect_jq create "cloud spriteSheets[0].filePrefix matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.spriteSheets[0].filePrefix' "${WANT_SPRITE_PREFIX}"
  mv_expect_jq create "cloud spriteSheets[0].format matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.spriteSheets[0].format' "${WANT_SPRITE_FORMAT}"
  mv_expect_jq create "cloud spriteSheets[0].spriteWidthPixels matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.spriteSheets[0].spriteWidthPixels | tostring)' "${WANT_SPRITE_WIDTH}"
  mv_expect_jq create "cloud spriteSheets[0].spriteHeightPixels matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.spriteSheets[0].spriteHeightPixels | tostring)' "${WANT_SPRITE_HEIGHT}"
  mv_expect_jq create "cloud spriteSheets[0].columnCount matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.spriteSheets[0].columnCount | tostring)' "${WANT_SPRITE_COLS}"
  mv_expect_jq create "cloud spriteSheets[0].rowCount matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.spriteSheets[0].rowCount | tostring)' "${WANT_SPRITE_ROWS}"
  mv_expect_jq create "cloud spriteSheets[0].totalCount matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.spriteSheets[0].totalCount | tostring)' "${WANT_SPRITE_TOTAL}"
fi

# Overlays comparison
WANT_OVERLAY_URI="$(jq -r '.spec.config.overlays[0].image.uri // empty' "${SNAP}")"
WANT_OVERLAY_START="$(jq -r '.spec.config.overlays[0].animations[0].animationFade.startTimeOffset // empty' "${SNAP}")"
WANT_OVERLAY_END="$(jq -r '.spec.config.overlays[0].animations[0].animationFade.endTimeOffset // empty' "${SNAP}")"
WANT_OVERLAY_X="$(jq -r '(.spec.config.overlays[0].animations[0].animationFade.xy.x // empty) | tostring' "${SNAP}")"
WANT_OVERLAY_Y="$(jq -r '(.spec.config.overlays[0].animations[0].animationFade.xy.y // empty) | tostring' "${SNAP}")"
if [[ -n "${WANT_OVERLAY_URI}" ]]; then
  mv_expect_jq create "cloud overlays[0].image.uri matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.overlays[0].image.uri' "${WANT_OVERLAY_URI}"
  mv_expect_jq create "cloud overlays animation fadeType is FADE_IN" "${MV_RUN_DIR}/cloud/create-template.json" \
    'if .config.overlays[0].animations[0].animationFade.fadeType == 1 or .config.overlays[0].animations[0].animationFade.fadeType == "FADE_IN" then "FADE_IN" else (.config.overlays[0].animations[0].animationFade.fadeType | tostring) end' "FADE_IN"
  mv_expect_jq create "cloud overlays animation startTimeOffset matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.overlays[0].animations[0].animationFade.startTimeOffset' "${WANT_OVERLAY_START}"
  mv_expect_jq create "cloud overlays animation endTimeOffset matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.config.overlays[0].animations[0].animationFade.endTimeOffset' "${WANT_OVERLAY_END}"
  mv_expect_jq create "cloud overlays animation xy.x matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.overlays[0].animations[0].animationFade.xy.x | tostring)' "${WANT_OVERLAY_X}"
  mv_expect_jq create "cloud overlays animation xy.y matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.config.overlays[0].animations[0].animationFade.xy.y | tostring)' "${WANT_OVERLAY_Y}"
fi

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud transcoder templates describe "${TEMPLATE_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_NAME}"

# Functional check: gcloud and REST list job templates
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud transcoder templates list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${TEMPLATE_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: gcloud list returns created template" PASS cloud/create-gcloud-list.json "found ${TEMPLATE_ID} in list"
  else
    mv_record create "functional check: gcloud list returns created template" FAIL cloud/create-gcloud-list.json "template not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${TEMPLATE_LIST_URL}")"
  mv_expect_http create "REST GET list jobTemplates returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_NAME}" '[.jobTemplates[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list jobTemplates returns created template" "${EXPECTED_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update TranscoderJobTemplate "${TEMPLATE_K8S}" 300
  SNAP="$(mv_snapshot update TranscoderJobTemplate "${TEMPLATE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update template "${TEMPLATE_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "" \
    "TranscoderJobTemplate is immutable in GCP (templates cannot be updated in place); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady TranscoderJobTemplate "${TEMPLATE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TranscoderJobTemplate "${TEMPLATE_K8S}" 300
mv_wait_http delete template-gone "${TEMPLATE_URL}" 404

# GCP Transcoder API classifies CreateJobTemplate and DeleteJobTemplate under DATA_WRITE
# (Data Access audit logs, which are off by default in GCP), so Admin Activity logs
# (cloudaudit.googleapis.com/activity) are not emitted for jobTemplates.
mv_record delete "audit logs" INFO "cloud/delete-template-gone.json" \
  "Transcoder API jobTemplates methods are classified as DATA_WRITE (Data Access logs); verified deletion via REST GET 404 and gcloud transcoder templates list"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud transcoder templates list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${TEMPLATE_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: template no longer listed in location" PASS cloud/delete-gcloud-list.json "template confirmed absent"
  else
    mv_record delete "functional check: template no longer listed in location" FAIL cloud/delete-gcloud-list.json "template still in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http teardown topic-gone "${TOPIC_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
