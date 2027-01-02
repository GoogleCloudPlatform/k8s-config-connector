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

# Human-style validation of the SecurityCenterManagementEventThreatDetectionCustomModule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/securitycentermanagementeventthreatdetectioncustommodule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the securitycentermanagementeventthreatdetectioncustommodule-maximal test fixture)
#   FUNCTIONAL=1     run functional checks (ETD custom config validation via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/securitycentermanagement/v1alpha1/securitycentermanagementeventthreatdetectioncustommodule/securitycentermanagementeventthreatdetectioncustommodule-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

# Discover TEST_ORG_ID from project parent if not set.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID is required for SecurityCenterManagementEventThreatDetectionCustomModule; set it or run with an org-parented project"

mv_init SecurityCenterManagementEventThreatDetectionCustomModule
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests. Strip redundant quotes around TEST_ORG_ID in YAML strings.
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
fi

# Resource identifiers derived from fixture
MODULE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
PARENT_ORG="organizations/${TEST_ORG_ID}"
LOCATION="global"
BASE_URL="https://securitycentermanagement.googleapis.com/v1/${PARENT_ORG}/locations/${LOCATION}/eventThreatDetectionCustomModules"

MODULE_ID=""
MODULE_URL=""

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
    if [[ -n "${MODULE_K8S:-}" ]]; then
      mv_kubectl get securitycentermanagementeventthreatdetectioncustommodule "${MODULE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}" 300
    fi
  fi

  if [[ -n "${MODULE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-module GET "${MODULE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (module gone)" PASS cloud/cleanup-leakcheck-module.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (module gone)" FAIL cloud/cleanup-leakcheck-module.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${MODULE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (module gone)" FAIL cloud/cleanup-leakcheck-module.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${MODULE_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (module never created)" PASS "" "MODULE_URL unset"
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
mv_enable_apis setup securitycentermanagement.googleapis.com securitycenter.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for SecurityCenterManagementEventThreatDetectionCustomModule"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}" 300
SNAP="$(mv_snapshot create SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
WANT_ENABLEMENT="$(jq -r '.spec.enablementState // empty' "${SNAP}")"
WANT_SEVERITY="$(jq -r '.spec.config.metadata.severity // empty' "${SNAP}")"
WANT_CONFIG_DESC="$(jq -r '.spec.config.metadata.description // empty' "${SNAP}")"
WANT_IPS="$(jq -r '[.spec.config.ips[]?] | sort | join(",")' "${SNAP}")"

STATUS_MODULE_ID="${STATUS_REF##*/}"

# Find the server-generated module out-of-band via ListEventThreatDetectionCustomModules
CLOUD_NAME=""
start=$(date +%s)
while :; do
  mv_rest create list-modules GET "${BASE_URL}" >/dev/null
  if [[ -n "${STATUS_MODULE_ID}" ]]; then
    CLOUD_NAME="$(jq -r --arg id "${STATUS_MODULE_ID}" '[.eventThreatDetectionCustomModules[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-modules.json")"
  fi
  if [[ -z "${CLOUD_NAME}" && -n "${WANT_DISPLAY_NAME}" ]]; then
    CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.eventThreatDetectionCustomModules[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-modules.json")"
  fi
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListEventThreatDetectionCustomModules contains module matching resource" PASS cloud/create-list-modules.json "${CLOUD_NAME}"
  MODULE_ID="${CLOUD_NAME##*/}"
else
  mv_record create "ListEventThreatDetectionCustomModules contains module matching resource" FAIL cloud/create-list-modules.json "not found in ${BASE_URL}"
  MODULE_ID="${STATUS_MODULE_ID}"
fi

MODULE_URL="${BASE_URL}/${MODULE_ID}"

mv_wait_http create module "${MODULE_URL}" 200

EXPECTED_EXTERNAL_REF="organizations/${TEST_ORG_ID}/locations/global/eventThreatDetectionCustomModules/${MODULE_ID}"
mv_expect_jq create "status.externalRef matches canonical resource name" "${SNAP}" '.status.externalRef' "${EXPECTED_EXTERNAL_REF}"

# Verify every spec field against out-of-band REST cloud response
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.displayName' "${WANT_DISPLAY_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.description' "${WANT_DESCRIPTION}"
fi
mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.type' "${WANT_TYPE}"

GOT_ENABLEMENT="$(jq -r '.enablementState // empty' "${MV_RUN_DIR}/cloud/create-module.json")"
if [[ "${WANT_ENABLEMENT}" == "ENABLED" && ("${GOT_ENABLEMENT}" == "ENABLED" || "${GOT_ENABLEMENT}" == "1") ]]; then
  mv_record create "cloud enablementState matches spec (ENABLED)" PASS cloud/create-module.json "${GOT_ENABLEMENT}"
elif [[ "${WANT_ENABLEMENT}" == "DISABLED" && ("${GOT_ENABLEMENT}" == "DISABLED" || "${GOT_ENABLEMENT}" == "2") ]]; then
  mv_record create "cloud enablementState matches spec (DISABLED)" PASS cloud/create-module.json "${GOT_ENABLEMENT}"
elif [[ -n "${WANT_ENABLEMENT}" ]]; then
  mv_expect_jq create "cloud enablementState matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.enablementState' "${WANT_ENABLEMENT}"
fi

if [[ -n "${WANT_SEVERITY}" ]]; then
  mv_expect_jq create "cloud config severity matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.config.metadata.severity' "${WANT_SEVERITY}"
fi
if [[ -n "${WANT_CONFIG_DESC}" ]]; then
  mv_expect_jq create "cloud config description matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.config.metadata.description' "${WANT_CONFIG_DESC}"
fi
if [[ -n "${WANT_IPS}" ]]; then
  mv_expect_eq create "cloud config ips match spec" "${WANT_IPS}" "$(jq -r '[.config.ips[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-module.json")" "cloud/create-module.json"
fi

# Verify parent organization matching organizationRef
IS_ORG_PARENT="$(jq -r --arg o "${TEST_ORG_ID}" '((.name | test("^organizations/" + $o + "/locations/global/eventThreatDetectionCustomModules/")) | tostring)' "${MV_RUN_DIR}/cloud/create-module.json")"
mv_expect_eq create "cloud module parent matches organizationRef" "true" "${IS_ORG_PARENT}" "cloud/create-module.json"

# Out-of-band CLI describe
mv_cli create gcloud-scc-describe -- gcloud scc manage custom-modules etd describe "${MODULE_ID}" --organization="${TEST_ORG_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.json"
mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CONFIG_JSON="${MV_RUN_DIR}/cloud/create-module-config.json"
  jq '.config' "${MV_RUN_DIR}/cloud/create-module.json" >"${CONFIG_JSON}"
  mv_cli create gcloud-etd-validate -- gcloud scc manage custom-modules etd validate \
    --organization="${TEST_ORG_ID}" \
    --module-type="${WANT_TYPE}" \
    --custom-config-file="${CONFIG_JSON}" \
    --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-etd-validate.txt" "${MV_RUN_DIR}/cloud/create-gcloud-etd-validate.json"
  if grep -qi 'error\|invalid' "${MV_RUN_DIR}/cloud/create-gcloud-etd-validate.txt"; then
    mv_record create "functional check (etd validate custom config)" FAIL cloud/create-gcloud-etd-validate.json "validation failed"
  else
    mv_record create "functional check (etd validate custom config)" PASS cloud/create-gcloud-etd-validate.json "valid configuration"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}" 300
  SNAP="$(mv_snapshot update SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef is populated on update (validating PR #20225)
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
  mv_expect_jq update "status.externalRef populated and unchanged on update" "${SNAP}" '.status.externalRef' "${EXPECTED_EXTERNAL_REF}"

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  WANT_UPDATED_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_ENABLEMENT="$(jq -r '.spec.enablementState // empty' "${SNAP}")"
  WANT_UPDATED_SEVERITY="$(jq -r '.spec.config.metadata.severity // empty' "${SNAP}")"
  WANT_UPDATED_CONFIG_DESC="$(jq -r '.spec.config.metadata.description // empty' "${SNAP}")"
  WANT_UPDATED_IPS="$(jq -r '[.spec.config.ips[]?] | sort | join(",")' "${SNAP}")"

  mv_wait_http update module "${MODULE_URL}" 200
  mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  if [[ -n "${WANT_UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.description' "${WANT_UPDATED_DESCRIPTION}"
  fi

  GOT_UPDATED_ENABLEMENT="$(jq -r '.enablementState // empty' "${MV_RUN_DIR}/cloud/update-module.json")"
  if [[ "${WANT_UPDATED_ENABLEMENT}" == "ENABLED" && ("${GOT_UPDATED_ENABLEMENT}" == "ENABLED" || "${GOT_UPDATED_ENABLEMENT}" == "1") ]]; then
    mv_record update "cloud enablementState updated to new spec (ENABLED)" PASS cloud/update-module.json "${GOT_UPDATED_ENABLEMENT}"
  elif [[ "${WANT_UPDATED_ENABLEMENT}" == "DISABLED" && ("${GOT_UPDATED_ENABLEMENT}" == "DISABLED" || "${GOT_UPDATED_ENABLEMENT}" == "2") ]]; then
    mv_record update "cloud enablementState updated to new spec (DISABLED)" PASS cloud/update-module.json "${GOT_UPDATED_ENABLEMENT}"
  elif [[ -n "${WANT_UPDATED_ENABLEMENT}" ]]; then
    mv_expect_jq update "cloud enablementState updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.enablementState' "${WANT_UPDATED_ENABLEMENT}"
  fi

  if [[ -n "${WANT_UPDATED_SEVERITY}" ]]; then
    mv_expect_jq update "cloud config severity updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.config.metadata.severity' "${WANT_UPDATED_SEVERITY}"
  fi
  if [[ -n "${WANT_UPDATED_CONFIG_DESC}" ]]; then
    mv_expect_jq update "cloud config description updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.config.metadata.description' "${WANT_UPDATED_CONFIG_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_IPS}" ]]; then
    mv_expect_eq update "cloud config ips updated to new spec" "${WANT_UPDATED_IPS}" "$(jq -r '[.config.ips[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-module.json")" "cloud/update-module.json"
  fi

  # Verify unchanged fields
  mv_expect_jq update "cloud type unchanged" "${MV_RUN_DIR}/cloud/update-module.json" '.type' "${WANT_TYPE}"

  UPDATE_MODULE_ID="$(jq -r '.name' "${MV_RUN_DIR}/cloud/update-module.json" | awk -F'/' '{print $NF}')"
  mv_expect_eq update "module ID unchanged after update (in-place update)" "${MODULE_ID}" "${UPDATE_MODULE_ID}" "cloud/update-module.json"

  # Out-of-band CLI describe in update
  mv_cli update gcloud-scc-describe -- gcloud scc manage custom-modules etd describe "${MODULE_ID}" --organization="${TEST_ORG_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-scc-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-scc-describe.json"
  mv_expect_jq update "gcloud describe displayName matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-scc-describe.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    UPDATED_CONFIG_JSON="${MV_RUN_DIR}/cloud/update-module-config.json"
    jq '.config' "${MV_RUN_DIR}/cloud/update-module.json" >"${UPDATED_CONFIG_JSON}"
    mv_cli update gcloud-etd-validate -- gcloud scc manage custom-modules etd validate \
      --organization="${TEST_ORG_ID}" \
      --module-type="${WANT_TYPE}" \
      --custom-config-file="${UPDATED_CONFIG_JSON}" \
      --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-etd-validate.txt" "${MV_RUN_DIR}/cloud/update-gcloud-etd-validate.json"
    if grep -qi 'error\|invalid' "${MV_RUN_DIR}/cloud/update-gcloud-etd-validate.txt"; then
      mv_record update "functional check (etd validate updated config)" FAIL cloud/update-gcloud-etd-validate.json "validation failed"
    else
      mv_record update "functional check (etd validate updated config)" PASS cloud/update-gcloud-etd-validate.json "valid configuration"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
mv_expect_jq steady "status.externalRef persists in steady state" "${SNAP}" '.status.externalRef' "${EXPECTED_EXTERNAL_REF}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecurityCenterManagementEventThreatDetectionCustomModule "${MODULE_K8S}" 300
mv_wait_http delete module-gone "${MODULE_URL}" 404

# Out-of-band verification via gcloud that module is gone from list
mv_cli delete gcloud-list-after-delete -- gcloud scc manage custom-modules etd list --organization="${TEST_ORG_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
if jq -e --arg id "${MODULE_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json" >/dev/null 2>&1; then
  mv_record delete "gcloud list verifies module is deleted" PASS cloud/delete-gcloud-list-after-delete.json "module ${MODULE_ID} not found in list"
else
  mv_record delete "gcloud list verifies module is deleted" FAIL cloud/delete-gcloud-list-after-delete.json "module ${MODULE_ID} still found in list"
fi

# Activity audit logs for organization-scoped resources reside in the organization log bucket,
# which may not be visible in project-scoped audit logs when using project credentials.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${MODULE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on module" "CreateEventThreatDetectionCustomModule,UpdateEventThreatDetectionCustomModule,DeleteEventThreatDetectionCustomModule" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "audit log write calls on module" INFO "cloud/delete-audit.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown "${DEPS}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
