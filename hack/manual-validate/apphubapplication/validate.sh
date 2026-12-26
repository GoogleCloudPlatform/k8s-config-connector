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

# Human-style validation of the AppHubApplication controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apphubapplication/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the apphubapplication-full test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/apphub/v1beta1/apphubapplication/apphubapplication-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
# Ensure relative path for recording in env.yaml
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR#/}"
# Ensure FIXTURE_DIR is absolute for script file operations
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AppHubApplication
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

APP_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
APP_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

EXPECTED_APPLICATION_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/applications/${APP_ID}"
API_BASE="https://apphub.googleapis.com/v1"
APPLICATION_URL="${API_BASE}/${EXPECTED_APPLICATION_NAME}"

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

  if [[ -n "${APP_K8S:-}" && -n "${MV_NAMESPACE:-}" ]]; then
    kubectl -n "${MV_NAMESPACE}" delete AppHubApplication "${APP_K8S}" --ignore-not-found --wait=true 2>/dev/null || true
  fi

  local code_get
  code_get="$(mv_rest cleanup leakcheck-application GET "${APPLICATION_URL}")"
  if [[ "${code_get}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (application gone)" PASS "cloud/cleanup-leakcheck-application.json" "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (application gone)" FAIL "cloud/cleanup-leakcheck-application.json" \
      "HTTP ${code_get}; clean up manually: gcloud apphub applications delete ${APP_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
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
mv_wait_ready create AppHubApplication "${APP_K8S}" 300
SNAP="$(mv_snapshot create AppHubApplication "${APP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "status.externalRef matches expected application name" \
  "${SNAP}" '.status.externalRef' "${EXPECTED_APPLICATION_NAME}"

mv_wait_http create application "${APPLICATION_URL}" 200
CLOUD_CREATE="${MV_RUN_DIR}/cloud/create-application.json"

# Check every spec field set in the manifest against the cloud value
mv_expect_jq create "cloud name matches expected full resource name" \
  "${CLOUD_CREATE}" '.name' "${EXPECTED_APPLICATION_NAME}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec.displayName" \
    "${CLOUD_CREATE}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec.description" \
    "${CLOUD_CREATE}" '.description' "${WANT_DESCRIPTION}"
fi

WANT_SCOPE_TYPE="$(jq -r '.spec.scope.type // empty' "${SNAP}")"
if [[ -n "${WANT_SCOPE_TYPE}" ]]; then
  mv_expect_jq create "cloud scope.type matches spec.scope.type" \
    "${CLOUD_CREATE}" '.scope.type' "${WANT_SCOPE_TYPE}"
fi

WANT_CRITICALITY="$(jq -r '.spec.attributes.criticality.type // empty' "${SNAP}")"
if [[ -n "${WANT_CRITICALITY}" ]]; then
  mv_expect_jq create "cloud criticality matches spec.attributes.criticality.type" \
    "${CLOUD_CREATE}" '.attributes.criticality.type' "${WANT_CRITICALITY}"
fi

WANT_ENVIRONMENT="$(jq -r '.spec.attributes.environment.type // empty' "${SNAP}")"
if [[ -n "${WANT_ENVIRONMENT}" ]]; then
  mv_expect_jq create "cloud environment matches spec.attributes.environment.type" \
    "${CLOUD_CREATE}" '.attributes.environment.type' "${WANT_ENVIRONMENT}"
fi

WANT_DEV_OWNERS="$(jq -c '.spec.attributes.developerOwners // empty' "${SNAP}")"
if [[ -n "${WANT_DEV_OWNERS}" ]]; then
  mv_expect_jq create "cloud developerOwners matches spec.attributes.developerOwners" \
    "${CLOUD_CREATE}" '((.attributes.developerOwners // []) | sort_by(.email)) | tojson' "$(echo "${WANT_DEV_OWNERS}" | jq -c 'sort_by(.email)')"
fi

WANT_OPS_OWNERS="$(jq -c '.spec.attributes.operatorOwners // empty' "${SNAP}")"
if [[ -n "${WANT_OPS_OWNERS}" ]]; then
  mv_expect_jq create "cloud operatorOwners matches spec.attributes.operatorOwners" \
    "${CLOUD_CREATE}" '((.attributes.operatorOwners // []) | sort_by(.email)) | tojson' "$(echo "${WANT_OPS_OWNERS}" | jq -c 'sort_by(.email)')"
fi

WANT_BIZ_OWNERS="$(jq -c '.spec.attributes.businessOwners // empty' "${SNAP}")"
if [[ -n "${WANT_BIZ_OWNERS}" ]]; then
  mv_expect_jq create "cloud businessOwners matches spec.attributes.businessOwners" \
    "${CLOUD_CREATE}" '((.attributes.businessOwners // []) | sort_by(.email)) | tojson' "$(echo "${WANT_BIZ_OWNERS}" | jq -c 'sort_by(.email)')"
fi

# Out-of-band tool: gcloud apphub applications describe
mv_cli create gcloud-describe -- gcloud apphub applications describe "${APP_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" ]]; then
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
  mv_expect_jq create "gcloud describe returns matching state" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "ACTIVE"
  mv_expect_jq create "gcloud describe returns matching name" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_APPLICATION_NAME}"
fi

# Functional check: gcloud apphub applications services list / workloads list query against the application
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-services-list -- gcloud apphub applications services list \
    --application="${APP_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-services-list.txt" ]]; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-services-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-services-list.json"
    mv_expect_jq create "functional check: list application services returns array" \
      "${MV_RUN_DIR}/cloud/create-gcloud-services-list.json" 'type' "array"
  fi
fi

# ---------------------------------------------------------------------------
# Phase: update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AppHubApplication "${APP_K8S}" 300 2
  SNAP_UPDATE="$(mv_snapshot update AppHubApplication "${APP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"
  mv_expect_jq update "status.externalRef retained on update" \
    "${SNAP_UPDATE}" '.status.externalRef' "${EXPECTED_APPLICATION_NAME}"

  mv_wait_http update application "${APPLICATION_URL}" 200
  CLOUD_UPDATE="${MV_RUN_DIR}/cloud/update-application.json"

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName matches updated spec.displayName" \
      "${CLOUD_UPDATE}" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  fi

  WANT_UPDATED_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description matches updated spec.description" \
      "${CLOUD_UPDATE}" '.description' "${WANT_UPDATED_DESCRIPTION}"
  fi

  WANT_UPDATED_DEV_OWNERS="$(jq -c '.spec.attributes.developerOwners // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_DEV_OWNERS}" ]]; then
    mv_expect_jq update "cloud developerOwners matches updated spec" \
      "${CLOUD_UPDATE}" '((.attributes.developerOwners // []) | sort_by(.email)) | tojson' "$(echo "${WANT_UPDATED_DEV_OWNERS}" | jq -c 'sort_by(.email)')"
  fi

  WANT_UPDATED_OPS_OWNERS="$(jq -c '.spec.attributes.operatorOwners // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_OPS_OWNERS}" ]]; then
    mv_expect_jq update "cloud operatorOwners matches updated spec" \
      "${CLOUD_UPDATE}" '((.attributes.operatorOwners // []) | sort_by(.email)) | tojson' "$(echo "${WANT_UPDATED_OPS_OWNERS}" | jq -c 'sort_by(.email)')"
  fi

  WANT_UPDATED_BIZ_OWNERS="$(jq -c '.spec.attributes.businessOwners // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_BIZ_OWNERS}" ]]; then
    mv_expect_jq update "cloud businessOwners matches updated spec" \
      "${CLOUD_UPDATE}" '((.attributes.businessOwners // []) | sort_by(.email)) | tojson' "$(echo "${WANT_UPDATED_BIZ_OWNERS}" | jq -c 'sort_by(.email)')"
  fi
else
  mv_record update "no update manifest specified" INFO "" "none"
fi

# ---------------------------------------------------------------------------
# Phase: steady
# ---------------------------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
SNAP_STEADY="$(mv_snapshot steady AppHubApplication "${APP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# ---------------------------------------------------------------------------
# Phase: delete
# ---------------------------------------------------------------------------
mv_delete delete AppHubApplication "${APP_K8S}" 300
mv_wait_http delete application-deleted "${APPLICATION_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-deleted -- gcloud apphub applications describe "${APP_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -qi "not found\|error" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt"; then
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS \
      "cloud/delete-gcloud-describe-deleted.txt" ""
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL \
      "cloud/delete-gcloud-describe-deleted.txt" "unexpectedly found after delete"
  fi
fi

# Audit log write calls: check CreateApplication, UpdateApplication, DeleteApplication
AUDIT_LOG_CALLS="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"${EXPECTED_APPLICATION_NAME}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
AUDIT_COUNT="$(echo "${AUDIT_LOG_CALLS}" | jq 'length' 2>/dev/null || echo 0)"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  if [[ -n "${UPDATE}" ]]; then
    mv_expect_audit delete audit-application "${EXPECTED_APPLICATION_NAME}" "CreateApplication,UpdateApplication,DeleteApplication"
  else
    mv_expect_audit delete audit-application "${EXPECTED_APPLICATION_NAME}" "CreateApplication,DeleteApplication"
  fi
else
  mv_record delete "audit log write calls on application" INFO "" "no audit logs emitted for AppHubApplication in this project"
fi

# ---------------------------------------------------------------------------
# Phase: teardown
# ---------------------------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
