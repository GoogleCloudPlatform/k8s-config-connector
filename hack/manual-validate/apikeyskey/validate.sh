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

# Human-style validation of the APIKeysKey controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apikeyskey/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: apikeyskeybasic test fixture)
#   FUNCTIONAL=1     run functional check (get key string, lookup, translation API call)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apikeys/v1alpha1/apikeyskey/apikeyskeybasic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIKeysKey
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

KEY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d \"\')"
KEY_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d \"\' || true)"
KEY_ID="${KEY_ID:-${KEY_K8S}}"

KEY_URL="https://apikeys.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/global/keys/${KEY_ID}"
WANT_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/locations/global/keys/${KEY_ID}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get apikeyskey "${KEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup APIKeysKey "${KEY_K8S}" 300
  fi

  if [[ -n "${KEY_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-key GET "${KEY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (key gone)" PASS cloud/cleanup-leakcheck-key.json "HTTP 404"
    elif [[ "${code}" == "200" ]]; then
      local delete_time
      delete_time="$(jq -r '.deleteTime // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-key.json")"
      if [[ -n "${delete_time}" ]]; then
        mv_record cleanup "no leaked GCP resources (key soft-deleted)" PASS cloud/cleanup-leakcheck-key.json "deleteTime: ${delete_time}"
      else
        mv_record cleanup "no leaked GCP resources (key still active)" FAIL cloud/cleanup-leakcheck-key.json \
          "key active; clean up manually: gcloud services api-keys delete projects/${GCP_PROJECT_ID}/locations/global/keys/${KEY_ID} --quiet"
      fi
    else
      mv_record cleanup "no leaked GCP resources (key check)" FAIL cloud/cleanup-leakcheck-key.json \
        "could not verify (HTTP ${code}); check manually: gcloud services api-keys describe projects/${GCP_PROJECT_ID}/locations/global/keys/${KEY_ID}"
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
mv_enable_apis setup apikeys.googleapis.com logging.googleapis.com translate.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create APIKeysKey "${KEY_K8S}" 300
SNAP="$(mv_snapshot create APIKeysKey "${KEY_K8S}")"

# Verify status.externalRef matches expected canonical resource name
mv_expect_jq create "k8s status.externalRef matches expected" "${SNAP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

# Out-of-band REST check
mv_wait_http create key "${KEY_URL}" 200

# Out-of-band describe check via gcloud CLI
mv_cli create gcloud-key-describe -- gcloud services api-keys describe \
  "projects/${GCP_PROJECT_ID}/locations/global/keys/${KEY_ID}" --format=json

# Compare every spec field to cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-key.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

JQ_TARGETS_FILTER='[.spec.restrictions.apiTargets[]? | {service: .service, methods: (.methods | sort)}] | sort_by(.service)'
JQ_CLOUD_TARGETS_FILTER='[.restrictions.apiTargets[]? | {service: .service, methods: (.methods | sort)}] | sort_by(.service)'

if jq -e '.spec.restrictions.apiTargets' "${SNAP}" >/dev/null 2>&1; then
  WANT_TARGETS="$(jq -c "${JQ_TARGETS_FILTER}" "${SNAP}")"
  GOT_TARGETS="$(jq -c "${JQ_CLOUD_TARGETS_FILTER}" "${MV_RUN_DIR}/cloud/create-key.json")"
  mv_expect_eq create "cloud restrictions.apiTargets match spec" "${WANT_TARGETS}" "${GOT_TARGETS}" "cloud/create-key.json"
fi

if jq -e '.spec.restrictions.browserKeyRestrictions' "${SNAP}" >/dev/null 2>&1; then
  WANT_REFERRERS="$(jq -c '.spec.restrictions.browserKeyRestrictions.allowedReferrers // [] | sort' "${SNAP}")"
  GOT_REFERRERS="$(jq -c '.restrictions.browserKeyRestrictions.allowedReferrers // [] | sort' "${MV_RUN_DIR}/cloud/create-key.json")"
  mv_expect_eq create "cloud browserKeyRestrictions.allowedReferrers match spec" "${WANT_REFERRERS}" "${GOT_REFERRERS}" "cloud/create-key.json"
fi

if jq -e '.spec.restrictions.serverKeyRestrictions' "${SNAP}" >/dev/null 2>&1; then
  WANT_IPS="$(jq -c '.spec.restrictions.serverKeyRestrictions.allowedIps // [] | sort' "${SNAP}")"
  GOT_IPS="$(jq -c '.restrictions.serverKeyRestrictions.allowedIps // [] | sort' "${MV_RUN_DIR}/cloud/create-key.json")"
  mv_expect_eq create "cloud serverKeyRestrictions.allowedIps match spec" "${WANT_IPS}" "${GOT_IPS}" "cloud/create-key.json"
fi

KEY_STRING=""
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-get-key-string -- gcloud services api-keys get-key-string \
    "projects/${GCP_PROJECT_ID}/locations/global/keys/${KEY_ID}" --format='value(keyString)'
  KEY_STRING="$(grep -v '^\$' "${MV_RUN_DIR}/cloud/create-gcloud-get-key-string.txt" | grep -v '^exit_code:' | tr -d '[:space:]')"
  if [[ -n "${KEY_STRING}" ]]; then
    mv_record create "API key string retrieved" PASS cloud/create-gcloud-get-key-string.txt "keyString length ${#KEY_STRING}"
    mv_cli create gcloud-lookup-key -- gcloud services api-keys lookup "${KEY_STRING}" --format='value(name)'
    LOOKUP_NAME="$(grep -v '^\$' "${MV_RUN_DIR}/cloud/create-gcloud-lookup-key.txt" | grep -v '^exit_code:' | tr -d '[:space:]')"
    if [[ "${LOOKUP_NAME}" == *"keys/${KEY_ID}"* ]]; then
      mv_record create "gcloud services api-keys lookup resolves key" PASS cloud/create-gcloud-lookup-key.txt "${LOOKUP_NAME}"
    else
      mv_record create "gcloud services api-keys lookup resolves key" FAIL cloud/create-gcloud-lookup-key.txt "got '${LOOKUP_NAME}', want substring 'keys/${KEY_ID}'"
    fi

    # Functional translate call using key string without Authorization header:
    # Because methods is restricted to ["GET"] (which does not match the TranslateText RPC method),
    # GCP verifies the key belongs to translate.googleapis.com and actively enforces the method restriction (ACCESS_DENIED).
    mv_cli create functional-translate-call -- curl -sS \
      "https://translation.googleapis.com/language/translate/v2?key=${KEY_STRING}&q=hello&target=es"
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-functional-translate-call.txt" \
      "${MV_RUN_DIR}/cloud/create-functional-translate-call.json"
    mv_expect_jq create "API key restrictions enforced on target service (ACCESS_DENIED)" \
      "${MV_RUN_DIR}/cloud/create-functional-translate-call.json" \
      '.error.details[0].reason // empty' "ACCESS_DENIED"
  else
    mv_record create "API key string retrieved" FAIL cloud/create-gcloud-get-key-string.txt "empty key string"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update APIKeysKey "${KEY_K8S}" 300
  SNAP="$(mv_snapshot update APIKeysKey "${KEY_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_expect_jq update "k8s status.externalRef matches expected" "${SNAP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

  mv_wait_http update key "${KEY_URL}" 200

  WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-key.json" '.displayName' "${WANT_DISPLAY_NAME}"
  fi

  if jq -e '.spec.restrictions.apiTargets' "${SNAP}" >/dev/null 2>&1; then
    WANT_TARGETS="$(jq -c "${JQ_TARGETS_FILTER}" "${SNAP}")"
    GOT_TARGETS="$(jq -c "${JQ_CLOUD_TARGETS_FILTER}" "${MV_RUN_DIR}/cloud/update-key.json")"
    mv_expect_eq update "cloud restrictions.apiTargets updated to new spec" "${WANT_TARGETS}" "${GOT_TARGETS}" "cloud/update-key.json"
  fi

  if [[ "${FUNCTIONAL}" == "1" && -n "${KEY_STRING}" ]]; then
    mv_cli update functional-translate-call -- curl -sS \
      "https://translation.googleapis.com/language/translate/v2?key=${KEY_STRING}&q=hello&target=es"
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-functional-translate-call.txt" \
      "${MV_RUN_DIR}/cloud/update-functional-translate-call.json"
    mv_expect_jq update "updated API key restrictions enforced on target service (ACCESS_DENIED)" \
      "${MV_RUN_DIR}/cloud/update-functional-translate-call.json" \
      '.error.details[0].reason // empty' "ACCESS_DENIED"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady APIKeysKey "${KEY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIKeysKey "${KEY_K8S}" 300
mv_wait_http delete key-deleted "${KEY_URL}" 200
mv_expect_jq delete "cloud key is soft-deleted (deleteTime set)" \
  "${MV_RUN_DIR}/cloud/delete-key-deleted.json" '(.deleteTime != null and .deleteTime != "") | tostring' "true"

mv_cli delete gcloud-list-keys -- gcloud services api-keys list \
  --project="${GCP_PROJECT_ID}" --filter="name:keys/${KEY_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-keys.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-keys.json"
mv_expect_jq delete "gcloud services api-keys list excludes deleted key" \
  "${MV_RUN_DIR}/cloud/delete-gcloud-list-keys.json" 'length' "0"

EXPECTED_AUDIT_METHODS="DeleteKey"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT_METHODS="UpdateKey,DeleteKey"
fi
mv_expect_audit delete audit-key "keys/${KEY_ID}" "${EXPECTED_AUDIT_METHODS}"

if [[ "${FUNCTIONAL}" == "1" && -n "${KEY_STRING}" ]]; then
  mv_cli delete functional-translate-call-after-delete -- curl -sS \
    "https://translation.googleapis.com/language/translate/v2?key=${KEY_STRING}&q=hello&target=es"
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-functional-translate-call-after-delete.txt" \
    "${MV_RUN_DIR}/cloud/delete-functional-translate-call-after-delete.json"
  # After deletion, using the key should fail with HTTP 400 (API_KEY_INVALID)
  GOT_CODE="$(jq -r '.error.code // empty' "${MV_RUN_DIR}/cloud/delete-functional-translate-call-after-delete.json")"
  if [[ "${GOT_CODE}" == "400" ]]; then
    mv_record delete "functional translate call rejected after key deletion" PASS \
      cloud/delete-functional-translate-call-after-delete.json "HTTP 400 API_KEY_INVALID"
  else
    mv_record delete "functional translate call rejected after key deletion" FAIL \
      cloud/delete-functional-translate-call-after-delete.json "unexpected response: $(cat "${MV_RUN_DIR}/cloud/delete-functional-translate-call-after-delete.json")"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown deps "${DEPS}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
