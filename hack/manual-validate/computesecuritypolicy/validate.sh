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

# Human-style validation of the ComputeSecurityPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computesecuritypolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computesecuritypolicy/computesecuritypolicy-direct)
#   FUNCTIONAL=1     run functional check (verify list/describe via gcloud CLI)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computesecuritypolicy/computesecuritypolicy-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeSecurityPolicy
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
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
POLICY_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeSecurityPolicy'))")"
POLICY_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComputeSecurityPolicy'))")"
REGION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('region', '') for d in docs if d and d.get('kind')=='ComputeSecurityPolicy'))")"

if [[ -n "${REGION}" && "${REGION}" != "global" ]]; then
  POLICY_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${REGION}/securityPolicies/${POLICY_ID}"
else
  POLICY_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/securityPolicies/${POLICY_ID}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get computesecuritypolicy "${POLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeSecurityPolicy "${POLICY_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-policy GET "${POLICY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (policy gone)" PASS cloud/cleanup-leakcheck-policy.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "could not verify (HTTP ${code}); check manually: gcloud compute security-policies describe ${POLICY_ID}"
  else
    mv_record cleanup "no leaked GCP resources (policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "HTTP ${code}; clean up manually: gcloud compute security-policies delete ${POLICY_ID} --quiet"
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
mv_enable_apis setup compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeSecurityPolicy "${POLICY_K8S}" 300

SNAP="$(mv_snapshot create ComputeSecurityPolicy "${POLICY_K8S}")"
mv_wait_http create policy "${POLICY_URL}" 200

# Compare spec fields against cloud response
WANT_ADAPTIVE_ENABLE="$(jq -r '.spec.adaptiveProtectionConfig.layer7DdosDefenseConfig.enable // empty' "${SNAP}")"
WANT_ADAPTIVE_VISIBILITY="$(jq -r '.spec.adaptiveProtectionConfig.layer7DdosDefenseConfig.ruleVisibility // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

if [[ -n "${WANT_ADAPTIVE_ENABLE}" ]]; then
  mv_expect_jq create "cloud adaptiveProtectionConfig.layer7DdosDefenseConfig.enable matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '.adaptiveProtectionConfig.layer7DdosDefenseConfig.enable | tostring' "${WANT_ADAPTIVE_ENABLE}"
fi
if [[ -n "${WANT_ADAPTIVE_VISIBILITY}" ]]; then
  mv_expect_jq create "cloud adaptiveProtectionConfig.layer7DdosDefenseConfig.ruleVisibility matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '.adaptiveProtectionConfig.layer7DdosDefenseConfig.ruleVisibility' "${WANT_ADAPTIVE_VISIBILITY}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '.description' "${WANT_DESCRIPTION}"
fi

# Compare rules
NUM_RULES="$(jq -r '.spec.rule // [] | length' "${SNAP}")"
for ((i=0; i<NUM_RULES; i++)); do
  PRIORITY="$(jq -r ".spec.rule[$i].priority" "${SNAP}")"
  WANT_ACTION="$(jq -r ".spec.rule[$i].action" "${SNAP}")"
  WANT_PREVIEW="$(jq -r ".spec.rule[$i].preview // false" "${SNAP}")"
  WANT_VERSIONED_EXPR="$(jq -r ".spec.rule[$i].match.versionedExpr // empty" "${SNAP}")"
  WANT_IP_RANGES="$(jq -c ".spec.rule[$i].match.config.srcIpRanges // [] | sort" "${SNAP}")"

  GOT_ACTION="$(jq -r --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | .action // empty' "${MV_RUN_DIR}/cloud/create-policy.json")"
  GOT_PREVIEW="$(jq -r --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | (.preview // false) | tostring' "${MV_RUN_DIR}/cloud/create-policy.json")"
  GOT_VERSIONED_EXPR="$(jq -r --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | .match.versionedExpr // empty' "${MV_RUN_DIR}/cloud/create-policy.json")"
  GOT_IP_RANGES="$(jq -c --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | .match.config.srcIpRanges // [] | sort' "${MV_RUN_DIR}/cloud/create-policy.json")"

  mv_expect_eq create "rule priority ${PRIORITY} action matches spec" "${WANT_ACTION}" "${GOT_ACTION}" "cloud/create-policy.json"
  mv_expect_eq create "rule priority ${PRIORITY} preview matches spec" "${WANT_PREVIEW}" "${GOT_PREVIEW}" "cloud/create-policy.json"
  if [[ -n "${WANT_VERSIONED_EXPR}" ]]; then
    mv_expect_eq create "rule priority ${PRIORITY} versionedExpr matches spec" "${WANT_VERSIONED_EXPR}" "${GOT_VERSIONED_EXPR}" "cloud/create-policy.json"
  fi
  if [[ "${WANT_IP_RANGES}" != "[]" ]]; then
    mv_expect_eq create "rule priority ${PRIORITY} srcIpRanges matches spec" "${WANT_IP_RANGES}" "${GOT_IP_RANGES}" "cloud/create-policy.json"
  fi
done

# Out-of-band describe via gcloud
if [[ -n "${REGION}" && "${REGION}" != "global" ]]; then
  mv_cli create gcloud-describe -- gcloud compute security-policies describe "${POLICY_ID}" --region="${REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
else
  mv_cli create gcloud-describe -- gcloud compute security-policies describe "${POLICY_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
fi
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches policy id" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.[0].name // .name' "${POLICY_ID}"

# Functional check: gcloud compute security-policies list includes the policy
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ -n "${REGION}" && "${REGION}" != "global" ]]; then
    mv_cli create gcloud-list -- gcloud compute security-policies list --regions="${REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli create gcloud-list -- gcloud compute security-policies list --global --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_POLICY="$(jq -r --arg n "${POLICY_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: policy listed in project security policies" "${POLICY_ID}" "${FOUND_POLICY}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update ComputeSecurityPolicy "${POLICY_K8S}" 300

  SNAP_UPDATE="$(mv_snapshot update ComputeSecurityPolicy "${POLICY_K8S}")"
  mv_wait_http update policy "${POLICY_URL}" 200

  # Check updated fields
  WANT_UPD_ADAPTIVE_ENABLE="$(jq -r '.spec.adaptiveProtectionConfig.layer7DdosDefenseConfig.enable // empty' "${SNAP_UPDATE}")"
  WANT_UPD_ADAPTIVE_VISIBILITY="$(jq -r '.spec.adaptiveProtectionConfig.layer7DdosDefenseConfig.ruleVisibility // empty' "${SNAP_UPDATE}")"
  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPDATE}")"

  if [[ -n "${WANT_UPD_ADAPTIVE_ENABLE}" ]]; then
    mv_expect_jq update "cloud adaptiveProtectionConfig.layer7DdosDefenseConfig.enable matches spec" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '.adaptiveProtectionConfig.layer7DdosDefenseConfig.enable | tostring' "${WANT_UPD_ADAPTIVE_ENABLE}"
  fi
  if [[ -n "${WANT_UPD_ADAPTIVE_VISIBILITY}" ]]; then
    mv_expect_jq update "cloud adaptiveProtectionConfig.layer7DdosDefenseConfig.ruleVisibility matches spec" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '.adaptiveProtectionConfig.layer7DdosDefenseConfig.ruleVisibility' "${WANT_UPD_ADAPTIVE_VISIBILITY}"
  fi
  if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description matches spec" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '.description' "${WANT_UPD_DESCRIPTION}"
  fi

  # Check all rules in update spec
  NUM_UPD_RULES="$(jq -r '.spec.rule // [] | length' "${SNAP_UPDATE}")"
  for ((i=0; i<NUM_UPD_RULES; i++)); do
    PRIORITY="$(jq -r ".spec.rule[$i].priority" "${SNAP_UPDATE}")"
    WANT_ACTION="$(jq -r ".spec.rule[$i].action" "${SNAP_UPDATE}")"
    WANT_PREVIEW="$(jq -r ".spec.rule[$i].preview // false" "${SNAP_UPDATE}")"
    WANT_VERSIONED_EXPR="$(jq -r ".spec.rule[$i].match.versionedExpr // empty" "${SNAP_UPDATE}")"
    WANT_IP_RANGES="$(jq -c ".spec.rule[$i].match.config.srcIpRanges // [] | sort" "${SNAP_UPDATE}")"

    GOT_ACTION="$(jq -r --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | .action // empty' "${MV_RUN_DIR}/cloud/update-policy.json")"
    GOT_PREVIEW="$(jq -r --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | (.preview // false) | tostring' "${MV_RUN_DIR}/cloud/update-policy.json")"
    GOT_VERSIONED_EXPR="$(jq -r --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | .match.versionedExpr // empty' "${MV_RUN_DIR}/cloud/update-policy.json")"
    GOT_IP_RANGES="$(jq -c --argjson p "${PRIORITY}" '.rules[]? | select(.priority==$p) | .match.config.srcIpRanges // [] | sort' "${MV_RUN_DIR}/cloud/update-policy.json")"

    mv_expect_eq update "rule priority ${PRIORITY} action matches spec" "${WANT_ACTION}" "${GOT_ACTION}" "cloud/update-policy.json"
    mv_expect_eq update "rule priority ${PRIORITY} preview matches spec" "${WANT_PREVIEW}" "${GOT_PREVIEW}" "cloud/update-policy.json"
    if [[ -n "${WANT_VERSIONED_EXPR}" ]]; then
      mv_expect_eq update "rule priority ${PRIORITY} versionedExpr matches spec" "${WANT_VERSIONED_EXPR}" "${GOT_VERSIONED_EXPR}" "cloud/update-policy.json"
    fi
    if [[ "${WANT_IP_RANGES}" != "[]" ]]; then
      mv_expect_eq update "rule priority ${PRIORITY} srcIpRanges matches spec" "${WANT_IP_RANGES}" "${GOT_IP_RANGES}" "cloud/update-policy.json"
    fi
  done

  # In-place update check (id preserved)
  CREATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/create-policy.json")"
  UPDATE_ID="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/update-policy.json")"
  if [[ -n "${CREATE_ID}" && -n "${UPDATE_ID}" ]]; then
    mv_expect_eq update "policy ID preserved across update (in-place update)" "${CREATE_ID}" "${UPDATE_ID}" cloud/update-policy.json
  fi

  # Out-of-band describe via gcloud after update
  if [[ -n "${REGION}" && "${REGION}" != "global" ]]; then
    mv_cli update gcloud-describe -- gcloud compute security-policies describe "${POLICY_ID}" --region="${REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli update gcloud-describe -- gcloud compute security-policies describe "${POLICY_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe name matches policy id" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.[0].name // .name' "${POLICY_ID}"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeSecurityPolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeSecurityPolicy "${POLICY_K8S}" 300
mv_wait_http delete policy-gone "${POLICY_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ -n "${REGION}" && "${REGION}" != "global" ]]; then
    mv_cli delete gcloud-list -- gcloud compute security-policies list --regions="${REGION}" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli delete gcloud-list -- gcloud compute security-policies list --global --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${POLICY_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: policy no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: insert, patch (if updated), delete
# In Compute Engine API, each write operation emits an authorization entry (without operation.id)
# followed by the asynchronous operation entry (with operation.id), resulting in two entries
# recorded per write call.
# Proves: exactly 1 create, 1 in-place update, 1 delete, and 0 spurious/perpetual writes during steady state.
EXPECTED_AUDIT="insert,insert"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},patch,patch"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},delete,delete"

mv_expect_audit delete audit-policy "securityPolicies/${POLICY_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
