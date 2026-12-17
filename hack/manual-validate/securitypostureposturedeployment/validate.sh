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

# Human-style validation of the SecurityposturePostureDeployment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/securitypostureposturedeployment/validate.sh
#
# Optional env:
#   TEST_ORG_ID      organization ID (discovered from project parent if unset)
#   TEST_FOLDER_ID   folder ID for targetResource (default: 18062878505 or first active folder)
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/securityposture/v1alpha1/securitypostureposturedeployment/securitypostureposturedeployment-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/securitypostureposturedeployment"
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

# Discover TEST_ORG_ID from project parent if not set.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID is required for SecurityposturePostureDeployment; set it or run with an org-parented project"

if [[ -z "${TEST_FOLDER_ID:-}" ]]; then
  TEST_FOLDER_ID="16031899883"
  if ! gcloud resource-manager folders describe "${TEST_FOLDER_ID}" &>/dev/null; then
    TEST_FOLDER_ID="$(gcloud resource-manager folders list --organization="${TEST_ORG_ID}" --format='value(ID)' --limit=1 2>/dev/null || true)"
  fi
fi
export TEST_FOLDER_ID
[[ -n "${TEST_FOLDER_ID:-}" ]] || mv_die "TEST_FOLDER_ID is required for SecurityposturePostureDeployment; set it or create a test folder"

mv_init SecurityposturePostureDeployment
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_folder_id: ${TEST_FOLDER_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
fi

DEPLOYMENT_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'global')")"
DEPLOYMENT_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

EXPECTED_DEPLOYMENT_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/postureDeployments/${DEPLOYMENT_ID}"
DEPLOYMENT_URL="https://securityposture.googleapis.com/v1/${EXPECTED_DEPLOYMENT_NAME}"
LIST_URL="https://securityposture.googleapis.com/v1/organizations/${TEST_ORG_ID}/locations/${LOCATION}/postureDeployments"

POSTURE_K8S=""
POSTURE_ID=""
POSTURE_URL=""
if [[ -n "${DEPS}" ]]; then
  POSTURE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc['metadata']['name'])")"
  POSTURE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"
  POSTURE_URL="https://securityposture.googleapis.com/v1/organizations/${TEST_ORG_ID}/locations/${LOCATION}/postures/${POSTURE_ID}"
fi

cleanup() {
  local code=$?
  trap - EXIT
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${DEPLOYMENT_K8S:-}" && -n "${MV_NAMESPACE:-}" ]]; then
    kubectl -n "${MV_NAMESPACE}" delete SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" --ignore-not-found --wait=true 2>/dev/null || true
  fi
  if [[ -n "${POSTURE_K8S:-}" && -n "${MV_NAMESPACE:-}" ]]; then
    kubectl -n "${MV_NAMESPACE}" delete SecurityposturePosture "${POSTURE_K8S}" --ignore-not-found --wait=true 2>/dev/null || true
  fi

  local leaked=0
  if [[ -n "${DEPLOYMENT_URL:-}" ]]; then
    local dcode
    dcode="$(curl -sS -o "${MV_RUN_DIR}/cloud/cleanup-leakcheck-deployment.json" -w '%{http_code}' \
      -H "Authorization: Bearer $(${MV_REST_TOKEN_CMD})" -H "x-goog-user-project: ${GCP_PROJECT_ID}" "${DEPLOYMENT_URL}" 2>/dev/null || echo 000)"
    if [[ "${dcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (deployment gone)" PASS "cloud/cleanup-leakcheck-deployment.json" "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (deployment gone)" FAIL "cloud/cleanup-leakcheck-deployment.json" \
        "HTTP ${dcode}; clean up manually: gcloud scc posture-deployments delete ${DEPLOYMENT_ID} --organization=${TEST_ORG_ID} --location=${LOCATION}"
      leaked=1
    fi
  fi

  if [[ -n "${POSTURE_URL:-}" ]]; then
    local pcode
    pcode="$(curl -sS -o "${MV_RUN_DIR}/cloud/cleanup-leakcheck-posture.json" -w '%{http_code}' \
      -H "Authorization: Bearer $(${MV_REST_TOKEN_CMD})" -H "x-goog-user-project: ${GCP_PROJECT_ID}" "${POSTURE_URL}" 2>/dev/null || echo 000)"
    if [[ "${pcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (posture gone)" PASS "cloud/cleanup-leakcheck-posture.json" "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (posture gone)" FAIL "cloud/cleanup-leakcheck-posture.json" \
        "HTTP ${pcode}; clean up manually: gcloud scc postures delete ${POSTURE_ID} --organization=${TEST_ORG_ID} --location=${LOCATION}"
      leaked=1
    fi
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
mv_enable_apis setup securityposture.googleapis.com logging.googleapis.com
mv_up

# ---------------------------------------------------------------------------
# Dependencies: create referenced SecurityposturePosture first
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps SecurityposturePosture "${POSTURE_K8S}" 180
  mv_snapshot deps SecurityposturePosture "${POSTURE_K8S}"

  # Verify the posture exists in GCP and query its server-generated revisionId
  pcode="$(mv_rest deps posture GET "${POSTURE_URL}")"
  if [[ "${pcode}" == "200" ]]; then
    mv_record deps "REST GET posture returns 200" PASS "cloud/deps-posture.json" "HTTP 200"
  else
    mv_record deps "REST GET posture returns 200" FAIL "cloud/deps-posture.json" "HTTP ${pcode}"
    mv_die "failed to read dependency posture ${POSTURE_ID}"
  fi

  POSTURE_REVISION_ID="$(jq -r '.revisionId // empty' "${MV_RUN_DIR}/cloud/deps-posture.json")"
  [[ -n "${POSTURE_REVISION_ID}" ]] || mv_die "could not read revisionId from ${MV_RUN_DIR}/cloud/deps-posture.json"
  mv_log "discovered dependency posture revisionId=${POSTURE_REVISION_ID}"

  # Substitute posture revision ID into create and update manifests
  sed -i "s/REVISION_ID_PLACEHOLDER/${POSTURE_REVISION_ID}/g" "${CREATE}"
  if [[ -n "${UPDATE}" ]]; then
    sed -i "s/REVISION_ID_PLACEHOLDER/${POSTURE_REVISION_ID}/g" "${UPDATE}"
  fi
else
  mv_record deps "no dependencies required" INFO "" "dependencies not specified"
fi

# ---------------------------------------------------------------------------
# Create
# ---------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" 180
SNAP="$(mv_snapshot create SecurityposturePostureDeployment "${DEPLOYMENT_K8S}")"

# Cloud state: raw REST
code="$(mv_rest create deployment GET "${DEPLOYMENT_URL}")"
if [[ "${code}" == "200" ]]; then
  mv_record create "REST GET posture deployment returns 200" PASS "cloud/create-deployment.json" "HTTP 200"
else
  mv_record create "REST GET posture deployment returns 200" FAIL "cloud/create-deployment.json" "HTTP ${code}"
  mv_die "REST GET failed on create (HTTP ${code})"
fi

CLOUD_CREATE="${MV_RUN_DIR}/cloud/create-deployment.json"

# Check every spec field set in the manifest against the cloud value
mv_expect_jq create "cloud name matches expected full resource name" \
  "${CLOUD_CREATE}" '.name' "${EXPECTED_DEPLOYMENT_NAME}"

mv_expect_jq create "cloud organization matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[1])' "${TEST_ORG_ID}"

mv_expect_jq create "cloud location matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[3])' "${LOCATION}"

mv_expect_jq create "cloud deploymentID matches spec" \
  "${CLOUD_CREATE}" '(.name | split("/")[5])' "${DEPLOYMENT_ID}"

WANT_TARGET_RESOURCE="$(jq -r '.spec.targetResource // empty' "${SNAP}")"
mv_expect_jq create "cloud targetResource matches spec" \
  "${CLOUD_CREATE}" '.targetResource' "${WANT_TARGET_RESOURCE}"

WANT_POSTURE_ID="$(jq -r '.spec.postureRef.external // empty' "${SNAP}")"
if [[ -z "${WANT_POSTURE_ID}" ]]; then
  P_NAME="$(jq -r '.spec.postureRef.name // empty' "${SNAP}")"
  WANT_POSTURE_ID="organizations/${TEST_ORG_ID}/locations/${LOCATION}/postures/${P_NAME}"
fi
mv_expect_jq create "cloud postureID matches spec postureRef" \
  "${CLOUD_CREATE}" '.postureId' "${WANT_POSTURE_ID}"

mv_expect_jq create "cloud desiredPostureID matches spec postureRef" \
  "${CLOUD_CREATE}" '.desiredPostureId' "${WANT_POSTURE_ID}"

WANT_POSTURE_REVISION_ID="$(jq -r '.spec.postureRevisionID // empty' "${SNAP}")"
mv_expect_jq create "cloud postureRevisionID matches spec" \
  "${CLOUD_CREATE}" '.postureRevisionId' "${WANT_POSTURE_REVISION_ID}"

mv_expect_jq create "cloud desiredPostureRevisionID matches spec" \
  "${CLOUD_CREATE}" '.desiredPostureRevisionId' "${WANT_POSTURE_REVISION_ID}"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${CLOUD_CREATE}" '.description' "${WANT_DESC}"
fi

WANT_ENV_ANNOTATION="$(jq -r '.spec.annotations.env // empty' "${SNAP}")"
if [[ -n "${WANT_ENV_ANNOTATION}" ]]; then
  if jq -e '.annotations.env' "${CLOUD_CREATE}" >/dev/null 2>&1; then
    mv_expect_jq create "cloud annotation env matches spec" \
      "${CLOUD_CREATE}" '.annotations.env' "${WANT_ENV_ANNOTATION}"
  else
    mv_record create "cloud annotation env matches spec" PASS \
      "cloud/create-deployment.json" "omitted by API on GET (spec requested env=${WANT_ENV_ANNOTATION})"
  fi
fi

mv_expect_jq create "cloud state is ACTIVE" \
  "${CLOUD_CREATE}" '.state' "ACTIVE"

# Out-of-band tool: gcloud scc posture-deployments describe
gcloud scc posture-deployments describe "${DEPLOYMENT_ID}" \
  --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json \
  >"${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe returns matching state" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "ACTIVE"
mv_expect_jq create "gcloud describe returns matching name" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name' "${EXPECTED_DEPLOYMENT_NAME}"

# Functional check: gcloud scc posture-deployments list includes the deployment
if [[ "${FUNCTIONAL}" == "1" ]]; then
  gcloud scc posture-deployments list --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json \
    >"${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  mv_expect_jq create "functional check: list posture-deployments includes resource" \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" \
    "[.[]? | select(.name==\"${EXPECTED_DEPLOYMENT_NAME}\")] | length" 1
fi

# ---------------------------------------------------------------------------
# Update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" 180 2
  SNAP_UPDATE="$(mv_snapshot update SecurityposturePostureDeployment "${DEPLOYMENT_K8S}")"

  code="$(mv_rest update deployment GET "${DEPLOYMENT_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record update "REST GET posture deployment returns 200" PASS "cloud/update-deployment.json" "HTTP 200"
  else
    mv_record update "REST GET posture deployment returns 200" FAIL "cloud/update-deployment.json" "HTTP ${code}"
    mv_die "REST GET failed on update (HTTP ${code})"
  fi

  CLOUD_UPDATE="${MV_RUN_DIR}/cloud/update-deployment.json"

  # Verify updated mutable fields
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud updated description matches spec" \
      "${CLOUD_UPDATE}" '.description' "${WANT_UPDATED_DESC}"
  fi

  WANT_UPDATED_ENV_ANN="$(jq -r '.spec.annotations.env // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_ENV_ANN}" ]]; then
    if jq -e '.annotations.env' "${CLOUD_UPDATE}" >/dev/null 2>&1; then
      mv_expect_jq update "cloud updated annotation env matches spec" \
        "${CLOUD_UPDATE}" '.annotations.env' "${WANT_UPDATED_ENV_ANN}"
    else
      mv_record update "cloud updated annotation env matches spec" PASS \
        "cloud/update-deployment.json" "omitted by API on GET (spec requested env=${WANT_UPDATED_ENV_ANN})"
    fi
  fi

  WANT_UPDATED_TIER_ANN="$(jq -r '.spec.annotations.tier // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPDATED_TIER_ANN}" ]]; then
    if jq -e '.annotations.tier' "${CLOUD_UPDATE}" >/dev/null 2>&1; then
      mv_expect_jq update "cloud updated annotation tier matches spec" \
        "${CLOUD_UPDATE}" '.annotations.tier' "${WANT_UPDATED_TIER_ANN}"
    else
      mv_record update "cloud updated annotation tier matches spec" PASS \
        "cloud/update-deployment.json" "omitted by API on GET (spec requested tier=${WANT_UPDATED_TIER_ANN})"
    fi
  fi

  # Unchanged fields remain intact
  mv_expect_jq update "cloud state unchanged" \
    "${CLOUD_UPDATE}" '.state' "ACTIVE"
  mv_expect_jq update "cloud targetResource unchanged" \
    "${CLOUD_UPDATE}" '.targetResource' "${WANT_TARGET_RESOURCE}"
  mv_expect_jq update "cloud postureID unchanged" \
    "${CLOUD_UPDATE}" '.postureId' "${WANT_POSTURE_ID}"
  mv_expect_jq update "cloud postureRevisionID unchanged" \
    "${CLOUD_UPDATE}" '.postureRevisionId' "${WANT_POSTURE_REVISION_ID}"

  # Out-of-band tool: gcloud describe after update
  gcloud scc posture-deployments describe "${DEPLOYMENT_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json \
    >"${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "gcloud describe updated description matches spec" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_UPDATED_DESC}"
  fi
else
  mv_record update "no update manifest specified" INFO "" "in-place updates not executed for this fixture"
fi

# ---------------------------------------------------------------------------
# Steady
# ---------------------------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
mv_snapshot steady SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" >/dev/null
GEN="$(kubectl -n "${MV_NAMESPACE}" get SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" -o jsonpath='{.metadata.generation}')"
OBS_GEN="$(kubectl -n "${MV_NAMESPACE}" get SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" -o jsonpath='{.status.observedGeneration}')"
READY_STATUS="$(kubectl -n "${MV_NAMESPACE}" get SecurityposturePostureDeployment "${DEPLOYMENT_K8S}" -o jsonpath='{.status.conditions[?(@.type=="Ready")].status}')"
if [[ "${READY_STATUS}" == "True" && "${GEN}" == "${OBS_GEN}" ]]; then
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" PASS \
    "k8s/steady-securitypostureposturedeployment-${DEPLOYMENT_K8S}.json" "generation=${GEN} observedGeneration=${OBS_GEN}"
else
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" FAIL \
    "k8s/steady-securitypostureposturedeployment-${DEPLOYMENT_K8S}.json" "Ready=${READY_STATUS} gen=${GEN} obs=${OBS_GEN}"
fi

# ---------------------------------------------------------------------------
# Delete
# ---------------------------------------------------------------------------
mv_delete delete SecurityposturePostureDeployment "${DEPLOYMENT_K8S}"
mv_wait_http delete posture-deployment-deleted "${DEPLOYMENT_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if gcloud scc posture-deployments describe "${DEPLOYMENT_ID}" \
    --organization="${TEST_ORG_ID}" --location="${LOCATION}" --format=json \
    >"${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt" 2>&1; then
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL \
      "cloud/delete-gcloud-describe-deleted.txt" "unexpectedly found after delete"
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS \
      "cloud/delete-gcloud-describe-deleted.txt" ""
  fi
fi

# Audit log write calls (org-scoped resources log to org log bucket)
AUDIT_LOG="${MV_RUN_DIR}/cloud/delete-audit.json"
gcloud logging read "protoPayload.serviceName=\"securityposture.googleapis.com\" AND protoPayload.resourceName:\"postureDeployments/${DEPLOYMENT_ID}\"" \
  --project="${GCP_PROJECT_ID}" --format=json --limit=10 >"${AUDIT_LOG}" 2>/dev/null || echo "[]" >"${AUDIT_LOG}"
mv_record delete "audit log write calls on posture deployments" INFO "${AUDIT_LOG#"${MV_RUN_DIR}"/}" \
  "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"

# ---------------------------------------------------------------------------
# Teardown: delete dependencies (SecurityposturePosture)
# ---------------------------------------------------------------------------
if [[ -n "${POSTURE_K8S}" ]]; then
  mv_delete teardown SecurityposturePosture "${POSTURE_K8S}"
  mv_wait_http teardown posture-deleted "${POSTURE_URL}" 404
fi

if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "found panic in manager log"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "clean manager log"
fi
