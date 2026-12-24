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

# Human-style validation of the SecurityCenterManagementSecurityHealthAnalyticsCustomModule controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/securitycentermanagementsecurityhealthanalyticscustommodule/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: maximal test fixture)
#   TEST_ORG_ID      GCP organization ID (defaults to discovering via gcloud organizations list)
#   FUNCTIONAL=0     skip the functional checks (SHA custom config simulation via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/securitycentermanagement/v1alpha1/securitycentermanagementsecurityhealthanalyticscustommodule/securitycentermanagementsecurityhealthanalyticscustommodule-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

# Auto-discover TEST_ORG_ID if not already set in environment
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud organizations list --format='value(ID)' 2>/dev/null | head -1 || true)"
fi
export TEST_ORG_ID
if [[ -z "${TEST_ORG_ID}" ]]; then
  mv_die "TEST_ORG_ID is not set and no GCP organization was discoverable via gcloud organizations list"
fi

mv_init SecurityCenterManagementSecurityHealthAnalyticsCustomModule
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifest and adjust any organizations/${TEST_ORG_ID} substitutions.
# Note: lib.sh quotes ${TEST_ORG_ID}, turning organizations/${TEST_ORG_ID} into organizations/"${TEST_ORG_ID}".
# We strip unwanted quotes here so shared harness lib.sh does not need modification.
render_manifest() {
  local src="$1" name="$2"
  local rendered
  rendered="$(mv_render "${src}" "${name}")"
  sed -e "s|organizations/\"${TEST_ORG_ID}\"|organizations/${TEST_ORG_ID}|g" "${rendered}" >"${rendered}.tmp" && mv "${rendered}.tmp" "${rendered}"
  echo "${rendered}"
}

# Pre-render manifests
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
MODULE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
PARENT_ORG="organizations/${TEST_ORG_ID}"
LIST_URL="https://securitycentermanagement.googleapis.com/v1/${PARENT_ORG}/locations/global/securityHealthAnalyticsCustomModules"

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
      mv_kubectl get securitycentermanagementsecurityhealthanalyticscustommodule "${MODULE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}" 300
    fi
  fi

  if [[ -n "${MODULE_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-module GET "${MODULE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (custom module gone)" PASS cloud/cleanup-leakcheck-module.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (custom module gone)" FAIL cloud/cleanup-leakcheck-module.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${MODULE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (custom module gone)" FAIL cloud/cleanup-leakcheck-module.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${MODULE_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (custom module never created)" PASS "" "MODULE_URL unset"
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
  mv_record deps "dependencies" INFO "" "none required for SecurityCenterManagementSecurityHealthAnalyticsCustomModule"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}" 300
SNAP="$(mv_snapshot create SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_ENABLEMENT="$(jq -r '.spec.enablementState // empty' "${SNAP}")"
WANT_SEVERITY="$(jq -r '.spec.customConfig.severity // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.customConfig.description // empty' "${SNAP}")"
WANT_RECOMMENDATION="$(jq -r '.spec.customConfig.recommendation // empty' "${SNAP}")"
WANT_PREDICATE_EXPR="$(jq -r '.spec.customConfig.predicate.expression // empty' "${SNAP}")"
WANT_PREDICATE_TITLE="$(jq -r '.spec.customConfig.predicate.title // empty' "${SNAP}")"
WANT_PREDICATE_DESC="$(jq -r '.spec.customConfig.predicate.description // empty' "${SNAP}")"
WANT_PREDICATE_LOC="$(jq -r '.spec.customConfig.predicate.location // empty' "${SNAP}")"
WANT_RESOURCE_TYPES="$(jq -r '[.spec.customConfig.resourceSelector.resourceTypes[]?] | sort | join(",")' "${SNAP}")"
WANT_CUSTOM_OUTPUT_NAMES="$(jq -r '[.spec.customConfig.customOutput.properties[]?.name] | sort | join(",")' "${SNAP}")"

STATUS_MODULE_ID="${STATUS_REF##*/}"

# Find the server-generated module out-of-band via ListSecurityHealthAnalyticsCustomModules
CLOUD_NAME=""
start=$(date +%s)
while :; do
  mv_rest create list-modules GET "${LIST_URL}" >/dev/null
  if [[ -n "${STATUS_MODULE_ID}" ]]; then
    CLOUD_NAME="$(jq -r --arg id "${STATUS_MODULE_ID}" '[.securityHealthAnalyticsCustomModules[]? | select(.name | endswith("/" + $id))][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-modules.json")"
  fi
  if [[ -z "${CLOUD_NAME}" && -n "${WANT_DISPLAY_NAME}" ]]; then
    CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.securityHealthAnalyticsCustomModules[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-modules.json")"
  fi
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListSecurityHealthAnalyticsCustomModules contains module matching resource" PASS cloud/create-list-modules.json "${CLOUD_NAME}"
  MODULE_ID="${CLOUD_NAME##*/}"
else
  mv_record create "ListSecurityHealthAnalyticsCustomModules contains module matching resource" FAIL cloud/create-list-modules.json "not found in ${LIST_URL}"
  MODULE_ID="${STATUS_MODULE_ID}"
fi

MODULE_URL="https://securitycentermanagement.googleapis.com/v1/organizations/${TEST_ORG_ID}/locations/global/securityHealthAnalyticsCustomModules/${MODULE_ID}"

mv_wait_http create module "${MODULE_URL}" 200

# Verify every spec field against out-of-band REST cloud response
mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.displayName' "${WANT_DISPLAY_NAME}"

GOT_ENABLEMENT="$(jq -r '.enablementState // empty' "${MV_RUN_DIR}/cloud/create-module.json")"
if [[ "${WANT_ENABLEMENT}" == "ENABLED" && ("${GOT_ENABLEMENT}" == "ENABLED" || "${GOT_ENABLEMENT}" == "1") ]]; then
  mv_record create "cloud enablementState matches spec (ENABLED)" PASS cloud/create-module.json "${GOT_ENABLEMENT}"
elif [[ "${WANT_ENABLEMENT}" == "DISABLED" && ("${GOT_ENABLEMENT}" == "DISABLED" || "${GOT_ENABLEMENT}" == "2") ]]; then
  mv_record create "cloud enablementState matches spec (DISABLED)" PASS cloud/create-module.json "${GOT_ENABLEMENT}"
elif [[ -n "${WANT_ENABLEMENT}" ]]; then
  mv_expect_jq create "cloud enablementState matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.enablementState' "${WANT_ENABLEMENT}"
fi

if [[ -n "${WANT_SEVERITY}" ]]; then
  GOT_SEVERITY="$(jq -r '.customConfig.severity // empty' "${MV_RUN_DIR}/cloud/create-module.json")"
  # Severity in REST can be string (e.g. HIGH) or int (e.g. 2)
  if [[ "${WANT_SEVERITY}" == "HIGH" && ("${GOT_SEVERITY}" == "HIGH" || "${GOT_SEVERITY}" == "2") ]]; then
    mv_record create "cloud customConfig severity matches spec (HIGH)" PASS cloud/create-module.json "${GOT_SEVERITY}"
  elif [[ "${WANT_SEVERITY}" == "MEDIUM" && ("${GOT_SEVERITY}" == "MEDIUM" || "${GOT_SEVERITY}" == "3") ]]; then
    mv_record create "cloud customConfig severity matches spec (MEDIUM)" PASS cloud/create-module.json "${GOT_SEVERITY}"
  elif [[ "${WANT_SEVERITY}" == "LOW" && ("${GOT_SEVERITY}" == "LOW" || "${GOT_SEVERITY}" == "4") ]]; then
    mv_record create "cloud customConfig severity matches spec (LOW)" PASS cloud/create-module.json "${GOT_SEVERITY}"
  elif [[ "${WANT_SEVERITY}" == "CRITICAL" && ("${GOT_SEVERITY}" == "CRITICAL" || "${GOT_SEVERITY}" == "1") ]]; then
    mv_record create "cloud customConfig severity matches spec (CRITICAL)" PASS cloud/create-module.json "${GOT_SEVERITY}"
  else
    mv_expect_jq create "cloud customConfig severity matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.severity' "${WANT_SEVERITY}"
  fi
fi

if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud customConfig description matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_RECOMMENDATION}" ]]; then
  mv_expect_jq create "cloud customConfig recommendation matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.recommendation' "${WANT_RECOMMENDATION}"
fi
if [[ -n "${WANT_PREDICATE_EXPR}" ]]; then
  mv_expect_jq create "cloud customConfig predicate expression matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.predicate.expression' "${WANT_PREDICATE_EXPR}"
fi
if [[ -n "${WANT_PREDICATE_TITLE}" ]]; then
  mv_expect_jq create "cloud customConfig predicate title matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.predicate.title' "${WANT_PREDICATE_TITLE}"
fi
if [[ -n "${WANT_PREDICATE_DESC}" ]]; then
  mv_expect_jq create "cloud customConfig predicate description matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.predicate.description' "${WANT_PREDICATE_DESC}"
fi
if [[ -n "${WANT_PREDICATE_LOC}" ]]; then
  mv_expect_jq create "cloud customConfig predicate location matches spec" "${MV_RUN_DIR}/cloud/create-module.json" '.customConfig.predicate.location' "${WANT_PREDICATE_LOC}"
fi
if [[ -n "${WANT_RESOURCE_TYPES}" ]]; then
  mv_expect_eq create "cloud customConfig resourceTypes match spec" "${WANT_RESOURCE_TYPES}" \
    "$(jq -r '[.customConfig.resourceSelector.resourceTypes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-module.json")" "cloud/create-module.json"
fi
if [[ -n "${WANT_CUSTOM_OUTPUT_NAMES}" ]]; then
  mv_expect_eq create "cloud customConfig customOutput property names match spec" "${WANT_CUSTOM_OUTPUT_NAMES}" \
    "$(jq -r '[.customConfig.customOutput.properties[]?.name] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-module.json")" "cloud/create-module.json"
fi
WANT_CUSTOM_OUTPUT_PROPS="$(jq -c '[.spec.customConfig.customOutput.properties[]? | {name: .name, expr: .valueExpression.expression, title: (.valueExpression.title // null), desc: (.valueExpression.description // null), loc: (.valueExpression.location // null)}] | sort_by(.name)' "${SNAP}")"
if [[ "${WANT_CUSTOM_OUTPUT_PROPS}" != "[]" ]]; then
  GOT_CUSTOM_OUTPUT_PROPS="$(jq -c '[.customConfig.customOutput.properties[]? | {name: .name, expr: .valueExpression.expression, title: (.valueExpression.title // null), desc: (.valueExpression.description // null), loc: (.valueExpression.location // null)}] | sort_by(.name)' "${MV_RUN_DIR}/cloud/create-module.json")"
  mv_expect_eq create "cloud customConfig customOutput properties match spec" "${WANT_CUSTOM_OUTPUT_PROPS}" "${GOT_CUSTOM_OUTPUT_PROPS}" "cloud/create-module.json"
fi

# Verify parent organization matching organizationRef
IS_ORG_PARENT="$(jq -r --arg org "${TEST_ORG_ID}" '((.name | test("^organizations/" + $org + "/locations/global/securityHealthAnalyticsCustomModules/")) | tostring)' "${MV_RUN_DIR}/cloud/create-module.json")"
mv_expect_eq create "cloud module parent matches organizationRef" "true" "${IS_ORG_PARENT}" "cloud/create-module.json"

# Out-of-band CLI describe via gcloud scc manage custom-modules sha describe
mv_cli create gcloud-scc-describe -- gcloud scc manage custom-modules sha describe "${MODULE_ID}" --organization="${TEST_ORG_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.json"
mv_expect_jq create "gcloud describe displayName matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.json" '.displayName' "${WANT_DISPLAY_NAME}"
mv_expect_jq create "gcloud describe enablementState matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-scc-describe.json" '.enablementState' "${WANT_ENABLEMENT}"

# Functional check: simulate the custom module against sample resource data
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CONFIG_JSON="${MV_RUN_DIR}/cloud/create-module-custom-config.json"
  jq '.customConfig' "${MV_RUN_DIR}/cloud/create-module.json" >"${CONFIG_JSON}"
  SIM_RES_JSON="${MV_RUN_DIR}/cloud/create-simulated-resource.json"
  RES_TYPE="$(jq -r '.spec.customConfig.resourceSelector.resourceTypes[0] // empty' "${SNAP}")"
  case "${RES_TYPE}" in
    "cloudkms.googleapis.com/CryptoKey")
      cat << 'EOF' > "${SIM_RES_JSON}"
{
  "resourceType": "cloudkms.googleapis.com/CryptoKey",
  "resourceData": {
    "rotationPeriod": "3000000s"
  }
}
EOF
      ;;
    *)
      cat << EOF > "${SIM_RES_JSON}"
{
  "resourceType": "${RES_TYPE}",
  "resourceData": {}
}
EOF
      ;;
  esac
  mv_cli create gcloud-sha-simulate -- gcloud scc manage custom-modules sha simulate \
    --parent="organizations/${TEST_ORG_ID}" \
    --custom-config-from-file="${CONFIG_JSON}" \
    --resource-from-file="${SIM_RES_JSON}" \
    --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-sha-simulate.txt" "${MV_RUN_DIR}/cloud/create-gcloud-sha-simulate.json"
  if grep -qi 'error\|invalid' "${MV_RUN_DIR}/cloud/create-gcloud-sha-simulate.txt"; then
    mv_record create "functional check (sha simulate custom config)" FAIL cloud/create-gcloud-sha-simulate.json "simulation failed"
  else
    mv_expect_jq create "functional check (sha simulate findingClass is MISCONFIGURATION)" "${MV_RUN_DIR}/cloud/create-gcloud-sha-simulate.json" '.result.finding.findingClass' "MISCONFIGURATION"
    mv_expect_jq create "functional check (sha simulate severity matches spec)" "${MV_RUN_DIR}/cloud/create-gcloud-sha-simulate.json" '.result.finding.severity' "${WANT_SEVERITY}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}" 300
  SNAP="$(mv_snapshot update SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_UPDATED_ENABLEMENT="$(jq -r '.spec.enablementState // empty' "${SNAP}")"
  WANT_UPDATED_SEVERITY="$(jq -r '.spec.customConfig.severity // empty' "${SNAP}")"
  WANT_UPDATED_DESCRIPTION="$(jq -r '.spec.customConfig.description // empty' "${SNAP}")"
  WANT_UPDATED_RECOMMENDATION="$(jq -r '.spec.customConfig.recommendation // empty' "${SNAP}")"
  WANT_UPDATED_PREDICATE_EXPR="$(jq -r '.spec.customConfig.predicate.expression // empty' "${SNAP}")"
  WANT_UPDATED_PREDICATE_TITLE="$(jq -r '.spec.customConfig.predicate.title // empty' "${SNAP}")"
  WANT_UPDATED_PREDICATE_DESC="$(jq -r '.spec.customConfig.predicate.description // empty' "${SNAP}")"
  WANT_UPDATED_PREDICATE_LOC="$(jq -r '.spec.customConfig.predicate.location // empty' "${SNAP}")"

  mv_wait_http update module "${MODULE_URL}" 200

  GOT_UPDATED_ENABLEMENT="$(jq -r '.enablementState // empty' "${MV_RUN_DIR}/cloud/update-module.json")"
  if [[ "${WANT_UPDATED_ENABLEMENT}" == "ENABLED" && ("${GOT_UPDATED_ENABLEMENT}" == "ENABLED" || "${GOT_UPDATED_ENABLEMENT}" == "1") ]]; then
    mv_record update "cloud enablementState updated to new spec (ENABLED)" PASS cloud/update-module.json "${GOT_UPDATED_ENABLEMENT}"
  elif [[ "${WANT_UPDATED_ENABLEMENT}" == "DISABLED" && ("${GOT_UPDATED_ENABLEMENT}" == "DISABLED" || "${GOT_UPDATED_ENABLEMENT}" == "2") ]]; then
    mv_record update "cloud enablementState updated to new spec (DISABLED)" PASS cloud/update-module.json "${GOT_UPDATED_ENABLEMENT}"
  elif [[ -n "${WANT_UPDATED_ENABLEMENT}" ]]; then
    mv_expect_jq update "cloud enablementState updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.enablementState' "${WANT_UPDATED_ENABLEMENT}"
  fi

  if [[ -n "${WANT_UPDATED_SEVERITY}" ]]; then
    GOT_UPDATED_SEVERITY="$(jq -r '.customConfig.severity // empty' "${MV_RUN_DIR}/cloud/update-module.json")"
    if [[ "${WANT_UPDATED_SEVERITY}" == "HIGH" && ("${GOT_UPDATED_SEVERITY}" == "HIGH" || "${GOT_UPDATED_SEVERITY}" == "2") ]]; then
      mv_record update "cloud customConfig severity updated to new spec (HIGH)" PASS cloud/update-module.json "${GOT_UPDATED_SEVERITY}"
    elif [[ "${WANT_UPDATED_SEVERITY}" == "MEDIUM" && ("${GOT_UPDATED_SEVERITY}" == "MEDIUM" || "${GOT_UPDATED_SEVERITY}" == "3") ]]; then
      mv_record update "cloud customConfig severity updated to new spec (MEDIUM)" PASS cloud/update-module.json "${GOT_UPDATED_SEVERITY}"
    elif [[ "${WANT_UPDATED_SEVERITY}" == "LOW" && ("${GOT_UPDATED_SEVERITY}" == "LOW" || "${GOT_UPDATED_SEVERITY}" == "4") ]]; then
      mv_record update "cloud customConfig severity updated to new spec (LOW)" PASS cloud/update-module.json "${GOT_UPDATED_SEVERITY}"
    elif [[ "${WANT_UPDATED_SEVERITY}" == "CRITICAL" && ("${GOT_UPDATED_SEVERITY}" == "CRITICAL" || "${GOT_UPDATED_SEVERITY}" == "1") ]]; then
      mv_record update "cloud customConfig severity updated to new spec (CRITICAL)" PASS cloud/update-module.json "${GOT_UPDATED_SEVERITY}"
    else
      mv_expect_jq update "cloud customConfig severity updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.severity' "${WANT_UPDATED_SEVERITY}"
    fi
  fi

  if [[ -n "${WANT_UPDATED_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud customConfig description updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.description' "${WANT_UPDATED_DESCRIPTION}"
  fi
  if [[ -n "${WANT_UPDATED_RECOMMENDATION}" ]]; then
    mv_expect_jq update "cloud customConfig recommendation updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.recommendation' "${WANT_UPDATED_RECOMMENDATION}"
  fi
  if [[ -n "${WANT_UPDATED_PREDICATE_EXPR}" ]]; then
    mv_expect_jq update "cloud customConfig predicate expression updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.predicate.expression' "${WANT_UPDATED_PREDICATE_EXPR}"
  fi
  if [[ -n "${WANT_UPDATED_PREDICATE_TITLE}" ]]; then
    mv_expect_jq update "cloud customConfig predicate title updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.predicate.title' "${WANT_UPDATED_PREDICATE_TITLE}"
  fi
  if [[ -n "${WANT_UPDATED_PREDICATE_DESC}" ]]; then
    mv_expect_jq update "cloud customConfig predicate description updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.predicate.description' "${WANT_UPDATED_PREDICATE_DESC}"
  fi
  if [[ -n "${WANT_UPDATED_PREDICATE_LOC}" ]]; then
    mv_expect_jq update "cloud customConfig predicate location updated to new spec" "${MV_RUN_DIR}/cloud/update-module.json" '.customConfig.predicate.location' "${WANT_UPDATED_PREDICATE_LOC}"
  fi

  WANT_UPDATED_CUSTOM_OUTPUT_PROPS="$(jq -c '[.spec.customConfig.customOutput.properties[]? | {name: .name, expr: .valueExpression.expression, title: (.valueExpression.title // null), desc: (.valueExpression.description // null), loc: (.valueExpression.location // null)}] | sort_by(.name)' "${SNAP}")"
  if [[ "${WANT_UPDATED_CUSTOM_OUTPUT_PROPS}" != "[]" ]]; then
    GOT_UPDATED_CUSTOM_OUTPUT_PROPS="$(jq -c '[.customConfig.customOutput.properties[]? | {name: .name, expr: .valueExpression.expression, title: (.valueExpression.title // null), desc: (.valueExpression.description // null), loc: (.valueExpression.location // null)}] | sort_by(.name)' "${MV_RUN_DIR}/cloud/update-module.json")"
    mv_expect_eq update "cloud customConfig customOutput properties updated to new spec" "${WANT_UPDATED_CUSTOM_OUTPUT_PROPS}" "${GOT_UPDATED_CUSTOM_OUTPUT_PROPS}" "cloud/update-module.json"
  fi

  # Verify unchanged fields
  mv_expect_jq update "cloud displayName unchanged" "${MV_RUN_DIR}/cloud/update-module.json" '.displayName' "${WANT_DISPLAY_NAME}"
  if [[ -n "${WANT_RESOURCE_TYPES}" ]]; then
    mv_expect_eq update "cloud customConfig resourceTypes unchanged" "${WANT_RESOURCE_TYPES}" \
      "$(jq -r '[.customConfig.resourceSelector.resourceTypes[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-module.json")" "cloud/update-module.json"
  fi

  UPDATE_MODULE_ID="$(jq -r '.name' "${MV_RUN_DIR}/cloud/update-module.json" | awk -F'/' '{print $NF}')"
  mv_expect_eq update "module ID unchanged after update (in-place update)" "${MODULE_ID}" "${UPDATE_MODULE_ID}" "cloud/update-module.json"

  # Out-of-band CLI describe in update
  mv_cli update gcloud-scc-describe -- gcloud scc manage custom-modules sha describe "${MODULE_ID}" --organization="${TEST_ORG_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-scc-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-scc-describe.json"
  mv_expect_jq update "gcloud describe enablementState matches spec" "${MV_RUN_DIR}/cloud/update-gcloud-scc-describe.json" '.enablementState' "${WANT_UPDATED_ENABLEMENT}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    UPDATED_CONFIG_JSON="${MV_RUN_DIR}/cloud/update-module-custom-config.json"
    jq '.customConfig' "${MV_RUN_DIR}/cloud/update-module.json" >"${UPDATED_CONFIG_JSON}"
    UPDATED_SIM_RES_JSON="${MV_RUN_DIR}/cloud/update-simulated-resource.json"
    case "${RES_TYPE}" in
      "cloudkms.googleapis.com/CryptoKey")
        cat << 'EOF' > "${UPDATED_SIM_RES_JSON}"
{
  "resourceType": "cloudkms.googleapis.com/CryptoKey",
  "resourceData": {
    "rotationPeriod": "6000000s"
  }
}
EOF
        ;;
      *)
        cat << EOF > "${UPDATED_SIM_RES_JSON}"
{
  "resourceType": "${RES_TYPE}",
  "resourceData": {}
}
EOF
        ;;
    esac
    mv_cli update gcloud-sha-simulate -- gcloud scc manage custom-modules sha simulate \
      --parent="organizations/${TEST_ORG_ID}" \
      --custom-config-from-file="${UPDATED_CONFIG_JSON}" \
      --resource-from-file="${UPDATED_SIM_RES_JSON}" \
      --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-sha-simulate.txt" "${MV_RUN_DIR}/cloud/update-gcloud-sha-simulate.json"
    if grep -qi 'error\|invalid' "${MV_RUN_DIR}/cloud/update-gcloud-sha-simulate.txt"; then
      mv_record update "functional check (sha simulate updated config)" FAIL cloud/update-gcloud-sha-simulate.json "simulation failed"
    else
      mv_expect_jq update "functional check (sha simulate updated findingClass is MISCONFIGURATION)" "${MV_RUN_DIR}/cloud/update-gcloud-sha-simulate.json" '.result.finding.findingClass' "MISCONFIGURATION"
      mv_expect_jq update "functional check (sha simulate updated severity)" "${MV_RUN_DIR}/cloud/update-gcloud-sha-simulate.json" '.result.finding.severity' "${WANT_UPDATED_SEVERITY}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecurityCenterManagementSecurityHealthAnalyticsCustomModule "${MODULE_K8S}" 300
mv_wait_http delete module-gone "${MODULE_URL}" 404

# Audit logs check:
# Organization-scoped resources emit activity logs to the organization log view, which
# requires org-level logging.viewer/admin permissions not granted to the test runner.
AUDIT_OUT="cloud/delete-audit-activity.json"
filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${MODULE_ID}\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json >"${MV_RUN_DIR}/${AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${AUDIT_OUT}"
AUDIT_COUNT="$(jq 'length' "${MV_RUN_DIR}/${AUDIT_OUT}")"
if [[ "${AUDIT_COUNT}" -gt 0 ]]; then
  mv_record delete "audit log write calls" PASS "${AUDIT_OUT}" "found ${AUDIT_COUNT} audit entries in project log"
else
  mv_record delete "audit log write calls" INFO "${AUDIT_OUT}" "organization-scoped custom module audit logs are routed to organizations/${TEST_ORG_ID}/logs/cloudaudit.googleapis.com%2Factivity (org-level logging permissions required to read)"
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
