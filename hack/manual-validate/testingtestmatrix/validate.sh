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

# Human-style validation of the TestingTestMatrix controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/testingtestmatrix/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the testingtestmatrix-maximal test fixture)
#   FUNCTIONAL=0     skip the functional checks (gcloud model catalog verification)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/testing/v1alpha1/testingtestmatrix/testingtestmatrix-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TestingTestMatrix
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${MATRIX_K8S:-}" ]]; then
      mv_kubectl get testingtestmatrix "${MATRIX_K8S}" >/dev/null 2>&1 && mv_delete cleanup TestingTestMatrix "${MATRIX_K8S}" 300
    fi
    if [[ -n "${BUCKET_K8S:-}" ]]; then
      gcloud storage rm -r "gs://${BUCKET_NAME}/**" >/dev/null 2>&1 || true
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  if [[ -n "${MATRIX_URL:-}" ]]; then
    local mcode
    mcode="$(mv_rest cleanup leakcheck-matrix GET "${MATRIX_URL}")"
    if [[ "${mcode}" == "200" ]]; then
      # TestMatrix is retained by Cloud Testing service (the GCP Testing API provides no DeleteTestMatrix method).
      mv_record cleanup "no leaked GCP resources (test matrix retained per GCP Testing lifecycle)" PASS cloud/cleanup-leakcheck-matrix.json "HTTP 200 (test matrix cannot be deleted in GCP)"
    elif [[ "${mcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (test matrix not found)" PASS cloud/cleanup-leakcheck-matrix.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (test matrix check)" FAIL cloud/cleanup-leakcheck-matrix.json "HTTP ${mcode}"
    fi
  fi

  if [[ -n "${BUCKET_NAME:-}" ]]; then
    gcloud storage rm -r "gs://${BUCKET_NAME}/**" >/dev/null 2>&1 || true
    local bcode
    bcode="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${bcode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${bcode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${bcode}); check manually: gcloud storage buckets describe gs://${BUCKET_NAME} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP ${bcode}; clean up manually: gcloud storage rm --recursive gs://${BUCKET_NAME}"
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
mv_enable_apis setup testing.googleapis.com storage.googleapis.com toolresults.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
DEPS=""
BUCKET_K8S=""
BUCKET_NAME=""
BUCKET_URL=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  BUCKET_K8S="$(grep -E '^\s*name:\s*' "${DEPS}" | head -1 | awk '{print $2}')"
  BUCKET_NAME="${BUCKET_K8S}"
  BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_NAME}"

  mv_apply deps "${DEPS}"
  mv_wait_ready deps StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http deps bucket "${BUCKET_URL}" 200
  mv_cli deps gcloud-storage-bucket-describe -- gcloud storage buckets describe "gs://${BUCKET_NAME}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
MATRIX_K8S="$(grep -E '^\s*name:\s*' "${CREATE}" | head -1 | awk '{print $2}')"

mv_apply create "${CREATE}"
mv_wait_ready create TestingTestMatrix "${MATRIX_K8S}" 300
SNAP="$(mv_snapshot create TestingTestMatrix "${MATRIX_K8S}")"

STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

MATRIX_ID="$(jq -r '.status.observedState.testMatrixID // empty' "${SNAP}")"
if [[ -z "${MATRIX_ID}" && -n "${STATUS_REF}" ]]; then
  MATRIX_ID="${STATUS_REF##*/}"
fi

if [[ -z "${MATRIX_ID}" ]]; then
  mv_record create "extract testMatrixID from status" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "no testMatrixID or externalRef found in status"
  exit 1
fi

MATRIX_URL="https://testing.googleapis.com/v1/projects/${GCP_PROJECT_ID}/testMatrices/${MATRIX_ID}"

mv_wait_http create matrix "${MATRIX_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-matrix.json"

# Verify all spec fields against cloud response
mv_expect_jq create "cloud testMatrixId matches status" "${CLOUD_JSON}" '.testMatrixId' "${MATRIX_ID}"
mv_expect_jq create "cloud projectId matches spec" "${CLOUD_JSON}" '.projectId' "${GCP_PROJECT_ID}"

# clientInfo
WANT_CLIENT_NAME="$(jq -r '.spec.clientInfo.name // empty' "${SNAP}")"
if [[ -n "${WANT_CLIENT_NAME}" ]]; then
  mv_expect_jq create "cloud clientInfo.name matches spec" "${CLOUD_JSON}" '.clientInfo.name // empty' "${WANT_CLIENT_NAME}"
fi
WANT_CLIENT_DETAIL_KEY="$(jq -r '.spec.clientInfo.clientInfoDetails[0].key // empty' "${SNAP}")"
if [[ -n "${WANT_CLIENT_DETAIL_KEY}" ]]; then
  mv_expect_jq create "cloud clientInfo.clientInfoDetails[0].key matches spec" "${CLOUD_JSON}" '.clientInfo.clientInfoDetails[0].key // empty' "${WANT_CLIENT_DETAIL_KEY}"
  WANT_CLIENT_DETAIL_VAL="$(jq -r '.spec.clientInfo.clientInfoDetails[0].value // empty' "${SNAP}")"
  mv_expect_jq create "cloud clientInfo.clientInfoDetails[0].value matches spec" "${CLOUD_JSON}" '.clientInfo.clientInfoDetails[0].value // empty' "${WANT_CLIENT_DETAIL_VAL}"
fi

# testSpecification
WANT_TIMEOUT="$(jq -r '.spec.testSpecification.testTimeout // empty' "${SNAP}")"
if [[ -n "${WANT_TIMEOUT}" ]]; then
  mv_expect_jq create "cloud testSpecification.testTimeout matches spec" "${CLOUD_JSON}" '.testSpecification.testTimeout // empty' "${WANT_TIMEOUT}"
fi

# androidRoboTest
WANT_APK="$(jq -r '.spec.testSpecification.androidRoboTest.appApk.gcsPath // empty' "${SNAP}")"
if [[ -n "${WANT_APK}" ]]; then
  mv_expect_jq create "cloud androidRoboTest.appApk.gcsPath matches spec" "${CLOUD_JSON}" '.testSpecification.androidRoboTest.appApk.gcsPath // empty' "${WANT_APK}"
fi
WANT_PKG="$(jq -r '.spec.testSpecification.androidRoboTest.appPackageID // empty' "${SNAP}")"
if [[ -n "${WANT_PKG}" ]]; then
  mv_expect_jq create "cloud androidRoboTest.appPackageId matches spec" "${CLOUD_JSON}" '.testSpecification.androidRoboTest.appPackageId // empty' "${WANT_PKG}"
fi
WANT_ACT="$(jq -r '.spec.testSpecification.androidRoboTest.appInitialActivity // empty' "${SNAP}")"
if [[ -n "${WANT_ACT}" ]]; then
  mv_expect_jq create "cloud androidRoboTest.appInitialActivity matches spec" "${CLOUD_JSON}" '.testSpecification.androidRoboTest.appInitialActivity // empty' "${WANT_ACT}"
fi
WANT_MODE="$(jq -r '.spec.testSpecification.androidRoboTest.roboMode // empty' "${SNAP}")"
if [[ -n "${WANT_MODE}" ]]; then
  mv_expect_jq create "cloud androidRoboTest.roboMode matches spec" "${CLOUD_JSON}" '.testSpecification.androidRoboTest.roboMode // empty' "${WANT_MODE}"
fi

# environmentMatrix: androidMatrix
WANT_MODELS="$(jq -r '[.spec.environmentMatrix.androidMatrix.androidModelIDs[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_MODELS}" ]]; then
  GOT_MODELS="$(jq -r '[.environmentMatrix.androidMatrix.androidModelIds[]?] | sort | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud environmentMatrix.androidMatrix.androidModelIds match spec" "${WANT_MODELS}" "${GOT_MODELS}" cloud/create-matrix.json
fi
WANT_VERSIONS="$(jq -r '[.spec.environmentMatrix.androidMatrix.androidVersionIDs[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_VERSIONS}" ]]; then
  GOT_VERSIONS="$(jq -r '[.environmentMatrix.androidMatrix.androidVersionIds[]?] | sort | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud environmentMatrix.androidMatrix.androidVersionIds match spec" "${WANT_VERSIONS}" "${GOT_VERSIONS}" cloud/create-matrix.json
fi
WANT_LOCALES="$(jq -r '[.spec.environmentMatrix.androidMatrix.locales[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_LOCALES}" ]]; then
  GOT_LOCALES="$(jq -r '[.environmentMatrix.androidMatrix.locales[]?] | sort | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud environmentMatrix.androidMatrix.locales match spec" "${WANT_LOCALES}" "${GOT_LOCALES}" cloud/create-matrix.json
fi
WANT_ORIENTATIONS="$(jq -r '[.spec.environmentMatrix.androidMatrix.orientations[]?] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_ORIENTATIONS}" ]]; then
  GOT_ORIENTATIONS="$(jq -r '[.environmentMatrix.androidMatrix.orientations[]?] | sort | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud environmentMatrix.androidMatrix.orientations match spec" "${WANT_ORIENTATIONS}" "${GOT_ORIENTATIONS}" cloud/create-matrix.json
fi

# environmentMatrix: androidDeviceList
WANT_DEV_MODEL="$(jq -r '.spec.environmentMatrix.androidDeviceList.androidDevices[0].androidModelID // empty' "${SNAP}")"
if [[ -n "${WANT_DEV_MODEL}" ]]; then
  mv_expect_jq create "cloud androidDeviceList androidModelId matches spec" "${CLOUD_JSON}" \
    '.environmentMatrix.androidDeviceList.androidDevices[0].androidModelId // empty' "${WANT_DEV_MODEL}"
  WANT_DEV_VER="$(jq -r '.spec.environmentMatrix.androidDeviceList.androidDevices[0].androidVersionID // empty' "${SNAP}")"
  mv_expect_jq create "cloud androidDeviceList androidVersionId matches spec" "${CLOUD_JSON}" \
    '.environmentMatrix.androidDeviceList.androidDevices[0].androidVersionId // empty' "${WANT_DEV_VER}"
  WANT_DEV_LOC="$(jq -r '.spec.environmentMatrix.androidDeviceList.androidDevices[0].locale // empty' "${SNAP}")"
  mv_expect_jq create "cloud androidDeviceList locale matches spec" "${CLOUD_JSON}" \
    '.environmentMatrix.androidDeviceList.androidDevices[0].locale // empty' "${WANT_DEV_LOC}"
  WANT_DEV_ORI="$(jq -r '.spec.environmentMatrix.androidDeviceList.androidDevices[0].orientation // empty' "${SNAP}")"
  mv_expect_jq create "cloud androidDeviceList orientation matches spec" "${CLOUD_JSON}" \
    '.environmentMatrix.androidDeviceList.androidDevices[0].orientation // empty' "${WANT_DEV_ORI}"
fi

# resultStorage
WANT_GCSPATH="$(jq -r '.spec.resultStorage.googleCloudStorage.gcsPath // empty' "${SNAP}")"
if [[ -n "${WANT_GCSPATH}" ]]; then
  mv_expect_jq create "cloud resultStorage.googleCloudStorage.gcsPath matches spec" "${CLOUD_JSON}" '.resultStorage.googleCloudStorage.gcsPath // empty' "${WANT_GCSPATH}"
fi

# failFast and flakyTestAttempts
WANT_FAIL_FAST="$(jq -r 'if .spec.failFast != null then (.spec.failFast | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_FAIL_FAST}" ]]; then
  GOT_FAIL_FAST="$(jq -r '(.failFast // false) | tostring' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud failFast matches spec" "${WANT_FAIL_FAST}" "${GOT_FAIL_FAST}" cloud/create-matrix.json
fi
WANT_FLAKY="$(jq -r 'if .spec.flakyTestAttempts != null then (.spec.flakyTestAttempts | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_FLAKY}" ]]; then
  GOT_FLAKY="$(jq -r '(.flakyTestAttempts // 0) | tostring' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud flakyTestAttempts matches spec" "${WANT_FLAKY}" "${GOT_FLAKY}" cloud/create-matrix.json
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  TARGET_MODEL="${WANT_MODELS:-${WANT_DEV_MODEL:-MediumPhone.arm}}"
  TARGET_MODEL="${TARGET_MODEL%%,*}"
  if [[ -n "${TARGET_MODEL}" ]]; then
    mv_cli create gcloud-models-describe -- gcloud firebase test android models describe "${TARGET_MODEL}" --format=json || true
    if grep -q "\"${TARGET_MODEL}\"" "${MV_RUN_DIR}/cloud/create-gcloud-models-describe.txt"; then
      mv_record create "gcloud firebase test android models describe lists target model" PASS cloud/create-gcloud-models-describe.txt ""
    else
      mv_record create "gcloud firebase test android models describe lists target model" FAIL cloud/create-gcloud-models-describe.txt "model not found"
    fi
  fi

  CLOUD_STATE="$(jq -r '.state // empty' "${CLOUD_JSON}")"
  if [[ "${CLOUD_STATE}" =~ ^(VALIDATING|PENDING|RUNNING|FINISHED|ERROR|UNSUPPORTED_ENVIRONMENT|INCOMPATIBLE_ENVIRONMENT|INVALID)$ ]]; then
    mv_record create "cloud test matrix reached recognized execution state" PASS cloud/create-matrix.json "state: ${CLOUD_STATE}"
  else
    mv_record create "cloud test matrix reached recognized execution state" FAIL cloud/create-matrix.json "unexpected state: ${CLOUD_STATE}"
  fi
fi

# --- Phase: update (TestingTestMatrix is immutable in GCP API) ----------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update TestingTestMatrix "${MATRIX_K8S}" 300
  mv_snapshot update TestingTestMatrix "${MATRIX_K8S}" >/dev/null

  mv_wait_http update matrix "${MATRIX_URL}" 200
  mv_expect_jq update "cloud testMatrixId unchanged" "${MV_RUN_DIR}/cloud/update-matrix.json" '.testMatrixId' "${MATRIX_ID}"
  if [[ -n "${WANT_TIMEOUT}" ]]; then
    mv_expect_jq update "cloud testTimeout preserved" "${MV_RUN_DIR}/cloud/update-matrix.json" '.testSpecification.testTimeout // empty' "${WANT_TIMEOUT}"
  fi
  if [[ -n "${WANT_GCSPATH}" ]]; then
    mv_expect_jq update "cloud resultStorage.googleCloudStorage.gcsPath preserved" "${MV_RUN_DIR}/cloud/update-matrix.json" '.resultStorage.googleCloudStorage.gcsPath // empty' "${WANT_GCSPATH}"
  fi
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady TestingTestMatrix "${MATRIX_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TestingTestMatrix "${MATRIX_K8S}" 300
mv_record delete "TestingTestMatrix deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Cloud Testing API does not support deleting test matrices. KCC removes finalizer without calling GCP Delete."

# In GCP, the test matrix remains accessible via REST GET
del_code="$(mv_rest delete matrix GET "${MATRIX_URL}")"
mv_expect_http delete "REST GET test matrix responds 200 (test matrix retained in GCP)" 200 "${del_code}" "cloud/delete-matrix.json"

mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-matrix.json" \
  "GCP Cloud Testing API does not emit Admin Activity audit logs for TestMatrix resources; lifecycle verified via out-of-band REST GET"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${BUCKET_NAME:-}" ]]; then
  gcloud storage rm -r "gs://${BUCKET_NAME}/**" >/dev/null 2>&1 || true
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-gone "${BUCKET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
