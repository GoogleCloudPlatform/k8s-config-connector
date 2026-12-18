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

# Human-style validation of the NetworkSecurityMirroringEndpointGroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/networksecuritymirroringendpointgroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: networksecuritymirroringendpointgroup-full test fixture)
#   FUNCTIONAL=0     skip functional checks (listing mirroring endpoint groups via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/networksecurity/v1alpha1/networksecuritymirroringendpointgroup/networksecuritymirroringendpointgroup-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init NetworkSecurityMirroringEndpointGroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixture
EG_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
RESOURCE_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
EG_ID="${RESOURCE_ID:-${EG_K8S}}"

LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
LOCATION="${LOCATION:-global}"

# Dependencies:
# The fixture references mirroringDeploymentGroup: projects/${projectId}/locations/global/mirroringDeploymentGroups/<dg-id>
# If dependencies.yaml is not in FIXTURE_DIR, provide the required ComputeNetwork and NetworkSecurityMirroringDeploymentGroup.
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
else
  DG_REF="$(grep -oE 'mirroringDeploymentGroups/[^"'\''[:space:]]+' "${CREATE}" | head -1 | sed 's#^mirroringDeploymentGroups/##' || true)"
  if [[ -z "${DG_REF}" ]]; then
    DG_REF="$(grep -A2 'mirroringDeploymentGroupRef:' "${CREATE}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
  fi
  DG_ID="${DG_REF:-my-dg-${MV_UNIQUE_ID}}"
  NET_ID="network-${MV_UNIQUE_ID}"

  cat <<EOF >"${MV_RUN_DIR}/rendered/dependencies.yaml"
apiVersion: compute.cnrm.cloud.google.com/v1beta1
kind: ComputeNetwork
metadata:
  name: ${NET_ID}
spec:
  autoCreateSubnetworks: false
---
apiVersion: networksecurity.cnrm.cloud.google.com/v1alpha1
kind: NetworkSecurityMirroringDeploymentGroup
metadata:
  name: ${DG_ID}
spec:
  projectRef:
    external: "projects/${GCP_PROJECT_ID}"
  location: ${LOCATION}
  networkRef:
    name: ${NET_ID}
EOF
  DEPS="${MV_RUN_DIR}/rendered/dependencies.yaml"
fi

DG_K8S="$(grep -A2 'kind:[[:space:]]*NetworkSecurityMirroringDeploymentGroup' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
DG_ID="${DG_K8S}"
NET_K8S="$(grep -A2 'kind:[[:space:]]*ComputeNetwork' "${DEPS}" 2>/dev/null | grep '^[[:space:]]*name:' | head -1 | awk '{print $2}' || true)"
NET_ID="${NET_K8S}"

EG_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/mirroringEndpointGroups"
EG_URL="${EG_BASE}/${EG_ID}"
EXPECTED_EG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/mirroringEndpointGroups/${EG_ID}"

DG_BASE="https://networksecurity.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/mirroringDeploymentGroups"
DG_URL="${DG_BASE}/${DG_ID}"
EXPECTED_DG_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/mirroringDeploymentGroups/${DG_ID}"

NET_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/${NET_ID}"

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
    if [[ -n "${EG_K8S:-}" ]]; then
      mv_kubectl get networksecuritymirroringendpointgroup "${EG_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityMirroringEndpointGroup "${EG_K8S}" 300
    fi
    if [[ -n "${DG_K8S:-}" ]]; then
      mv_kubectl get networksecuritymirroringdeploymentgroup "${DG_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup NetworkSecurityMirroringDeploymentGroup "${DG_K8S}" 300
    fi
    if [[ -n "${NET_K8S:-}" ]]; then
      mv_kubectl get computenetwork "${NET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ComputeNetwork "${NET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-eg GET "${EG_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (mirroring endpoint group gone)" PASS cloud/cleanup-leakcheck-eg.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (mirroring endpoint group gone)" FAIL cloud/cleanup-leakcheck-eg.json \
      "could not verify (HTTP ${code}); check manually: gcloud network-security mirroring-endpoint-groups describe ${EG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (mirroring endpoint group gone)" FAIL cloud/cleanup-leakcheck-eg.json \
      "HTTP ${code}; clean up manually: gcloud network-security mirroring-endpoint-groups delete ${EG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${DG_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-dg GET "${DG_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (mirroring deployment group gone)" PASS cloud/cleanup-leakcheck-dg.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (mirroring deployment group gone)" FAIL cloud/cleanup-leakcheck-dg.json \
        "could not verify (HTTP ${code}); check manually: gcloud network-security mirroring-deployment-groups describe ${DG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (mirroring deployment group gone)" FAIL cloud/cleanup-leakcheck-dg.json \
        "HTTP ${code}; clean up manually: gcloud network-security mirroring-deployment-groups delete ${DG_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${NET_ID:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-network GET "${NET_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (compute network gone)" PASS cloud/cleanup-leakcheck-network.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (compute network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "could not verify (HTTP ${code}); check manually: gcloud compute networks describe ${NET_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (compute network gone)" FAIL cloud/cleanup-leakcheck-network.json \
        "HTTP ${code}; clean up manually: gcloud compute networks delete ${NET_ID} --project=${GCP_PROJECT_ID} --quiet"
    fi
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
mv_enable_apis setup networksecurity.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${NET_K8S:-}" ]]; then
    mv_wait_ready deps ComputeNetwork "${NET_K8S}" 300
    mv_wait_http deps network "${NET_URL}" 200
  fi
  if [[ -n "${DG_K8S:-}" ]]; then
    mv_wait_ready deps NetworkSecurityMirroringDeploymentGroup "${DG_K8S}" 300
    mv_wait_http deps dg "${DG_URL}" 200
    mv_cli deps gcloud-describe-dg -- gcloud network-security mirroring-deployment-groups describe "${DG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create NetworkSecurityMirroringEndpointGroup "${EG_K8S}" 300
SNAP="$(mv_snapshot create NetworkSecurityMirroringEndpointGroup "${EG_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_LABELS="$(jq -S -c '.spec.labels // {}' "${SNAP}")"
WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"

mv_wait_http create eg "${EG_URL}" 200

mv_expect_jq create "cloud name matches expected identity" "${MV_RUN_DIR}/cloud/create-eg.json" '.name' "${EXPECTED_EG_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-eg.json" '.description' "${WANT_DESCRIPTION}"
fi
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-eg.json" '.type' "${WANT_TYPE}"
fi
mv_expect_jq create "cloud mirroringDeploymentGroup matches spec" "${MV_RUN_DIR}/cloud/create-eg.json" '.mirroringDeploymentGroup' "${EXPECTED_DG_NAME}"

if [[ "${WANT_LABELS}" != "{}" ]]; then
  GOT_LABELS="$(jq -S -c '.labels // {}' "${MV_RUN_DIR}/cloud/create-eg.json")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" cloud/create-eg.json
fi
mv_expect_jq create "cloud state is ACTIVE" "${MV_RUN_DIR}/cloud/create-eg.json" '.state' "ACTIVE"

# Describe via gcloud CLI
mv_cli create gcloud-describe-eg -- gcloud network-security mirroring-endpoint-groups describe "${EG_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-eg.txt" "${MV_RUN_DIR}/cloud/create-gcloud-eg.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-eg.json" '.name' "${EXPECTED_EG_NAME}"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "gcloud describe description matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-eg.json" '.description' "${WANT_DESCRIPTION}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list mirroring-endpoint-groups contains created endpoint group
  mv_cli create gcloud-list-eg -- gcloud network-security mirroring-endpoint-groups list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-eg.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_EG="$(jq -r --arg name "${EXPECTED_EG_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "gcloud list mirroring-endpoint-groups contains created endpoint group" "${EXPECTED_EG_NAME}" "${FOUND_EG}" cloud/create-gcloud-list.json

  # Functional check 2: parent mirroringDeploymentGroup reflects the connected endpoint group
  mv_rest create get-parent-dg GET "${DG_URL}" >/dev/null
  FOUND_EG_IN_DG="$(jq -r --arg name "${EXPECTED_EG_NAME}" '[.connectedEndpointGroups[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/create-get-parent-dg.json")"
  mv_expect_eq create "parent deployment group reflects connected endpoint group" "${EXPECTED_EG_NAME}" "${FOUND_EG_IN_DG}" cloud/create-get-parent-dg.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update NetworkSecurityMirroringEndpointGroup "${EG_K8S}" 300
  SNAP="$(mv_snapshot update NetworkSecurityMirroringEndpointGroup "${EG_K8S}")"
  WANT_UPDATED_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPDATED_LABELS="$(jq -S -c '.spec.labels // {}' "${SNAP}")"

  mv_wait_http update eg "${EG_URL}" 200
  if [[ -n "${WANT_UPDATED_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-eg.json" '.description' "${WANT_UPDATED_DESC}"
  fi
  if [[ "${WANT_UPDATED_LABELS}" != "{}" ]]; then
    GOT_UPDATED_LABELS="$(jq -S -c '.labels // {}' "${MV_RUN_DIR}/cloud/update-eg.json")"
    mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPDATED_LABELS}" "${GOT_UPDATED_LABELS}" cloud/update-eg.json
  fi
  mv_expect_jq update "cloud name unchanged" "${MV_RUN_DIR}/cloud/update-eg.json" '.name' "${EXPECTED_EG_NAME}"
  mv_expect_jq update "cloud mirroringDeploymentGroup unchanged" "${MV_RUN_DIR}/cloud/update-eg.json" '.mirroringDeploymentGroup' "${EXPECTED_DG_NAME}"
  if [[ -n "${WANT_TYPE}" ]]; then
    mv_expect_jq update "cloud type unchanged" "${MV_RUN_DIR}/cloud/update-eg.json" '.type' "${WANT_TYPE}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady NetworkSecurityMirroringEndpointGroup "${EG_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete NetworkSecurityMirroringEndpointGroup "${EG_K8S}" 300
mv_wait_http delete eg-gone "${EG_URL}" 404

EXPECTED_AUDIT="CreateMirroringEndpointGroup,DeleteMirroringEndpointGroup"
[[ -n "${UPDATE}" ]] && EXPECTED_AUDIT="CreateMirroringEndpointGroup,UpdateMirroringEndpointGroup,DeleteMirroringEndpointGroup"
mv_expect_audit delete audit-eg "mirroringEndpointGroups/${EG_ID}" "${EXPECTED_AUDIT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check 1: gcloud list mirroring-endpoint-groups no longer contains endpoint group
  mv_cli delete gcloud-list-eg -- gcloud network-security mirroring-endpoint-groups list --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-eg.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  FOUND_EG="$(jq -r --arg name "${EXPECTED_EG_NAME}" '[.[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "endpoint group removed from gcloud list" "" "${FOUND_EG}" cloud/delete-gcloud-list.json

  # Functional check 2: parent mirroringDeploymentGroup no longer reflects connected endpoint group
  mv_rest delete get-parent-dg GET "${DG_URL}" >/dev/null
  FOUND_EG_IN_DG="$(jq -r --arg name "${EXPECTED_EG_NAME}" '[.connectedEndpointGroups[]? | select(.name==$name)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-get-parent-dg.json")"
  mv_expect_eq delete "parent deployment group no longer reflects connected endpoint group" "" "${FOUND_EG_IN_DG}" cloud/delete-get-parent-dg.json
fi

# --- Phase: teardown ----------------------------------------------
if [[ -n "${DG_K8S:-}" ]]; then
  mv_delete teardown NetworkSecurityMirroringDeploymentGroup "${DG_K8S}" 300
  mv_wait_http teardown dg-gone "${DG_URL}" 404
fi
if [[ -n "${NET_K8S:-}" ]]; then
  mv_delete teardown ComputeNetwork "${NET_K8S}" 300
  mv_wait_http teardown network-gone "${NET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log "clean"
fi
