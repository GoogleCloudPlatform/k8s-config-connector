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

# Human-style validation of the FirestoreDatabase controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/firestoredatabase/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the firestoredatabase-full test fixture)
#   FUNCTIONAL=0     skip data-level document/entity checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/firestore/v1beta1/firestoredatabase/firestoredatabase-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init FirestoreDatabase
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixture so out-of-band checks never ask KCC.
DB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
DB_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
DB_ID="${DB_ID:-${DB_K8S}}"

WANT_LOCATION="$(grep -m1 '^[[:space:]]*locationID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
WANT_LOCATION="${WANT_LOCATION:-us-central1}"

KEYRING_K8S=""
CRYPTOKEY_K8S=""
IAMPOLICYMEMBER_K8S=""
KEYRING_URL=""
CRYPTOKEY_URL=""
if [[ -n "${DEPS:-}" ]]; then
  KEYRING_K8S="$(grep -A 5 'kind:[[:space:]]*KMSKeyRing' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  CRYPTOKEY_K8S="$(grep -A 5 'kind:[[:space:]]*KMSCryptoKey' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  IAMPOLICYMEMBER_K8S="$(grep -A 5 'kind:[[:space:]]*IAMPolicyMember' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  KMS_LOCATION="$(grep -A 5 'kind:[[:space:]]*KMSKeyRing' "${DEPS}" | grep -m1 '^[[:space:]]*location:[[:space:]]*' | awk '{print $2}' || true)"
  KMS_LOCATION="${KMS_LOCATION:-${WANT_LOCATION}}"
  if [[ -n "${KEYRING_K8S}" ]]; then
    KEYRING_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${KMS_LOCATION}/keyRings/${KEYRING_K8S}"
    if [[ -n "${CRYPTOKEY_K8S}" ]]; then
      CRYPTOKEY_URL="${KEYRING_URL}/cryptoKeys/${CRYPTOKEY_K8S}"
    fi
  fi
fi

API_BASE="https://firestore.googleapis.com/v1"
DB_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/databases/${DB_ID}"
DOC_URL="${DB_URL}/documents/kccvalidation/doc1"

DELETE_HEARTBEAT_PID=""

cleanup() {
  local rc=$?
  set +e
  kill "${DELETE_HEARTBEAT_PID:-}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  # Delete test document if created (best effort)
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_rest cleanup rm-doc DELETE "${DOC_URL}" >/dev/null 2>&1 || true
  fi

  # In case delete protection was left enabled, disable it so deletion succeeds.
  mv_rest cleanup disable-delete-protection PATCH "${DB_URL}?updateMask=deleteProtectionState" \
    '{"name":"projects/'"${GCP_PROJECT_ID}"'/databases/'"${DB_ID}"'","deleteProtectionState":"DELETE_PROTECTION_DISABLED"}' >/dev/null 2>&1 || true

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get firestoredatabase "${DB_K8S}" >/dev/null 2>&1 && mv_delete cleanup FirestoreDatabase "${DB_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      # Delete dependencies in reverse order if any exist
      if [[ -n "${IAMPOLICYMEMBER_K8S}" ]]; then
        mv_kubectl get iampolicymember "${IAMPOLICYMEMBER_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAMPOLICYMEMBER_K8S}" 300
      fi
      if [[ -n "${CRYPTOKEY_K8S}" ]]; then
        [[ -n "${CRYPTOKEY_URL}" ]] && mv_rest cleanup destroy-crypto-key-version POST "${CRYPTOKEY_URL}/cryptoKeyVersions/1:destroy" >/dev/null 2>&1 || true
        mv_kubectl get kmscryptokey "${CRYPTOKEY_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${CRYPTOKEY_K8S}" 300
      fi
      if [[ -n "${KEYRING_K8S}" ]]; then
        mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
      fi
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-db GET "${DB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (database gone)" PASS cloud/cleanup-leakcheck-db.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (database gone)" FAIL cloud/cleanup-leakcheck-db.json \
      "could not verify (HTTP ${code}); check manually: gcloud firestore databases describe --database=${DB_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (database gone)" FAIL cloud/cleanup-leakcheck-db.json \
      "HTTP ${code}; clean up manually: gcloud firestore databases delete --database=${DB_ID} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup firestore.googleapis.com datastore.googleapis.com logging.googleapis.com cloudresourcemanager.googleapis.com cloudkms.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
    mv_wait_http deps keyring "${KEYRING_URL}" 200
  fi
  if [[ -n "${CRYPTOKEY_K8S}" ]]; then
    mv_wait_ready deps KMSCryptoKey "${CRYPTOKEY_K8S}" 300
    mv_wait_http deps cryptokey "${CRYPTOKEY_URL}" 200
  fi
  if [[ -n "${IAMPOLICYMEMBER_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAMPOLICYMEMBER_K8S}" 300
    sleep 5
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create FirestoreDatabase "${DB_K8S}" 300
SNAP="$(mv_snapshot create FirestoreDatabase "${DB_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create db "${DB_URL}" 200

# Compare spec fields against cloud response
WANT_LOCATION="$(jq -r '.spec.locationID' "${SNAP}")"
mv_expect_jq create "cloud locationId matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.locationId' "${WANT_LOCATION}"

WANT_TYPE="$(jq -r '.spec.type // "FIRESTORE_NATIVE"' "${SNAP}")"
mv_expect_jq create "cloud database type matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.type' "${WANT_TYPE}"

WANT_CONCURRENCY="$(jq -r '.spec.concurrencyMode // empty' "${SNAP}")"
if [[ -n "${WANT_CONCURRENCY}" ]]; then
  mv_expect_jq create "cloud concurrencyMode matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.concurrencyMode' "${WANT_CONCURRENCY}"
fi

WANT_PITR="$(jq -r '.spec.pointInTimeRecoveryEnablement // empty' "${SNAP}")"
if [[ -n "${WANT_PITR}" ]]; then
  mv_expect_jq create "cloud pointInTimeRecoveryEnablement matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.pointInTimeRecoveryEnablement' "${WANT_PITR}"
fi

WANT_DELETE_PROTECTION="$(jq -r '.spec.deleteProtectionState // empty' "${SNAP}")"
if [[ -n "${WANT_DELETE_PROTECTION}" ]]; then
  mv_expect_jq create "cloud deleteProtectionState matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.deleteProtectionState' "${WANT_DELETE_PROTECTION}"
fi

WANT_AEIM="$(jq -r '.spec.appEngineIntegrationMode // empty' "${SNAP}")"
if [[ -n "${WANT_AEIM}" ]]; then
  mv_expect_jq create "cloud appEngineIntegrationMode matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.appEngineIntegrationMode' "${WANT_AEIM}"
fi

WANT_CMEK_KEY="$(jq -r '.spec.cmekConfig.kmsKeyRef.name // .spec.cmekConfig.kmsKeyRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_CMEK_KEY}" ]]; then
  if [[ "${WANT_CMEK_KEY}" == projects/* ]]; then
    EXPECTED_CMEK_KEY="${WANT_CMEK_KEY}"
  else
    EXPECTED_CMEK_KEY="projects/${GCP_PROJECT_ID}/locations/${WANT_LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${WANT_CMEK_KEY}"
  fi
  mv_expect_jq create "cloud cmekConfig kmsKeyName matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.cmekConfig.kmsKeyName' "${EXPECTED_CMEK_KEY}"
fi

WANT_EDITION="$(jq -r '.spec.databaseEdition // empty' "${SNAP}")"
if [[ -n "${WANT_EDITION}" ]]; then
  mv_expect_jq create "cloud databaseEdition matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.databaseEdition' "${WANT_EDITION}"
fi

WANT_FDAM="$(jq -r '.spec.firestoreDataAccessMode // empty' "${SNAP}")"
if [[ -n "${WANT_FDAM}" ]]; then
  mv_expect_jq create "cloud firestoreDataAccessMode matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.firestoreDataAccessMode' "${WANT_FDAM}"
fi

WANT_MDAM="$(jq -r '.spec.mongodbCompatibleDataAccessMode // empty' "${SNAP}")"
if [[ -n "${WANT_MDAM}" ]]; then
  mv_expect_jq create "cloud mongodbCompatibleDataAccessMode matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.mongodbCompatibleDataAccessMode' "${WANT_MDAM}"
fi

WANT_RUM="$(jq -r '.spec.realtimeUpdatesMode // empty' "${SNAP}")"
if [[ -n "${WANT_RUM}" ]]; then
  mv_expect_jq create "cloud realtimeUpdatesMode matches spec" "${MV_RUN_DIR}/cloud/create-db.json" '.realtimeUpdatesMode' "${WANT_RUM}"
fi

WANT_TAGS="$(jq -r '.spec.tags // empty' "${SNAP}")"
if [[ -n "${WANT_TAGS}" && "${WANT_TAGS}" != "null" ]]; then
  mv_cli create gcloud-tag-bindings -- gcloud resource-manager tags bindings list \
    --parent="//firestore.googleapis.com/projects/${GCP_PROJECT_ID}/databases/${DB_ID}" \
    --location="${WANT_LOCATION}" --format=json
  for tag_val in $(jq -r '.spec.tags[]' "${SNAP}"); do
    if grep -q "${tag_val}" "${MV_RUN_DIR}/cloud/create-gcloud-tag-bindings.txt"; then
      mv_record create "tag binding ${tag_val} exists on database" PASS cloud/create-gcloud-tag-bindings.txt ""
    else
      mv_record create "tag binding ${tag_val} exists on database" FAIL cloud/create-gcloud-tag-bindings.txt "tag value ${tag_val} not found in tag bindings"
    fi
  done
fi

# Describe via gcloud CLI out of band
mv_cli create gcloud-describe -- gcloud firestore databases describe --database="${DB_ID}" --project="${GCP_PROJECT_ID}" --format=json && \
  mv_record create "gcloud firestore databases describe succeeds" PASS cloud/create-gcloud-describe.txt "" || \
  mv_record create "gcloud firestore databases describe succeeds" FAIL cloud/create-gcloud-describe.txt "gcloud describe failed"

mv_cli create gcloud-list -- gcloud firestore databases list --project="${GCP_PROJECT_ID}" --format=json
if grep -q "databases/${DB_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
  mv_record create "gcloud list databases includes database" PASS cloud/create-gcloud-list.txt ""
else
  mv_record create "gcloud list databases includes database" FAIL cloud/create-gcloud-list.txt "database not in list output"
fi

# Functional check: prove the database can store data
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${WANT_FDAM}" == "DATA_ACCESS_MODE_DISABLED" ]]; then
    code="$(mv_rest create write-doc-rejected PATCH "${DOC_URL}" '{"fields":{"greeting":{"stringValue":"hello-kcc"}}}')"
    if [[ "${code}" != "200" ]]; then
      mv_record create "functional check: document write rejected when firestoreDataAccessMode is disabled" PASS cloud/create-write-doc-rejected.json "HTTP ${code}"
    else
      mv_record create "functional check: document write rejected when firestoreDataAccessMode is disabled" FAIL cloud/create-write-doc-rejected.json "HTTP ${code} (expected error)"
    fi
  elif [[ "${WANT_TYPE}" == "FIRESTORE_NATIVE" ]]; then
    code="$(mv_rest create write-doc PATCH "${DOC_URL}" '{"fields":{"greeting":{"stringValue":"hello-kcc"}}}')"
    mv_expect_http create "functional check: write document in native mode" 200 "${code}" "cloud/create-write-doc.json"
    code="$(mv_rest create read-doc GET "${DOC_URL}")"
    mv_expect_http create "functional check: read document in native mode" 200 "${code}" "cloud/create-read-doc.json"
    mv_expect_jq create "functional check: document field matches" "${MV_RUN_DIR}/cloud/create-read-doc.json" '.fields.greeting.stringValue' "hello-kcc"
  elif [[ "${WANT_TYPE}" == "DATASTORE_MODE" ]]; then
    code="$(mv_rest create allocate-id POST "https://datastore.googleapis.com/v1/projects/${GCP_PROJECT_ID}:allocateIds" '{"keys":[{"partitionId":{"databaseId":"'"${DB_ID}"'"},"path":[{"kind":"KccValidation"}]}]}')"
    mv_expect_http create "functional check: allocate key in datastore mode" 200 "${code}" "cloud/create-allocate-id.json"
    mv_expect_jq create "functional check: allocated key has correct databaseId" "${MV_RUN_DIR}/cloud/create-allocate-id.json" '.keys[0].partitionId.databaseId' "${DB_ID}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
# Give the apiserver a moment to bump generation before polling for Ready.
sleep 2
mv_wait_ready update FirestoreDatabase "${DB_K8S}" 300
SNAP="$(mv_snapshot update FirestoreDatabase "${DB_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update db "${DB_URL}" 200

# Check mutable fields that were updated
NEW_CONCURRENCY="$(jq -r '.spec.concurrencyMode // empty' "${SNAP}")"
if [[ -n "${NEW_CONCURRENCY}" ]]; then
  mv_expect_jq update "cloud concurrencyMode updated to new spec" "${MV_RUN_DIR}/cloud/update-db.json" '.concurrencyMode' "${NEW_CONCURRENCY}"
fi

NEW_PITR="$(jq -r '.spec.pointInTimeRecoveryEnablement // empty' "${SNAP}")"
if [[ -n "${NEW_PITR}" ]]; then
  mv_expect_jq update "cloud pointInTimeRecoveryEnablement updated to new spec" "${MV_RUN_DIR}/cloud/update-db.json" '.pointInTimeRecoveryEnablement' "${NEW_PITR}"
fi

NEW_DELETE_PROTECTION="$(jq -r '.spec.deleteProtectionState // empty' "${SNAP}")"
if [[ -n "${NEW_DELETE_PROTECTION}" ]]; then
  mv_expect_jq update "cloud deleteProtectionState updated to new spec" "${MV_RUN_DIR}/cloud/update-db.json" '.deleteProtectionState' "${NEW_DELETE_PROTECTION}"
fi

NEW_AEIM="$(jq -r '.spec.appEngineIntegrationMode // empty' "${SNAP}")"
if [[ -n "${NEW_AEIM}" ]]; then
  mv_expect_jq update "cloud appEngineIntegrationMode matches spec" "${MV_RUN_DIR}/cloud/update-db.json" '.appEngineIntegrationMode' "${NEW_AEIM}"
fi

NEW_FDAM="$(jq -r '.spec.firestoreDataAccessMode // empty' "${SNAP}")"
if [[ -n "${NEW_FDAM}" ]]; then
  mv_expect_jq update "cloud firestoreDataAccessMode updated to new spec" "${MV_RUN_DIR}/cloud/update-db.json" '.firestoreDataAccessMode' "${NEW_FDAM}"
fi

NEW_MDAM="$(jq -r '.spec.mongodbCompatibleDataAccessMode // empty' "${SNAP}")"
if [[ -n "${NEW_MDAM}" ]]; then
  mv_expect_jq update "cloud mongodbCompatibleDataAccessMode updated to new spec" "${MV_RUN_DIR}/cloud/update-db.json" '.mongodbCompatibleDataAccessMode' "${NEW_MDAM}"
fi

# Check immutable fields: locationId and type must be preserved (even when type is omitted in update)
mv_expect_jq update "cloud locationId unchanged" "${MV_RUN_DIR}/cloud/update-db.json" '.locationId' "${WANT_LOCATION}"
UPDATE_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
EXPECTED_TYPE="${UPDATE_TYPE:-${WANT_TYPE}}"
mv_expect_jq update "cloud database type preserved on update" "${MV_RUN_DIR}/cloud/update-db.json" '.type' "${EXPECTED_TYPE}"

if [[ -n "${WANT_EDITION}" ]]; then
  mv_expect_jq update "cloud databaseEdition preserved on update" "${MV_RUN_DIR}/cloud/update-db.json" '.databaseEdition' "${WANT_EDITION}"
fi

if [[ -n "${WANT_RUM}" ]]; then
  mv_expect_jq update "cloud realtimeUpdatesMode preserved on update" "${MV_RUN_DIR}/cloud/update-db.json" '.realtimeUpdatesMode' "${WANT_RUM}"
fi

if [[ -n "${WANT_CMEK_KEY}" ]]; then
  mv_expect_jq update "cloud cmekConfig kmsKeyName preserved on update" "${MV_RUN_DIR}/cloud/update-db.json" '.cmekConfig.kmsKeyName' "${EXPECTED_CMEK_KEY}"
fi

if [[ -n "${WANT_TAGS}" && "${WANT_TAGS}" != "null" ]]; then
  mv_cli update gcloud-tag-bindings -- gcloud resource-manager tags bindings list \
    --parent="//firestore.googleapis.com/projects/${GCP_PROJECT_ID}/databases/${DB_ID}" \
    --location="${WANT_LOCATION}" --format=json
  for tag_val in $(jq -r '.spec.tags[]' "${SNAP}"); do
    if grep -q "${tag_val}" "${MV_RUN_DIR}/cloud/update-gcloud-tag-bindings.txt"; then
      mv_record update "tag binding ${tag_val} preserved on update" PASS cloud/update-gcloud-tag-bindings.txt ""
    else
      mv_record update "tag binding ${tag_val} preserved on update" FAIL cloud/update-gcloud-tag-bindings.txt "tag value ${tag_val} not found in tag bindings"
    fi
  done
fi

# Verify update was in-place (createTime is unchanged)
CREATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-db.json")"
UPDATE_TIME="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-db.json")"
if [[ -n "${CREATE_TIME}" && "${CREATE_TIME}" == "${UPDATE_TIME}" ]]; then
  mv_record update "database updated in place (createTime unchanged)" PASS cloud/update-db.json "${CREATE_TIME}"
else
  mv_record update "database updated in place (createTime unchanged)" FAIL cloud/update-db.json "createTime was ${CREATE_TIME}, now ${UPDATE_TIME}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  EFFECTIVE_FDAM="${NEW_FDAM:-${WANT_FDAM}}"
  if [[ "${EFFECTIVE_FDAM}" != "DATA_ACCESS_MODE_DISABLED" && "${EXPECTED_TYPE}" == "FIRESTORE_NATIVE" ]]; then
    start_write=$(date +%s)
    write_code=""
    while :; do
      write_code="$(mv_rest update write-doc PATCH "${DOC_URL}" '{"fields":{"greeting":{"stringValue":"hello-kcc-updated"}}}')"
      [[ "${write_code}" == "200" ]] && break
      (($(date +%s) - start_write > 60)) && break
      sleep 5
    done
    mv_expect_http update "functional check: update document in native mode" 200 "${write_code}" "cloud/update-write-doc.json"
    mv_wait_http update read-updated-doc "${DOC_URL}" 200 60
    mv_expect_jq update "functional check: updated document field matches" "${MV_RUN_DIR}/cloud/update-read-updated-doc.json" '.fields.greeting.stringValue' "hello-kcc-updated"
  elif [[ "${EXPECTED_TYPE}" == "DATASTORE_MODE" ]]; then
    code="$(mv_rest update allocate-id-update POST "https://datastore.googleapis.com/v1/projects/${GCP_PROJECT_ID}:allocateIds" '{"keys":[{"partitionId":{"databaseId":"'"${DB_ID}"'"},"path":[{"kind":"KccValidation"}]}]}')"
    mv_expect_http update "functional check: allocate key in datastore mode after update" 200 "${code}" "cloud/update-allocate-id-update.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady FirestoreDatabase "${DB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
# Background heartbeat so interactive/CLI runners don't time out during long GCP LRO waits.
( while kill -0 $$ 2>/dev/null; do sleep 30; echo "[$(date -u +%Y-%m-%dT%H:%M:%SZ)] [INFO] delete: waiting for database deletion operation..." >&2; done ) &
DELETE_HEARTBEAT_PID=$!

mv_delete delete FirestoreDatabase "${DB_K8S}" 900
kill "${DELETE_HEARTBEAT_PID}" 2>/dev/null || true
wait "${DELETE_HEARTBEAT_PID}" 2>/dev/null || true

mv_wait_http delete db-gone "${DB_URL}" 404

# Cloud Audit Logs check: CreateDatabase, UpdateDatabase, DeleteDatabase (and SetTagBindings if tags configured)
if [[ -n "${WANT_TAGS}" && "${WANT_TAGS}" != "null" ]]; then
  mv_expect_audit delete audit-db "databases/${DB_ID}" \
    "CreateDatabase,SetTagBindings,UpdateDatabase,DeleteDatabase"
else
  mv_expect_audit delete audit-db "databases/${DB_ID}" \
    "CreateDatabase,UpdateDatabase,DeleteDatabase"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${EXPECTED_TYPE}" == "FIRESTORE_NATIVE" ]]; then
    code="$(mv_rest delete doc-after-delete GET "${DOC_URL}")"
    mv_expect_http delete "functional check: document GET on deleted database returns 404" 404 "${code}" "cloud/delete-doc-after-delete.json"
  elif [[ "${EXPECTED_TYPE}" == "DATASTORE_MODE" ]]; then
    code="$(mv_rest delete allocate-after-delete POST "https://datastore.googleapis.com/v1/projects/${GCP_PROJECT_ID}:allocateIds" '{"keys":[{"partitionId":{"databaseId":"'"${DB_ID}"'"},"path":[{"kind":"KccValidation"}]}]}')"
    mv_expect_http delete "functional check: allocateIds on deleted database returns 404" 404 "${code}" "cloud/delete-allocate-after-delete.json"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  if [[ -n "${IAMPOLICYMEMBER_K8S}" ]]; then
    mv_delete teardown IAMPolicyMember "${IAMPOLICYMEMBER_K8S}" 300
  fi
  if [[ -n "${CRYPTOKEY_K8S}" ]]; then
    [[ -n "${CRYPTOKEY_URL}" ]] && mv_rest teardown destroy-crypto-key-version POST "${CRYPTOKEY_URL}/cryptoKeyVersions/1:destroy" >/dev/null 2>&1 || true
    mv_delete teardown KMSCryptoKey "${CRYPTOKEY_K8S}" 300
  fi
  if [[ -n "${KEYRING_K8S}" ]]; then
    mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
