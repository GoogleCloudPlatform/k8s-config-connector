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

# Human-style validation of the DataCatalogEntryGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/datacatalogentrygroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/datacatalog/v1alpha1/datacatalogentrygroup/datacatalogentrygroup-minimal)
#   FUNCTIONAL=1     run functional check (getIamPolicy on entry group via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datacatalog/v1alpha1/datacatalogentrygroup/datacatalogentrygroup-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataCatalogEntryGroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with 15s heartbeat to prevent tool timeouts on silence
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-180}" start json gen ogen ready reason msg elapsed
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
    if (((elapsed % 15) == 0)); then
      mv_log "waiting for ${kind}/${name} Ready (${elapsed}s/${timeout}s) status=${ready} reason=${reason}"
    fi
    sleep 3
  done
}

# Helper to wait for a resource to be deleted when GCP returns 403 or 404.
# Data Catalog returns HTTP 403 PERMISSION_DENIED ("or it does not exist") on non-existent/deleted entryGroups.
mv_wait_http_gone() {
  local phase="$1" label="$2" url="$3" timeout="${4:-60}" start code
  start=$(date +%s)
  while :; do
    code="$(mv_rest "${phase}" "${label}" GET "${url}")"
    [[ "${code}" == "403" || "${code}" == "404" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 5
  done
  if [[ "${code}" == "403" || "${code}" == "404" ]]; then
    mv_record "${phase}" "REST GET ${label} returns 403 or 404" PASS "cloud/${phase}-${label}.json" "HTTP ${code}"
  else
    mv_record "${phase}" "REST GET ${label} returns 403 or 404" FAIL "cloud/${phase}-${label}.json" "want 403 or 404, got ${code}"
  fi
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

LOCATION="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataCatalogEntryGroup"]; print(docs[0].get("spec", {}).get("location") or "us-central1")' "${CREATE}")"
ENTRYGROUP_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataCatalogEntryGroup"]; print(docs[0]["metadata"]["name"])' "${CREATE}")"
ENTRYGROUP_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataCatalogEntryGroup"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${CREATE}")"

DC_BASE="https://datacatalog.googleapis.com/v1"
PARENT_URL="${DC_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ENTRYGROUP_URL="${PARENT_URL}/entryGroups/${ENTRYGROUP_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get datacatalogentrygroup "${ENTRYGROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogEntryGroup "${ENTRYGROUP_K8S}" 180
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-entrygroup GET "${ENTRYGROUP_URL}")"
  if [[ "${code}" == "404" || "${code}" == "403" ]]; then
    mv_record cleanup "no leaked GCP resources (entryGroup gone)" PASS cloud/cleanup-leakcheck-entrygroup.json "HTTP ${code}"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (entryGroup gone)" FAIL cloud/cleanup-leakcheck-entrygroup.json \
      "could not verify (HTTP ${code}); check manually: curl ${ENTRYGROUP_URL}"
  else
    mv_record cleanup "no leaked GCP resources (entryGroup gone)" FAIL cloud/cleanup-leakcheck-entrygroup.json \
      "HTTP ${code}; clean up manually: DELETE ${ENTRYGROUP_URL}"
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
mv_enable_apis setup datacatalog.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataCatalogEntryGroup "${ENTRYGROUP_K8S}" 120 || true
mv_wait_http create entrygroup "${ENTRYGROUP_URL}" 200 60 || true

SNAP="$(mv_snapshot create DataCatalogEntryGroup "${ENTRYGROUP_K8S}")"

# Verify all spec fields compared to out-of-band cloud response
mv_expect_jq create "cloud entryGroup name matches resourceID and parent" \
  "${MV_RUN_DIR}/cloud/create-entrygroup.json" \
  '(.name == "projects/'"${GCP_PROJECT_ID}"'/locations/'"${LOCATION}"'/entryGroups/'"${ENTRYGROUP_ID}"'") | tostring' "true"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-entrygroup.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-entrygroup.json" '.description // empty' "${WANT_DESC}"
fi

mv_expect_jq create "status.externalRef matches resource ID" "${SNAP}" \
  '(.status.externalRef == "projects/'"${GCP_PROJECT_ID}"'/locations/'"${LOCATION}"'/entryGroups/'"${ENTRYGROUP_ID}"'") | tostring' "true"

# Out-of-band describe: note that gcloud data-catalog entry-groups command was removed in Google Cloud SDK in favor of dataplex.
mv_cli create gcloud-data-catalog -- gcloud data-catalog entry-groups describe "${ENTRYGROUP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" || true
mv_record create "gcloud data-catalog entry-groups describe (removed by SDK in favor of dataplex; REST used as canonical out-of-band check)" INFO cloud/create-gcloud-data-catalog.txt "command removed in SDK"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE="$(mv_rest create entrygroup-getiampolicy POST "${ENTRYGROUP_URL}:getIamPolicy" '{}')"
  mv_expect_http create "REST getIamPolicy on entryGroup succeeds" 200 "${CODE}" "cloud/create-entrygroup-getiampolicy.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataCatalogEntryGroup "${ENTRYGROUP_K8S}" 120 || true
  SNAP="$(mv_snapshot update DataCatalogEntryGroup "${ENTRYGROUP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update entrygroup "${ENTRYGROUP_URL}" 200 60 || true

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-entrygroup.json" '.displayName // empty' "${WANT_UPDATED_DISPLAY_NAME}"
  fi

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-entrygroup.json" '.description // empty' "${WANT_UPDATED_DESC}"
  fi

  # Explicitly verify status.externalRef on update (PR #20174 change)
  mv_expect_jq update "status.externalRef matches resource ID on update" "${SNAP}" \
    '(.status.externalRef == "projects/'"${GCP_PROJECT_ID}"'/locations/'"${LOCATION}"'/entryGroups/'"${ENTRYGROUP_ID}"'") | tostring' "true"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    CODE="$(mv_rest update entrygroup-getiampolicy POST "${ENTRYGROUP_URL}:getIamPolicy" '{}')"
    mv_expect_http update "REST getIamPolicy on updated entryGroup succeeds" 200 "${CODE}" "cloud/update-entrygroup-getiampolicy.json"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataCatalogEntryGroup "${ENTRYGROUP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataCatalogEntryGroup "${ENTRYGROUP_K8S}" 180 || true
mv_wait_http_gone delete entrygroup-gone "${ENTRYGROUP_URL}" 60 || true

mv_expect_audit delete audit-entrygroup "entryGroups/${ENTRYGROUP_ID}" \
  "CreateEntryGroup,UpdateEntryGroup,DeleteEntryGroup" 60 || true

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
