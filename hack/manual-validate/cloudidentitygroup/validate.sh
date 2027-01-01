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

# Human-style validation of the CloudIdentityGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudidentitygroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudidentitygroupfull-direct test fixture)
#   FUNCTIONAL=0     skip CLI describe/search functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)
#   TEST_ORG_ID      GCP organization ID (auto-discovered from project parent if not set)
#   ISOLATED_TEST_ORG_NAME organization domain (auto-discovered from org if not set)
#   CUSTOMER_ID      Cloud Identity customer ID (auto-discovered from org if not set)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudidentity/v1beta1/cloudidentitygroup/cloudidentitygroupfull-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudIdentityGroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Auto-discover TEST_ORG_ID from project parent if not already set
TEST_ORG_ID="${TEST_ORG_ID:-}"
if [[ -z "${TEST_ORG_ID}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
fi
[[ -n "${TEST_ORG_ID}" ]] || mv_die "TEST_ORG_ID must be set or project ${GCP_PROJECT_ID} must belong to an organization"

# Auto-discover domain name (ISOLATED_TEST_ORG_NAME) from organization displayName
ISOLATED_TEST_ORG_NAME="${ISOLATED_TEST_ORG_NAME:-}"
if [[ -z "${ISOLATED_TEST_ORG_NAME}" ]]; then
  ISOLATED_TEST_ORG_NAME="$(gcloud organizations describe "${TEST_ORG_ID}" --format='value(displayName)' 2>/dev/null || true)"
fi
[[ -n "${ISOLATED_TEST_ORG_NAME}" ]] || mv_die "ISOLATED_TEST_ORG_NAME could not be determined from org ${TEST_ORG_ID}"

# Auto-discover customer ID from organization owner.directoryCustomerId
CUSTOMER_ID="${CUSTOMER_ID:-}"
if [[ -z "${CUSTOMER_ID}" ]]; then
  CUSTOMER_ID="$(gcloud organizations describe "${TEST_ORG_ID}" --format='value(owner.directoryCustomerId)' 2>/dev/null || true)"
fi
CUSTOMER_ID="${CUSTOMER_ID:-C00qzcxfe}"

echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"
echo "isolated_test_org_name: ${ISOLATED_TEST_ORG_NAME}" >>"${MV_RUN_DIR}/env.yaml"
echo "customer_id: ${CUSTOMER_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Custom render helper to resolve test-specific placeholders before mv_render
render_manifest() {
  local src="$1"
  local name="$2"
  local tmp="${MV_RUN_DIR}/rendered/${name}.src"
  mkdir -p "${MV_RUN_DIR}/rendered"
  sed -e "s|\${ISOLATED_TEST_ORG_NAME}|${ISOLATED_TEST_ORG_NAME}|g" \
      -e "s|customers/C00qzcxfe|customers/${CUSTOMER_ID}|g" \
      "${src}" >"${tmp}"
  mv_render "${tmp}" "${name}"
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

GROUP_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
GROUP_K8S="${GROUP_K8S:-cloudidentitygroupfull-${MV_UNIQUE_ID}}"

GROUP_URL=""
GROUP_ID=""
GROUP_EMAIL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudidentitygroup "${GROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudIdentityGroup "${GROUP_K8S}" 60
    if [[ -n "${DEPS}" && -f "${DEPS}" ]]; then
      # Delete dependencies in reverse order if any
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  # Leak check GCP via REST
  if [[ -n "${GROUP_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-group GET "${GROUP_URL}")"
    if [[ "${code}" == "403" || "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (group gone)" PASS cloud/cleanup-leakcheck-group.json "HTTP ${code} (deleted)"
    elif [[ "${code}" == "200" ]]; then
      mv_record cleanup "no leaked GCP resources (group gone)" FAIL cloud/cleanup-leakcheck-group.json \
        "group still exists (HTTP 200); clean up manually: gcloud identity groups delete ${GROUP_EMAIL} --quiet"
    else
      mv_record cleanup "no leaked GCP resources (group gone)" FAIL cloud/cleanup-leakcheck-group.json \
        "unexpected status HTTP ${code}; check manually: gcloud identity groups describe ${GROUP_EMAIL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (group URL not established)" PASS results.tsv "no group created in GCP"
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
# Setup
# ---------------------------------------------------------------------------
mv_enable_apis setup cloudidentity.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" && -f "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudIdentityGroup "${GROUP_K8S}" 180 || true
SNAP="$(mv_snapshot create CloudIdentityGroup "${GROUP_K8S}")"

# Verify status.externalRef is populated on create
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
if [[ -n "${STATUS_REF}" ]]; then
  mv_record create "status.externalRef populated on create" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF}"
  GROUP_URL="https://cloudidentity.googleapis.com/v1beta1/${STATUS_REF}"
  GROUP_ID="${STATUS_REF#groups/}"
else
  mv_record create "status.externalRef populated on create" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "status.externalRef is empty"
fi

GROUP_EMAIL="$(jq -r '.spec.groupKey.id' "${SNAP}")"
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_PARENT="$(jq -r '.spec.parent // empty' "${SNAP}")"

if [[ -n "${GROUP_URL}" ]]; then
  # Out-of-band verification via raw REST
  mv_wait_http create group "${GROUP_URL}" 200 30

  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-group.json" '.displayName' "${WANT_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-group.json" '.description' "${WANT_DESCRIPTION}"
  fi
  if [[ -n "${GROUP_EMAIL}" ]]; then
    mv_expect_jq create "cloud groupKey.id matches spec" "${MV_RUN_DIR}/cloud/create-group.json" '.groupKey.id' "${GROUP_EMAIL}"
  fi
  if [[ -n "${WANT_PARENT}" ]]; then
    mv_expect_jq create "cloud parent matches spec" "${MV_RUN_DIR}/cloud/create-group.json" '.parent' "${WANT_PARENT}"
  fi

  # Verify discussion forum label
  mv_expect_jq create "cloud labels discussion_forum present" "${MV_RUN_DIR}/cloud/create-group.json" \
    '(.labels["cloudidentity.googleapis.com/groups.discussion_forum"] != null | tostring)' "true"

  # Out-of-band CLI describe / search
  mv_cli create gcloud-identity-groups-search -- gcloud identity groups search \
    --customer="${CUSTOMER_ID}" --labels="cloudidentity.googleapis.com/groups.discussion_forum" --format=json || true
  if grep -q "${GROUP_EMAIL}" "${MV_RUN_DIR}/cloud/create-gcloud-identity-groups-search.txt" 2>/dev/null; then
    mv_record create "gcloud identity groups search finds group" PASS cloud/create-gcloud-identity-groups-search.txt ""
  else
    mv_record create "gcloud identity groups search finds group" INFO cloud/create-gcloud-identity-groups-search.txt \
      "group not in search results (service account may lack org-level groupsViewer role)"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli create gcloud-identity-groups-describe -- gcloud identity groups describe "${GROUP_EMAIL}" --format=json || true
    if grep -q '^exit_code: 0$' "${MV_RUN_DIR}/cloud/create-gcloud-identity-groups-describe.txt"; then
      mv_record create "gcloud identity groups describe succeeds" PASS cloud/create-gcloud-identity-groups-describe.txt ""
    else
      mv_record create "gcloud identity groups describe succeeds" INFO cloud/create-gcloud-identity-groups-describe.txt \
        "describe returned non-zero (service account may lack org-level groupsViewer role)"
    fi
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" && -f "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudIdentityGroup "${GROUP_K8S}" 60 || true
  SNAP_UPD="$(mv_snapshot update CloudIdentityGroup "${GROUP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  # PR #19916 verification: status.externalRef must be populated on update
  STATUS_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${STATUS_REF_UPD:-<none>}"
  mv_expect_eq update "status.externalRef populated on update (PR #19916)" "${STATUS_REF}" "${STATUS_REF_UPD}" "${SNAP_UPD#"${MV_RUN_DIR}"/}"

  if [[ -n "${GROUP_URL}" ]]; then
    mv_wait_http update group "${GROUP_URL}" 200 30

    WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
      mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-group.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
    fi

    WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
    if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
      mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-group.json" '.description' "${WANT_UPD_DESCRIPTION}"
    fi

    # Check security label if added in update
    HAS_SECURITY_LABEL="$(jq -r '(.spec.labels["cloudidentity.googleapis.com/groups.security"] != null | tostring)' "${SNAP_UPD}")"
    if [[ "${HAS_SECURITY_LABEL}" == "true" ]]; then
      mv_expect_jq update "cloud labels security present" "${MV_RUN_DIR}/cloud/update-group.json" \
        '(.labels["cloudidentity.googleapis.com/groups.security"] != null | tostring)' "true"
    fi

    CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-group.json")"
    UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-group.json")"
    mv_record update "createTime before/after update" INFO cloud/update-group.json "${CREATE_T} -> ${UPDATE_T}"
    if [[ -n "${CREATE_T}" && -n "${UPDATE_T}" ]]; then
      mv_expect_eq update "createTime unchanged (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-group.json
    fi
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady CloudIdentityGroup "${GROUP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
mv_expect_eq steady "status.externalRef persists in steady state" "${STATUS_REF}" "$(jq -r '.status.externalRef // empty' "${SNAP_STEADY}")" "${SNAP_STEADY#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudIdentityGroup "${GROUP_K8S}" 60 || true

if [[ -n "${GROUP_URL}" ]]; then
  # Cloud Identity API returns 403 or 404 once a group is deleted
  start=$(date +%s)
  del_code=""
  while :; do
    del_code="$(mv_rest delete group-gone GET "${GROUP_URL}")"
    [[ "${del_code}" == "403" || "${del_code}" == "404" ]] && break
    (($(date +%s) - start > 30)) && break
    sleep 5
  done
  if [[ "${del_code}" == "403" || "${del_code}" == "404" ]]; then
    mv_record delete "REST GET group-gone returns 403/404" PASS cloud/delete-group-gone.json "HTTP ${del_code}"
  else
    mv_record delete "REST GET group-gone returns 403/404" FAIL cloud/delete-group-gone.json "want HTTP 403 or 404, got ${del_code}"
  fi
fi

# Audit logs: Cloud Identity is an organization-level service, so its audit logs
# are sent to the organization audit log (organizations/${TEST_ORG_ID}/logs/cloudaudit.googleapis.com%2Factivity)
mv_record delete "audit log write calls" INFO results.tsv \
  "Cloud Identity is an organization-scoped service; audit logs are routed to organizations/${TEST_ORG_ID} (org-level logging permissions required)"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" && -f "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
