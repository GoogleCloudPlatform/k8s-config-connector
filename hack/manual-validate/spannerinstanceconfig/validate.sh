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

# Human-style validation of the SpannerInstanceConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/spannerinstanceconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/spanner/v1alpha1/spannerinstanceconfig/spannerinstanceconfig-minimal)
#   FUNCTIONAL=1     run functional check (gcloud list and describe)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/spanner/v1alpha1/spannerinstanceconfig/spannerinstanceconfig-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SpannerInstanceConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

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
CONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CONFIG_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
CONFIG_ID="${CONFIG_ID:-${CONFIG_K8S}}"

SPANNER_API="https://spanner.googleapis.com/v1/projects/${GCP_PROJECT_ID}"
CONFIG_URL="${SPANNER_API}/instanceConfigs/${CONFIG_ID}"
EXPECTED_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/instanceConfigs/${CONFIG_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get spannerinstanceconfig "${CONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup SpannerInstanceConfig "${CONFIG_K8S}" 600
  fi
  local code
  code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance config gone)" PASS cloud/cleanup-leakcheck-config.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (instance config gone)" FAIL cloud/cleanup-leakcheck-config.json \
      "could not verify (HTTP ${code}); check manually: gcloud spanner instance-configs describe ${CONFIG_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (instance config gone)" FAIL cloud/cleanup-leakcheck-config.json \
      "HTTP ${code}; clean up manually: gcloud spanner instance-configs delete ${CONFIG_ID} --project=${GCP_PROJECT_ID} --quiet"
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
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SpannerInstanceConfig "${CONFIG_K8S}" 600
SNAP="$(mv_snapshot create SpannerInstanceConfig "${CONFIG_K8S}")"
EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF}"
mv_expect_eq create "status.externalRef populated" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create config "${CONFIG_URL}" 200

# Compare spec fields
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_BASE_CONFIG="$(jq -r '.spec.baseConfigRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_BASE_CONFIG}" ]]; then
  mv_expect_jq create "cloud baseConfig matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.baseConfig' "${WANT_BASE_CONFIG}"
fi

WANT_REPLICAS_COUNT="$(jq -r '.spec.replicas | length' "${SNAP}")"
if [[ -n "${WANT_REPLICAS_COUNT}" && "${WANT_REPLICAS_COUNT}" != "0" ]]; then
  mv_expect_jq create "cloud replicas count matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '(.replicas | length | tostring)' "${WANT_REPLICAS_COUNT}"
fi

WANT_LEADER_LOC="$(jq -r '[.spec.replicas[]? | select(.defaultLeaderLocation==true) | .location][0] // empty' "${SNAP}")"
if [[ -n "${WANT_LEADER_LOC}" ]]; then
  mv_expect_jq create "cloud default leader location matches spec" "${MV_RUN_DIR}/cloud/create-config.json" \
    '([.replicas[]? | select(.defaultLeaderLocation==true) | .location][0] // empty)' "${WANT_LEADER_LOC}"
fi

WANT_LABELS="$(jq -c '.spec.labels // {}' "${SNAP}")"
if [[ "${WANT_LABELS}" != "{}" ]]; then
  mv_expect_jq create "cloud labels contain spec labels" "${MV_RUN_DIR}/cloud/create-config.json" \
    '(.labels // {}) as $cloud | '"${WANT_LABELS}"' | to_entries | all($cloud[.key] == .value)' "true"
fi

mv_expect_jq create "cloud configType is USER_MANAGED" "${MV_RUN_DIR}/cloud/create-config.json" '.configType' "USER_MANAGED"
mv_expect_jq create "cloud state is READY" "${MV_RUN_DIR}/cloud/create-config.json" '.state' "READY"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud spanner instance-configs describe "${CONFIG_ID}" \
  --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
mv_expect_jq create "gcloud describe configType is USER_MANAGED" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.configType' "USER_MANAGED"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: gcloud list confirms instance-config is discoverable
  mv_cli create gcloud-list -- gcloud spanner instance-configs list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${CONFIG_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: instance config listed in gcloud spanner instance-configs list" PASS cloud/create-gcloud-list.json "found ${CONFIG_ID} in list"
  else
    mv_record create "functional check: instance config listed in gcloud spanner instance-configs list" FAIL cloud/create-gcloud-list.json "instance config ${CONFIG_ID} not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SpannerInstanceConfig "${CONFIG_K8S}" 600
  SNAP="$(mv_snapshot update SpannerInstanceConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  EXTERNAL_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXTERNAL_REF_UPD}"
  mv_expect_eq update "status.externalRef preserved on update" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF_UPD}" "${SNAP#"${MV_RUN_DIR}"/}"

  mv_wait_http update config "${CONFIG_URL}" 200

  WANT_DISPLAY_NAME_UPDATED="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME_UPDATED}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-config.json" '.displayName' "${WANT_DISPLAY_NAME_UPDATED}"
  fi

  WANT_LABELS_UPDATED="$(jq -c '.spec.labels // {}' "${SNAP}")"
  if [[ "${WANT_LABELS_UPDATED}" != "{}" ]]; then
    mv_expect_jq update "cloud labels contain updated spec labels" "${MV_RUN_DIR}/cloud/update-config.json" \
      '(.labels // {}) as $cloud | '"${WANT_LABELS_UPDATED}"' | to_entries | all($cloud[.key] == .value)' "true"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud spanner instance-configs describe "${CONFIG_ID}" \
      --project="${GCP_PROJECT_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    if [[ -n "${WANT_DISPLAY_NAME_UPDATED}" ]]; then
      mv_expect_jq update "gcloud describe displayName reflects update" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.displayName' "${WANT_DISPLAY_NAME_UPDATED}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SpannerInstanceConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

EXTERNAL_REF_STEADY="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_expect_eq steady "status.externalRef preserved on steady reconcile" "${EXPECTED_EXTERNAL_REF}" "${EXTERNAL_REF_STEADY}" "${SNAP#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SpannerInstanceConfig "${CONFIG_K8S}" 600
mv_wait_http delete config-gone "${CONFIG_URL}" 404
# What GCP actually received for the instance config over its whole life: Create, Update, Delete.
mv_expect_audit delete audit-config "instanceConfigs/${CONFIG_ID}" \
  "CreateInstanceConfig,UpdateInstanceConfig,DeleteInstanceConfig"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud spanner instance-configs list \
    --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${CONFIG_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: instance config no longer listed in gcloud spanner instance-configs list" PASS cloud/delete-gcloud-list.json "instance config ${CONFIG_ID} gone from list"
  else
    mv_record delete "functional check: instance config no longer listed in gcloud spanner instance-configs list" FAIL cloud/delete-gcloud-list.json "instance config ${CONFIG_ID} still in list"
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
