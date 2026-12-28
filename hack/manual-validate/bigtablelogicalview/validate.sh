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

# Human-style validation of the BigtableLogicalView controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigtablelogicalview/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/bigtable/v1alpha1/bigtablelogicalview)
#   FUNCTIONAL=1     run functional checks (gcloud list and verify logical view in instance)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigtable/v1alpha1/bigtablelogicalview"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigtableLogicalView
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

# Resource identifiers derived from fixture
INSTANCE_K8S=""
INSTANCE_ID=""
if [[ -n "${DEPS}" ]]; then
  INSTANCE_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind')=='BigtableInstance'), ''))")"
  INSTANCE_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next((d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='BigtableInstance'), ''))")"
fi
if [[ -z "${INSTANCE_ID}" ]]; then
  INSTANCE_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); ref=next((d.get('spec',{}).get('instanceRef',{}) for d in docs if d and d.get('kind')=='BigtableLogicalView'), {}); print(ref.get('name') or ref.get('external', '').split('/')[-1])")"
fi

LOGICAL_VIEW_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='BigtableLogicalView'))")"
LOGICAL_VIEW_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='BigtableLogicalView'))")"

BIGTABLE_ADMIN_URL="https://bigtableadmin.googleapis.com/v2/projects/${GCP_PROJECT_ID}"
INSTANCE_URL="${BIGTABLE_ADMIN_URL}/instances/${INSTANCE_ID}"
LOGICAL_VIEWS_URL="${INSTANCE_URL}/logicalViews"
LOGICAL_VIEW_URL="${LOGICAL_VIEWS_URL}/${LOGICAL_VIEW_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  # If logical view has deletionProtection enabled, disable it so deletion can succeed
  gcloud bigtable logical-views update "${LOGICAL_VIEW_ID}" --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --deletion-protection=false --quiet >/dev/null 2>&1 || true

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigtablelogicalview "${LOGICAL_VIEW_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableLogicalView "${LOGICAL_VIEW_K8S}" 300
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get bigtableinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableInstance "${INSTANCE_K8S}" 600
    fi
  fi

  local code_view code_instance
  code_view="$(mv_rest cleanup leakcheck-logicalview GET "${LOGICAL_VIEW_URL}")"
  if [[ "${code_view}" == "404" ]]; then
    mv_record cleanup "no leaked GCP logical view" PASS cloud/cleanup-leakcheck-logicalview.json "HTTP 404"
  elif [[ "${code_view}" != "200" ]]; then
    mv_record cleanup "no leaked GCP logical view" FAIL cloud/cleanup-leakcheck-logicalview.json \
      "could not verify (HTTP ${code_view}); check manually: gcloud bigtable logical-views describe ${LOGICAL_VIEW_ID} --instance ${INSTANCE_ID} --project ${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP logical view" FAIL cloud/cleanup-leakcheck-logicalview.json \
      "HTTP ${code_view}; clean up manually: gcloud bigtable logical-views delete ${LOGICAL_VIEW_ID} --instance ${INSTANCE_ID} --project ${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${INSTANCE_ID}" ]]; then
    code_instance="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
    if [[ "${code_instance}" == "404" ]]; then
      mv_record cleanup "no leaked GCP instance" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code_instance}" != "200" ]]; then
      mv_record cleanup "no leaked GCP instance" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code_instance}); check manually: gcloud bigtable instances describe ${INSTANCE_ID} --project ${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP instance" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code_instance}; clean up manually: gcloud bigtable instances delete ${INSTANCE_ID} --project ${GCP_PROJECT_ID} --quiet"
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
# Setup: enable APIs and start local KCC
# ---------------------------------------------------------------------------
mv_enable_apis setup bigtableadmin.googleapis.com bigtable.googleapis.com logging.googleapis.com
mv_up

# ---------------------------------------------------------------------------
# Phase: dependencies
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps BigtableInstance "${INSTANCE_K8S}" 600
  mv_wait_http deps instance "${INSTANCE_URL}" 200 120
  mv_cli deps gcloud-describe-instance -- gcloud bigtable instances describe "${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# ---------------------------------------------------------------------------
# Phase: create
# ---------------------------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigtableLogicalView "${LOGICAL_VIEW_K8S}" 300
SNAP="$(mv_snapshot create BigtableLogicalView "${LOGICAL_VIEW_K8S}")"

# Verify status fields
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/logicalViews/${LOGICAL_VIEW_ID}"
mv_expect_jq create "status.externalRef matches canonical resource name" "${SNAP}" '.status.externalRef' "${EXPECTED_NAME}"
mv_expect_jq create "status.name matches canonical resource name" "${SNAP}" '.status.name' "${EXPECTED_NAME}"

# Out-of-band REST and CLI checks
mv_wait_http create logicalview "${LOGICAL_VIEW_URL}" 200 120
mv_cli create gcloud-describe -- gcloud bigtable logical-views describe "${LOGICAL_VIEW_ID}" --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

# Verify spec fields in cloud response
WANT_QUERY="$(jq -r '.spec.query // empty' "${SNAP}")"
if [[ -n "${WANT_QUERY}" ]]; then
  mv_expect_jq create "cloud query matches spec" "${MV_RUN_DIR}/cloud/create-logicalview.json" '.query' "${WANT_QUERY}"
fi

WANT_DP="$(jq -r '.spec.deletionProtection // false' "${SNAP}")"
GOT_DP="$(jq -r '.deletionProtection // false' "${MV_RUN_DIR}/cloud/create-logicalview.json")"
mv_expect_eq create "cloud deletionProtection matches spec" "${WANT_DP}" "${GOT_DP}" "cloud/create-logicalview.json"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud bigtable logical-views list --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "/logicalViews/${LOGICAL_VIEW_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
    mv_record create "functional check: logical view listed under instance" PASS cloud/create-gcloud-list.txt "found ${LOGICAL_VIEW_ID}"
  else
    mv_record create "functional check: logical view listed under instance" FAIL cloud/create-gcloud-list.txt "logical view ${LOGICAL_VIEW_ID} not found in list"
  fi
fi

# ---------------------------------------------------------------------------
# Phase: update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  GEN_BEFORE="$(jq -r '.metadata.generation' "${SNAP}")"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigtableLogicalView "${LOGICAL_VIEW_K8S}" 300
  SNAP="$(mv_snapshot update BigtableLogicalView "${LOGICAL_VIEW_K8S}")"
  EXPECTED_GEN="$(( GEN_BEFORE + 1 ))"
  mv_expect_jq update "k8s generation advanced by 1" "${SNAP}" '.metadata.generation' "${EXPECTED_GEN}"

  # Verify status.externalRef preserved on update (the specific behavior verified in PR #19901)
  mv_expect_jq update "status.externalRef preserved on update" "${SNAP}" '.status.externalRef' "${EXPECTED_NAME}"
  mv_expect_jq update "status.name preserved on update" "${SNAP}" '.status.name' "${EXPECTED_NAME}"

  mv_wait_http update logicalview "${LOGICAL_VIEW_URL}" 200 120
  mv_cli update gcloud-describe -- gcloud bigtable logical-views describe "${LOGICAL_VIEW_ID}" --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

  # Verify updated spec fields in cloud response
  WANT_UPDATED_QUERY="$(jq -r '.spec.query // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATED_QUERY}" ]]; then
    mv_expect_jq update "cloud query updated to new spec" "${MV_RUN_DIR}/cloud/update-logicalview.json" '.query' "${WANT_UPDATED_QUERY}"
  fi

  WANT_UPDATED_DP="$(jq -r '.spec.deletionProtection // false' "${SNAP}")"
  GOT_UPDATED_DP="$(jq -r '.deletionProtection // false' "${MV_RUN_DIR}/cloud/update-logicalview.json")"
  mv_expect_eq update "cloud deletionProtection updated to new spec" "${WANT_UPDATED_DP}" "${GOT_UPDATED_DP}" "cloud/update-logicalview.json"

  ETAG_BEFORE="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/create-logicalview.json")"
  ETAG_AFTER="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/update-logicalview.json")"
  mv_record update "etag before/after update" INFO cloud/update-logicalview.json "${ETAG_BEFORE} -> ${ETAG_AFTER}"
fi

# ---------------------------------------------------------------------------
# Phase: steady state (no spurious writes after Ready)
# ---------------------------------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady BigtableLogicalView "${LOGICAL_VIEW_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# ---------------------------------------------------------------------------
# Phase: delete
# ---------------------------------------------------------------------------
mv_delete delete BigtableLogicalView "${LOGICAL_VIEW_K8S}" 300
mv_wait_http delete logicalview-gone "${LOGICAL_VIEW_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud bigtable logical-views list --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "/logicalViews/${LOGICAL_VIEW_ID}\"" "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt"; then
    mv_record delete "functional check: logical view no longer listed under instance" FAIL cloud/delete-gcloud-list.txt "logical view ${LOGICAL_VIEW_ID} still in list"
  else
    mv_record delete "functional check: logical view no longer listed under instance" PASS cloud/delete-gcloud-list.txt "logical view ${LOGICAL_VIEW_ID} gone from list"
  fi
fi

mv_expect_audit delete audit-logicalview "instances/${INSTANCE_ID}/logicalViews/${LOGICAL_VIEW_ID}" \
  "CreateLogicalView,UpdateLogicalView,DeleteLogicalView" 120

# ---------------------------------------------------------------------------
# Phase: teardown dependencies
# ---------------------------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown BigtableInstance "${INSTANCE_K8S}" 600
  mv_wait_http teardown instance-gone "${INSTANCE_URL}" 404 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
