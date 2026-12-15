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

# Human-style validation of the DataplexEncryptionConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataplexencryptionconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml
#                    (default: dataplexencryptionconfig-maximal test fixture)
#   FUNCTIONAL=1     run functional check (ListEncryptionConfigs via REST)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataplex/v1alpha1/dataplexencryptionconfig/dataplexencryptionconfig-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataplexEncryptionConfig

# Discover TEST_ORG_ID from project parent if not set.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID is required for DataplexEncryptionConfig; set it or run with an org-parented project"

echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

# Enhanced mv_wait_ready with periodic progress logging.
mv_wait_ready() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-300}" start json gen ogen ready reason msg elapsed
  start=$(date +%s)
  while :; do
    json="$(mv_kubectl get "${kind}" "${name}" -o json 2>/dev/null || echo '{}')"
    gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
    ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
    ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
    reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
    msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
    elapsed=$(($(date +%s) - start))
    if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready (gen ${gen})" PASS "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "after ${elapsed}s reason=${reason}"
      return 0
    fi
    if ((elapsed > timeout)); then
      mv_snapshot "${phase}" "${kind}" "${name}" >/dev/null
      mv_record "${phase}" "${kind}/${name} Ready" FAIL "k8s/${phase}-$(echo "${kind}" | tr 'A-Z' 'a-z')-${name}.yaml" "timeout ${timeout}s ready=${ready} gen=${gen} observed=${ogen} reason=${reason} msg=${msg}"
      return 1
    fi
    if ((elapsed % 15 == 0 && elapsed > 0)); then
      mv_log "waiting for ${kind}/${name} (elapsed ${elapsed}s, ready=${ready:-unknown}, gen=${gen:-unknown}, ogen=${ogen:-unknown}, reason=${reason:-none})..."
    fi
    sleep 5
  done
}

# Pre-render manifests.
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

# lib.sh mv_render substitutes ${TEST_ORG_ID} with "${TEST_ORG_ID}".
# In YAML values like organizations/${TEST_ORG_ID}, that produces organizations/"123".
# Strip redundant quotes.
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"
if [[ -n "${DEPS}" ]]; then
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${DEPS}"
fi

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"
fi

# Resource identifiers derived from fixture manifests.
CONFIG_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'europe-west2')")"
RESOURCE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or 'default')")"

SVC_ID_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="ServiceIdentity"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"
KEYRING_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="KMSKeyRing"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"
KEY_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="KMSCryptoKey"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"
IAM_K8S="$(python3 -c 'import yaml, sys; docs=[d for d in yaml.safe_load_all(open(sys.argv[1])) if d and d.get("kind")=="IAMPolicyMember"]; print(docs[0]["metadata"]["name"])' "${DEPS}")"

# DataplexEncryptionConfig is a non-deletable singleton per location in an organization.
# If the fixture's location is already occupied in GCP, find an available location.
REST_TOKEN="$(${MV_REST_TOKEN_CMD})"
CHECK_CODE="$(curl -s -o /dev/null -w "%{http_code}" -H "Authorization: Bearer ${REST_TOKEN}" \
  "https://dataplex.${LOCATION}.rep.googleapis.com/v1/organizations/${TEST_ORG_ID}/locations/${LOCATION}/encryptionConfigs/${RESOURCE_ID}" 2>/dev/null || echo "404")"
if [[ "${CHECK_CODE}" == "200" ]]; then
  mv_log "Location ${LOCATION} already has an EncryptionConfig (cannot be deleted or key modified); searching for an available location..."
  for candidate in europe-west4 us-east4 us-west2 us-west3 us-west4 asia-northeast1; do
    c="$(curl -s -o /dev/null -w "%{http_code}" -H "Authorization: Bearer ${REST_TOKEN}" \
      "https://dataplex.${candidate}.rep.googleapis.com/v1/organizations/${TEST_ORG_ID}/locations/${candidate}/encryptionConfigs/${RESOURCE_ID}" 2>/dev/null || echo "404")"
    if [[ "${c}" == "404" ]]; then
      mv_log "Selected available location: ${candidate}"
      sed -i "s/${LOCATION}/${candidate}/g" "${CREATE}" "${DEPS}"
      if [[ -n "${UPDATE}" ]]; then
        sed -i "s/${LOCATION}/${candidate}/g" "${UPDATE}"
      fi
      LOCATION="${candidate}"
      break
    fi
  done
fi

echo "location: ${LOCATION}" >>"${MV_RUN_DIR}/env.yaml"

DATAPLEX_URL="https://dataplex.${LOCATION}.rep.googleapis.com/v1"
CONFIG_URL="${DATAPLEX_URL}/organizations/${TEST_ORG_ID}/locations/${LOCATION}/encryptionConfigs/${RESOURCE_ID}"
LIST_URL="${DATAPLEX_URL}/organizations/${TEST_ORG_ID}/locations/${LOCATION}/encryptionConfigs"

KEYRING_URL="https://cloudkms.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}"
KEY_URL="${KEYRING_URL}/cryptoKeys/${KEY_K8S}"
EXPECTED_KEY_FULL="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/keyRings/${KEYRING_K8S}/cryptoKeys/${KEY_K8S}"
EXPECTED_NAME_FULL="organizations/${TEST_ORG_ID}/locations/${LOCATION}/encryptionConfigs/${RESOURCE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${CONFIG_K8S:-}" ]]; then
      mv_kubectl get dataplexencryptionconfig "${CONFIG_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup DataplexEncryptionConfig "${CONFIG_K8S}" 300
    fi
    if [[ -n "${IAM_K8S:-}" ]]; then
      mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
    fi
    if [[ -n "${KEY_K8S:-}" ]]; then
      mv_kubectl get kmscryptokey "${KEY_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup KMSCryptoKey "${KEY_K8S}" 300
    fi
    if [[ -n "${KEYRING_K8S:-}" ]]; then
      mv_kubectl get kmskeyring "${KEYRING_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup KMSKeyRing "${KEYRING_K8S}" 300
    fi
    if [[ -n "${SVC_ID_K8S:-}" ]]; then
      mv_kubectl get serviceidentity "${SVC_ID_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ServiceIdentity "${SVC_ID_K8S}" 300
    fi
  fi

  # Leak checks:
  # 1. DataplexEncryptionConfig is a non-deletable singleton per location in GCP.
  # Verify that the endpoint responds with HTTP 200.
  local code
  code="$(mv_rest cleanup leakcheck-encryptionconfig GET "${CONFIG_URL}")"
  if [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (singleton encryptionConfig intact in GCP)" PASS cloud/cleanup-leakcheck-encryptionconfig.json "HTTP 200 (singleton resource)"
  else
    mv_record cleanup "no leaked GCP resources (encryptionConfig endpoint check)" FAIL cloud/cleanup-leakcheck-encryptionconfig.json "HTTP ${code}"
  fi

  # 2. Cloud KMS KeyRings cannot be deleted in GCP. Check that it responds with 200.
  local code_kr
  code_kr="$(mv_rest cleanup leakcheck-keyring GET "${KEYRING_URL}")"
  if [[ "${code_kr}" == "200" ]]; then
    mv_record cleanup "KMS KeyRing intact (KMS resources are immutable/non-deletable in GCP)" PASS cloud/cleanup-leakcheck-keyring.json "HTTP 200"
  else
    mv_record cleanup "KMS KeyRing leakcheck" FAIL cloud/cleanup-leakcheck-keyring.json "HTTP ${code_kr}"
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
mv_enable_apis setup dataplex.googleapis.com cloudkms.googleapis.com serviceusage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ServiceIdentity "${SVC_ID_K8S}" 300
  mv_wait_ready deps KMSKeyRing "${KEYRING_K8S}" 300
  mv_wait_ready deps KMSCryptoKey "${KEY_K8S}" 300
  mv_wait_ready deps IAMPolicyMember "${IAM_K8S}" 300
  mv_wait_http deps kmskeyring "${KEYRING_URL}" 200
  mv_wait_http deps kmscryptokey "${KEY_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataplexEncryptionConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create DataplexEncryptionConfig "${CONFIG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"
WANT_RESOURCE_ID="$(jq -r '.spec.resourceID // "default"' "${SNAP}")"
WANT_METASTORE="$(jq -r '.spec.enableMetastoreEncryption // false' "${SNAP}")"

mv_wait_http create encryptionconfig "${CONFIG_URL}" 200
mv_expect_jq create "cloud location matches spec" "${MV_RUN_DIR}/cloud/create-encryptionconfig.json" '.name | split("/")[3]' "${WANT_LOCATION}"
mv_expect_jq create "cloud organization matches spec" "${MV_RUN_DIR}/cloud/create-encryptionconfig.json" '.name | split("/")[1]' "${TEST_ORG_ID}"
mv_expect_jq create "cloud resourceID matches spec" "${MV_RUN_DIR}/cloud/create-encryptionconfig.json" '.name | split("/")[5]' "${WANT_RESOURCE_ID}"
mv_expect_jq create "cloud key matches spec" "${MV_RUN_DIR}/cloud/create-encryptionconfig.json" '.key' "${EXPECTED_KEY_FULL}"
mv_expect_jq create "cloud enableMetastoreEncryption matches spec" "${MV_RUN_DIR}/cloud/create-encryptionconfig.json" '.enableMetastoreEncryption' "${WANT_METASTORE}"

mv_record create "gcloud dataplex describe" INFO "" "gcloud has no CLI surface for dataplex encryption-configs; verified via raw REST and ListEncryptionConfigs"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_rest create list-encryptionconfigs GET "${LIST_URL}"
  mv_expect_jq create "functional check: list encryptionConfigs includes resource" \
    "${MV_RUN_DIR}/cloud/create-list-encryptionconfigs.json" \
    '[(.encryptionConfigs[]? | select(.name=="'"${EXPECTED_NAME_FULL}"'"))] | length' "1"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DataplexEncryptionConfig "${CONFIG_K8S}" 300
  SNAP="$(mv_snapshot update DataplexEncryptionConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update encryptionconfig "${CONFIG_URL}" 200
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture (key is immutable; enableMetastoreEncryption is enabled by default and cannot be disabled in GCP)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataplexEncryptionConfig "${CONFIG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataplexEncryptionConfig "${CONFIG_K8S}" 300

# Cloud Audit Logs check
# DataplexEncryptionConfig is an organization-scoped resource (organizations/{org}/locations/{loc}/encryptionConfigs/default).
# Activity audit logs for organization-scoped resources reside in the organization log bucket,
# which may not be visible in project-scoped audit logs when using project credentials.
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"encryptionConfigs\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on encryptionConfigs" "CreateEncryptionConfig" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "audit log write calls on encryptionConfigs" INFO "cloud/delete-audit.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${IAM_K8S:-}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
fi
if [[ -n "${KEY_K8S:-}" ]]; then
  mv_delete teardown KMSCryptoKey "${KEY_K8S}" 300
fi
if [[ -n "${KEYRING_K8S:-}" ]]; then
  mv_delete teardown KMSKeyRing "${KEYRING_K8S}" 300
fi
if [[ -n "${SVC_ID_K8S:-}" ]]; then
  mv_delete teardown ServiceIdentity "${SVC_ID_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
