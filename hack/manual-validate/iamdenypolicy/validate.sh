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

# Human-style validation of the IAMDenyPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iamdenypolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the iamdenypolicy-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (gcloud list / get)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/iam/v1alpha1/iamdenypolicy/iamdenypolicy-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init IAMDenyPolicy
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

substitute_project_id() {
  local f="$1"
  python3 -c "
import sys
with open(sys.argv[1], 'r') as fp:
    c = fp.read()
c = c.replace(sys.argv[2], sys.argv[3])
with open(sys.argv[1], 'w') as fp:
    fp.write(c)
" "${f}" "projectiam-${MV_UNIQUE_ID}" "${GCP_PROJECT_ID}"
}

# Pre-render manifests to derive resource names.
# In single-project sandbox environments where resourcemanager.projects.create is restricted,
# map projectiam-${uniqueId} references directly to GCP_PROJECT_ID.
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  # Strip Project resource from dependencies if present, as sandbox uses pre-existing GCP_PROJECT_ID
  python3 -c "
import yaml
with open('${DEPS}', 'r') as f:
    docs = list(yaml.safe_load_all(f))
filtered = [d for d in docs if d and d.get('kind') != 'Project']
with open('${DEPS}', 'w') as f:
    yaml.dump_all(filtered, f)
"
  substitute_project_id "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
substitute_project_id "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  substitute_project_id "${UPDATE}"
fi

POLICY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | sed 's/["'\'']//g')"
POLICY_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | sed 's/["'\'']//g' || true)"
POLICY_ID="${POLICY_ID:-${POLICY_K8S}}"

# Service Account name if defined in dependencies
SA_K8S=""
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  SA_K8S="$(grep -A 5 'kind:[[:space:]]*IAMServiceAccount' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' | sed 's/["'\'']//g' || true)"
fi
PROJECT_ID="${GCP_PROJECT_ID}"

ATTACHMENT_POINT_URL="cloudresourcemanager.googleapis.com%252Fprojects%252F${PROJECT_ID}"
ATTACHMENT_POINT_CLI="cloudresourcemanager.googleapis.com/projects/${PROJECT_ID}"
IAM_V2="https://iam.googleapis.com/v2/policies"
POLICY_URL="${IAM_V2}/${ATTACHMENT_POINT_URL}/denypolicies/${POLICY_ID}"

if [[ -n "${SA_K8S}" ]]; then
  SA_EMAIL="${SA_K8S}@${PROJECT_ID}.iam.gserviceaccount.com"
  SA_URL="https://iam.googleapis.com/v1/projects/${PROJECT_ID}/serviceAccounts/${SA_EMAIL}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get iamdenypolicy "${POLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMDenyPolicy "${POLICY_K8S}" 300
    if [[ -n "${SA_K8S}" ]]; then
      mv_kubectl get iamserviceaccount "${SA_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMServiceAccount "${SA_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-policy GET "${POLICY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (deny policy gone)" PASS cloud/cleanup-leakcheck-policy.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (deny policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "could not verify (HTTP ${code}); check manually: gcloud iam policies get ${POLICY_ID} --attachment-point=${ATTACHMENT_POINT_CLI} --kind=denypolicies"
  else
    mv_record cleanup "no leaked GCP resources (deny policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "HTTP ${code}; clean up manually: gcloud iam policies delete ${POLICY_ID} --attachment-point=${ATTACHMENT_POINT_CLI} --kind=denypolicies"
  fi

  if [[ -n "${SA_K8S}" ]]; then
    local sa_code
    sa_code="$(mv_rest cleanup leakcheck-sa GET "${SA_URL}")"
    if [[ "${sa_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (service account gone)" PASS cloud/cleanup-leakcheck-sa.json "HTTP 404"
    elif [[ "${sa_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (service account gone)" FAIL cloud/cleanup-leakcheck-sa.json \
        "could not verify (HTTP ${sa_code}); check manually: gcloud iam service-accounts describe ${SA_EMAIL} --project=${PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (service account gone)" FAIL cloud/cleanup-leakcheck-sa.json \
        "HTTP ${sa_code}; clean up manually: gcloud iam service-accounts delete ${SA_EMAIL} --project=${PROJECT_ID}"
    fi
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
mv_enable_apis setup iam.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" && -s "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${SA_K8S}" ]]; then
    mv_wait_ready deps IAMServiceAccount "${SA_K8S}" 300
    mv_wait_http deps sa "${SA_URL}" 200
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAMDenyPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot create IAMDenyPolicy "${POLICY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.rules[0].description // empty' "${SNAP}")"
WANT_DENIED_PERMS="$(jq -r '[.spec.rules[0].denyRule.deniedPermissions[]?] | sort | join(",")' "${SNAP}")"
WANT_EXCEPTION_PERMS="$(jq -r '[.spec.rules[0].denyRule.exceptionPermissions[]?] | sort | join(",")' "${SNAP}")"
WANT_DENIED_PRINCIPALS="$(jq -r '[.spec.rules[0].denyRule.deniedPrincipals[]?] | sort | join(",")' "${SNAP}")"
WANT_EXCEPTION_PRINCIPALS="$(jq -r '[.spec.rules[0].denyRule.exceptionPrincipals[]?] | sort | join(",")' "${SNAP}")"

mv_wait_http create policy "${POLICY_URL}" 200

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud rule description matches spec" "${MV_RUN_DIR}/cloud/create-policy.json" '.rules[0].description' "${WANT_DESCRIPTION}"
fi

GOT_DENIED_PERMS="$(jq -r '[.rules[0].denyRule.deniedPermissions[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
mv_expect_eq create "cloud deniedPermissions match spec" "${WANT_DENIED_PERMS}" "${GOT_DENIED_PERMS}" "cloud/create-policy.json"

if [[ -n "${WANT_EXCEPTION_PERMS}" ]]; then
  GOT_EXCEPTION_PERMS="$(jq -r '[.rules[0].denyRule.exceptionPermissions[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
  mv_expect_eq create "cloud exceptionPermissions match spec" "${WANT_EXCEPTION_PERMS}" "${GOT_EXCEPTION_PERMS}" "cloud/create-policy.json"
fi

GOT_DENIED_PRINCIPALS="$(jq -r '[.rules[0].denyRule.deniedPrincipals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
mv_expect_eq create "cloud deniedPrincipals match spec" "${WANT_DENIED_PRINCIPALS}" "${GOT_DENIED_PRINCIPALS}" "cloud/create-policy.json"

if [[ -n "${WANT_EXCEPTION_PRINCIPALS}" ]]; then
  GOT_EXCEPTION_PRINCIPALS="$(jq -r '[.rules[0].denyRule.exceptionPrincipals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-policy.json")"
  mv_expect_eq create "cloud exceptionPrincipals match spec" "${WANT_EXCEPTION_PRINCIPALS}" "${GOT_EXCEPTION_PRINCIPALS}" "cloud/create-policy.json"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if mv_cli create gcloud-get-policy -- gcloud iam policies get "${POLICY_ID}" \
    --attachment-point="${ATTACHMENT_POINT_CLI}" --kind=denypolicies --format=json; then
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-get-policy.txt" "${MV_RUN_DIR}/cloud/create-gcloud-get-policy.json"
    mv_expect_jq create "gcloud iam policies get returns created deny policy" "${MV_RUN_DIR}/cloud/create-gcloud-get-policy.json" \
      '(.name | contains("denypolicies/'"${POLICY_ID}"'")) | tostring' "true"
  else
    mv_record create "gcloud iam policies get returns created deny policy" FAIL cloud/create-gcloud-get-policy.txt "gcloud exit non-zero"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update IAMDenyPolicy "${POLICY_K8S}" 300
  SNAP="$(mv_snapshot update IAMDenyPolicy "${POLICY_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_DESCRIPTION="$(jq -r '.spec.rules[0].description // empty' "${SNAP}")"
  WANT_DENIED_PERMS="$(jq -r '[.spec.rules[0].denyRule.deniedPermissions[]?] | sort | join(",")' "${SNAP}")"
  WANT_EXCEPTION_PERMS="$(jq -r '[.spec.rules[0].denyRule.exceptionPermissions[]?] | sort | join(",")' "${SNAP}")"
  WANT_DENIED_PRINCIPALS="$(jq -r '[.spec.rules[0].denyRule.deniedPrincipals[]?] | sort | join(",")' "${SNAP}")"
  WANT_EXCEPTION_PRINCIPALS="$(jq -r '[.spec.rules[0].denyRule.exceptionPrincipals[]?] | sort | join(",")' "${SNAP}")"

  mv_wait_http update policy "${POLICY_URL}" 200
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-policy.json" '.displayName' "${WANT_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud rule description updated to new spec" "${MV_RUN_DIR}/cloud/update-policy.json" '.rules[0].description' "${WANT_DESCRIPTION}"
  fi

  GOT_DENIED_PERMS="$(jq -r '[.rules[0].denyRule.deniedPermissions[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
  mv_expect_eq update "cloud deniedPermissions updated to new spec" "${WANT_DENIED_PERMS}" "${GOT_DENIED_PERMS}" "cloud/update-policy.json"

  if [[ -n "${WANT_EXCEPTION_PERMS}" ]]; then
    GOT_EXCEPTION_PERMS="$(jq -r '[.rules[0].denyRule.exceptionPermissions[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
    mv_expect_eq update "cloud exceptionPermissions updated to new spec" "${WANT_EXCEPTION_PERMS}" "${GOT_EXCEPTION_PERMS}" "cloud/update-policy.json"
  fi

  GOT_DENIED_PRINCIPALS="$(jq -r '[.rules[0].denyRule.deniedPrincipals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
  mv_expect_eq update "cloud deniedPrincipals unchanged" "${WANT_DENIED_PRINCIPALS}" "${GOT_DENIED_PRINCIPALS}" "cloud/update-policy.json"

  if [[ -n "${WANT_EXCEPTION_PRINCIPALS}" ]]; then
    GOT_EXCEPTION_PRINCIPALS="$(jq -r '[.rules[0].denyRule.exceptionPrincipals[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-policy.json")"
    mv_expect_eq update "cloud exceptionPrincipals unchanged" "${WANT_EXCEPTION_PRINCIPALS}" "${GOT_EXCEPTION_PRINCIPALS}" "cloud/update-policy.json"
  fi
fi

# --- Phase: steady state (no flapping) -------------------------------------
sleep 20
SNAP="$(mv_snapshot steady IAMDenyPolicy "${POLICY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAMDenyPolicy "${POLICY_K8S}" 300
mv_wait_http delete policy-gone "${POLICY_URL}" 404

EXPECTED_AUDIT="CreatePolicy,DeletePolicy"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreatePolicy,UpdatePolicy,DeletePolicy"
fi
mv_expect_audit delete audit-deny-policy "denypolicies/${POLICY_ID}" "${EXPECTED_AUDIT}"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" && -s "${DEPS}" ]]; then
  if [[ -n "${SA_K8S}" ]]; then
    mv_delete teardown IAMServiceAccount "${SA_K8S}" 300
    mv_wait_http teardown sa-gone "${SA_URL}" 404
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
