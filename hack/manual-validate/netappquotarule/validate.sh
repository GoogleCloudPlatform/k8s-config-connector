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

# Human-style validation of the NetappQuotaRule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/netappquotarule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the netappquotarule-maximal test fixture)
#   FUNCTIONAL=0     skip gcloud list and functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/netapp/v1alpha1/netappquotarule/netappquotarule-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetappQuotaRule
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Names derived from the fixture (resourceIDs) so out-of-band checks never ask KCC.
POOL_K8S="netappquotarule-dep-pool-${MV_UNIQUE_ID}"
POOL_ID="netappquotarule-dep-pool-${MV_UNIQUE_ID}"
VOLUME_K8S="netappquotarule-dep-vol-${MV_UNIQUE_ID}"
VOLUME_ID="netappquotarule-dep-vol-${MV_UNIQUE_ID}"
QUOTA_RULE_K8S="netappquotarule-${MV_UNIQUE_ID}"
QUOTA_RULE_ID="netappquotarule-${MV_UNIQUE_ID}"
LOCATION="us-central1"

NETAPP_API="https://netapp.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
POOL_URL="${NETAPP_API}/storagePools/${POOL_ID}"
VOLUME_URL="${NETAPP_API}/volumes/${VOLUME_ID}"
QUOTA_RULE_URL="${VOLUME_URL}/quotaRules/${QUOTA_RULE_ID}"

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
    mv_kubectl get netappquotarule "${QUOTA_RULE_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetappQuotaRule "${QUOTA_RULE_K8S}" 600
    mv_kubectl get netappvolume "${VOLUME_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetAppVolume "${VOLUME_K8S}" 600
    mv_kubectl get netappstoragepool "${POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup NetAppStoragePool "${POOL_K8S}" 600
  fi
  local code
  code="$(mv_rest cleanup leakcheck-quota-rule GET "${QUOTA_RULE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (quota rule gone)" PASS cloud/cleanup-leakcheck-quota-rule.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (quota rule gone)" FAIL cloud/cleanup-leakcheck-quota-rule.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp volumes quota-rules describe ${QUOTA_RULE_ID} --volume=${VOLUME_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (quota rule gone)" FAIL cloud/cleanup-leakcheck-quota-rule.json \
      "HTTP ${code}; clean up manually: gcloud netapp volumes quota-rules delete ${QUOTA_RULE_ID} --volume=${VOLUME_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-volume GET "${VOLUME_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (volume gone)" PASS cloud/cleanup-leakcheck-volume.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (volume gone)" FAIL cloud/cleanup-leakcheck-volume.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp volumes describe ${VOLUME_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (volume gone)" FAIL cloud/cleanup-leakcheck-volume.json \
      "HTTP ${code}; clean up manually: gcloud netapp volumes delete ${VOLUME_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --force --quiet"
  fi

  code="$(mv_rest cleanup leakcheck-pool GET "${POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (storage pool gone)" PASS cloud/cleanup-leakcheck-pool.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (storage pool gone)" FAIL cloud/cleanup-leakcheck-pool.json \
      "could not verify (HTTP ${code}); check manually: gcloud netapp storage-pools describe ${POOL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (storage pool gone)" FAIL cloud/cleanup-leakcheck-pool.json \
      "HTTP ${code}; clean up manually: gcloud netapp storage-pools delete ${POOL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
  mv_wait_ready deps NetAppStoragePool "${POOL_K8S}" 600
  mv_wait_http deps pool "${POOL_URL}" 200
  mv_expect_jq deps "pool capacityGib is 2048" "${MV_RUN_DIR}/cloud/deps-pool.json" '.capacityGib' "2048"
  mv_expect_jq deps "pool serviceLevel is STANDARD" "${MV_RUN_DIR}/cloud/deps-pool.json" '.serviceLevel' "STANDARD"
  mv_expect_jq deps "pool state is READY" "${MV_RUN_DIR}/cloud/deps-pool.json" '.state' "READY"

  mv_wait_ready deps NetAppVolume "${VOLUME_K8S}" 600
  mv_wait_http deps volume "${VOLUME_URL}" 200
  mv_expect_jq deps "volume capacityGib is 100" "${MV_RUN_DIR}/cloud/deps-volume.json" '.capacityGib' "100"
  mv_expect_jq deps "volume shareName matches spec" "${MV_RUN_DIR}/cloud/deps-volume.json" '.shareName' "share${MV_UNIQUE_ID}"
  mv_expect_jq deps "volume state is READY" "${MV_RUN_DIR}/cloud/deps-volume.json" '.state' "READY"
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE}"
mv_wait_ready create NetappQuotaRule "${QUOTA_RULE_K8S}" 600
SNAP="$(mv_snapshot create NetappQuotaRule "${QUOTA_RULE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_PARENT_REF="$(jq -r '.spec.parentRef.name // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type' "${SNAP}")"
WANT_TARGET="$(jq -r '.spec.target' "${SNAP}")"
WANT_DISK_LIMIT="$(jq -r '.spec.diskLimitMIB | tostring' "${SNAP}")"
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABEL_ENV="$(jq -r '.spec.labels["env"] // empty' "${SNAP}")"

mv_wait_http create quota-rule "${QUOTA_RULE_URL}" 200
mv_expect_jq create "cloud quota-rule parent volume matches spec parentRef" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '(.name | split("/volumes/")[1] | split("/")[0])' "${WANT_PARENT_REF}"
mv_expect_jq create "cloud diskLimitMib matches spec" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '.diskLimitMib | tostring' "${WANT_DISK_LIMIT}"
mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '.type' "${WANT_TYPE}"
mv_expect_jq create "cloud target matches spec" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '.target' "${WANT_TARGET}"
mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '.description' "${WANT_DESC}"
mv_expect_jq create "cloud label env matches spec" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '.labels["env"]' "${WANT_LABEL_ENV}"
mv_expect_jq create "cloud state is READY" "${MV_RUN_DIR}/cloud/create-quota-rule.json" '.state' "READY"

# Confirm removed fields are not present in spec
mv_expect_jq create "spec does not set removed location" "${SNAP}" '.spec.location // "<none>"' "<none>"
mv_expect_jq create "spec does not set removed projectRef" "${SNAP}" '.spec.projectRef // "<none>"' "<none>"

# gcloud describe out-of-band verification
mv_cli create gcloud-describe -- gcloud netapp volumes quota-rules describe "${QUOTA_RULE_ID}" \
  --volume="${VOLUME_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe diskLimitMib matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.diskLimitMib | tostring' "${WANT_DISK_LIMIT}"
mv_expect_jq create "gcloud describe type matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.type' "${WANT_TYPE}"
mv_expect_jq create "gcloud describe target matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.target' "${WANT_TARGET}"
mv_expect_jq create "gcloud describe state is READY" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "READY"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list confirms quota rule is discoverable under the volume
  mv_cli create gcloud-list -- gcloud netapp volumes quota-rules list \
    --volume="${VOLUME_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg id "${QUOTA_RULE_ID}" 'map(select((.name | split("/") | last) == $id)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "functional check: quota-rule listed under volume" PASS cloud/create-gcloud-list.json "found ${QUOTA_RULE_ID} in list"
  else
    mv_record create "functional check: quota-rule listed under volume" FAIL cloud/create-gcloud-list.json "quota-rule not found in list"
  fi

  STATE_DETAILS="$(jq -r '.stateDetails // "<none>"' "${MV_RUN_DIR}/cloud/create-quota-rule.json")"
  mv_record create "functional check: quota-rule state details recorded" INFO cloud/create-quota-rule.json "stateDetails=${STATE_DETAILS}"
fi

# --- Phase: update -----------------------------------------------------------
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update NetappQuotaRule "${QUOTA_RULE_K8S}" 600
SNAP="$(mv_snapshot update NetappQuotaRule "${QUOTA_RULE_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_DISK_LIMIT_UPDATED="$(jq -r '.spec.diskLimitMIB | tostring' "${SNAP}")"
WANT_DESC_UPDATED="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABEL_ENV_UPDATED="$(jq -r '.spec.labels["env"] // empty' "${SNAP}")"

mv_wait_http update quota-rule "${QUOTA_RULE_URL}" 200
mv_expect_jq update "cloud diskLimitMib updated to new spec" "${MV_RUN_DIR}/cloud/update-quota-rule.json" '.diskLimitMib | tostring' "${WANT_DISK_LIMIT_UPDATED}"
mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-quota-rule.json" '.description' "${WANT_DESC_UPDATED}"
mv_expect_jq update "cloud label env updated to new spec" "${MV_RUN_DIR}/cloud/update-quota-rule.json" '.labels["env"]' "${WANT_LABEL_ENV_UPDATED}"

# Verify unchanged fields remain intact
mv_expect_jq update "cloud type preserved" "${MV_RUN_DIR}/cloud/update-quota-rule.json" '.type' "${WANT_TYPE}"
mv_expect_jq update "cloud target preserved" "${MV_RUN_DIR}/cloud/update-quota-rule.json" '.target' "${WANT_TARGET}"
mv_expect_jq update "cloud parent volume preserved" "${MV_RUN_DIR}/cloud/update-quota-rule.json" '(.name | split("/volumes/")[1] | split("/")[0])' "${WANT_PARENT_REF}"

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-quota-rule.json")"
UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-quota-rule.json")"
mv_expect_eq update "createTime preserved across update (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-quota-rule.json

mv_cli update gcloud-describe -- gcloud netapp volumes quota-rules describe "${QUOTA_RULE_ID}" \
  --volume="${VOLUME_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
mv_expect_jq update "gcloud describe diskLimitMib updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.diskLimitMib | tostring' "${WANT_DISK_LIMIT_UPDATED}"
mv_expect_jq update "gcloud describe description updated" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description' "${WANT_DESC_UPDATED}"

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady NetappQuotaRule "${QUOTA_RULE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetappQuotaRule "${QUOTA_RULE_K8S}" 600
mv_wait_http delete quota-rule-gone "${QUOTA_RULE_URL}" 404

# Audit logs check: verify CreateQuotaRule and UpdateQuotaRule calls in Cloud Audit Logs
CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"netapp.googleapis.com\" AND protoPayload.methodName=\"google.cloud.netapp.v1.NetApp.CreateQuotaRule\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateQuotaRule" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 15
done
mv_expect_eq delete "audit log CreateQuotaRule called" "CreateQuotaRule" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

UPDATE_AUDIT_OUT="cloud/delete-audit-update.json"
FILTER_UPDATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"netapp.googleapis.com\" AND protoPayload.methodName=\"google.cloud.netapp.v1.NetApp.UpdateQuotaRule\" AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_UPDATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${UPDATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${UPDATE_AUDIT_OUT}"
  GOT_UPDATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${UPDATE_AUDIT_OUT}")"
  [[ "${GOT_UPDATE}" == "UpdateQuotaRule" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 15
done
mv_expect_eq delete "audit log UpdateQuotaRule called" "UpdateQuotaRule" "${GOT_UPDATE}" "${UPDATE_AUDIT_OUT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud netapp volumes quota-rules list \
    --volume="${VOLUME_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg id "${QUOTA_RULE_ID}" 'map(select((.name | split("/") | last) == $id)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "functional check: quota-rule no longer listed under volume" PASS cloud/delete-gcloud-list.json "quota-rule confirmed absent"
  else
    mv_record delete "functional check: quota-rule no longer listed under volume" FAIL cloud/delete-gcloud-list.json "quota-rule still in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  mv_delete teardown NetAppVolume "${VOLUME_K8S}" 600
  mv_wait_http teardown volume-gone "${VOLUME_URL}" 404
  mv_delete teardown NetAppStoragePool "${POOL_K8S}" 600
  mv_wait_http teardown pool-gone "${POOL_URL}" 404
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
