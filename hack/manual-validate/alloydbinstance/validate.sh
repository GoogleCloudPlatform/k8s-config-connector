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

# Human-style validation of the AlloyDBInstance controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/alloydbinstance/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/alloydb/v1beta1/alloydbinstance/alloydbinstancepsc)
#   FUNCTIONAL=1     run functional checks (gcloud describe/list, PSC verification)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/alloydb/v1beta1/alloydbinstance/alloydbinstancepsc"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AlloyDBInstance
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
INST_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='AlloyDBInstance'))")"
INST_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='AlloyDBInstance'))")"
CLUSTER_REF_NAME="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); inst=next(d for d in docs if d and d.get('kind')=='AlloyDBInstance'); print(inst.get('spec',{}).get('clusterRef',{}).get('name',''))")"

CLUSTER_K8S=""
CLUSTER_ID=""
LOCATION="europe-west1"
if [[ -n "${DEPS}" ]]; then
  CLUSTER_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); cluster=next((d for d in docs if d and d.get('kind')=='AlloyDBCluster'), None); print(cluster['metadata']['name'] if cluster else '')")"
  CLUSTER_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); cluster=next((d for d in docs if d and d.get('kind')=='AlloyDBCluster'), None); print(cluster.get('spec',{}).get('resourceID', cluster['metadata']['name']) if cluster else '')")"
  LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); cluster=next((d for d in docs if d and d.get('kind')=='AlloyDBCluster'), None); print(cluster.get('spec',{}).get('location', 'europe-west1') if cluster else 'europe-west1')")"
fi
CLUSTER_ID="${CLUSTER_ID:-${CLUSTER_REF_NAME}}"
CLUSTER_K8S="${CLUSTER_K8S:-${CLUSTER_REF_NAME}}"

ALLOYDB_API="https://alloydb.googleapis.com/v1beta/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
CLUSTER_URL="${ALLOYDB_API}/clusters/${CLUSTER_ID}"
INST_URL="${CLUSTER_URL}/instances/${INST_ID}"
COMPUTE_API="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    # 1. Delete AlloyDBInstance first (clusters cannot be deleted if instances exist)
    mv_kubectl get alloydbinstance "${INST_K8S}" >/dev/null 2>&1 && mv_delete cleanup AlloyDBInstance "${INST_K8S}" 900
    # Wait for instance to be deleted in GCP REST before attempting cluster delete
    mv_wait_http cleanup wait-instance-gone "${INST_URL}" 404 900

    # 2. Delete AlloyDBCluster
    if [[ -n "${CLUSTER_K8S}" ]]; then
      mv_kubectl get alloydbcluster "${CLUSTER_K8S}" >/dev/null 2>&1 && mv_delete cleanup AlloyDBCluster "${CLUSTER_K8S}" 600
      mv_wait_http cleanup wait-cluster-gone "${CLUSTER_URL}" 404 600
    fi

    # 3. Delete other dependencies in reverse order
    if [[ -n "${DEPS}" ]]; then
      # Delete NetworkAttachments first (before subnets/networks)
      local nas
      nas="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetworkAttachment'])))")"
      for na in ${nas}; do
        mv_kubectl get computenetworkattachment "${na}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetworkAttachment "${na}" 300
      done
      # Delete ServiceNetworkingConnection if any
      local sncs
      sncs="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ServiceNetworkingConnection']))")"
      for snc in ${sncs}; do
        mv_kubectl get servicenetworkingconnection "${snc}" >/dev/null 2>&1 && mv_delete cleanup ServiceNetworkingConnection "${snc}" 300
      done
      # Delete ComputeAddress if any
      local addrs
      addrs="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeAddress']))")"
      for addr in ${addrs}; do
        mv_kubectl get computeaddress "${addr}" >/dev/null 2>&1 && mv_delete cleanup ComputeAddress "${addr}" 300
      done
      # Delete Subnetworks
      local subnets
      subnets="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeSubnetwork'])))")"
      for sn in ${subnets}; do
        mv_kubectl get computesubnetwork "${sn}" >/dev/null 2>&1 && mv_delete cleanup ComputeSubnetwork "${sn}" 300
      done
      # Delete Networks
      local nets
      nets="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'])))")"
      for net in ${nets}; do
        mv_kubectl get computenetwork "${net}" >/dev/null 2>&1 && mv_delete cleanup ComputeNetwork "${net}" 300
      done
    fi
  fi

  # Leak check in GCP via REST
  local code_inst code_cluster
  code_inst="$(mv_rest cleanup leakcheck-instance GET "${INST_URL}")"
  code_cluster="404"
  if [[ -n "${CLUSTER_ID}" ]]; then
    code_cluster="$(mv_rest cleanup leakcheck-cluster GET "${CLUSTER_URL}")"
  fi

  if [[ "${code_inst}" == "404" && "${code_cluster}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (instance and cluster gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (instance and cluster gone)" FAIL cloud/cleanup-leakcheck-instance.json \
      "instance=${code_inst} cluster=${code_cluster}; clean up manually: gcloud alloydb instances delete ${INST_ID} --cluster=${CLUSTER_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup alloydb.googleapis.com compute.googleapis.com servicenetworking.googleapis.com logging.googleapis.com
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

  # Wait for ComputeSubnetworks
  SUBNETS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeSubnetwork']))")"
  for sn in ${SUBNETS}; do
    mv_wait_ready deps ComputeSubnetwork "${sn}" 300
    mv_wait_http deps "subnet-${sn}" "${COMPUTE_API}/regions/${LOCATION}/subnetworks/${sn}" 200
  done

  # Wait for ComputeNetworkAttachments
  NAS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetworkAttachment']))")"
  for na in ${NAS}; do
    mv_wait_ready deps ComputeNetworkAttachment "${na}" 300
    mv_wait_http deps "na-${na}" "${COMPUTE_API}/regions/${LOCATION}/networkAttachments/${na}" 200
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

  # Wait for AlloyDBCluster
  if [[ -n "${CLUSTER_K8S}" ]]; then
    mv_wait_ready deps AlloyDBCluster "${CLUSTER_K8S}" 900
    mv_wait_http deps cluster "${CLUSTER_URL}" 200
    mv_cli deps gcloud-describe-cluster -- gcloud alloydb clusters describe "${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AlloyDBInstance "${INST_K8S}" 900
SNAP="$(mv_snapshot create AlloyDBInstance "${INST_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create instance "${INST_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-instance.json"

# Check every spec field set in SNAP
WANT_CPU="$(jq -r '.spec.machineConfig.cpuCount // empty' "${SNAP}")"
if [[ -n "${WANT_CPU}" ]]; then
  mv_expect_jq create "cloud machineConfig.cpuCount matches spec" "${CLOUD_JSON}" '.machineConfig.cpuCount' "${WANT_CPU}"
fi

WANT_AVAIL="$(jq -r '.spec.availabilityType // empty' "${SNAP}")"
if [[ -n "${WANT_AVAIL}" ]]; then
  mv_expect_jq create "cloud availabilityType matches spec" "${CLOUD_JSON}" '.availabilityType' "${WANT_AVAIL}"
fi

# Client connection config fields
if jq -e '.spec.clientConnectionConfig.requireConnectors != null' "${SNAP}" >/dev/null 2>&1; then
  WANT_REQ_CONN="$(jq -r '.spec.clientConnectionConfig.requireConnectors | tostring' "${SNAP}")"
  mv_expect_jq create "cloud clientConnectionConfig.requireConnectors matches spec" "${CLOUD_JSON}" '(.clientConnectionConfig.requireConnectors // false | tostring)' "${WANT_REQ_CONN}"
fi

WANT_SSL_MODE="$(jq -r '.spec.clientConnectionConfig.sslConfig.sslMode // empty' "${SNAP}")"
if [[ -n "${WANT_SSL_MODE}" ]]; then
  mv_expect_jq create "cloud clientConnectionConfig.sslConfig.sslMode matches spec" "${CLOUD_JSON}" '.clientConnectionConfig.sslConfig.sslMode' "${WANT_SSL_MODE}"
fi

WANT_CA_SOURCE="$(jq -r '.spec.clientConnectionConfig.sslConfig.caSource // empty' "${SNAP}")"
if [[ -n "${WANT_CA_SOURCE}" ]]; then
  # Note: Real GCP defaults caSource to CA_SOURCE_MANAGED on the server and omits it from GET responses.
  CLOUD_CA="$(jq -r '.clientConnectionConfig.sslConfig.caSource // empty' "${CLOUD_JSON}")"
  if [[ "${CLOUD_CA}" == "${WANT_CA_SOURCE}" || ( -z "${CLOUD_CA}" && "${WANT_CA_SOURCE}" == "CA_SOURCE_MANAGED" ) ]]; then
    mv_record create "cloud clientConnectionConfig.sslConfig.caSource matches spec" PASS cloud/create-instance.json "${CLOUD_CA:-CA_SOURCE_MANAGED (omitted by GET)}"
  else
    mv_record create "cloud clientConnectionConfig.sslConfig.caSource matches spec" FAIL cloud/create-instance.json "want ${WANT_CA_SOURCE}, got '${CLOUD_CA}'"
  fi
fi

# PSC fields
WANT_PSC_DNS="$(jq -r '.spec.pscInstanceConfig.pscAutoDNSState // empty' "${SNAP}")"
if [[ -n "${WANT_PSC_DNS}" ]]; then
  mv_expect_jq create "cloud pscAutoDnsState matches spec" "${CLOUD_JSON}" '.pscInstanceConfig.pscAutoDnsState' "${WANT_PSC_DNS}"
fi

WANT_PSC_POLICY="$(jq -r '.spec.pscInstanceConfig.pscAutoConnectionPolicyState // empty' "${SNAP}")"
if [[ -n "${WANT_PSC_POLICY}" ]]; then
  mv_expect_jq create "cloud pscAutoConnectionPolicyState matches spec" "${CLOUD_JSON}" '.pscInstanceConfig.pscAutoConnectionPolicyState' "${WANT_PSC_POLICY}"
fi

# Compare PSC auto connections
WANT_CONNS_LEN="$(jq -r '.spec.pscInstanceConfig.pscAutoConnections | length // 0' "${SNAP}")"
if [[ "${WANT_CONNS_LEN}" != "0" ]]; then
  mv_expect_jq create "cloud pscAutoConnections count matches spec" "${CLOUD_JSON}" '.pscInstanceConfig.pscAutoConnections | length' "${WANT_CONNS_LEN}"
  WANT_CP="$(jq -r '.spec.pscInstanceConfig.pscAutoConnections[0].consumerProjectRef.external // empty' "${SNAP}")"
  if [[ -n "${WANT_CP}" ]]; then
    CLOUD_CP="$(jq -r '.pscInstanceConfig.pscAutoConnections[0].consumerProject // empty' "${CLOUD_JSON}")"
    if [[ "${CLOUD_CP}" == "${WANT_CP}" || "${CLOUD_CP}" == "${GCP_PROJECT_NUMBER}" ]]; then
      mv_record create "cloud pscAutoConnections[0].consumerProject matches spec" PASS cloud/create-instance.json "${CLOUD_CP}"
    else
      mv_record create "cloud pscAutoConnections[0].consumerProject matches spec" FAIL cloud/create-instance.json "want ${WANT_CP} or ${GCP_PROJECT_NUMBER}, got ${CLOUD_CP}"
    fi
  fi
  WANT_CN_NAME="$(jq -r '.spec.pscInstanceConfig.pscAutoConnections[0].consumerNetworkRef.name // empty' "${SNAP}")"
  if [[ -n "${WANT_CN_NAME}" ]]; then
    CLOUD_CN="$(jq -r '.pscInstanceConfig.pscAutoConnections[0].consumerNetwork // empty' "${CLOUD_JSON}")"
    if [[ "${CLOUD_CN}" == *"/${WANT_CN_NAME}" ]]; then
      mv_record create "cloud pscAutoConnections[0].consumerNetwork matches spec" PASS cloud/create-instance.json "${CLOUD_CN}"
    else
      mv_record create "cloud pscAutoConnections[0].consumerNetwork matches spec" FAIL cloud/create-instance.json "want ends with /${WANT_CN_NAME}, got ${CLOUD_CN}"
    fi
  fi
fi

# Compare PSC interface configs
WANT_IF_LEN="$(jq -r '.spec.pscInstanceConfig.pscInterfaceConfigs | length // 0' "${SNAP}")"
if [[ "${WANT_IF_LEN}" != "0" ]]; then
  mv_expect_jq create "cloud pscInterfaceConfigs count matches spec" "${CLOUD_JSON}" '.pscInstanceConfig.pscInterfaceConfigs | length' "${WANT_IF_LEN}"
  WANT_NA_NAME="$(jq -r '.spec.pscInstanceConfig.pscInterfaceConfigs[0].networkAttachmentResourceRef.name // empty' "${SNAP}")"
  if [[ -n "${WANT_NA_NAME}" ]]; then
    CLOUD_NA="$(jq -r '.pscInstanceConfig.pscInterfaceConfigs[0].networkAttachmentResource // empty' "${CLOUD_JSON}")"
    if [[ "${CLOUD_NA}" == *"/${WANT_NA_NAME}" ]]; then
      mv_record create "cloud pscInterfaceConfigs[0].networkAttachmentResource matches spec" PASS cloud/create-instance.json "${CLOUD_NA}"
    else
      mv_record create "cloud pscInterfaceConfigs[0].networkAttachmentResource matches spec" FAIL cloud/create-instance.json "want ends with /${WANT_NA_NAME}, got ${CLOUD_NA}"
    fi
  fi
fi

# Allowed consumer projects if present in create
WANT_PROJS_LEN="$(jq -r '.spec.pscInstanceConfig.allowedConsumerProjectRefs | length // 0' "${SNAP}")"
if [[ "${WANT_PROJS_LEN}" != "0" ]]; then
  WANT_PROJ="$(jq -r '[.spec.pscInstanceConfig.allowedConsumerProjectRefs[]?.external // empty] | sort | join(",")' "${SNAP}")"
  CLOUD_PROJ="$(jq -r '[.pscInstanceConfig.allowedConsumerProjects[]? | sub("^projects/"; "")] | sort | join(",")' "${CLOUD_JSON}")"
  if [[ "${CLOUD_PROJ}" == "${WANT_PROJ}" || "${CLOUD_PROJ}" == "${GCP_PROJECT_NUMBER}" ]]; then
    mv_record create "cloud allowedConsumerProjects matches spec" PASS cloud/create-instance.json "${CLOUD_PROJ}"
  else
    mv_record create "cloud allowedConsumerProjects matches spec" FAIL cloud/create-instance.json "want ${WANT_PROJ} or ${GCP_PROJECT_NUMBER}, got ${CLOUD_PROJ}"
  fi
fi

# Out-of-band CLI describe
mv_cli create gcloud-describe-instance -- gcloud alloydb instances describe "${INST_ID}" --cluster="${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true

# Functional checks
if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. State is READY in gcloud describe
  mv_expect_jq create "gcloud describe state is READY" "${CLOUD_JSON}" '.state' "READY"

  # 2. Instance appears in cluster instances list
  mv_cli create gcloud-list-instances -- gcloud alloydb instances list --cluster="${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${INST_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-instances.txt"; then
    mv_record create "gcloud alloydb instances list includes instance" PASS cloud/create-gcloud-list-instances.txt ""
  else
    mv_record create "gcloud alloydb instances list includes instance" FAIL cloud/create-gcloud-list-instances.txt "instance id not found in list"
  fi

  # 3. For PSC instance: serviceAttachmentLink is created
  if [[ "${WANT_IF_LEN}" != "0" || "${WANT_CONNS_LEN}" != "0" ]]; then
    SA_LINK="$(jq -r '.pscInstanceConfig.serviceAttachmentLink // empty' "${CLOUD_JSON}")"
    if [[ "${SA_LINK}" =~ serviceAttachments/ ]]; then
      mv_record create "cloud pscInstanceConfig serviceAttachmentLink created" PASS cloud/create-instance.json "${SA_LINK}"
    else
      mv_record create "cloud pscInstanceConfig serviceAttachmentLink created" FAIL cloud/create-instance.json "missing or invalid: ${SA_LINK}"
    fi

    DNS_ENABLED="$(jq -r '.pscInstanceInfo.effectivePscAutoDnsEnabled // empty' "${CLOUD_JSON}")"
    mv_record create "cloud pscInstanceInfo effectivePscAutoDnsEnabled is active" INFO cloud/create-instance.json "effectivePscAutoDnsEnabled=${DNS_ENABLED}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  # Wait up to 300s for instance to finish initial creation settling (reconciling: false)
  mv_log "update: waiting for instance to finish initial creation background settling"
  waited=0
  while [[ ${waited} -lt 300 ]]; do
    is_reconciling="$(jq -r '.reconciling // false' "${CLOUD_JSON}")"
    if [[ "${is_reconciling}" == "false" ]]; then
      break
    fi
    sleep 10
    waited=$((waited + 10))
    mv_rest update wait-create-settle GET "${INST_URL}" >/dev/null 2>&1
    cp "${MV_RUN_DIR}/cloud/update-wait-create-settle.json" "${CLOUD_JSON}"
  done

  mv_apply update "${UPDATE}"
  sleep 2
  # AlloyDB PSC configuration updates are long-running operations in GCP (~13-15 min)
  mv_wait_ready update AlloyDBInstance "${INST_K8S}" 1200
  SNAP="$(mv_snapshot update AlloyDBInstance "${INST_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update instance "${INST_URL}" 200
  CLOUD_JSON="${MV_RUN_DIR}/cloud/update-instance.json"

  # Check updated fields
  WANT_PSC_DNS="$(jq -r '.spec.pscInstanceConfig.pscAutoDNSState // empty' "${SNAP}")"
  if [[ -n "${WANT_PSC_DNS}" ]]; then
    mv_expect_jq update "cloud pscAutoDnsState updated" "${CLOUD_JSON}" '.pscInstanceConfig.pscAutoDnsState' "${WANT_PSC_DNS}"
  fi

  WANT_PSC_POLICY="$(jq -r '.spec.pscInstanceConfig.pscAutoConnectionPolicyState // empty' "${SNAP}")"
  if [[ -n "${WANT_PSC_POLICY}" ]]; then
    mv_expect_jq update "cloud pscAutoConnectionPolicyState updated" "${CLOUD_JSON}" '.pscInstanceConfig.pscAutoConnectionPolicyState' "${WANT_PSC_POLICY}"
  fi

  WANT_PROJS_LEN="$(jq -r '.spec.pscInstanceConfig.allowedConsumerProjectRefs | length // 0' "${SNAP}")"
  if [[ "${WANT_PROJS_LEN}" != "0" ]]; then
    WANT_PROJ="$(jq -r '[.spec.pscInstanceConfig.allowedConsumerProjectRefs[]?.external // empty] | sort | join(",")' "${SNAP}")"
    CLOUD_PROJ="$(jq -r '[.pscInstanceConfig.allowedConsumerProjects[]? | sub("^projects/"; "")] | sort | join(",")' "${CLOUD_JSON}")"
    if [[ "${CLOUD_PROJ}" == "${WANT_PROJ}" || "${CLOUD_PROJ}" == "${GCP_PROJECT_NUMBER}" ]]; then
      mv_record update "cloud allowedConsumerProjects updated" PASS cloud/update-instance.json "${CLOUD_PROJ}"
    else
      mv_record update "cloud allowedConsumerProjects updated" FAIL cloud/update-instance.json "want ${WANT_PROJ} or ${GCP_PROJECT_NUMBER}, got ${CLOUD_PROJ}"
    fi
  fi

  WANT_CONNS_LEN="$(jq -r '.spec.pscInstanceConfig.pscAutoConnections | length // 0' "${SNAP}")"
  if [[ "${WANT_CONNS_LEN}" != "0" ]]; then
    mv_expect_jq update "cloud pscAutoConnections count updated" "${CLOUD_JSON}" '.pscInstanceConfig.pscAutoConnections | length' "${WANT_CONNS_LEN}"
    WANT_CN2_NAME="$(jq -r '.spec.pscInstanceConfig.pscAutoConnections[1].consumerNetworkRef.name // empty' "${SNAP}")"
    if [[ -n "${WANT_CN2_NAME}" ]]; then
      CLOUD_CN2="$(jq -r '.pscInstanceConfig.pscAutoConnections[1].consumerNetwork // empty' "${CLOUD_JSON}")"
      if [[ "${CLOUD_CN2}" == *"/${WANT_CN2_NAME}" ]]; then
        mv_record update "cloud pscAutoConnections[1].consumerNetwork matches spec" PASS cloud/update-instance.json "${CLOUD_CN2}"
      else
        mv_record update "cloud pscAutoConnections[1].consumerNetwork matches spec" FAIL cloud/update-instance.json "want ends with /${WANT_CN2_NAME}, got ${CLOUD_CN2}"
      fi
    fi
  fi

  WANT_IF_LEN="$(jq -r '.spec.pscInstanceConfig.pscInterfaceConfigs | length // 0' "${SNAP}")"
  if [[ "${WANT_IF_LEN}" != "0" ]]; then
    WANT_NA_NAME="$(jq -r '.spec.pscInstanceConfig.pscInterfaceConfigs[0].networkAttachmentResourceRef.name // empty' "${SNAP}")"
    if [[ -n "${WANT_NA_NAME}" ]]; then
      CLOUD_NA="$(jq -r '.pscInstanceConfig.pscInterfaceConfigs[0].networkAttachmentResource // empty' "${CLOUD_JSON}")"
      if [[ "${CLOUD_NA}" == *"/${WANT_NA_NAME}" ]]; then
        mv_record update "cloud pscInterfaceConfigs[0].networkAttachmentResource updated" PASS cloud/update-instance.json "${CLOUD_NA}"
      else
        mv_record update "cloud pscInterfaceConfigs[0].networkAttachmentResource updated" FAIL cloud/update-instance.json "want ends with /${WANT_NA_NAME}, got ${CLOUD_NA}"
      fi
    fi
  fi

  WANT_CPU="$(jq -r '.spec.machineConfig.cpuCount // empty' "${SNAP}")"
  if [[ -n "${WANT_CPU}" ]]; then
    mv_expect_jq update "cloud machineConfig.cpuCount matches spec" "${CLOUD_JSON}" '.machineConfig.cpuCount' "${WANT_CPU}"
  fi

  # Check updated client connection config fields
  if jq -e '.spec.clientConnectionConfig.requireConnectors != null' "${SNAP}" >/dev/null 2>&1; then
    WANT_REQ_CONN="$(jq -r '.spec.clientConnectionConfig.requireConnectors | tostring' "${SNAP}")"
    mv_expect_jq update "cloud clientConnectionConfig.requireConnectors updated" "${CLOUD_JSON}" '(.clientConnectionConfig.requireConnectors // false | tostring)' "${WANT_REQ_CONN}"
  fi

  WANT_SSL_MODE="$(jq -r '.spec.clientConnectionConfig.sslConfig.sslMode // empty' "${SNAP}")"
  if [[ -n "${WANT_SSL_MODE}" ]]; then
    mv_expect_jq update "cloud clientConnectionConfig.sslConfig.sslMode updated" "${CLOUD_JSON}" '.clientConnectionConfig.sslConfig.sslMode' "${WANT_SSL_MODE}"
  fi

  WANT_CA_SOURCE="$(jq -r '.spec.clientConnectionConfig.sslConfig.caSource // empty' "${SNAP}")"
  if [[ -n "${WANT_CA_SOURCE}" ]]; then
    # Note: Real GCP defaults caSource to CA_SOURCE_MANAGED on the server and omits it from GET responses.
    CLOUD_CA="$(jq -r '.clientConnectionConfig.sslConfig.caSource // empty' "${CLOUD_JSON}")"
    if [[ "${CLOUD_CA}" == "${WANT_CA_SOURCE}" || ( -z "${CLOUD_CA}" && "${WANT_CA_SOURCE}" == "CA_SOURCE_MANAGED" ) ]]; then
      mv_record update "cloud clientConnectionConfig.sslConfig.caSource updated" PASS cloud/update-instance.json "${CLOUD_CA:-CA_SOURCE_MANAGED (omitted by GET)}"
    else
      mv_record update "cloud clientConnectionConfig.sslConfig.caSource updated" FAIL cloud/update-instance.json "want ${WANT_CA_SOURCE}, got '${CLOUD_CA}'"
    fi
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe-instance -- gcloud alloydb instances describe "${INST_ID}" --cluster="${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
    mv_expect_jq update "gcloud describe state is still READY" "${CLOUD_JSON}" '.state' "READY"
  fi
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP="$(mv_snapshot steady AlloyDBInstance "${INST_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AlloyDBInstance "${INST_K8S}" 900
mv_wait_http delete instance-gone "${INST_URL}" 404 900

EXPECTED_AUDIT="CreateInstance,DeleteInstance"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateInstance,UpdateInstance,DeleteInstance"
fi
mv_expect_audit delete audit-instance "instances/${INST_ID}" "${EXPECTED_AUDIT}" 300

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-instances-after-delete -- gcloud alloydb instances list --cluster="${CLUSTER_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if grep -q "${INST_ID}" "${MV_RUN_DIR}/cloud/delete-gcloud-list-instances-after-delete.txt"; then
    mv_record delete "instance removed from gcloud instances list" FAIL cloud/delete-gcloud-list-instances-after-delete.txt "found ${INST_ID} in list after delete"
  else
    mv_record delete "instance removed from gcloud instances list" PASS cloud/delete-gcloud-list-instances-after-delete.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${CLUSTER_K8S}" ]]; then
  mv_delete teardown AlloyDBCluster "${CLUSTER_K8S}" 600
  mv_wait_http teardown cluster-gone "${CLUSTER_URL}" 404 600
fi

if [[ -n "${DEPS}" ]]; then
  # Network attachments
  NAS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetworkAttachment'])))")"
  for na in ${NAS}; do
    mv_delete teardown ComputeNetworkAttachment "${na}" 300
    mv_wait_http teardown "na-${na}-gone" "${COMPUTE_API}/regions/${LOCATION}/networkAttachments/${na}" 404 300
  done

  # ServiceNetworkingConnection
  SNCS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ServiceNetworkingConnection']))")"
  for snc in ${SNCS}; do
    mv_delete teardown ServiceNetworkingConnection "${snc}" 300
  done

  # ComputeAddress
  ADDRS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeAddress']))")"
  for addr in ${ADDRS}; do
    mv_delete teardown ComputeAddress "${addr}" 300
  done

  # Subnetworks
  SUBNETS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeSubnetwork'])))")"
  for sn in ${SUBNETS}; do
    mv_delete teardown ComputeSubnetwork "${sn}" 300
    mv_wait_http teardown "subnet-${sn}-gone" "${COMPUTE_API}/regions/${LOCATION}/subnetworks/${sn}" 404 300
  done

  # Networks
  NETS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(reversed([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork'])))")"
  for net in ${NETS}; do
    mv_delete teardown ComputeNetwork "${net}" 300
    mv_wait_http teardown "net-${net}-gone" "${COMPUTE_API}/global/networks/${net}" 404 300
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
