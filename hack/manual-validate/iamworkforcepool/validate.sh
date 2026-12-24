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

# Human-style validation of the IAMWorkforcePool controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/iamworkforcepool/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/iam/v1beta1/iamworkforcepool)
#   FUNCTIONAL=1     run functional checks (gcloud describe, providers list, get-iam-policy)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/iam/v1beta1/iamworkforcepool"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init IAMWorkforcePool
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Discover TEST_ORG_ID from project parent if not set.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID must be set or project ${GCP_PROJECT_ID} must belong to an organization"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if 'annotations:' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
with open(sys.argv[1], 'w') as f:
    f.write(content)
" "${manifest}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
  ensure_direct_reconciler "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"
ensure_direct_reconciler "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
  ensure_direct_reconciler "${UPDATE}"
fi

POOL_K8S="$(python3 -c 'import sys, yaml; docs=list(yaml.safe_load_all(open(sys.argv[1]))); print(next(d["metadata"]["name"] for d in docs if d and d.get("kind")=="IAMWorkforcePool"))' "${CREATE}")"
POOL_ID="$(python3 -c 'import sys, yaml; docs=list(yaml.safe_load_all(open(sys.argv[1]))); print(next(d.get("spec",{}).get("resourceID", d["metadata"]["name"]) for d in docs if d and d.get("kind")=="IAMWorkforcePool"))' "${CREATE}")"
LOCATION="$(python3 -c 'import sys, yaml; docs=list(yaml.safe_load_all(open(sys.argv[1]))); print(next(d.get("spec",{}).get("location","global") for d in docs if d and d.get("kind")=="IAMWorkforcePool"))' "${CREATE}")"

IAM_API="https://iam.googleapis.com/v1"
POOL_URL="${IAM_API}/locations/${LOCATION}/workforcePools/${POOL_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get iamworkforcepool "${POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMWorkforcePool "${POOL_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-pool GET "${POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (workforcePool gone)" PASS cloud/cleanup-leakcheck-pool.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    local state
    state="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-pool.json")"
    if [[ "${state}" == "DELETED" ]]; then
      mv_record cleanup "no leaked GCP resources (workforcePool soft-deleted in GCP)" PASS cloud/cleanup-leakcheck-pool.json "state: DELETED"
    else
      mv_record cleanup "no leaked GCP resources (workforcePool gone)" FAIL cloud/cleanup-leakcheck-pool.json \
        "HTTP 200 state=${state}; clean up manually: gcloud iam workforce-pools delete ${POOL_ID} --location=${LOCATION}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (workforcePool gone)" FAIL cloud/cleanup-leakcheck-pool.json \
      "could not verify (HTTP ${code}); check manually: gcloud iam workforce-pools describe ${POOL_ID} --location=${LOCATION}"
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

# --- Phase: setup ------------------------------------------------------------
mv_enable_apis setup iam.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create IAMWorkforcePool "${POOL_K8S}" 600

# Out-of-band verification via REST
mv_wait_http create pool "${POOL_URL}" 200 120

WANT_DISPLAY_NAME="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("displayName", ""))' "${CREATE}")"
mv_expect_jq create "workforcePool displayName matches spec" "${MV_RUN_DIR}/cloud/create-pool.json" '.displayName' "${WANT_DISPLAY_NAME}"

WANT_DESCRIPTION="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("description", ""))' "${CREATE}")"
mv_expect_jq create "workforcePool description matches spec" "${MV_RUN_DIR}/cloud/create-pool.json" '.description' "${WANT_DESCRIPTION}"

WANT_DISABLED="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(str(doc.get("spec", {}).get("disabled", False)).lower())' "${CREATE}")"
mv_expect_jq create "workforcePool disabled matches spec" "${MV_RUN_DIR}/cloud/create-pool.json" '(.disabled // false | tostring)' "${WANT_DISABLED}"

WANT_SESSION_DURATION="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("sessionDuration", ""))' "${CREATE}")"
mv_expect_jq create "workforcePool sessionDuration matches spec" "${MV_RUN_DIR}/cloud/create-pool.json" '.sessionDuration' "${WANT_SESSION_DURATION}"

EXPECTED_PARENT="organizations/${TEST_ORG_ID}"
mv_expect_jq create "workforcePool parent matches spec" "${MV_RUN_DIR}/cloud/create-pool.json" '.parent' "${EXPECTED_PARENT}"
mv_expect_jq create "workforcePool state is ACTIVE" "${MV_RUN_DIR}/cloud/create-pool.json" '.state' "ACTIVE"

# Out-of-band verification via gcloud CLI
mv_cli create gcloud-describe -- gcloud iam workforce-pools describe "${POOL_ID}" --location="${LOCATION}" --format=json
mv_expect_eq create "gcloud describe exit code is 0" "0" "$?" "cloud/create-gcloud-describe.txt"

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create functional-list-providers -- gcloud iam workforce-pools providers list --workforce-pool="${POOL_ID}" --location="${LOCATION}" --format=json
  mv_expect_eq create "functional providers list exit code is 0" "0" "$?" "cloud/create-functional-list-providers.txt"

  mv_cli create functional-get-iam-policy -- gcloud iam workforce-pools get-iam-policy "${POOL_ID}" --location="${LOCATION}" --format=json
  mv_expect_eq create "functional get-iam-policy exit code is 0" "0" "$?" "cloud/create-functional-get-iam-policy.txt"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update IAMWorkforcePool "${POOL_K8S}" 600

  mv_wait_http update pool "${POOL_URL}" 200 120

  NEW_DISPLAY_NAME="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("displayName", ""))' "${UPDATE}")"
  mv_expect_jq update "workforcePool displayName updated" "${MV_RUN_DIR}/cloud/update-pool.json" '.displayName' "${NEW_DISPLAY_NAME}"

  NEW_DESCRIPTION="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("description", ""))' "${UPDATE}")"
  mv_expect_jq update "workforcePool description updated" "${MV_RUN_DIR}/cloud/update-pool.json" '.description' "${NEW_DESCRIPTION}"

  NEW_DISABLED="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(str(doc.get("spec", {}).get("disabled", False)).lower())' "${UPDATE}")"
  mv_expect_jq update "workforcePool disabled updated" "${MV_RUN_DIR}/cloud/update-pool.json" '(.disabled // false | tostring)' "${NEW_DISABLED}"

  NEW_SESSION_DURATION="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("sessionDuration", ""))' "${UPDATE}")"
  mv_expect_jq update "workforcePool sessionDuration updated" "${MV_RUN_DIR}/cloud/update-pool.json" '.sessionDuration' "${NEW_SESSION_DURATION}"

  mv_expect_jq update "workforcePool parent unchanged" "${MV_RUN_DIR}/cloud/update-pool.json" '.parent' "${EXPECTED_PARENT}"
  mv_expect_jq update "workforcePool state is ACTIVE" "${MV_RUN_DIR}/cloud/update-pool.json" '.state' "ACTIVE"

  mv_cli update gcloud-describe -- gcloud iam workforce-pools describe "${POOL_ID}" --location="${LOCATION}" --format=json
  mv_expect_eq update "gcloud describe exit code is 0" "0" "$?" "cloud/update-gcloud-describe.txt"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update functional-get-iam-policy -- gcloud iam workforce-pools get-iam-policy "${POOL_ID}" --location="${LOCATION}" --format=json
    mv_expect_eq update "functional get-iam-policy exit code is 0" "0" "$?" "cloud/update-functional-get-iam-policy.txt"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady IAMWorkforcePool "${POOL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete IAMWorkforcePool "${POOL_K8S}" 600

# In GCP IAM API, workforce pools are soft-deleted: GET returns state DELETED (or 404 once purged)
DEL_CODE="$(mv_rest delete pool-after-delete GET "${POOL_URL}")"
if [[ "${DEL_CODE}" == "200" ]]; then
  mv_expect_jq delete "workforcePool state is DELETED after deletion" "${MV_RUN_DIR}/cloud/delete-pool-after-delete.json" '.state' "DELETED"
else
  mv_expect_http delete "REST GET pool returns 404 after deletion" 404 "${DEL_CODE}" "cloud/delete-pool-after-delete.json"
fi

# gcloud describe confirms state is DELETED (or 404)
desc_rc=0
mv_cli delete gcloud-describe-after-delete -- gcloud iam workforce-pools describe "${POOL_ID}" --location="${LOCATION}" --format=json || desc_rc=$?
if [[ "${desc_rc}" -eq 0 && -s "${MV_RUN_DIR}/cloud/delete-gcloud-describe-after-delete.txt" ]]; then
  DESCRIBE_STATE="$(python3 -c 'import json, sys; lines=[l for l in open(sys.argv[1]) if not l.startswith("$") and not l.startswith("exit_code:")]; print(json.loads("".join(lines)).get("state",""))' "${MV_RUN_DIR}/cloud/delete-gcloud-describe-after-delete.txt" 2>/dev/null || true)"
  mv_expect_eq delete "gcloud describe state is DELETED" "DELETED" "${DESCRIBE_STATE}" "cloud/delete-gcloud-describe-after-delete.txt"
else
  mv_record delete "gcloud describe confirms pool is gone or inaccessible" PASS "cloud/delete-gcloud-describe-after-delete.txt" "exit code ${desc_rc}"
fi

# Functional check: child operations (providers list) fail with NOT_FOUND on deleted pool
if [[ "${FUNCTIONAL}" == "1" ]]; then
  prov_rc=0
  mv_cli delete functional-providers-list-deleted -- gcloud iam workforce-pools providers list --workforce-pool="${POOL_ID}" --location="${LOCATION}" --format=json || prov_rc=$?
  mv_expect_eq delete "child providers list on deleted pool fails" "1" "${prov_rc}" "cloud/delete-functional-providers-list-deleted.txt"

  # Standard org list without --show-deleted must omit the deleted pool once converged
  list_start=$(date +%s)
  found_active=""
  while :; do
    mv_cli delete gcloud-list-active -- gcloud iam workforce-pools list --location="${LOCATION}" --organization="${TEST_ORG_ID}" --format=json
    found_active="$(python3 -c 'import json, sys; lines=[l for l in open(sys.argv[1]) if not l.startswith("$") and not l.startswith("exit_code:")]; items=json.loads("".join(lines)); print(next((x["name"] for x in items if x.get("name","").endswith("/" + sys.argv[2])), ""))' "${MV_RUN_DIR}/cloud/delete-gcloud-list-active.txt" "${POOL_ID}" 2>/dev/null || true)"
    [[ -z "${found_active}" ]] && break
    (($(date +%s) - list_start > 60)) && break
    sleep 5
  done
  mv_expect_eq delete "standard org list omits deleted pool" "" "${found_active}" "cloud/delete-gcloud-list-active.txt"
fi

# Cloud Audit Logs check
# Activity audit logs for organization-scoped resources reside in the organization log bucket,
# which may not be visible in project-scoped audit logs when using project credentials.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"workforcePools\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on workforcePools" "CreateWorkforcePool,UpdateWorkforcePool,DeleteWorkforcePool" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "audit log write calls on workforcePools" INFO "cloud/delete-audit.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
fi

if grep -E 'panic:|fatal error:' "${MV_RUN_DIR}/manager.log" >"${MV_RUN_DIR}/k8s/teardown-panics.txt" 2>&1; then
  mv_record teardown "no panics in manager.log" FAIL k8s/teardown-panics.txt "panic detected"
else
  mv_record teardown "no panics in manager.log" PASS manager.log "no panics detected"
fi
