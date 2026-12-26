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

# Human-style validation of the APIGatewayAPIConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apigatewayapiconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apigateway/v1alpha1/apigatewayapiconfig/apigatewayapiconfig-minimal)
#   FUNCTIONAL=1     run functional check (gcloud describe and list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apigateway/v1alpha1/apigatewayapiconfig/apigatewayapiconfig-minimal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIGatewayAPIConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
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

# Resource identifiers derived from fixture
CONFIG_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='APIGatewayAPIConfig'))")"
RESOURCE_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', '') for d in docs if d and d.get('kind')=='APIGatewayAPIConfig'))")"
CONFIG_ID="${RESOURCE_ID:-${CONFIG_K8S}}"

API_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('api', '') for d in docs if d and d.get('kind')=='APIGatewayAPIConfig'))")"
if [[ -z "${API_ID}" && -n "${DEPS}" ]]; then
  API_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='APIGatewayAPI'))")"
fi

CONFIG_URL="https://apigateway.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/apis/${API_ID}/configs/${CONFIG_ID}"
EXPECTED_CONFIG_NAME_SUFFIX="locations/global/apis/${API_ID}/configs/${CONFIG_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${CONFIG_K8S:-}" ]]; then
      mv_kubectl get apigatewayapiconfig "${CONFIG_K8S}" >/dev/null 2>&1 && mv_delete cleanup APIGatewayAPIConfig "${CONFIG_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (config gone)" PASS cloud/cleanup-leakcheck-config.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (config gone)" FAIL cloud/cleanup-leakcheck-config.json \
      "could not verify (HTTP ${code}); check manually: gcloud api-gateway api-configs describe ${CONFIG_ID} --api=${API_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (config gone)" FAIL cloud/cleanup-leakcheck-config.json \
      "HTTP ${code}; clean up manually: gcloud api-gateway api-configs delete ${CONFIG_ID} --api=${API_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup apigateway.googleapis.com servicemanagement.googleapis.com servicecontrol.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps APIGatewayAPI "${API_ID}" 300
  API_URL="https://apigateway.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/global/apis/${API_ID}"
  mv_wait_http deps api "${API_URL}" 200
  mv_record deps "dependencies applied" PASS "" "dependencies ready"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create APIGatewayAPIConfig "${CONFIG_K8S}" 420
SNAP="$(mv_snapshot create APIGatewayAPIConfig "${CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Out-of-band REST check (using view=FULL)
mv_wait_http create config "${CONFIG_URL}?view=FULL" 200

# Check every spec field against cloud value
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-config.json" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

# Check labels against cloud value:
# If spec.labels is provided, it takes precedence. Otherwise, metadata.labels are used.
SPEC_LABELS="$(jq -r '(.spec.labels // {}) | to_entries[] | "\(.key)=\(.value)"' "${SNAP}")"
if [[ -n "${SPEC_LABELS}" ]]; then
  for entry in ${SPEC_LABELS}; do
    k="${entry%%=*}"
    v="${entry#*=}"
    mv_expect_jq create "cloud label '${k}' matches spec" \
      "${MV_RUN_DIR}/cloud/create-config.json" ".labels[\"${k}\"] // empty" "${v}"
  done
else
  META_LABELS="$(jq -r '(.metadata.labels // {}) | to_entries[] | select(.key | startswith("cnrm.cloud.google.com/") | not) | "\(.key)=\(.value)"' "${SNAP}")"
  for entry in ${META_LABELS}; do
    k="${entry%%=*}"
    v="${entry#*=}"
    mv_expect_jq create "cloud label '${k}' matches metadata" \
      "${MV_RUN_DIR}/cloud/create-config.json" ".labels[\"${k}\"] // empty" "${v}"
  done
fi

# Check openapiDocuments path
WANT_OPENAPI_PATH="$(jq -r '.spec.openapiDocuments[0].document.path // empty' "${SNAP}")"
if [[ -n "${WANT_OPENAPI_PATH}" ]]; then
  mv_expect_jq create "cloud openapiDocument path matches spec" \
    "${MV_RUN_DIR}/cloud/create-config.json" '.openapiDocuments[0].document.path // empty' "${WANT_OPENAPI_PATH}"
fi

# Check gatewayConfig / gatewayServiceAccount if specified
WANT_GSA="$(jq -r '.spec.gatewayConfig.backendConfig.googleServiceAccount // empty' "${SNAP}")"
if [[ -n "${WANT_GSA}" ]]; then
  mv_expect_jq create "cloud gatewayServiceAccount matches spec" \
    "${MV_RUN_DIR}/cloud/create-config.json" '.gatewayConfig.backendConfig.googleServiceAccount // .gatewayServiceAccount // empty' "${WANT_GSA}"
fi

# Check cloud state is ACTIVE
mv_expect_jq create "cloud state is ACTIVE" \
  "${MV_RUN_DIR}/cloud/create-config.json" '(.state == "ACTIVE" or .state == 2)' "true"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud api-gateway api-configs describe "${CONFIG_ID}" --api="${API_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name ends with config path" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" "(.name | endswith(\"${EXPECTED_CONFIG_NAME_SUFFIX}\"))" "true"
mv_expect_jq create "gcloud describe state is ACTIVE" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "ACTIVE"

# Functional checks: config listed in gcloud api-gateway api-configs list
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud api-gateway api-configs list --api="${API_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_CONFIG="$(jq -r --arg suf "${EXPECTED_CONFIG_NAME_SUFFIX}" '[.[]? | select(.name | endswith($suf))][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_jq create "functional check: config listed in api configs" "${MV_RUN_DIR}/cloud/create-gcloud-list.json" "([.[]? | select(.name | endswith(\"${EXPECTED_CONFIG_NAME_SUFFIX}\"))] | length > 0)" "true"

  SERVICE_CONFIG_ID="$(jq -r '.serviceConfigId // empty' "${MV_RUN_DIR}/cloud/create-config.json")"
  if [[ -n "${SERVICE_CONFIG_ID}" ]]; then
    mv_record create "functional check: serviceConfigId provisioned" PASS cloud/create-config.json "${SERVICE_CONFIG_ID}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update APIGatewayAPIConfig "${CONFIG_K8S}" 300

  SNAP_UPDATE="$(mv_snapshot update APIGatewayAPIConfig "${CONFIG_K8S}")"
  GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
  mv_expect_jq update "generation advanced on update" "${SNAP_UPDATE}" ".metadata.generation > ${GEN_CREATE}" "true"
  mv_record update "status.externalRef" INFO "${SNAP_UPDATE#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_UPDATE}")"

  mv_wait_http update config "${CONFIG_URL}?view=FULL" 200

  # Check updated fields
  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName matches updated spec" \
      "${MV_RUN_DIR}/cloud/update-config.json" '.displayName // empty' "${WANT_UPD_DISPLAY_NAME}"
  fi

  UPD_SPEC_LABELS="$(jq -r '(.spec.labels // {}) | to_entries[] | "\(.key)=\(.value)"' "${SNAP_UPDATE}")"
  if [[ -n "${UPD_SPEC_LABELS}" ]]; then
    for entry in ${UPD_SPEC_LABELS}; do
      k="${entry%%=*}"
      v="${entry#*=}"
      mv_expect_jq update "cloud label '${k}' matches updated spec" \
        "${MV_RUN_DIR}/cloud/update-config.json" ".labels[\"${k}\"] // empty" "${v}"
    done
  else
    UPD_META_LABELS="$(jq -r '(.metadata.labels // {}) | to_entries[] | select(.key | startswith("cnrm.cloud.google.com/") | not) | "\(.key)=\(.value)"' "${SNAP_UPDATE}")"
    for entry in ${UPD_META_LABELS}; do
      k="${entry%%=*}"
      v="${entry#*=}"
      mv_expect_jq update "cloud label '${k}' matches updated metadata" \
        "${MV_RUN_DIR}/cloud/update-config.json" ".labels[\"${k}\"] // empty" "${v}"
    done
  fi

  # In-place update check (serviceConfigId preserved)
  CREATE_SCID="$(jq -r '.serviceConfigId // empty' "${MV_RUN_DIR}/cloud/create-config.json")"
  UPDATE_SCID="$(jq -r '.serviceConfigId // empty' "${MV_RUN_DIR}/cloud/update-config.json")"
  if [[ -n "${CREATE_SCID}" && -n "${UPDATE_SCID}" ]]; then
    mv_expect_eq update "serviceConfigId preserved across update (in-place update)" "${CREATE_SCID}" "${UPDATE_SCID}" cloud/update-config.json
  fi

  # Out-of-band describe via gcloud after update
  mv_cli update gcloud-describe -- gcloud api-gateway api-configs describe "${CONFIG_ID}" --api="${API_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe name ends with config path" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" "(.name | endswith(\"${EXPECTED_CONFIG_NAME_SUFFIX}\"))" "true"
  mv_expect_jq update "gcloud describe state is ACTIVE" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.state' "ACTIVE"
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady APIGatewayAPIConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIGatewayAPIConfig "${CONFIG_K8S}" 300
mv_wait_http delete config-gone "${CONFIG_URL}" 404 180

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud api-gateway api-configs list --api="${API_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg suf "${EXPECTED_CONFIG_NAME_SUFFIX}" '[.[]? | select(.name | endswith($suf))][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: config no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: CreateApiConfig, [UpdateApiConfig], DeleteApiConfig
EXPECTED_AUDIT="CreateApiConfig"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},UpdateApiConfig"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},DeleteApiConfig"

mv_expect_audit delete audit-config "configs/${CONFIG_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown APIGatewayAPI "${API_ID}" 300
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
