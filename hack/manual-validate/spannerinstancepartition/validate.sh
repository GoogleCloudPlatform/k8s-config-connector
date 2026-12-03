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

# Human-style validation of the SpannerInstancePartition controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/spannerinstancepartition/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the spannerinstancepartition-maximal test fixture)
#   FUNCTIONAL=0     skip gcloud list functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/spanner/v1alpha1/spannerinstancepartition/spannerinstancepartition-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SpannerInstancePartition
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Names derived from the fixture so out-of-band checks never ask KCC.
INSTANCE_K8S="spannerinstance-${MV_UNIQUE_ID}"
INSTANCE_ID="${INSTANCE_K8S}"
PARTITION_K8S="spannerinstancepartition-${MV_UNIQUE_ID}"
PARTITION_ID="${PARTITION_K8S}"

SPANNER_API="https://spanner.googleapis.com/v1/projects/${GCP_PROJECT_ID}"
INSTANCE_URL="${SPANNER_API}/instances/${INSTANCE_ID}"
PARTITION_URL="${INSTANCE_URL}/instancePartitions/${PARTITION_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get spannerinstancepartition "${PARTITION_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerInstancePartition "${PARTITION_K8S}" 600
    mv_kubectl get spannerinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerInstance "${INSTANCE_K8S}" 600
  fi
  local code_part code_inst
  code_part="$(mv_rest cleanup leakcheck-partition GET "${PARTITION_URL}")"
  if [[ "${code_part}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance partition gone)" PASS cloud/cleanup-leakcheck-partition.json "HTTP 404"
  elif [[ "${code_part}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (instance partition gone)" FAIL cloud/cleanup-leakcheck-partition.json \
      "could not verify (HTTP ${code_part}); check manually: gcloud spanner instance-partitions describe ${PARTITION_ID} --instance=${INSTANCE_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (instance partition gone)" FAIL cloud/cleanup-leakcheck-partition.json \
      "HTTP ${code_part}; clean up manually: gcloud spanner instance-partitions delete ${PARTITION_ID} --instance=${INSTANCE_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code_inst="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
  if [[ "${code_inst}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (parent instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
  elif [[ "${code_inst}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (parent instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "could not verify (HTTP ${code_inst}); check manually: gcloud spanner instances describe ${INSTANCE_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (parent instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "HTTP ${code_inst}; clean up manually: gcloud spanner instances delete ${INSTANCE_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup spanner.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
  mv_wait_ready deps SpannerInstance "${INSTANCE_K8S}" 600
  mv_wait_http deps instance "${INSTANCE_URL}" 200
  mv_cli deps gcloud-describe-instance -- gcloud spanner instances describe "${INSTANCE_ID}" \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-describe-instance.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-describe-instance.json"
  mv_expect_jq deps "cloud instance state is READY" "${MV_RUN_DIR}/cloud/deps-instance.json" '.state' "READY"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create SpannerInstancePartition "${PARTITION_K8S}" 600
SNAP="$(mv_snapshot create SpannerInstancePartition "${PARTITION_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_CONFIG="$(jq -r '.spec.configRef.external // empty' "${SNAP}")"
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_PROCESSING_UNITS="$(jq -r '.spec.processingUnits // empty' "${SNAP}")"
WANT_NODE_COUNT="$(jq -r '.spec.nodeCount // empty' "${SNAP}")"

mv_wait_http create partition "${PARTITION_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-partition.json" '.name' \
  "projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}/instancePartitions/${PARTITION_ID}"
mv_expect_jq create "cloud config matches spec" "${MV_RUN_DIR}/cloud/create-partition.json" '.config' "${WANT_CONFIG}"
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-partition.json" '.displayName' "${WANT_DISPLAY_NAME}"
if [[ -n "${WANT_PROCESSING_UNITS}" ]]; then
  mv_expect_jq create "cloud processingUnits matches spec" "${MV_RUN_DIR}/cloud/create-partition.json" '.processingUnits' "${WANT_PROCESSING_UNITS}"
fi
if [[ -n "${WANT_NODE_COUNT}" ]]; then
  mv_expect_jq create "cloud nodeCount matches spec" "${MV_RUN_DIR}/cloud/create-partition.json" '.nodeCount' "${WANT_NODE_COUNT}"
fi
mv_expect_jq create "cloud state is READY" "${MV_RUN_DIR}/cloud/create-partition.json" '.state' "READY"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud spanner instance-partitions describe "${PARTITION_ID}" \
  --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "gcloud describe state is READY" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "READY"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list confirms instance partition is discoverable under the instance
  mv_cli create gcloud-list -- gcloud spanner instance-partitions list \
    --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${PARTITION_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: partition listed under parent instance" PASS cloud/create-gcloud-list.json "found ${PARTITION_ID} in list"
  else
    mv_record create "functional check: partition listed under parent instance" FAIL cloud/create-gcloud-list.json "partition ${PARTITION_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SpannerInstancePartition "${PARTITION_K8S}" 600
  SNAP="$(mv_snapshot update SpannerInstancePartition "${PARTITION_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_DISPLAY_NAME_UPDATED="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_PROCESSING_UNITS_UPDATED="$(jq -r '.spec.processingUnits // empty' "${SNAP}")"
  WANT_NODE_COUNT_UPDATED="$(jq -r '.spec.nodeCount // empty' "${SNAP}")"

  mv_wait_http update partition "${PARTITION_URL}" 200
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-partition.json" '.displayName' "${WANT_DISPLAY_NAME_UPDATED}"
  if [[ -n "${WANT_PROCESSING_UNITS_UPDATED}" ]]; then
    mv_expect_jq update "cloud processingUnits updated to new spec" "${MV_RUN_DIR}/cloud/update-partition.json" '.processingUnits' "${WANT_PROCESSING_UNITS_UPDATED}"
  fi
  if [[ -n "${WANT_NODE_COUNT_UPDATED}" ]]; then
    mv_expect_jq update "cloud nodeCount updated to new spec" "${MV_RUN_DIR}/cloud/update-partition.json" '.nodeCount' "${WANT_NODE_COUNT_UPDATED}"
  fi
  mv_expect_jq update "cloud config unchanged" "${MV_RUN_DIR}/cloud/update-partition.json" '.config' "${WANT_CONFIG}"

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-partition.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-partition.json")"
  mv_record update "createTime and updateTime on partition" INFO cloud/update-partition.json "created=${CREATE_T} updated=${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud spanner instance-partitions describe "${PARTITION_ID}" \
      --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    mv_expect_jq update "gcloud describe displayName reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME_UPDATED}"
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SpannerInstancePartition "${PARTITION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SpannerInstancePartition "${PARTITION_K8S}" 600
mv_wait_http delete partition-gone "${PARTITION_URL}" 404
# What GCP actually received for the partition over its whole life: exactly one create,
# one in-place update, one delete. No recreate, no spurious writes while steady.
mv_expect_audit delete audit-partition "instancePartitions/${PARTITION_ID}" \
  "CreateInstancePartition,UpdateInstancePartition,DeleteInstancePartition"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud spanner instance-partitions list \
    --instance="${INSTANCE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${PARTITION_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: partition no longer listed under parent instance" PASS cloud/delete-gcloud-list.json "partition ${PARTITION_ID} gone from list"
  else
    mv_record delete "functional check: partition no longer listed under parent instance" FAIL cloud/delete-gcloud-list.json "partition ${PARTITION_ID} still in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  mv_delete teardown SpannerInstance "${INSTANCE_K8S}" 600
  mv_wait_http teardown instance-gone "${INSTANCE_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
