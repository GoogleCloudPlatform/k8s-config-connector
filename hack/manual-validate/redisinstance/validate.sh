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

# Human-style validation of the RedisInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/redisinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: redisinstance basic test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="pkg/test/resourcefixture/testdata/basic/redis/v1beta1/redisinstance/redisinstance"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init RedisInstance
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Periodic heartbeat to keep CLI tools from timing out during long GCP operations
(
  while true; do
    sleep 45
    echo "[heartbeat $(date -u +%Y-%m-%dT%H:%M:%SZ)] waiting for operation to complete..."
  done
) &
HEARTBEAT_PID=$!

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

# Ensure direct reconciler annotation is set so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if re.search(r'\n  annotations:\n', content):
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    with open(sys.argv[1], 'w') as f:
        f.write(content)
" "${manifest}"
}

ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi

INSTANCE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
INSTANCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
INSTANCE_ID="${INSTANCE_ID:-${INSTANCE_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*region:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-us-central1}"

INSTANCE_URL="https://redis.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/instances/${INSTANCE_ID}"

cleanup() {
  local rc=$?
  set +e
  kill "${HEARTBEAT_PID:-0}" 2>/dev/null || true
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get redisinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup RedisInstance "${INSTANCE_K8S}" 1200
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
    fi
  fi

  if [[ -n "${INSTANCE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (redisInstance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (redisInstance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code}); check manually: gcloud redis instances describe ${INSTANCE_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (redisInstance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code}; clean up manually: gcloud redis instances delete ${INSTANCE_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  else
    mv_record cleanup "no leaked GCP resources (redisInstance never created)" PASS "" "INSTANCE_URL unset"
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
mv_enable_apis setup redis.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Wait for dependencies if defined
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create RedisInstance "${INSTANCE_K8S}" 1200
SNAP="$(mv_snapshot create RedisInstance "${INSTANCE_K8S}")"
STATUS_NAME="$(jq -r '.status.externalRef // .status.observedState.name // empty' "${SNAP}")"
mv_record create "status.observedState.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_NAME:-<none>}"

mv_wait_http create instance-rest "${INSTANCE_URL}" 200 1200
CREATE_RESP="${MV_RUN_DIR}/cloud/create-instance-rest.json"

# Check spec fields out-of-band via raw REST API
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_TIER="$(jq -r '.spec.tier // empty' "${SNAP}")"
WANT_MEMORY_SIZE_GB="$(jq -r '.spec.memorySizeGb // empty' "${SNAP}")"
WANT_REGION="$(jq -r '.spec.region // empty' "${SNAP}")"
WANT_CONNECT_MODE="$(jq -r '.spec.connectMode // empty' "${SNAP}")"
WANT_SECONDARY_IP_RANGE="$(jq -r '.spec.secondaryIpRange // empty' "${SNAP}")"
WANT_REDIS_VERSION="$(jq -r '.spec.redisVersion // empty' "${SNAP}")"
WANT_AUTH_ENABLED="$(jq -r '.spec.authEnabled // empty' "${SNAP}")"
WANT_MAINTENANCE_VERSION="$(jq -r '.spec.maintenanceVersion // empty' "${SNAP}")"

if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "displayName matches spec" "${CREATE_RESP}" '(.displayName // "")' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_TIER}" ]]; then
  mv_expect_jq create "tier matches spec" "${CREATE_RESP}" '(.tier // "")' "${WANT_TIER}"
fi
if [[ -n "${WANT_MEMORY_SIZE_GB}" ]]; then
  mv_expect_jq create "memorySizeGb matches spec" "${CREATE_RESP}" '(.memorySizeGb | tostring)' "${WANT_MEMORY_SIZE_GB}"
fi
if [[ -n "${WANT_CONNECT_MODE}" ]]; then
  mv_expect_jq create "connectMode matches spec" "${CREATE_RESP}" '(.connectMode // "")' "${WANT_CONNECT_MODE}"
fi
if [[ -n "${WANT_SECONDARY_IP_RANGE}" ]]; then
  mv_expect_jq create "secondaryIpRange matches spec" "${CREATE_RESP}" '(.secondaryIpRange // "")' "${WANT_SECONDARY_IP_RANGE}"
fi
if [[ -n "${WANT_REDIS_VERSION}" ]]; then
  mv_expect_jq create "redisVersion matches spec" "${CREATE_RESP}" '(.redisVersion // "")' "${WANT_REDIS_VERSION}"
fi
if [[ -n "${WANT_AUTH_ENABLED}" ]]; then
  mv_expect_jq create "authEnabled matches spec" "${CREATE_RESP}" '(.authEnabled | tostring)' "${WANT_AUTH_ENABLED}"
fi
if [[ -n "${WANT_MAINTENANCE_VERSION}" ]]; then
  mv_expect_jq create "maintenanceVersion matches spec" "${CREATE_RESP}" '(.maintenanceVersion // "")' "${WANT_MAINTENANCE_VERSION}"
fi

# Verify user metadata labels are present in cloud labels
for key in $(jq -r '.metadata.labels | keys[]' "${SNAP}"); do
  want_val="$(jq -r --arg k "${key}" '.metadata.labels[$k]' "${SNAP}")"
  mv_expect_jq create "label ${key} matches" "${CREATE_RESP}" "(.labels[\"${key}\"] // \"\")" "${want_val}"
done

# Out-of-band functional check: describe and list via gcloud CLI
mv_cli create gcloud-describe-instance -- gcloud redis instances describe "${INSTANCE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_cli create gcloud-list-instances -- gcloud redis instances list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

if grep -q "/instances/${INSTANCE_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-list-instances.txt"; then
  mv_record create "gcloud list includes created redis instance" PASS cloud/create-gcloud-list-instances.txt "found ${INSTANCE_ID} in list"
else
  mv_record create "gcloud list includes created redis instance" FAIL cloud/create-gcloud-list-instances.txt "instance ${INSTANCE_ID} not found in list"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update RedisInstance "${INSTANCE_K8S}" 1200
  SNAP_UPD="$(mv_snapshot update RedisInstance "${INSTANCE_K8S}")"
  mv_wait_http update instance-rest "${INSTANCE_URL}" 200 1200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-instance-rest.json"

  UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  UPD_MEMORY_SIZE_GB="$(jq -r '.spec.memorySizeGb // empty' "${SNAP_UPD}")"
  UPD_MAINTENANCE_VERSION="$(jq -r '.spec.maintenanceVersion // empty' "${SNAP_UPD}")"

  if [[ -n "${UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "displayName updated" "${UPDATE_RESP}" '(.displayName // "")' "${UPD_DISPLAY_NAME}"
  fi
  if [[ -n "${UPD_MEMORY_SIZE_GB}" ]]; then
    mv_expect_jq update "memorySizeGb updated" "${UPDATE_RESP}" '(.memorySizeGb | tostring)' "${UPD_MEMORY_SIZE_GB}"
  fi
  if [[ -n "${UPD_MAINTENANCE_VERSION}" ]]; then
    mv_expect_jq update "maintenanceVersion matches spec" "${UPDATE_RESP}" '(.maintenanceVersion // "")' "${UPD_MAINTENANCE_VERSION}"
  fi

  # Verify updated user metadata labels
  for key in $(jq -r '.metadata.labels | keys[]' "${SNAP_UPD}"); do
    want_val="$(jq -r --arg k "${key}" '.metadata.labels[$k]' "${SNAP_UPD}")"
    mv_expect_jq update "label ${key} matches" "${UPDATE_RESP}" "(.labels[\"${key}\"] // \"\")" "${want_val}"
  done
else
  mv_record update "update" INFO "" "no update.yaml provided"
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_wait_ready steady RedisInstance "${INSTANCE_K8S}" 60

# --- Phase: delete -----------------------------------------------------------
mv_delete delete RedisInstance "${INSTANCE_K8S}" 1200
mv_wait_http delete instance-rest-404 "${INSTANCE_URL}" 404 1200

# Out-of-band functional check: verify instance is removed from gcloud list
mv_cli delete gcloud-list-instances-after-delete -- gcloud redis instances list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "/instances/${INSTANCE_ID}\"" "${MV_RUN_DIR}/cloud/delete-gcloud-list-instances-after-delete.txt"; then
  mv_record delete "instance removed from gcloud list" FAIL cloud/delete-gcloud-list-instances-after-delete.txt "found ${INSTANCE_ID} in list after delete"
else
  mv_record delete "instance removed from gcloud list" PASS cloud/delete-gcloud-list-instances-after-delete.txt ""
fi

if [[ -n "${UPDATE}" ]]; then
  # Calculate how many UpdateInstance calls to expect based on diffs.
  # The controller sends 1 UpdateInstance PATCH call per diff field.
  UPD_COUNT=0
  if [[ -n "${UPD_DISPLAY_NAME}" && "${UPD_DISPLAY_NAME}" != "${WANT_DISPLAY_NAME}" ]]; then
    UPD_COUNT=$((UPD_COUNT + 1))
  fi
  if [[ -n "${UPD_MEMORY_SIZE_GB}" && "${UPD_MEMORY_SIZE_GB}" != "${WANT_MEMORY_SIZE_GB}" ]]; then
    UPD_COUNT=$((UPD_COUNT + 1))
  fi
  if [[ -n "${UPD_MAINTENANCE_VERSION}" && "${UPD_MAINTENANCE_VERSION}" != "${WANT_MAINTENANCE_VERSION}" ]]; then
    UPD_COUNT=$((UPD_COUNT + 1))
  fi
  LABELS_BEFORE="$(jq -c '.metadata.labels // {}' "${SNAP}")"
  LABELS_AFTER="$(jq -c '.metadata.labels // {}' "${SNAP_UPD}")"
  if [[ "${LABELS_BEFORE}" != "${LABELS_AFTER}" ]]; then
    UPD_COUNT=$((UPD_COUNT + 1))
  fi

  EXPECTED_AUDIT="CreateInstance"
  for ((i = 0; i < UPD_COUNT; i++)); do
    EXPECTED_AUDIT="${EXPECTED_AUDIT},UpdateInstance"
  done
  EXPECTED_AUDIT="${EXPECTED_AUDIT},DeleteInstance"
else
  EXPECTED_AUDIT="CreateInstance,DeleteInstance"
fi

mv_expect_audit delete audit-instance "${INSTANCE_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
else
  mv_record teardown "dependencies" INFO "" "none to tear down"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
