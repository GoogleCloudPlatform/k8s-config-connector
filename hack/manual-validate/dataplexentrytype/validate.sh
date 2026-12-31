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

# Human-style validation of the DataplexEntryType controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataplexentrytype/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: dataplexentrytype-minimal test fixture)
#   FUNCTIONAL=1     run functional check (catalog list check via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataplex/v1alpha1/dataplexentrytype/dataplexentrytype-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataplexEntryType
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Enhanced mv_wait_ready to log status every 15s so tool doesn't time out on silence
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

# Resource identifiers derived from fixture
ENTRYTYPE_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryType"]; print(docs[0]["metadata"]["name"])' "${CREATE}")"
ENTRYTYPE_ID="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryType"]; print(docs[0].get("spec", {}).get("resourceID") or docs[0]["metadata"]["name"])' "${CREATE}")"
LOCATION="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="DataplexEntryType"]; print(docs[0].get("spec", {}).get("location") or "us-central1")' "${CREATE}")"

DP_BASE="https://dataplex.googleapis.com/v1"
PARENT_URL="${DP_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ENTRYTYPE_URL="${PARENT_URL}/entryTypes/${ENTRYTYPE_ID}"
WANT_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryTypes/${ENTRYTYPE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataplexentrytype "${ENTRYTYPE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataplexEntryType "${ENTRYTYPE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order if any exist
      python3 -c '
import yaml, sys
docs = [d for d in yaml.safe_load_all(open(sys.argv[1])) if d and "kind" in d]
for doc in reversed(docs):
    print(f"{doc[\"kind\"]} {doc[\"metadata\"][\"name\"]}")
' "${DEPS}" 2>/dev/null | while read -r kind name; do
        mv_kubectl get "${kind}" "${name}" >/dev/null 2>&1 && mv_delete cleanup "${kind}" "${name}" 300 || true
      done
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-entrytype GET "${ENTRYTYPE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (entryType gone)" PASS cloud/cleanup-leakcheck-entrytype.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (entryType check)" FAIL cloud/cleanup-leakcheck-entrytype.json \
      "could not verify (HTTP ${code}); check manually: curl ${ENTRYTYPE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (entryType still exists)" FAIL cloud/cleanup-leakcheck-entrytype.json \
      "HTTP ${code}; clean up manually: gcloud dataplex entry-types delete ${ENTRYTYPE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
  python3 -c '
import yaml, sys
docs = [d for d in yaml.safe_load_all(open(sys.argv[1])) if d and "kind" in d]
for doc in docs:
    print(f"{doc[\"kind\"]} {doc[\"metadata\"][\"name\"]}")
' "${DEPS}" | while read -r kind name; do
    mv_wait_ready deps "${kind}" "${name}" 300
  done
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataplexEntryType "${ENTRYTYPE_K8S}" 300
SNAP="$(mv_snapshot create DataplexEntryType "${ENTRYTYPE_K8S}")"

# Verify status.externalRef is populated on create
mv_expect_jq create "status.externalRef matches canonical entryType identity" "${SNAP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

# Out-of-band cloud verification via REST
mv_wait_http create entrytype "${ENTRYTYPE_URL}" 200

# Compare all spec fields in applied object to cloud JSON
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-entrytype.json" '.description' "${WANT_DESC}"
fi

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-entrytype.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_PLATFORM="$(jq -r '.spec.platform // empty' "${SNAP}")"
if [[ -n "${WANT_PLATFORM}" ]]; then
  mv_expect_jq create "cloud platform matches spec" "${MV_RUN_DIR}/cloud/create-entrytype.json" '.platform' "${WANT_PLATFORM}"
fi

WANT_SYSTEM="$(jq -r '.spec.system // empty' "${SNAP}")"
if [[ -n "${WANT_SYSTEM}" ]]; then
  mv_expect_jq create "cloud system matches spec" "${MV_RUN_DIR}/cloud/create-entrytype.json" '.system' "${WANT_SYSTEM}"
fi

if jq -e '.spec.typeAliases' "${SNAP}" >/dev/null 2>&1; then
  WANT_ALIASES="$(jq -c '.spec.typeAliases | sort' "${SNAP}")"
  GOT_ALIASES="$(jq -c '.typeAliases // [] | sort' "${MV_RUN_DIR}/cloud/create-entrytype.json")"
  mv_expect_eq create "cloud typeAliases match spec" "${WANT_ALIASES}" "${GOT_ALIASES}" "cloud/create-entrytype.json"
fi

mv_expect_jq create "cloud entryType name matches expected" "${MV_RUN_DIR}/cloud/create-entrytype.json" '.name' "${WANT_EXTERNAL_REF}"
mv_expect_jq create "cloud resource has managed-by-cnrm label" "${MV_RUN_DIR}/cloud/create-entrytype.json" '.labels["managed-by-cnrm"]' "true"

# Out-of-band CLI describe
mv_cli create gcloud-describe -- gcloud dataplex entry-types describe "${ENTRYTYPE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returned matching entryType" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${WANT_EXTERNAL_REF}"

# Functional check: catalog listing includes the new entryType
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud dataplex entry-types list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_LIST="$(jq -r --arg name "${WANT_EXTERNAL_REF}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud entry-types list contains entryType" "${WANT_EXTERNAL_REF}" "${FOUND_LIST}" "cloud/create-gcloud-list.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DataplexEntryType "${ENTRYTYPE_K8S}" 300
  SNAP_UP="$(mv_snapshot update DataplexEntryType "${ENTRYTYPE_K8S}")"

  # Verify generation advancement and in-place update
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UP}" '.metadata.generation' "2"

  # Verify status.externalRef is populated on Update (validating PR #20181)
  mv_expect_jq update "status.externalRef is populated on update" "${SNAP_UP}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

  mv_wait_http update entrytype "${ENTRYTYPE_URL}" 200

  WANT_DESC_UP="$(jq -r '.spec.description // empty' "${SNAP_UP}")"
  if [[ -n "${WANT_DESC_UP}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-entrytype.json" '.description' "${WANT_DESC_UP}"
  fi

  WANT_DISPLAY_NAME_UP="$(jq -r '.spec.displayName // empty' "${SNAP_UP}")"
  if [[ -n "${WANT_DISPLAY_NAME_UP}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-entrytype.json" '.displayName' "${WANT_DISPLAY_NAME_UP}"
  fi

  # Out-of-band CLI describe reflects update
  mv_cli update gcloud-describe -- gcloud dataplex entry-types describe "${ENTRYTYPE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_DESC_UP}" ]]; then
    mv_expect_jq update "gcloud describe reflects updated description" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_DESC_UP}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DataplexEntryType "${ENTRYTYPE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataplexEntryType "${ENTRYTYPE_K8S}" 300
mv_wait_http delete entrytype-gone "${ENTRYTYPE_URL}" 404

# Functional check: catalog listing no longer contains the entryType
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-after-delete -- gcloud dataplex entry-types list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  GONE_CHECK="$(jq -r --arg name "${WANT_EXTERNAL_REF}" '[.[]? | select(.name == $name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json")"
  mv_expect_eq delete "gcloud entry-types list excludes deleted entryType" "" "${GONE_CHECK}" "cloud/delete-gcloud-list-after-delete.json"
fi

EXPECTED_AUDIT="CreateEntryType,DeleteEntryType"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateEntryType,UpdateEntryType,DeleteEntryType"
fi
mv_expect_audit delete audit-entrytype "entryTypes/${ENTRYTYPE_ID}" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
mv_expect_eq teardown "manager log has no panics" "0" "$(grep -ic 'panic:' "${MV_RUN_DIR}/manager.log" || true)" manager.log
