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

# Human-style validation of the SQLInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/sqlinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: sqlinstance-mysql-direct test fixture)
#   FUNCTIONAL=1     run functional check (listing databases via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/sql/v1beta1/sqlinstance/sqlinstance-mysql-direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SQLInstance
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

INST_K8S="$(grep -m1 'name:' "${CREATE}" | awk '{print $2}' || true)"
INST_K8S="${INST_K8S:-sqlinstance-mysql-direct-${MV_UNIQUE_ID}}"

REST_URL="https://sqladmin.googleapis.com/sql/v1beta4/projects/${GCP_PROJECT_ID}/instances/${INST_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get sqlinstance "${INST_K8S}" >/dev/null 2>&1 && mv_delete cleanup SQLInstance "${INST_K8S}" 600
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies if present
      mv_delete cleanup -f "${DEPS}" 600 || true
    fi
  fi

  if [[ -n "${REST_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-instance GET "${REST_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code}); check manually: gcloud sql instances describe ${INST_K8S} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code}; clean up manually: gcloud sql instances delete ${INST_K8S} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (instance never created)" PASS "" "REST_URL unset"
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
mv_enable_apis setup sqladmin.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create SQLInstance "${INST_K8S}" 900
SNAP="$(mv_snapshot create SQLInstance "${INST_K8S}")"

mv_wait_http create instance-rest "${REST_URL}" 200 900
CREATE_RESP="${MV_RUN_DIR}/cloud/create-instance-rest.json"

# Compare spec fields out-of-band via raw REST API
WANT_REGION="$(jq -r '.spec.region // empty' "${SNAP}")"
WANT_DB_VER="$(jq -r '.spec.databaseVersion // empty' "${SNAP}")"
WANT_INST_TYPE="$(jq -r '.spec.instanceType // empty' "${SNAP}")"
WANT_TIER="$(jq -r '.spec.settings.tier // empty' "${SNAP}")"
WANT_DISK_SIZE="$(jq -r '.spec.settings.diskSize // empty' "${SNAP}")"
WANT_AUTORESIZE="$(jq -r '.spec.settings.diskAutoresize // empty' "${SNAP}")"
WANT_ZONE="$(jq -r '.spec.settings.locationPreference.zone // empty' "${SNAP}")"

mv_expect_jq create "instance name matches" "${CREATE_RESP}" '.name' "${INST_K8S}"
mv_expect_jq create "instance state is RUNNABLE" "${CREATE_RESP}" '.state' "RUNNABLE"

if [[ -n "${WANT_REGION}" ]]; then
  mv_expect_jq create "region matches" "${CREATE_RESP}" '.region' "${WANT_REGION}"
fi
if [[ -n "${WANT_DB_VER}" ]]; then
  mv_expect_jq create "databaseVersion matches" "${CREATE_RESP}" '.databaseVersion' "${WANT_DB_VER}"
fi
if [[ -n "${WANT_INST_TYPE}" ]]; then
  mv_expect_jq create "instanceType matches" "${CREATE_RESP}" '.instanceType' "${WANT_INST_TYPE}"
fi
if [[ -n "${WANT_TIER}" ]]; then
  mv_expect_jq create "settings.tier matches" "${CREATE_RESP}" '.settings.tier' "${WANT_TIER}"
fi
if [[ -n "${WANT_DISK_SIZE}" ]]; then
  mv_expect_jq create "settings.dataDiskSizeGb matches diskSize" "${CREATE_RESP}" '(.settings.dataDiskSizeGb | tostring)' "${WANT_DISK_SIZE}"
fi
if [[ -n "${WANT_AUTORESIZE}" ]]; then
  mv_expect_jq create "settings.storageAutoResize matches diskAutoresize" "${CREATE_RESP}" '(.settings.storageAutoResize | tostring)' "${WANT_AUTORESIZE}"
fi
if [[ -n "${WANT_ZONE}" ]]; then
  mv_expect_jq create "settings.locationPreference.zone matches" "${CREATE_RESP}" '.settings.locationPreference.zone' "${WANT_ZONE}"
fi

HAS_AUTH_NETS="$(jq -r 'if .spec.settings.ipConfiguration.authorizedNetworks then "true" else "false" end' "${SNAP}")"
if [[ "${HAS_AUTH_NETS}" == "true" ]]; then
  NOW_UTC="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
  WANT_ACTIVE_NETS="$(jq -c --arg now "${NOW_UTC}" '
    [.spec.settings.ipConfiguration.authorizedNetworks[]?
     | select(.expirationTime == null or .expirationTime == "" or .expirationTime > $now)
     | {name: .name, value: .value}]
    | sort_by(.name)
  ' "${SNAP}")"
  mv_expect_jq create "active authorizedNetworks matches spec" "${CREATE_RESP}" \
    '[.settings.ipConfiguration.authorizedNetworks[]? | {name: .name, value: .value}] | sort_by(.name) | tostring' "${WANT_ACTIVE_NETS}"

  WANT_EXPIRED_NAMES="$(jq -r --arg now "${NOW_UTC}" '
    [.spec.settings.ipConfiguration.authorizedNetworks[]?
     | select(.expirationTime != null and .expirationTime != "" and .expirationTime < $now)
     | .name]
    | .[]
  ' "${SNAP}" 2>/dev/null || true)"
  for exp_name in ${WANT_EXPIRED_NAMES}; do
    mv_expect_jq create "expired authorizedNetwork ${exp_name} omitted from GCP" "${CREATE_RESP}" \
      "([.settings.ipConfiguration.authorizedNetworks[]? | select(.name == \"${exp_name}\")] | length | tostring)" "0"
  done
fi

mv_cli create gcloud-describe-instance -- gcloud sql instances describe "${INST_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-databases -- gcloud sql databases list --instance="${INST_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "mysql" "${MV_RUN_DIR}/cloud/create-gcloud-list-databases.txt" || grep -q "information_schema" "${MV_RUN_DIR}/cloud/create-gcloud-list-databases.txt" || grep -q "postgres" "${MV_RUN_DIR}/cloud/create-gcloud-list-databases.txt"; then
    mv_record create "gcloud sql databases list lists system databases" PASS cloud/create-gcloud-list-databases.txt ""
  else
    mv_record create "gcloud sql databases list lists system databases" FAIL cloud/create-gcloud-list-databases.txt "no databases returned"
  fi
fi

# --- Phase: update ---
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update SQLInstance "${INST_K8S}" 900
  SNAP_UPD="$(mv_snapshot update SQLInstance "${INST_K8S}")"
  mv_wait_http update instance-rest "${REST_URL}" 200 900
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-instance-rest.json"

  UPD_DISK_SIZE="$(jq -r '.spec.settings.diskSize // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_DISK_SIZE}" ]]; then
    mv_expect_jq update "settings.dataDiskSizeGb updated" "${UPDATE_RESP}" '(.settings.dataDiskSizeGb | tostring)' "${UPD_DISK_SIZE}"
  fi

  HAS_AUTH_NETS_UPD="$(jq -r 'if .spec.settings.ipConfiguration.authorizedNetworks then "true" else "false" end' "${SNAP_UPD}")"
  if [[ "${HAS_AUTH_NETS_UPD}" == "true" ]]; then
    NOW_UTC="$(date -u +"%Y-%m-%dT%H:%M:%SZ")"
    WANT_ACTIVE_NETS_UPD="$(jq -c --arg now "${NOW_UTC}" '
      [.spec.settings.ipConfiguration.authorizedNetworks[]?
       | select(.expirationTime == null or .expirationTime == "" or .expirationTime > $now)
       | {name: .name, value: .value}]
      | sort_by(.name)
    ' "${SNAP_UPD}")"
    mv_expect_jq update "active authorizedNetworks matches spec" "${UPDATE_RESP}" \
      '[.settings.ipConfiguration.authorizedNetworks[]? | {name: .name, value: .value}] | sort_by(.name) | tostring' "${WANT_ACTIVE_NETS_UPD}"

    WANT_EXPIRED_NAMES_UPD="$(jq -r --arg now "${NOW_UTC}" '
      [.spec.settings.ipConfiguration.authorizedNetworks[]?
       | select(.expirationTime != null and .expirationTime != "" and .expirationTime < $now)
       | .name]
      | .[]
    ' "${SNAP_UPD}" 2>/dev/null || true)"
    for exp_name in ${WANT_EXPIRED_NAMES_UPD}; do
      mv_expect_jq update "expired authorizedNetwork ${exp_name} omitted from GCP" "${UPDATE_RESP}" \
        "([.settings.ipConfiguration.authorizedNetworks[]? | select(.name == \"${exp_name}\")] | length | tostring)" "0"
    done
  fi

  mv_cli update gcloud-describe-instance -- gcloud sql instances describe "${INST_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-list-databases -- gcloud sql databases list --instance="${INST_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
fi

# --- Phase: steady ---
sleep 20
mv_wait_ready steady SQLInstance "${INST_K8S}" 30

# --- Phase: delete ---
mv_delete delete SQLInstance "${INST_K8S}" 900
mv_wait_http delete instance-gone "${REST_URL}" 404
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-instance "${INST_K8S}" "update,delete"
else
  mv_expect_audit delete audit-instance "${INST_K8S}" "delete"
fi
