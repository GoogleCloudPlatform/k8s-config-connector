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

# Human-style validation of the MonitoringAlertPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/monitoringalertpolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: basic monitoringalertpolicy test fixture)
#   FUNCTIONAL=1     run functional check (gcloud list and describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/monitoring/v1beta1/monitoringalertpolicy/monitoringalertpolicy"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init MonitoringAlertPolicy
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command, exit_code lines, and gcloud warnings to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '/^\$ /d' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING/d' -e '/^Using endpoint/d' "${src}" >"${dst}"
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

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if 'annotations:' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
with open(sys.argv[1], 'w') as f:
    f.write(content)
" "${manifest}"
}
ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi

POLICY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"

# Parse dependency channel names from dependencies manifest
DEP_CHANNELS=()
if [[ -n "${DEPS}" ]]; then
  while IFS= read -r line; do
    [[ -n "${line}" ]] && DEP_CHANNELS+=("${line}")
  done < <(grep -E '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}')
fi

POLICY_ID=""
POLICY_NAME=""
POLICY_URL=""

declare -A CHANNEL_NAMES
declare -A CHANNEL_URLS

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get monitoringalertpolicy "${POLICY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup MonitoringAlertPolicy "${POLICY_K8S}" 300
    for ch in "${DEP_CHANNELS[@]}"; do
      mv_kubectl get monitoringnotificationchannel "${ch}" >/dev/null 2>&1 && \
        mv_delete cleanup MonitoringNotificationChannel "${ch}" 300
    done
  fi

  # Leak check: verify GCP AlertPolicy is deleted
  if [[ -n "${POLICY_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-policy GET "${POLICY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (policy gone)" PASS cloud/cleanup-leakcheck-policy.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
        "could not verify (HTTP ${code}); check manually: gcloud monitoring policies describe '${POLICY_NAME}' --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
        "HTTP ${code}; clean up manually: gcloud monitoring policies delete '${POLICY_NAME}' --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    local code
    code="$(mv_rest cleanup leakcheck-policy-list GET "https://monitoring.googleapis.com/v3/projects/${GCP_PROJECT_ID}/alertPolicies")"
    local found_name=""
    if [[ "${code}" == "200" ]]; then
      # If any channel was created, see if any alert policy references it
      local first_ch="${DEP_CHANNELS[0]:-}"
      local first_ch_name="${CHANNEL_NAMES[${first_ch}]:-}"
      if [[ -n "${first_ch_name}" ]]; then
        found_name="$(jq -r --arg ch "${first_ch_name}" '[.alertPolicies[]? | select(.notificationChannels // [] | any(. == $ch))][0].name // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-policy-list.json" 2>/dev/null || true)"
      fi
    fi
    if [[ -z "${found_name}" ]]; then
      mv_record cleanup "no leaked GCP resources (policy not found)" PASS cloud/cleanup-leakcheck-policy-list.json "policy absent"
    else
      mv_record cleanup "no leaked GCP resources (policy not found)" FAIL cloud/cleanup-leakcheck-policy-list.json \
        "found ${found_name}; clean up manually: gcloud monitoring policies delete '${found_name}' --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  # Leak check: verify GCP dependency NotificationChannels are deleted
  for ch in "${DEP_CHANNELS[@]}"; do
    local ch_url="${CHANNEL_URLS[${ch}]:-}"
    if [[ -n "${ch_url}" ]]; then
      local code
      code="$(mv_rest cleanup "leakcheck-channel-${ch}" GET "${ch_url}")"
      if [[ "${code}" == "404" ]]; then
        mv_record cleanup "no leaked GCP resources (channel ${ch} gone)" PASS "cloud/cleanup-leakcheck-channel-${ch}.json" "HTTP 404"
      elif [[ "${code}" != "200" ]]; then
        mv_record cleanup "no leaked GCP resources (channel ${ch} gone)" FAIL "cloud/cleanup-leakcheck-channel-${ch}.json" \
          "could not verify (HTTP ${code}); check manually: gcloud beta monitoring channels describe '${CHANNEL_NAMES[${ch}]}' --project=${GCP_PROJECT_ID}"
      else
        mv_record cleanup "no leaked GCP resources (channel ${ch} gone)" FAIL "cloud/cleanup-leakcheck-channel-${ch}.json" \
          "HTTP ${code}; clean up manually: gcloud beta monitoring channels delete '${CHANNEL_NAMES[${ch}]}' --project=${GCP_PROJECT_ID} --quiet"
      fi
    fi
  done

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || rc=1
  exit ${rc}
}
trap cleanup EXIT

# Enable required APIs before bring-up
mv_enable_apis setup monitoring.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  for ch in "${DEP_CHANNELS[@]}"; do
    mv_wait_ready deps MonitoringNotificationChannel "${ch}" 300
  done

  # Find dependency channels in GCP via out-of-band list
  LIST_CHANNELS_URL="https://monitoring.googleapis.com/v3/projects/${GCP_PROJECT_ID}/notificationChannels"
  start=$(date +%s)
  while :; do
    code="$(mv_rest deps list-channels GET "${LIST_CHANNELS_URL}")"
    all_found=1
    if [[ "${code}" == "200" ]]; then
      for ch in "${DEP_CHANNELS[@]}"; do
        ch_name="$(jq -r --arg dn "${ch}" '[.notificationChannels[]? | select(.displayName == $dn)][0].name // empty' "${MV_RUN_DIR}/cloud/deps-list-channels.json")"
        if [[ -n "${ch_name}" ]]; then
          CHANNEL_NAMES["${ch}"]="${ch_name}"
          CHANNEL_URLS["${ch}"]="https://monitoring.googleapis.com/v3/${ch_name}"
        else
          all_found=0
        fi
      done
    else
      all_found=0
    fi
    [[ "${all_found}" -eq 1 ]] && break
    (($(date +%s) - start > 120)) && break
    sleep 5
  done

  for ch in "${DEP_CHANNELS[@]}"; do
    ch_url="${CHANNEL_URLS[${ch}]:-}"
    if [[ -n "${ch_url}" ]]; then
      mv_wait_http deps "channel-${ch}" "${ch_url}" 200
      mv_record deps "dependency channel ${ch} exists in GCP" PASS "cloud/deps-channel-${ch}.json" "${CHANNEL_NAMES[${ch}]}"
    else
      mv_record deps "dependency channel ${ch} exists in GCP" FAIL cloud/deps-list-channels.json "channel not found in GCP list"
      exit 1
    fi
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create MonitoringAlertPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot create MonitoringAlertPolicy "${POLICY_K8S}")"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
STATUS_NAME="$(jq -r '.status.name // empty' "${SNAP}")"

# Find alert policy in GCP via out-of-band list
LIST_POLICIES_URL="https://monitoring.googleapis.com/v3/projects/${GCP_PROJECT_ID}/alertPolicies"
start=$(date +%s)
while :; do
  code="$(mv_rest create list-policies GET "${LIST_POLICIES_URL}")"
  if [[ "${code}" == "200" ]]; then
    # Match by unique notification channel or status.name
    first_ch="${DEP_CHANNELS[0]:-}"
    first_ch_name="${CHANNEL_NAMES[${first_ch}]:-}"
    if [[ -n "${first_ch_name}" ]]; then
      POLICY_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" --arg ch "${first_ch_name}" \
        '[.alertPolicies[]? | select(.displayName == $dn and (.notificationChannels // [] | any(. == $ch)))][0].name // empty' \
        "${MV_RUN_DIR}/cloud/create-list-policies.json")"
    fi
    if [[ -z "${POLICY_NAME}" && -n "${STATUS_NAME}" ]]; then
      POLICY_NAME="$(jq -r --arg sn "${STATUS_NAME}" '[.alertPolicies[]? | select(.name == $sn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-policies.json")"
    fi
    [[ -n "${POLICY_NAME}" ]] && break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done

if [[ -z "${POLICY_NAME}" ]]; then
  mv_record create "found created alert policy via out-of-band list" FAIL cloud/create-list-policies.json "policy not found in list"
  exit 1
fi
mv_record create "found created alert policy via out-of-band list" PASS cloud/create-list-policies.json "${POLICY_NAME}"

POLICY_ID="${POLICY_NAME##*/}"
POLICY_URL="https://monitoring.googleapis.com/v3/${POLICY_NAME}"

if [[ -n "${STATUS_NAME}" ]]; then
  mv_expect_eq create "status.name matches cloud policy name" "${POLICY_NAME}" "${STATUS_NAME}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# Direct REST GET on the single alert policy
mv_wait_http create policy "${POLICY_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-policy.json"

# Check spec fields against cloud response
# 1. displayName
mv_expect_jq create "cloud displayName matches spec" "${CLOUD_JSON}" '.displayName' "${WANT_DISPLAY_NAME}"

# 2. enabled
WANT_ENABLED="$(jq -r '.spec.enabled // empty' "${SNAP}")"
if [[ -n "${WANT_ENABLED}" ]]; then
  mv_expect_jq create "cloud enabled matches spec" "${CLOUD_JSON}" '(.enabled // true) | tostring' "${WANT_ENABLED}"
else
  mv_expect_jq create "cloud enabled defaults to true" "${CLOUD_JSON}" '(.enabled // true) | tostring' "true"
fi

# 3. severity
WANT_SEVERITY="$(jq -r '.spec.severity // empty' "${SNAP}")"
if [[ -n "${WANT_SEVERITY}" ]]; then
  mv_expect_jq create "cloud severity matches spec" "${CLOUD_JSON}" '.severity' "${WANT_SEVERITY}"
fi

# 4. combiner
WANT_COMBINER="$(jq -r '.spec.combiner // empty' "${SNAP}")"
if [[ -n "${WANT_COMBINER}" ]]; then
  mv_expect_jq create "cloud combiner matches spec" "${CLOUD_JSON}" '.combiner' "${WANT_COMBINER}"
fi

# 5. alertStrategy.autoClose
WANT_AUTOCLOSE="$(jq -r '.spec.alertStrategy.autoClose // empty' "${SNAP}")"
if [[ -n "${WANT_AUTOCLOSE}" ]]; then
  mv_expect_jq create "cloud alertStrategy.autoClose matches spec" "${CLOUD_JSON}" '.alertStrategy.autoClose' "${WANT_AUTOCLOSE}"
fi

# 6. alertStrategy.notificationPrompts (TARGET CHANGE)
WANT_PROMPTS="$(jq -r '.spec.alertStrategy.notificationPrompts // [] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_PROMPTS}" ]]; then
  mv_expect_jq create "cloud alertStrategy.notificationPrompts matches spec" "${CLOUD_JSON}" \
    '(.alertStrategy.notificationPrompts // []) | sort | join(",")' "${WANT_PROMPTS}"
fi

# 7. documentation
WANT_DOC_MIME="$(jq -r '.spec.documentation.mimeType // empty' "${SNAP}")"
if [[ -n "${WANT_DOC_MIME}" ]]; then
  mv_expect_jq create "cloud documentation.mimeType matches spec" "${CLOUD_JSON}" '.documentation.mimeType' "${WANT_DOC_MIME}"
fi
WANT_DOC_CONTENT="$(jq -r '.spec.documentation.content // empty' "${SNAP}")"
if [[ -n "${WANT_DOC_CONTENT}" ]]; then
  mv_expect_jq create "cloud documentation.content matches spec" "${CLOUD_JSON}" '.documentation.content' "${WANT_DOC_CONTENT}"
fi

# 8. conditions
if jq -e '.spec.conditions[0] // empty' "${SNAP}" >/dev/null 2>&1; then
  WANT_COND_DN="$(jq -r '.spec.conditions[0].displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_COND_DN}" ]]; then
    mv_expect_jq create "cloud condition displayName matches spec" "${CLOUD_JSON}" '.conditions[0].displayName' "${WANT_COND_DN}"
  fi
  WANT_COND_FILTER="$(jq -r '.spec.conditions[0].conditionThreshold.filter // empty' "${SNAP}")"
  if [[ -n "${WANT_COND_FILTER}" ]]; then
    mv_expect_jq create "cloud condition filter matches spec" "${CLOUD_JSON}" '.conditions[0].conditionThreshold.filter' "${WANT_COND_FILTER}"
  fi
  WANT_COND_VAL="$(jq -r '(.spec.conditions[0].conditionThreshold.thresholdValue // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_COND_VAL}" ]]; then
    mv_expect_jq create "cloud condition thresholdValue matches spec" "${CLOUD_JSON}" \
      '(.conditions[0].conditionThreshold.thresholdValue // empty) | tostring' "${WANT_COND_VAL}"
  fi
  WANT_COND_COMP="$(jq -r '.spec.conditions[0].conditionThreshold.comparison // empty' "${SNAP}")"
  if [[ -n "${WANT_COND_COMP}" ]]; then
    mv_expect_jq create "cloud condition comparison matches spec" "${CLOUD_JSON}" '.conditions[0].conditionThreshold.comparison' "${WANT_COND_COMP}"
  fi
  WANT_COND_DUR="$(jq -r '.spec.conditions[0].conditionThreshold.duration // empty' "${SNAP}")"
  if [[ -n "${WANT_COND_DUR}" ]]; then
    mv_expect_jq create "cloud condition duration matches spec" "${CLOUD_JSON}" '.conditions[0].conditionThreshold.duration' "${WANT_COND_DUR}"
  fi
  WANT_COND_TRIG="$(jq -r '(.spec.conditions[0].conditionThreshold.trigger.count // empty) | tostring' "${SNAP}")"
  if [[ -n "${WANT_COND_TRIG}" ]]; then
    mv_expect_jq create "cloud condition trigger.count matches spec" "${CLOUD_JSON}" \
      '(.conditions[0].conditionThreshold.trigger.count // empty) | tostring' "${WANT_COND_TRIG}"
  fi
  WANT_ALIGN_PER="$(jq -r '.spec.conditions[0].conditionThreshold.aggregations[0].alignmentPeriod // empty' "${SNAP}")"
  if [[ -n "${WANT_ALIGN_PER}" ]]; then
    mv_expect_jq create "cloud condition aggregation alignmentPeriod matches spec" "${CLOUD_JSON}" \
      '.conditions[0].conditionThreshold.aggregations[0].alignmentPeriod' "${WANT_ALIGN_PER}"
  fi
  WANT_ALIGNER="$(jq -r '.spec.conditions[0].conditionThreshold.aggregations[0].perSeriesAligner // empty' "${SNAP}")"
  if [[ -n "${WANT_ALIGNER}" ]]; then
    mv_expect_jq create "cloud condition aggregation perSeriesAligner matches spec" "${CLOUD_JSON}" \
      '.conditions[0].conditionThreshold.aggregations[0].perSeriesAligner' "${WANT_ALIGNER}"
  fi
  WANT_REDUCER="$(jq -r '.spec.conditions[0].conditionThreshold.aggregations[0].crossSeriesReducer // empty' "${SNAP}")"
  if [[ -n "${WANT_REDUCER}" ]]; then
    mv_expect_jq create "cloud condition aggregation crossSeriesReducer matches spec" "${CLOUD_JSON}" \
      '.conditions[0].conditionThreshold.aggregations[0].crossSeriesReducer' "${WANT_REDUCER}"
  fi
  WANT_GROUP_BY="$(jq -r '.spec.conditions[0].conditionThreshold.aggregations[0].groupByFields // [] | sort | join(",")' "${SNAP}")"
  if [[ -n "${WANT_GROUP_BY}" ]]; then
    mv_expect_jq create "cloud condition aggregation groupByFields matches spec" "${CLOUD_JSON}" \
      '(.conditions[0].conditionThreshold.aggregations[0].groupByFields // []) | sort | join(",")' "${WANT_GROUP_BY}"
  fi
fi

# 9. notificationChannels reference resolution
for ch_ref in $(jq -r '.spec.notificationChannels[]?.name // empty' "${SNAP}"); do
  ch_cloud_name="${CHANNEL_NAMES[${ch_ref}]:-}"
  if [[ -n "${ch_cloud_name}" ]]; then
    mv_expect_jq create "cloud notificationChannels contains ${ch_ref}" "${CLOUD_JSON}" \
      "(.notificationChannels // []) | any(. == \"${ch_cloud_name}\") | tostring" "true"
  fi
done

# 10. Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud monitoring policies describe "${POLICY_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${POLICY_NAME}"
mv_expect_jq create "gcloud describe displayName matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"

# Functional check: query policies list filtered by name
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud monitoring policies list --project="${GCP_PROJECT_ID}" --filter="name='${POLICY_NAME}'" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_IN_LIST="$(jq -r --arg name "${POLICY_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: gcloud list contains created policy" "${POLICY_NAME}" "${FOUND_IN_LIST}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update MonitoringAlertPolicy "${POLICY_K8S}" 300
  SNAP_UPD="$(mv_snapshot update MonitoringAlertPolicy "${POLICY_K8S}")"

  mv_wait_http update policy "${POLICY_URL}" 200
  CLOUD_UPD_JSON="${MV_RUN_DIR}/cloud/update-policy.json"

  # Verify policy ID unchanged (updated in place)
  mv_expect_jq update "cloud name unchanged after update (in-place)" "${CLOUD_UPD_JSON}" '.name' "${POLICY_NAME}"

  # Verify updated displayName
  WANT_UPD_DN="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DN}" ]]; then
    mv_expect_jq update "cloud displayName updated" "${CLOUD_UPD_JSON}" '.displayName' "${WANT_UPD_DN}"
  fi

  # Verify updated enabled
  WANT_UPD_ENABLED="$(jq -r '.spec.enabled // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_ENABLED}" ]]; then
    mv_expect_jq update "cloud enabled updated" "${CLOUD_UPD_JSON}" '(.enabled // true) | tostring' "${WANT_UPD_ENABLED}"
  fi

  # Verify updated severity
  WANT_UPD_SEV="$(jq -r '.spec.severity // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_SEV}" ]]; then
    mv_expect_jq update "cloud severity updated" "${CLOUD_UPD_JSON}" '.severity' "${WANT_UPD_SEV}"
  fi

  # Verify updated combiner
  WANT_UPD_COMB="$(jq -r '.spec.combiner // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_COMB}" ]]; then
    mv_expect_jq update "cloud combiner updated" "${CLOUD_UPD_JSON}" '.combiner' "${WANT_UPD_COMB}"
  fi

  # Verify updated alertStrategy.autoClose
  WANT_UPD_AUTOCLOSE="$(jq -r '.spec.alertStrategy.autoClose // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_AUTOCLOSE}" ]]; then
    mv_expect_jq update "cloud alertStrategy.autoClose updated" "${CLOUD_UPD_JSON}" '.alertStrategy.autoClose' "${WANT_UPD_AUTOCLOSE}"
  fi

  # Verify updated alertStrategy.notificationPrompts (TARGET CHANGE)
  WANT_UPD_PROMPTS="$(jq -r '.spec.alertStrategy.notificationPrompts // [] | sort | join(",")' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_PROMPTS}" ]]; then
    mv_expect_jq update "cloud alertStrategy.notificationPrompts updated" "${CLOUD_UPD_JSON}" \
      '(.alertStrategy.notificationPrompts // []) | sort | join(",")' "${WANT_UPD_PROMPTS}"
  fi

  # Verify updated documentation
  WANT_UPD_CONTENT="$(jq -r '.spec.documentation.content // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_CONTENT}" ]]; then
    mv_expect_jq update "cloud documentation.content updated" "${CLOUD_UPD_JSON}" '.documentation.content' "${WANT_UPD_CONTENT}"
  fi

  # Verify updated conditions
  if jq -e '.spec.conditions[0] // empty' "${SNAP_UPD}" >/dev/null 2>&1; then
    WANT_UPD_COND_DN="$(jq -r '.spec.conditions[0].displayName // empty' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_COND_DN}" ]]; then
      mv_expect_jq update "cloud condition displayName updated" "${CLOUD_UPD_JSON}" '.conditions[0].displayName' "${WANT_UPD_COND_DN}"
    fi
    WANT_UPD_COND_VAL="$(jq -r '(.spec.conditions[0].conditionThreshold.thresholdValue // empty) | tostring' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_COND_VAL}" ]]; then
      mv_expect_jq update "cloud condition thresholdValue updated" "${CLOUD_UPD_JSON}" \
        '(.conditions[0].conditionThreshold.thresholdValue // empty) | tostring' "${WANT_UPD_COND_VAL}"
    fi
    WANT_UPD_COND_COMP="$(jq -r '.spec.conditions[0].conditionThreshold.comparison // empty' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_COND_COMP}" ]]; then
      mv_expect_jq update "cloud condition comparison updated" "${CLOUD_UPD_JSON}" '.conditions[0].conditionThreshold.comparison' "${WANT_UPD_COND_COMP}"
    fi
    WANT_UPD_COND_TRIG="$(jq -r '(.spec.conditions[0].conditionThreshold.trigger.count // empty) | tostring' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_COND_TRIG}" ]]; then
      mv_expect_jq update "cloud condition trigger.count updated" "${CLOUD_UPD_JSON}" \
        '(.conditions[0].conditionThreshold.trigger.count // empty) | tostring' "${WANT_UPD_COND_TRIG}"
    fi
  fi

  # Verify updated notificationChannels
  for ch_ref in $(jq -r '.spec.notificationChannels[]?.name // empty' "${SNAP_UPD}"); do
    ch_cloud_name="${CHANNEL_NAMES[${ch_ref}]:-}"
    if [[ -n "${ch_cloud_name}" ]]; then
      mv_expect_jq update "cloud notificationChannels contains ${ch_ref}" "${CLOUD_UPD_JSON}" \
        "(.notificationChannels // []) | any(. == \"${ch_cloud_name}\") | tostring" "true"
    fi
  done

  # Out-of-band CLI describe after update
  mv_cli update gcloud-describe -- gcloud monitoring policies describe "${POLICY_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPD_DN}" ]]; then
    mv_expect_jq update "gcloud describe displayName updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_UPD_DN}"
  fi
  if [[ -n "${WANT_UPD_PROMPTS}" ]]; then
    mv_expect_jq update "gcloud describe notificationPrompts updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
      '(.alertStrategy.notificationPrompts // []) | sort | join(",")' "${WANT_UPD_PROMPTS}"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady MonitoringAlertPolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete MonitoringAlertPolicy "${POLICY_K8S}" 300
mv_wait_http delete policy-gone "${POLICY_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-after-delete -- gcloud monitoring policies list --project="${GCP_PROJECT_ID}" --filter="name='${POLICY_NAME}'" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  FOUND_AFTER_DEL="$(jq -r --arg name "${POLICY_NAME}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json")"
  mv_expect_eq delete "functional check: policy removed from gcloud list" "" "${FOUND_AFTER_DEL}" cloud/delete-gcloud-list-after-delete.json
fi

# Audit log checks:
# 1. Update (if applied) and Delete log resourceName as alertPolicies/${POLICY_ID}
EXPECTED_AUDIT="DeleteAlertPolicy"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateAlertPolicy,DeleteAlertPolicy"
fi
mv_expect_audit delete audit-policy "alertPolicies/${POLICY_ID}" "${EXPECTED_AUDIT}" 240

# 2. CreateAlertPolicy logs resourceName as parent project and response.name with policy ID
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"monitoring.googleapis.com\" AND protoPayload.methodName=\"google.monitoring.v3.AlertPolicyService.CreateAlertPolicy\" AND protoPayload.response.name:\"${POLICY_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateAlertPolicy" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateAlertPolicy called" "CreateAlertPolicy" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
for ch in "${DEP_CHANNELS[@]}"; do
  mv_delete teardown MonitoringNotificationChannel "${ch}" 300
  ch_url="${CHANNEL_URLS[${ch}]:-}"
  if [[ -n "${ch_url}" ]]; then
    mv_wait_http teardown "channel-gone-${ch}" "${ch_url}" 404
  fi
done

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
