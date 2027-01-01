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

# Human-style validation of the VertexAIFeaturestore controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vertexaifeaturestore/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the vertexaifeaturestore basic test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/vertexai/v1alpha1/vertexaifeaturestore/featurestore-basic}"

mv_init VertexAIFeaturestore
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# K8s object names and IDs derived from manifests
FS_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
FS_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
FS_URL="${AI_BASE}/featurestores/${FS_ID}"
WANT_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/featurestores/${FS_ID}"

wait_ready_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}"
  (
    while :; do
      sleep 15
      local s
      s="$(mv_kubectl get "${kind}" "${name}" -o jsonpath='ready={.status.conditions[?(@.type=="Ready")].status} reason={.status.conditions[?(@.type=="Ready")].reason} gen={.metadata.generation} ogen={.status.observedGeneration} msg={.status.conditions[?(@.type=="Ready")].message}' 2>/dev/null || true)"
      echo "[progress] waiting for ${kind}/${name}: ${s}"
    done
  ) &
  local progress_pid=$!
  local rc=0
  mv_wait_ready "${phase}" "${kind}" "${name}" "${timeout}" || rc=$?
  kill "${progress_pid}" 2>/dev/null || true
  wait "${progress_pid}" 2>/dev/null || true
  return ${rc}
}

delete_with_progress() {
  local phase="$1" kind="$2" name="$3" timeout="${4:-600}"
  (
    while :; do
      sleep 15
      echo "[progress] deleting ${kind}/${name}..."
    done
  ) &
  local progress_pid=$!
  local rc=0
  mv_delete "${phase}" "${kind}" "${name}" "${timeout}" || rc=$?
  kill "${progress_pid}" 2>/dev/null || true
  wait "${progress_pid}" 2>/dev/null || true
  return ${rc}
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get vertexaifeaturestore "${FS_K8S}" >/dev/null 2>&1 && delete_with_progress cleanup VertexAIFeaturestore "${FS_K8S}" 600
  fi

  local code
  code="$(mv_rest cleanup leakcheck-fs GET "${FS_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (featurestore gone)" PASS cloud/cleanup-leakcheck-fs.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (featurestore gone)" FAIL cloud/cleanup-leakcheck-fs.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${FS_URL}"
  else
    mv_record cleanup "no leaked GCP resources (featurestore gone)" FAIL cloud/cleanup-leakcheck-fs.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${FS_URL}"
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

# Enable required APIs
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com

# Bring up envtest + controller manager
mv_up

# Phase 1: dependencies (if any)
if [[ -n "${DEPS:-}" ]]; then
  mv_log "phase: dependencies"
  mv_apply deps "${DEPS}"
fi

# Phase 2: create
mv_log "phase: create"
mv_apply create "${CREATE}"
wait_ready_with_progress create VertexAIFeaturestore "${FS_K8S}" 600

SNAP_CREATE="$(mv_snapshot create VertexAIFeaturestore "${FS_K8S}")"
mv_expect_jq create "status.externalRef matches expected" "${SNAP_CREATE}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

mv_wait_http create fs-get "${FS_URL}" 200 300

WANT_NODES="$(jq -r '.spec.onlineServingConfig.fixedNodeCount | tostring' "${SNAP_CREATE}")"
WANT_TTL="$(jq -r '.spec.onlineStorageTTLDays | tostring' "${SNAP_CREATE}")"

# Verify spec fields on created cloud resource
mv_expect_jq create "fixedNodeCount matches spec" \
  "${MV_RUN_DIR}/cloud/create-fs-get.json" ".onlineServingConfig.fixedNodeCount | tostring" "${WANT_NODES}"

mv_expect_jq create "onlineStorageTtlDays matches spec" \
  "${MV_RUN_DIR}/cloud/create-fs-get.json" ".onlineStorageTtlDays | tostring" "${WANT_TTL}"

# Phase 3: update
mv_log "phase: update"
mv_apply update "${UPDATE}"
wait_ready_with_progress update VertexAIFeaturestore "${FS_K8S}" 600

SNAP_UPDATE="$(mv_snapshot update VertexAIFeaturestore "${FS_K8S}")"
mv_expect_jq update "status.externalRef preserved on update" "${SNAP_UPDATE}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

mv_wait_http update fs-get "${FS_URL}" 200 300

WANT_NODES_UPD="$(jq -r '.spec.onlineServingConfig.fixedNodeCount | tostring' "${SNAP_UPDATE}")"
WANT_TTL_UPD="$(jq -r '.spec.onlineStorageTTLDays | tostring' "${SNAP_UPDATE}")"
WANT_LABEL_UPD="$(jq -r '.spec.labels.foo' "${SNAP_UPDATE}")"

mv_expect_jq update "fixedNodeCount matches updated spec" \
  "${MV_RUN_DIR}/cloud/update-fs-get.json" ".onlineServingConfig.fixedNodeCount | tostring" "${WANT_NODES_UPD}"

mv_expect_jq update "onlineStorageTtlDays matches updated spec" \
  "${MV_RUN_DIR}/cloud/update-fs-get.json" ".onlineStorageTtlDays | tostring" "${WANT_TTL_UPD}"

mv_expect_jq update "labels.foo matches updated spec" \
  "${MV_RUN_DIR}/cloud/update-fs-get.json" ".labels.foo" "${WANT_LABEL_UPD}"

# Phase 4: steady state
mv_log "phase: steady"
sleep 20
SNAP_STEADY="$(mv_snapshot steady VertexAIFeaturestore "${FS_K8S}")"
STEADY_GEN="$(jq -r '.metadata.generation' "${SNAP_STEADY}")"
STEADY_OBS="$(jq -r '.status.observedGeneration // empty' "${SNAP_STEADY}")"
STEADY_READY="$(jq -r '.status.conditions[]? | select(.type=="Ready") | .status' "${SNAP_STEADY}")"

if [[ "${STEADY_READY}" == "True" && "${STEADY_GEN}" == "${STEADY_OBS}" ]]; then
  mv_record steady "steady state remains Ready without generation divergence" PASS k8s/steady-vertexaifeaturestore-${FS_K8S}.json \
    "Ready=${STEADY_READY} generation=${STEADY_GEN} observedGeneration=${STEADY_OBS}"
else
  mv_record steady "steady state remains Ready without generation divergence" FAIL k8s/steady-vertexaifeaturestore-${FS_K8S}.json \
    "Ready=${STEADY_READY} generation=${STEADY_GEN} observedGeneration=${STEADY_OBS}"
fi
mv_expect_jq steady "status.externalRef preserved in steady state" "${SNAP_STEADY}" '.status.externalRef' "${WANT_EXTERNAL_REF}"

# Phase 5: delete
mv_log "phase: delete"
delete_with_progress delete VertexAIFeaturestore "${FS_K8S}" 600
mv_wait_http delete fs-get-404 "${FS_URL}" 404 300

# Audit log check: UpdateFeaturestore is logged on the featurestore resourceName (CreateFeaturestore is logged on the parent location)
mv_expect_audit delete audit-log "${FS_ID}" "UpdateFeaturestore"
