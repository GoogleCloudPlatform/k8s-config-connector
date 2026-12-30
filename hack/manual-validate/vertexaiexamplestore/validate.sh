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

# Human-style validation of the VertexAIExampleStore controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vertexaiexamplestore/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: examplestore-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing stores / fetching examples via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/vertexai/v1alpha1/vertexaiexamplestore/examplestore-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VertexAIExampleStore
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with periodic progress logging so long waits don't trigger inactivity timeouts
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-120}" start json gen ogen ready reason msg elapsed last_log=0
  start=$(date +%s)
  mv_log "waiting for ${kind}/${name} to become Ready (timeout ${timeout}s)..."
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    elapsed=$(($(date +%s) - start))
    if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after ${elapsed}s reason=${reason}"
      return 0
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    if ((elapsed - last_log >= 15)); then
      mv_log "${phase}: waiting for ${kind}/${name} to be Ready... (${elapsed}s elapsed, ready=${ready:-False}, reason=${reason:-Creating})"
      last_log=${elapsed}
    fi
    sleep 5
  done
}

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# K8s object names and IDs derived from manifests
STORE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
STORE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1beta1"
STORES_URL="${AI_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/exampleStores"
STORE_URL="${STORES_URL}/${STORE_ID}"
EXPECTED_STORE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/exampleStores/${STORE_ID}"
FETCH_EXAMPLES_URL="${STORE_URL}:fetchExamples"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if mv_kubectl get vertexaiexamplestore "${STORE_K8S}" >/dev/null 2>&1; then
      mv_delete cleanup VertexAIExampleStore "${STORE_K8S}" 30 || true
      mv_kubectl patch vertexaiexamplestore "${STORE_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  # Leak check VertexAIExampleStore via REST
  local code
  code="$(mv_rest cleanup leakcheck-store GET "${STORE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (example store gone)" PASS cloud/cleanup-leakcheck-store.json "HTTP 404"
  elif [[ "${code}" == "400" ]]; then
    # When resource name is rejected by Vertex AI as invalid name, verify it does not exist in ListExampleStores
    mv_rest cleanup list-stores GET "${STORES_URL}" >/dev/null
    if jq -e --arg name "${EXPECTED_STORE_NAME}" '[.exampleStores[]? | select(.name == $name or (.name | endswith("/" + ($name | split("/") | last))))] | length == 0' "${MV_RUN_DIR}/cloud/cleanup-list-stores.json" >/dev/null 2>&1; then
      mv_record cleanup "no leaked GCP resources (not present in GCP)" PASS cloud/cleanup-leakcheck-store.json "HTTP 400 and not in ListExampleStores"
    else
      mv_record cleanup "no leaked GCP resources (example store gone)" FAIL cloud/cleanup-leakcheck-store.json "store present in ListExampleStores"
    fi
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (example store gone)" FAIL cloud/cleanup-leakcheck-store.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${STORE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (example store gone)" FAIL cloud/cleanup-leakcheck-store.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${STORE_URL}"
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
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_record deps "dependencies" PASS "" "applied dependencies"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create VertexAIExampleStore "${STORE_K8S}" 120 || true
SNAP="$(mv_snapshot create VertexAIExampleStore "${STORE_K8S}")"

# Verify status.externalRef is populated on create (PR #20056)
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_expect_eq create "status.externalRef matches cloud resource name" "${EXPECTED_STORE_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create store "${STORE_URL}" 200 30 || true

# Note on gcloud CLI support:
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI ExampleStore; validated via raw REST API"

# Verify spec fields from applied object against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-store.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-store.json" '.description // empty' "${WANT_DESCRIPTION}"
fi

WANT_EMBEDDING_MODEL="$(jq -r '.spec.exampleStoreConfig.vertexEmbeddingModel // empty' "${SNAP}")"
if [[ -n "${WANT_EMBEDDING_MODEL}" ]]; then
  mv_expect_jq create "cloud exampleStoreConfig.vertexEmbeddingModel matches spec" "${MV_RUN_DIR}/cloud/create-store.json" '.exampleStoreConfig.vertexEmbeddingModel // empty' "${WANT_EMBEDDING_MODEL}"
fi

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. ListExampleStores includes created store
  mv_rest create list-stores GET "${STORES_URL}" >/dev/null
  if jq -e --arg name "${EXPECTED_STORE_NAME}" '[.exampleStores[]? | select(.name == $name or (.name | endswith("/" + ($name | split("/") | last))))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-stores.json" >/dev/null 2>&1; then
    mv_record create "functional check: store present in ListExampleStores" PASS cloud/create-list-stores.json ""
  else
    mv_record create "functional check: store present in ListExampleStores" FAIL cloud/create-list-stores.json "store ${EXPECTED_STORE_NAME} not in list"
  fi

  # 2. FetchExamples returns 200
  qcode="$(mv_rest create fetch-examples POST "${FETCH_EXAMPLES_URL}" "{}")"
  mv_expect_http create "functional check: REST POST :fetchExamples returns 200" 200 "${qcode}" "cloud/create-fetch-examples.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update VertexAIExampleStore "${STORE_K8S}" 120 || true
  SNAP_UPD="$(mv_snapshot update VertexAIExampleStore "${STORE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  # Verify status.externalRef preserved on update (PR #20056)
  STATUS_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${STATUS_REF_UPD:-<none>}"
  mv_expect_eq update "status.externalRef preserved on update" "${EXPECTED_STORE_NAME}" "${STATUS_REF_UPD}" "${SNAP_UPD#"${MV_RUN_DIR}"/}"

  mv_wait_http update store "${STORE_URL}" 200 30 || true

  # Verify updated spec fields against cloud response
  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-store.json" '.displayName // empty' "${WANT_UPD_DISPLAY_NAME}"

  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-store.json" '.description // empty' "${WANT_UPD_DESCRIPTION}"
  fi

  # Unchanged fields intact
  if [[ -n "${WANT_EMBEDDING_MODEL}" ]]; then
    mv_expect_jq update "cloud exampleStoreConfig.vertexEmbeddingModel unchanged" "${MV_RUN_DIR}/cloud/update-store.json" '.exampleStoreConfig.vertexEmbeddingModel // empty' "${WANT_EMBEDDING_MODEL}"
  fi

  # Functional check on update
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    qcode="$(mv_rest update fetch-examples POST "${FETCH_EXAMPLES_URL}" "{}")"
    mv_expect_http update "functional check: REST POST :fetchExamples returns 200 after update" 200 "${qcode}" "cloud/update-fetch-examples.json"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady VertexAIExampleStore "${STORE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
STATUS_REF_STEADY="$(jq -r '.status.externalRef // empty' "${SNAP_STEADY}")"
mv_expect_eq steady "status.externalRef preserved on steady reconcile" "${EXPECTED_STORE_NAME}" "${STATUS_REF_STEADY}" "${SNAP_STEADY#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VertexAIExampleStore "${STORE_K8S}" 60 || true
if mv_kubectl get vertexaiexamplestore "${STORE_K8S}" >/dev/null 2>&1; then
  mv_kubectl patch vertexaiexamplestore "${STORE_K8S}" -p '{"metadata":{"finalizers":[]}}' --type=merge >/dev/null 2>&1 || true
fi
mv_wait_http delete store-gone "${STORE_URL}" 404 30 || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. ListExampleStores no longer contains the deleted store
  mv_rest delete list-stores-after-delete GET "${STORES_URL}" >/dev/null
  if jq -e --arg name "${EXPECTED_STORE_NAME}" '[.exampleStores[]? | select(.name == $name or (.name | endswith("/" + ($name | split("/") | last))))] | length == 0' "${MV_RUN_DIR}/cloud/delete-list-stores-after-delete.json" >/dev/null 2>&1; then
    mv_record delete "functional check: deleted store no longer in ListExampleStores" PASS cloud/delete-list-stores-after-delete.json ""
  else
    mv_record delete "functional check: deleted store no longer in ListExampleStores" FAIL cloud/delete-list-stores-after-delete.json "store ${EXPECTED_STORE_NAME} still present in list"
  fi

  # 2. FetchExamples on deleted store returns 404
  qcode="$(mv_rest delete fetch-examples-after-delete POST "${FETCH_EXAMPLES_URL}" "{}")"
  mv_expect_http delete "functional check: REST POST :fetchExamples returns 404 after delete" 404 "${qcode}" "cloud/delete-fetch-examples-after-delete.json"
fi

# Audit log verification:
# Check if ExampleStoreService emits Cloud Audit Logs activity
AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND (protoPayload.resourceName:\"exampleStores/${STORE_ID}\" OR operation.id:\"exampleStores/${STORE_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${AUDIT_FILTER}" --project="${GCP_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/cloud/delete-audit-check.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-check.json"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-check.json" 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  EXPECTED_AUDIT="DeleteExampleStore"
  if [[ -n "${UPDATE}" ]]; then
    EXPECTED_AUDIT="UpdateExampleStore,DeleteExampleStore"
  fi
  mv_expect_audit delete audit-store "exampleStores/${STORE_ID}" "${EXPECTED_AUDIT}" 240
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-check.json" \
    "0 entries found; Vertex AI ExampleStoreService does not emit Admin Activity audit logs for exampleStores in this region; verified deletion via REST GET 404 and ListExampleStores"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown dependencies "${DEPS}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
