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

# Human-style validation of the AppEngineServiceSplitTraffic controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/appengineservicesplittraffic/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the appengineservicesplittrafficbasic test fixture)
#   FUNCTIONAL=1     run functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/appengine/v1alpha1/appengineservicesplittraffic/appengineservicesplittrafficbasic}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AppEngineServiceSplitTraffic
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

TRAFFIC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
TRAFFIC_K8S="${TRAFFIC_K8S:-appengineservicesplittraffic-${MV_UNIQUE_ID}}"

SERVICE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
SERVICE_ID="${SERVICE_ID:-default}"

SERVICE_URL="https://appengine.googleapis.com/v1/apps/${GCP_PROJECT_ID}/services/${SERVICE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${TRAFFIC_K8S:-}" ]]; then
      mv_kubectl get appengineservicesplittraffic "${TRAFFIC_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup AppEngineServiceSplitTraffic "${TRAFFIC_K8S}" 300
    fi
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-service GET "${SERVICE_URL}")"
  if [[ "${code}" == "200" ]]; then
    # Traffic split is an attribute of the App Engine service; it cannot be deleted in GCP.
    # The parent App Engine service remains intact and serving.
    mv_record cleanup "no leaked GCP resources (parent service intact)" PASS cloud/cleanup-leakcheck-service.json "HTTP 200 (service intact)"
  else
    mv_record cleanup "no leaked GCP resources (service endpoint check)" FAIL cloud/cleanup-leakcheck-service.json "HTTP ${code}"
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
mv_enable_apis setup appengine.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
# Check that the parent App Engine service exists (prerequisite dependency for split traffic)
INIT_CODE="$(mv_rest deps parent-service GET "${SERVICE_URL}")"
mv_expect_http deps "REST GET parent service returns 200" 200 "${INIT_CODE}" "cloud/deps-parent-service.json"

if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required (pre-existing App Engine service)"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AppEngineServiceSplitTraffic "${TRAFFIC_K8S}" 300
SNAP="$(mv_snapshot create AppEngineServiceSplitTraffic "${TRAFFIC_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Determine whether create required an in-place update call in GCP
INIT_V1="$(jq -r '.split.allocations.v1 // empty' "${MV_RUN_DIR}/cloud/deps-parent-service.json" 2>/dev/null || true)"
CREATE_V1="$(jq -r '.spec.split.allocations.v1 // empty' "${SNAP}" 2>/dev/null || true)"
CREATE_DIFF=0
if [[ -n "${INIT_V1}" && -n "${CREATE_V1}" ]]; then
  if awk -v a="${INIT_V1}" -v b="${CREATE_V1}" 'BEGIN {exit (a != b) ? 0 : 1}'; then
    CREATE_DIFF=1
  fi
fi

mv_wait_http create service "${SERVICE_URL}" 200

# Verify cloud resource name
WANT_NAME="apps/${GCP_PROJECT_ID}/services/${SERVICE_ID}"
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-service.json" '.name' "${WANT_NAME}"

# Compare spec fields against cloud response
WANT_SHARD="$(jq -r '.spec.split.shardBy // empty' "${SNAP}")"
if [[ -n "${WANT_SHARD}" ]]; then
  mv_expect_jq create "cloud split.shardBy matches spec" "${MV_RUN_DIR}/cloud/create-service.json" '.split.shardBy' "${WANT_SHARD}"
fi

# Compare split allocations (spec has strings "0.5", GCP response has numbers 0.5)
for ver in $(jq -r '.spec.split.allocations | keys[]' "${SNAP}"); do
  WANT_ALLOC="$(jq -r ".spec.split.allocations[\"${ver}\"] | tonumber" "${SNAP}")"
  GOT_ALLOC="$(jq -r ".split.allocations[\"${ver}\"] // empty" "${MV_RUN_DIR}/cloud/create-service.json")"
  mv_expect_eq create "cloud split allocation for ${ver} matches spec" "${WANT_ALLOC}" "${GOT_ALLOC}" "cloud/create-service.json"
done

# Out-of-band gcloud describe
mv_cli create gcloud-describe-service -- gcloud app services describe "${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/create-gcloud-describe-service.txt" >"${MV_RUN_DIR}/cloud/create-gcloud-describe-service.json"
mv_expect_jq create "gcloud describe split.shardBy matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe-service.json" '.split.shardBy' "${WANT_SHARD}"
for ver in $(jq -r '.spec.split.allocations | keys[]' "${SNAP}"); do
  WANT_ALLOC="$(jq -r ".spec.split.allocations[\"${ver}\"] | tonumber" "${SNAP}")"
  GOT_ALLOC="$(jq -r ".split.allocations[\"${ver}\"] // empty" "${MV_RUN_DIR}/cloud/create-gcloud-describe-service.json")"
  mv_expect_eq create "gcloud describe split allocation for ${ver} matches spec" "${WANT_ALLOC}" "${GOT_ALLOC}" "cloud/create-gcloud-describe-service.json"
done

# Functional check: query App Engine service default hostname to verify traffic is being served
if [[ "${FUNCTIONAL}" == "1" ]]; then
  APP_HOSTNAME="$(gcloud app describe --project="${GCP_PROJECT_ID}" --format='value(defaultHostname)' 2>/dev/null || true)"
  APP_HOSTNAME="${APP_HOSTNAME:-${GCP_PROJECT_ID}.uc.r.appspot.com}"
  FUNC_OUT="cloud/create-functional-curl.txt"
  FUNC_CODE="$(curl -sS -o "${MV_RUN_DIR}/${FUNC_OUT}" -w '%{http_code}' "https://${APP_HOSTNAME}/" || echo "000")"
  if [[ "${FUNC_CODE}" == "200" ]]; then
    mv_record create "functional check: App Engine service serving traffic" PASS "${FUNC_OUT}" "HTTP 200: $(head -c 100 "${MV_RUN_DIR}/${FUNC_OUT}")"
  else
    mv_record create "functional check: App Engine service serving traffic" FAIL "${FUNC_OUT}" "HTTP ${FUNC_CODE}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AppEngineServiceSplitTraffic "${TRAFFIC_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AppEngineServiceSplitTraffic "${TRAFFIC_K8S}")"
  mv_expect_jq update "still Ready, observedGeneration == generation" "${SNAP_UPD}" \
    '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update service "${SERVICE_URL}" 200

  # Check updated allocations
  for ver in $(jq -r '.spec.split.allocations | keys[]' "${SNAP_UPD}"); do
    WANT_ALLOC="$(jq -r ".spec.split.allocations[\"${ver}\"] | tonumber" "${SNAP_UPD}")"
    GOT_ALLOC="$(jq -r ".split.allocations[\"${ver}\"] // empty" "${MV_RUN_DIR}/cloud/update-service.json")"
    mv_expect_eq update "cloud split allocation for ${ver} updated to match new spec" "${WANT_ALLOC}" "${GOT_ALLOC}" "cloud/update-service.json"
  done

  # Out-of-band gcloud describe after update
  mv_cli update gcloud-describe-service -- gcloud app services describe "${SERVICE_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/update-gcloud-describe-service.txt" >"${MV_RUN_DIR}/cloud/update-gcloud-describe-service.json"
  for ver in $(jq -r '.spec.split.allocations | keys[]' "${SNAP_UPD}"); do
    WANT_ALLOC="$(jq -r ".spec.split.allocations[\"${ver}\"] | tonumber" "${SNAP_UPD}")"
    GOT_ALLOC="$(jq -r ".split.allocations[\"${ver}\"] // empty" "${MV_RUN_DIR}/cloud/update-gcloud-describe-service.json")"
    mv_expect_eq update "gcloud describe split allocation for ${ver} matches updated spec" "${WANT_ALLOC}" "${GOT_ALLOC}" "cloud/update-gcloud-describe-service.json"
  done

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    FUNC_UPD_OUT="cloud/update-functional-curl.txt"
    FUNC_UPD_CODE="$(curl -sS -o "${MV_RUN_DIR}/${FUNC_UPD_OUT}" -w '%{http_code}' "https://${APP_HOSTNAME}/" || echo "000")"
    if [[ "${FUNC_UPD_CODE}" == "200" ]]; then
      mv_record update "functional check: App Engine service serving traffic after update" PASS "${FUNC_UPD_OUT}" "HTTP 200: $(head -c 100 "${MV_RUN_DIR}/${FUNC_UPD_OUT}")"
    else
      mv_record update "functional check: App Engine service serving traffic after update" FAIL "${FUNC_UPD_OUT}" "HTTP ${FUNC_UPD_CODE}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AppEngineServiceSplitTraffic "${TRAFFIC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AppEngineServiceSplitTraffic "${TRAFFIC_K8S}" 300
mv_record delete "AppEngineServiceSplitTraffic deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP App Engine does not support deleting split traffic (it is a property of the service). KCC removes finalizer without calling GCP Delete."

del_code="$(mv_rest delete service GET "${SERVICE_URL}")"
mv_expect_http delete "REST GET service responds 200 after K8s delete (service intact)" 200 "${del_code}" "cloud/delete-service.json"

# Cloud Audit Logs check:
# Verify UpdateService write calls on the service (excluding child version resources)
EXPECTED_AUDIT=""
if [[ "${CREATE_DIFF}" == "1" && -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateService,UpdateService"
elif [[ "${CREATE_DIFF}" == "1" || -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateService"
fi

if [[ -n "${EXPECTED_AUDIT}" ]]; then
  mv_expect_audit delete audit-service "services/${SERVICE_ID}\" AND NOT protoPayload.resourceName:\"versions\" AND protoPayload.resourceName:\"services/${SERVICE_ID}" "${EXPECTED_AUDIT}" 180
else
  mv_record delete "audit-service" INFO "" "no write calls expected"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
