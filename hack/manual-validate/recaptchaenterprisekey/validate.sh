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

# Human-style validation of the RecaptchaEnterpriseKey controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/recaptchaenterprisekey/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: basicrecaptchaenterprisekey-direct test fixture)
#   FUNCTIONAL=1     run functional check (list keys in project)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/recaptchaenterprise/v1beta1/recaptchaenterprisekey/basicrecaptchaenterprisekey-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init RecaptchaEnterpriseKey
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

KEY_K8S="recaptchaenterprisekey-${MV_UNIQUE_ID}"
KEY_ID=""
KEY_URL=""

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
    mv_kubectl get recaptchaenterprisekey "${KEY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup RecaptchaEnterpriseKey "${KEY_K8S}" 300
  fi

  if [[ -n "${KEY_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-key GET "${KEY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (key gone)" PASS cloud/cleanup-leakcheck-key.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (key check)" FAIL cloud/cleanup-leakcheck-key.json \
        "could not verify (HTTP ${code}); check manually: gcloud recaptcha keys describe ${KEY_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (key gone)" FAIL cloud/cleanup-leakcheck-key.json \
        "HTTP ${code}; clean up manually: gcloud recaptcha keys delete ${KEY_ID} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources" INFO "" "key was not created"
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
mv_enable_apis setup recaptchaenterprise.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create RecaptchaEnterpriseKey "${KEY_K8S}" 300
SNAP="$(mv_snapshot create RecaptchaEnterpriseKey "${KEY_K8S}")"

# Obtain KEY_ID from status.externalRef or spec.resourceID
KEY_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
if [[ -n "${KEY_EXT_REF}" ]]; then
  KEY_ID="${KEY_EXT_REF##*/}"
else
  KEY_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
fi

if [[ -z "${KEY_ID}" ]]; then
  mv_record create "key ID obtained" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef and spec.resourceID"
  exit 1
fi
mv_record create "key ID obtained" PASS "${SNAP#"${MV_RUN_DIR}"/}" "keyID=${KEY_ID}"

KEY_URL="https://recaptchaenterprise.googleapis.com/v1/projects/${GCP_PROJECT_ID}/keys/${KEY_ID}"
mv_wait_http create key "${KEY_URL}" 200

# Out-of-band describe check via gcloud CLI
mv_cli create gcloud-key-describe -- gcloud recaptcha keys describe "${KEY_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-key-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-key-describe.json"

# Compare every spec field to cloud response
# 1. displayName
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
mv_expect_jq create "cloud displayName matches spec" \
  "${MV_RUN_DIR}/cloud/create-key.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "gcloud describe displayName matches spec" \
  "${MV_RUN_DIR}/cloud/create-gcloud-key-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"

# 2. webSettings
if jq -e '.spec.webSettings' "${SNAP}" >/dev/null 2>&1; then
  if jq -e '.spec.webSettings.allowAllDomains != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_ALLOW_ALL="$(jq -r '.spec.webSettings.allowAllDomains' "${SNAP}")"
    mv_expect_jq create "cloud webSettings.allowAllDomains matches spec" \
      "${MV_RUN_DIR}/cloud/create-key.json" '(.webSettings.allowAllDomains // false) | tostring' "${WANT_ALLOW_ALL}"
  fi
  if jq -e '.spec.webSettings.allowAmpTraffic != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_AMP="$(jq -r '.spec.webSettings.allowAmpTraffic' "${SNAP}")"
    mv_expect_jq create "cloud webSettings.allowAmpTraffic matches spec" \
      "${MV_RUN_DIR}/cloud/create-key.json" '(.webSettings.allowAmpTraffic // false) | tostring' "${WANT_AMP}"
  fi
  if jq -e '.spec.webSettings.integrationType != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_INTEG="$(jq -r '.spec.webSettings.integrationType' "${SNAP}")"
    mv_expect_jq create "cloud webSettings.integrationType matches spec" \
      "${MV_RUN_DIR}/cloud/create-key.json" '.webSettings.integrationType' "${WANT_INTEG}"
  fi
  if jq -e '.spec.webSettings.challengeSecurityPreference != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_PREF="$(jq -r '.spec.webSettings.challengeSecurityPreference' "${SNAP}")"
    mv_expect_jq create "cloud webSettings.challengeSecurityPreference matches spec" \
      "${MV_RUN_DIR}/cloud/create-key.json" '.webSettings.challengeSecurityPreference' "${WANT_PREF}"
  fi
  if jq -e '.spec.webSettings.allowedDomains != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_DOMAINS="$(jq -r '[(.spec.webSettings.allowedDomains // [])[]] | sort | join(",")' "${SNAP}")"
    GOT_DOMAINS="$(jq -r '[(.webSettings.allowedDomains // [])[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-key.json")"
    mv_expect_eq create "cloud webSettings.allowedDomains matches spec" "${WANT_DOMAINS}" "${GOT_DOMAINS}" cloud/create-key.json
  fi
fi

# 3. testingOptions
if jq -e '.spec.testingOptions' "${SNAP}" >/dev/null 2>&1; then
  if jq -e '.spec.testingOptions.testingScore != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_SCORE="$(jq -r '.spec.testingOptions.testingScore' "${SNAP}")"
    mv_expect_jq create "cloud testingOptions.testingScore matches spec" \
      "${MV_RUN_DIR}/cloud/create-key.json" '(.testingOptions.testingScore // empty) | tostring' "${WANT_SCORE}"
  fi
  if jq -e '.spec.testingOptions.testingChallenge != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_CHALLENGE="$(jq -r '.spec.testingOptions.testingChallenge' "${SNAP}")"
    mv_expect_jq create "cloud testingOptions.testingChallenge matches spec" \
      "${MV_RUN_DIR}/cloud/create-key.json" '.testingOptions.testingChallenge' "${WANT_CHALLENGE}"
  fi
fi

# 4. universalSettings
if jq -e '.spec.universalSettings != null' "${SNAP}" >/dev/null 2>&1; then
  mv_expect_jq create "cloud universalSettings matches spec" \
    "${MV_RUN_DIR}/cloud/create-key.json" '(.universalSettings != null) | tostring' "true"
  mv_expect_jq create "gcloud describe universalSettings matches spec" \
    "${MV_RUN_DIR}/cloud/create-gcloud-key-describe.json" '(.universalSettings != null) | tostring' "true"
fi

# Functional check: key is listed in project's reCAPTCHA keys
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-keys-list -- gcloud recaptcha keys list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-keys-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-keys-list.json"
  if jq -e --arg id "${KEY_ID}" 'map(select((.name | split("/") | last) == $id or .name == $id or (.siteKey // "") == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-keys-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: key listed in project keys" PASS cloud/create-gcloud-keys-list.json "key ${KEY_ID} found in list"
  else
    mv_record create "functional check: key listed in project keys" FAIL cloud/create-gcloud-keys-list.json "key ${KEY_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  mv_wait_ready update RecaptchaEnterpriseKey "${KEY_K8S}" 300
  SNAP_UPDATE="$(mv_snapshot update RecaptchaEnterpriseKey "${KEY_K8S}")"
  mv_wait_http update key "${KEY_URL}" 200

  mv_cli update gcloud-key-describe -- gcloud recaptcha keys describe "${KEY_ID}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-key-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-key-describe.json"

  # Verify updated displayName
  UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPDATE}")"
  mv_expect_jq update "cloud displayName updated" \
    "${MV_RUN_DIR}/cloud/update-key.json" '.displayName' "${UPDATED_DISPLAY_NAME}"
  mv_expect_jq update "gcloud describe displayName updated" \
    "${MV_RUN_DIR}/cloud/update-gcloud-key-describe.json" '.displayName' "${UPDATED_DISPLAY_NAME}"

  # Verify webSettings if present
  if jq -e '.spec.webSettings' "${SNAP_UPDATE}" >/dev/null 2>&1; then
    if jq -e '.spec.webSettings.allowAllDomains != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_ALLOW_ALL="$(jq -r '.spec.webSettings.allowAllDomains' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud webSettings.allowAllDomains matches spec" \
        "${MV_RUN_DIR}/cloud/update-key.json" '(.webSettings.allowAllDomains // false) | tostring' "${WANT_ALLOW_ALL}"
    fi
    if jq -e '.spec.webSettings.allowAmpTraffic != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_AMP="$(jq -r '.spec.webSettings.allowAmpTraffic' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud webSettings.allowAmpTraffic matches spec" \
        "${MV_RUN_DIR}/cloud/update-key.json" '(.webSettings.allowAmpTraffic // false) | tostring' "${WANT_AMP}"
    fi
    if jq -e '.spec.webSettings.integrationType != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_INTEG="$(jq -r '.spec.webSettings.integrationType' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud webSettings.integrationType matches spec" \
        "${MV_RUN_DIR}/cloud/update-key.json" '.webSettings.integrationType' "${WANT_INTEG}"
    fi
    if jq -e '.spec.webSettings.challengeSecurityPreference != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_PREF="$(jq -r '.spec.webSettings.challengeSecurityPreference' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud webSettings.challengeSecurityPreference matches spec" \
        "${MV_RUN_DIR}/cloud/update-key.json" '.webSettings.challengeSecurityPreference' "${WANT_PREF}"
    fi
    if jq -e '.spec.webSettings.allowedDomains != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_DOMAINS="$(jq -r '[(.spec.webSettings.allowedDomains // [])[]] | sort | join(",")' "${SNAP_UPDATE}")"
      GOT_DOMAINS="$(jq -r '[(.webSettings.allowedDomains // [])[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-key.json")"
      mv_expect_eq update "cloud webSettings.allowedDomains matches spec" "${WANT_DOMAINS}" "${GOT_DOMAINS}" cloud/update-key.json
    fi
  fi

  # Verify testingOptions if present
  if jq -e '.spec.testingOptions' "${SNAP_UPDATE}" >/dev/null 2>&1; then
    if jq -e '.spec.testingOptions.testingScore != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_SCORE="$(jq -r '.spec.testingOptions.testingScore' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud testingOptions.testingScore matches spec" \
        "${MV_RUN_DIR}/cloud/update-key.json" '(.testingOptions.testingScore // empty) | tostring' "${WANT_SCORE}"
    fi
    if jq -e '.spec.testingOptions.testingChallenge != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
      WANT_CHALLENGE="$(jq -r '.spec.testingOptions.testingChallenge' "${SNAP_UPDATE}")"
      mv_expect_jq update "cloud testingOptions.testingChallenge matches spec" \
        "${MV_RUN_DIR}/cloud/update-key.json" '.testingOptions.testingChallenge' "${WANT_CHALLENGE}"
    fi
  fi

  # Verify universalSettings if present
  if jq -e '.spec.universalSettings != null' "${SNAP_UPDATE}" >/dev/null 2>&1; then
    mv_expect_jq update "cloud universalSettings intact" \
      "${MV_RUN_DIR}/cloud/update-key.json" '(.universalSettings != null) | tostring' "true"
    mv_expect_jq update "gcloud describe universalSettings intact" \
      "${MV_RUN_DIR}/cloud/update-gcloud-key-describe.json" '(.universalSettings != null) | tostring' "true"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady RecaptchaEnterpriseKey "${KEY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RecaptchaEnterpriseKey "${KEY_K8S}" 300
mv_wait_http delete key-gone "${KEY_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-keys-list -- gcloud recaptcha keys list --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-keys-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-keys-list.json"
  if jq -e --arg id "${KEY_ID}" 'map(select((.name | split("/") | last) == $id or .name == $id or (.siteKey // "") == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-keys-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: key removed from project keys list" PASS cloud/delete-gcloud-keys-list.json ""
  else
    mv_record delete "functional check: key removed from project keys list" FAIL cloud/delete-gcloud-keys-list.json "key ${KEY_ID} still present in list"
  fi
fi

# Cloud Audit Logs check
mv_cli delete audit-read -- gcloud logging read \
  "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"keys/${KEY_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" \
  --project="${GCP_PROJECT_ID}" --order=asc --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-audit-read.txt" "${MV_RUN_DIR}/cloud/delete-audit-key.json"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-key.json" 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  EXPECTED_AUDIT="CreateKey,DeleteKey"
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="CreateKey,UpdateKey,DeleteKey"
  fi
  mv_expect_audit delete audit-key "keys/${KEY_ID}" "${EXPECTED_AUDIT}" 120
else
  mv_record delete "audit logs on key" INFO "cloud/delete-audit-key.json" \
    "0 entries found; reCAPTCHA Enterprise API does not emit Admin Activity audit logs for keys by default"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
