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

# Human-style validation of the AlloyDBCluster controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/alloydbcluster/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: hack/manual-validate/alloydbcluster/fixtures/direct)
#   FUNCTIONAL=1     run functional checks (gcloud describe/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/hack/manual-validate/alloydbcluster/fixtures/direct"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AlloyDBCluster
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

# Resource identifiers derived from fixture
CLUSTER_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='AlloyDBCluster'))")"
CLUSTER_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='AlloyDBCluster'))")"
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'us-central1') for d in docs if d and d.get('kind')=='AlloyDBCluster'))")"

ALLOYDB_API="https://alloydb.googleapis.com/v1beta/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CLUSTER_URL="${ALLOYDB_API}/clusters/${CLUSTER_ID}"
COMPUTE_API="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    # 1. Delete AlloyDBCluster
    mv_kubectl get alloydbcluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup AlloyDBCluster "${CLUSTER_K8S}" 900
    mv_wait_http cleanup wait-cluster-gone "${CLUSTER_URL}" 404 600

    # 2. Delete dependencies in reverse order if any
    if [[ -n "${DEPS}" ]]; then
      # Delete KMS keys / keyrings, compute resources, secrets if present in dependencies
      local kms_keys
      kms_keys="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='KMSCryptoKey']))")"
      for k in ${kms_keys}; do
        mv_kubectl get kmscryptokey "${k}" >/dev/null 2>&1 && mv_delete cleanup KMSCryptoKey "${k}" 300
      done
      local kms_rings
      kms_rings="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='KMSKeyRing']))")"
      for r in ${kms_rings}; do
        mv_kubectl get kmskeyring "${r}" >/dev/null 2>&1 && mv_delete cleanup KMSKeyRing "${r}" 300
      done
      local secrets
      secrets="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='Secret']))")"
      for s in ${secrets}; do
        mv_kubectl get secret "${s}" >/dev/null 2>&1 && mv_delete cleanup Secret "${s}" 300
      done
      local sncs
      sncs="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ServiceNetworkingConnection']))")"
      for snc in ${sncs}; do
        mv_kubectl get servicenetworkingconnection "${snc}" >/dev/null 2>&1 && mv_delete cleanup ServiceNetworkingConnection "${snc}" 300
      done
      local addrs
      addrs="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeAddress']))")"
      for addr in ${addrs}; do
        mv_kubectl get computeaddress "${addr}" >/dev/null 2>&1 && mv_delete cleanup ComputeAddress "${addr}" 300
      done
      local nets
      nets="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'])))")"
      for net in ${nets}; do
        mv_kubectl get computenetwork "${net}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${net}" 300
      done
    fi
  fi

  # Leak check in GCP via REST
  local code_cluster
  code_cluster="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"

  if [[ "${code_cluster}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (cluster gone)" PASS cloud/cleanup-leakcheck-cluster.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (cluster gone)" FAIL cloud/cleanup-leakcheck-cluster.json \
      "cluster=${code_cluster}; clean up manually: gcloud alloydb clusters delete ${CLUSTER_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup alloydb.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"

  # Wait for ComputeNetworks
  NETS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork']))")"
  for net in ${NETS}; do
    mv_wait_ready deps ComputeNetwork "${net}" 300
    mv_wait_http deps "net-${net}" "${COMPUTE_API}/global/networks/${net}" 200
  done

  # Wait for ComputeAddress if any
  ADDRS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeAddress']))")"
  for addr in ${ADDRS}; do
    mv_wait_ready deps ComputeAddress "${addr}" 300
  done

  # Wait for ServiceNetworkingConnection if any
  SNCS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ServiceNetworkingConnection']))")"
  for snc in ${SNCS}; do
    mv_wait_ready deps ServiceNetworkingConnection "${snc}" 600
  done
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AlloyDBCluster "${CLUSTER_K8S}" 900
SNAP="$(mv_snapshot create AlloyDBCluster "${CLUSTER_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create cluster "${CLUSTER_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-cluster.json"

# Check every spec field set in SNAP
# 1. pscConfig.pscEnabled
WANT_PSC_ENABLED="$(jq -r '.spec.pscConfig.pscEnabled // empty' "${SNAP}")"
if [[ -n "${WANT_PSC_ENABLED}" ]]; then
  mv_expect_jq create "cloud pscConfig.pscEnabled matches spec" "${CLOUD_JSON}" '(.pscConfig.pscEnabled // false | tostring)' "${WANT_PSC_ENABLED}"
fi

# 2. initialUser.user
WANT_USER="$(jq -r '.spec.initialUser.user // empty' "${SNAP}")"
if [[ -n "${WANT_USER}" ]]; then
  # Note: initialUser is not returned in GET /clusters, but we verify creation succeeded with initialUser
  mv_record create "initialUser.user set in spec" INFO "${SNAP#"${MV_RUN_DIR}"/}" "user=${WANT_USER}"
fi

# 3. continuousBackupConfig if present in create
WANT_CB_ENABLED="$(jq -r '.spec.continuousBackupConfig.enabled // empty' "${SNAP}")"
if [[ -n "${WANT_CB_ENABLED}" ]]; then
  mv_expect_jq create "cloud continuousBackupConfig.enabled matches spec" "${CLOUD_JSON}" '(.continuousBackupConfig.enabled // false | tostring)' "${WANT_CB_ENABLED}"
fi
WANT_CB_RECOVERY="$(jq -r '.spec.continuousBackupConfig.recoveryWindowDays // empty' "${SNAP}")"
if [[ -n "${WANT_CB_RECOVERY}" ]]; then
  mv_expect_jq create "cloud continuousBackupConfig.recoveryWindowDays matches spec" "${CLOUD_JSON}" '(.continuousBackupConfig.recoveryWindowDays // empty | tostring)' "${WANT_CB_RECOVERY}"
fi

# 4. automatedBackupPolicy if present
WANT_ABP_ENABLED="$(jq -r '.spec.automatedBackupPolicy.enabled // empty' "${SNAP}")"
if [[ -n "${WANT_ABP_ENABLED}" ]]; then
  mv_expect_jq create "cloud automatedBackupPolicy.enabled matches spec" "${CLOUD_JSON}" '(.automatedBackupPolicy.enabled // false | tostring)' "${WANT_ABP_ENABLED}"
fi

# 5. displayName if present
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CLOUD_JSON}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

# 6. subscriptionType if present
WANT_SUBSCRIPTION_TYPE="$(jq -r '.spec.subscriptionType // empty' "${SNAP}")"
if [[ -n "${WANT_SUBSCRIPTION_TYPE}" ]]; then
  mv_expect_jq create "cloud subscriptionType matches spec" "${CLOUD_JSON}" '.subscriptionType // empty' "${WANT_SUBSCRIPTION_TYPE}"
fi

# 7. dataplexConfig.enabled if present
WANT_DATAPLEX_ENABLED="$(jq -r 'if .spec.dataplexConfig | has("enabled") then (.spec.dataplexConfig.enabled | tostring) else empty end' "${SNAP}")"
if [[ -n "${WANT_DATAPLEX_ENABLED}" ]]; then
  mv_expect_jq create "cloud dataplexConfig.enabled matches spec" "${CLOUD_JSON}" '(.dataplexConfig.enabled // false | tostring)' "${WANT_DATAPLEX_ENABLED}"
fi

# Out-of-band CLI describe
mv_cli create gcloud-describe-cluster -- gcloud alloydb clusters describe "${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. State is READY in cloud describe
  mv_expect_jq create "cloud cluster state is READY" "${CLOUD_JSON}" '.state' "READY"

  # 2. Cluster appears in alloydb clusters list
  mv_cli create gcloud-list-clusters -- gcloud alloydb clusters list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${CLUSTER_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-clusters.txt"; then
    mv_record create "gcloud alloydb clusters list includes cluster" PASS cloud/create-gcloud-list-clusters.txt ""
  else
    mv_record create "gcloud alloydb clusters list includes cluster" FAIL cloud/create-gcloud-list-clusters.txt "cluster id not found in list"
  fi

  # 3. For PSC cluster: serviceOwnedProjectNumber is created
  if [[ "${WANT_PSC_ENABLED}" == "true" ]]; then
    SERVICE_OWNED_PROJ="$(jq -r '.pscConfig.serviceOwnedProjectNumber // empty' "${CLOUD_JSON}")"
    if [[ -n "${SERVICE_OWNED_PROJ}" && "${SERVICE_OWNED_PROJ}" != "null" ]]; then
      mv_record create "cloud pscConfig serviceOwnedProjectNumber populated" PASS cloud/create-cluster.json "${SERVICE_OWNED_PROJ}"
    else
      mv_record create "cloud pscConfig serviceOwnedProjectNumber populated" FAIL cloud/create-cluster.json "serviceOwnedProjectNumber missing"
    fi
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  # Wait up to 300s for cluster to finish initial creation settling (reconciling: false)
  mv_log "update: waiting for cluster to finish initial creation background settling"
  waited=0
  while [[ ${waited} -lt 300 ]]; do
    is_reconciling="$(jq -r '.reconciling // false' "${CLOUD_JSON}")"
    if [[ "${is_reconciling}" == "false" ]]; then
      break
    fi
    sleep 10
    waited=$((waited + 10))
    mv_rest update wait-create-settle GET "${CLUSTER_URL}" >/dev/null 2>&1
    cp "${MV_RUN_DIR}/cloud/update-wait-create-settle.json" "${CLOUD_JSON}"
  done

  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AlloyDBCluster "${CLUSTER_K8S}" 900
  SNAP="$(mv_snapshot update AlloyDBCluster "${CLUSTER_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update cluster "${CLUSTER_URL}" 200
  CLOUD_JSON="${MV_RUN_DIR}/cloud/update-cluster.json"

  # Check updated fields
  WANT_CB_ENABLED="$(jq -r '.spec.continuousBackupConfig.enabled // empty' "${SNAP}")"
  if [[ -n "${WANT_CB_ENABLED}" ]]; then
    mv_expect_jq update "cloud continuousBackupConfig.enabled updated" "${CLOUD_JSON}" '(.continuousBackupConfig.enabled // false | tostring)' "${WANT_CB_ENABLED}"
  fi
  WANT_CB_RECOVERY="$(jq -r '.spec.continuousBackupConfig.recoveryWindowDays // empty' "${SNAP}")"
  if [[ -n "${WANT_CB_RECOVERY}" ]]; then
    mv_expect_jq update "cloud continuousBackupConfig.recoveryWindowDays updated" "${CLOUD_JSON}" '(.continuousBackupConfig.recoveryWindowDays // empty | tostring)' "${WANT_CB_RECOVERY}"
  fi

  # Verify PSC is still enabled
  WANT_PSC_ENABLED="$(jq -r '.spec.pscConfig.pscEnabled // empty' "${SNAP}")"
  if [[ -n "${WANT_PSC_ENABLED}" ]]; then
    mv_expect_jq update "cloud pscConfig.pscEnabled intact" "${CLOUD_JSON}" '(.pscConfig.pscEnabled // false | tostring)' "${WANT_PSC_ENABLED}"
  fi

  # Check displayName if updated
  WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated" "${CLOUD_JSON}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
  fi

  # Check subscriptionType if present
  WANT_SUBSCRIPTION_TYPE="$(jq -r '.spec.subscriptionType // empty' "${SNAP}")"
  if [[ -n "${WANT_SUBSCRIPTION_TYPE}" ]]; then
    mv_expect_jq update "cloud subscriptionType matches spec" "${CLOUD_JSON}" '.subscriptionType // empty' "${WANT_SUBSCRIPTION_TYPE}"
  fi

  # Check dataplexConfig.enabled if updated/present
  WANT_DATAPLEX_ENABLED="$(jq -r 'if .spec.dataplexConfig | has("enabled") then (.spec.dataplexConfig.enabled | tostring) else empty end' "${SNAP}")"
  if [[ -n "${WANT_DATAPLEX_ENABLED}" ]]; then
    mv_expect_jq update "cloud dataplexConfig.enabled matches spec" "${CLOUD_JSON}" '(.dataplexConfig.enabled // false | tostring)' "${WANT_DATAPLEX_ENABLED}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe-cluster -- gcloud alloydb clusters describe "${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_expect_jq update "cloud cluster state is still READY" "${CLOUD_JSON}" '.state' "READY"
  fi
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP="$(mv_snapshot steady AlloyDBCluster "${CLUSTER_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AlloyDBCluster "${CLUSTER_K8S}" 900
mv_wait_http delete cluster-gone "${CLUSTER_URL}" 404 600

EXPECTED_AUDIT="CreateCluster,DeleteCluster"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateCluster,UpdateCluster,DeleteCluster"
fi
mv_expect_audit delete audit-cluster "clusters/${CLUSTER_ID}" "${EXPECTED_AUDIT}" 300

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-clusters-after-delete -- gcloud alloydb clusters list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${CLUSTER_ID}" "${MV_RUN_DIR}/cloud/delete-gcloud-list-clusters-after-delete.txt"; then
    mv_record delete "cluster removed from gcloud clusters list" FAIL cloud/delete-gcloud-list-clusters-after-delete.txt "found ${CLUSTER_ID} in list after delete"
  else
    mv_record delete "cluster removed from gcloud clusters list" PASS cloud/delete-gcloud-list-clusters-after-delete.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  local kms_keys
  kms_keys="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='KMSCryptoKey']))")"
  for k in ${kms_keys}; do
    mv_delete teardown KMSCryptoKey "${k}" 300
  done
  local kms_rings
  kms_rings="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='KMSKeyRing']))")"
  for r in ${kms_rings}; do
    mv_delete teardown KMSKeyRing "${r}" 300
  done
  local secrets
  secrets="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='Secret']))")"
  for s in ${secrets}; do
    mv_delete teardown Secret "${s}" 300
  done
  local sncs
  sncs="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ServiceNetworkingConnection']))")"
  for snc in ${sncs}; do
    mv_delete teardown ServiceNetworkingConnection "${snc}" 300
  done
  local addrs
  addrs="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeAddress']))")"
  for addr in ${addrs}; do
    mv_delete teardown ComputeAddress "${addr}" 300
  done
  local nets
  nets="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'])))")"
  for net in ${nets}; do
    mv_delete teardown ComputeNetwork "${net}" 300
    mv_wait_http teardown "net-${net}-gone" "${COMPUTE_API}/global/networks/${net}" 404 300
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
