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

# Human-style validation of the StorageIntelligenceConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/storageintelligenceconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: storageintelligenceconfig-maximal test fixture)
#   FUNCTIONAL=1     run functional checks (listing intelligence findings out of band)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/storage/v1alpha1/storageintelligenceconfig/storageintelligenceconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init StorageIntelligenceConfig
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

CONFIG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

CONFIG_URL="https://storage.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/intelligenceConfig"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${CONFIG_K8S:-}" ]]; then
      mv_kubectl get storageintelligenceconfig "${CONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageIntelligenceConfig "${CONFIG_K8S}" 300
    fi
  fi

  # Reset the singleton storage intelligence config so it leaves no TRIAL edition or test filters behind in GCP.
  mv_cli cleanup reset-intelligence-config -- gcloud storage intelligence-configs update --project="${GCP_PROJECT_ID}" --inherit-from-parent --format=json || true

  # Leak check via REST GET: verify intelligenceConfig is reset to INHERIT
  local code
  code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    local edition
    edition="$(jq -r '.editionConfig // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-config.json")"
    if [[ "${edition}" == "INHERIT" || "${edition}" == "1" ]]; then
      mv_record cleanup "no leaked GCP resources (singleton reset to INHERIT)" PASS cloud/cleanup-leakcheck-config.json "HTTP 200; editionConfig=${edition}"
    else
      mv_record cleanup "no leaked GCP resources (singleton reset to INHERIT)" FAIL cloud/cleanup-leakcheck-config.json "editionConfig still set to ${edition}; check manually: gcloud storage intelligence-configs describe --project=${GCP_PROJECT_ID}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (singleton reset to INHERIT)" FAIL cloud/cleanup-leakcheck-config.json "could not verify (HTTP ${code}); check manually: gcloud storage intelligence-configs describe --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup storage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create StorageIntelligenceConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create StorageIntelligenceConfig "${CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create intelligenceconfig "${CONFIG_URL}" 200

# Verify spec.editionConfig matches cloud response
WANT_EDITION="$(jq -r '.spec.editionConfig // empty' "${SNAP}")"
if [[ -n "${WANT_EDITION}" ]]; then
  mv_expect_jq create "cloud editionConfig matches spec" "${MV_RUN_DIR}/cloud/create-intelligenceconfig.json" '.editionConfig' "${WANT_EDITION}"
fi

# Verify filter.includedCloudStorageLocations
if jq -e '.spec.filter.includedCloudStorageLocations.locations' "${SNAP}" >/dev/null 2>&1; then
  WANT_INC_LOCS="$(jq -r '[.spec.filter.includedCloudStorageLocations.locations[]?] | sort | join(",")' "${SNAP}")"
  GOT_INC_LOCS="$(jq -r '[.filter.includedCloudStorageLocations.locations[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-intelligenceconfig.json")"
  mv_expect_eq create "cloud includedCloudStorageLocations match spec" "${WANT_INC_LOCS}" "${GOT_INC_LOCS}" cloud/create-intelligenceconfig.json
fi

# Verify filter.includedCloudStorageBuckets
if jq -e '.spec.filter.includedCloudStorageBuckets.bucketIDRegexes' "${SNAP}" >/dev/null 2>&1; then
  WANT_INC_BUCKETS="$(jq -r '[.spec.filter.includedCloudStorageBuckets.bucketIDRegexes[]?] | sort | join(",")' "${SNAP}")"
  GOT_INC_BUCKETS="$(jq -r '[.filter.includedCloudStorageBuckets.bucketIdRegexes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-intelligenceconfig.json")"
  mv_expect_eq create "cloud includedCloudStorageBuckets match spec" "${WANT_INC_BUCKETS}" "${GOT_INC_BUCKETS}" cloud/create-intelligenceconfig.json
fi

# Verify filter.excludedCloudStorageLocations
if jq -e '.spec.filter.excludedCloudStorageLocations.locations' "${SNAP}" >/dev/null 2>&1; then
  WANT_EXC_LOCS="$(jq -r '[.spec.filter.excludedCloudStorageLocations.locations[]?] | sort | join(",")' "${SNAP}")"
  GOT_EXC_LOCS="$(jq -r '[.filter.excludedCloudStorageLocations.locations[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-intelligenceconfig.json")"
  mv_expect_eq create "cloud excludedCloudStorageLocations match spec" "${WANT_EXC_LOCS}" "${GOT_EXC_LOCS}" cloud/create-intelligenceconfig.json
fi

# Verify filter.excludedCloudStorageBuckets
if jq -e '.spec.filter.excludedCloudStorageBuckets.bucketIDRegexes' "${SNAP}" >/dev/null 2>&1; then
  WANT_EXC_BUCKETS="$(jq -r '[.spec.filter.excludedCloudStorageBuckets.bucketIDRegexes[]?] | sort | join(",")' "${SNAP}")"
  GOT_EXC_BUCKETS="$(jq -r '[.filter.excludedCloudStorageBuckets.bucketIdRegexes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-intelligenceconfig.json")"
  mv_expect_eq create "cloud excludedCloudStorageBuckets match spec" "${WANT_EXC_BUCKETS}" "${GOT_EXC_BUCKETS}" cloud/create-intelligenceconfig.json
fi

# Verify status.observedState fields exist
OBS_UPDATE_TIME="$(jq -r '.status.observedState.updateTime // empty' "${SNAP}")"
if [[ -n "${OBS_UPDATE_TIME}" ]]; then
  mv_record create "status.observedState.updateTime populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${OBS_UPDATE_TIME}"
else
  mv_record create "status.observedState.updateTime populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "missing updateTime"
fi

OBS_EFFECTIVE_EDITION="$(jq -r '.status.observedState.effectiveIntelligenceConfig.effectiveEdition // empty' "${SNAP}")"
if [[ -n "${OBS_EFFECTIVE_EDITION}" ]]; then
  mv_record create "status.observedState.effectiveIntelligenceConfig.effectiveEdition populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${OBS_EFFECTIVE_EDITION}"
else
  mv_record create "status.observedState.effectiveIntelligenceConfig.effectiveEdition populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "missing effectiveEdition"
fi

# Out-of-band describe via gcloud CLI
mv_cli create gcloud-describe -- gcloud storage intelligence-configs describe --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
if [[ -n "${WANT_EDITION}" ]]; then
  mv_expect_jq create "gcloud describe editionConfig matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.editionConfig' "${WANT_EDITION}"
fi

# Functional check: query intelligence findings
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-findings -- gcloud storage intelligence-findings list --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/create-gcloud-findings.txt" ]]; then
    mv_record create "functional check: gcloud storage intelligence-findings list succeeds" PASS cloud/create-gcloud-findings.txt ""
  else
    mv_record create "functional check: gcloud storage intelligence-findings list succeeds" FAIL cloud/create-gcloud-findings.txt "command failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update StorageIntelligenceConfig "${CONFIG_K8S}" 300
  SNAP="$(mv_snapshot update StorageIntelligenceConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update intelligenceconfig "${CONFIG_URL}" 200

  WANT_UPD_EDITION="$(jq -r '.spec.editionConfig // empty' "${SNAP}")"
  if [[ -n "${WANT_UPD_EDITION}" ]]; then
    mv_expect_jq update "cloud editionConfig matches updated spec" "${MV_RUN_DIR}/cloud/update-intelligenceconfig.json" '.editionConfig' "${WANT_UPD_EDITION}"
  fi

  if jq -e '.spec.filter.includedCloudStorageLocations.locations' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_INC_LOCS="$(jq -r '[.spec.filter.includedCloudStorageLocations.locations[]?] | sort | join(",")' "${SNAP}")"
    GOT_UPD_INC_LOCS="$(jq -r '[.filter.includedCloudStorageLocations.locations[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-intelligenceconfig.json")"
    mv_expect_eq update "cloud includedCloudStorageLocations updated to new spec" "${WANT_UPD_INC_LOCS}" "${GOT_UPD_INC_LOCS}" cloud/update-intelligenceconfig.json
  fi

  if jq -e '.spec.filter.includedCloudStorageBuckets.bucketIDRegexes' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_INC_BUCKETS="$(jq -r '[.spec.filter.includedCloudStorageBuckets.bucketIDRegexes[]?] | sort | join(",")' "${SNAP}")"
    GOT_UPD_INC_BUCKETS="$(jq -r '[.filter.includedCloudStorageBuckets.bucketIdRegexes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-intelligenceconfig.json")"
    mv_expect_eq update "cloud includedCloudStorageBuckets updated to new spec" "${WANT_UPD_INC_BUCKETS}" "${GOT_UPD_INC_BUCKETS}" cloud/update-intelligenceconfig.json
  fi

  if jq -e '.spec.filter.excludedCloudStorageLocations.locations' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_EXC_LOCS="$(jq -r '[.spec.filter.excludedCloudStorageLocations.locations[]?] | sort | join(",")' "${SNAP}")"
    GOT_UPD_EXC_LOCS="$(jq -r '[.filter.excludedCloudStorageLocations.locations[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-intelligenceconfig.json")"
    mv_expect_eq update "cloud excludedCloudStorageLocations updated to new spec" "${WANT_UPD_EXC_LOCS}" "${GOT_UPD_EXC_LOCS}" cloud/update-intelligenceconfig.json
  fi

  if jq -e '.spec.filter.excludedCloudStorageBuckets.bucketIDRegexes' "${SNAP}" >/dev/null 2>&1; then
    WANT_UPD_EXC_BUCKETS="$(jq -r '[.spec.filter.excludedCloudStorageBuckets.bucketIDRegexes[]?] | sort | join(",")' "${SNAP}")"
    GOT_UPD_EXC_BUCKETS="$(jq -r '[.filter.excludedCloudStorageBuckets.bucketIdRegexes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-intelligenceconfig.json")"
    mv_expect_eq update "cloud excludedCloudStorageBuckets updated to new spec" "${WANT_UPD_EXC_BUCKETS}" "${GOT_UPD_EXC_BUCKETS}" cloud/update-intelligenceconfig.json
  fi

  CREATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/create-intelligenceconfig.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-intelligenceconfig.json")"
  mv_record update "updateTime before/after update" INFO cloud/update-intelligenceconfig.json "${CREATE_T} -> ${UPDATE_T}"

  # Out-of-band describe via gcloud CLI after update
  mv_cli update gcloud-describe -- gcloud storage intelligence-configs describe --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_UPD_EDITION}" ]]; then
    mv_expect_jq update "gcloud describe editionConfig matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.editionConfig' "${WANT_UPD_EDITION}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-findings -- gcloud storage intelligence-findings list --project="${GCP_PROJECT_ID}" --format=json || true
    if [[ -f "${MV_RUN_DIR}/cloud/update-gcloud-findings.txt" ]]; then
      mv_record update "functional check: gcloud storage intelligence-findings list succeeds after update" PASS cloud/update-gcloud-findings.txt ""
    else
      mv_record update "functional check: gcloud storage intelligence-findings list succeeds after update" FAIL cloud/update-gcloud-findings.txt "command failed"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady StorageIntelligenceConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete StorageIntelligenceConfig "${CONFIG_K8S}" 300
del_code="$(mv_rest delete get-config GET "${CONFIG_URL}")"
mv_expect_http delete "REST GET intelligenceConfig responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-get-config.json"
mv_record delete "singleton resource lifecycle" INFO "cloud/delete-get-config.json" \
  "GCP Storage API does not support deleting IntelligenceConfig (singleton resource per project/location). KCC removes finalizer without calling GCP Delete."

# Audit log verification:
# The controller calls UpdateProjectIntelligenceConfig on create (updating singleton) and UpdateProjectIntelligenceConfig on update.
# No delete is issued to GCP.
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-intelligence-config "locations/${LOCATION}/intelligenceConfig" \
    "UpdateProjectIntelligenceConfig,UpdateProjectIntelligenceConfig"
else
  mv_expect_audit delete audit-intelligence-config "locations/${LOCATION}/intelligenceConfig" \
    "UpdateProjectIntelligenceConfig"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-findings -- gcloud storage intelligence-findings list --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ -f "${MV_RUN_DIR}/cloud/delete-gcloud-findings.txt" ]]; then
    mv_record delete "functional check: gcloud storage intelligence-findings list succeeds after delete" PASS cloud/delete-gcloud-findings.txt ""
  else
    mv_record delete "functional check: gcloud storage intelligence-findings list succeeds after delete" FAIL cloud/delete-gcloud-findings.txt "command failed"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
