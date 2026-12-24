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

# Human-style validation of the SecretManagerSecretVersion controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/secretmanagersecretversion/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: test fixture secretmanagersecretversion)
#   FUNCTIONAL=1     run functional check (access secret version payload)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/secretmanager/v1beta1/secretmanagersecretversion/secretmanagersecretversion"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/secretmanagersecretversion"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SecretManagerSecretVersion
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

SECRET_K8S="$(grep -A 5 'kind:[[:space:]]*SecretManagerSecret' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}')"
SECRET_ID="$(grep -A 10 'kind:[[:space:]]*SecretManagerSecret' "${DEPS}" | grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' | awk '{print $2}' || true)"
SECRET_ID="${SECRET_ID:-${SECRET_K8S}}"

K8S_SECRET_NAME="$(grep -A 5 'kind:[[:space:]]*Secret$' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}')"

VERSION_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
VERSION_ID="1"

SECRET_URL="https://secretmanager.googleapis.com/v1/projects/${GCP_PROJECT_ID}/secrets/${SECRET_ID}"
VERSION_URL="${SECRET_URL}/versions/${VERSION_ID}"
VERSION_ACCESS_URL="${VERSION_URL}:access"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get secretmanagersecretversion "${VERSION_K8S}" >/dev/null 2>&1 && mv_delete cleanup SecretManagerSecretVersion "${VERSION_K8S}" 300
    if [[ -n "${K8S_SECRET_NAME}" ]]; then
      mv_kubectl get secret "${K8S_SECRET_NAME}" >/dev/null 2>&1 && mv_kubectl delete secret "${K8S_SECRET_NAME}" >/dev/null 2>&1
    fi
    if [[ -n "${SECRET_K8S}" ]]; then
      mv_kubectl get secretmanagersecret "${SECRET_K8S}" >/dev/null 2>&1 && mv_delete cleanup SecretManagerSecret "${SECRET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-version GET "${VERSION_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (secret version gone)" PASS cloud/cleanup-leakcheck-version.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (secret version gone)" FAIL cloud/cleanup-leakcheck-version.json \
      "could not verify (HTTP ${code}); check manually: gcloud secrets versions describe ${VERSION_ID} --secret=${SECRET_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (secret version gone)" FAIL cloud/cleanup-leakcheck-version.json \
      "HTTP ${code}; clean up manually: gcloud secrets versions destroy ${VERSION_ID} --secret=${SECRET_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-secret GET "${SECRET_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (secret gone)" PASS cloud/cleanup-leakcheck-secret.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (secret gone)" FAIL cloud/cleanup-leakcheck-secret.json \
      "could not verify (HTTP ${code}); check manually: gcloud secrets describe ${SECRET_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (secret gone)" FAIL cloud/cleanup-leakcheck-secret.json \
      "HTTP ${code}; clean up manually: gcloud secrets delete ${SECRET_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup secretmanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps SecretManagerSecret "${SECRET_K8S}" 300
  mv_wait_http deps secret "${SECRET_URL}" 200
  mv_expect_jq deps "cloud dependency secret name matches project number and id" "${MV_RUN_DIR}/cloud/deps-secret.json" \
    '.name' "projects/${GCP_PROJECT_NUMBER}/secrets/${SECRET_ID}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecretManagerSecretVersion "${VERSION_K8S}" 300
SNAP="$(mv_snapshot create SecretManagerSecretVersion "${VERSION_K8S}")"

# Verify Identity implementation and externalRef (PR #19574)
WANT_EXTERNAL="projects/${GCP_PROJECT_ID}/secrets/${SECRET_ID}/versions/${VERSION_ID}"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_expect_eq create "status.externalRef matches canonical secret version path" "${WANT_EXTERNAL}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Out-of-band cloud verification via REST
mv_wait_http create version "${VERSION_URL}" 200
mv_expect_jq create "cloud version name matches project number, secret and version" "${MV_RUN_DIR}/cloud/create-version.json" \
  '.name' "projects/${GCP_PROJECT_NUMBER}/secrets/${SECRET_ID}/versions/${VERSION_ID}"

# Verify spec.enabled in cloud
WANT_ENABLED="$(jq -r '.spec.enabled' "${SNAP}")"
if [[ "${WANT_ENABLED}" == "true" ]]; then
  mv_expect_jq create "cloud secret version state is ENABLED matching spec.enabled" "${MV_RUN_DIR}/cloud/create-version.json" \
    '.state' "ENABLED"
fi

# Out-of-band CLI verification via gcloud
mv_cli create gcloud-describe -- gcloud secrets versions describe "${VERSION_ID}" --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud secrets versions describe returns version name" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
  '.name' "projects/${GCP_PROJECT_NUMBER}/secrets/${SECRET_ID}/versions/${VERSION_ID}"
mv_expect_jq create "gcloud secrets versions describe shows state ENABLED" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
  '.state' "ENABLED"

# Functional check: access secret payload data
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Out-of-band REST :access
  code="$(mv_rest create rest-access GET "${VERSION_ACCESS_URL}")"
  mv_expect_http create "REST access secret version returns 200" 200 "${code}" "cloud/create-rest-access.json"

  WANT_SECRET_PAYLOAD_B64="$(grep '^[[:space:]]*secretData:[[:space:]]*' "${DEPS}" | awk '{print $2}')"
  GOT_SECRET_PAYLOAD_B64="$(jq -r '.payload.data // empty' "${MV_RUN_DIR}/cloud/create-rest-access.json")"
  mv_expect_eq create "cloud secret version payload matches spec secretData" "${WANT_SECRET_PAYLOAD_B64}" "${GOT_SECRET_PAYLOAD_B64}" "cloud/create-rest-access.json"

  # Out-of-band gcloud access
  mv_cli create gcloud-access -- gcloud secrets versions access "${VERSION_ID}" --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" || true
  GOT_PAYLOAD_PLAIN="$(echo "${WANT_SECRET_PAYLOAD_B64}" | base64 -d)"
  CLI_PAYLOAD="$(sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e 's/exit_code: [0-9]*$//' "${MV_RUN_DIR}/cloud/create-gcloud-access.txt" | tr -d '\r\n')"
  mv_expect_eq create "functional check: gcloud secret version payload accessed" "${GOT_PAYLOAD_PLAIN}" "${CLI_PAYLOAD}" "cloud/create-gcloud-access.txt"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SecretManagerSecretVersion "${VERSION_K8S}" 300
  SNAP_UPD="$(mv_snapshot update SecretManagerSecretVersion "${VERSION_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  # Verify status.externalRef is preserved on update (PR #19574)
  STATUS_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${STATUS_REF_UPD:-<none>}"
  mv_expect_eq update "status.externalRef preserved on update" "${WANT_EXTERNAL}" "${STATUS_REF_UPD}" "${SNAP_UPD#"${MV_RUN_DIR}"/}"

  # Out-of-band cloud verification via REST
  mv_wait_http update version "${VERSION_URL}" 200
  WANT_ENABLED_UPD="$(jq -r '.spec.enabled' "${SNAP_UPD}")"
  if [[ "${WANT_ENABLED_UPD}" == "false" ]]; then
    mv_expect_jq update "cloud secret version state updated to DISABLED matching spec.enabled" "${MV_RUN_DIR}/cloud/update-version.json" \
      '.state' "DISABLED"
  fi

  # Out-of-band CLI verification via gcloud
  mv_cli update gcloud-describe -- gcloud secrets versions describe "${VERSION_ID}" --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud secrets versions describe shows state DISABLED" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
    '.state' "DISABLED"

  # Functional check: accessing a disabled version must fail out of band
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    set +e
    code="$(mv_rest update rest-access-disabled GET "${VERSION_ACCESS_URL}")"
    set -e
    mv_expect_http update "REST access fails for disabled secret version (HTTP 400)" 400 "${code}" "cloud/update-rest-access-disabled.json"

    mv_cli update gcloud-access-disabled -- gcloud secrets versions access "${VERSION_ID}" --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" || true
    if grep -qi "DISABLED\|FAILED_PRECONDITION" "${MV_RUN_DIR}/cloud/update-gcloud-access-disabled.txt"; then
      mv_record update "functional check: gcloud access fails with DISABLED state" PASS cloud/update-gcloud-access-disabled.txt ""
    else
      mv_record update "functional check: gcloud access fails with DISABLED state" FAIL cloud/update-gcloud-access-disabled.txt "expected DISABLED failure"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady SecretManagerSecretVersion "${VERSION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecretManagerSecretVersion "${VERSION_K8S}" 300

# Out-of-band REST verification: state is DESTROYED
mv_wait_http delete version-destroyed "${VERSION_URL}" 200
mv_expect_jq delete "cloud secret version state is DESTROYED after deletion" "${MV_RUN_DIR}/cloud/delete-version-destroyed.json" \
  '.state' "DESTROYED"

# Out-of-band CLI verification: describe returns state DESTROYED
mv_cli delete gcloud-describe -- gcloud secrets versions describe "${VERSION_ID}" --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-describe.json"
mv_expect_jq delete "gcloud describe shows state DESTROYED" "${MV_RUN_DIR}/cloud/delete-gcloud-describe.json" \
  '.state' "DESTROYED"

# Functional check: accessing destroyed version fails
if [[ "${FUNCTIONAL}" == "1" ]]; then
  set +e
  code="$(mv_rest delete rest-access-destroyed GET "${VERSION_ACCESS_URL}")"
  set -e
  mv_expect_http delete "REST access fails for destroyed secret version (HTTP 400)" 400 "${code}" "cloud/delete-rest-access-destroyed.json"
fi

# Audit log: verify ordered write calls on the secret
WANT_AUDIT="CreateSecret,AddSecretVersion,DisableSecretVersion,DestroySecretVersion"
mv_expect_audit delete audit-secret "secrets/${SECRET_ID}" "${WANT_AUDIT}"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  if [[ -n "${K8S_SECRET_NAME}" ]]; then
    mv_kubectl delete secret "${K8S_SECRET_NAME}" --ignore-not-found >/dev/null 2>&1
  fi
  if [[ -n "${SECRET_K8S}" ]]; then
    mv_delete teardown SecretManagerSecret "${SECRET_K8S}" 300
    mv_wait_http teardown secret-gone "${SECRET_URL}" 404
    mv_wait_http teardown version-gone "${VERSION_URL}" 404
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
