#!/usr/bin/env bash
# Copyright 2026 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck disable=SC1091
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datacatalog/v1alpha1/datacatalogentry/datacatalogentry-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init DataCatalogEntry
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with periodic progress logging to prevent tool inactivity timeouts
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-120}" start json gen ogen ready reason msg elapsed
  start=$(date +%s)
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
    if ((elapsed % 15 == 0 && elapsed > 0)); then
      mv_log "waiting for ${kind}/${name} (elapsed ${elapsed}s, ready=${ready:-unknown}, gen=${gen:-unknown}, ogen=${ogen:-unknown}, reason=${reason:-none})..."
    fi
    sleep 5
  done
}

# Resource identifiers derived from fixture
EG_K8S="datacatalogentrygroup-minimal-${MV_UNIQUE_ID}"
ENTRY_K8S="datacatalogentry-minimal-${MV_UNIQUE_ID}"
EG_ID="dceg_${MV_UNIQUE_ID}"
ENTRY_ID="dce_${MV_UNIQUE_ID}"
LOCATION="us-central1"
EG_DISPLAY_NAME="Initial Minimal Entry Group"

# Cloud URLs
BASE_URL="https://datacatalog.googleapis.com/v1"
EG_URL="${BASE_URL}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${EG_ID}"
ENTRY_URL="${EG_URL}/entries/${ENTRY_ID}"
FULL_ENTRY_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${EG_ID}/entries/${ENTRY_ID}"
LOOKUP_URL="${BASE_URL}/entries:lookup?linkedResource=%2F%2Fdatacatalog.googleapis.com%2F${FULL_ENTRY_NAME}"

# Helper to wait for a resource to be deleted when GCP returns 403 or 404.
# Data Catalog returns 403 Forbidden ("No permission to get ... or it does not exist")
# or 404 when resources are not found.
mv_wait_http_gone() {
  local phase="$1" label="$2" url="$3" timeout="${4:-60}" start code elapsed
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${url}")"
    [[ "${code}" == "403" || "${code}" == "404" ]] && break
    elapsed=$(($(date +%s) - start))
    ((elapsed > timeout)) && break
    if ((elapsed % 15 == 0 && elapsed > 0)); then
      mv_log "waiting for ${label} to be gone (elapsed ${elapsed}s, code=${code})..."
    fi
    sleep 5
  done
  if [[ "${code}" == "403" || "${code}" == "404" ]]; then
    mv_record "${phase}" "REST GET ${label} returns 403 or 404" PASS "cloud/${phase}-${label}.json" "HTTP ${code}"
  else
    mv_record "${phase}" "REST GET ${label} returns 403 or 404" FAIL "cloud/${phase}-${label}.json" "want 403 or 404, got ${code}"
  fi
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get datacatalogentry "${ENTRY_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogEntry "${ENTRY_K8S}" 120
    mv_kubectl get datacatalogentrygroup "${EG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogEntryGroup "${EG_K8S}" 120
  fi
  local code
  code="$(mv_rest cleanup leakcheck-entrygroup GET "${EG_URL}")"
  if [[ "${code}" == "404" || "${code}" == "403" ]]; then
    mv_record cleanup "no leaked GCP resources (entry group gone)" PASS cloud/cleanup-leakcheck-entrygroup.json "HTTP ${code}"
  elif [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (entry group gone)" FAIL cloud/cleanup-leakcheck-entrygroup.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer ...' ${EG_URL}"
  else
    mv_record cleanup "no leaked GCP resources (entry group gone)" FAIL cloud/cleanup-leakcheck-entrygroup.json \
      "could not verify (HTTP ${code})"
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
# Setup
# ---------------------------------------------------------------------------
mv_enable_apis setup datacatalog.googleapis.com logging.googleapis.com
mv_up

# Ensure errexit does not abort testing of subsequent phases on expected controller/GCP failures
set +e

# --- Phase: dependencies -----------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}" || true
mv_wait_ready deps DataCatalogEntryGroup "${EG_K8S}" 120 || true
mv_wait_http deps entrygroup "${EG_URL}" 200 30
mv_expect_jq deps "cloud entryGroup displayName matches spec" "${MV_RUN_DIR}/cloud/deps-entrygroup.json" '.displayName' "${EG_DISPLAY_NAME}"
mv_expect_jq deps "cloud entryGroup name matches expected" "${MV_RUN_DIR}/cloud/deps-entrygroup.json" '.name' "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${EG_ID}"

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}" || true
mv_wait_ready create DataCatalogEntry "${ENTRY_K8S}" 120 || true
SNAP="$(mv_snapshot create DataCatalogEntry "${ENTRY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "status.externalRef populated" "${SNAP}" '.status.externalRef' "${FULL_ENTRY_NAME}"

WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_PATTERNS="$(jq -r '[.spec.gcsFilesetSpec.filePatterns[]?] | sort | join(",")' "${SNAP}")"

mv_wait_http create entry "${ENTRY_URL}" 200 30
mv_expect_jq create "cloud entry type matches spec" "${MV_RUN_DIR}/cloud/create-entry.json" '.type' "${WANT_TYPE}"
GOT_PATTERNS="$(jq -r '[.gcsFilesetSpec.filePatterns[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-entry.json" 2>/dev/null || true)"
mv_expect_eq create "cloud entry filePatterns match spec" "${WANT_PATTERNS}" "${GOT_PATTERNS}" cloud/create-entry.json
mv_expect_jq create "cloud entry name matches expected" "${MV_RUN_DIR}/cloud/create-entry.json" '.name' "${FULL_ENTRY_NAME}"

# CLI check: no gcloud CLI surface for datacatalog entries (only taxonomies are supported in gcloud)
mv_record create "gcloud CLI surface" INFO "cloud/create-entry.json" "no gcloud CLI command for datacatalog entries; REST GET used out of band"

# Functional check: lookup entry via entries:lookup
code="$(mv_rest create entry-lookup GET "${LOOKUP_URL}")"
mv_expect_http create "REST entries:lookup responds 200" 200 "${code}" cloud/create-entry-lookup.json
mv_expect_jq create "functional lookup returns entry name" "${MV_RUN_DIR}/cloud/create-entry-lookup.json" '.name' "${FULL_ENTRY_NAME}"

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}" || true
sleep 2
mv_wait_ready update DataCatalogEntry "${ENTRY_K8S}" 120 || true
SNAP="$(mv_snapshot update DataCatalogEntry "${ENTRY_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
mv_expect_jq update "status.externalRef still populated after update" "${SNAP}" '.status.externalRef' "${FULL_ENTRY_NAME}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
mv_wait_http update entry "${ENTRY_URL}" 200 30
mv_expect_jq update "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/update-entry.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq update "cloud type unchanged after update" "${MV_RUN_DIR}/cloud/update-entry.json" '.type' "${WANT_TYPE}"
GOT_PATTERNS="$(jq -r '[.gcsFilesetSpec.filePatterns[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-entry.json" 2>/dev/null || true)"
mv_expect_eq update "cloud filePatterns unchanged after update" "${WANT_PATTERNS}" "${GOT_PATTERNS}" cloud/update-entry.json

# Functional check on update: entries:lookup reflects updated displayName
code="$(mv_rest update entry-lookup GET "${LOOKUP_URL}")"
mv_expect_http update "REST entries:lookup responds 200" 200 "${code}" cloud/update-entry-lookup.json
mv_expect_jq update "functional lookup returns updated displayName" "${MV_RUN_DIR}/cloud/update-entry-lookup.json" '.displayName' "${WANT_DISPLAY_NAME}"

# --- Phase: steady -----------------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady DataCatalogEntry "${ENTRY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status // "") + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataCatalogEntry "${ENTRY_K8S}" 120 || true
mv_wait_http_gone delete entry-gone "${ENTRY_URL}" 30
mv_expect_audit delete audit-entry "entries/${ENTRY_ID}" "CreateEntry,UpdateEntry,DeleteEntry" 30

# Functional check on delete: lookup entry should now return 403 or 404
code="$(mv_rest delete entry-lookup GET "${LOOKUP_URL}")"
if [[ "${code}" == "403" || "${code}" == "404" ]]; then
  mv_record delete "functional check: entries:lookup returns 403 or 404" PASS cloud/delete-entry-lookup.json "HTTP ${code}"
else
  mv_record delete "functional check: entries:lookup returns 403 or 404" FAIL cloud/delete-entry-lookup.json "want 403 or 404, got ${code}"
fi

# --- Phase: teardown ---------------------------------------------------------
mv_delete teardown DataCatalogEntryGroup "${EG_K8S}" 120 || true
mv_wait_http_gone teardown entrygroup-gone "${EG_URL}" 30

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
