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

# Human-style validation of the PrivateCACAPool controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/privatecacapool/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/privateca/v1beta1/privatecacapool/privatecacapoolbasic)
#   FUNCTIONAL=1     run functional check (list pools, get IAM policy)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/privateca/v1beta1/privatecacapool/privatecacapoolbasic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init PrivateCACAPool
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

POOL_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
POOL_ID="${RESOURCE_ID:-${POOL_K8S}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d '"' || true)"
LOCATION="${LOCATION:-us-central1}"

POOL_URL="https://privateca.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/caPools/${POOL_ID}"
POOLS_URL="https://privateca.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/caPools"
IAM_URL="${POOL_URL}:getIamPolicy"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get privatecacapool "${POOL_K8S}" >/dev/null 2>&1 && mv_delete cleanup PrivateCACAPool "${POOL_K8S}" 300
    if [[ -n "${DEPS:-}" ]]; then
      : # Delete any dependencies here if present in future variants
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck GET "${POOL_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (ca pool gone)" PASS cloud/cleanup-leakcheck.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (ca pool gone)" FAIL cloud/cleanup-leakcheck.json \
      "could not verify (HTTP ${code}); check manually: gcloud privateca pools describe ${POOL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (ca pool gone)" FAIL cloud/cleanup-leakcheck.json \
      "HTTP ${code}; clean up manually: gcloud privateca pools delete ${POOL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup privateca.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create PrivateCACAPool "${POOL_K8S}" 300
SNAP="$(mv_snapshot create PrivateCACAPool "${POOL_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_TIER="$(jq -r '.spec.tier' "${SNAP}")"
WANT_LIFETIME="$(jq -r '.spec.issuancePolicy.maximumLifetime' "${SNAP}")"
WANT_ALLOW_CSR="$(jq -r '(.spec.issuancePolicy.allowedIssuanceModes.allowCsrBasedIssuance // false) | tostring' "${SNAP}")"
WANT_ALLOW_CONFIG="$(jq -r '(.spec.issuancePolicy.allowedIssuanceModes.allowConfigBasedIssuance // false) | tostring' "${SNAP}")"
WANT_RSA_MIN="$(jq -r '(.spec.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.minModulusSize | tostring) // empty' "${SNAP}")"
WANT_RSA_MAX="$(jq -r '(.spec.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.maxModulusSize | tostring) // empty' "${SNAP}")"
WANT_EC_ALG="$(jq -r '(.spec.issuancePolicy.allowedKeyTypes[] | select(.ellipticCurve != null) | .ellipticCurve.signatureAlgorithm) // empty' "${SNAP}")"
WANT_IS_CA="$(jq -r '(.spec.issuancePolicy.baselineValues.caOptions.isCa // false) | tostring' "${SNAP}")"
WANT_MAX_PATH="$(jq -r '(.spec.issuancePolicy.baselineValues.caOptions.maxIssuerPathLength | tostring) // empty' "${SNAP}")"
WANT_POLICY_IDS="$(jq -c '[.spec.issuancePolicy.baselineValues.policyIds[].objectIdPath]' "${SNAP}")"
WANT_OCSP="$(jq -c '.spec.issuancePolicy.baselineValues.aiaOcspServers // []' "${SNAP}")"
WANT_EXT_ID="$(jq -c '.spec.issuancePolicy.baselineValues.additionalExtensions[0].objectId.objectIdPath' "${SNAP}")"
WANT_EXT_CRIT="$(jq -r '(.spec.issuancePolicy.baselineValues.additionalExtensions[0].critical // false) | tostring' "${SNAP}")"
WANT_EXT_VAL="$(jq -r '.spec.issuancePolicy.baselineValues.additionalExtensions[0].value' "${SNAP}")"
WANT_KEY_USAGE_UNKNOWN="$(jq -c '.spec.issuancePolicy.baselineValues.keyUsage.unknownExtendedKeyUsages[0].objectIdPath' "${SNAP}")"
WANT_SUBJ_PASS="$(jq -r '(.spec.issuancePolicy.identityConstraints.allowSubjectPassthrough // false) | tostring' "${SNAP}")"
WANT_ALT_PASS="$(jq -r '(.spec.issuancePolicy.identityConstraints.allowSubjectAltNamesPassthrough // false) | tostring' "${SNAP}")"
WANT_CEL_TITLE="$(jq -r '.spec.issuancePolicy.identityConstraints.celExpression.title' "${SNAP}")"
WANT_CEL_DESC="$(jq -r '.spec.issuancePolicy.identityConstraints.celExpression.description' "${SNAP}")"
WANT_CEL_EXPR="$(jq -r '.spec.issuancePolicy.identityConstraints.celExpression.expression' "${SNAP}")"
WANT_CEL_LOC="$(jq -r '.spec.issuancePolicy.identityConstraints.celExpression.location' "${SNAP}")"
WANT_KNOWN_EXT="$(jq -r '.spec.issuancePolicy.passthroughExtensions.knownExtensions[0]' "${SNAP}")"
WANT_PASS_EXT_ID="$(jq -c '.spec.issuancePolicy.passthroughExtensions.additionalExtensions[0].objectIdPath' "${SNAP}")"
WANT_LABEL_TWO="$(jq -r '.metadata.labels["label-two"] // empty' "${SNAP}")"

mv_wait_http create pool "${POOL_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-pool.json"

mv_expect_jq create "cloud caPool name matches expected" "${CLOUD_JSON}" '.name' "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/caPools/${POOL_ID}"
mv_expect_jq create "cloud tier matches spec" "${CLOUD_JSON}" '.tier' "${WANT_TIER}"
mv_expect_jq create "cloud maximumLifetime matches spec" "${CLOUD_JSON}" '.issuancePolicy.maximumLifetime' "${WANT_LIFETIME}"
mv_expect_jq create "cloud allowCsrBasedIssuance matches spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedIssuanceModes.allowCsrBasedIssuance // false) | tostring' "${WANT_ALLOW_CSR}"
mv_expect_jq create "cloud allowConfigBasedIssuance matches spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedIssuanceModes.allowConfigBasedIssuance // false) | tostring' "${WANT_ALLOW_CONFIG}"
mv_expect_jq create "cloud rsa.minModulusSize matches spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.minModulusSize | tostring) // empty' "${WANT_RSA_MIN}"
mv_expect_jq create "cloud rsa.maxModulusSize matches spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.maxModulusSize | tostring) // empty' "${WANT_RSA_MAX}"
mv_expect_jq create "cloud ellipticCurve.signatureAlgorithm matches spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedKeyTypes[] | select(.ellipticCurve != null) | .ellipticCurve.signatureAlgorithm) // empty' "${WANT_EC_ALG}"
mv_expect_jq create "cloud caOptions.isCa matches spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.caOptions.isCa // false) | tostring' "${WANT_IS_CA}"
mv_expect_jq create "cloud caOptions.maxIssuerPathLength matches spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.caOptions.maxIssuerPathLength | tostring) // empty' "${WANT_MAX_PATH}"
mv_expect_jq create "cloud policyIds matches spec" "${CLOUD_JSON}" '[.issuancePolicy.baselineValues.policyIds[].objectIdPath] | tostring' "${WANT_POLICY_IDS}"
mv_expect_jq create "cloud aiaOcspServers matches spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.aiaOcspServers // []) | tostring' "${WANT_OCSP}"
mv_expect_jq create "cloud additionalExtensions objectIdPath matches spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.additionalExtensions[0].objectId.objectIdPath // empty) | tostring' "${WANT_EXT_ID}"
mv_expect_jq create "cloud additionalExtensions critical matches spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.additionalExtensions[0].critical // false) | tostring' "${WANT_EXT_CRIT}"
mv_expect_jq create "cloud additionalExtensions value matches spec" "${CLOUD_JSON}" '.issuancePolicy.baselineValues.additionalExtensions[0].value' "${WANT_EXT_VAL}"
mv_expect_jq create "cloud unknownExtendedKeyUsages matches spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.keyUsage.unknownExtendedKeyUsages[0].objectIdPath // empty) | tostring' "${WANT_KEY_USAGE_UNKNOWN}"
mv_expect_jq create "cloud allowSubjectPassthrough matches spec" "${CLOUD_JSON}" '(.issuancePolicy.identityConstraints.allowSubjectPassthrough // false) | tostring' "${WANT_SUBJ_PASS}"
mv_expect_jq create "cloud allowSubjectAltNamesPassthrough matches spec" "${CLOUD_JSON}" '(.issuancePolicy.identityConstraints.allowSubjectAltNamesPassthrough // false) | tostring' "${WANT_ALT_PASS}"
mv_expect_jq create "cloud celExpression.title matches spec" "${CLOUD_JSON}" '.issuancePolicy.identityConstraints.celExpression.title' "${WANT_CEL_TITLE}"
mv_expect_jq create "cloud celExpression.description matches spec" "${CLOUD_JSON}" '.issuancePolicy.identityConstraints.celExpression.description' "${WANT_CEL_DESC}"
mv_expect_jq create "cloud celExpression.expression matches spec" "${CLOUD_JSON}" '.issuancePolicy.identityConstraints.celExpression.expression' "${WANT_CEL_EXPR}"
mv_expect_jq create "cloud celExpression.location matches spec" "${CLOUD_JSON}" '.issuancePolicy.identityConstraints.celExpression.location' "${WANT_CEL_LOC}"
mv_expect_jq create "cloud passthrough knownExtensions matches spec" "${CLOUD_JSON}" '.issuancePolicy.passthroughExtensions.knownExtensions[0]' "${WANT_KNOWN_EXT}"
mv_expect_jq create "cloud passthrough additionalExtensions matches spec" "${CLOUD_JSON}" '(.issuancePolicy.passthroughExtensions.additionalExtensions[0].objectIdPath // empty) | tostring' "${WANT_PASS_EXT_ID}"
if [[ -n "${WANT_LABEL_TWO}" ]]; then
  mv_expect_jq create "cloud label-two matches spec" "${CLOUD_JSON}" '.labels["label-two"] // empty' "${WANT_LABEL_TWO}"
fi

mv_cli create gcloud-describe -- gcloud privateca pools describe "${POOL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud privateca pools list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/caPools/${POOL_ID}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created ca pool" PASS cloud/create-gcloud-list.json "found ${POOL_ID} in list"
  else
    mv_record create "gcloud list includes created ca pool" FAIL cloud/create-gcloud-list.json "ca pool ${POOL_ID} not found in list"
  fi

  mv_cli create gcloud-get-iam-policy -- gcloud privateca pools get-iam-policy "${POOL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

  IAM_CODE="$(mv_rest create rest-get-iam-policy GET "${IAM_URL}")"
  mv_expect_http create "REST GET :getIamPolicy on ca pool returns 200" 200 "${IAM_CODE}" "cloud/create-rest-get-iam-policy.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update PrivateCACAPool "${POOL_K8S}" 300
  SNAP="$(mv_snapshot update PrivateCACAPool "${POOL_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

  WANT_LIFETIME="$(jq -r '.spec.issuancePolicy.maximumLifetime' "${SNAP}")"
  WANT_ALLOW_CSR="$(jq -r '(.spec.issuancePolicy.allowedIssuanceModes.allowCsrBasedIssuance // false) | tostring' "${SNAP}")"
  WANT_ALLOW_CONFIG="$(jq -r '(.spec.issuancePolicy.allowedIssuanceModes.allowConfigBasedIssuance // false) | tostring' "${SNAP}")"
  WANT_RSA_MIN="$(jq -r '(.spec.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.minModulusSize | tostring) // empty' "${SNAP}")"
  WANT_RSA_MAX="$(jq -r '(.spec.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.maxModulusSize | tostring) // empty' "${SNAP}")"
  WANT_EC_ALG="$(jq -r '(.spec.issuancePolicy.allowedKeyTypes[] | select(.ellipticCurve != null) | .ellipticCurve.signatureAlgorithm) // empty' "${SNAP}")"
  WANT_IS_CA="$(jq -r '(.spec.issuancePolicy.baselineValues.caOptions.isCa // false) | tostring' "${SNAP}")"
  WANT_MAX_PATH="$(jq -r '(.spec.issuancePolicy.baselineValues.caOptions.maxIssuerPathLength | tostring) // empty' "${SNAP}")"
  WANT_POLICY_IDS="$(jq -c '[.spec.issuancePolicy.baselineValues.policyIds[].objectIdPath]' "${SNAP}")"
  WANT_OCSP="$(jq -c '.spec.issuancePolicy.baselineValues.aiaOcspServers // []' "${SNAP}")"
  WANT_EXT_ID="$(jq -c '.spec.issuancePolicy.baselineValues.additionalExtensions[0].objectId.objectIdPath' "${SNAP}")"
  WANT_EXT_CRIT="$(jq -r '(.spec.issuancePolicy.baselineValues.additionalExtensions[0].critical // false) | tostring' "${SNAP}")"
  WANT_EXT_VAL="$(jq -r '.spec.issuancePolicy.baselineValues.additionalExtensions[0].value' "${SNAP}")"
  WANT_KEY_USAGE_UNKNOWN="$(jq -c '.spec.issuancePolicy.baselineValues.keyUsage.unknownExtendedKeyUsages[0].objectIdPath' "${SNAP}")"
  WANT_BASE_DIGITAL_SIG="$(jq -r '(.spec.issuancePolicy.baselineValues.keyUsage.baseKeyUsage.digitalSignature // false) | tostring' "${SNAP}")"
  WANT_BASE_CERT_SIGN="$(jq -r '(.spec.issuancePolicy.baselineValues.keyUsage.baseKeyUsage.certSign // false) | tostring' "${SNAP}")"
  WANT_EXT_SERVER_AUTH="$(jq -r '(.spec.issuancePolicy.baselineValues.keyUsage.extendedKeyUsage.serverAuth // false) | tostring' "${SNAP}")"
  WANT_SUBJ_PASS="$(jq -r '(.spec.issuancePolicy.identityConstraints.allowSubjectPassthrough // false) | tostring' "${SNAP}")"
  WANT_ALT_PASS="$(jq -r '(.spec.issuancePolicy.identityConstraints.allowSubjectAltNamesPassthrough // false) | tostring' "${SNAP}")"
  WANT_CEL_TITLE="$(jq -r '.spec.issuancePolicy.identityConstraints.celExpression.title' "${SNAP}")"
  WANT_CEL_EXPR="$(jq -r '.spec.issuancePolicy.identityConstraints.celExpression.expression' "${SNAP}")"
  WANT_KNOWN_EXT="$(jq -r '.spec.issuancePolicy.passthroughExtensions.knownExtensions[0]' "${SNAP}")"
  WANT_PASS_EXT_ID="$(jq -c '.spec.issuancePolicy.passthroughExtensions.additionalExtensions[0].objectIdPath' "${SNAP}")"
  WANT_PUB_CERT="$(jq -r '(.spec.publishingOptions.publishCaCert // false) | tostring' "${SNAP}")"
  WANT_PUB_CRL="$(jq -r '(.spec.publishingOptions.publishCrl // false) | tostring' "${SNAP}")"
  WANT_LABEL_ONE="$(jq -r '.metadata.labels["label-one"] // empty' "${SNAP}")"

  mv_wait_http update pool "${POOL_URL}" 200
  CLOUD_JSON="${MV_RUN_DIR}/cloud/update-pool.json"

  mv_expect_jq update "cloud maximumLifetime updated to new spec" "${CLOUD_JSON}" '.issuancePolicy.maximumLifetime' "${WANT_LIFETIME}"
  mv_expect_jq update "cloud allowCsrBasedIssuance updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedIssuanceModes.allowCsrBasedIssuance // false) | tostring' "${WANT_ALLOW_CSR}"
  mv_expect_jq update "cloud allowConfigBasedIssuance updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedIssuanceModes.allowConfigBasedIssuance // false) | tostring' "${WANT_ALLOW_CONFIG}"
  mv_expect_jq update "cloud rsa.minModulusSize updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.minModulusSize | tostring) // empty' "${WANT_RSA_MIN}"
  mv_expect_jq update "cloud rsa.maxModulusSize updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedKeyTypes[] | select(.rsa != null) | .rsa.maxModulusSize | tostring) // empty' "${WANT_RSA_MAX}"
  mv_expect_jq update "cloud ellipticCurve.signatureAlgorithm updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.allowedKeyTypes[] | select(.ellipticCurve != null) | .ellipticCurve.signatureAlgorithm) // empty' "${WANT_EC_ALG}"
  mv_expect_jq update "cloud caOptions.isCa updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.caOptions.isCa // false) | tostring' "${WANT_IS_CA}"
  mv_expect_jq update "cloud caOptions.maxIssuerPathLength updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.caOptions.maxIssuerPathLength | tostring) // empty' "${WANT_MAX_PATH}"
  mv_expect_jq update "cloud policyIds updated to new spec" "${CLOUD_JSON}" '[.issuancePolicy.baselineValues.policyIds[].objectIdPath] | tostring' "${WANT_POLICY_IDS}"
  mv_expect_jq update "cloud aiaOcspServers updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.aiaOcspServers // []) | tostring' "${WANT_OCSP}"
  mv_expect_jq update "cloud additionalExtensions objectIdPath updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.additionalExtensions[0].objectId.objectIdPath // empty) | tostring' "${WANT_EXT_ID}"
  mv_expect_jq update "cloud additionalExtensions critical updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.additionalExtensions[0].critical // false) | tostring' "${WANT_EXT_CRIT}"
  mv_expect_jq update "cloud additionalExtensions value updated to new spec" "${CLOUD_JSON}" '.issuancePolicy.baselineValues.additionalExtensions[0].value' "${WANT_EXT_VAL}"
  mv_expect_jq update "cloud keyUsage digitalSignature updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.keyUsage.baseKeyUsage.digitalSignature // false) | tostring' "${WANT_BASE_DIGITAL_SIG}"
  mv_expect_jq update "cloud keyUsage certSign updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.keyUsage.baseKeyUsage.certSign // false) | tostring' "${WANT_BASE_CERT_SIGN}"
  mv_expect_jq update "cloud keyUsage serverAuth updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.keyUsage.extendedKeyUsage.serverAuth // false) | tostring' "${WANT_EXT_SERVER_AUTH}"
  mv_expect_jq update "cloud unknownExtendedKeyUsages updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.baselineValues.keyUsage.unknownExtendedKeyUsages[0].objectIdPath // empty) | tostring' "${WANT_KEY_USAGE_UNKNOWN}"
  mv_expect_jq update "cloud allowSubjectPassthrough updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.identityConstraints.allowSubjectPassthrough // false) | tostring' "${WANT_SUBJ_PASS}"
  mv_expect_jq update "cloud allowSubjectAltNamesPassthrough updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.identityConstraints.allowSubjectAltNamesPassthrough // false) | tostring' "${WANT_ALT_PASS}"
  mv_expect_jq update "cloud celExpression.title updated to new spec" "${CLOUD_JSON}" '.issuancePolicy.identityConstraints.celExpression.title' "${WANT_CEL_TITLE}"
  mv_expect_jq update "cloud celExpression.expression updated to new spec" "${CLOUD_JSON}" '.issuancePolicy.identityConstraints.celExpression.expression' "${WANT_CEL_EXPR}"
  mv_expect_jq update "cloud passthrough knownExtensions updated to new spec" "${CLOUD_JSON}" '.issuancePolicy.passthroughExtensions.knownExtensions[0]' "${WANT_KNOWN_EXT}"
  mv_expect_jq update "cloud passthrough additionalExtensions updated to new spec" "${CLOUD_JSON}" '(.issuancePolicy.passthroughExtensions.additionalExtensions[0].objectIdPath // empty) | tostring' "${WANT_PASS_EXT_ID}"
  mv_expect_jq update "cloud publishingOptions.publishCaCert updated to new spec" "${CLOUD_JSON}" '(.publishingOptions.publishCaCert // false) | tostring' "${WANT_PUB_CERT}"
  mv_expect_jq update "cloud publishingOptions.publishCrl updated to new spec" "${CLOUD_JSON}" '(.publishingOptions.publishCrl // false) | tostring' "${WANT_PUB_CRL}"
  if [[ -n "${WANT_LABEL_ONE}" ]]; then
    mv_expect_jq update "cloud label-one matches spec" "${CLOUD_JSON}" '.labels["label-one"] // empty' "${WANT_LABEL_ONE}"
  fi

  mv_cli update gcloud-describe -- gcloud privateca pools describe "${POOL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady PrivateCACAPool "${POOL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete PrivateCACAPool "${POOL_K8S}" 300
mv_wait_http delete pool-gone "${POOL_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud privateca pools list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/caPools/${POOL_ID}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "ca pool removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "ca pool removed from gcloud list" FAIL cloud/delete-gcloud-list.json "ca pool still listed in gcloud output"
  fi
fi

# What GCP actually received for the ca pool over its whole life: exactly one create,
# one in-place update, one delete. No recreate, no spurious writes while steady.
mv_expect_audit delete audit-pool "caPools/${POOL_ID}" "CreateCaPool,UpdateCaPool,DeleteCaPool"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  : # Teardown dependencies here if any in future variants
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
