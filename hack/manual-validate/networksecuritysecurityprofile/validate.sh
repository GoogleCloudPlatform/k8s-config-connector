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

# Human-style validation of the NetworkSecuritySecurityProfile controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networksecuritysecurityprofile/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: securityprofile-threatprevention test fixture)
#   FUNCTIONAL=0     skip functional checks (listing security profiles via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networksecurity/v1alpha1/networksecuritysecurityprofile/securityprofile-threatprevention"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkSecuritySecurityProfile
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
PROFILE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
PROFILE_ID="${RESOURCE_ID:-${PROFILE_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

PROFILE_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securityProfiles"
PROFILE_URL="${PROFILE_BASE}/${PROFILE_ID}"
EXPECTED_PROFILE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securityProfiles/${PROFILE_ID}"

# Helper to strip mv_cli command, exit_code lines, and gcloud info lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${PROFILE_K8S:-}" ]]; then
      mv_kubectl get networksecuritysecurityprofile "${PROFILE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecuritySecurityProfile "${PROFILE_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-profile GET "${PROFILE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (security profile gone)" PASS cloud/cleanup-leakcheck-profile.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (security profile gone)" FAIL cloud/cleanup-leakcheck-profile.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-security security-profiles describe ${PROFILE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (security profile gone)" FAIL cloud/cleanup-leakcheck-profile.json \
      "HTTP ${code}; clean up manually: gcloud network-security security-profiles delete ${PROFILE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller and out-of-band checks call.
mv_enable_apis setup networksecurity.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
# Threat prevention fixture has no dependencies.

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkSecuritySecurityProfile "${PROFILE_K8S}" 300
SNAP="$(mv_snapshot create NetworkSecuritySecurityProfile "${PROFILE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
WANT_TP="$(jq -c '.spec.threatPreventionProfile // empty' "${SNAP}")"

mv_wait_http create profile "${PROFILE_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-profile.json" '.name' "${EXPECTED_PROFILE_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-profile.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-profile.json" '.type' "${WANT_TYPE}"
fi
GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-profile.json")"
mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-profile.json

if [[ -n "${WANT_TP}" ]]; then
  # Verify threatPreventionProfile fields: antivirusOverrides, severityOverrides, threatOverrides
  GOT_AV="$(jq -c '[.threatPreventionProfile.antivirusOverrides[]? | {protocol: .protocol, action: .action}] | sort_by(.protocol)' "${MV_RUN_DIR}/cloud/create-profile.json")"
  WANT_AV="$(jq -c '[.spec.threatPreventionProfile.antivirusOverrides[]? | {protocol: .protocol, action: .action}] | sort_by(.protocol)' "${SNAP}")"
  mv_expect_eq create "cloud threatPreventionProfile.antivirusOverrides match spec" "${WANT_AV}" "${GOT_AV}" cloud/create-profile.json

  GOT_SO="$(jq -c '[.threatPreventionProfile.severityOverrides[]? | {severity: .severity, action: .action}] | sort_by(.severity)' "${MV_RUN_DIR}/cloud/create-profile.json")"
  WANT_SO="$(jq -c '[.spec.threatPreventionProfile.severityOverrides[]? | {severity: .severity, action: .action}] | sort_by(.severity)' "${SNAP}")"
  mv_expect_eq create "cloud threatPreventionProfile.severityOverrides match spec" "${WANT_SO}" "${GOT_SO}" cloud/create-profile.json

  GOT_TO="$(jq -c '[.threatPreventionProfile.threatOverrides[]? | {threatID: (.threatId // .threatID), action: .action}] | sort_by(.threatID)' "${MV_RUN_DIR}/cloud/create-profile.json")"
  WANT_TO="$(jq -c '[.spec.threatPreventionProfile.threatOverrides[]? | {threatID: (.threatId // .threatID), action: .action}] | sort_by(.threatID)' "${SNAP}")"
  mv_expect_eq create "cloud threatPreventionProfile.threatOverrides match spec" "${WANT_TO}" "${GOT_TO}" cloud/create-profile.json
fi

# Describe via gcloud CLI
mv_cli create gcloud-describe-profile -- gcloud network-security security-profiles describe "${PROFILE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-profile.txt" "${MV_RUN_DIR}/cloud/create-gcloud-profile.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-profile.json" '.name' "${EXPECTED_PROFILE_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-profile.json" '.description' "${WANT_DESCRIPTION}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list security-profiles contains created profile
  mv_cli create gcloud-list-profiles -- gcloud network-security security-profiles list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-profiles.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_PROFILE="$(jq -r --arg name "${EXPECTED_PROFILE_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list security-profiles contains created profile" "${EXPECTED_PROFILE_NAME}" "${FOUND_PROFILE}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkSecuritySecurityProfile "${PROFILE_K8S}" 300
  SNAP="$(mv_snapshot update NetworkSecuritySecurityProfile "${PROFILE_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
  WANT_UPDATED_TP="$(jq -c '.spec.threatPreventionProfile // empty' "${SNAP}")"

  mv_wait_http update profile "${PROFILE_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-profile.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  GOT_UPDATED_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-profile.json")"
  mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-profile.json
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-profile.json" '.name' "${EXPECTED_PROFILE_NAME}"

  if [[ -n "${WANT_UPDATED_TP}" ]]; then
    GOT_UPDATED_AV="$(jq -c '[.threatPreventionProfile.antivirusOverrides[]? | {protocol: .protocol, action: .action}] | sort_by(.protocol)' "${MV_RUN_DIR}/cloud/update-profile.json")"
    WANT_UPDATED_AV="$(jq -c '[.spec.threatPreventionProfile.antivirusOverrides[]? | {protocol: .protocol, action: .action}] | sort_by(.protocol)' "${SNAP}")"
    mv_expect_eq update "cloud threatPreventionProfile.antivirusOverrides updated to new spec" "${WANT_UPDATED_AV}" "${GOT_UPDATED_AV}" cloud/update-profile.json

    GOT_UPDATED_SO="$(jq -c '[.threatPreventionProfile.severityOverrides[]? | {severity: .severity, action: .action}] | sort_by(.severity)' "${MV_RUN_DIR}/cloud/update-profile.json")"
    WANT_UPDATED_SO="$(jq -c '[.spec.threatPreventionProfile.severityOverrides[]? | {severity: .severity, action: .action}] | sort_by(.severity)' "${SNAP}")"
    mv_expect_eq update "cloud threatPreventionProfile.severityOverrides updated to new spec" "${WANT_UPDATED_SO}" "${GOT_UPDATED_SO}" cloud/update-profile.json

    GOT_UPDATED_TO="$(jq -c '[.threatPreventionProfile.threatOverrides[]? | {threatID: (.threatId // .threatID), action: .action}] | sort_by(.threatID)' "${MV_RUN_DIR}/cloud/update-profile.json")"
    WANT_UPDATED_TO="$(jq -c '[.spec.threatPreventionProfile.threatOverrides[]? | {threatID: (.threatId // .threatID), action: .action}] | sort_by(.threatID)' "${SNAP}")"
    mv_expect_eq update "cloud threatPreventionProfile.threatOverrides updated to new spec" "${WANT_UPDATED_TO}" "${GOT_UPDATED_TO}" cloud/update-profile.json
  fi

  # Describe via gcloud CLI after update
  mv_cli update gcloud-describe-profile -- gcloud network-security security-profiles describe "${PROFILE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-profile.txt" "${MV_RUN_DIR}/cloud/update-gcloud-profile.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "gcloud describe description updated to new spec" "${MV_RUN_DIR}/cloud/update-gcloud-profile.json" '.description' "${WANT_UPDATED_DESC}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkSecuritySecurityProfile "${PROFILE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkSecuritySecurityProfile "${PROFILE_K8S}" 300
mv_wait_http delete profile-gone "${PROFILE_URL}" 404
mv_expect_audit delete audit-profile "securityProfiles/${PROFILE_ID}" \
  "CreateSecurityProfile,UpdateSecurityProfile,DeleteSecurityProfile"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list security-profiles no longer contains profile
  mv_cli delete gcloud-list-profiles -- gcloud network-security security-profiles list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-profiles.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_PROFILE="$(jq -r --arg name "${EXPECTED_PROFILE_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "security profile removed from gcloud list" "" "${FOUND_PROFILE}" cloud/delete-gcloud-list.json
fi

# --- Phase: dependency teardown ----------------------------------------------
# None for threat prevention.

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
