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
      while IFS=$'\t' read -r dep_kind dep_name; do
        if [[ -n "${dep_kind}" && -n "${dep_name}" ]]; then
          mv_kubectl get "${dep_kind}" "${dep_name}" >/dev/null 2>&1 && mv_delete cleanup "${dep_kind}" "${dep_name}" 300 || true
        fi
      done < <(python3 -c "
import sys, yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for doc in reversed(docs):
    if doc and 'kind' in doc and 'metadata' in doc and 'name' in doc['metadata']:
        print(f\"{doc['kind']}\t{doc['metadata']['name']}\")
")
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

  if [[ -n "${DEPS}" ]]; then
    while IFS=$'\t' read -r dep_kind dep_name dep_url; do
      if [[ -n "${dep_url}" ]]; then
        local dep_code
        dep_code="$(mv_rest cleanup "leakcheck-${dep_name}" GET "${dep_url}")"
        if [[ "${dep_code}" == "404" ]]; then
          mv_record cleanup "no leaked GCP resources (${dep_name} gone)" PASS "cloud/cleanup-leakcheck-${dep_name}.json" "HTTP 404"
        elif [[ "${dep_code}" != "200" ]]; then
          mv_record cleanup "no leaked GCP resources (${dep_name} gone)" FAIL "cloud/cleanup-leakcheck-${dep_name}.json" "could not verify (HTTP ${dep_code})"
        else
          mv_record cleanup "no leaked GCP resources (${dep_name} gone)" FAIL "cloud/cleanup-leakcheck-${dep_name}.json" "HTTP 200 (still exists)"
        fi
      fi
    done < <(python3 -c "
import sys, yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for doc in reversed(docs):
    if not doc or 'kind' not in doc or 'metadata' not in doc:
        continue
    kind = doc['kind']
    name = doc['metadata']['name']
    url = ''
    if kind == 'ComputeNetworkAttachment':
        region = doc.get('spec', {}).get('location', 'europe-north2')
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/{region}/networkAttachments/{name}'
    elif kind == 'ComputeSubnetwork':
        region = doc.get('spec', {}).get('region', 'europe-north2')
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/{region}/subnetworks/{name}'
    elif kind == 'ComputeNetwork':
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/{name}'
    print(f'{kind}\t{name}\t{url}')
")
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
mv_enable_apis setup sqladmin.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies ---
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  while IFS=$'\t' read -r dep_kind dep_name dep_url; do
    if [[ -n "${dep_kind}" && -n "${dep_name}" ]]; then
      mv_wait_ready deps "${dep_kind}" "${dep_name}" 300
      if [[ -n "${dep_url}" ]]; then
        mv_wait_http deps "${dep_name}" "${dep_url}" 200 300
      fi
    fi
  done < <(python3 -c "
import sys, yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or 'kind' not in doc or 'metadata' not in doc:
        continue
    kind = doc['kind']
    name = doc['metadata']['name']
    url = ''
    if kind == 'ComputeNetworkAttachment':
        region = doc.get('spec', {}).get('location', 'europe-north2')
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/{region}/networkAttachments/{name}'
    elif kind == 'ComputeSubnetwork':
        region = doc.get('spec', {}).get('region', 'europe-north2')
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/{region}/subnetworks/{name}'
    elif kind == 'ComputeNetwork':
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/{name}'
    print(f'{kind}\t{name}\t{url}')
")
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create ---
mv_apply create "${CREATE}"
mv_wait_ready create SQLInstance "${INST_K8S}" 900
SNAP="$(mv_snapshot create SQLInstance "${INST_K8S}")"

mv_wait_http create instance-rest "${REST_URL}" 200 900
CREATE_RESP="${MV_RUN_DIR}/cloud/create-instance-rest.json"

# Verify status.externalRef is populated with canonical resource path (PR #18905)
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
WANT_REF="projects/${GCP_PROJECT_ID}/instances/${INST_K8S}"
mv_expect_jq create "status.externalRef matches canonical resource path" "${SNAP}" '.status.externalRef' "${WANT_REF}"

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

WANT_EDITION="$(jq -r '.spec.settings.edition // empty' "${SNAP}")"
if [[ -n "${WANT_EDITION}" ]]; then
  mv_expect_jq create "settings.edition matches" "${CREATE_RESP}" '.settings.edition' "${WANT_EDITION}"
fi

WANT_FINAL_BACKUP_ENABLED="$(jq -r 'if .spec.settings.finalBackupConfig.enabled != null then (.spec.settings.finalBackupConfig.enabled | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_FINAL_BACKUP_ENABLED}" ]]; then
  mv_expect_jq create "settings.finalBackupConfig.enabled matches" "${CREATE_RESP}" '(.settings.finalBackupConfig.enabled | tostring)' "${WANT_FINAL_BACKUP_ENABLED}"
fi
WANT_FINAL_BACKUP_RETENTION="$(jq -r 'if .spec.settings.finalBackupConfig.retentionDays != null then (.spec.settings.finalBackupConfig.retentionDays | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_FINAL_BACKUP_RETENTION}" ]]; then
  mv_expect_jq create "settings.finalBackupConfig.retentionDays matches" "${CREATE_RESP}" '(.settings.finalBackupConfig.retentionDays | tostring)' "${WANT_FINAL_BACKUP_RETENTION}"
fi

WANT_RETAIN_BACKUPS="$(jq -r 'if .spec.settings.retainBackupsOnDelete != null then (.spec.settings.retainBackupsOnDelete | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_RETAIN_BACKUPS}" ]]; then
  mv_expect_jq create "settings.retainBackupsOnDelete matches" "${CREATE_RESP}" '(.settings.retainBackupsOnDelete | tostring)' "${WANT_RETAIN_BACKUPS}"
fi

WANT_ENHANCED_QI="$(jq -r 'if .spec.settings.insightsConfig.enhancedQueryInsightsEnabled != null then (.spec.settings.insightsConfig.enhancedQueryInsightsEnabled | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_ENHANCED_QI}" ]]; then
  mv_expect_jq create "settings.insightsConfig.enhancedQueryInsightsEnabled matches" "${CREATE_RESP}" '(.settings.insightsConfig.enhancedQueryInsightsEnabled | tostring)' "${WANT_ENHANCED_QI}"
fi
WANT_QI_ENABLED="$(jq -r 'if .spec.settings.insightsConfig.queryInsightsEnabled != null then (.spec.settings.insightsConfig.queryInsightsEnabled | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_QI_ENABLED}" ]]; then
  mv_expect_jq create "settings.insightsConfig.queryInsightsEnabled matches" "${CREATE_RESP}" '(.settings.insightsConfig.queryInsightsEnabled | tostring)' "${WANT_QI_ENABLED}"
fi
WANT_QI_PLANS="$(jq -r 'if .spec.settings.insightsConfig.queryPlansPerMinute != null then (.spec.settings.insightsConfig.queryPlansPerMinute | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_QI_PLANS}" ]]; then
  mv_expect_jq create "settings.insightsConfig.queryPlansPerMinute matches" "${CREATE_RESP}" '(.settings.insightsConfig.queryPlansPerMinute | tostring)' "${WANT_QI_PLANS}"
fi
WANT_QI_LENGTH="$(jq -r 'if .spec.settings.insightsConfig.queryStringLength != null then (.spec.settings.insightsConfig.queryStringLength | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_QI_LENGTH}" ]]; then
  mv_expect_jq create "settings.insightsConfig.queryStringLength matches" "${CREATE_RESP}" '(.settings.insightsConfig.queryStringLength | tostring)' "${WANT_QI_LENGTH}"
fi
WANT_QI_APP_TAGS="$(jq -r 'if .spec.settings.insightsConfig.recordApplicationTags != null then (.spec.settings.insightsConfig.recordApplicationTags | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_QI_APP_TAGS}" ]]; then
  mv_expect_jq create "settings.insightsConfig.recordApplicationTags matches" "${CREATE_RESP}" '(.settings.insightsConfig.recordApplicationTags // false | tostring)' "${WANT_QI_APP_TAGS}"
fi
WANT_QI_CLIENT_ADDR="$(jq -r 'if .spec.settings.insightsConfig.recordClientAddress != null then (.spec.settings.insightsConfig.recordClientAddress | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_QI_CLIENT_ADDR}" ]]; then
  mv_expect_jq create "settings.insightsConfig.recordClientAddress matches" "${CREATE_RESP}" '(.settings.insightsConfig.recordClientAddress // false | tostring)' "${WANT_QI_CLIENT_ADDR}"
fi

WANT_DATA_DISK_IOPS="$(jq -r 'if .spec.settings.dataDiskProvisionedIops != null then (.spec.settings.dataDiskProvisionedIops | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_DATA_DISK_IOPS}" ]]; then
  mv_expect_jq create "settings.dataDiskProvisionedIops matches" "${CREATE_RESP}" '(.settings.dataDiskProvisionedIops // empty | tostring)' "${WANT_DATA_DISK_IOPS}"
fi

WANT_DATA_DISK_THROUGHPUT="$(jq -r 'if .spec.settings.dataDiskProvisionedThroughput != null then (.spec.settings.dataDiskProvisionedThroughput | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_DATA_DISK_THROUGHPUT}" ]]; then
  mv_expect_jq create "settings.dataDiskProvisionedThroughput matches" "${CREATE_RESP}" '(.settings.dataDiskProvisionedThroughput // empty | tostring)' "${WANT_DATA_DISK_THROUGHPUT}"
fi

WANT_CONN_POOL_ENABLED="$(jq -r 'if .spec.settings.connectionPoolConfig.connectionPoolingEnabled != null then (.spec.settings.connectionPoolConfig.connectionPoolingEnabled | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_CONN_POOL_ENABLED}" ]]; then
  mv_expect_jq create "settings.connectionPoolConfig.connectionPoolingEnabled matches" "${CREATE_RESP}" '(.settings.connectionPoolConfig.connectionPoolingEnabled // empty | tostring)' "${WANT_CONN_POOL_ENABLED}"
fi

HAS_CONN_POOL_FLAGS="$(jq -r 'if .spec.settings.connectionPoolConfig.flags then "true" else "false" end' "${SNAP}")"
if [[ "${HAS_CONN_POOL_FLAGS}" == "true" ]]; then
  WANT_CONN_POOL_FLAGS="$(jq -c '[.spec.settings.connectionPoolConfig.flags[]? | {name: .name, value: (.value | tostring)}] | sort_by(.name)' "${SNAP}")"
  mv_expect_jq create "settings.connectionPoolConfig.flags matches spec" "${CREATE_RESP}" \
    '[.settings.connectionPoolConfig.flags[]? | {name: .name, value: (.value | tostring)}] | sort_by(.name) | tostring' "${WANT_CONN_POOL_FLAGS}"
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

HAS_PSC_CONFIG="$(jq -r 'if .spec.settings.ipConfiguration.pscConfig then "true" else "false" end' "${SNAP}")"
if [[ "${HAS_PSC_CONFIG}" == "true" ]]; then
  WANT_PSC_ENABLED="$(jq -r 'if .spec.settings.ipConfiguration.pscConfig[0].pscEnabled != null then (.spec.settings.ipConfiguration.pscConfig[0].pscEnabled | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_PSC_ENABLED}" ]]; then
    mv_expect_jq create "settings.ipConfiguration.pscConfig.pscEnabled matches" "${CREATE_RESP}" \
      '(.settings.ipConfiguration.pscConfig.pscEnabled // empty | tostring)' "${WANT_PSC_ENABLED}"
  fi

  WANT_ALLOWED_PROJECTS="$(jq -c '.spec.settings.ipConfiguration.pscConfig[0].allowedConsumerProjects // empty' "${SNAP}")"
  if [[ -n "${WANT_ALLOWED_PROJECTS}" ]]; then
    mv_expect_jq create "settings.ipConfiguration.pscConfig.allowedConsumerProjects matches" "${CREATE_RESP}" \
      '(.settings.ipConfiguration.pscConfig.allowedConsumerProjects // [] | sort | tostring)' "$(jq -c 'sort' <<<"${WANT_ALLOWED_PROJECTS}")"
  fi

  WANT_NA_NAME="$(jq -r '.spec.settings.ipConfiguration.pscConfig[0].networkAttachmentRef.name // empty' "${SNAP}")"
  WANT_NA_EXT="$(jq -r '.spec.settings.ipConfiguration.pscConfig[0].networkAttachmentRef.external // empty' "${SNAP}")"
  if [[ -n "${WANT_NA_NAME}" ]]; then
    mv_expect_jq create "settings.ipConfiguration.pscConfig.networkAttachmentUri name matches" "${CREATE_RESP}" \
      '(.settings.ipConfiguration.pscConfig.networkAttachmentUri // "" | split("/") | last)' "${WANT_NA_NAME}"
    WANT_NA_URI="projects/${GCP_PROJECT_ID}/regions/${WANT_REGION}/networkAttachments/${WANT_NA_NAME}"
    mv_expect_jq create "settings.ipConfiguration.pscConfig.networkAttachmentUri matches" "${CREATE_RESP}" \
      '(.settings.ipConfiguration.pscConfig.networkAttachmentUri // "")' "${WANT_NA_URI}"
  elif [[ -n "${WANT_NA_EXT}" ]]; then
    EXP_NA_NAME="${WANT_NA_EXT##*/}"
    mv_expect_jq create "settings.ipConfiguration.pscConfig.networkAttachmentUri name matches" "${CREATE_RESP}" \
      '(.settings.ipConfiguration.pscConfig.networkAttachmentUri // "" | split("/") | last)' "${EXP_NA_NAME}"
  fi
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

  # Verify status.externalRef is preserved on update (PR #18905)
  STATUS_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${STATUS_REF_UPD:-<none>}"
  mv_expect_jq update "status.externalRef matches canonical resource path" "${SNAP_UPD}" '.status.externalRef' "${WANT_REF}"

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

  UPD_FINAL_BACKUP_ENABLED="$(jq -r 'if .spec.settings.finalBackupConfig.enabled != null then (.spec.settings.finalBackupConfig.enabled | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_FINAL_BACKUP_ENABLED}" ]]; then
    mv_expect_jq update "settings.finalBackupConfig.enabled matches" "${UPDATE_RESP}" '(.settings.finalBackupConfig.enabled | tostring)' "${UPD_FINAL_BACKUP_ENABLED}"
  fi
  UPD_FINAL_BACKUP_RETENTION="$(jq -r 'if .spec.settings.finalBackupConfig.retentionDays != null then (.spec.settings.finalBackupConfig.retentionDays | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_FINAL_BACKUP_RETENTION}" ]]; then
    mv_expect_jq update "settings.finalBackupConfig.retentionDays matches" "${UPDATE_RESP}" '(.settings.finalBackupConfig.retentionDays | tostring)' "${UPD_FINAL_BACKUP_RETENTION}"
  fi

  UPD_RETAIN_BACKUPS="$(jq -r 'if .spec.settings.retainBackupsOnDelete != null then (.spec.settings.retainBackupsOnDelete | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_RETAIN_BACKUPS}" ]]; then
    mv_expect_jq update "settings.retainBackupsOnDelete matches" "${UPDATE_RESP}" '(.settings.retainBackupsOnDelete | tostring)' "${UPD_RETAIN_BACKUPS}"
  fi

  UPD_ENHANCED_QI="$(jq -r 'if .spec.settings.insightsConfig.enhancedQueryInsightsEnabled != null then (.spec.settings.insightsConfig.enhancedQueryInsightsEnabled | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_ENHANCED_QI}" ]]; then
    mv_expect_jq update "settings.insightsConfig.enhancedQueryInsightsEnabled matches" "${UPDATE_RESP}" '(.settings.insightsConfig.enhancedQueryInsightsEnabled | tostring)' "${UPD_ENHANCED_QI}"
  fi
  UPD_QI_PLANS="$(jq -r 'if .spec.settings.insightsConfig.queryPlansPerMinute != null then (.spec.settings.insightsConfig.queryPlansPerMinute | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_QI_PLANS}" ]]; then
    mv_expect_jq update "settings.insightsConfig.queryPlansPerMinute matches" "${UPDATE_RESP}" '(.settings.insightsConfig.queryPlansPerMinute | tostring)' "${UPD_QI_PLANS}"
  fi
  UPD_QI_LENGTH="$(jq -r 'if .spec.settings.insightsConfig.queryStringLength != null then (.spec.settings.insightsConfig.queryStringLength | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_QI_LENGTH}" ]]; then
    mv_expect_jq update "settings.insightsConfig.queryStringLength matches" "${UPDATE_RESP}" '(.settings.insightsConfig.queryStringLength | tostring)' "${UPD_QI_LENGTH}"
  fi
  UPD_QI_APP_TAGS="$(jq -r 'if .spec.settings.insightsConfig.recordApplicationTags != null then (.spec.settings.insightsConfig.recordApplicationTags | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_QI_APP_TAGS}" ]]; then
    mv_expect_jq update "settings.insightsConfig.recordApplicationTags matches" "${UPDATE_RESP}" '(.settings.insightsConfig.recordApplicationTags // false | tostring)' "${UPD_QI_APP_TAGS}"
  fi
  UPD_QI_CLIENT_ADDR="$(jq -r 'if .spec.settings.insightsConfig.recordClientAddress != null then (.spec.settings.insightsConfig.recordClientAddress | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_QI_CLIENT_ADDR}" ]]; then
    mv_expect_jq update "settings.insightsConfig.recordClientAddress matches" "${UPDATE_RESP}" '(.settings.insightsConfig.recordClientAddress // false | tostring)' "${UPD_QI_CLIENT_ADDR}"
  fi

  UPD_DATA_DISK_IOPS="$(jq -r 'if .spec.settings.dataDiskProvisionedIops != null then (.spec.settings.dataDiskProvisionedIops | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_DATA_DISK_IOPS}" ]]; then
    mv_expect_jq update "settings.dataDiskProvisionedIops matches" "${UPDATE_RESP}" '(.settings.dataDiskProvisionedIops // empty | tostring)' "${UPD_DATA_DISK_IOPS}"
  fi

  UPD_DATA_DISK_THROUGHPUT="$(jq -r 'if .spec.settings.dataDiskProvisionedThroughput != null then (.spec.settings.dataDiskProvisionedThroughput | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_DATA_DISK_THROUGHPUT}" ]]; then
    mv_expect_jq update "settings.dataDiskProvisionedThroughput matches" "${UPDATE_RESP}" '(.settings.dataDiskProvisionedThroughput // empty | tostring)' "${UPD_DATA_DISK_THROUGHPUT}"
  fi

  UPD_CONN_POOL_ENABLED="$(jq -r 'if .spec.settings.connectionPoolConfig.connectionPoolingEnabled != null then (.spec.settings.connectionPoolConfig.connectionPoolingEnabled | tostring) else empty end' "${SNAP_UPD}")"
  if [[ -n "${UPD_CONN_POOL_ENABLED}" ]]; then
    mv_expect_jq update "settings.connectionPoolConfig.connectionPoolingEnabled matches" "${UPDATE_RESP}" '(.settings.connectionPoolConfig.connectionPoolingEnabled // empty | tostring)' "${UPD_CONN_POOL_ENABLED}"
  fi

  HAS_CONN_POOL_FLAGS_UPD="$(jq -r 'if .spec.settings.connectionPoolConfig.flags then "true" else "false" end' "${SNAP_UPD}")"
  if [[ "${HAS_CONN_POOL_FLAGS_UPD}" == "true" ]]; then
    UPD_CONN_POOL_FLAGS="$(jq -c '[.spec.settings.connectionPoolConfig.flags[]? | {name: .name, value: (.value | tostring)}] | sort_by(.name)' "${SNAP_UPD}")"
    mv_expect_jq update "settings.connectionPoolConfig.flags matches spec" "${UPDATE_RESP}" \
      '[.settings.connectionPoolConfig.flags[]? | {name: .name, value: (.value | tostring)}] | sort_by(.name) | tostring' "${UPD_CONN_POOL_FLAGS}"
  fi

  HAS_PSC_CONFIG_UPD="$(jq -r 'if .spec.settings.ipConfiguration.pscConfig then "true" else "false" end' "${SNAP_UPD}")"
  if [[ "${HAS_PSC_CONFIG_UPD}" == "true" ]]; then
    UPD_PSC_ENABLED="$(jq -r 'if .spec.settings.ipConfiguration.pscConfig[0].pscEnabled != null then (.spec.settings.ipConfiguration.pscConfig[0].pscEnabled | tostring) else empty end' "${SNAP_UPD}")"
    if [[ -n "${UPD_PSC_ENABLED}" ]]; then
      mv_expect_jq update "settings.ipConfiguration.pscConfig.pscEnabled matches" "${UPDATE_RESP}" \
        '(.settings.ipConfiguration.pscConfig.pscEnabled // empty | tostring)' "${UPD_PSC_ENABLED}"
    fi

    UPD_ALLOWED_PROJECTS="$(jq -c '.spec.settings.ipConfiguration.pscConfig[0].allowedConsumerProjects // empty' "${SNAP_UPD}")"
    if [[ -n "${UPD_ALLOWED_PROJECTS}" ]]; then
      mv_expect_jq update "settings.ipConfiguration.pscConfig.allowedConsumerProjects matches" "${UPDATE_RESP}" \
        '(.settings.ipConfiguration.pscConfig.allowedConsumerProjects // [] | sort | tostring)' "$(jq -c 'sort' <<<"${UPD_ALLOWED_PROJECTS}")"
    fi

    UPD_NA_NAME="$(jq -r '.spec.settings.ipConfiguration.pscConfig[0].networkAttachmentRef.name // empty' "${SNAP_UPD}")"
    UPD_NA_EXT="$(jq -r '.spec.settings.ipConfiguration.pscConfig[0].networkAttachmentRef.external // empty' "${SNAP_UPD}")"
    UPD_REGION="$(jq -r '.spec.region // empty' "${SNAP_UPD}")"
    UPD_REGION="${UPD_REGION:-${WANT_REGION}}"
    if [[ -n "${UPD_NA_NAME}" ]]; then
      mv_expect_jq update "settings.ipConfiguration.pscConfig.networkAttachmentUri name matches" "${UPDATE_RESP}" \
        '(.settings.ipConfiguration.pscConfig.networkAttachmentUri // "" | split("/") | last)' "${UPD_NA_NAME}"
      UPD_NA_URI="projects/${GCP_PROJECT_ID}/regions/${UPD_REGION}/networkAttachments/${UPD_NA_NAME}"
      mv_expect_jq update "settings.ipConfiguration.pscConfig.networkAttachmentUri matches" "${UPDATE_RESP}" \
        '(.settings.ipConfiguration.pscConfig.networkAttachmentUri // "")' "${UPD_NA_URI}"
    elif [[ -n "${UPD_NA_EXT}" ]]; then
      EXP_UPD_NA_NAME="${UPD_NA_EXT##*/}"
      mv_expect_jq update "settings.ipConfiguration.pscConfig.networkAttachmentUri name matches" "${UPDATE_RESP}" \
        '(.settings.ipConfiguration.pscConfig.networkAttachmentUri // "" | split("/") | last)' "${EXP_UPD_NA_NAME}"
    fi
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

HAS_PSC_NA="$(jq -r 'if .spec.settings.ipConfiguration.pscConfig[0].networkAttachmentRef then "true" else "false" end' "${SNAP}")"
if [[ "${HAS_PSC_NA}" == "true" ]]; then
  if [[ -n "${UPDATE}" ]]; then
    mv_expect_audit delete audit-instance "${INST_K8S}" "update,update,delete"
  else
    mv_expect_audit delete audit-instance "${INST_K8S}" "update,delete"
  fi
else
  if [[ -n "${UPDATE}" ]]; then
    mv_expect_audit delete audit-instance "${INST_K8S}" "update,delete"
  else
    mv_expect_audit delete audit-instance "${INST_K8S}" "delete"
  fi
fi

# --- Phase: teardown ---
if [[ -n "${DEPS}" ]]; then
  while IFS=$'\t' read -r dep_kind dep_name dep_url; do
    if [[ -n "${dep_kind}" && -n "${dep_name}" ]]; then
      mv_delete teardown "${dep_kind}" "${dep_name}" 300
      if [[ -n "${dep_url}" ]]; then
        mv_wait_http teardown "${dep_name}-gone" "${dep_url}" 404 180
      fi
    fi
  done < <(python3 -c "
import sys, yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for doc in reversed(docs):
    if not doc or 'kind' not in doc or 'metadata' not in doc:
        continue
    kind = doc['kind']
    name = doc['metadata']['name']
    url = ''
    if kind == 'ComputeNetworkAttachment':
        region = doc.get('spec', {}).get('location', 'europe-north2')
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/{region}/networkAttachments/{name}'
    elif kind == 'ComputeSubnetwork':
        region = doc.get('spec', {}).get('region', 'europe-north2')
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/{region}/subnetworks/{name}'
    elif kind == 'ComputeNetwork':
        url = f'https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/{name}'
    print(f'{kind}\t{name}\t{url}')
")
fi

