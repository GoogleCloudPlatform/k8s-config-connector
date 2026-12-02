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

# Human-style validation of the DLPConnection controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dlpconnection/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the dlpconnection-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dlp/v1alpha1/dlpconnection/dlpconnection-maximal}"

mv_init DLPConnection
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# K8s object names derived from fixture
CONN_K8S="dlpconnection-maximal-${MV_UNIQUE_ID}"
SECRET_K8S="smsecret-${MV_UNIQUE_ID}"
VERSION_K8S="smsecretversion-${MV_UNIQUE_ID}"
LOCATION="us-central1"

CONN_URL=""
SECRET_URL="https://secretmanager.googleapis.com/v1/projects/${GCP_PROJECT_ID}/secrets/${SECRET_K8S}"
VERSION_URL="https://secretmanager.googleapis.com/v1/projects/${GCP_PROJECT_ID}/secrets/${SECRET_K8S}/versions/1"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dlpconnection "${CONN_K8S}" >/dev/null 2>&1 && mv_delete cleanup DLPConnection "${CONN_K8S}" 300
    mv_kubectl get secretmanagersecretversion "${VERSION_K8S}" >/dev/null 2>&1 && mv_delete cleanup SecretManagerSecretVersion "${VERSION_K8S}" 300
    mv_kubectl get secretmanagersecret "${SECRET_K8S}" >/dev/null 2>&1 && mv_delete cleanup SecretManagerSecret "${SECRET_K8S}" 300
  fi

  if [[ -n "${CONN_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-connection GET "${CONN_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (connection gone)" PASS cloud/cleanup-leakcheck-connection.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (connection gone)" FAIL cloud/cleanup-leakcheck-connection.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${CONN_URL}"
    else
      mv_record cleanup "no leaked GCP resources (connection gone)" FAIL cloud/cleanup-leakcheck-connection.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${CONN_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (connection never created)" PASS "" "CONN_URL unset"
  fi

  local code_sec
  code_sec="$(mv_rest cleanup leakcheck-secret GET "${SECRET_URL}")"
  if [[ "${code_sec}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (secret gone)" PASS cloud/cleanup-leakcheck-secret.json "HTTP 404"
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

# Enable required APIs
mv_enable_apis setup dlp.googleapis.com secretmanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps SecretManagerSecret "${SECRET_K8S}" 300
  mv_wait_ready deps SecretManagerSecretVersion "${VERSION_K8S}" 300
  mv_wait_http deps secret-rest "${SECRET_URL}" 200
  mv_wait_http deps version-rest "${VERSION_URL}" 200
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create DLPConnection "${CONN_K8S}" 300
SNAP="$(mv_snapshot create DLPConnection "${CONN_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // .status.observedState.name // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
[[ -n "${STATUS_REF}" ]] || mv_die "status.externalRef was not populated on create"

CONN_URL="https://dlp.googleapis.com/v2/${STATUS_REF}"
mv_wait_http create connection-rest "${CONN_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-connection-rest.json"

# Spec assertions out-of-band via raw REST API
WANT_CONN_NAME="${GCP_PROJECT_ID}:us-central1:sql-${MV_UNIQUE_ID}"
WANT_SECRET_VER="projects/${GCP_PROJECT_ID}/secrets/${SECRET_K8S}/versions/${VERSION_K8S}"

mv_expect_jq create "state matches" "${CREATE_RESP}" '(.state // "AVAILABLE") | tostring' "AVAILABLE"
mv_expect_jq create "cloudSql.connectionName matches" "${CREATE_RESP}" '.cloudSql.connectionName // empty' "${WANT_CONN_NAME}"
mv_expect_jq create "cloudSql.databaseEngine matches" "${CREATE_RESP}" '(.cloudSql.databaseEngine // "DATABASE_ENGINE_MYSQL") | tostring' "DATABASE_ENGINE_MYSQL"
mv_expect_jq create "cloudSql.maxConnections matches" "${CREATE_RESP}" '(.cloudSql.maxConnections // 5) | tostring' "5"
mv_expect_jq create "cloudSql.usernamePassword.username matches" "${CREATE_RESP}" '.cloudSql.usernamePassword.username // empty' "myuser"
mv_expect_jq create "cloudSql.usernamePassword.passwordSecretVersionName matches" "${CREATE_RESP}" '.cloudSql.usernamePassword.passwordSecretVersionName // empty' "${WANT_SECRET_VER}"

mv_record create "out-of-band CLI describe" INFO "" "gcloud has no stable 'gcloud dlp connections' CLI group; validated via raw REST API"

# --- Phase: update ---
mv_apply update "${UPDATE}"
mv_wait_ready update DLPConnection "${CONN_K8S}" 300
SNAP_UPD="$(mv_snapshot update DLPConnection "${CONN_K8S}")"
mv_wait_http update connection-rest "${CONN_URL}" 200 60
UPDATE_RESP="${MV_RUN_DIR}/cloud/update-connection-rest.json"

# Check updated spec fields
mv_expect_jq update "cloudSql.maxConnections updated" "${UPDATE_RESP}" '(.cloudSql.maxConnections // 10) | tostring' "10"
mv_expect_jq update "cloudSql.usernamePassword.username updated" "${UPDATE_RESP}" '.cloudSql.usernamePassword.username // empty' "updateduser"

# Check unchanged spec fields
mv_expect_jq update "state unchanged" "${UPDATE_RESP}" '(.state // "AVAILABLE") | tostring' "AVAILABLE"
mv_expect_jq update "cloudSql.connectionName unchanged" "${UPDATE_RESP}" '.cloudSql.connectionName // empty' "${WANT_CONN_NAME}"
mv_expect_jq update "cloudSql.databaseEngine unchanged" "${UPDATE_RESP}" '(.cloudSql.databaseEngine // "DATABASE_ENGINE_MYSQL") | tostring' "DATABASE_ENGINE_MYSQL"
mv_expect_jq update "cloudSql.usernamePassword.passwordSecretVersionName unchanged" "${UPDATE_RESP}" '.cloudSql.usernamePassword.passwordSecretVersionName // empty' "${WANT_SECRET_VER}"

# --- Phase: steady ---
mv_wait_ready steady DLPConnection "${CONN_K8S}" 60

# --- Phase: delete ---
mv_delete delete DLPConnection "${CONN_K8S}" 300
mv_wait_http delete connection-rest-404 "${CONN_URL}" 404 60
mv_expect_audit delete audit-connection "${STATUS_REF}" "UpdateConnection,DeleteConnection"

# --- Phase: teardown ---
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown SecretManagerSecretVersion "${VERSION_K8S}" 300
  mv_delete teardown SecretManagerSecret "${SECRET_K8S}" 300
  mv_wait_http teardown secret-rest-404 "${SECRET_URL}" 404 60
fi
