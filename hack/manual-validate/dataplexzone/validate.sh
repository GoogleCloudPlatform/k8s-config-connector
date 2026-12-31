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

# Human-style validation of the DataplexZone controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataplexzone/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: dataplexzone-minimal test fixture)
#   FUNCTIONAL=1     run functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataplex/v1alpha1/dataplexzone/dataplexzone-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataplexZone
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with periodic progress logging.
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

# Helper to run a CLI command and write clean JSON without the $ header or exit_code trailer
mv_cli_json() {
  local phase="$1" label="$2"
  shift 2
  mv_cli "${phase}" "${label}" "$@"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/${phase}-${label}.txt" >"${MV_RUN_DIR}/cloud/${phase}-${label}.json"
}

# Pre-render manifests.
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

LAKE_K8S="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; lake=next(d for d in docs if d.get('kind')=='DataplexLake'); print(lake['metadata']['name'])")"
LAKE_ID="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; lake=next(d for d in docs if d.get('kind')=='DataplexLake'); print(lake.get('spec', {}).get('resourceID') or lake['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; docs=[d for d in yaml.safe_load_all(open('${DEPS}')) if d]; lake=next(d for d in docs if d.get('kind')=='DataplexLake'); print(lake.get('spec', {}).get('location') or 'us-central1')")"

ZONE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
ZONE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

EXPECTED_LAKE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/lakes/${LAKE_ID}"
LAKE_URL="https://dataplex.googleapis.com/v1/${EXPECTED_LAKE_NAME}"

EXPECTED_ZONE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/lakes/${LAKE_ID}/zones/${ZONE_ID}"
ZONE_URL="https://dataplex.googleapis.com/v1/${EXPECTED_ZONE_NAME}"
ZONES_LIST_URL="https://dataplex.googleapis.com/v1/${EXPECTED_LAKE_NAME}/zones"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataplexzone "${ZONE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DataplexZone "${ZONE_K8S}" 300
    mv_kubectl get dataplexlake "${LAKE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup DataplexLake "${LAKE_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-zone GET "${ZONE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (zone gone)" PASS cloud/cleanup-leakcheck-zone.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (zone gone)" FAIL cloud/cleanup-leakcheck-zone.json \
      "could not verify (HTTP ${code}); check manually: curl ${ZONE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (zone gone)" FAIL cloud/cleanup-leakcheck-zone.json \
      "HTTP ${code}; clean up manually: gcloud dataplex zones delete ${ZONE_ID} --lake=${LAKE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  local lake_code
  lake_code="$(mv_rest cleanup leakcheck-lake GET "${LAKE_URL}")"
  if [[ "${lake_code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (lake gone)" PASS cloud/cleanup-leakcheck-lake.json "HTTP 404"
  elif [[ "${lake_code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (lake gone)" FAIL cloud/cleanup-leakcheck-lake.json \
      "could not verify (HTTP ${lake_code}); check manually: curl ${LAKE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (lake gone)" FAIL cloud/cleanup-leakcheck-lake.json \
      "HTTP ${lake_code}; clean up manually: gcloud dataplex lakes delete ${LAKE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
  mv_wait_ready deps DataplexLake "${LAKE_K8S}" 300
  mv_wait_http deps lake "${LAKE_URL}" 200
else
  mv_record deps "dependencies" INFO "" "no dependencies required for DataplexZone"
fi

# --- Phase: create -----------------------------------------------------------
CREATE_MANIFEST="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE_MANIFEST}"
mv_wait_ready create DataplexZone "${ZONE_K8S}" 300
SNAP="$(mv_snapshot create DataplexZone "${ZONE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_LOCATION_TYPE="$(jq -r '.spec.resourceSpec.locationType // empty' "${SNAP}")"
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"

# Verify status.externalRef is populated on create
mv_expect_jq create "k8s status.externalRef matches expected" "${SNAP}" '.status.externalRef' "${EXPECTED_ZONE_NAME}"

# REST GET out-of-band check
mv_wait_http create zone "${ZONE_URL}" 200
mv_expect_jq create "cloud zone name matches expected" "${MV_RUN_DIR}/cloud/create-zone.json" '.name' "${EXPECTED_ZONE_NAME}"
mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.description' "${WANT_DESC}"
mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.type' "${WANT_TYPE}"
mv_expect_jq create "cloud resourceSpec.locationType matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.resourceSpec.locationType' "${WANT_LOCATION_TYPE}"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-zone.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
mv_expect_jq create "cloud state is ACTIVE" "${MV_RUN_DIR}/cloud/create-zone.json" '.state' "ACTIVE"
mv_expect_jq create "cloud createTime is populated" "${MV_RUN_DIR}/cloud/create-zone.json" '(.createTime != null and .createTime != "") | tostring' "true"
mv_expect_jq create "cloud uid is populated" "${MV_RUN_DIR}/cloud/create-zone.json" '(.uid != null and .uid != "") | tostring' "true"

# gcloud describe out-of-band check
mv_cli_json create gcloud-describe-zone -- gcloud dataplex zones describe "${ZONE_ID}" --lake="${LAKE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_expect_jq create "gcloud describe state is ACTIVE" "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.json" '.state' "ACTIVE"
mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.json" '.description' "${WANT_DESC}"
mv_expect_jq create "gcloud describe type matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.json" '.type' "${WANT_TYPE}"
mv_expect_jq create "gcloud describe resourceSpec.locationType matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe-zone.json" '.resourceSpec.locationType' "${WANT_LOCATION_TYPE}"

# REST list out-of-band check
list_code="$(mv_rest create list-zones GET "${ZONES_LIST_URL}")"
mv_expect_http create "REST list zones returns 200" 200 "${list_code}" "cloud/create-list-zones.json"
FOUND_IN_LIST="$(jq -r --arg NAME "${EXPECTED_ZONE_NAME}" '[.zones[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-zones.json")"
mv_expect_eq create "REST list zones contains created zone" "${EXPECTED_ZONE_NAME}" "${FOUND_IN_LIST}" "cloud/create-list-zones.json"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. Query assets in the zone via gcloud CLI
  mv_cli_json create func-list-assets -- gcloud dataplex assets list --location="${LOCATION}" --lake="${LAKE_ID}" --zone="${ZONE_ID}" --project="${GCP_PROJECT_ID}" --format=json
  FOUND_ASSETS="$(jq -r 'length // empty' "${MV_RUN_DIR}/cloud/create-func-list-assets.json")"
  mv_expect_eq create "functional check: list assets returns empty list" "0" "${FOUND_ASSETS}" "cloud/create-func-list-assets.json"

  # 2. Get IAM policy on the zone via gcloud CLI
  mv_cli_json create func-get-iam -- gcloud dataplex zones get-iam-policy "${ZONE_ID}" --lake="${LAKE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  ETAG="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/create-func-get-iam.json")"
  if [[ -n "${ETAG}" ]]; then
    mv_record create "functional check: get-iam-policy returns valid etag" PASS "cloud/create-func-get-iam.json" "etag=${ETAG}"
  else
    mv_record create "functional check: get-iam-policy returns valid etag" FAIL "cloud/create-func-get-iam.json" "missing etag"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  UPDATE_MANIFEST="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE_MANIFEST}"
  mv_wait_ready update DataplexZone "${ZONE_K8S}" 300
  SNAP="$(mv_snapshot update DataplexZone "${ZONE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef is populated on update (#20181)
  mv_expect_jq update "k8s status.externalRef is populated on update" "${SNAP}" '.status.externalRef' "${EXPECTED_ZONE_NAME}"

  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  mv_wait_http update zone "${ZONE_URL}" 200
  mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-zone.json" '.description' "${WANT_UPDATED_DESC}"
  mv_expect_jq update "cloud zone name remains unchanged" "${MV_RUN_DIR}/cloud/update-zone.json" '.name' "${EXPECTED_ZONE_NAME}"
  mv_expect_jq update "cloud state remains ACTIVE" "${MV_RUN_DIR}/cloud/update-zone.json" '.state' "ACTIVE"
  mv_expect_jq update "cloud type remains unchanged" "${MV_RUN_DIR}/cloud/update-zone.json" '.type' "${WANT_TYPE}"
  mv_expect_jq update "cloud resourceSpec.locationType remains unchanged" "${MV_RUN_DIR}/cloud/update-zone.json" '.resourceSpec.locationType' "${WANT_LOCATION_TYPE}"

  mv_cli_json update gcloud-describe-zone -- gcloud dataplex zones describe "${ZONE_ID}" --lake="${LAKE_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe-zone.json" '.description' "${WANT_UPDATED_DESC}"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataplexZone "${ZONE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataplexZone "${ZONE_K8S}" 300
mv_wait_http delete zone-gone "${ZONE_URL}" 404 120

del_list_code="$(mv_rest delete list-zones-after-delete GET "${ZONES_LIST_URL}")"
mv_expect_http delete "REST list zones returns 200 after delete" 200 "${del_list_code}" "cloud/delete-list-zones-after-delete.json"
FOUND_AFTER_DEL="$(jq -r --arg NAME "${EXPECTED_ZONE_NAME}" '[.zones[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-zones-after-delete.json")"
mv_expect_eq delete "REST list zones no longer contains deleted zone" "" "${FOUND_AFTER_DEL}" "cloud/delete-list-zones-after-delete.json"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: assets list on the deleted zone should fail with NOT_FOUND
  func_rc=0
  mv_cli delete func-list-assets-after-delete -- gcloud dataplex assets list --location="${LOCATION}" --lake="${LAKE_ID}" --zone="${ZONE_ID}" --project="${GCP_PROJECT_ID}" || func_rc=$?
  if [[ "${func_rc}" -ne 0 ]]; then
    mv_record delete "functional check: list assets on deleted zone returns not found" PASS "cloud/delete-func-list-assets-after-delete.txt" "exit code ${func_rc}"
  else
    mv_record delete "functional check: list assets on deleted zone returns not found" FAIL "cloud/delete-func-list-assets-after-delete.txt" "unexpected success on deleted zone"
  fi
fi

# Audit logs check:
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-zone "zones/${ZONE_ID}" "CreateZone,UpdateZone,DeleteZone" 240
else
  mv_expect_audit delete audit-zone "zones/${ZONE_ID}" "CreateZone,DeleteZone" 240
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_log "teardown dependencies"
  mv_delete teardown DataplexLake "${LAKE_K8S}" 300
  mv_wait_http teardown lake-gone "${LAKE_URL}" 404 120
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
