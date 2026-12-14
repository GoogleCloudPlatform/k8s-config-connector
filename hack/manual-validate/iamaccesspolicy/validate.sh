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

# Human-style validation of the IAMAccessPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iamaccesspolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: iamaccesspolicy-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/iam/v1alpha1/iamaccesspolicy/iamaccesspolicy-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init IAMAccessPolicy
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# K8s resource names from rendered manifests
POLICY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
SA_NAMES=""
if [[ -n "${DEPS:-}" ]]; then
  SA_NAMES="$(awk '/kind:[[:space:]]*IAMServiceAccount/{flag=1} flag && /name:[[:space:]]*/{print $2; flag=0}' "${DEPS}")"
fi

LOCATION="global"
IAM_V1="https://iam.googleapis.com/v1"
IAM_V3="https://iam.googleapis.com/v3"

POLICY_URL="${IAM_V3}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/accessPolicies/${POLICY_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get iamaccesspolicy "${POLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMAccessPolicy "${POLICY_K8S}" 300
    for sa in ${SA_NAMES}; do
      mv_kubectl get iamserviceaccount "${sa}" >/dev/null 2>&1 && mv_delete cleanup IAMServiceAccount "${sa}" 300
    done
  fi

  local code
  code="$(mv_rest cleanup leakcheck-policy GET "${POLICY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (accessPolicy gone)" PASS cloud/cleanup-leakcheck-policy.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (accessPolicy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "could not verify (HTTP ${code}); check manually: gcloud iam access-policies describe ${POLICY_K8S} --project=${GCP_PROJECT_ID} --location=${LOCATION}"
  else
    mv_record cleanup "no leaked GCP resources (accessPolicy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "HTTP ${code}; clean up manually: gcloud iam access-policies delete ${POLICY_K8S} --project=${GCP_PROJECT_ID} --location=${LOCATION}"
  fi

  for sa in ${SA_NAMES}; do
    local sa_url="${IAM_V1}/projects/${GCP_PROJECT_ID}/serviceAccounts/${sa}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
    code="$(mv_rest cleanup "leakcheck-sa-${sa}" GET "${sa_url}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (service account ${sa} gone)" PASS "cloud/cleanup-leakcheck-sa-${sa}.json" "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (service account ${sa} gone)" FAIL "cloud/cleanup-leakcheck-sa-${sa}.json" \
        "could not verify (HTTP ${code}); check manually: gcloud iam service-accounts describe ${sa}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
    else
      mv_record cleanup "no leaked GCP resources (service account ${sa} gone)" FAIL "cloud/cleanup-leakcheck-sa-${sa}.json" \
        "HTTP ${code}; clean up manually: gcloud iam service-accounts delete ${sa}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
    fi
  done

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
mv_enable_apis setup iam.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  for sa in ${SA_NAMES}; do
    mv_wait_ready deps IAMServiceAccount "${sa}" 300
    sa_url="${IAM_V1}/projects/${GCP_PROJECT_ID}/serviceAccounts/${sa}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
    mv_wait_http deps "sa-${sa}" "${sa_url}" 200
    mv_cli deps "gcloud-describe-sa-${sa}" -- gcloud iam service-accounts describe \
      "${sa}@${GCP_PROJECT_ID}.iam.gserviceaccount.com" --project="${GCP_PROJECT_ID}" --format=json || true
  done
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAMAccessPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot create IAMAccessPolicy "${POLICY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create policy "${POLICY_URL}" 200
mv_cli create gcloud-describe-policy -- gcloud iam access-policies describe "${POLICY_K8S}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
mv_cli create gcloud-list-policies -- gcloud iam access-policies list \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true

if grep -q "/accessPolicies/${POLICY_K8S}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list-policies.txt"; then
  mv_record create "gcloud iam access-policies list includes policy" PASS cloud/create-gcloud-list-policies.txt ""
else
  mv_record create "gcloud iam access-policies list includes policy" FAIL cloud/create-gcloud-list-policies.txt "policy name not found in list output"
fi

# Functional check: Search policy bindings on this access policy returns valid (empty or active) result
mv_cli create gcloud-search-bindings -- gcloud iam access-policies search-policy-bindings "${POLICY_K8S}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
if [[ $(grep -m1 '^exit_code:' "${MV_RUN_DIR}/cloud/create-gcloud-search-bindings.txt" | awk '{print $2}') == "0" ]]; then
  mv_record create "gcloud iam access-policies search-policy-bindings succeeds" PASS cloud/create-gcloud-search-bindings.txt ""
else
  mv_record create "gcloud iam access-policies search-policy-bindings succeeds" FAIL cloud/create-gcloud-search-bindings.txt "command exited non-zero"
fi

code="$(mv_rest create search-policy-bindings GET "${POLICY_URL}:searchPolicyBindings")"
if [[ "${code}" == "200" ]]; then
  mv_record create "searchPolicyBindings REST endpoint returns 200" PASS cloud/create-search-policy-bindings.json "HTTP 200"
else
  mv_record create "searchPolicyBindings REST endpoint returns 200" FAIL cloud/create-search-policy-bindings.json "HTTP ${code}"
fi

# Verify every spec field from applied object against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_ANNOTATIONS="$(jq -r '.spec.annotations // empty' "${SNAP}")"
if [[ -n "${WANT_ANNOTATIONS}" && "${WANT_ANNOTATIONS}" != "{}" && "${WANT_ANNOTATIONS}" != "null" ]]; then
  for k in $(jq -r '.spec.annotations | keys[]' "${SNAP}"); do
    want_v="$(jq -r ".spec.annotations[\"${k}\"]" "${SNAP}")"
    mv_expect_jq create "cloud annotation ${k} matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" ".annotations[\"${k}\"]" "${want_v}"
  done
fi

WANT_DESC="$(jq -r '.spec.details.rules[0].description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud rule description matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '.details.rules[0].description' "${WANT_DESC}"
fi

WANT_EFFECT="$(jq -r '.spec.details.rules[0].effect // empty' "${SNAP}")"
if [[ -n "${WANT_EFFECT}" ]]; then
  mv_expect_jq create "cloud rule effect matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" \
    'if .details.rules[0].effect == 1 or .details.rules[0].effect == "DENY" then "DENY" elif .details.rules[0].effect == 2 or .details.rules[0].effect == "ALLOW" then "ALLOW" else (.details.rules[0].effect | tostring) end' "${WANT_EFFECT}"
fi

WANT_PRINCIPALS="$(jq -r '[.spec.details.rules[0].principals[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_PRINCIPALS}" ]]; then
  mv_expect_eq create "cloud rule principals match spec" "${WANT_PRINCIPALS}" \
    "$(jq -r '[.details.rules[0].principals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")" cloud/create-policy.json
fi

WANT_EXCLUDED="$(jq -r '[.spec.details.rules[0].excludedPrincipals[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_EXCLUDED}" ]]; then
  mv_expect_eq create "cloud rule excludedPrincipals match spec" "${WANT_EXCLUDED}" \
    "$(jq -r '[.details.rules[0].excludedPrincipals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")" cloud/create-policy.json
fi

WANT_PERMS="$(jq -r '[.spec.details.rules[0].operation.permissions[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_PERMS}" ]]; then
  mv_expect_eq create "cloud rule operation permissions match spec" "${WANT_PERMS}" \
    "$(jq -r '[.details.rules[0].operation.permissions[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")" cloud/create-policy.json
fi

for c_key in $(jq -r '.spec.details.rules[0].conditions // {} | keys[]' "${SNAP}"); do
  want_expr="$(jq -r ".spec.details.rules[0].conditions[\"${c_key}\"].expression // empty" "${SNAP}")"
  want_title="$(jq -r ".spec.details.rules[0].conditions[\"${c_key}\"].title // empty" "${SNAP}")"
  want_desc="$(jq -r ".spec.details.rules[0].conditions[\"${c_key}\"].description // empty" "${SNAP}")"
  [[ -n "${want_expr}" ]] && mv_expect_jq create "cloud condition ${c_key} expression matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" ".details.rules[0].conditions[\"${c_key}\"].expression" "${want_expr}"
  [[ -n "${want_title}" ]] && mv_expect_jq create "cloud condition ${c_key} title matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" ".details.rules[0].conditions[\"${c_key}\"].title" "${want_title}"
  [[ -n "${want_desc}" ]] && mv_expect_jq create "cloud condition ${c_key} description matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" ".details.rules[0].conditions[\"${c_key}\"].description" "${want_desc}"
done

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
# Give the apiserver a moment to bump generation before polling for Ready.
sleep 2
mv_wait_ready update IAMAccessPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot update IAMAccessPolicy "${POLICY_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update policy "${POLICY_URL}" 200
mv_cli update gcloud-describe-policy -- gcloud iam access-policies describe "${POLICY_K8S}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true

# Verify updated fields against cloud response
NEW_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${NEW_DISPLAY_NAME}" ]]; then
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-policy.json" '.displayName' "${NEW_DISPLAY_NAME}"
fi

NEW_ANNOTATIONS="$(jq -r '.spec.annotations // empty' "${SNAP}")"
if [[ -n "${NEW_ANNOTATIONS}" && "${NEW_ANNOTATIONS}" != "{}" && "${NEW_ANNOTATIONS}" != "null" ]]; then
  for k in $(jq -r '.spec.annotations | keys[]' "${SNAP}"); do
    want_v="$(jq -r ".spec.annotations[\"${k}\"]" "${SNAP}")"
    mv_expect_jq update "cloud annotation ${k} updated to new spec" "${MV_RUN_DIR}/cloud/update-policy.json" ".annotations[\"${k}\"]" "${want_v}"
  done
fi

NEW_DESC="$(jq -r '.spec.details.rules[0].description // empty' "${SNAP}")"
if [[ -n "${NEW_DESC}" ]]; then
  mv_expect_jq update "cloud rule description updated to new spec" "${MV_RUN_DIR}/cloud/update-policy.json" '.details.rules[0].description' "${NEW_DESC}"
fi

NEW_EXCLUDED="$(jq -r '[.spec.details.rules[0].excludedPrincipals[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${NEW_EXCLUDED}" ]]; then
  mv_expect_eq update "cloud rule excludedPrincipals updated to new spec" "${NEW_EXCLUDED}" \
    "$(jq -r '[.details.rules[0].excludedPrincipals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")" cloud/update-policy.json
fi

for c_key in $(jq -r '.spec.details.rules[0].conditions // {} | keys[]' "${SNAP}"); do
  want_expr="$(jq -r ".spec.details.rules[0].conditions[\"${c_key}\"].expression // empty" "${SNAP}")"
  want_title="$(jq -r ".spec.details.rules[0].conditions[\"${c_key}\"].title // empty" "${SNAP}")"
  want_desc="$(jq -r ".spec.details.rules[0].conditions[\"${c_key}\"].description // empty" "${SNAP}")"
  [[ -n "${want_expr}" ]] && mv_expect_jq update "cloud condition ${c_key} expression updated to new spec" \
    "${MV_RUN_DIR}/cloud/update-policy.json" ".details.rules[0].conditions[\"${c_key}\"].expression" "${want_expr}"
  [[ -n "${want_title}" ]] && mv_expect_jq update "cloud condition ${c_key} title updated to new spec" \
    "${MV_RUN_DIR}/cloud/update-policy.json" ".details.rules[0].conditions[\"${c_key}\"].title" "${want_title}"
  [[ -n "${want_desc}" ]] && mv_expect_jq update "cloud condition ${c_key} description updated to new spec" \
    "${MV_RUN_DIR}/cloud/update-policy.json" ".details.rules[0].conditions[\"${c_key}\"].description" "${want_desc}"
done

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-policy.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-policy.json")"
mv_record update "createTime preserved across update" INFO cloud/update-policy.json "${CREATE_T} -> ${UPDATE_T}"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady IAMAccessPolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAMAccessPolicy "${POLICY_K8S}" 300
mv_wait_http delete policy-gone "${POLICY_URL}" 404

# Functional check: searchPolicyBindings returns 404 after deletion
code="$(mv_rest delete search-policy-bindings-gone GET "${POLICY_URL}:searchPolicyBindings")"
if [[ "${code}" == "404" ]]; then
  mv_record delete "searchPolicyBindings returns 404 after deletion" PASS cloud/delete-search-policy-bindings-gone.json "HTTP 404"
else
  mv_record delete "searchPolicyBindings returns 404 after deletion" FAIL cloud/delete-search-policy-bindings-gone.json "HTTP ${code}"
fi

mv_cli delete gcloud-describe-policy-deleted -- gcloud iam access-policies describe "${POLICY_K8S}" \
  --project="${GCP_PROJECT_ID}" --location="${LOCATION}" --format=json || true
if grep -q "NOT_FOUND" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-policy-deleted.txt"; then
  mv_record delete "gcloud iam access-policies describe returns NOT_FOUND after deletion" PASS cloud/delete-gcloud-describe-policy-deleted.txt ""
else
  mv_record delete "gcloud iam access-policies describe returns NOT_FOUND after deletion" FAIL cloud/delete-gcloud-describe-policy-deleted.txt "expected NOT_FOUND"
fi

# Audit-log verification: In Cloud Audit Logs, accessPolicy operations log the resource name
# protoPayload.resourceName: projects/.../locations/global/accessPolicies/<id>
# Verifies ordered admin-activity calls: CreateAccessPolicy,UpdateAccessPolicy,DeleteAccessPolicy
mv_expect_audit delete audit-policy "accessPolicies/${POLICY_K8S}" \
  "CreateAccessPolicy,UpdateAccessPolicy,DeleteAccessPolicy"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  for sa in ${SA_NAMES}; do
    mv_delete teardown IAMServiceAccount "${sa}" 300
    sa_url="${IAM_V1}/projects/${GCP_PROJECT_ID}/serviceAccounts/${sa}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
    mv_wait_http teardown "sa-${sa}-gone" "${sa_url}" 404
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
