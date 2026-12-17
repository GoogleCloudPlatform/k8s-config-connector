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

# Human-style validation of the BackupDRRestoreTemplate controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/backupdrrestoretemplate/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the backupdrrestoretemplate-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (listing restore templates via gcloud/REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/backupdr/v1alpha1/backupdrrestoretemplate/backupdrrestoretemplate-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BackupDRRestoreTemplate
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

# Resource identifiers derived from fixture so out-of-band checks never ask KCC
TEMPLATE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
TEMPLATE_ID="${RESOURCE_ID:-${TEMPLATE_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

API_BASE="https://backupdr.googleapis.com/v1"
PARENT="projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
TEMPLATE_URL="${API_BASE}/${PARENT}/restoreTemplates/${TEMPLATE_ID}"
LIST_URL="${API_BASE}/${PARENT}/restoreTemplates"
EXPECTED_TEMPLATE_NAME="${PARENT}/restoreTemplates/${TEMPLATE_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get backupdrrestoretemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      :
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (restore template gone)" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (restore template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "could not verify (HTTP ${code}); check manually: gcloud backup-dr restore-templates describe ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (restore template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "HTTP ${code}; clean up manually: gcloud backup-dr restore-templates delete ${TEMPLATE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup backupdr.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
SNAP="$(mv_snapshot create BackupDRRestoreTemplate "${TEMPLATE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_PROJECT="$(jq -r '.spec.projectRef.external // empty' "${SNAP}")"
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_RESOURCE_TYPE="$(jq -r '.spec.resourceType // empty' "${SNAP}")"
WANT_SPEC_LABEL="$(jq -r '.spec.labels["test-label"] // empty' "${SNAP}")"
WANT_DATA_SOURCE="$(jq -r '.spec.backupSelectionConfig.dataSourceRef.external // empty' "${SNAP}")"
WANT_RESTORE_PROJECT="$(jq -r '.spec.restoreProperties.project // empty' "${SNAP}")"
WANT_RESTORE_ZONE="$(jq -r '.spec.restoreProperties.zone // empty' "${SNAP}")"
WANT_RESTORE_RES_NAME="$(jq -r '.spec.restoreProperties.resource.name // empty' "${SNAP}")"
WANT_RESTORE_RES_DESC="$(jq -r '.spec.restoreProperties.resource.description // empty' "${SNAP}")"

mv_wait_http create template "${TEMPLATE_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud name matches expected full resource name" "${MV_RUN_DIR}/cloud/create-template.json" '.name' "${EXPECTED_TEMPLATE_NAME}"

if [[ -n "${WANT_LOCATION}" ]]; then
  mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.name | split("/")[3])' "${WANT_LOCATION}"
fi
if [[ -n "${WANT_PROJECT}" ]]; then
  mv_expect_jq create "cloud project matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '(.name | split("/")[1])' "${WANT_PROJECT}"
fi
if [[ -n "${WANT_RESOURCE_ID}" ]]; then
  mv_expect_jq create "cloud resource ID matches spec.resourceID" "${MV_RUN_DIR}/cloud/create-template.json" '(.name | split("/")[5])' "${WANT_RESOURCE_ID}"
else
  WANT_NAME="$(jq -r '.metadata.name' "${SNAP}")"
  mv_expect_jq create "cloud resource ID matches metadata.name default" "${MV_RUN_DIR}/cloud/create-template.json" '(.name | split("/")[5])' "${WANT_NAME}"
fi
if [[ -n "${WANT_RESOURCE_TYPE}" ]]; then
  mv_expect_jq create "cloud resourceType matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.resourceType' "${WANT_RESOURCE_TYPE}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_SPEC_LABEL}" ]]; then
  mv_expect_jq create "cloud test-label label matches spec.labels" "${MV_RUN_DIR}/cloud/create-template.json" '.labels["test-label"]' "${WANT_SPEC_LABEL}"
fi
if [[ -n "${WANT_DATA_SOURCE}" ]]; then
  WANT_DS_SUFFIX="${WANT_DATA_SOURCE#projects/*/}"
  mv_expect_jq create "cloud backupSelectionConfig.dataSource matches spec vault and dataSource" \
    "${MV_RUN_DIR}/cloud/create-template.json" \
    "(.backupSelectionConfig.dataSource | endswith(\"${WANT_DS_SUFFIX}\") | tostring)" "true"
  ACTUAL_DS="$(jq -r '.backupSelectionConfig.dataSource // empty' "${MV_RUN_DIR}/cloud/create-template.json")"
  mv_record create "cloud dataSource" INFO cloud/create-template.json "${ACTUAL_DS}"
fi
if [[ -n "${WANT_RESTORE_PROJECT}" ]]; then
  mv_expect_jq create "cloud restoreProperties.project matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.restoreProperties.project' "${WANT_RESTORE_PROJECT}"
fi
if [[ -n "${WANT_RESTORE_ZONE}" ]]; then
  mv_expect_jq create "cloud restoreProperties.zone matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.restoreProperties.zone' "${WANT_RESTORE_ZONE}"
fi
if [[ -n "${WANT_RESTORE_RES_NAME}" ]]; then
  mv_expect_jq create "cloud restoreProperties.resource.name matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.restoreProperties.resource.name' "${WANT_RESTORE_RES_NAME}"
fi
if [[ -n "${WANT_RESTORE_RES_DESC}" ]]; then
  mv_expect_jq create "cloud restoreProperties.resource.description matches spec" "${MV_RUN_DIR}/cloud/create-template.json" '.restoreProperties.resource.description' "${WANT_RESTORE_RES_DESC}"
fi

STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-template.json")"
mv_record create "cloud state" INFO cloud/create-template.json "${STATE}"

# Out of band gcloud describe
mv_cli create gcloud-describe -- gcloud backup-dr restore-templates describe "${TEMPLATE_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_TEMPLATE_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_RESOURCE_TYPE}" ]]; then
  mv_expect_jq create "gcloud describe resourceType matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.resourceType' "${WANT_RESOURCE_TYPE}"
fi

# Functional check: ListRestoreTemplates via REST and gcloud
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud backup-dr restore-templates list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_TEMPLATE_NAME}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created restore template" PASS cloud/create-gcloud-list.json "found ${TEMPLATE_ID} in list"
  else
    mv_record create "gcloud list includes created restore template" FAIL cloud/create-gcloud-list.json "restore template ${TEMPLATE_ID} not found in list"
  fi

  LIST_CODE="$(mv_rest create rest-list GET "${LIST_URL}")"
  mv_expect_http create "REST GET list restoreTemplates returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg name "${EXPECTED_TEMPLATE_NAME}" '[.restoreTemplates[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  mv_expect_eq create "REST list restoreTemplates contains created template" "${EXPECTED_TEMPLATE_NAME}" "${FOUND_NAME}" cloud/create-rest-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
  SNAP="$(mv_snapshot update BackupDRRestoreTemplate "${TEMPLATE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  UPDATED_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  UPDATED_LABEL="$(jq -r '.spec.labels["test-label"] // empty' "${SNAP}")"
  UPDATED_ZONE="$(jq -r '.spec.restoreProperties.zone // empty' "${SNAP}")"
  UPDATED_RES_NAME="$(jq -r '.spec.restoreProperties.resource.name // empty' "${SNAP}")"
  UPDATED_RES_DESC="$(jq -r '.spec.restoreProperties.resource.description // empty' "${SNAP}")"

  mv_wait_http update template "${TEMPLATE_URL}" 200
  if [[ -n "${UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-template.json" '.description' "${UPDATED_DESCRIPTION}"
  fi
  if [[ -n "${UPDATED_LABEL}" ]]; then
    mv_expect_jq update "cloud test-label label updated to new spec" "${MV_RUN_DIR}/cloud/update-template.json" '.labels["test-label"]' "${UPDATED_LABEL}"
  fi
  if [[ -n "${UPDATED_ZONE}" ]]; then
    mv_expect_jq update "cloud restoreProperties.zone updated to new spec" "${MV_RUN_DIR}/cloud/update-template.json" '.restoreProperties.zone' "${UPDATED_ZONE}"
  fi
  if [[ -n "${UPDATED_RES_NAME}" ]]; then
    mv_expect_jq update "cloud restoreProperties.resource.name updated to new spec" "${MV_RUN_DIR}/cloud/update-template.json" '.restoreProperties.resource.name' "${UPDATED_RES_NAME}"
  fi
  if [[ -n "${UPDATED_RES_DESC}" ]]; then
    mv_expect_jq update "cloud restoreProperties.resource.description updated to new spec" "${MV_RUN_DIR}/cloud/update-template.json" '.restoreProperties.resource.description' "${UPDATED_RES_DESC}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-template.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-template.json")"
  mv_record update "createTime preserved across update" INFO cloud/update-template.json "${CREATE_T} -> ${UPDATE_T}"

  # Out of band gcloud describe after update
  mv_cli update gcloud-describe -- gcloud backup-dr restore-templates describe "${TEMPLATE_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${UPDATED_DESCRIPTION}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BackupDRRestoreTemplate "${TEMPLATE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BackupDRRestoreTemplate "${TEMPLATE_K8S}" 300
mv_wait_http delete template-gone "${TEMPLATE_URL}" 404

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-template "restoreTemplates/${TEMPLATE_ID}" \
    "CreateRestoreTemplate,UpdateRestoreTemplate,DeleteRestoreTemplate"
else
  mv_expect_audit delete audit-template "restoreTemplates/${TEMPLATE_ID}" \
    "CreateRestoreTemplate,DeleteRestoreTemplate"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud backup-dr restore-templates list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "${EXPECTED_TEMPLATE_NAME}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "restore template removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "restore template removed from gcloud list" FAIL cloud/delete-gcloud-list.json "template still listed in gcloud output"
  fi

  LIST_CODE="$(mv_rest delete rest-list-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST GET list restoreTemplates returns 200 after delete" 200 "${LIST_CODE}" "cloud/delete-rest-list-after-delete.json"
  FOUND_DELETED="$(jq -r --arg name "${EXPECTED_TEMPLATE_NAME}" '[.restoreTemplates[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list-after-delete.json")"
  mv_expect_eq delete "REST list restoreTemplates no longer contains deleted template" "" "${FOUND_DELETED}" cloud/delete-rest-list-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  :
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
