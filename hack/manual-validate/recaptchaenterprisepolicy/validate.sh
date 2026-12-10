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

# Human-style validation of the ReCAPTCHAEnterprisePolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/recaptchaenterprisepolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the recaptchaenterprisepolicy-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/recaptchaenterprise/v1alpha1/recaptchaenterprisepolicy/recaptchaenterprisepolicy-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init ReCAPTCHAEnterprisePolicy
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

KEY_K8S="recaptchaenterprisekey-${MV_UNIQUE_ID}"
POLICY_K8S="recaptchaenterprisepolicy-${MV_UNIQUE_ID}"

# We will discover the generated Key ID from status.externalRef of the parent key
# Parent externalRef has the format: projects/{project}/keys/{keyID}
KEY_ID=""
KEY_URL=""
POLICY_URL=""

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
    mv_kubectl get recaptchaenterprisepolicy "${POLICY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup ReCAPTCHAEnterprisePolicy "${POLICY_K8S}" 300
    mv_kubectl get recaptchaenterprisekey "${KEY_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup RecaptchaEnterpriseKey "${KEY_K8S}" 300
  fi

  if [[ -n "${KEY_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-key GET "${KEY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (parent key deleted)" PASS cloud/cleanup-leakcheck-key.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (parent key check)" FAIL cloud/cleanup-leakcheck-key.json \
        "could not verify (HTTP ${code}); check manually: gcloud alpha recaptcha keys describe ${KEY_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (parent key deleted)" FAIL cloud/cleanup-leakcheck-key.json \
        "HTTP ${code}; clean up manually: gcloud alpha recaptcha keys delete ${KEY_ID} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources" INFO "" "parent key was not created"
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
mv_enable_apis setup recaptchaenterprise.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}"
mv_wait_ready deps RecaptchaEnterpriseKey "${KEY_K8S}" 300
SNAP_KEY="$(mv_snapshot deps RecaptchaEnterpriseKey "${KEY_K8S}")"
KEY_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP_KEY}")"
if [[ -n "${KEY_EXT_REF}" ]]; then
  KEY_ID="${KEY_EXT_REF##*/}"
else
  KEY_ID="$(jq -r '.spec.resourceID // empty' "${SNAP_KEY}")"
fi
if [[ -z "${KEY_ID}" ]]; then
  mv_record deps "parent key ID obtained" FAIL "${SNAP_KEY#"${MV_RUN_DIR}"/}" "empty status.externalRef and spec.resourceID"
  exit 1
fi
mv_record deps "parent key ID obtained" PASS "${SNAP_KEY#"${MV_RUN_DIR}"/}" "keyID=${KEY_ID}"

KEY_URL="https://recaptchaenterprise.googleapis.com/v1/projects/${GCP_PROJECT_ID}/keys/${KEY_ID}"
POLICY_URL="${KEY_URL}/policy"

mv_wait_http deps parent-key "${KEY_URL}" 200
mv_cli deps gcloud-key-describe -- gcloud alpha recaptcha keys describe "${KEY_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-key-describe.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-key-describe.json"
mv_expect_jq deps "gcloud describe parent key universalSettings is present" \
  "${MV_RUN_DIR}/cloud/deps-gcloud-key-describe.json" '.universalSettings != null' "true"

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create ReCAPTCHAEnterprisePolicy "${POLICY_K8S}" 300
SNAP_POLICY="$(mv_snapshot create ReCAPTCHAEnterprisePolicy "${POLICY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP_POLICY#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_POLICY}")"

# Verify expected externalRef format
WANT_EXT_REF="projects/${GCP_PROJECT_ID}/keys/${KEY_ID}/policy"
mv_expect_jq create "status.externalRef matches canonical format" "${SNAP_POLICY}" '.status.externalRef' "${WANT_EXT_REF}"

# REST check against real GCP Policy subresource
mv_wait_http create policy "${POLICY_URL}" 200

# Compare every spec field to cloud Policy response
# 1. clientSettings.allowAllDomains
WANT_ALLOW_ALL="$(jq -r '.spec.clientSettings.allowAllDomains // false' "${SNAP_POLICY}")"
mv_expect_jq create "cloud clientSettings.allowAllDomains matches spec" \
  "${MV_RUN_DIR}/cloud/create-policy.json" '(.clientSettings.allowAllDomains // false) | tostring' "${WANT_ALLOW_ALL}"

# 2. clientSettings.allowedDomains
WANT_ALLOWED_DOMAINS="$(jq -r '[(.spec.clientSettings.allowedDomains // [])[]] | sort | join(",")' "${SNAP_POLICY}")"
GOT_ALLOWED_DOMAINS="$(jq -r '[(.clientSettings.allowedDomains // [])[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
mv_expect_eq create "cloud clientSettings.allowedDomains matches spec" "${WANT_ALLOWED_DOMAINS}" "${GOT_ALLOWED_DOMAINS}" cloud/create-policy.json

# 3. clientSettings.protectedEndpointGroup.protectedEndpoints
WANT_ENDPOINTS="$(jq -r '[(.spec.clientSettings.protectedEndpointGroup.protectedEndpoints // [])[] | "\(.path):\(.action)"] | sort | join(",")' "${SNAP_POLICY}")"
GOT_ENDPOINTS="$(jq -r '[(.clientSettings.protectedEndpointGroup.protectedEndpoints // [])[] | "\(.path):\(.action)"] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
mv_expect_eq create "cloud clientSettings protectedEndpoints matches spec" "${WANT_ENDPOINTS}" "${GOT_ENDPOINTS}" cloud/create-policy.json

# 4. challengeRuleGroups
WANT_RULES_COUNT="$(jq -r '(.spec.challengeRuleGroups // []) | length | tostring' "${SNAP_POLICY}")"
mv_expect_jq create "cloud challengeRuleGroups length matches spec" \
  "${MV_RUN_DIR}/cloud/create-policy.json" '(.challengeRuleGroups // []) | length | tostring' "${WANT_RULES_COUNT}"

if [[ "${WANT_RULES_COUNT}" -gt 0 ]]; then
  WANT_RULE_ACTIONS="$(jq -r '[(.spec.challengeRuleGroups[0].actions // [])[]] | sort | join(",")' "${SNAP_POLICY}")"
  GOT_RULE_ACTIONS="$(jq -r '[(.challengeRuleGroups[0].actions // [])[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
  mv_expect_eq create "cloud challengeRuleGroup[0] actions match spec" "${WANT_RULE_ACTIONS}" "${GOT_RULE_ACTIONS}" cloud/create-policy.json

  WANT_COND="$(jq -r '.spec.challengeRuleGroups[0].challengeRules[0].condition // empty' "${SNAP_POLICY}")"
  if [[ -n "${WANT_COND}" ]]; then
    mv_expect_jq create "cloud challengeRuleGroup[0].challengeRules[0] condition matches spec" \
      "${MV_RUN_DIR}/cloud/create-policy.json" '.challengeRuleGroups[0].challengeRules[0].condition' "${WANT_COND}"
  fi

  WANT_DIFF="$(jq -r '.spec.challengeRuleGroups[0].challengeRules[0].challenge.difficulty // empty' "${SNAP_POLICY}")"
  if [[ -n "${WANT_DIFF}" ]]; then
    mv_expect_jq create "cloud challengeRuleGroup[0].challengeRules[0] challenge.difficulty matches spec" \
      "${MV_RUN_DIR}/cloud/create-policy.json" '.challengeRuleGroups[0].challengeRules[0].challenge.difficulty' "${WANT_DIFF}"
  fi
fi

# gcloud CLI describe check
mv_cli create gcloud-policy-describe -- gcloud alpha recaptcha policies describe --key="${KEY_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-policy-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-policy-describe.json"
mv_expect_jq create "gcloud describe policy name matches resource" \
  "${MV_RUN_DIR}/cloud/create-gcloud-policy-describe.json" '.name' "projects/${GCP_PROJECT_ID}/keys/${KEY_ID}/policy"

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update ReCAPTCHAEnterprisePolicy "${POLICY_K8S}" 300
SNAP_UPD="$(mv_snapshot update ReCAPTCHAEnterprisePolicy "${POLICY_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

mv_wait_http update policy "${POLICY_URL}" 200

# Compare updated spec fields to cloud Policy response
# 1. clientSettings.allowAllDomains
WANT_ALLOW_ALL_UPD="$(jq -r '.spec.clientSettings.allowAllDomains // false' "${SNAP_UPD}")"
mv_expect_jq update "cloud clientSettings.allowAllDomains updated to new spec" \
  "${MV_RUN_DIR}/cloud/update-policy.json" '(.clientSettings.allowAllDomains // false) | tostring' "${WANT_ALLOW_ALL_UPD}"

# 2. clientSettings.allowedDomains
WANT_ALLOWED_DOMAINS_UPD="$(jq -r '[(.spec.clientSettings.allowedDomains // [])[]] | sort | join(",")' "${SNAP_UPD}")"
GOT_ALLOWED_DOMAINS_UPD="$(jq -r '[(.clientSettings.allowedDomains // [])[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
mv_expect_eq update "cloud clientSettings.allowedDomains updated to new spec" "${WANT_ALLOWED_DOMAINS_UPD}" "${GOT_ALLOWED_DOMAINS_UPD}" cloud/update-policy.json

# 3. clientSettings.protectedEndpointGroup.protectedEndpoints
WANT_ENDPOINTS_UPD="$(jq -r '[(.spec.clientSettings.protectedEndpointGroup.protectedEndpoints // [])[] | "\(.path):\(.action)"] | sort | join(",")' "${SNAP_UPD}")"
GOT_ENDPOINTS_UPD="$(jq -r '[(.clientSettings.protectedEndpointGroup.protectedEndpoints // [])[] | "\(.path):\(.action)"] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
mv_expect_eq update "cloud clientSettings protectedEndpoints updated to new spec" "${WANT_ENDPOINTS_UPD}" "${GOT_ENDPOINTS_UPD}" cloud/update-policy.json

# 4. challengeRuleGroups updated rules
WANT_RULES_COUNT_UPD="$(jq -r '(.spec.challengeRuleGroups // []) | length | tostring' "${SNAP_UPD}")"
mv_expect_jq update "cloud challengeRuleGroups length updated to new spec" \
  "${MV_RUN_DIR}/cloud/update-policy.json" '(.challengeRuleGroups // []) | length | tostring' "${WANT_RULES_COUNT_UPD}"

if [[ "${WANT_RULES_COUNT_UPD}" -gt 0 ]]; then
  WANT_RULE_ACTIONS_UPD="$(jq -r '[(.spec.challengeRuleGroups[0].actions // [])[]] | sort | join(",")' "${SNAP_UPD}")"
  GOT_RULE_ACTIONS_UPD="$(jq -r '[(.challengeRuleGroups[0].actions // [])[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
  mv_expect_eq update "cloud challengeRuleGroup[0] actions updated to new spec" "${WANT_RULE_ACTIONS_UPD}" "${GOT_RULE_ACTIONS_UPD}" cloud/update-policy.json

  WANT_COND_UPD="$(jq -r '.spec.challengeRuleGroups[0].challengeRules[0].condition // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_COND_UPD}" ]]; then
    mv_expect_jq update "cloud challengeRuleGroup[0].challengeRules[0] condition updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '.challengeRuleGroups[0].challengeRules[0].condition' "${WANT_COND_UPD}"
  fi

  WANT_DIFF_UPD="$(jq -r '.spec.challengeRuleGroups[0].challengeRules[0].challenge.difficulty // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_DIFF_UPD}" ]]; then
    mv_expect_jq update "cloud challengeRuleGroup[0].challengeRules[0] challenge.difficulty updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '.challengeRuleGroups[0].challengeRules[0].challenge.difficulty' "${WANT_DIFF_UPD}"
  fi
fi

# gcloud CLI describe check after update
mv_cli update gcloud-policy-describe -- gcloud alpha recaptcha policies describe --key="${KEY_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-policy-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-policy-describe.json"
mv_expect_jq update "gcloud describe policy allowedDomains updated" \
  "${MV_RUN_DIR}/cloud/update-gcloud-policy-describe.json" '[(.clientSettings.allowedDomains // [])[]] | sort | join(",")' "${WANT_ALLOWED_DOMAINS_UPD}"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ReCAPTCHAEnterprisePolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ReCAPTCHAEnterprisePolicy "${POLICY_K8S}" 300
mv_record delete "ReCAPTCHAEnterprisePolicy deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP reCAPTCHA Enterprise does not have a DeletePolicy RPC (policy is a singleton subresource under key). Controller removes finalizer without deleting GCP resource."

# Verify the Policy subresource still responds via REST (empty or previous state) since it is a singleton subresource
del_code="$(mv_rest delete policy GET "${POLICY_URL}")"
mv_expect_http delete "REST GET policy responds 200 (singleton subresource under key)" 200 "${del_code}" "cloud/delete-policy.json"

# Cloud Audit Logs check
# Note: reCAPTCHA Enterprise API does not emit Cloud Audit Logs by default for key policy operations.
# We record the audit query result for evidence.
mv_cli delete audit-read -- gcloud logging read \
  "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"keys/${KEY_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" \
  --project="${GCP_PROJECT_ID}" --order=asc --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-audit-read.txt" "${MV_RUN_DIR}/cloud/delete-audit-policy.json"
mv_record delete "audit logs on key and policy" INFO "cloud/delete-audit-policy.json" \
  "$(jq 'length' "${MV_RUN_DIR}/cloud/delete-audit-policy.json" 2>/dev/null || echo 0) entries found"

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown RecaptchaEnterpriseKey "${KEY_K8S}" 300
mv_wait_http teardown key-gone "${KEY_URL}" 404

# Once the parent key is deleted, the policy URL also returns 404
mv_wait_http teardown policy-gone "${POLICY_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
