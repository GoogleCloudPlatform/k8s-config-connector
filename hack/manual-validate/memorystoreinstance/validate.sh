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

# Human-style validation of the MemorystoreInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/memorystoreinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: multizonememorystoreinstance test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/memorystore/v1beta1/memorystoreinstance/multizonememorystoreinstance"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init MemorystoreInstance
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

INST_K8S="$(grep -m1 'name:' "${CREATE}" | awk '{print $2}' || true)"
INST_K8S="${INST_K8S:-memorystoreinstance-${MV_UNIQUE_ID}}"
LOCATION="$(grep -m1 'location:' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

INST_URL="https://memorystore.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/instances/${INST_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get memorystoreinstance "${INST_K8S}" >/dev/null 2>&1 && mv_delete cleanup MemorystoreInstance "${INST_K8S}" 900
  fi

  if [[ -n "${INST_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-instance GET "${INST_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code}); check manually: gcloud memorystore instances describe ${INST_K8S} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code}; clean up manually: gcloud memorystore instances delete ${INST_K8S} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (instance never created)" PASS "" "INST_URL unset"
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

# Enable required APIs
mv_enable_apis setup memorystore.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for any dependencies if specified
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create MemorystoreInstance "${INST_K8S}" 900
SNAP="$(mv_snapshot create MemorystoreInstance "${INST_K8S}")"
STATUS_NAME="$(jq -r '.status.externalRef // .status.observedState.name // empty' "${SNAP}")"
mv_record create "status.observedState.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"

mv_wait_http create instance-rest "${INST_URL}" 200 900
CREATE_RESP="${MV_RUN_DIR}/cloud/create-instance-rest.json"

# Check created spec fields out-of-band via raw REST API
WANT_SHARD_COUNT="$(jq -r '.spec.shardCount // empty' "${SNAP}")"
WANT_ZONE_MODE="$(jq -r '.spec.zoneDistributionConfig.mode // empty' "${SNAP}")"
WANT_ZONES="$(jq -r '[.spec.zoneDistributionConfig.zones[]?] | sort | join(",")' "${SNAP}")"

if [[ -n "${WANT_SHARD_COUNT}" ]]; then
  mv_expect_jq create "shardCount matches" "${CREATE_RESP}" '(.shardCount | tostring)' "${WANT_SHARD_COUNT}"
fi
if [[ -n "${WANT_ZONE_MODE}" ]]; then
  mv_expect_jq create "zoneDistributionConfig.mode matches" "${CREATE_RESP}" '(.zoneDistributionConfig.mode | tostring)' "${WANT_ZONE_MODE}"
fi
if [[ -n "${WANT_ZONES}" ]]; then
  mv_expect_jq create "zoneDistributionConfig.zones match" "${CREATE_RESP}" '([.zoneDistributionConfig.zones[]?] | sort | join(","))' "${WANT_ZONES}"
fi

# Check status.observedState.zoneDistributionConfig.activeZones is populated if zones were specified
if [[ -n "${WANT_ZONES}" ]]; then
  mv_expect_jq create "status.observedState.zoneDistributionConfig.activeZones populated" "${SNAP}" '((.status.observedState.zoneDistributionConfig.activeZones // []) | length > 0 | tostring)' "true"
fi

mv_cli create gcloud-describe-instance -- gcloud memorystore instances describe "${INST_K8S}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update MemorystoreInstance "${INST_K8S}" 900
  SNAP_UPD="$(mv_snapshot update MemorystoreInstance "${INST_K8S}")"
  mv_wait_http update instance-rest "${INST_URL}" 200 900
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-instance-rest.json"

  UPD_SHARD_COUNT="$(jq -r '.spec.shardCount // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_SHARD_COUNT}" ]]; then
    mv_expect_jq update "shardCount updated" "${UPDATE_RESP}" '(.shardCount | tostring)' "${UPD_SHARD_COUNT}"
  fi
  if [[ -n "${WANT_ZONE_MODE}" ]]; then
    mv_expect_jq update "zoneDistributionConfig.mode unchanged" "${UPDATE_RESP}" '(.zoneDistributionConfig.mode | tostring)' "${WANT_ZONE_MODE}"
  fi
  if [[ -n "${WANT_ZONES}" ]]; then
    mv_expect_jq update "zoneDistributionConfig.zones unchanged" "${UPDATE_RESP}" '([.zoneDistributionConfig.zones[]?] | sort | join(","))' "${WANT_ZONES}"
  fi
else
  mv_record update "update" INFO "" "no update.yaml provided"
fi

# --- Phase: steady ---
mv_wait_ready steady MemorystoreInstance "${INST_K8S}" 60

# --- Phase: delete ---
mv_delete delete MemorystoreInstance "${INST_K8S}" 900
mv_wait_http delete instance-rest-404 "${INST_URL}" 404 900

if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-instance "${INST_K8S}" "CreateInstance,UpdateInstance,DeleteInstance"
else
  mv_expect_audit delete audit-instance "${INST_K8S}" "CreateInstance,DeleteInstance"
fi

# --- Phase: teardown ---
if [[ -n "${DEPS}" ]]; then
  # Teardown any dependencies if applied
  :
fi
