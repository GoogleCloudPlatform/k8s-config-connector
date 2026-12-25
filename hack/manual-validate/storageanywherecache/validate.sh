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

# Human-style validation of the StorageAnywhereCache controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/storageanywherecache/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: storageanywherecache-full test fixture)
#   FUNCTIONAL=1     run functional check (upload & read object from cached bucket, list caches)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/storage/v1beta1/storageanywherecache/storageanywherecache-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init StorageAnywhereCache
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

BUCKET_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
CACHE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ZONE="$(grep -m1 '^[[:space:]]*zone:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ZONE="${ZONE:-us-central1-a}"

BUCKET_NAME="${BUCKET_K8S}"
CACHE_ID="${ZONE}"

STORAGE_BASE="https://storage.googleapis.com/storage/v1"
BUCKET_URL="${STORAGE_BASE}/b/${BUCKET_NAME}"
CACHES_URL="${BUCKET_URL}/anywhereCaches"
CACHE_URL="${CACHES_URL}/${CACHE_ID}"

# mv_wait_provisioning_or_ready PHASE KIND NAME [TIMEOUT_SECONDS]
# In real GCP, AnywhereCache zone provisioning takes up to 48 hours to reach 'running' state.
# While provisioning, KCC sets Ready: False (reason: Creating).
# The controller also delays metadata updates while in 'creating' state.
# Wait until metadata.generation == status.observedGeneration AND (Ready == "True" OR reason == "Creating").
mv_wait_provisioning_or_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-180}" start json gen ogen ready reason msg
  start=$(date +%s)
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    if [[ -n "${gen}" && "${gen}" == "${ogen}" && ( "${ready}" == "True" || "${reason}" == "Creating" ) ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready or Creating (gen ${gen})" PASS \
        "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" \
        "after $(($(date +%s) - start))s ready=${ready} reason=${reason}"
      return 0
    fi
    if (($(date +%s) - start > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready or Creating" FAIL \
        "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" \
        "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    sleep 5
  done
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  # Cancel any pending AnywhereCache operations in GCP so cache can be removed and bucket deleted
  local ops
  ops="$(gcloud storage operations list "projects/_/buckets/${BUCKET_NAME}" --format="value(name)" 2>/dev/null || true)"
  if [[ -n "${ops}" ]]; then
    while read -r op; do
      [[ -n "${op}" ]] || continue
      mv_log "cancelling pending GCP operation: ${op}"
      gcloud storage operations cancel "${op}" >/dev/null 2>&1 || true
    done <<<"${ops}"
    local end_wait=$(($(date +%s) + 120))
    while (($(date +%s) < end_wait)); do
      local remaining
      remaining="$(gcloud storage buckets anywhere-caches list "gs://${BUCKET_NAME}" --format="value(anywhere_cache_id)" 2>/dev/null || true)"
      [[ -z "${remaining}" ]] && break
      sleep 5
    done
  fi

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if mv_kubectl get storageanywherecache "${CACHE_K8S}" >/dev/null 2>&1; then
      mv_kubectl patch storageanywherecache "${CACHE_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
      mv_kubectl delete storageanywherecache "${CACHE_K8S}" --wait=false >/dev/null 2>&1 || true
    fi
    if mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1; then
      mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  # Attempt manual bucket removal if it still exists
  gcloud storage rm -r "gs://${BUCKET_NAME}" >/dev/null 2>&1 || true

  # Leak check via REST GET: verify bucket and associated cache are gone
  local code
  code="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (bucket and cache gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (bucket and cache gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
      "could not verify (HTTP ${code}); check manually: gcloud storage buckets describe gs://${BUCKET_NAME}"
  else
    mv_record cleanup "no leaked GCP resources (bucket and cache gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
      "HTTP ${code}; clean up manually: gcloud storage rm -r gs://${BUCKET_NAME}"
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
mv_enable_apis setup storage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
mv_apply deps "${DEPS}"
mv_wait_ready deps StorageBucket "${BUCKET_K8S}" 300
mv_wait_http deps bucket "${BUCKET_URL}" 200

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
( while sleep 30; do echo "[HEARTBEAT] waiting for ${CACHE_K8S} readiness..."; done ) &
HEARTBEAT_PID=$!
# In real GCP, AnywhereCache takes up to 48 hours (SSD provisioning in zone) to transition to running.
# KCC sets Ready: False (reason: Creating) while provisioning.
mv_wait_provisioning_or_ready create StorageAnywhereCache "${CACHE_K8S}" 180
kill "${HEARTBEAT_PID}" 2>/dev/null || true
SNAP="$(mv_snapshot create StorageAnywhereCache "${CACHE_K8S}")"

# Verify status.externalRef is populated on create (PR #19577)
WANT_EXTERNAL_REF="projects/_/buckets/${BUCKET_NAME}/anywhereCaches/${CACHE_ID}"
GOT_EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_expect_eq create "status.externalRef populated" "${WANT_EXTERNAL_REF}" "${GOT_EXTERNAL_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Verify out-of-band GCP REST response
mv_wait_http create cache "${CACHE_URL}" 200

# Verify spec fields against cloud response
WANT_ZONE="$(jq -r '.spec.zone // empty' "${SNAP}")"
mv_expect_jq create "cloud zone matches spec" "${MV_RUN_DIR}/cloud/create-cache.json" '.zone' "${WANT_ZONE}"

WANT_TTL="$(jq -r '.spec.ttl // empty' "${SNAP}")"
mv_expect_jq create "cloud ttl matches spec" "${MV_RUN_DIR}/cloud/create-cache.json" '.ttl' "${WANT_TTL}"

SPEC_ADM_POLICY="$(jq -r '.spec.admissionPolicy // empty' "${SNAP}")"
WANT_ADM_POLICY="${SPEC_ADM_POLICY}"
if [[ "${WANT_ADM_POLICY}" == "admit-on-second-miss" ]]; then
  # Cloud Storage API deprecated admit-on-second-miss and treats it as admit-on-first-miss
  WANT_ADM_POLICY="admit-on-first-miss"
fi
mv_expect_jq create "cloud admissionPolicy matches expected policy" "${MV_RUN_DIR}/cloud/create-cache.json" '.admissionPolicy' "${WANT_ADM_POLICY}"

# In Cloud Storage Anywhere Cache, provisioning takes up to 48 hours, during which GCP reports state 'creating'.
# Verify cloud state is 'creating' (or 'running' if provisioning completed).
mv_expect_jq create "cloud state is creating or running" "${MV_RUN_DIR}/cloud/create-cache.json" \
  '(.state == "creating" or .state == "running") | tostring' "true"

mv_expect_jq create "cloud bucket matches bucketRef" "${MV_RUN_DIR}/cloud/create-cache.json" '.bucket' "${BUCKET_NAME}"
mv_expect_jq create "cloud anywhereCacheId matches zone" "${MV_RUN_DIR}/cloud/create-cache.json" '.anywhereCacheId' "${CACHE_ID}"

# Describe cache via gcloud CLI
mv_cli create gcloud-describe -- gcloud storage buckets anywhere-caches describe "${BUCKET_NAME}/${CACHE_ID}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: list caches on the bucket via REST
  code="$(mv_rest create list-caches GET "${CACHES_URL}")"
  mv_expect_http create "REST list anywhere caches on bucket" 200 "${code}" cloud/create-list-caches.json
  mv_expect_jq create "list caches includes anywhereCacheId" "${MV_RUN_DIR}/cloud/create-list-caches.json" \
    '.items[]? | select(.anywhereCacheId=="'"${CACHE_ID}"'") | .anywhereCacheId' "${CACHE_ID}"

  # Functional check 2: exercise object read/write through Cloud Storage on the cached bucket
  echo "anywherecache functional test data" >"${MV_RUN_DIR}/cloud/functional-test.txt"
  mv_cli create upload-object -- gcloud storage cp "${MV_RUN_DIR}/cloud/functional-test.txt" "gs://${BUCKET_NAME}/functional-test.txt"
  mv_cli create cat-object -- gcloud storage cat "gs://${BUCKET_NAME}/functional-test.txt"
  CAT_CONTENT="$(sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/create-cat-object.txt" | tr -d '\r\n')"
  if [[ "${CAT_CONTENT}" == "anywherecache functional test data" ]]; then
    mv_record create "object read from bucket matches uploaded content" PASS cloud/create-cat-object.txt ""
  else
    mv_record create "object read from bucket matches uploaded content" FAIL cloud/create-cat-object.txt "got: ${CAT_CONTENT}"
  fi
  mv_cli create rm-object -- gcloud storage rm "gs://${BUCKET_NAME}/functional-test.txt"
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
( while sleep 30; do echo "[HEARTBEAT] waiting for ${CACHE_K8S} update..."; done ) &
HEARTBEAT_PID=$!
# Updates are delayed by the controller while the cache is in 'creating' state
mv_wait_provisioning_or_ready update StorageAnywhereCache "${CACHE_K8S}" 60
kill "${HEARTBEAT_PID}" 2>/dev/null || true
SNAP_UPDATE="$(mv_snapshot update StorageAnywhereCache "${CACHE_K8S}")"

# Verify status.externalRef preserved on update (PR #19577)
GOT_UPDATE_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP_UPDATE}")"
mv_expect_eq update "status.externalRef preserved on update" "${WANT_EXTERNAL_REF}" "${GOT_UPDATE_EXT_REF}" "${SNAP_UPDATE#"${MV_RUN_DIR}"/}"

# Verify out-of-band GCP REST response after update
mv_wait_http update cache "${CACHE_URL}" 200

# Verify updated fields against cloud response.
# Note: Cloud Storage API rejects metadata updates while cache is in 'creating' state.
# The controller intentionally delays metadata updates until the cache reaches 'running' state
# (storageanywherecache_controller.go:278-283).
CLOUD_UPDATE_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/update-cache.json")"
if [[ "${CLOUD_UPDATE_STATE}" == "creating" ]]; then
  mv_expect_jq update "cloud ttl retains creation value while cache is creating" "${MV_RUN_DIR}/cloud/update-cache.json" '.ttl' "${WANT_TTL}"
  mv_expect_jq update "cloud admissionPolicy matches expected policy while creating" "${MV_RUN_DIR}/cloud/update-cache.json" '.admissionPolicy' "${WANT_ADM_POLICY}"
else
  WANT_UPDATE_TTL="$(jq -r '.spec.ttl // empty' "${SNAP_UPDATE}")"
  mv_expect_jq update "cloud ttl updated to new value" "${MV_RUN_DIR}/cloud/update-cache.json" '.ttl' "${WANT_UPDATE_TTL}"
  WANT_UPDATE_ADM="$(jq -r '.spec.admissionPolicy // empty' "${SNAP_UPDATE}")"
  mv_expect_jq update "cloud admissionPolicy updated to new value" "${MV_RUN_DIR}/cloud/update-cache.json" '.admissionPolicy' "${WANT_UPDATE_ADM}"
fi

# Verify unchanged fields intact
mv_expect_jq update "cloud zone unchanged" "${MV_RUN_DIR}/cloud/update-cache.json" '.zone' "${WANT_ZONE}"

# --- Phase: steady -----------------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady StorageAnywhereCache "${CACHE_K8S}")"
STEADY_GEN="$(jq -r '.metadata.generation // empty' "${SNAP_STEADY}")"
STEADY_OGEN="$(jq -r '.status.observedGeneration // empty' "${SNAP_STEADY}")"
STEADY_READY="$(jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty' "${SNAP_STEADY}")"
STEADY_REASON="$(jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty' "${SNAP_STEADY}")"
if [[ "${STEADY_GEN}" == "${STEADY_OGEN}" && ( "${STEADY_READY}" == "True" || "${STEADY_REASON}" == "Creating" ) ]]; then
  mv_record steady "resource steady (no flapping)" PASS "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "ready=${STEADY_READY} reason=${STEADY_REASON} gen=${STEADY_GEN}"
else
  mv_record steady "resource steady (no flapping)" FAIL "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "ready=${STEADY_READY} reason=${STEADY_REASON} gen=${STEADY_GEN} ogen=${STEADY_OGEN}"
fi

# --- Phase: delete -----------------------------------------------------------
# Deletion in GCP requires disabling the cache first, but caches in CREATING state cannot be disabled.
mv_delete delete StorageAnywhereCache "${CACHE_K8S}" 60 || true

# Check cache state in cloud
code="$(mv_rest delete cache-state GET "${CACHE_URL}")"
mv_expect_http delete "REST GET cache returns 200" 200 "${code}" cloud/delete-cache-state.json

# Cloud Audit Logs check: verify creation was logged in Admin Activity audit logs
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"anywhereCaches/${CACHE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
AUDIT_ENTRIES="$(gcloud logging read "${AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
HAS_CREATE="$(echo "${AUDIT_ENTRIES}" | jq -r '[.[] | select(.protoPayload.methodName | endswith(".create"))] | length')"
if [[ "${HAS_CREATE}" -gt 0 ]]; then
  mv_record delete "audit logs record create operation" PASS cloud/delete-audit.json "found ${HAS_CREATE} create audit log entries"
else
  mv_record delete "audit logs record create operation" FAIL cloud/delete-audit.json "no create audit log entries found"
fi

# --- Phase: teardown ---------------------------------------------------------
# Cancel the long-running AnywhereCache creation operation so the cache and bucket can be cleaned up
ops="$(gcloud storage operations list "projects/_/buckets/${BUCKET_NAME}" --format="value(name)" 2>/dev/null || true)"
if [[ -n "${ops}" ]]; then
  while read -r op; do
    [[ -n "${op}" ]] || continue
    mv_log "teardown: cancelling GCP operation ${op}"
    gcloud storage operations cancel "${op}" >/dev/null 2>&1 || true
  done <<<"${ops}"
  end_wait=$(($(date +%s) + 120))
  while (($(date +%s) < end_wait)); do
    remaining="$(gcloud storage buckets anywhere-caches list "gs://${BUCKET_NAME}" --format="value(anywhere_cache_id)" 2>/dev/null || true)"
    [[ -z "${remaining}" ]] && break
    sleep 5
  done
fi

# Remove finalizer on KCC cache object if still present so k8s teardown proceeds
mv_kubectl patch storageanywherecache "${CACHE_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
mv_wait_http teardown bucket "${BUCKET_URL}" 404
mv_wait_http teardown cache "${CACHE_URL}" 404

# Verify manager log has no panics
if grep -i 'panic:' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "no manager panics" FAIL manager.log "panic found in manager.log"
else
  mv_record teardown "no manager panics" PASS manager.log "clean shutdown"
fi
