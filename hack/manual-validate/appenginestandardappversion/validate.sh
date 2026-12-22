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

# Human-style validation of the AppEngineStandardAppVersion controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/appenginestandardappversion/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the appenginestandardappversionbasic test fixture)
#   FUNCTIONAL=0     skip the functional CLI checks (gcloud describe / list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/appengine/v1alpha1/appenginestandardappversion/appenginestandardappversionbasic}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AppEngineStandardAppVersion
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Names derived from the fixture (resourceIDs) so out-of-band checks never ask KCC.
VERSION_K8S="appenginestandardappversion-${MV_UNIQUE_ID}"
VERSION_ID="v${MV_UNIQUE_ID}"
DEP_VERSION_K8S="appenginestandardappversion-dep-${MV_UNIQUE_ID}"
DEP_VERSION_ID="vdep${MV_UNIQUE_ID}"
SERVICE_ID="default"

APPENGINE_BASE="https://appengine.googleapis.com/v1/apps/${GCP_PROJECT_ID}/services/${SERVICE_ID}"
VERSION_URL="${APPENGINE_BASE}/versions/${VERSION_ID}"
DEP_VERSION_URL="${APPENGINE_BASE}/versions/${DEP_VERSION_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get appenginestandardappversion "${VERSION_K8S}" >/dev/null 2>&1 && mv_delete cleanup AppEngineStandardAppVersion "${VERSION_K8S}" 300
    mv_kubectl get appenginestandardappversion "${DEP_VERSION_K8S}" >/dev/null 2>&1 && mv_delete cleanup AppEngineStandardAppVersion "${DEP_VERSION_K8S}" 300
  fi
  # If dep version was abandoned by KCC, ensure it is deleted from GCP
  mv_rest cleanup delete-dep-version DELETE "${DEP_VERSION_URL}" >/dev/null 2>&1 || true

  local code dep_code
  code="$(mv_rest cleanup leakcheck-version GET "${VERSION_URL}")"
  dep_code="$(mv_rest cleanup leakcheck-dep-version GET "${DEP_VERSION_URL}")"
  if [[ "${code}" == "404" && "${dep_code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (versions gone)" PASS cloud/cleanup-leakcheck-version.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (versions gone)" FAIL cloud/cleanup-leakcheck-version.json \
      "code=${code} dep_code=${dep_code}; clean up manually: gcloud app versions delete ${VERSION_ID} ${DEP_VERSION_ID} --service=${SERVICE_ID} --project=${GCP_PROJECT_ID} -q"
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
mv_enable_apis setup appengine.googleapis.com storage.googleapis.com logging.googleapis.com

# Ensure deployment files referenced by the fixture exist in the project's App Engine staging bucket.
STAGING_BUCKET="staging.${GCP_PROJECT_ID}.appspot.com"
for f in "05e6871e9161335ea72fe540fb798803633b43ba" "fccc0c6d2e2fcb05c84f69f40c7a613d2338e8d8"; do
  if ! gcloud storage ls "gs://${STAGING_BUCKET}/${f}" >/dev/null 2>&1; then
    echo "dummy deployment file" | gcloud storage cp - "gs://${STAGING_BUCKET}/${f}" >/dev/null 2>&1 || true
  fi
done

mv_up

# --- Phase: dependencies -----------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
mv_apply deps "${DEPS}"
mv_wait_ready deps AppEngineStandardAppVersion "${DEP_VERSION_K8S}" 600
mv_wait_http deps dep-version "${DEP_VERSION_URL}?view=FULL" 200
mv_cli deps gcloud-describe-dep-version -- gcloud app versions describe "${DEP_VERSION_ID}" --service="${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create AppEngineStandardAppVersion "${VERSION_K8S}" 600
SNAP="$(mv_snapshot create AppEngineStandardAppVersion "${VERSION_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create version "${VERSION_URL}?view=FULL" 200
VERSION_RESP="${MV_RUN_DIR}/cloud/create-version.json"

# Compare spec fields to cloud GET response
WANT_ID="$(jq -r '.spec.resourceID // .metadata.name' "${SNAP}")"
WANT_RUNTIME="$(jq -r '.spec.runtime' "${SNAP}")"
WANT_INSTANCE_CLASS="$(jq -r '.spec.instanceClass' "${SNAP}")"
WANT_ENV_PORT="$(jq -r '.spec.envVariables.PORT' "${SNAP}")"
WANT_MAX_CONCURRENT="$(jq -r '.spec.automaticScaling.maxConcurrentRequests' "${SNAP}")"
WANT_MIN_IDLE="$(jq -r '.spec.automaticScaling.minIdleInstances' "${SNAP}")"
WANT_MAX_IDLE="$(jq -r '.spec.automaticScaling.maxIdleInstances' "${SNAP}")"
WANT_MIN_PENDING="$(jq -r '.spec.automaticScaling.minPendingLatency' "${SNAP}")"
WANT_MAX_PENDING="$(jq -r '.spec.automaticScaling.maxPendingLatency' "${SNAP}")"
WANT_CPU="$(jq -r '.spec.automaticScaling.standardSchedulerSettings.targetCpuUtilization' "${SNAP}")"
WANT_THROUGHPUT="$(jq -r '.spec.automaticScaling.standardSchedulerSettings.targetThroughputUtilization' "${SNAP}")"
WANT_MIN_INSTANCES="$(jq -r '.spec.automaticScaling.standardSchedulerSettings.minInstances' "${SNAP}")"
WANT_MAX_INSTANCES="$(jq -r '.spec.automaticScaling.standardSchedulerSettings.maxInstances' "${SNAP}")"
WANT_MAIN_URL="$(jq -r '.spec.deployment.files[] | select(.name=="main.py") | .sourceUrl' "${SNAP}")"
WANT_APP_URL="$(jq -r '.spec.deployment.files[] | select(.name=="app.yaml") | .sourceUrl' "${SNAP}")"

mv_expect_jq create "cloud id matches spec" "${VERSION_RESP}" '.id' "${WANT_ID}"
mv_expect_jq create "cloud runtime matches spec" "${VERSION_RESP}" '.runtime' "${WANT_RUNTIME}"
mv_expect_jq create "cloud instanceClass matches spec" "${VERSION_RESP}" '.instanceClass' "${WANT_INSTANCE_CLASS}"
mv_expect_jq create "cloud envVariables.PORT matches spec" "${VERSION_RESP}" '.envVariables.PORT' "${WANT_ENV_PORT}"
mv_expect_jq create "cloud automaticScaling.maxConcurrentRequests matches spec" "${VERSION_RESP}" '(.automaticScaling.maxConcurrentRequests // 0) | tostring' "${WANT_MAX_CONCURRENT}"
mv_expect_jq create "cloud automaticScaling.minIdleInstances matches spec" "${VERSION_RESP}" '(.automaticScaling.minIdleInstances // 0) | tostring' "${WANT_MIN_IDLE}"
mv_expect_jq create "cloud automaticScaling.maxIdleInstances matches spec" "${VERSION_RESP}" '(.automaticScaling.maxIdleInstances // 0) | tostring' "${WANT_MAX_IDLE}"
mv_expect_jq create "cloud automaticScaling.minPendingLatency matches spec" "${VERSION_RESP}" '.automaticScaling.minPendingLatency' "${WANT_MIN_PENDING}"
mv_expect_jq create "cloud automaticScaling.maxPendingLatency matches spec" "${VERSION_RESP}" '.automaticScaling.maxPendingLatency' "${WANT_MAX_PENDING}"
mv_expect_jq create "cloud standardSchedulerSettings.targetCpuUtilization matches spec" "${VERSION_RESP}" '(.automaticScaling.standardSchedulerSettings.targetCpuUtilization // 0) | tostring' "${WANT_CPU}"
mv_expect_jq create "cloud standardSchedulerSettings.targetThroughputUtilization matches spec" "${VERSION_RESP}" '(.automaticScaling.standardSchedulerSettings.targetThroughputUtilization // 0) | tostring' "${WANT_THROUGHPUT}"
mv_expect_jq create "cloud standardSchedulerSettings.minInstances matches spec" "${VERSION_RESP}" '(.automaticScaling.standardSchedulerSettings.minInstances // 0) | tostring' "${WANT_MIN_INSTANCES}"
mv_expect_jq create "cloud standardSchedulerSettings.maxInstances matches spec" "${VERSION_RESP}" '(.automaticScaling.standardSchedulerSettings.maxInstances // 0) | tostring' "${WANT_MAX_INSTANCES}"
mv_expect_jq create "cloud deployment.files main.py sourceUrl matches spec" "${VERSION_RESP}" '.deployment.files["main.py"].sourceUrl' "${WANT_MAIN_URL}"
mv_expect_jq create "cloud deployment.files app.yaml sourceUrl matches spec" "${VERSION_RESP}" '.deployment.files["app.yaml"].sourceUrl' "${WANT_APP_URL}"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe-version -- gcloud app versions describe "${VERSION_ID}" --service="${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-version.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-version.json"
mv_expect_jq create "gcloud describe reports servingStatus SERVING" "${MV_RUN_DIR}/cloud/create-gcloud-describe-version.json" '.servingStatus' "SERVING"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-versions -- gcloud app versions list --service="${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-versions.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-versions.json"
  if jq -e --arg v "${VERSION_ID}" '[.[]? | select(.id==$v)] | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list-versions.json" >/dev/null 2>&1; then
    mv_record create "functional check: gcloud app versions list includes version" PASS cloud/create-gcloud-list-versions.json ""
  else
    mv_record create "functional check: gcloud app versions list includes version" FAIL cloud/create-gcloud-list-versions.json "version id not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
# Give the apiserver a moment to bump generation before polling for Ready.
sleep 2
mv_wait_ready update AppEngineStandardAppVersion "${VERSION_K8S}" 600
SNAP="$(mv_snapshot update AppEngineStandardAppVersion "${VERSION_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_UPD_INSTANCE_CLASS="$(jq -r '.spec.instanceClass' "${SNAP}")"
WANT_UPD_MIN_IDLE="$(jq -r '.spec.automaticScaling.minIdleInstances' "${SNAP}")"
WANT_UPD_MAX_IDLE="$(jq -r '.spec.automaticScaling.maxIdleInstances' "${SNAP}")"

mv_wait_http update version "${VERSION_URL}?view=FULL" 200
UPD_VERSION_RESP="${MV_RUN_DIR}/cloud/update-version.json"

# Verify updated fields have new values
mv_expect_jq update "cloud instanceClass updated to new spec" "${UPD_VERSION_RESP}" '.instanceClass' "${WANT_UPD_INSTANCE_CLASS}"
mv_expect_jq update "cloud automaticScaling.minIdleInstances updated to new spec" "${UPD_VERSION_RESP}" '(.automaticScaling.minIdleInstances // 0) | tostring' "${WANT_UPD_MIN_IDLE}"
mv_expect_jq update "cloud automaticScaling.maxIdleInstances updated to new spec" "${UPD_VERSION_RESP}" '(.automaticScaling.maxIdleInstances // 0) | tostring' "${WANT_UPD_MAX_IDLE}"

# Verify unchanged fields remain intact
mv_expect_jq update "cloud runtime remains intact" "${UPD_VERSION_RESP}" '.runtime' "${WANT_RUNTIME}"
mv_expect_jq update "cloud standardSchedulerSettings.minInstances remains intact" "${UPD_VERSION_RESP}" '(.automaticScaling.standardSchedulerSettings.minInstances // 0) | tostring' "${WANT_MIN_INSTANCES}"
mv_expect_jq update "cloud standardSchedulerSettings.maxInstances remains intact" "${UPD_VERSION_RESP}" '(.automaticScaling.standardSchedulerSettings.maxInstances // 0) | tostring' "${WANT_MAX_INSTANCES}"
mv_expect_jq update "cloud deployment.files main.py sourceUrl remains intact" "${UPD_VERSION_RESP}" '.deployment.files["main.py"].sourceUrl' "${WANT_MAIN_URL}"
mv_expect_jq update "cloud deployment.files app.yaml sourceUrl remains intact" "${UPD_VERSION_RESP}" '.deployment.files["app.yaml"].sourceUrl' "${WANT_APP_URL}"

# In-place update check (createTime preserved across update)
CREATE_T="$(jq -r '.createTime // empty' "${VERSION_RESP}")"
UPDATE_T="$(jq -r '.createTime // empty' "${UPD_VERSION_RESP}")"
mv_expect_eq update "createTime preserved across update (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-version.json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli update gcloud-describe-version -- gcloud app versions describe "${VERSION_ID}" --service="${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-version.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-version.json"
  mv_expect_jq update "gcloud describe reflects updated instanceClass" "${MV_RUN_DIR}/cloud/update-gcloud-describe-version.json" '.instanceClass' "${WANT_UPD_INSTANCE_CLASS}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AppEngineStandardAppVersion "${VERSION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AppEngineStandardAppVersion "${VERSION_K8S}" 300
mv_wait_http delete version-gone "${VERSION_URL}" 404

# Audit logs prove what GCP actually received over the resource's whole life:
# exactly one CreateVersion, one in-place UpdateVersion, one DeleteVersion.
mv_expect_audit delete audit-version "versions/${VERSION_ID}" \
  "CreateVersion,UpdateVersion,DeleteVersion"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-versions -- gcloud app versions list --service="${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-versions.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-versions.json"
  if jq -e --arg v "${VERSION_ID}" '[.[]? | select(.id==$v)] | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-versions.json" >/dev/null 2>&1; then
    mv_record delete "functional check: gcloud app versions list no longer includes version" PASS cloud/delete-gcloud-list-versions.json ""
  else
    mv_record delete "functional check: gcloud app versions list no longer includes version" FAIL cloud/delete-gcloud-list-versions.json "version still found in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
# The dependency version has deletion-policy: abandon in the test fixture.
# Delete the K8s object first, then delete the GCP version via REST so it does not leak.
mv_delete teardown AppEngineStandardAppVersion "${DEP_VERSION_K8S}" 300
mv_rest teardown delete-dep-version DELETE "${DEP_VERSION_URL}"
mv_wait_http teardown dep-version-gone "${DEP_VERSION_URL}" 404 120

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
