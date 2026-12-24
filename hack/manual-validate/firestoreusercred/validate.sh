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

# Human-style validation of the FirestoreUserCred controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/firestoreusercred/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the firestoreusercred-minimal test fixture)
#   FUNCTIONAL=0     skip control-plane listing functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/firestore/v1alpha1/firestoreusercred/firestoreusercred-minimal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init FirestoreUserCred
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
else
  DEPS=""
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
else
  UPDATE=""
fi

# Names derived from the fixture so out-of-band checks never ask KCC.
USER_CREDS_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
USER_CREDS_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" || true) | awk '{print $2}')"
USER_CREDS_ID="${USER_CREDS_ID:-${USER_CREDS_K8S}}"

# Extract database parent
PARENT_REF="$( (grep -A 2 '^[[:space:]]*parentRef:' "${CREATE}" || true) | (grep 'external:' || true) | awk '{print $2}')"
if [[ -n "${PARENT_REF}" ]]; then
  DB_NAME="${PARENT_REF##*/}"
else
  DB_NAME="$( (grep -A 2 '^[[:space:]]*parentRef:' "${CREATE}" || true) | (grep 'name:' || true) | awk '{print $2}')"
fi
DB_NAME="${DB_NAME:-entdb}"

API_BASE="https://firestore.googleapis.com/v1"
DB_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/databases/${DB_NAME}"
USER_CREDS_URL="${DB_URL}/userCreds/${USER_CREDS_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get firestoreusercred "${USER_CREDS_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup FirestoreUserCred "${USER_CREDS_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order if any
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-usercred GET "${USER_CREDS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (user creds gone)" PASS cloud/cleanup-leakcheck-usercred.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (user creds gone)" FAIL cloud/cleanup-leakcheck-usercred.json \
      "could not verify (HTTP ${code}); check manually: gcloud alpha firestore user-creds describe ${USER_CREDS_ID} --database=${DB_NAME} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (user creds gone)" FAIL cloud/cleanup-leakcheck-usercred.json \
      "HTTP ${code}; clean up manually: gcloud alpha firestore user-creds delete ${USER_CREDS_ID} --database=${DB_NAME} --project=${GCP_PROJECT_ID} --quiet"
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

# Custom audit log check for FirestoreUserCred:
# On Create, protoPayload.resourceName is the parent database (projects/.../databases/entdb),
# with userCredsId in protoPayload.request.userCredsId.
# On Delete, protoPayload.resourceName is projects/.../databases/entdb/userCreds/${USER_CREDS_ID}.
# Filtering by "${usercreds_id}" matches both CreateUserCreds and DeleteUserCreds.
expect_usercreds_audit() {
  local phase="$1" label="$2" usercreds_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${usercreds_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${usercreds_id}" "${want}" "${got}" "${out}"
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup firestore.googleapis.com logging.googleapis.com

# Ensure parent Enterprise database exists (required by GCP for UserCreds)
if ! gcloud alpha firestore databases describe --database="${DB_NAME}" --project="${GCP_PROJECT_ID}" >/dev/null 2>&1; then
  mv_log "creating enterprise database ${DB_NAME} for FirestoreUserCred"
  gcloud alpha firestore databases create --database="${DB_NAME}" --location="us-central1" \
    --edition=enterprise --enable-mongodb-compatible-data-access --project="${GCP_PROJECT_ID}"
fi

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi
mv_wait_http deps parent-db "${DB_URL}" 200
mv_cli deps gcloud-describe-db -- gcloud alpha firestore databases describe --database="${DB_NAME}" --project="${GCP_PROJECT_ID}" || true

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create FirestoreUserCred "${USER_CREDS_K8S}" 300
SNAP="$(mv_snapshot create FirestoreUserCred "${USER_CREDS_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create usercred "${USER_CREDS_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-usercred.json"

# Check every spec field
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/databases/${DB_NAME}/userCreds/${USER_CREDS_ID}"
mv_expect_jq create "cloud userCreds name matches expected" "${CLOUD_JSON}" '.name' "${EXPECTED_NAME}"

# State defaults to 1 (ENABLED) in proto/REST
mv_expect_jq create "cloud userCreds state is ENABLED" "${CLOUD_JSON}" '(.state == 1 or .state == "ENABLED")' "true"

# Validate timestamps
mv_expect_jq create "cloud userCreds createTime is populated" "${CLOUD_JSON}" '(.createTime != null and (.createTime | length) > 0)' "true"
mv_expect_jq create "cloud userCreds updateTime is populated" "${CLOUD_JSON}" '(.updateTime != null and (.updateTime | length) > 0)' "true"

# Resource identity principal
EXPECTED_PRINCIPAL="principal://firestore.googleapis.com/projects/${GCP_PROJECT_NUMBER}/name/databases/${DB_NAME}/userCreds/${USER_CREDS_ID}"
mv_expect_jq create "cloud userCreds principal matches expected format" "${CLOUD_JSON}" '.resourceIdentity.principal' "${EXPECTED_PRINCIPAL}"

# Compare against applied spec
WANT_PARENT="$(jq -r '.spec.parentRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_PARENT}" ]]; then
  mv_expect_jq create "cloud userCreds parent matches spec.parentRef.external" "${CLOUD_JSON}" \
    '(.name | startswith("'"${WANT_PARENT}"'/userCreds/"))' "true"
fi

# gcloud CLI describe
mv_cli create gcloud-describe-usercred -- gcloud alpha firestore user-creds describe "${USER_CREDS_ID}" \
  --database="${DB_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "${USER_CREDS_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe-usercred.txt"; then
  mv_record create "gcloud describe user-creds succeeds" PASS cloud/create-gcloud-describe-usercred.txt ""
else
  mv_record create "gcloud describe user-creds succeeds" FAIL cloud/create-gcloud-describe-usercred.txt "user-creds id not found in describe output"
fi

# Functional check: list user-creds out of band
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-usercreds -- gcloud alpha firestore user-creds list \
    --database="${DB_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "userCreds/${USER_CREDS_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-usercreds.txt"; then
    mv_record create "functional check: gcloud user-creds list includes created credential" PASS cloud/create-gcloud-list-usercreds.txt "found ${USER_CREDS_ID}"
  else
    mv_record create "functional check: gcloud user-creds list includes created credential" FAIL cloud/create-gcloud-list-usercreds.txt "missing ${USER_CREDS_ID}"
  fi
  mv_record create "data plane functional check" INFO "" "Firestore Enterprise database user authentication is used via MongoDB-compatible client protocol with secrets generated on create; data plane connect skipped (control plane list and describe verified out of band)"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update FirestoreUserCred "${USER_CREDS_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (FirestoreUserCred has no mutable spec fields and updating is not supported by KCC controller); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady FirestoreUserCred "${USER_CREDS_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete FirestoreUserCred "${USER_CREDS_K8S}" 300
mv_wait_http delete usercred-gone "${USER_CREDS_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-usercreds -- gcloud alpha firestore user-creds list \
    --database="${DB_NAME}" --project="${GCP_PROJECT_ID}" --format=json || true
  if ! grep -q "userCreds/${USER_CREDS_ID}" "${MV_RUN_DIR}/cloud/delete-gcloud-list-usercreds.txt"; then
    mv_record delete "functional check: gcloud user-creds list confirms credential is gone" PASS cloud/delete-gcloud-list-usercreds.txt "credential absent"
  else
    mv_record delete "functional check: gcloud user-creds list confirms credential is gone" FAIL cloud/delete-gcloud-list-usercreds.txt "credential still present"
  fi
fi

# Audit log check: verify CreateUserCreds and DeleteUserCreds occurred in Cloud Audit Logs
expect_usercreds_audit delete audit-usercreds "${USER_CREDS_ID}" "CreateUserCreds,DeleteUserCreds" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
