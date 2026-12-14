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

# Human-style validation of the SecurityCenterResourceValueConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/securitycenterresourcevalueconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the securitycenterresourcevalueconfig-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (SCC list resource value configs)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

# If TEST_ORG_ID is not set in the environment, discover it from the GCP project's parent.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/securitycenter/v1alpha1/securitycenterresourcevalueconfig/securitycenterresourcevalueconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SecurityCenterResourceValueConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID:-none}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to wait for a resource to be deleted when Cloud Resource Manager API returns 403 or 404.
# Resource Manager v3 returns HTTP 403 PERMISSION_DENIED ("or it may not exist") on deleted tagValues/tagKeys.
mv_wait_http_gone() {
  local phase="$1" label="$2" url="$3" timeout="${4:-120}" start code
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

# Pre-render manifests to derive resource names
# Note: lib.sh mv_render substitutes ${TEST_ORG_ID} with "${TEST_ORG_ID}".
# In YAML string values like organizations/${TEST_ORG_ID}, that produces organizations/"123",
# which causes YAML parse errors. Strip redundant quotes around TEST_ORG_ID.
render_manifest() {
  local src="$1" name="$2" rendered
  rendered="$(mv_render "${src}" "${name}")"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${rendered}"
  fi
  echo "${rendered}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
RVC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
TAG_KEY_K8S="tagstagkey-${MV_UNIQUE_ID}"
TAG_VAL1_K8S="tagstagvalue1-${MV_UNIQUE_ID}"
TAG_VAL2_K8S="tagstagvalue2-${MV_UNIQUE_ID}"

SCC_V1="https://securitycenter.googleapis.com/v1"
PARENT_ORG="organizations/${TEST_ORG_ID}"
RVC_NAME="${PARENT_ORG}/resourceValueConfigs/${RVC_K8S}"
RVC_URL="${SCC_V1}/${RVC_NAME}"
LIST_URL="${SCC_V1}/${PARENT_ORG}/resourceValueConfigs"

TAG_KEY_ID=""
TAG_VAL1_ID=""
TAG_VAL2_ID=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get securitycenterresourcevalueconfig "${RVC_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup SecurityCenterResourceValueConfig "${RVC_K8S}" 300
    mv_kubectl get tagstagvalue "${TAG_VAL1_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagValue "${TAG_VAL1_K8S}" 300
    mv_kubectl get tagstagvalue "${TAG_VAL2_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagValue "${TAG_VAL2_K8S}" 300
    mv_kubectl get tagstagkey "${TAG_KEY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup TagsTagKey "${TAG_KEY_K8S}" 300
  fi

  local code
  code="$(mv_rest cleanup leakcheck-rvc GET "${RVC_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (resourceValueConfig gone)" PASS cloud/cleanup-leakcheck-rvc.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (resourceValueConfig gone)" FAIL cloud/cleanup-leakcheck-rvc.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${RVC_URL}"
  else
    mv_record cleanup "no leaked GCP resources (resourceValueConfig gone)" FAIL cloud/cleanup-leakcheck-rvc.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${RVC_URL}"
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
mv_enable_apis setup cloudresourcemanager.googleapis.com securitycenter.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps TagsTagKey "${TAG_KEY_K8S}" 300
  mv_wait_ready deps TagsTagValue "${TAG_VAL1_K8S}" 300
  mv_wait_ready deps TagsTagValue "${TAG_VAL2_K8S}" 300

  SNAP_KEY="$(mv_snapshot deps TagsTagKey "${TAG_KEY_K8S}")"
  TAG_KEY_ID="$(jq -r '.status.name // (.status.externalRef // "" | split("/")[1]) // empty' "${SNAP_KEY}")"
  mv_record deps "tagKey id" INFO "${SNAP_KEY#"${MV_RUN_DIR}"/}" "${TAG_KEY_ID}"

  SNAP_VAL1="$(mv_snapshot deps TagsTagValue "${TAG_VAL1_K8S}")"
  TAG_VAL1_ID="$(jq -r '.status.name // (.status.externalRef // "" | split("/")[1]) // empty' "${SNAP_VAL1}")"
  mv_record deps "tagValue1 id" INFO "${SNAP_VAL1#"${MV_RUN_DIR}"/}" "${TAG_VAL1_ID}"

  SNAP_VAL2="$(mv_snapshot deps TagsTagValue "${TAG_VAL2_K8S}")"
  TAG_VAL2_ID="$(jq -r '.status.name // (.status.externalRef // "" | split("/")[1]) // empty' "${SNAP_VAL2}")"
  mv_record deps "tagValue2 id" INFO "${SNAP_VAL2#"${MV_RUN_DIR}"/}" "${TAG_VAL2_ID}"

  # Out of band checks via REST
  if [[ -n "${TAG_KEY_ID}" ]]; then
    mv_wait_http deps tagkey "https://cloudresourcemanager.googleapis.com/v3/tagKeys/${TAG_KEY_ID}" 200
  fi
  if [[ -n "${TAG_VAL1_ID}" ]]; then
    mv_wait_http deps tagvalue1 "https://cloudresourcemanager.googleapis.com/v3/tagValues/${TAG_VAL1_ID}" 200
  fi
  if [[ -n "${TAG_VAL2_ID}" ]]; then
    mv_wait_http deps tagvalue2 "https://cloudresourcemanager.googleapis.com/v3/tagValues/${TAG_VAL2_ID}" 200
  fi

  # Out of band CLI describe checks
  mv_cli deps describe-tagkey -- gcloud resource-manager tags keys describe "${GCP_PROJECT_ID}/kmax${MV_UNIQUE_ID}" --format=json || true
  mv_cli deps describe-tagval1 -- gcloud resource-manager tags values describe "${GCP_PROJECT_ID}/kmax${MV_UNIQUE_ID}/vmax1${MV_UNIQUE_ID}" --format=json || true
  mv_cli deps describe-tagval2 -- gcloud resource-manager tags values describe "${GCP_PROJECT_ID}/kmax${MV_UNIQUE_ID}/vmax2${MV_UNIQUE_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecurityCenterResourceValueConfig "${RVC_K8S}" 300
SNAP="$(mv_snapshot create SecurityCenterResourceValueConfig "${RVC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Read applied spec fields for comparison
WANT_RESOURCE_VALUE="$(jq -r '.spec.resourceValue' "${SNAP}")"
WANT_RESOURCE_TYPE="$(jq -r '.spec.resourceType' "${SNAP}")"
WANT_SCOPE="$(jq -r '.spec.scope' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description' "${SNAP}")"
WANT_CLOUD_PROVIDER="$(jq -r '.spec.cloudProvider' "${SNAP}")"
WANT_LABELS="$(jq -c '.spec.resourceLabelsSelector // empty' "${SNAP}")"
WANT_SDP_HIGH="$(jq -r '.spec.sensitiveDataProtectionMapping.highSensitivityMapping // empty' "${SNAP}")"
WANT_SDP_MED="$(jq -r '.spec.sensitiveDataProtectionMapping.mediumSensitivityMapping // empty' "${SNAP}")"
WANT_TAG_COUNT="$(jq -r '(.spec.tagValues // []) | length' "${SNAP}")"

mv_wait_http create rvc "${RVC_URL}" 200
mv_expect_jq create "cloud resourceValue matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.resourceValue' "${WANT_RESOURCE_VALUE}"
mv_expect_jq create "cloud resourceType matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.resourceType' "${WANT_RESOURCE_TYPE}"
mv_expect_jq create "cloud scope matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.scope' "${WANT_SCOPE}"
mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.description' "${WANT_DESCRIPTION}"
mv_expect_jq create "cloud cloudProvider matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.cloudProvider' "${WANT_CLOUD_PROVIDER}"

GOT_LABELS="$(jq -c '.resourceLabelsSelector // empty' "${MV_RUN_DIR}/cloud/create-rvc.json")"
mv_expect_eq create "cloud resourceLabelsSelector matches spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-rvc.json

mv_expect_jq create "cloud highSensitivityMapping matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.sensitiveDataProtectionMapping.highSensitivityMapping' "${WANT_SDP_HIGH}"
mv_expect_jq create "cloud mediumSensitivityMapping matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '.sensitiveDataProtectionMapping.mediumSensitivityMapping' "${WANT_SDP_MED}"

mv_expect_jq create "cloud tagValues count matches spec" "${MV_RUN_DIR}/cloud/create-rvc.json" '(.tagValues // []) | length' "${WANT_TAG_COUNT}"
if [[ -n "${TAG_VAL1_ID:-}" ]]; then
  mv_expect_jq create "cloud tagValues contains tagValue1" "${MV_RUN_DIR}/cloud/create-rvc.json" '[(.tagValues[]? // "") | contains("'"${TAG_VAL1_ID}"'")] | any' "true"
fi
if [[ -n "${TAG_VAL2_ID:-}" ]]; then
  mv_expect_jq create "cloud tagValues contains tagValue2" "${MV_RUN_DIR}/cloud/create-rvc.json" '[(.tagValues[]? // "") | contains("'"${TAG_VAL2_ID}"'")] | any' "true"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest create list-rvc GET "${LIST_URL}"
  mv_expect_jq create "functional check: list resourceValueConfigs includes new config" \
    "${MV_RUN_DIR}/cloud/create-list-rvc.json" \
    '[(.resourceValueConfigs[]? | select(.name=="'"${RVC_NAME}"'"))] | length' "1"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SecurityCenterResourceValueConfig "${RVC_K8S}" 300
  SNAP="$(mv_snapshot update SecurityCenterResourceValueConfig "${RVC_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update rvc "${RVC_URL}" 200

  # Check updated mutable fields
  WANT_UPDATED_VALUE="$(jq -r '.spec.resourceValue' "${SNAP}")"
  mv_expect_jq update "cloud resourceValue updated to new spec" "${MV_RUN_DIR}/cloud/update-rvc.json" '.resourceValue' "${WANT_UPDATED_VALUE}"

  WANT_UPDATED_DESC="$(jq -r '.spec.description' "${SNAP}")"
  mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-rvc.json" '.description' "${WANT_UPDATED_DESC}"

  WANT_UPDATED_LABELS="$(jq -c '.spec.resourceLabelsSelector // empty' "${SNAP}")"
  GOT_UPDATED_LABELS="$(jq -c '.resourceLabelsSelector // empty' "${MV_RUN_DIR}/cloud/update-rvc.json")"
  mv_expect_eq update "cloud resourceLabelsSelector updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-rvc.json

  WANT_UPDATED_SDP_HIGH="$(jq -r '.spec.sensitiveDataProtectionMapping.highSensitivityMapping // empty' "${SNAP}")"
  WANT_UPDATED_SDP_MED="$(jq -r '.spec.sensitiveDataProtectionMapping.mediumSensitivityMapping // empty' "${SNAP}")"
  mv_expect_jq update "cloud highSensitivityMapping updated to new spec" "${MV_RUN_DIR}/cloud/update-rvc.json" '.sensitiveDataProtectionMapping.highSensitivityMapping' "${WANT_UPDATED_SDP_HIGH}"
  mv_expect_jq update "cloud mediumSensitivityMapping updated to new spec" "${MV_RUN_DIR}/cloud/update-rvc.json" '.sensitiveDataProtectionMapping.mediumSensitivityMapping' "${WANT_UPDATED_SDP_MED}"

  # Unchanged fields intact
  mv_expect_jq update "cloud resourceType unchanged" "${MV_RUN_DIR}/cloud/update-rvc.json" '.resourceType' "${WANT_RESOURCE_TYPE}"
  mv_expect_jq update "cloud scope unchanged" "${MV_RUN_DIR}/cloud/update-rvc.json" '.scope' "${WANT_SCOPE}"
  mv_expect_jq update "cloud tagValues count unchanged" "${MV_RUN_DIR}/cloud/update-rvc.json" '(.tagValues // []) | length' "${WANT_TAG_COUNT}"

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-rvc.json")"
  UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-rvc.json")"
  mv_expect_eq update "createTime preserved across update" "${CREATE_T}" "${UPDATE_T}" cloud/update-rvc.json

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_rest update list-rvc GET "${LIST_URL}"
    mv_expect_jq update "functional check: list resourceValueConfigs reflects updated description" \
      "${MV_RUN_DIR}/cloud/update-list-rvc.json" \
      '[(.resourceValueConfigs[]? | select(.name=="'"${RVC_NAME}"'").description)] | first' "${WANT_UPDATED_DESC}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SecurityCenterResourceValueConfig "${RVC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecurityCenterResourceValueConfig "${RVC_K8S}" 300
mv_wait_http delete rvc-gone "${RVC_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest delete list-rvc GET "${LIST_URL}"
  mv_expect_jq delete "functional check: deleted config no longer in list" \
    "${MV_RUN_DIR}/cloud/delete-list-rvc.json" \
    '[(.resourceValueConfigs[]? | select(.name=="'"${RVC_NAME}"'"))] | length' "0"
fi

# Cloud Audit Logs check
# Note: SecurityCenterResourceValueConfig is an organization-scoped resource (organizations/{org}/resourceValueConfigs/{id}).
# Activity audit logs for organization-scoped resources are written to the organization audit log,
# which may not be visible in project-scoped audit logs when using project credentials.
# We attempt to read audit log entries from project activity logs if forwarded.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${RVC_K8S}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-rvc.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit-rvc.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on ${RVC_K8S}" \
    "BatchCreateResourceValueConfigs,UpdateResourceValueConfig,DeleteResourceValueConfig" \
    "${AUDIT_CALLS}" "cloud/delete-audit-rvc.json"
else
  mv_record delete "audit log write calls on ${RVC_K8S}" INFO "cloud/delete-audit-rvc.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_delete teardown TagsTagValue "${TAG_VAL1_K8S}" 300
  if [[ -n "${TAG_VAL1_ID:-}" ]]; then
    mv_wait_http_gone teardown tagvalue1-gone "https://cloudresourcemanager.googleapis.com/v3/tagValues/${TAG_VAL1_ID}"
  fi

  mv_delete teardown TagsTagValue "${TAG_VAL2_K8S}" 300
  if [[ -n "${TAG_VAL2_ID:-}" ]]; then
    mv_wait_http_gone teardown tagvalue2-gone "https://cloudresourcemanager.googleapis.com/v3/tagValues/${TAG_VAL2_ID}"
  fi

  mv_delete teardown TagsTagKey "${TAG_KEY_K8S}" 300
  if [[ -n "${TAG_KEY_ID:-}" ]]; then
    mv_wait_http_gone teardown tagkey-gone "https://cloudresourcemanager.googleapis.com/v3/tagKeys/${TAG_KEY_ID}"
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
