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

# Human-style validation of the NetappReplication controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/netappreplication/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the netappreplication-maximal test fixture)
#   FUNCTIONAL=0     skip gcloud list and functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/netapp/v1alpha1/netappreplication/netappreplication-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetappReplication
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Locations and names derived from the fixture (resourceIDs) so out-of-band checks never ask KCC.
SRC_LOCATION="us-central1"
DST_LOCATION="us-east4"

SRC_POOL_K8S="netappreplication-src-pool-${MV_UNIQUE_ID}"
SRC_POOL_ID="netappreplication-src-pool-${MV_UNIQUE_ID}"
SRC_VOL_K8S="netappreplication-src-vol-${MV_UNIQUE_ID}"
SRC_VOL_ID="netappreplication-src-vol-${MV_UNIQUE_ID}"

DST_POOL_K8S="netappreplication-dst-pool-${MV_UNIQUE_ID}"
DST_POOL_ID="netappreplication-dst-pool-${MV_UNIQUE_ID}"
DST_VOL_ID="destvol-${MV_UNIQUE_ID}"

REPL_K8S="netappreplication-${MV_UNIQUE_ID}"
REPL_ID="netappreplication-${MV_UNIQUE_ID}"

SRC_NETAPP_API="https://netapp.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${SRC_LOCATION}"
DST_NETAPP_API="https://netapp.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${DST_LOCATION}"

SRC_POOL_URL="${SRC_NETAPP_API}/storagePools/${SRC_POOL_ID}"
SRC_VOL_URL="${SRC_NETAPP_API}/volumes/${SRC_VOL_ID}"
DST_POOL_URL="${DST_NETAPP_API}/storagePools/${DST_POOL_ID}"
DST_VOL_URL="${DST_NETAPP_API}/volumes/${DST_VOL_ID}"
REPL_URL="${SRC_VOL_URL}/replications/${REPL_ID}"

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
    mv_kubectl get netappreplication "${REPL_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetappReplication "${REPL_K8S}" 600
    mv_kubectl get netappvolume "${SRC_VOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetAppVolume "${SRC_VOL_K8S}" 600
    mv_kubectl get netappstoragepool "${DST_POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetAppStoragePool "${DST_POOL_K8S}" 600
    mv_kubectl get netappstoragepool "${SRC_POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetAppStoragePool "${SRC_POOL_K8S}" 600
  fi

  local code
  code="$(mv_rest cleanup leakcheck-replication GET "${REPL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (replication gone)" PASS cloud/cleanup-leakcheck-replication.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (replication gone)" FAIL cloud/cleanup-leakcheck-replication.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp volumes replications describe ${REPL_ID} --volume=${SRC_VOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (replication gone)" FAIL cloud/cleanup-leakcheck-replication.json \
      "HTTP ${code}; clean up manually: gcloud netapp volumes replications stop ${REPL_ID} --volume=${SRC_VOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID} --force --quiet; gcloud netapp volumes replications delete ${REPL_ID} --volume=${SRC_VOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-dst-volume GET "${DST_VOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (destination volume gone)" PASS cloud/cleanup-leakcheck-dst-volume.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (destination volume gone)" FAIL cloud/cleanup-leakcheck-dst-volume.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp volumes describe ${DST_VOL_ID} --location=${DST_LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (destination volume gone)" FAIL cloud/cleanup-leakcheck-dst-volume.json \
      "HTTP ${code}; clean up manually: gcloud netapp volumes delete ${DST_VOL_ID} --location=${DST_LOCATION} --project=${GCP_PROJECT_ID} --force --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-src-volume GET "${SRC_VOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (source volume gone)" PASS cloud/cleanup-leakcheck-src-volume.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (source volume gone)" FAIL cloud/cleanup-leakcheck-src-volume.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp volumes describe ${SRC_VOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (source volume gone)" FAIL cloud/cleanup-leakcheck-src-volume.json \
      "HTTP ${code}; clean up manually: gcloud netapp volumes delete ${SRC_VOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID} --force --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-dst-pool GET "${DST_POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (destination storage pool gone)" PASS cloud/cleanup-leakcheck-dst-pool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (destination storage pool gone)" FAIL cloud/cleanup-leakcheck-dst-pool.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp storage-pools describe ${DST_POOL_ID} --location=${DST_LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (destination storage pool gone)" FAIL cloud/cleanup-leakcheck-dst-pool.json \
      "HTTP ${code}; clean up manually: gcloud netapp storage-pools delete ${DST_POOL_ID} --location=${DST_LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-src-pool GET "${SRC_POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (source storage pool gone)" PASS cloud/cleanup-leakcheck-src-pool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (source storage pool gone)" FAIL cloud/cleanup-leakcheck-src-pool.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp storage-pools describe ${SRC_POOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (source storage pool gone)" FAIL cloud/cleanup-leakcheck-src-pool.json \
      "HTTP ${code}; clean up manually: gcloud netapp storage-pools delete ${SRC_POOL_ID} --location=${SRC_LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup netapp.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
  mv_wait_ready deps NetAppStoragePool "${SRC_POOL_K8S}" 600
  mv_wait_http deps src-pool "${SRC_POOL_URL}" 200
  mv_expect_jq deps "src-pool capacityGib is 2048" "${MV_RUN_DIR}/cloud/deps-src-pool.json" '.capacityGib' "2048"
  mv_expect_jq deps "src-pool serviceLevel is STANDARD" "${MV_RUN_DIR}/cloud/deps-src-pool.json" '.serviceLevel' "STANDARD"
  mv_expect_jq deps "src-pool state is READY" "${MV_RUN_DIR}/cloud/deps-src-pool.json" '.state' "READY"

  mv_wait_ready deps NetAppVolume "${SRC_VOL_K8S}" 600
  mv_wait_http deps src-volume "${SRC_VOL_URL}" 200
  mv_expect_jq deps "src-volume capacityGib is 100" "${MV_RUN_DIR}/cloud/deps-src-volume.json" '.capacityGib' "100"
  mv_expect_jq deps "src-volume shareName matches spec" "${MV_RUN_DIR}/cloud/deps-src-volume.json" '.shareName' "share${MV_UNIQUE_ID}"
  mv_expect_jq deps "src-volume state is READY" "${MV_RUN_DIR}/cloud/deps-src-volume.json" '.state' "READY"

  mv_wait_ready deps NetAppStoragePool "${DST_POOL_K8S}" 600
  mv_wait_http deps dst-pool "${DST_POOL_URL}" 200
  mv_expect_jq deps "dst-pool capacityGib is 2048" "${MV_RUN_DIR}/cloud/deps-dst-pool.json" '.capacityGib' "2048"
  mv_expect_jq deps "dst-pool serviceLevel is STANDARD" "${MV_RUN_DIR}/cloud/deps-dst-pool.json" '.serviceLevel' "STANDARD"
  mv_expect_jq deps "dst-pool state is READY" "${MV_RUN_DIR}/cloud/deps-dst-pool.json" '.state' "READY"
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create NetappReplication "${REPL_K8S}" 600
SNAP="$(mv_snapshot create NetappReplication "${REPL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_PARENT_REF="$(jq -r '.spec.parentRef.name // empty' "${SNAP}")"
WANT_SCHEDULE="$(jq -r '.spec.replicationSchedule' "${SNAP}")"
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABEL_ENV="$(jq -r '.spec.labels["env"] // empty' "${SNAP}")"
WANT_DST_POOL="$(jq -r '.spec.destinationVolumeParameters.storagePoolRef.name // empty' "${SNAP}")"
WANT_DST_VOL_ID="$(jq -r '.spec.destinationVolumeParameters.volumeID // empty' "${SNAP}")"
WANT_DST_SHARE_NAME="$(jq -r '.spec.destinationVolumeParameters.shareName // empty' "${SNAP}")"
WANT_DST_DESC="$(jq -r '.spec.destinationVolumeParameters.description // empty' "${SNAP}")"

# Verify Replication resource via REST
mv_wait_http create replication "${REPL_URL}" 200
mv_expect_jq create "cloud replication source volume matches spec parentRef" "${MV_RUN_DIR}/cloud/create-replication.json" '(.sourceVolume | split("/") | last)' "${WANT_PARENT_REF}"
mv_expect_jq create "cloud replication URL contains spec parentRef" "${MV_RUN_DIR}/cloud/create-replication.json" '(.name | split("/volumes/")[1] | split("/")[0])' "${WANT_PARENT_REF}"
mv_expect_jq create "cloud replication description matches spec" "${MV_RUN_DIR}/cloud/create-replication.json" '.description' "${WANT_DESC}"
mv_expect_jq create "cloud replicationSchedule matches spec" "${MV_RUN_DIR}/cloud/create-replication.json" '.replicationSchedule' "${WANT_SCHEDULE}"
mv_expect_jq create "cloud label env matches spec" "${MV_RUN_DIR}/cloud/create-replication.json" '.labels["env"]' "${WANT_LABEL_ENV}"
mv_expect_jq create "cloud replication state is READY" "${MV_RUN_DIR}/cloud/create-replication.json" '.state' "READY"
mv_expect_jq create "cloud destinationVolume matches spec volumeID" "${MV_RUN_DIR}/cloud/create-replication.json" '(.destinationVolume | split("/") | last)' "${WANT_DST_VOL_ID}"

# Verify Destination Volume created by Replication via REST
# In NetApp Volumes, a destination replica volume has state READ_ONLY (read-only mirror replica) with stateDetails "Available for use" and hasReplication true.
mv_wait_http create dst-volume "${DST_VOL_URL}" 200
mv_expect_jq create "cloud destination volume storagePool matches spec storagePoolRef" "${MV_RUN_DIR}/cloud/create-dst-volume.json" '(.storagePool | split("/") | last)' "${WANT_DST_POOL}"
mv_expect_jq create "cloud destination volume shareName matches spec shareName" "${MV_RUN_DIR}/cloud/create-dst-volume.json" '.shareName' "${WANT_DST_SHARE_NAME}"
mv_expect_jq create "cloud destination volume description matches spec description" "${MV_RUN_DIR}/cloud/create-dst-volume.json" '.description' "${WANT_DST_DESC}"
mv_expect_jq create "cloud destination volume state is READ_ONLY" "${MV_RUN_DIR}/cloud/create-dst-volume.json" '.state' "READ_ONLY"
mv_expect_jq create "cloud destination volume stateDetails is Available for use" "${MV_RUN_DIR}/cloud/create-dst-volume.json" '.stateDetails' "Available for use"
mv_expect_jq create "cloud destination volume hasReplication is true" "${MV_RUN_DIR}/cloud/create-dst-volume.json" '(.hasReplication | tostring)' "true"

# Confirm removed fields are not present in spec
mv_expect_jq create "spec does not set removed location" "${SNAP}" '.spec.location // "<none>"' "<none>"
mv_expect_jq create "spec does not set removed projectRef" "${SNAP}" '.spec.projectRef // "<none>"' "<none>"

# gcloud describe out-of-band verification
mv_cli create gcloud-describe -- gcloud netapp volumes replications describe "${REPL_ID}" \
  --volume="${SRC_VOL_ID}" --location="${SRC_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe replicationSchedule matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.replicationSchedule' "${WANT_SCHEDULE}"
mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.description' "${WANT_DESC}"
mv_expect_jq create "gcloud describe state is READY" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "READY"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list confirms replication is discoverable under the source volume
  mv_cli create gcloud-list -- gcloud netapp volumes replications list \
    --volume="${SRC_VOL_ID}" --location="${SRC_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${REPL_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: replication listed under source volume" PASS cloud/create-gcloud-list.json "found ${REPL_ID} in list"
  else
    mv_record create "functional check: replication listed under source volume" FAIL cloud/create-gcloud-list.json "replication not found in list"
  fi

  # Functional check 2: destination volume exists and is discoverable in destination location
  mv_cli create gcloud-dst-volume -- gcloud netapp volumes describe "${DST_VOL_ID}" \
    --location="${DST_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-dst-volume.txt" "${MV_RUN_DIR}/cloud/create-gcloud-dst-volume.json"
  mv_expect_jq create "functional check: destination volume state is READ_ONLY" "${MV_RUN_DIR}/cloud/create-gcloud-dst-volume.json" '.state' "READ_ONLY"
  mv_expect_jq create "functional check: destination volume hasReplication is true" "${MV_RUN_DIR}/cloud/create-gcloud-dst-volume.json" '(.hasReplication | tostring)' "true"

  # Functional check 3: record mirrorState and healthy
  MIRROR_STATE="$(jq -r '.mirrorState // "<none>"' "${MV_RUN_DIR}/cloud/create-replication.json")"
  IS_HEALTHY="$(jq -r '.healthy // "<none>"' "${MV_RUN_DIR}/cloud/create-replication.json")"
  mv_record create "functional check: replication mirrorState and healthy" INFO cloud/create-replication.json "mirrorState=${MIRROR_STATE} healthy=${IS_HEALTHY}"
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update NetappReplication "${REPL_K8S}" 600
SNAP="$(mv_snapshot update NetappReplication "${REPL_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_SCHEDULE_UPDATED="$(jq -r '.spec.replicationSchedule' "${SNAP}")"
WANT_DESC_UPDATED="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABEL_ENV_UPDATED="$(jq -r '.spec.labels["env"] // empty' "${SNAP}")"

mv_wait_http update replication "${REPL_URL}" 200
mv_expect_jq update "cloud replicationSchedule updated to new spec" "${MV_RUN_DIR}/cloud/update-replication.json" '.replicationSchedule' "${WANT_SCHEDULE_UPDATED}"
mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-replication.json" '.description' "${WANT_DESC_UPDATED}"
mv_expect_jq update "cloud label env updated to new spec" "${MV_RUN_DIR}/cloud/update-replication.json" '.labels["env"]' "${WANT_LABEL_ENV_UPDATED}"

# Verify unchanged fields remain intact
mv_expect_jq update "cloud replication source volume preserved" "${MV_RUN_DIR}/cloud/update-replication.json" '(.sourceVolume | split("/") | last)' "${WANT_PARENT_REF}"
mv_expect_jq update "cloud destinationVolume preserved" "${MV_RUN_DIR}/cloud/update-replication.json" '(.destinationVolume | split("/") | last)' "${WANT_DST_VOL_ID}"

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-replication.json")"
UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-replication.json")"
mv_expect_eq update "createTime preserved across update (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-replication.json

mv_cli update gcloud-describe -- gcloud netapp volumes replications describe "${REPL_ID}" \
  --volume="${SRC_VOL_ID}" --location="${SRC_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
mv_expect_jq update "gcloud describe replicationSchedule updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.replicationSchedule' "${WANT_SCHEDULE_UPDATED}"
mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_DESC_UPDATED}"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady NetappReplication "${REPL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetappReplication "${REPL_K8S}" 600
mv_wait_http delete repl-gone "${REPL_URL}" 404
mv_wait_http delete dest-vol-gone "${DST_VOL_URL}" 404

# What GCP actually received for the replication over its whole life:
# NetApp Volumes logs UpdateReplication and StopReplication with resourceName set to replications/${REPL_ID}.
# Note: GCP NetApp API does not emit CreateReplication or DeleteReplication in Cloud Audit Logs activity logs.
# Proves no recreate occurred and no spurious writes while steady.
mv_expect_audit delete audit-replication "replications/${REPL_ID}" \
  "UpdateReplication,StopReplication" 120

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud netapp volumes replications list \
    --volume="${SRC_VOL_ID}" --location="${SRC_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${REPL_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: replication no longer listed under source volume" PASS cloud/delete-gcloud-list.json "replication confirmed absent"
  else
    mv_record delete "functional check: replication no longer listed under source volume" FAIL cloud/delete-gcloud-list.json "replication still in list"
  fi

  mv_cli delete gcloud-dst-volume-list -- gcloud netapp volumes list \
    --location="${DST_LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-dst-volume-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-dst-volume-list.json"
  if jq -e --arg id "${DST_VOL_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-dst-volume-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: destination volume no longer listed in destination location" PASS cloud/delete-gcloud-dst-volume-list.json "destination volume confirmed absent"
  else
    mv_record delete "functional check: destination volume no longer listed in destination location" FAIL cloud/delete-gcloud-dst-volume-list.json "destination volume still in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  mv_delete teardown NetAppVolume "${SRC_VOL_K8S}" 600
  mv_wait_http teardown src-volume-gone "${SRC_VOL_URL}" 404
  mv_delete teardown NetAppStoragePool "${DST_POOL_K8S}" 600
  mv_wait_http teardown dst-pool-gone "${DST_POOL_URL}" 404
  mv_delete teardown NetAppStoragePool "${SRC_POOL_K8S}" 600
  mv_wait_http teardown src-pool-gone "${SRC_POOL_URL}" 404
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
