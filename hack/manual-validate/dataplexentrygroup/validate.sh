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

# Human-style validation of the DataplexEntryGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataplexentrygroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dataplex/v1alpha1/dataplexentrygroup/dataplexentrygroup-minimal)
#   FUNCTIONAL=1     run functional check (list entries in entry group via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataplex/v1alpha1/dataplexentrygroup/dataplexentrygroup-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataplexEntryGroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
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

LOCATION="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryGroup"]; print(docs[0].get("spec", {}).get("location") or "us-central1")' "${CREATE}")"
ENTRYGROUP_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryGroup"]; print(docs[0]["metadata"]["name"])' "${CREATE}")"
ENTRYGROUP_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryGroup"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${CREATE}")"

DP_BASE="https://dataplex.googleapis.com/v1"
PARENT_URL="${DP_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ENTRYGROUP_URL="${PARENT_URL}/entryGroups/${ENTRYGROUP_ID}"
ENTRIES_LIST_URL="${ENTRYGROUP_URL}/entries"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataplexentrygroup "${ENTRYGROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntryGroup "${ENTRYGROUP_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-entrygroup GET "${ENTRYGROUP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (entryGroup gone)" PASS cloud/cleanup-leakcheck-entrygroup.json "HTTP 404"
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
mv_enable_apis setup dataplex.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataplexEntryGroup "${ENTRYGROUP_K8S}" 300
mv_wait_http create entrygroup "${ENTRYGROUP_URL}" 200

SNAP="$(mv_snapshot create DataplexEntryGroup "${ENTRYGROUP_K8S}")"

# Verify all spec fields compared to out-of-band cloud response
mv_expect_jq create "cloud entryGroup name matches resourceID and parent" \
  "${MV_RUN_DIR}/cloud/create-entrygroup.json" \
  '(.name == "projects/'"${GCP_PROJECT_ID}"'/locations/'"${LOCATION}"'/entryGroups/'"${ENTRYGROUP_ID}"'") | tostring' "true"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-entrygroup.json" '.description // ""' "${WANT_DESC}"
fi

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-entrygroup.json" '.displayName // ""' "${WANT_DISPLAY_NAME}"
fi

# Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud dataplex entry-groups describe "${ENTRYGROUP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returned matching entryGroup name" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
  '(.name == "projects/'"${GCP_PROJECT_ID}"'/locations/'"${LOCATION}"'/entryGroups/'"${ENTRYGROUP_ID}"'") | tostring' "true"

# Functional check: query entries list on entry group via REST
if [[ "${FUNCTIONAL}" == "1" ]]; then
  ENTRIES_CODE="$(mv_rest create list-entries GET "${ENTRIES_LIST_URL}")"
  mv_expect_http create "REST list entries in entry group returns 200" 200 "${ENTRIES_CODE}" "cloud/create-list-entries.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataplexEntryGroup "${ENTRYGROUP_K8S}" 300
  SNAP_UP="$(mv_snapshot update DataplexEntryGroup "${ENTRYGROUP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UP}" '.metadata.generation' "2"

  mv_wait_http update entrygroup "${ENTRYGROUP_URL}" 200

  WANT_DESC_UP="$(jq -r '.spec.description // empty' "${SNAP_UP}")"
  if [[ -n "${WANT_DESC_UP}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-entrygroup.json" '.description // ""' "${WANT_DESC_UP}"
  fi

  WANT_DISPLAY_NAME_UP="$(jq -r '.spec.displayName // empty' "${SNAP_UP}")"
  if [[ -n "${WANT_DISPLAY_NAME_UP}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-entrygroup.json" '.displayName // ""' "${WANT_DISPLAY_NAME_UP}"
  fi

  # Out-of-band CLI describe in update phase
  mv_cli update gcloud-describe -- gcloud dataplex entry-groups describe "${ENTRYGROUP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_DESC_UP}" ]]; then
    mv_expect_jq update "gcloud describe returned updated description" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description // ""' "${WANT_DESC_UP}"
  fi
  if [[ -n "${WANT_DISPLAY_NAME_UP}" ]]; then
    mv_expect_jq update "gcloud describe returned updated displayName" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName // ""' "${WANT_DISPLAY_NAME_UP}"
  fi
else
  mv_record update "no update manifest provided" INFO "${SNAP#"${MV_RUN_DIR}"/}" "update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DataplexEntryGroup "${ENTRYGROUP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataplexEntryGroup "${ENTRYGROUP_K8S}" 300
mv_wait_http delete entrygroup-gone "${ENTRYGROUP_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  ENTRIES_DEL_CODE="$(mv_rest delete list-entries GET "${ENTRIES_LIST_URL}")"
  mv_expect_http delete "REST list entries on deleted entryGroup returns 404" 404 "${ENTRIES_DEL_CODE}" "cloud/delete-list-entries.json"
fi

# Audit log verification: EntryGroup calls
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-entrygroup "entryGroups/${ENTRYGROUP_ID}" \
    "CreateEntryGroup,UpdateEntryGroup,DeleteEntryGroup"
else
  mv_expect_audit delete audit-entrygroup "entryGroups/${ENTRYGROUP_ID}" \
    "CreateEntryGroup,DeleteEntryGroup"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_log "cleaning up dependencies"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
