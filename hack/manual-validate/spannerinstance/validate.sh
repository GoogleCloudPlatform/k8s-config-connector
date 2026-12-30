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

# Human-style validation of the SpannerInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/spannerinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/freeinstance)
#   FUNCTIONAL=1     run functional check (listing spanner instances via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${HERE}/fixtures/instance-advanced-autoscaling"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SpannerInstance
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
INSTANCE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
INSTANCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
INSTANCE_ID="${INSTANCE_ID:-${INSTANCE_K8S}}"

SPANNER_API="https://spanner.googleapis.com/v1/projects/${GCP_PROJECT_ID}"
INSTANCE_URL="${SPANNER_API}/instances/${INSTANCE_ID}"
EXPECTED_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/instances/${INSTANCE_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get spannerinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerInstance "${INSTANCE_K8S}" 600
  fi
  local code
  code="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "could not verify (HTTP ${code}); check manually: gcloud spanner instances describe ${INSTANCE_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "HTTP ${code}; clean up manually: gcloud spanner instances delete ${INSTANCE_ID} --project=${GCP_PROJECT_ID} --quiet"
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
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup spanner.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SpannerInstance "${INSTANCE_K8S}" 600
SNAP="$(mv_snapshot create SpannerInstance "${INSTANCE_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
mv_expect_eq create "status.externalRef populated" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create instance "${INSTANCE_URL}" 200

# Compare spec fields
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_CONFIG="$(jq -r '.spec.config // empty' "${SNAP}")"
if [[ -n "${WANT_CONFIG}" ]]; then
  mv_expect_jq create "cloud config matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
    '(.config | split("/") | last)' "${WANT_CONFIG}"
fi

WANT_INSTANCE_TYPE="$(jq -r '.spec.instanceType // empty' "${SNAP}")"
if [[ -n "${WANT_INSTANCE_TYPE}" ]]; then
  mv_expect_jq create "cloud instanceType matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.instanceType' "${WANT_INSTANCE_TYPE}"
fi

WANT_EDITION="$(jq -r '.spec.edition // empty' "${SNAP}")"
if [[ -n "${WANT_EDITION}" ]]; then
  mv_expect_jq create "cloud edition matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.edition' "${WANT_EDITION}"
fi

WANT_BACKUP_SCHEDULE="$(jq -r '.spec.defaultBackupScheduleType // empty' "${SNAP}")"
if [[ -n "${WANT_BACKUP_SCHEDULE}" ]]; then
  mv_expect_jq create "cloud defaultBackupScheduleType matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '.defaultBackupScheduleType' "${WANT_BACKUP_SCHEDULE}"
fi

WANT_NUM_NODES="$(jq -r '.spec.numNodes // empty' "${SNAP}")"
if [[ -n "${WANT_NUM_NODES}" ]]; then
  mv_expect_jq create "cloud nodeCount matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '(.nodeCount | tostring)' "${WANT_NUM_NODES}"
fi

WANT_PROCESSING_UNITS="$(jq -r '.spec.processingUnits // empty' "${SNAP}")"
if [[ -n "${WANT_PROCESSING_UNITS}" ]]; then
  mv_expect_jq create "cloud processingUnits matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" '(.processingUnits | tostring)' "${WANT_PROCESSING_UNITS}"
fi

# Labels check
WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
if [[ "${WANT_LABELS}" != "{}" ]]; then
  mv_expect_jq create "cloud labels contain spec labels" "${MV_RUN_DIR}/cloud/create-instance.json" \
    '(.labels // {}) as $cloud | '"${WANT_LABELS}"' | to_entries | all($cloud[.key] == .value)' "true"
fi

# Autoscaling check
if jq -e '.spec.autoscalingConfig' "${SNAP}" >/dev/null 2>&1; then
  WANT_MIN_NODES="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.minNodes // empty' "${SNAP}")"
  if [[ -n "${WANT_MIN_NODES}" ]]; then
    mv_expect_jq create "cloud autoscaling minNodes matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingLimits.minNodes | tostring)' "${WANT_MIN_NODES}"
  fi
  WANT_MAX_NODES="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.maxNodes // empty' "${SNAP}")"
  if [[ -n "${WANT_MAX_NODES}" ]]; then
    mv_expect_jq create "cloud autoscaling maxNodes matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingLimits.maxNodes | tostring)' "${WANT_MAX_NODES}"
  fi
  WANT_MIN_PU="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.minProcessingUnits // empty' "${SNAP}")"
  if [[ -n "${WANT_MIN_PU}" ]]; then
    mv_expect_jq create "cloud autoscaling minProcessingUnits matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingLimits.minProcessingUnits | tostring)' "${WANT_MIN_PU}"
  fi
  WANT_MAX_PU="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.maxProcessingUnits // empty' "${SNAP}")"
  if [[ -n "${WANT_MAX_PU}" ]]; then
    mv_expect_jq create "cloud autoscaling maxProcessingUnits matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingLimits.maxProcessingUnits | tostring)' "${WANT_MAX_PU}"
  fi
  WANT_HIGH_CPU="$(jq -r '.spec.autoscalingConfig.autoscalingTargets.highPriorityCpuUtilizationPercent // empty' "${SNAP}")"
  if [[ -n "${WANT_HIGH_CPU}" ]]; then
    mv_expect_jq create "cloud autoscaling highPriorityCpuUtilizationPercent matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingTargets.highPriorityCpuUtilizationPercent | tostring)' "${WANT_HIGH_CPU}"
  fi
  WANT_STORAGE_PCT="$(jq -r '.spec.autoscalingConfig.autoscalingTargets.storageUtilizationPercent // empty' "${SNAP}")"
  if [[ -n "${WANT_STORAGE_PCT}" ]]; then
    mv_expect_jq create "cloud autoscaling storageUtilizationPercent matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingTargets.storageUtilizationPercent | tostring)' "${WANT_STORAGE_PCT}"
  fi
  WANT_TOTAL_CPU="$(jq -r '.spec.autoscalingConfig.autoscalingTargets.totalCPUUtilizationPercent // empty' "${SNAP}")"
  if [[ -n "${WANT_TOTAL_CPU}" ]]; then
    mv_expect_jq create "cloud autoscaling totalCpuUtilizationPercent matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.autoscalingTargets.totalCpuUtilizationPercent | tostring)' "${WANT_TOTAL_CPU}"
  fi

  # Asymmetric autoscaling options check
  if jq -e '.spec.autoscalingConfig.asymmetricAutoscalingOptions' "${SNAP}" >/dev/null 2>&1; then
    WANT_ASYMM_LEN="$(jq -r '.spec.autoscalingConfig.asymmetricAutoscalingOptions | length' "${SNAP}")"
    mv_expect_jq create "cloud asymmetricAutoscalingOptions length matches spec" "${MV_RUN_DIR}/cloud/create-instance.json" \
      '(.autoscalingConfig.asymmetricAutoscalingOptions | length | tostring)' "${WANT_ASYMM_LEN}"
  fi
fi

mv_expect_jq create "cloud state is READY" "${MV_RUN_DIR}/cloud/create-instance.json" '.state' "READY"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud spanner instances describe "${INSTANCE_ID}" \
  --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
mv_expect_jq create "gcloud describe state is READY" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "READY"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list confirms instance is discoverable
  mv_cli create gcloud-list -- gcloud spanner instances list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${INSTANCE_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: instance listed in gcloud spanner instances list" PASS cloud/create-gcloud-list.json "found ${INSTANCE_ID} in list"
  else
    mv_record create "functional check: instance listed in gcloud spanner instances list" FAIL cloud/create-gcloud-list.json "instance ${INSTANCE_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SpannerInstance "${INSTANCE_K8S}" 600
  SNAP="$(mv_snapshot update SpannerInstance "${INSTANCE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  EXTERNAL_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF_UPD}"
  mv_expect_eq update "status.externalRef preserved on update" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF_UPD}" "${SNAP#"${MV_RUN_DIR}"/}"

  mv_wait_http update instance "${INSTANCE_URL}" 200

  WANT_DISPLAY_NAME_UPDATED="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME_UPDATED}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" '.displayName' "${WANT_DISPLAY_NAME_UPDATED}"
  fi

  WANT_INSTANCE_TYPE_UPDATED="$(jq -r '.spec.instanceType // empty' "${SNAP}")"
  if [[ -n "${WANT_INSTANCE_TYPE_UPDATED}" ]]; then
    mv_expect_jq update "cloud instanceType updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" '.instanceType' "${WANT_INSTANCE_TYPE_UPDATED}"
  fi

  WANT_EDITION_UPDATED="$(jq -r '.spec.edition // empty' "${SNAP}")"
  if [[ -n "${WANT_EDITION_UPDATED}" ]]; then
    mv_expect_jq update "cloud edition updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" '.edition' "${WANT_EDITION_UPDATED}"
  fi

  WANT_BACKUP_SCHEDULE_UPDATED="$(jq -r '.spec.defaultBackupScheduleType // empty' "${SNAP}")"
  if [[ -n "${WANT_BACKUP_SCHEDULE_UPDATED}" ]]; then
    mv_expect_jq update "cloud defaultBackupScheduleType updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" '.defaultBackupScheduleType' "${WANT_BACKUP_SCHEDULE_UPDATED}"
  fi

  WANT_NUM_NODES_UPDATED="$(jq -r '.spec.numNodes // empty' "${SNAP}")"
  if [[ -n "${WANT_NUM_NODES_UPDATED}" ]]; then
    mv_expect_jq update "cloud nodeCount updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" '(.nodeCount | tostring)' "${WANT_NUM_NODES_UPDATED}"
  fi

  WANT_PROCESSING_UNITS_UPDATED="$(jq -r '.spec.processingUnits // empty' "${SNAP}")"
  if [[ -n "${WANT_PROCESSING_UNITS_UPDATED}" ]]; then
    mv_expect_jq update "cloud processingUnits updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" '(.processingUnits | tostring)' "${WANT_PROCESSING_UNITS_UPDATED}"
  fi

  WANT_LABELS_UPDATED="$(jq -c '.spec.labels // {}' "${SNAP}")"
  if [[ "${WANT_LABELS_UPDATED}" != "{}" ]]; then
    mv_expect_jq update "cloud labels contain updated spec labels" "${MV_RUN_DIR}/cloud/update-instance.json" \
      '(.labels // {}) as $cloud | '"${WANT_LABELS_UPDATED}"' | to_entries | all($cloud[.key] == .value)' "true"
  fi

  # Autoscaling check on update
  if jq -e '.spec.autoscalingConfig' "${SNAP}" >/dev/null 2>&1; then
    WANT_MIN_NODES_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.minNodes // empty' "${SNAP}")"
    if [[ -n "${WANT_MIN_NODES_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling minNodes updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingLimits.minNodes | tostring)' "${WANT_MIN_NODES_UPDATED}"
    fi
    WANT_MAX_NODES_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.maxNodes // empty' "${SNAP}")"
    if [[ -n "${WANT_MAX_NODES_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling maxNodes updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingLimits.maxNodes | tostring)' "${WANT_MAX_NODES_UPDATED}"
    fi
    WANT_MIN_PU_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.minProcessingUnits // empty' "${SNAP}")"
    if [[ -n "${WANT_MIN_PU_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling minProcessingUnits updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingLimits.minProcessingUnits | tostring)' "${WANT_MIN_PU_UPDATED}"
    fi
    WANT_MAX_PU_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingLimits.maxProcessingUnits // empty' "${SNAP}")"
    if [[ -n "${WANT_MAX_PU_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling maxProcessingUnits updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingLimits.maxProcessingUnits | tostring)' "${WANT_MAX_PU_UPDATED}"
    fi
    WANT_HIGH_CPU_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingTargets.highPriorityCpuUtilizationPercent // empty' "${SNAP}")"
    if [[ -n "${WANT_HIGH_CPU_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling highPriorityCpuUtilizationPercent updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingTargets.highPriorityCpuUtilizationPercent | tostring)' "${WANT_HIGH_CPU_UPDATED}"
    fi
    WANT_STORAGE_PCT_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingTargets.storageUtilizationPercent // empty' "${SNAP}")"
    if [[ -n "${WANT_STORAGE_PCT_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling storageUtilizationPercent updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingTargets.storageUtilizationPercent | tostring)' "${WANT_STORAGE_PCT_UPDATED}"
    fi
    WANT_TOTAL_CPU_UPDATED="$(jq -r '.spec.autoscalingConfig.autoscalingTargets.totalCPUUtilizationPercent // empty' "${SNAP}")"
    if [[ -n "${WANT_TOTAL_CPU_UPDATED}" ]]; then
      mv_expect_jq update "cloud autoscaling totalCpuUtilizationPercent updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.autoscalingTargets.totalCpuUtilizationPercent | tostring)' "${WANT_TOTAL_CPU_UPDATED}"
    fi

    # Asymmetric autoscaling options check
    if jq -e '.spec.autoscalingConfig.asymmetricAutoscalingOptions' "${SNAP}" >/dev/null 2>&1; then
      WANT_ASYMM_LEN_UPDATED="$(jq -r '.spec.autoscalingConfig.asymmetricAutoscalingOptions | length' "${SNAP}")"
      mv_expect_jq update "cloud asymmetricAutoscalingOptions length updated to new spec" "${MV_RUN_DIR}/cloud/update-instance.json" \
        '(.autoscalingConfig.asymmetricAutoscalingOptions | length | tostring)' "${WANT_ASYMM_LEN_UPDATED}"
    fi
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-instance.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-instance.json")"
  mv_record update "createTime and updateTime on instance" INFO cloud/update-instance.json "created=${CREATE_T} updated=${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud spanner instances describe "${INSTANCE_ID}" \
      --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    if [[ -n "${WANT_DISPLAY_NAME_UPDATED}" ]]; then
      mv_expect_jq update "gcloud describe displayName reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME_UPDATED}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SpannerInstance "${INSTANCE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

EXTERNAL_REF_STEADY="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_expect_eq steady "status.externalRef preserved on steady reconcile" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF_STEADY}" "${SNAP#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SpannerInstance "${INSTANCE_K8S}" 600
mv_wait_http delete instance-gone "${INSTANCE_URL}" 404
# What GCP actually received for the instance over its whole life: Create, Update, Delete.
mv_expect_audit delete audit-instance "instances/${INSTANCE_ID}" \
  "CreateInstance,UpdateInstance,DeleteInstance"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud spanner instances list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${INSTANCE_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: instance no longer listed in gcloud spanner instances list" PASS cloud/delete-gcloud-list.json "instance ${INSTANCE_ID} gone from list"
  else
    mv_record delete "functional check: instance no longer listed in gcloud spanner instances list" FAIL cloud/delete-gcloud-list.json "instance ${INSTANCE_ID} still in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
else
  mv_record teardown "dependencies" INFO "" "none required"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
