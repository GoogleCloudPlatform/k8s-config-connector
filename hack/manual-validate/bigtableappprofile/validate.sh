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

# Human-style validation of the BigtableAppProfile controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigtableappprofile/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the bigtableappprofile-direct test fixture)
#   FUNCTIONAL=1     run functional checks (gcloud list and verify routing cluster in instance)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigtable/v1beta1/bigtableappprofile/bigtableappprofile-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigtableAppProfile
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
  INSTANCE_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='BigtableInstance'))")"
  INSTANCE_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='BigtableInstance'))")"
fi

APP_PROFILE_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='BigtableAppProfile'))")"
APP_PROFILE_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='BigtableAppProfile'))")"

BIGTABLE_ADMIN_URL="https://bigtableadmin.googleapis.com/v2/projects/${GCP_PROJECT_ID}"
INSTANCE_URL="${BIGTABLE_ADMIN_URL}/instances/${INSTANCE_ID}"
APP_PROFILES_URL="${INSTANCE_URL}/appProfiles"
APP_PROFILE_URL="${APP_PROFILES_URL}/${APP_PROFILE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigtableappprofile "${APP_PROFILE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableAppProfile "${APP_PROFILE_K8S}" 600
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get bigtableinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup BigtableInstance "${INSTANCE_K8S}" 600
    fi
  fi
  local code_profile code_instance
  code_profile="$(mv_rest cleanup leakcheck-appprofile GET "${APP_PROFILE_URL}")"
  if [[ "${code_profile}" == "404" ]]; then
    mv_record cleanup "no leaked GCP app profile" PASS cloud/cleanup-leakcheck-appprofile.json "HTTP 404"
  elif [[ "${code_profile}" != "200" ]]; then
    mv_record cleanup "no leaked GCP app profile" FAIL cloud/cleanup-leakcheck-appprofile.json \
      "could not verify (HTTP ${code_profile}); check manually: gcloud bigtable app-profiles describe ${APP_PROFILE_ID} --instance ${INSTANCE_ID} --project ${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP app profile" FAIL cloud/cleanup-leakcheck-appprofile.json \
      "HTTP ${code_profile}; clean up manually: gcloud bigtable app-profiles delete ${APP_PROFILE_ID} --instance ${INSTANCE_ID} --project ${GCP_PROJECT_ID} --quiet"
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
mv_wait_ready create BigtableAppProfile "${APP_PROFILE_K8S}" 300
SNAP="$(mv_snapshot create BigtableAppProfile "${APP_PROFILE_K8S}")"

# Verify status fields
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/appProfiles/${APP_PROFILE_ID}"
mv_expect_jq create "status.externalRef matches canonical resource name" "${SNAP}" '.status.externalRef' "${EXPECTED_NAME}"
mv_expect_jq create "status.name matches canonical resource name" "${SNAP}" '.status.name' "${EXPECTED_NAME}"

# Out-of-band REST and CLI checks
mv_wait_http create appprofile "${APP_PROFILE_URL}" 200 120
mv_cli create gcloud-describe -- gcloud bigtable app-profiles describe "${APP_PROFILE_ID}" --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

# Verify spec fields in cloud response
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-appprofile.json" '.description' "${WANT_DESC}"
fi

WANT_SINGLE_CLUSTER="$(jq -r '.spec.singleClusterRouting.clusterId // empty' "${SNAP}")"
if [[ -n "${WANT_SINGLE_CLUSTER}" ]]; then
  mv_expect_jq create "cloud singleClusterRouting.clusterId matches spec" "${MV_RUN_DIR}/cloud/create-appprofile.json" '.singleClusterRouting.clusterId' "${WANT_SINGLE_CLUSTER}"
  WANT_TX="$(jq -r '.spec.singleClusterRouting.allowTransactionalWrites // empty' "${SNAP}")"
  if [[ -n "${WANT_TX}" ]]; then
    mv_expect_jq create "cloud singleClusterRouting.allowTransactionalWrites matches spec" "${MV_RUN_DIR}/cloud/create-appprofile.json" '.singleClusterRouting.allowTransactionalWrites | tostring' "${WANT_TX}"
  fi
fi

WANT_PRIORITY="$(jq -r '.spec.standardIsolation.priority // empty' "${SNAP}")"
if [[ -n "${WANT_PRIORITY}" ]]; then
  mv_expect_jq create "cloud standardIsolation.priority matches spec" "${MV_RUN_DIR}/cloud/create-appprofile.json" '.standardIsolation.priority' "${WANT_PRIORITY}"
fi

WANT_DATABOOST="$(jq -r '.spec.dataBoostIsolationReadOnly.computeBillingOwner // empty' "${SNAP}")"
if [[ -n "${WANT_DATABOOST}" ]]; then
  mv_expect_jq create "cloud dataBoostIsolationReadOnly.computeBillingOwner matches spec" "${MV_RUN_DIR}/cloud/create-appprofile.json" '.dataBoostIsolationReadOnly.computeBillingOwner' "${WANT_DATABOOST}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud bigtable app-profiles list --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "/appProfiles/${APP_PROFILE_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
    mv_record create "functional check: app profile listed under instance" PASS cloud/create-gcloud-list.txt "found ${APP_PROFILE_ID}"
  else
    mv_record create "functional check: app profile listed under instance" FAIL cloud/create-gcloud-list.txt "app profile ${APP_PROFILE_ID} not found in list"
  fi
fi

# ---------------------------------------------------------------------------
# Phase: update
# ---------------------------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigtableAppProfile "${APP_PROFILE_K8S}" 300
  SNAP="$(mv_snapshot update BigtableAppProfile "${APP_PROFILE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef preserved on update (the specific behavior verified in PR #19901)
  mv_expect_jq update "status.externalRef preserved on update" "${SNAP}" '.status.externalRef' "${EXPECTED_NAME}"
  mv_expect_jq update "status.name preserved on update" "${SNAP}" '.status.name' "${EXPECTED_NAME}"

  mv_wait_http update appprofile "${APP_PROFILE_URL}" 200 120
  mv_cli update gcloud-describe -- gcloud bigtable app-profiles describe "${APP_PROFILE_ID}" --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

  # Verify updated spec fields in cloud response
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-appprofile.json" '.description' "${WANT_UPDATED_DESC}"
  fi

  WANT_MULTI_CLUSTER="$(jq -r '.spec.multiClusterRoutingUseAny // empty' "${SNAP}")"
  if [[ "${WANT_MULTI_CLUSTER}" == "true" ]]; then
    WANT_CLUSTER_IDS="$(jq -r '[.spec.multiClusterRoutingClusterIds[]?] | sort | join(",")' "${SNAP}")"
    GOT_CLUSTER_IDS="$(jq -r '[.multiClusterRoutingUseAny.clusterIds[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-appprofile.json")"
    mv_expect_eq update "cloud multiClusterRoutingUseAny.clusterIds matches spec" "${WANT_CLUSTER_IDS}" "${GOT_CLUSTER_IDS}" "cloud/update-appprofile.json"
    mv_expect_jq update "cloud singleClusterRouting removed after switching to multiClusterRouting" "${MV_RUN_DIR}/cloud/update-appprofile.json" '.singleClusterRouting // empty' ""
  fi

  WANT_UPDATED_PRIORITY="$(jq -r '.spec.standardIsolation.priority // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATED_PRIORITY}" ]]; then
    mv_expect_jq update "cloud standardIsolation.priority updated to new spec" "${MV_RUN_DIR}/cloud/update-appprofile.json" '.standardIsolation.priority' "${WANT_UPDATED_PRIORITY}"
  fi

  ETAG_BEFORE="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/create-appprofile.json")"
  ETAG_AFTER="$(jq -r '.etag // empty' "${MV_RUN_DIR}/cloud/update-appprofile.json")"
  mv_record update "etag before/after update" INFO cloud/update-appprofile.json "${ETAG_BEFORE} -> ${ETAG_AFTER}"
fi

# ---------------------------------------------------------------------------
# Phase: steady state (no spurious writes after Ready)
# ---------------------------------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady BigtableAppProfile "${APP_PROFILE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# ---------------------------------------------------------------------------
# Phase: delete
# ---------------------------------------------------------------------------
mv_delete delete BigtableAppProfile "${APP_PROFILE_K8S}" 300
mv_wait_http delete appprofile-gone "${APP_PROFILE_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud bigtable app-profiles list --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "/appProfiles/${APP_PROFILE_ID}\"" "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt"; then
    mv_record delete "functional check: app profile no longer listed under instance" FAIL cloud/delete-gcloud-list.txt "app profile ${APP_PROFILE_ID} still in list"
  else
    mv_record delete "functional check: app profile no longer listed under instance" PASS cloud/delete-gcloud-list.txt "app profile ${APP_PROFILE_ID} gone from list"
  fi
fi

mv_expect_audit delete audit-appprofile "instances/${INSTANCE_ID}/appProfiles/${APP_PROFILE_ID}" \
  "CreateAppProfile,UpdateAppProfile,DeleteAppProfile" 300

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
