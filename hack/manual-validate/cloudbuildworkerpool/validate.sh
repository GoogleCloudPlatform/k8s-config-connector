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

# Human-style validation of the CloudBuildWorkerPool controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudbuildworkerpool/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudbuildworkerpool test fixture)
#   FUNCTIONAL=0     skip the functional check (gcloud builds worker-pools list / describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudbuild/v1beta1/cloudbuildworkerpool"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

mv_init CloudBuildWorkerPool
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

WP_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
WP_K8S="${WP_K8S:-cloudbuildworkerpool-${MV_UNIQUE_ID}}"
WP_ID="${WP_K8S}"

LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

NET_K8S="computenetwork-${MV_UNIQUE_ID}"
ADDR_K8S="computeaddress-${MV_UNIQUE_ID}"
SNC_K8S="servicenetworkingconnection-${MV_UNIQUE_ID}"

NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_K8S}"
WP_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/workerPools/${WP_ID}"
WP_URL="https://cloudbuild.googleapis.com/v1/${WP_NAME}"
LIST_URL="https://cloudbuild.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/workerPools"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudbuildworkerpool "${WP_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudBuildWorkerPool "${WP_K8S}" 600
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl get servicenetworkingconnection "${SNC_K8S}" >/dev/null 2>&1 && mv_delete cleanup ServiceNetworkingConnection "${SNC_K8S}" 600
      mv_kubectl get computeaddress "${ADDR_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeAddress "${ADDR_K8S}" 600
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${NET_K8S}" 600
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-workerpool GET "${WP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (workerPool gone)" PASS cloud/cleanup-leakcheck-workerpool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (workerPool gone)" FAIL cloud/cleanup-leakcheck-workerpool.json \
      "could not verify (HTTP ${code}); check manually: gcloud builds worker-pools describe ${WP_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (workerPool gone)" FAIL cloud/cleanup-leakcheck-workerpool.json \
      "HTTP ${code}; clean up manually: gcloud builds worker-pools delete ${WP_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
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

# Custom audit log check for CloudBuildWorkerPool because CreateWorkerPool logs
# protoPayload.resourceName as "projects/<id>/locations/<loc>" (the parent), while the
# created worker pool name is recorded in protoPayload.authorizationInfo.resourceAttributes.name.
mv_expect_audit_workerpool() {
  local phase="$1" label="$2" wp_name="$3" want="$4" timeout="${5:-300}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND (protoPayload.resourceName:\"${wp_name}\" OR protoPayload.request.workerPool.name:\"${wp_name}\" OR protoPayload.request.name:\"${wp_name}\" OR (protoPayload.authorizationInfo.resourceAttributes.name:\"${wp_name}\")) AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${wp_name##*/}" "${want}" "${got}" "${out}"
}

# ---------------------------------------------------------------------------
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup cloudbuild.googleapis.com compute.googleapis.com servicenetworking.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
  mv_wait_ready deps ComputeAddress "${ADDR_K8S}" 300
  mv_wait_ready deps ServiceNetworkingConnection "${SNC_K8S}" 600
  mv_wait_http deps computenetwork "${NET_URL}" 200
  mv_cli deps gcloud-compute-networks-describe -- gcloud compute networks describe "${NET_K8S}" \
    --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudBuildWorkerPool "${WP_K8S}" 600
SNAP="$(mv_snapshot create CloudBuildWorkerPool "${WP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_eq create "status.externalRef matches canonical resource URL" \
  "//cloudbuild.googleapis.com/${WP_NAME}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")" "${SNAP#"${MV_RUN_DIR}"/}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_MACHINE_TYPE="$(jq -r '.spec.privatePoolV1Config.workerConfig.machineType // empty' "${SNAP}")"
WANT_DISK_SIZE="$(jq -r '.spec.privatePoolV1Config.workerConfig.diskSizeGb // empty' "${SNAP}")"
WANT_EGRESS="$(jq -r '.spec.privatePoolV1Config.networkConfig.egressOption // empty' "${SNAP}")"

mv_wait_http create workerpool "${WP_URL}" 200
WP_RESP="${MV_RUN_DIR}/cloud/create-workerpool.json"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec.displayName" "${WP_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud machineType matches spec" "${WP_RESP}" '.privatePoolV1Config.workerConfig.machineType' "${WANT_MACHINE_TYPE}"
fi
if [[ -n "${WANT_DISK_SIZE}" ]]; then
  mv_expect_jq create "cloud diskSizeGb matches spec" "${WP_RESP}" '.privatePoolV1Config.workerConfig.diskSizeGb' "${WANT_DISK_SIZE}"
fi
if [[ -n "${WANT_EGRESS}" ]]; then
  mv_expect_jq create "cloud egressOption matches spec" "${WP_RESP}" '.privatePoolV1Config.networkConfig.egressOption' "${WANT_EGRESS}"
fi

# CLI check: gcloud builds worker-pools describe
mv_cli create gcloud-describe -- gcloud builds worker-pools describe "${WP_ID}" \
  --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"

if [[ -s "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" ]]; then
  DESCRIBE_DISPLAY_NAME="$(jq -r '.displayName // empty' "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" 2>/dev/null || true)"
  if [[ "${DESCRIBE_DISPLAY_NAME}" == "${WANT_DISPLAY_NAME}" ]]; then
    mv_record create "gcloud builds worker-pools describe shows correct displayName" PASS cloud/create-gcloud-describe.json "${DESCRIBE_DISPLAY_NAME}"
  else
    mv_record create "gcloud builds worker-pools describe shows correct displayName" FAIL cloud/create-gcloud-describe.json "got ${DESCRIBE_DISPLAY_NAME}, want ${WANT_DISPLAY_NAME}"
  fi
else
  mv_record create "gcloud builds worker-pools describe" FAIL cloud/create-gcloud-describe.txt "command output was empty"
fi

# Functional check: ListWorkerPools includes our worker pool
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-workerpools GET "${LIST_URL}")"
  mv_expect_http create "REST list workerpools returns 200" 200 "${LIST_CODE}" "cloud/create-list-workerpools.json"
  if grep -q "workerPools/${WP_ID}" "${MV_RUN_DIR}/cloud/create-list-workerpools.json"; then
    mv_record create "ListWorkerPools contains the created worker pool" PASS cloud/create-list-workerpools.json "workerPools/${WP_ID}"
  else
    mv_record create "ListWorkerPools contains the created worker pool" FAIL cloud/create-list-workerpools.json "worker pool not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudBuildWorkerPool "${WP_K8S}" 600
  SNAP="$(mv_snapshot update CloudBuildWorkerPool "${WP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef is preserved on update (PR #19906)
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
  mv_expect_eq update "status.externalRef preserved on update" \
    "//cloudbuild.googleapis.com/${WP_NAME}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")" "${SNAP#"${MV_RUN_DIR}"/}"

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_UPDATED_MACHINE_TYPE="$(jq -r '.spec.privatePoolV1Config.workerConfig.machineType // empty' "${SNAP}")"
  WANT_UPDATED_DISK_SIZE="$(jq -r '.spec.privatePoolV1Config.workerConfig.diskSizeGb // empty' "${SNAP}")"
  WANT_UPDATED_EGRESS="$(jq -r '.spec.privatePoolV1Config.networkConfig.egressOption // empty' "${SNAP}")"

  mv_wait_http update workerpool "${WP_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-workerpool.json"

  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${UPDATE_RESP}" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UPDATED_MACHINE_TYPE}" ]]; then
    mv_expect_jq update "cloud machineType updated to new spec" "${UPDATE_RESP}" '.privatePoolV1Config.workerConfig.machineType' "${WANT_UPDATED_MACHINE_TYPE}"
  fi
  if [[ -n "${WANT_UPDATED_DISK_SIZE}" ]]; then
    mv_expect_jq update "cloud diskSizeGb updated to new spec" "${UPDATE_RESP}" '.privatePoolV1Config.workerConfig.diskSizeGb' "${WANT_UPDATED_DISK_SIZE}"
  fi
  if [[ -n "${WANT_UPDATED_EGRESS}" ]]; then
    mv_expect_jq update "cloud egressOption updated to new spec" "${UPDATE_RESP}" '.privatePoolV1Config.networkConfig.egressOption' "${WANT_UPDATED_EGRESS}"
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-workerpool.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-workerpool.json")"
  mv_record update "createTime preserved, updateTime updated" INFO cloud/update-workerpool.json "${CREATE_T} -> ${UPDATE_T}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudBuildWorkerPool "${WP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudBuildWorkerPool "${WP_K8S}" 600
mv_wait_http delete workerpool-gone "${WP_URL}" 404

# Cloud Audit Logs check:
# Verify exact CreateWorkerPool,UpdateWorkerPool,DeleteWorkerPool methods in Cloud Audit Logs.
mv_expect_audit_workerpool delete audit-workerpool "${WP_NAME}" \
  "CreateWorkerPool,UpdateWorkerPool,DeleteWorkerPool" 300

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify ListWorkerPools no longer contains the deleted worker pool
  CODE="$(mv_rest delete list-workerpools-after-delete GET "${LIST_URL}")"
  mv_expect_http delete "REST list workerpools after delete returns 200" 200 "${CODE}" "cloud/delete-list-workerpools-after-delete.json"
  if grep -q "workerPools/${WP_ID}" "${MV_RUN_DIR}/cloud/delete-list-workerpools-after-delete.json"; then
    mv_record delete "ListWorkerPools after delete does not contain workerpool" FAIL cloud/delete-list-workerpools-after-delete.json "workerpool still in list"
  else
    mv_record delete "ListWorkerPools after delete does not contain workerpool" PASS cloud/delete-list-workerpools-after-delete.json "workerpool gone from list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown ServiceNetworkingConnection "${SNC_K8S}" 600
  mv_delete teardown ComputeAddress "${ADDR_K8S}" 600
  mv_delete teardown ComputeNetwork "${NET_K8S}" 600
  mv_wait_http teardown computenetwork-gone "${NET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
