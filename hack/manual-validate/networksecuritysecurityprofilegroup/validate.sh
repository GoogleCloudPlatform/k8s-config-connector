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

# Human-style validation of the NetworkSecuritySecurityProfileGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networksecuritysecurityprofilegroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: securityprofilegroup-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing security profile groups via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networksecurity/v1alpha1/networksecuritysecurityprofilegroup/securityprofilegroup-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkSecuritySecurityProfileGroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
SPG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SPG_ID="${RESOURCE_ID:-${SPG_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

DEPS=""
DEP_PROFILES=()
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  # Extract names of NetworkSecuritySecurityProfile in dependencies
  mapfile -t DEP_PROFILES < <(awk '/kind:[[:space:]]*NetworkSecuritySecurityProfile/{p=1} p && /^[[:space:]]*name:/{print $2; p=0}' "${DEPS}")
fi

SPG_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securityProfileGroups"
SPG_URL="${SPG_BASE}/${SPG_ID}"
EXPECTED_SPG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securityProfileGroups/${SPG_ID}"

PROFILE_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securityProfiles"

# Helper to format profile reference into GCP full resource name
to_profile_path() {
  local ref="$1"
  if [[ -z "${ref}" ]]; then
    echo ""
  elif [[ "${ref}" == projects/* ]]; then
    echo "${ref}"
  else
    echo "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/securityProfiles/${ref}"
  fi
}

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
    if [[ -n "${SPG_K8S:-}" ]]; then
      mv_kubectl get networksecuritysecurityprofilegroup "${SPG_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecuritySecurityProfileGroup "${SPG_K8S}" 300
    fi
    if [[ ${#DEP_PROFILES[@]} -gt 0 ]]; then
      for p in "${DEP_PROFILES[@]}"; do
        mv_kubectl get networksecuritysecurityprofile "${p}" >/dev/null 2>&1 && \
          mv_delete cleanup NetworkSecuritySecurityProfile "${p}" 300
      done
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-spg GET "${SPG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (security profile group gone)" PASS cloud/cleanup-leakcheck-spg.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (security profile group gone)" FAIL cloud/cleanup-leakcheck-spg.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-security security-profile-groups describe ${SPG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (security profile group gone)" FAIL cloud/cleanup-leakcheck-spg.json \
      "HTTP ${code}; clean up manually: gcloud network-security security-profile-groups delete ${SPG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ ${#DEP_PROFILES[@]} -gt 0 ]]; then
    for p in "${DEP_PROFILES[@]}"; do
      local p_url="${PROFILE_BASE}/${p}"
      local p_code
      p_code="$(mv_rest cleanup "leakcheck-profile-${p}" GET "${p_url}")"
      if [[ "${p_code}" == "404" ]]; then
        mv_record cleanup "no leaked GCP resources (dependency profile ${p} gone)" PASS "cloud/cleanup-leakcheck-profile-${p}.json" "HTTP 404"
      elif [[ "${p_code}" != "200" ]]; then
        mv_record cleanup "no leaked GCP resources (dependency profile ${p} gone)" FAIL "cloud/cleanup-leakcheck-profile-${p}.json" \
          "could not verify (HTTP ${p_code}); check manually: gcloud network-security security-profiles describe ${p} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
      else
        mv_record cleanup "no leaked GCP resources (dependency profile ${p} gone)" FAIL "cloud/cleanup-leakcheck-profile-${p}.json" \
          "HTTP ${p_code}; clean up manually: gcloud network-security security-profiles delete ${p} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
      fi
    done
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
# Every API the controller, dependencies, and out-of-band checks call.
mv_enable_apis setup networksecurity.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" && ${#DEP_PROFILES[@]} -gt 0 ]]; then
  mv_apply deps "${DEPS}"
  for p in "${DEP_PROFILES[@]}"; do
    mv_wait_ready deps NetworkSecuritySecurityProfile "${p}" 300
    mv_wait_http deps "profile-${p}" "${PROFILE_BASE}/${p}" 200
  done
else
  mv_record deps "no dependencies required" INFO "" "no dependencies in fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkSecuritySecurityProfileGroup "${SPG_K8S}" 300
SNAP="$(mv_snapshot create NetworkSecuritySecurityProfileGroup "${SPG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
WANT_TP_REF="$(jq -r '.spec.threatPreventionProfileRef.name // .spec.threatPreventionProfileRef.external // empty' "${SNAP}")"
WANT_UF_REF="$(jq -r '.spec.urlFilteringProfileRef.name // .spec.urlFilteringProfileRef.external // empty' "${SNAP}")"
WANT_CM_REF="$(jq -r '.spec.customMirroringProfileRef.name // .spec.customMirroringProfileRef.external // empty' "${SNAP}")"
WANT_CI_REF="$(jq -r '.spec.customInterceptProfileRef.name // .spec.customInterceptProfileRef.external // empty' "${SNAP}")"

mv_wait_http create spg "${SPG_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-spg.json" '.name' "${EXPECTED_SPG_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-spg.json" '.description' "${WANT_DESCRIPTION}"
fi
GOT_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-spg.json")"
mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-spg.json

if [[ -n "${WANT_TP_REF}" ]]; then
  mv_expect_jq create "cloud threatPreventionProfile matches spec" "${MV_RUN_DIR}/cloud/create-spg.json" '.threatPreventionProfile' "$(to_profile_path "${WANT_TP_REF}")"
fi
if [[ -n "${WANT_UF_REF}" ]]; then
  mv_expect_jq create "cloud urlFilteringProfile matches spec" "${MV_RUN_DIR}/cloud/create-spg.json" '.urlFilteringProfile' "$(to_profile_path "${WANT_UF_REF}")"
fi
if [[ -n "${WANT_CM_REF}" ]]; then
  mv_expect_jq create "cloud customMirroringProfile matches spec" "${MV_RUN_DIR}/cloud/create-spg.json" '.customMirroringProfile' "$(to_profile_path "${WANT_CM_REF}")"
fi
if [[ -n "${WANT_CI_REF}" ]]; then
  mv_expect_jq create "cloud customInterceptProfile matches spec" "${MV_RUN_DIR}/cloud/create-spg.json" '.customInterceptProfile' "$(to_profile_path "${WANT_CI_REF}")"
fi

# Describe via gcloud CLI
mv_cli create gcloud-describe-spg -- gcloud network-security security-profile-groups describe "${SPG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-spg.txt" "${MV_RUN_DIR}/cloud/create-gcloud-spg.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-spg.json" '.name' "${EXPECTED_SPG_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-spg.json" '.description' "${WANT_DESCRIPTION}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list security-profile-groups contains created profile group
  mv_cli create gcloud-list-spg -- gcloud network-security security-profile-groups list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-spg.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_SPG="$(jq -r --arg name "${EXPECTED_SPG_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list security-profile-groups contains created profile group" "${EXPECTED_SPG_NAME}" "${FOUND_SPG}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkSecuritySecurityProfileGroup "${SPG_K8S}" 300
  SNAP="$(mv_snapshot update NetworkSecuritySecurityProfileGroup "${SPG_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
  WANT_UPDATED_TP_REF="$(jq -r '.spec.threatPreventionProfileRef.name // .spec.threatPreventionProfileRef.external // empty' "${SNAP}")"
  WANT_UPDATED_UF_REF="$(jq -r '.spec.urlFilteringProfileRef.name // .spec.urlFilteringProfileRef.external // empty' "${SNAP}")"
  WANT_UPDATED_CM_REF="$(jq -r '.spec.customMirroringProfileRef.name // .spec.customMirroringProfileRef.external // empty' "${SNAP}")"
  WANT_UPDATED_CI_REF="$(jq -r '.spec.customInterceptProfileRef.name // .spec.customInterceptProfileRef.external // empty' "${SNAP}")"

  mv_wait_http update spg "${SPG_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-spg.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  GOT_UPDATED_LABELS="$(jq -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-spg.json")"
  mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-spg.json
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-spg.json" '.name' "${EXPECTED_SPG_NAME}"

  if [[ -n "${WANT_UPDATED_TP_REF}" ]]; then
    mv_expect_jq update "cloud threatPreventionProfile matches updated spec" "${MV_RUN_DIR}/cloud/update-spg.json" '.threatPreventionProfile' "$(to_profile_path "${WANT_UPDATED_TP_REF}")"
  fi
  if [[ -n "${WANT_UPDATED_UF_REF}" ]]; then
    mv_expect_jq update "cloud urlFilteringProfile matches updated spec" "${MV_RUN_DIR}/cloud/update-spg.json" '.urlFilteringProfile' "$(to_profile_path "${WANT_UPDATED_UF_REF}")"
  fi
  if [[ -n "${WANT_UPDATED_CM_REF}" ]]; then
    mv_expect_jq update "cloud customMirroringProfile matches updated spec" "${MV_RUN_DIR}/cloud/update-spg.json" '.customMirroringProfile' "$(to_profile_path "${WANT_UPDATED_CM_REF}")"
  fi
  if [[ -n "${WANT_UPDATED_CI_REF}" ]]; then
    mv_expect_jq update "cloud customInterceptProfile matches updated spec" "${MV_RUN_DIR}/cloud/update-spg.json" '.customInterceptProfile' "$(to_profile_path "${WANT_UPDATED_CI_REF}")"
  fi

  # Describe via gcloud CLI after update
  mv_cli update gcloud-describe-spg -- gcloud network-security security-profile-groups describe "${SPG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-spg.txt" "${MV_RUN_DIR}/cloud/update-gcloud-spg.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "gcloud describe description updated to new spec" "${MV_RUN_DIR}/cloud/update-gcloud-spg.json" '.description' "${WANT_UPDATED_DESC}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkSecuritySecurityProfileGroup "${SPG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkSecuritySecurityProfileGroup "${SPG_K8S}" 300
mv_wait_http delete spg-gone "${SPG_URL}" 404
mv_expect_audit delete audit-spg "securityProfileGroups/${SPG_ID}" \
  "CreateSecurityProfileGroup,UpdateSecurityProfileGroup,DeleteSecurityProfileGroup"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list security-profile-groups no longer contains profile group
  mv_cli delete gcloud-list-spg -- gcloud network-security security-profile-groups list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-spg.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_SPG="$(jq -r --arg name "${EXPECTED_SPG_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "security profile group removed from gcloud list" "" "${FOUND_SPG}" cloud/delete-gcloud-list.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ ${#DEP_PROFILES[@]} -gt 0 ]]; then
  for p in "${DEP_PROFILES[@]}"; do
    mv_delete teardown NetworkSecuritySecurityProfile "${p}" 300
    mv_wait_http teardown "profile-${p}-gone" "${PROFILE_BASE}/${p}" 404
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
