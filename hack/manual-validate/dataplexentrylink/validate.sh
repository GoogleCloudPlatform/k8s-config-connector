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

# Human-style validation of the DataplexEntryLink controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataplexentrylink/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/dataplexentrylink)
#   FUNCTIONAL=1     run functional check (LookupEntryLinks via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataplex/v1alpha1/dataplexentrylink/dataplexentrylink-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/dataplexentrylink"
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

mv_init DataplexEntryLink
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Enhance mv_wait_ready to log status every 15s so tool doesn't time out on silence
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-300}" start json gen ogen ready reason msg elapsed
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

# Resource identifiers derived from fixture
LOCATION="us-central1"

ENTRYGROUP_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryGroup"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"
ENTRYGROUP_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryGroup"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${DEPS}")"

ENTRYTYPE_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryType"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"
ENTRYTYPE_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryType"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${DEPS}")"

ENTRY1_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntry"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"
ENTRY1_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntry"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${DEPS}")"

ENTRY2_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntry"]; print(docs[1]["metadata"]["name"])' "${DEPS}")"
ENTRY2_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntry"]; print(docs[1].get("spec", {}).get("resourceID") or docs[1]["metadata"]["name"])' "${DEPS}")"

LINK_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryLink"]; print(docs[0]["metadata"]["name"])' "${CREATE}")"
LINK_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryLink"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${CREATE}")"

DP_BASE="https://dataplex.googleapis.com/v1"
PARENT_URL="${DP_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ENTRYGROUP_URL="${PARENT_URL}/entryGroups/${ENTRYGROUP_ID}"
ENTRYTYPE_URL="${PARENT_URL}/entryTypes/${ENTRYTYPE_ID}"
ENTRY1_URL="${ENTRYGROUP_URL}/entries/${ENTRY1_ID}"
ENTRY2_URL="${ENTRYGROUP_URL}/entries/${ENTRY2_ID}"
LINK_URL="${ENTRYGROUP_URL}/entryLinks/${LINK_ID}"
LOOKUP_URL="${PARENT_URL}:lookupEntryLinks"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataplexentrylink "${LINK_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntryLink "${LINK_K8S}" 300
    mv_kubectl get dataplexentry "${ENTRY1_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntry "${ENTRY1_K8S}" 300
    mv_kubectl get dataplexentry "${ENTRY2_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntry "${ENTRY2_K8S}" 300
    mv_kubectl get dataplexentrytype "${ENTRYTYPE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntryType "${ENTRYTYPE_K8S}" 300
    mv_kubectl get dataplexentrygroup "${ENTRYGROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntryGroup "${ENTRYGROUP_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-entrylink GET "${LINK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (entryLink gone)" PASS cloud/cleanup-leakcheck-entrylink.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (entryLink gone)" FAIL cloud/cleanup-leakcheck-entrylink.json \
      "could not verify (HTTP ${code}); check manually: curl ${LINK_URL}"
  else
    mv_record cleanup "no leaked GCP resources (entryLink gone)" FAIL cloud/cleanup-leakcheck-entrylink.json \
      "HTTP ${code}; clean up manually: DELETE ${LINK_URL}"
  fi

  code="$(mv_rest cleanup leakcheck-entry1 GET "${ENTRY1_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (entry1 gone)" PASS cloud/cleanup-leakcheck-entry1.json "HTTP 404"
  fi

  code="$(mv_rest cleanup leakcheck-entry2 GET "${ENTRY2_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (entry2 gone)" PASS cloud/cleanup-leakcheck-entry2.json "HTTP 404"
  fi

  code="$(mv_rest cleanup leakcheck-entrytype GET "${ENTRYTYPE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (entryType gone)" PASS cloud/cleanup-leakcheck-entrytype.json "HTTP 404"
  fi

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
# Apply EntryGroup and EntryType first so child Entries do not race against uncreated parents in GCP
DEPS_PARENTS_FILE="${MV_RUN_DIR}/rendered/deps-parents.yaml"
DEPS_ENTRIES_FILE="${MV_RUN_DIR}/rendered/deps-entries.yaml"

python3 -c '
import sys
content = open(sys.argv[1]).read()
docs = content.split("\n---")
parents = [d for d in docs if "DataplexEntryGroup" in d or "DataplexEntryType" in d]
entries = [d for d in docs if "DataplexEntry\n" in d or "DataplexEntry\r" in d or "DataplexEntry " in d]
with open(sys.argv[2], "w") as f:
    f.write("\n---\n".join(parents))
with open(sys.argv[3], "w") as f:
    f.write("\n---\n".join(entries))
' "${DEPS}" "${DEPS_PARENTS_FILE}" "${DEPS_ENTRIES_FILE}"

if [[ -s "${DEPS_PARENTS_FILE}" ]]; then
  mv_apply deps-parents "${DEPS_PARENTS_FILE}"
  mv_wait_ready deps DataplexEntryGroup "${ENTRYGROUP_K8S}" 300
  mv_wait_ready deps DataplexEntryType "${ENTRYTYPE_K8S}" 300
  mv_wait_http deps entrygroup "${ENTRYGROUP_URL}" 200
  mv_wait_http deps entrytype "${ENTRYTYPE_URL}" 200
  mv_cli deps gcloud-describe-entrygroup -- gcloud alpha dataplex entry-groups describe "${ENTRYGROUP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

if [[ -s "${DEPS_ENTRIES_FILE}" ]]; then
  mv_apply deps-entries "${DEPS_ENTRIES_FILE}"
  mv_wait_ready deps DataplexEntry "${ENTRY1_K8S}" 300
  mv_wait_ready deps DataplexEntry "${ENTRY2_K8S}" 300
  mv_wait_http deps entry1 "${ENTRY1_URL}" 200
  mv_wait_http deps entry2 "${ENTRY2_URL}" 200
  mv_cli deps gcloud-describe-entry1 -- gcloud alpha dataplex entries describe "${ENTRY1_ID}" --entry-group="${ENTRYGROUP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataplexEntryLink "${LINK_K8S}" 300
mv_wait_http create entrylink "${LINK_URL}" 200

SNAP="$(mv_snapshot create DataplexEntryLink "${LINK_K8S}")"

# Verify all spec fields compared to out-of-band cloud response
mv_expect_jq create "cloud entryLinkType matches spec" "${MV_RUN_DIR}/cloud/create-entrylink.json" '(.entryLinkType | endswith("entryLinkTypes/reference")) | tostring' "true"
mv_expect_jq create "cloud entryLink name contains entryGroup and resourceID" "${MV_RUN_DIR}/cloud/create-entrylink.json" '(.name | contains("/entryGroups/'"${ENTRYGROUP_ID}"'/entryLinks/'"${LINK_ID}"'")) | tostring' "true"

mv_expect_jq create "cloud entryReferences count is 2" "${MV_RUN_DIR}/cloud/create-entrylink.json" '.entryReferences | length' 2
mv_expect_jq create "cloud entryReference 0 is SOURCE" "${MV_RUN_DIR}/cloud/create-entrylink.json" '.entryReferences[0].type' "SOURCE"
mv_expect_jq create "cloud entryReference 0 name contains entry1" "${MV_RUN_DIR}/cloud/create-entrylink.json" '(.entryReferences[0].name | contains("/entries/'"${ENTRY1_ID}"'")) | tostring' "true"
mv_expect_jq create "cloud entryReference 0 path is empty" "${MV_RUN_DIR}/cloud/create-entrylink.json" '((.entryReferences[0].path // "") == "") | tostring' "true"

mv_expect_jq create "cloud entryReference 1 is TARGET" "${MV_RUN_DIR}/cloud/create-entrylink.json" '.entryReferences[1].type' "TARGET"
mv_expect_jq create "cloud entryReference 1 name contains entry2" "${MV_RUN_DIR}/cloud/create-entrylink.json" '(.entryReferences[1].name | contains("/entries/'"${ENTRY2_ID}"'")) | tostring' "true"
mv_expect_jq create "cloud entryReference 1 path is empty" "${MV_RUN_DIR}/cloud/create-entrylink.json" '((.entryReferences[1].path // "") == "") | tostring' "true"

# Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud alpha dataplex entry-links describe "${LINK_ID}" --entry_group="${ENTRYGROUP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returned matching entryLink" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '(.name | contains("/entryGroups/'"${ENTRYGROUP_ID}"'/entryLinks/'"${LINK_ID}"'")) | tostring' "true"

# Functional check: LookupEntryLinks via REST
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LOOKUP_1_CODE="$(mv_rest create lookup-entry1 GET "${LOOKUP_URL}?entry=projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${ENTRYGROUP_ID}/entries/${ENTRY1_ID}")"
  mv_expect_http create "REST LookupEntryLinks for entry1 returns 200" 200 "${LOOKUP_1_CODE}" "cloud/create-lookup-entry1.json"
  FOUND_LINK="$(jq -r --arg id "${LINK_ID}" '[.entryLinks[]? | select(.name | endswith("/entryLinks/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-lookup-entry1.json")"
  mv_expect_eq create "LookupEntryLinks on entry1 found the entryLink" "true" "$([[ -n "${FOUND_LINK}" ]] && echo true || echo false)" "cloud/create-lookup-entry1.json"
fi

# --- Phase: update (DataplexEntryLink spec fields are immutable in GCP) -------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DataplexEntryLink "${LINK_K8S}" 60 || true
  SNAP_UP="$(mv_snapshot update DataplexEntryLink "${LINK_K8S}")"
  mv_record update "immutable spec fields preserved" INFO "${SNAP_UP#"${MV_RUN_DIR}"/}" \
    "DataplexEntryLink spec fields (parentRef, entryLinkType, entryReferences) are immutable; verifying steady reconciliation after update manifest"

  mv_wait_http update entrylink "${LINK_URL}" 200
  mv_expect_jq update "cloud entryReference 0 still SOURCE" "${MV_RUN_DIR}/cloud/update-entrylink.json" '.entryReferences[0].type' "SOURCE"
  mv_expect_jq update "cloud entryReference 1 still TARGET" "${MV_RUN_DIR}/cloud/update-entrylink.json" '.entryReferences[1].type' "TARGET"
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "DataplexEntryLink spec fields (parentRef, entryLinkType, entryReferences) are immutable in GCP API; update phase skipped"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DataplexEntryLink "${LINK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataplexEntryLink "${LINK_K8S}" 300
mv_wait_http delete link-gone "${LINK_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LOOKUP_DEL_CODE="$(mv_rest delete lookup-entry1 GET "${LOOKUP_URL}?entry=projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${ENTRYGROUP_ID}/entries/${ENTRY1_ID}")"
  mv_expect_http delete "REST LookupEntryLinks after delete returns 200" 200 "${LOOKUP_DEL_CODE}" "cloud/delete-lookup-entry1.json"
  FOUND_DEL_LINK="$(jq -r --arg id "${LINK_ID}" '[.entryLinks[]? | select(.name | endswith("/entryLinks/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-lookup-entry1.json")"
  mv_expect_eq delete "LookupEntryLinks confirms entryLink is gone" "" "${FOUND_DEL_LINK}" "cloud/delete-lookup-entry1.json"
fi

mv_expect_audit delete audit-link "entryGroups/${ENTRYGROUP_ID}/entryLinks" "CreateEntryLink,DeleteEntryLink"

# --- Phase: teardown ---------------------------------------------------------
mv_delete teardown DataplexEntry "${ENTRY1_K8S}" 300
mv_delete teardown DataplexEntry "${ENTRY2_K8S}" 300
mv_delete teardown DataplexEntryType "${ENTRYTYPE_K8S}" 300
mv_delete teardown DataplexEntryGroup "${ENTRYGROUP_K8S}" 300

mv_wait_http teardown entry1-gone "${ENTRY1_URL}" 404
mv_wait_http teardown entry2-gone "${ENTRY2_URL}" 404
mv_wait_http teardown entrytype-gone "${ENTRYTYPE_URL}" 404
mv_wait_http teardown entrygroup-gone "${ENTRYGROUP_URL}" 404

mv_expect_eq teardown "manager log has no panics" "0" "$(grep -ic 'panic:' "${MV_RUN_DIR}/manager.log" || true)" manager.log
