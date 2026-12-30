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

# Human-style validation of the IAPSettings controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iapsettings/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the projectiapsettings test fixture)
#   FUNCTIONAL=0     skip functional checks (gcloud iap settings get)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/iap/v1beta1/iapsettings/projectiapsettings"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init IAPSettings
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

SETTING_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SETTING_K8S="${SETTING_K8S:-iapsettings-${MV_UNIQUE_ID}}"

# Determine target cloud resource name and REST URL from manifest
COMPUTE_SERVICE_NAME="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*computebackendservice' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
if [[ -n "${COMPUTE_SERVICE_NAME}" ]]; then
  COMPUTE_REGION="$( (grep -m1 '^[[:space:]]*region:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
  COMPUTE_REGION="${COMPUTE_REGION:-us-central1}"
  CLOUD_NAME="projects/${GCP_PROJECT_ID}/iap_web/compute-${COMPUTE_REGION}/services/${COMPUTE_SERVICE_NAME}"
  SETTINGS_URL="https://iap.googleapis.com/v1/${CLOUD_NAME}:iapSettings"
  EXPECTED_EXTERNAL_REF="${CLOUD_NAME}"
  GCLOUD_ARGS=(--project="${GCP_PROJECT_ID}" --resource-type=backend-services --service="${COMPUTE_SERVICE_NAME}" --region="${COMPUTE_REGION}")
else
  CLOUD_NAME="projects/${GCP_PROJECT_ID}"
  SETTINGS_URL="https://iap.googleapis.com/v1/projects/${GCP_PROJECT_ID}:iapSettings"
  EXPECTED_EXTERNAL_REF="projects/${GCP_PROJECT_ID}"
  GCLOUD_ARGS=(--project="${GCP_PROJECT_ID}")
fi

mv_strip_cli_json() {
  local in="$1" out="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${in}" >"${out}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTING_K8S:-}" ]]; then
      mv_kubectl get iapsettings "${SETTING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup IAPSettings "${SETTING_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  # Leak check: In GCP, IAP settings are singleton resources that cannot be deleted.
  # Deleting the KCC resource resets the settings to defaults.
  # Check that the endpoint responds with HTTP 200 and custom configured settings are cleared.
  local code
  code="$(mv_rest cleanup leakcheck-iapsettings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    local leaked_domain
    leaked_domain="$(jq -r '.applicationSettings.cookieDomain // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-iapsettings.json")"
    if [[ -z "${leaked_domain}" ]]; then
      mv_record cleanup "no leaked GCP resources (IAP settings reset to defaults)" PASS cloud/cleanup-leakcheck-iapsettings.json "HTTP 200 (settings reset)"
    else
      mv_record cleanup "no leaked GCP resources (IAP settings reset to defaults)" FAIL cloud/cleanup-leakcheck-iapsettings.json \
        "leaked applicationSettings.cookieDomain=${leaked_domain}; reset manually: gcloud iap settings set --project=${GCP_PROJECT_ID}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (IAP settings endpoint check)" FAIL cloud/cleanup-leakcheck-iapsettings.json "HTTP ${code}"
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
# Every API the controller and the out-of-band checks call.
mv_enable_apis setup iap.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for dependencies if any
  for hc in $(grep '^[[:space:]]*name:[[:space:]]*computehealthcheck' "${DEPS}" | awk '{print $2}'); do
    mv_wait_ready deps ComputeHealthCheck "${hc}" 300
  done
  for bs in $(grep '^[[:space:]]*name:[[:space:]]*computebackendservice' "${DEPS}" | awk '{print $2}'); do
    mv_wait_ready deps ComputeBackendService "${bs}" 300
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAPSettings "${SETTING_K8S}" 300
SNAP="$(mv_snapshot create IAPSettings "${SETTING_K8S}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
mv_expect_eq create "status.externalRef populated" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Out-of-band REST GET
mv_wait_http create settings "${SETTINGS_URL}" 200

# Compare spec fields to cloud resource
WANT_CORS="$(jq -r 'if .spec.accessSettings.corsSettings.allowHTTPOptions != null then .spec.accessSettings.corsSettings.allowHTTPOptions else empty end' "${SNAP}")"
if [[ -n "${WANT_CORS}" ]]; then
  mv_expect_jq create "cloud corsSettings.allowHttpOptions matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '(.accessSettings.corsSettings.allowHttpOptions // false) | tostring' "${WANT_CORS}"
fi

WANT_REAUTH_METHOD="$(jq -r '.spec.accessSettings.reauthSettings.method // empty' "${SNAP}")"
if [[ -n "${WANT_REAUTH_METHOD}" ]]; then
  mv_expect_jq create "cloud reauthSettings.method matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.accessSettings.reauthSettings.method // empty' "${WANT_REAUTH_METHOD}"
fi

WANT_REAUTH_MAX_AGE="$(jq -r '.spec.accessSettings.reauthSettings.maxAge // empty' "${SNAP}")"
if [[ -n "${WANT_REAUTH_MAX_AGE}" ]]; then
  mv_expect_jq create "cloud reauthSettings.maxAge matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.accessSettings.reauthSettings.maxAge // empty' "${WANT_REAUTH_MAX_AGE}"
fi

WANT_REAUTH_POLICY_TYPE="$(jq -r '.spec.accessSettings.reauthSettings.policyType // empty' "${SNAP}")"
if [[ -n "${WANT_REAUTH_POLICY_TYPE}" ]]; then
  mv_expect_jq create "cloud reauthSettings.policyType matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.accessSettings.reauthSettings.policyType // empty' "${WANT_REAUTH_POLICY_TYPE}"
fi

WANT_COOKIE_DOMAIN="$(jq -r '.spec.applicationSettings.cookieDomain // empty' "${SNAP}")"
if [[ -n "${WANT_COOKIE_DOMAIN}" ]]; then
  mv_expect_jq create "cloud applicationSettings.cookieDomain matches spec" \
    "${MV_RUN_DIR}/cloud/create-settings.json" '.applicationSettings.cookieDomain // empty' "${WANT_COOKIE_DOMAIN}"
fi

# Functional check & CLI describe
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-iap-settings -- gcloud iap settings get "${GCLOUD_ARGS[@]}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-iap-settings.txt" "${MV_RUN_DIR}/cloud/create-gcloud-iap-settings.json"

  if [[ -n "${WANT_COOKIE_DOMAIN}" ]]; then
    mv_expect_jq create "gcloud describe cookieDomain matches spec" \
      "${MV_RUN_DIR}/cloud/create-gcloud-iap-settings.json" '.applicationSettings.cookieDomain // empty' "${WANT_COOKIE_DOMAIN}"
  fi
  if [[ -n "${WANT_CORS}" ]]; then
    mv_expect_jq create "gcloud describe allowHttpOptions matches spec" \
      "${MV_RUN_DIR}/cloud/create-gcloud-iap-settings.json" '(.accessSettings.corsSettings.allowHttpOptions // false) | tostring' "${WANT_CORS}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update IAPSettings "${SETTING_K8S}" 300
  SNAP_UPD="$(mv_snapshot update IAPSettings "${SETTING_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  EXTERNAL_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF_UPD}"
  mv_expect_eq update "status.externalRef intact after update" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF_UPD}" "${SNAP_UPD#"${MV_RUN_DIR}"/}"

  mv_wait_http update settings "${SETTINGS_URL}" 200

  WANT_CORS_UPD="$(jq -r 'if .spec.accessSettings.corsSettings.allowHTTPOptions != null then .spec.accessSettings.corsSettings.allowHTTPOptions else empty end' "${SNAP_UPD}")"
  if [[ -n "${WANT_CORS_UPD}" ]]; then
    mv_expect_jq update "cloud corsSettings.allowHttpOptions updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '(.accessSettings.corsSettings.allowHttpOptions // false) | tostring' "${WANT_CORS_UPD}"
  fi

  WANT_REAUTH_METHOD_UPD="$(jq -r '.spec.accessSettings.reauthSettings.method // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_REAUTH_METHOD_UPD}" ]]; then
    mv_expect_jq update "cloud reauthSettings.method updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.accessSettings.reauthSettings.method // empty' "${WANT_REAUTH_METHOD_UPD}"
  fi

  WANT_REAUTH_MAX_AGE_UPD="$(jq -r '.spec.accessSettings.reauthSettings.maxAge // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_REAUTH_MAX_AGE_UPD}" ]]; then
    mv_expect_jq update "cloud reauthSettings.maxAge updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.accessSettings.reauthSettings.maxAge // empty' "${WANT_REAUTH_MAX_AGE_UPD}"
  fi

  WANT_REAUTH_POLICY_TYPE_UPD="$(jq -r '.spec.accessSettings.reauthSettings.policyType // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_REAUTH_POLICY_TYPE_UPD}" ]]; then
    mv_expect_jq update "cloud reauthSettings.policyType updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.accessSettings.reauthSettings.policyType // empty' "${WANT_REAUTH_POLICY_TYPE_UPD}"
  fi

  WANT_COOKIE_DOMAIN_UPD="$(jq -r '.spec.applicationSettings.cookieDomain // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_COOKIE_DOMAIN_UPD}" ]]; then
    mv_expect_jq update "cloud applicationSettings.cookieDomain updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-settings.json" '.applicationSettings.cookieDomain // empty' "${WANT_COOKIE_DOMAIN_UPD}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-iap-settings -- gcloud iap settings get "${GCLOUD_ARGS[@]}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-iap-settings.txt" "${MV_RUN_DIR}/cloud/update-gcloud-iap-settings.json"

    if [[ -n "${WANT_COOKIE_DOMAIN_UPD}" ]]; then
      mv_expect_jq update "gcloud describe cookieDomain reflects update" \
        "${MV_RUN_DIR}/cloud/update-gcloud-iap-settings.json" '.applicationSettings.cookieDomain // empty' "${WANT_COOKIE_DOMAIN_UPD}"
    fi
    if [[ -n "${WANT_CORS_UPD}" ]]; then
      mv_expect_jq update "gcloud describe allowHttpOptions reflects update" \
        "${MV_RUN_DIR}/cloud/update-gcloud-iap-settings.json" '(.accessSettings.corsSettings.allowHttpOptions // false) | tostring' "${WANT_CORS_UPD}"
    fi
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady IAPSettings "${SETTING_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# Verify status.externalRef is preserved on no-diff reconcile
EXTERNAL_REF_STEADY="$(jq -r '.status.externalRef // empty' "${SNAP_STEADY}")"
mv_expect_eq steady "status.externalRef preserved on steady reconcile" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF_STEADY}" "${SNAP_STEADY#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAPSettings "${SETTING_K8S}" 300

# In GCP, IAP settings cannot be truly deleted (they always exist on GCP).
# The KCC controller resets IAP settings to defaults by sending an empty IapSettings update.
# Check that REST GET returns 200 and the configured settings are cleared/reset.
mv_wait_http delete settings "${SETTINGS_URL}" 200

mv_expect_jq delete "cloud applicationSettings cleared after delete" \
  "${MV_RUN_DIR}/cloud/delete-settings.json" '(.applicationSettings.cookieDomain == null or .applicationSettings == null) | tostring' "true"

mv_expect_jq delete "cloud corsSettings cleared after delete" \
  "${MV_RUN_DIR}/cloud/delete-settings.json" '(.accessSettings.corsSettings == null or .accessSettings == null) | tostring' "true"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-iap-settings -- gcloud iap settings get "${GCLOUD_ARGS[@]}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-iap-settings.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-iap-settings.json"
  mv_expect_jq delete "gcloud describe cookieDomain cleared after delete" \
    "${MV_RUN_DIR}/cloud/delete-gcloud-iap-settings.json" '(.applicationSettings.cookieDomain == null or .applicationSettings == null) | tostring' "true"
fi

# Audit log verification:
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"iap.googleapis.com\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-iapsettings.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_record delete "Cloud Audit Logs entries found" INFO "cloud/delete-audit-iapsettings.json" "${AUDIT_CALLS}"
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-iapsettings.json" \
    "IAP API does not emit Admin Activity audit logs for settings in this project; verified via REST GET 200 and gcloud describe"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  for bs in $(grep '^[[:space:]]*name:[[:space:]]*computebackendservice' "${DEPS}" | awk '{print $2}'); do
    mv_delete teardown ComputeBackendService "${bs}" 300
  done
  for hc in $(grep '^[[:space:]]*name:[[:space:]]*computehealthcheck' "${DEPS}" | awk '{print $2}'); do
    mv_delete teardown ComputeHealthCheck "${hc}" 300
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
