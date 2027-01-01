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

# Human-style validation of the DataCatalogTag controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/datacatalogtag/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the datacatalogtag-minimal test fixture)
#   FUNCTIONAL=0     skip the functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/datacatalog/v1alpha1/datacatalogtag/datacatalogtag-minimal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataCatalogTag
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Names derived from the fixture so out-of-band checks never ask KCC.
EG_K8S="datacatalogentrygroup-minimal-${MV_UNIQUE_ID}"
ENTRY_K8S="datacatalogentry-minimal-${MV_UNIQUE_ID}"
TEMPLATE_K8S="datacatalogtagtemplate-minimal-${MV_UNIQUE_ID}"
TAG_K8S="datacatalogtag-minimal-${MV_UNIQUE_ID}"

EG_ID="dceg_${MV_UNIQUE_ID}"
ENTRY_ID="dce_${MV_UNIQUE_ID}"
TEMPLATE_ID="dctt_${MV_UNIQUE_ID}"
LOCATION="us-central1"

DC_BASE="https://datacatalog.googleapis.com/v1"
EG_URL="${DC_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${EG_ID}"
ENTRY_URL="${EG_URL}/entries/${ENTRY_ID}"
TEMPLATE_URL="${DC_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/tagTemplates/${TEMPLATE_ID}"
TAGS_URL="${ENTRY_URL}/tags"

# Enhanced mv_wait_ready with periodic progress logging so runners do not hit inactivity timeouts
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-120}" start json gen ogen ready reason msg elapsed last_log=0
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
    if ((elapsed - last_log >= 15)); then
      mv_log "${phase}: waiting for ${kind}/${name} to be Ready... (${elapsed}s elapsed, ready=${ready:-False}, reason=${reason:-Waiting})"
      last_log=${elapsed}
    fi
    sleep 5
  done
}

# Helper to wait for Data Catalog resources to be deleted.
# Data Catalog returns HTTP 403 PERMISSION_DENIED ("or it does not exist") or 404 on deleted resources.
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

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get datacatalogtag "${TAG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogTag "${TAG_K8S}" 60
    mv_kubectl get datacatalogentry "${ENTRY_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogEntry "${ENTRY_K8S}" 60
    mv_kubectl get datacatalogtagtemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogTagTemplate "${TEMPLATE_K8S}" 60
    mv_kubectl get datacatalogentrygroup "${EG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataCatalogEntryGroup "${EG_K8S}" 60
  fi
  local eg_code tmpl_code
  eg_code="$(mv_rest cleanup leakcheck-entrygroup GET "${EG_URL}")"
  tmpl_code="$(mv_rest cleanup leakcheck-tagtemplate GET "${TEMPLATE_URL}")"
  if [[ ("${eg_code}" == "404" || "${eg_code}" == "403") && ("${tmpl_code}" == "404" || "${tmpl_code}" == "403") ]]; then
    mv_record cleanup "no leaked GCP resources (entry group and template gone)" PASS cloud/cleanup-leakcheck-entrygroup.json "entryGroup: ${eg_code}, tagTemplate: ${tmpl_code}"
  else
    mv_record cleanup "no leaked GCP resources (entry group and template gone)" FAIL cloud/cleanup-leakcheck-entrygroup.json \
      "entryGroup HTTP ${eg_code}, tagTemplate HTTP ${tmpl_code}; clean up manually"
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
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}"
mv_wait_ready deps DataCatalogEntryGroup "${EG_K8S}" 60 || true
mv_wait_ready deps DataCatalogTagTemplate "${TEMPLATE_K8S}" 60 || true
mv_wait_ready deps DataCatalogEntry "${ENTRY_K8S}" 60 || true

mv_wait_http deps entrygroup "${EG_URL}" 200 15 || true
mv_wait_http deps tagtemplate "${TEMPLATE_URL}" 200 15 || true
mv_wait_http deps entry "${ENTRY_URL}" 200 15 || true

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create DataCatalogTag "${TAG_K8S}" 60 || true
SNAP="$(mv_snapshot create DataCatalogTag "${TAG_K8S}")"
TAG_NAME="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${TAG_NAME:-<none>}"

if [[ -n "${TAG_NAME}" ]]; then
  mv_record create "status.externalRef is populated on create" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${TAG_NAME}"
  TAG_ID="${TAG_NAME##*/}"
  EXPECTED_PREFIX="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/entryGroups/${EG_ID}/entries/${ENTRY_ID}/tags/"
  if [[ "${TAG_NAME}" == "${EXPECTED_PREFIX}"* ]]; then
    mv_record create "status.externalRef format matches expected prefix" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${TAG_NAME}"
  else
    mv_record create "status.externalRef format matches expected prefix" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "want prefix '${EXPECTED_PREFIX}', got '${TAG_NAME}'"
  fi
else
  mv_record create "status.externalRef is populated on create" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "status.externalRef is empty"
  TAG_ID=""
fi

# Out-of-band REST verification via ListTags
mv_wait_http create tags "${TAGS_URL}" 200 15 || true
if [[ -f "${MV_RUN_DIR}/cloud/create-tags.json" ]]; then
  jq -e --arg tn "${TAG_NAME}" '[.tags[]? | select(.name==$tn)][0] // {}' "${MV_RUN_DIR}/cloud/create-tags.json" > "${MV_RUN_DIR}/cloud/create-tag.json" 2>/dev/null || echo '{}' > "${MV_RUN_DIR}/cloud/create-tag.json"
else
  echo '{}' > "${MV_RUN_DIR}/cloud/create-tag.json"
fi

if [[ -n "${TAG_NAME}" ]]; then
  mv_expect_jq create "cloud tag name matches status.externalRef" "${MV_RUN_DIR}/cloud/create-tag.json" '.name' "${TAG_NAME}"
  mv_expect_jq create "cloud tag template matches spec templateRef" "${MV_RUN_DIR}/cloud/create-tag.json" '.template' "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/tagTemplates/${TEMPLATE_ID}"
  WANT_VAL="$(jq -r '.spec.fields.testfield.stringValue // empty' "${SNAP}")"
  mv_expect_jq create "cloud field stringValue matches spec" "${MV_RUN_DIR}/cloud/create-tag.json" '.fields.testfield.stringValue' "${WANT_VAL}"
else
  mv_record create "cloud tag name matches status.externalRef" FAIL "${MV_RUN_DIR}/cloud/create-tag.json" "tag was not created in GCP (status.externalRef empty)"
  mv_record create "cloud tag template matches spec templateRef" FAIL "${MV_RUN_DIR}/cloud/create-tag.json" "tag was not created in GCP (status.externalRef empty)"
  mv_record create "cloud field stringValue matches spec" FAIL "${MV_RUN_DIR}/cloud/create-tag.json" "tag was not created in GCP (status.externalRef empty)"
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-tags.json" "no gcloud CLI command for data catalog tags; REST ListTags used out of band"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ -n "${TAG_NAME}" ]]; then
    mv_expect_jq create "functional check: templateDisplayName on tag matches TagTemplate" \
      "${MV_RUN_DIR}/cloud/create-tag.json" '.templateDisplayName' "TestTagTemplate"
  else
    mv_record create "functional check: templateDisplayName on tag matches TagTemplate" FAIL "${MV_RUN_DIR}/cloud/create-tag.json" "tag was not created in GCP"
  fi
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DataCatalogTag "${TAG_K8S}" 60 || true
SNAP_UP="$(mv_snapshot update DataCatalogTag "${TAG_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UP}" '.metadata.generation' "2"

UPD_TAG_NAME="$(jq -r '.status.externalRef // empty' "${SNAP_UP}")"
mv_record update "status.externalRef" INFO "${SNAP_UP#"${MV_RUN_DIR}"/}" "${UPD_TAG_NAME:-<none>}"

if [[ -n "${UPD_TAG_NAME}" ]]; then
  mv_record update "status.externalRef is populated on update" PASS "${SNAP_UP#"${MV_RUN_DIR}"/}" "${UPD_TAG_NAME}"
  mv_expect_eq update "status.externalRef matches create on update" "${TAG_NAME}" "${UPD_TAG_NAME}" "${SNAP_UP#"${MV_RUN_DIR}"/}"
else
  mv_record update "status.externalRef is populated on update" FAIL "${SNAP_UP#"${MV_RUN_DIR}"/}" "status.externalRef is empty"
fi

mv_wait_http update tags "${TAGS_URL}" 200 15 || true
if [[ -f "${MV_RUN_DIR}/cloud/update-tags.json" ]]; then
  jq -e --arg tn "${TAG_NAME}" '[.tags[]? | select(.name==$tn)][0] // {}' "${MV_RUN_DIR}/cloud/update-tags.json" > "${MV_RUN_DIR}/cloud/update-tag.json" 2>/dev/null || echo '{}' > "${MV_RUN_DIR}/cloud/update-tag.json"
else
  echo '{}' > "${MV_RUN_DIR}/cloud/update-tag.json"
fi

if [[ -n "${UPD_TAG_NAME}" ]]; then
  WANT_UPD_VAL="$(jq -r '.spec.fields.testfield.stringValue // empty' "${SNAP_UP}")"
  mv_expect_jq update "cloud field stringValue updated to new spec" "${MV_RUN_DIR}/cloud/update-tag.json" '.fields.testfield.stringValue' "${WANT_UPD_VAL}"
  mv_expect_jq update "cloud tag template unchanged" "${MV_RUN_DIR}/cloud/update-tag.json" '.template' "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/tagTemplates/${TEMPLATE_ID}"
else
  mv_record update "cloud field stringValue updated to new spec" FAIL "${MV_RUN_DIR}/cloud/update-tag.json" "tag was not updated in GCP"
  mv_record update "cloud tag template unchanged" FAIL "${MV_RUN_DIR}/cloud/update-tag.json" "tag was not updated in GCP"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ -n "${UPD_TAG_NAME}" ]]; then
    mv_expect_jq update "functional check: updated tag retains templateDisplayName" \
      "${MV_RUN_DIR}/cloud/update-tag.json" '.templateDisplayName' "TestTagTemplate"
  else
    mv_record update "functional check: updated tag retains templateDisplayName" FAIL "${MV_RUN_DIR}/cloud/update-tag.json" "tag was not updated in GCP"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataCatalogTag "${TAG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataCatalogTag "${TAG_K8S}" 60 || true

start=$(date +%s)
while :; do
  mv_rest delete tags-after-delete GET "${TAGS_URL}" >/dev/null
  TAG_STILL_PRESENT="$(jq -r --arg tn "${TAG_NAME}" '[.tags[]? | select(.name==$tn)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-tags-after-delete.json" 2>/dev/null || true)"
  [[ -z "${TAG_STILL_PRESENT}" ]] && break
  (($(date +%s) - start > 30)) && break
  sleep 5
done
if [[ -z "${TAG_STILL_PRESENT}" ]]; then
  mv_record delete "tag no longer present on entry" PASS cloud/delete-tags-after-delete.json ""
else
  mv_record delete "tag no longer present on entry" FAIL cloud/delete-tags-after-delete.json "tag still present in ListTags"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_expect_eq delete "functional check: no tags remaining on entry after tag deletion" \
    "0" "$(jq -r '(.tags // []) | length' "${MV_RUN_DIR}/cloud/delete-tags-after-delete.json" 2>/dev/null || echo 0)" cloud/delete-tags-after-delete.json
fi

# Audit-log check: exactly one CreateTag, one UpdateTag, one DeleteTag
if [[ -n "${TAG_ID}" ]]; then
  mv_expect_audit delete audit-tag "tags/${TAG_ID}" "CreateTag,UpdateTag,DeleteTag" 30 || true
else
  mv_record delete "audit log write calls on tag" FAIL "cloud/delete-audit-tag.json" "tag was never created in GCP, no audit log entries"
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DataCatalogEntry "${ENTRY_K8S}" 60 || true
mv_wait_http_gone teardown entry-gone "${ENTRY_URL}" 30 || true

mv_delete teardown DataCatalogTagTemplate "${TEMPLATE_K8S}" 60 || true
mv_wait_http_gone teardown tagtemplate-gone "${TEMPLATE_URL}" 30 || true

mv_delete teardown DataCatalogEntryGroup "${EG_K8S}" 60 || true
mv_wait_http_gone teardown entrygroup-gone "${EG_URL}" 30 || true

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
