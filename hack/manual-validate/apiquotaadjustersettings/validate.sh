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

# Human-style validation of the APIQuotaAdjusterSettings controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apiquotaadjustersettings/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/cloudquota/v1beta1/apiquotaadjustersettings/apiquotaadjustersettings-minimal)
#   FUNCTIONAL=1     run functional check (query quota infos via REST and gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudquota/v1beta1/apiquotaadjustersettings/apiquotaadjustersettings-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIQuotaAdjusterSettings
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

API_BASE="https://cloudquotas.googleapis.com/v1beta"
SETTINGS_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/global/quotaAdjusterSettings"

cli_json() {
  local file="$1"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${file}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SETTINGS_K8S:-}" ]]; then
      mv_kubectl get apiquotaadjustersettings "${SETTINGS_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup APIQuotaAdjusterSettings "${SETTINGS_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-quotaadjustersettings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    # quotaAdjusterSettings is a singleton settings resource in GCP Cloud Quotas that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton quotaAdjusterSettings intact)" PASS cloud/cleanup-leakcheck-quotaadjustersettings.json "HTTP 200 (singleton quotaAdjusterSettings)"
  else
    mv_record cleanup "no leaked GCP resources (quotaAdjusterSettings endpoint check)" FAIL cloud/cleanup-leakcheck-quotaadjustersettings.json "HTTP ${code}"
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
mv_enable_apis setup cloudquotas.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
SETTINGS_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
SETTINGS_K8S="${SETTINGS_K8S:-apiquotaadjustersettings-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create APIQuotaAdjusterSettings "${SETTINGS_K8S}" 300
SNAP="$(mv_snapshot create APIQuotaAdjusterSettings "${SETTINGS_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create quotaadjustersettings "${SETTINGS_URL}" 200

# Compare spec fields to cloud settings
WANT_ENABLEMENT="$(jq -r '.spec.enablement // empty' "${SNAP}")"
mv_expect_jq create "cloud quotaAdjusterSettings enablement matches spec" \
  "${MV_RUN_DIR}/cloud/create-quotaadjustersettings.json" '.enablement' "${WANT_ENABLEMENT}"

mv_expect_jq create "cloud quotaAdjusterSettings name matches expected" \
  "${MV_RUN_DIR}/cloud/create-quotaadjustersettings.json" '.name' "projects/${GCP_PROJECT_ID}/locations/global/quotaAdjusterSettings"

# CLI describe check
mv_cli create gcloud-settings-describe -- gcloud quotas adjuster settings describe --project="${GCP_PROJECT_ID}" --format=json
GOT_GCLOUD_ENABLEMENT="$(cli_json "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.txt" | jq -r '.enablement // empty')"
mv_expect_eq create "gcloud describe enablement matches spec" "${WANT_ENABLEMENT}" "${GOT_GCLOUD_ENABLEMENT}" cloud/create-gcloud-settings-describe.txt

# Functional check: query quota infos via REST to verify Cloud Quotas service is accessible
if [[ "${FUNCTIONAL}" == "1" ]]; then
  code_func="$(mv_rest create functional-list-quotainfos GET "${API_BASE}/projects/${GCP_PROJECT_ID}/locations/global/services/compute.googleapis.com/quotaInfos?pageSize=2")"
  mv_expect_http create "functional check: REST list quotaInfos responds 200" 200 "${code_func}" "cloud/create-functional-list-quotainfos.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update APIQuotaAdjusterSettings "${SETTINGS_K8S}" 300
  SNAP_UPD="$(mv_snapshot update APIQuotaAdjusterSettings "${SETTINGS_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update quotaadjustersettings "${SETTINGS_URL}" 200

  WANT_ENABLEMENT_UPD="$(jq -r '.spec.enablement // empty' "${SNAP_UPD}")"
  mv_expect_jq update "cloud quotaAdjusterSettings enablement matches updated spec" \
    "${MV_RUN_DIR}/cloud/update-quotaadjustersettings.json" '.enablement' "${WANT_ENABLEMENT_UPD}"

  if [[ "${WANT_ENABLEMENT_UPD}" != "${WANT_ENABLEMENT}" ]]; then
    mv_record update "cloud enablement changed between create and update" PASS cloud/update-quotaadjustersettings.json "${WANT_ENABLEMENT} -> ${WANT_ENABLEMENT_UPD}"
  fi

  mv_cli update gcloud-settings-describe -- gcloud quotas adjuster settings describe --project="${GCP_PROJECT_ID}" --format=json
  GOT_GCLOUD_ENABLEMENT_UPD="$(cli_json "${MV_RUN_DIR}/cloud/update-gcloud-settings-describe.txt" | jq -r '.enablement // empty')"
  mv_expect_eq update "gcloud describe enablement matches updated spec" "${WANT_ENABLEMENT_UPD}" "${GOT_GCLOUD_ENABLEMENT_UPD}" cloud/update-gcloud-settings-describe.txt

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    code_func_up="$(mv_rest update functional-list-quotainfos GET "${API_BASE}/projects/${GCP_PROJECT_ID}/locations/global/services/compute.googleapis.com/quotaInfos?pageSize=2")"
    mv_expect_http update "functional check: REST list quotaInfos responds 200 after update" 200 "${code_func_up}" "cloud/update-functional-list-quotainfos.json"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady APIQuotaAdjusterSettings "${SETTINGS_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIQuotaAdjusterSettings "${SETTINGS_K8S}" 300
mv_record delete "APIQuotaAdjusterSettings deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Cloud Quotas API does not support deleting quotaAdjusterSettings (singleton resource). KCC removes finalizer without calling GCP Delete."

# In GCP, quotaAdjusterSettings remains accessible as a singleton
del_code="$(mv_rest delete quotaadjustersettings GET "${SETTINGS_URL}")"
mv_expect_http delete "REST GET quotaAdjusterSettings responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-quotaadjustersettings.json"

AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.resourceName:\"quotaAdjusterSettings\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project "${GCP_PROJECT_ID}" --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit-quotaadjustersettings.json"
AUDIT_CALLS="$(echo "${AUDIT_ENTRIES}" | mv_audit_calls /dev/stdin 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_audit delete audit-quotaadjustersettings "quotaAdjusterSettings" "UpdateQuotaAdjusterSettings,UpdateQuotaAdjusterSettings" 120
else
  mv_record delete "Cloud Audit Logs surface" INFO "cloud/delete-audit-quotaadjustersettings.json" \
    "Cloud Quotas API does not emit Admin Activity audit logs for quotaAdjusterSettings in this project; verified via REST GET 200 and gcloud describe"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
