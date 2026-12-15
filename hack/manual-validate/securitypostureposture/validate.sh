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

# Human-style validation of the SecurityposturePosture controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/securitypostureposture/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the securitypostureposture-maximal test fixture)
#   FUNCTIONAL=1     run functional checks (gcloud scc postures describe, list-revisions, list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/securityposture/v1alpha1/securitypostureposture/securitypostureposture-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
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
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID is required for SecurityposturePosture; set it or run with an org-parented project"

mv_init SecurityposturePosture
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests.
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

# Resource identifiers derived from fixture manifests.
POSTURE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
POSTURE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'global')")"

EXPECTED_POSTURE_NAME="organizations/${TEST_ORG_ID}/locations/${LOCATION}/postures/${POSTURE_ID}"
POSTURE_URL="https://securityposture.googleapis.com/v1/${EXPECTED_POSTURE_NAME}"
LIST_URL="https://securityposture.googleapis.com/v1/organizations/${TEST_ORG_ID}/locations/${LOCATION}/postures"

# Helper to strip mv_cli command and exit_code lines to get pure JSON.
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${POSTURE_K8S:-}" ]]; then
      mv_kubectl get securitypostureposture "${POSTURE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup SecurityposturePosture "${POSTURE_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-posture GET "${POSTURE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (posture gone)" PASS cloud/cleanup-leakcheck-posture.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (posture gone)" FAIL cloud/cleanup-leakcheck-posture.json \
      "could not verify (HTTP ${code}); check manually: gcloud scc postures describe ${EXPECTED_POSTURE_NAME}"
  else
    mv_record cleanup "no leaked GCP resources (posture gone)" FAIL cloud/cleanup-leakcheck-posture.json \
      "HTTP ${code}; clean up manually: gcloud scc postures delete ${EXPECTED_POSTURE_NAME}"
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

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup securityposture.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "no dependencies required for SecurityposturePosture" INFO "" "resource is directly under organization/location"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecurityposturePosture "${POSTURE_K8S}" 300
SNAP="$(mv_snapshot create SecurityposturePosture "${POSTURE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create posture "${POSTURE_URL}" 200
CLOUD_CREATE="${MV_RUN_DIR}/cloud/create-posture.json"

# Read expected values from applied K8s object (snapshot)
WANT_STATE="$(jq -r '.spec.state // empty' "${SNAP}")"
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_SET_ID="$(jq -r '.spec.policySets[0].policySetID // empty' "${SNAP}")"
WANT_SET_DESC="$(jq -r '.spec.policySets[0].description // empty' "${SNAP}")"
WANT_POL_ID="$(jq -r '.spec.policySets[0].policies[0].policyID // empty' "${SNAP}")"
WANT_POL_DESC="$(jq -r '.spec.policySets[0].policies[0].description // empty' "${SNAP}")"
WANT_STD="$(jq -r '.spec.policySets[0].policies[0].complianceStandards[0].standard // empty' "${SNAP}")"
WANT_CTL="$(jq -r '.spec.policySets[0].policies[0].complianceStandards[0].control // empty' "${SNAP}")"
WANT_MOD_NAME="$(jq -r '.spec.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleName // empty' "${SNAP}")"
WANT_MOD_STATE="$(jq -r '.spec.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleEnablementState // empty' "${SNAP}")"

# Verify every spec field against cloud response
mv_expect_jq create "cloud name matches expected full resource name" "${CLOUD_CREATE}" '.name' "${EXPECTED_POSTURE_NAME}"
mv_expect_jq create "cloud organization matches spec" "${CLOUD_CREATE}" '(.name | split("/")[1])' "${TEST_ORG_ID}"
mv_expect_jq create "cloud location matches spec" "${CLOUD_CREATE}" '(.name | split("/")[3])' "${LOCATION}"
mv_expect_jq create "cloud postureID matches spec" "${CLOUD_CREATE}" '(.name | split("/")[5])' "${POSTURE_ID}"
mv_expect_jq create "cloud state matches spec" "${CLOUD_CREATE}" '.state' "${WANT_STATE}"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CLOUD_CREATE}" '.description' "${WANT_DESC}"
fi
mv_expect_jq create "cloud policySetID matches spec" "${CLOUD_CREATE}" '.policySets[0].policySetId' "${WANT_SET_ID}"
if [[ -n "${WANT_SET_DESC}" ]]; then
  mv_expect_jq create "cloud policySet description matches spec" "${CLOUD_CREATE}" '.policySets[0].description' "${WANT_SET_DESC}"
fi
mv_expect_jq create "cloud policyID matches spec" "${CLOUD_CREATE}" '.policySets[0].policies[0].policyId' "${WANT_POL_ID}"
if [[ -n "${WANT_POL_DESC}" ]]; then
  mv_expect_jq create "cloud policy description matches spec" "${CLOUD_CREATE}" '.policySets[0].policies[0].description' "${WANT_POL_DESC}"
fi
if [[ -n "${WANT_STD}" ]]; then
  mv_expect_jq create "cloud compliance standard matches spec" "${CLOUD_CREATE}" '.policySets[0].policies[0].complianceStandards[0].standard' "${WANT_STD}"
fi
if [[ -n "${WANT_CTL}" ]]; then
  mv_expect_jq create "cloud compliance control matches spec" "${CLOUD_CREATE}" '.policySets[0].policies[0].complianceStandards[0].control' "${WANT_CTL}"
fi
if [[ -n "${WANT_MOD_NAME}" ]]; then
  mv_expect_jq create "cloud SHA moduleName matches spec" "${CLOUD_CREATE}" '.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleName' "${WANT_MOD_NAME}"
fi
if [[ -n "${WANT_MOD_STATE}" ]]; then
  mv_expect_jq create "cloud SHA moduleEnablementState matches spec" "${CLOUD_CREATE}" '.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleEnablementState' "${WANT_MOD_STATE}"
fi

# Out-of-band CLI describe
mv_cli create gcloud-scc-postures-describe -- gcloud scc postures describe "${EXPECTED_POSTURE_NAME}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-describe.json"
mv_expect_jq create "gcloud describe returns matching state" "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-describe.json" '.state' "${WANT_STATE}"
mv_expect_jq create "gcloud describe returns matching name" "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-describe.json" '.name' "${EXPECTED_POSTURE_NAME}"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. List revisions via gcloud
  mv_cli create gcloud-scc-postures-list-revisions -- gcloud scc postures list-revisions "${EXPECTED_POSTURE_NAME}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-list-revisions.txt" "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-list-revisions.json"
  mv_expect_jq create "functional check: gcloud list-revisions returns active revision" \
    "${MV_RUN_DIR}/cloud/create-gcloud-scc-postures-list-revisions.json" 'length >= 1' "true"

  # 2. List postures via REST
  mv_rest create list-postures GET "${LIST_URL}"
  mv_expect_jq create "functional check: list postures includes resource" \
    "${MV_RUN_DIR}/cloud/create-list-postures.json" \
    '[(.postures[]? | select(.name=="'"${EXPECTED_POSTURE_NAME}"'"))] | length' "1"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update SecurityposturePosture "${POSTURE_K8S}" 300
  SNAP_UP="$(mv_snapshot update SecurityposturePosture "${POSTURE_K8S}")"
  mv_record update "status.externalRef" INFO "${SNAP_UP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_UP}")"

  mv_wait_http update posture "${POSTURE_URL}" 200
  CLOUD_UPDATE="${MV_RUN_DIR}/cloud/update-posture.json"

  UP_STATE="$(jq -r '.spec.state // empty' "${SNAP_UP}")"
  UP_DESC="$(jq -r '.spec.description // empty' "${SNAP_UP}")"
  UP_SET_ID="$(jq -r '.spec.policySets[0].policySetID // empty' "${SNAP_UP}")"
  UP_SET_DESC="$(jq -r '.spec.policySets[0].description // empty' "${SNAP_UP}")"
  UP_POL_ID="$(jq -r '.spec.policySets[0].policies[0].policyID // empty' "${SNAP_UP}")"
  UP_POL_DESC="$(jq -r '.spec.policySets[0].policies[0].description // empty' "${SNAP_UP}")"
  UP_STD="$(jq -r '.spec.policySets[0].policies[0].complianceStandards[0].standard // empty' "${SNAP_UP}")"
  UP_CTL="$(jq -r '.spec.policySets[0].policies[0].complianceStandards[0].control // empty' "${SNAP_UP}")"
  UP_MOD_NAME="$(jq -r '.spec.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleName // empty' "${SNAP_UP}")"
  UP_MOD_STATE="$(jq -r '.spec.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleEnablementState // empty' "${SNAP_UP}")"

  # Verify changed fields
  if [[ -n "${UP_DESC}" ]]; then
    mv_expect_jq update "cloud updated description matches spec" "${CLOUD_UPDATE}" '.description' "${UP_DESC}"
  fi
  if [[ -n "${UP_SET_DESC}" ]]; then
    mv_expect_jq update "cloud updated policySet description matches spec" "${CLOUD_UPDATE}" '.policySets[0].description' "${UP_SET_DESC}"
  fi
  if [[ -n "${UP_POL_DESC}" ]]; then
    mv_expect_jq update "cloud updated policy description matches spec" "${CLOUD_UPDATE}" '.policySets[0].policies[0].description' "${UP_POL_DESC}"
  fi
  if [[ -n "${UP_CTL}" ]]; then
    mv_expect_jq update "cloud updated compliance control matches spec" "${CLOUD_UPDATE}" '.policySets[0].policies[0].complianceStandards[0].control' "${UP_CTL}"
  fi
  if [[ -n "${UP_MOD_STATE}" ]]; then
    mv_expect_jq update "cloud updated SHA moduleEnablementState matches spec" "${CLOUD_UPDATE}" '.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleEnablementState' "${UP_MOD_STATE}"
  fi

  # Verify unchanged fields intact
  mv_expect_jq update "cloud state unchanged" "${CLOUD_UPDATE}" '.state' "${UP_STATE}"
  mv_expect_jq update "cloud policySetID unchanged" "${CLOUD_UPDATE}" '.policySets[0].policySetId' "${UP_SET_ID}"
  mv_expect_jq update "cloud policyID unchanged" "${CLOUD_UPDATE}" '.policySets[0].policies[0].policyId' "${UP_POL_ID}"
  if [[ -n "${UP_STD}" ]]; then
    mv_expect_jq update "cloud compliance standard unchanged" "${CLOUD_UPDATE}" '.policySets[0].policies[0].complianceStandards[0].standard' "${UP_STD}"
  fi
  if [[ -n "${UP_MOD_NAME}" ]]; then
    mv_expect_jq update "cloud SHA moduleName unchanged" "${CLOUD_UPDATE}" '.policySets[0].policies[0].constraint.securityHealthAnalyticsModule.moduleName' "${UP_MOD_NAME}"
  fi

  # Out-of-band CLI describe verification after update
  mv_cli update gcloud-scc-postures-describe -- gcloud scc postures describe "${EXPECTED_POSTURE_NAME}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-scc-postures-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-scc-postures-describe.json"
  if [[ -n "${UP_DESC}" ]]; then
    mv_expect_jq update "gcloud describe updated description matches spec" "${MV_RUN_DIR}/cloud/update-gcloud-scc-postures-describe.json" '.description' "${UP_DESC}"
  fi

  # Functional checks after update
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-scc-postures-list-revisions -- gcloud scc postures list-revisions "${EXPECTED_POSTURE_NAME}" --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-scc-postures-list-revisions.txt" "${MV_RUN_DIR}/cloud/update-gcloud-scc-postures-list-revisions.json"
    mv_expect_jq update "functional check: revisions list updated after update" \
      "${MV_RUN_DIR}/cloud/update-gcloud-scc-postures-list-revisions.json" 'length >= 1' "true"
  fi
fi

# --- Phase: steady -----------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap or loop on updates"
sleep 20
SNAP_STEADY="$(mv_snapshot steady SecurityposturePosture "${POSTURE_K8S}")"
STEADY_READY="$(jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty' "${SNAP_STEADY}")"
STEADY_GEN="$(jq -r '.metadata.generation // empty' "${SNAP_STEADY}")"
STEADY_OGEN="$(jq -r '.status.observedGeneration // empty' "${SNAP_STEADY}")"
if [[ "${STEADY_READY}" == "True" && "${STEADY_GEN}" == "${STEADY_OGEN}" ]]; then
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" PASS \
    "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "generation=${STEADY_GEN} observedGeneration=${STEADY_OGEN}"
else
  mv_record steady "steady state: Ready=True and generation matches observedGeneration" FAIL \
    "${SNAP_STEADY#"${MV_RUN_DIR}"/}" "ready=${STEADY_READY} generation=${STEADY_GEN} observedGeneration=${STEADY_OGEN}"
fi

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecurityposturePosture "${POSTURE_K8S}" 300
mv_wait_http delete posture-deleted "${POSTURE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-scc-postures-describe-deleted -- gcloud scc postures describe "${EXPECTED_POSTURE_NAME}" --format=json || true
  if grep -qi 'NOT_FOUND\|error\|Resource.*not found' "${MV_RUN_DIR}/cloud/delete-gcloud-scc-postures-describe-deleted.txt"; then
    mv_record delete "functional check: gcloud describe returns not found after delete" PASS cloud/delete-gcloud-scc-postures-describe-deleted.txt ""
  else
    mv_record delete "functional check: gcloud describe returns not found after delete" FAIL cloud/delete-gcloud-scc-postures-describe-deleted.txt "expected not found"
  fi
fi

# Cloud Audit Logs check
# Activity audit logs for organization-scoped resources reside in the organization log bucket,
# which may not be visible in project-scoped audit logs when using project credentials.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${POSTURE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on postures" "CreatePosture,UpdatePosture,DeletePosture" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "audit log write calls on postures" INFO "cloud/delete-audit.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: teardown ---------------------------------------------------------
# Check manager log for panics
if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "found panic in manager log"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "clean manager log"
fi
