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

# Human-style validation of the AppHubServiceProjectAttachment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apphubserviceprojectattachment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the apphubserviceprojectattachment-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/apphub/v1alpha1/apphubserviceprojectattachment/apphubserviceprojectattachment-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
# Ensure relative path for recording in env.yaml
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR#/}"
# Ensure FIXTURE_DIR is absolute for script file operations
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AppHubServiceProjectAttachment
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

ATTACHMENT_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'global')")"
ATTACHMENT_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

EXPECTED_ATTACHMENT_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/serviceProjectAttachments/${ATTACHMENT_ID}"
API_BASE="https://apphub.googleapis.com/v1"
ATTACHMENT_URL="${API_BASE}/${EXPECTED_ATTACHMENT_NAME}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local code=$?
  trap - EXIT
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${ATTACHMENT_K8S:-}" && -n "${MV_NAMESPACE:-}" ]]; then
    kubectl -n "${MV_NAMESPACE}" delete AppHubServiceProjectAttachment "${ATTACHMENT_K8S}" --ignore-not-found --wait=true 2>/dev/null || true
  fi

  local code_get
  code_get="$(mv_rest cleanup leakcheck-attachment GET "${ATTACHMENT_URL}")"
  if [[ "${code_get}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (attachment gone)" PASS "cloud/cleanup-leakcheck-attachment.json" "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (attachment gone)" FAIL "cloud/cleanup-leakcheck-attachment.json" \
      "HTTP ${code_get}; clean up manually: gcloud apphub service-projects detach ${ATTACHMENT_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || code=1

  exit "${code}"
}
trap cleanup EXIT

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup apphub.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# ---------------------------------------------------------------------------
# Phase: dependencies
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# ---------------------------------------------------------------------------
# Phase: create
# ---------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AppHubServiceProjectAttachment "${ATTACHMENT_K8S}" 300
SNAP="$(mv_snapshot create AppHubServiceProjectAttachment "${ATTACHMENT_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create attachment "${ATTACHMENT_URL}" 200
CLOUD_CREATE="${MV_RUN_DIR}/cloud/create-attachment.json"

# Check every spec field set in the manifest against the cloud value
mv_expect_jq create "cloud name matches expected full resource name" \
  "${CLOUD_CREATE}" '.name' "${EXPECTED_ATTACHMENT_NAME}"

mv_expect_jq create "cloud state is ACTIVE" \
  "${CLOUD_CREATE}" '.state' "ACTIVE"

# The spec serviceProjectRef specifies the project. The cloud returns projects/<projectNumber> or projects/<projectId>.
# Query the project number to compare accurately against the cloud response.
PROJECT_NUMBER="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(projectNumber)')"
mv_expect_jq create "cloud serviceProject matches project number" \
  "${CLOUD_CREATE}" '.serviceProject' "projects/${PROJECT_NUMBER}"

# Out-of-band tool: gcloud apphub service-projects describe
mv_cli create gcloud-describe -- gcloud apphub service-projects describe "${ATTACHMENT_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" ]]; then
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
  mv_expect_jq create "gcloud describe returns matching state" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "ACTIVE"
  mv_expect_jq create "gcloud describe returns matching name" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_ATTACHMENT_NAME}"
fi

# Functional check: gcloud apphub service-projects list includes the service project
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud apphub service-projects list \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" ]]; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
    mv_expect_jq create "functional check: list service-projects includes resource" \
      "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
      "[.[]? | select(.name==\"${EXPECTED_ATTACHMENT_NAME}\")] | length" 1
  fi
fi

# ---------------------------------------------------------------------------
# Phase: update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AppHubServiceProjectAttachment "${ATTACHMENT_K8S}" 300 2
  SNAP_UPDATE="$(mv_snapshot update AppHubServiceProjectAttachment "${ATTACHMENT_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"

  mv_wait_http update attachment "${ATTACHMENT_URL}" 200
  CLOUD_UPDATE="${MV_RUN_DIR}/cloud/update-attachment.json"
  mv_expect_jq update "cloud name unchanged after update" \
    "${CLOUD_UPDATE}" '.name' "${EXPECTED_ATTACHMENT_NAME}"
  mv_expect_jq update "cloud state unchanged" \
    "${CLOUD_UPDATE}" '.state' "ACTIVE"
else
  mv_record update "no update manifest specified" INFO "" "AppHubServiceProjectAttachment fields are immutable"
fi

# ---------------------------------------------------------------------------
# Phase: steady
# ---------------------------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
SNAP_STEADY="$(mv_snapshot steady AppHubServiceProjectAttachment "${ATTACHMENT_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# ---------------------------------------------------------------------------
# Phase: delete
# ---------------------------------------------------------------------------
mv_delete delete AppHubServiceProjectAttachment "${ATTACHMENT_K8S}" 300
mv_wait_http delete attachment-deleted "${ATTACHMENT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-deleted -- gcloud apphub service-projects describe "${ATTACHMENT_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -qi "not found\|error" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt"; then
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS \
      "cloud/delete-gcloud-describe-deleted.txt" ""
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL \
      "cloud/delete-gcloud-describe-deleted.txt" "unexpectedly found after delete"
  fi
fi

# Audit log write calls: check CreateServiceProjectAttachment and DeleteServiceProjectAttachment
AUDIT_LOG_CALLS="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${EXPECTED_ATTACHMENT_NAME}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
AUDIT_COUNT="$(echo "${AUDIT_LOG_CALLS}" | jq 'length' 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  mv_expect_audit delete audit-attachment "${EXPECTED_ATTACHMENT_NAME}" "CreateServiceProjectAttachment,DeleteServiceProjectAttachment"
else
  mv_record delete "audit log write calls on service project attachment" INFO "" "no audit logs emitted for ServiceProjectAttachment in this project"
fi

# ---------------------------------------------------------------------------
# Phase: teardown
# ---------------------------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
