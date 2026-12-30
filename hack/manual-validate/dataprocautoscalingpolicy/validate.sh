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

# Human-style validation of the DataprocAutoscalingPolicy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataprocautoscalingpolicy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dataproc/v1beta1/dataprocautoscalingpolicy)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataproc/v1beta1/dataprocautoscalingpolicy"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init DataprocAutoscalingPolicy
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

# Ensure direct reconciler annotation is set on rendered DataprocAutoscalingPolicy manifests
ensure_direct_reconciler() {
  local file="$1"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or doc.get('kind') != 'DataprocAutoscalingPolicy':
        continue
    if 'metadata' not in doc or not doc['metadata']:
        doc['metadata'] = {}
    if 'annotations' not in doc['metadata'] or not doc['metadata']['annotations']:
        doc['metadata']['annotations'] = {}
    doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'
with open(sys.argv[1], 'w') as f:
    yaml.safe_dump_all(docs, f)
" "${file}"
}

ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi

# Resource identifiers derived from fixture
POLICY_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='DataprocAutoscalingPolicy'))")"
POLICY_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='DataprocAutoscalingPolicy'))")"
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'us-central1') for d in docs if d and d.get('kind')=='DataprocAutoscalingPolicy'))")"

DATAPROC_API="https://dataproc.googleapis.com/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}"
POLICY_URL="${DATAPROC_API}/autoscalingPolicies/${POLICY_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataprocautoscalingpolicy "${POLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataprocAutoscalingPolicy "${POLICY_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-policy GET "${POLICY_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (autoscaling policy gone)" PASS cloud/cleanup-leakcheck-policy.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (autoscaling policy gone)" FAIL cloud/cleanup-leakcheck-policy.json \
      "could not verify (HTTP ${code}); check manually: gcloud dataproc autoscaling-policies describe ${POLICY_ID} --region=${LOCATION}"
  else
    mv_record cleanup "no leaked GCP resources" FAIL cloud/cleanup-leakcheck-policy.json \
      "HTTP ${code}; clean up manually: gcloud dataproc autoscaling-policies delete ${POLICY_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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

# --- Phase: setup ------------------------------------------------------------
mv_enable_apis setup dataproc.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for DataprocAutoscalingPolicy fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DataprocAutoscalingPolicy "${POLICY_K8S}" 300
SNAP="$(mv_snapshot create DataprocAutoscalingPolicy "${POLICY_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"

# Out-of-band: REST GET
mv_wait_http create policy "${POLICY_URL}" 200 120

# Compare every spec field to cloud response
mv_expect_jq create "cloud policy id matches expected" \
  "${MV_RUN_DIR}/cloud/create-policy.json" '.id' "${POLICY_ID}"
mv_expect_jq create "cloud policy name matches expected" \
  "${MV_RUN_DIR}/cloud/create-policy.json" '.name' \
  "projects/${GCP_PROJECT_ID}/regions/${LOCATION}/autoscalingPolicies/${POLICY_ID}"

WANT_TIMEOUT="$(jq -r '.spec.basicAlgorithm.yarnConfig.gracefulDecommissionTimeout // empty' "${SNAP}")"
if [[ -n "${WANT_TIMEOUT}" ]]; then
  mv_expect_jq create "cloud gracefulDecommissionTimeout matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '.basicAlgorithm.yarnConfig.gracefulDecommissionTimeout' "${WANT_TIMEOUT}"
fi

WANT_SCALE_UP="$(jq -r '.spec.basicAlgorithm.yarnConfig.scaleUpFactor // empty' "${SNAP}")"
if [[ -n "${WANT_SCALE_UP}" ]]; then
  mv_expect_jq create "cloud scaleUpFactor matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.basicAlgorithm.yarnConfig.scaleUpFactor // empty) | tostring' "${WANT_SCALE_UP}"
fi

WANT_SCALE_DOWN="$(jq -r '.spec.basicAlgorithm.yarnConfig.scaleDownFactor // empty' "${SNAP}")"
if [[ -n "${WANT_SCALE_DOWN}" ]]; then
  mv_expect_jq create "cloud scaleDownFactor matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.basicAlgorithm.yarnConfig.scaleDownFactor // 0) | tostring' "${WANT_SCALE_DOWN}"
fi

WANT_WORKER_MAX="$(jq -r '.spec.workerConfig.maxInstances // empty' "${SNAP}")"
if [[ -n "${WANT_WORKER_MAX}" ]]; then
  mv_expect_jq create "cloud workerConfig.maxInstances matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.workerConfig.maxInstances // empty) | tostring' "${WANT_WORKER_MAX}"
fi

WANT_SEC_MAX="$(jq -r '.spec.secondaryWorkerConfig.maxInstances // empty' "${SNAP}")"
if [[ -n "${WANT_SEC_MAX}" ]]; then
  mv_expect_jq create "cloud secondaryWorkerConfig.maxInstances matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.secondaryWorkerConfig.maxInstances // empty) | tostring' "${WANT_SEC_MAX}"
fi

WANT_WORKER_MIN="$(jq -r '.spec.workerConfig.minInstances // empty' "${SNAP}")"
if [[ -n "${WANT_WORKER_MIN}" ]]; then
  mv_expect_jq create "cloud workerConfig.minInstances matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.workerConfig.minInstances // empty) | tostring' "${WANT_WORKER_MIN}"
else
  mv_expect_jq create "cloud workerConfig.minInstances has server default" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.workerConfig.minInstances // empty) | tostring' "2"
fi

WANT_WORKER_WEIGHT="$(jq -r '.spec.workerConfig.weight // empty' "${SNAP}")"
if [[ -n "${WANT_WORKER_WEIGHT}" ]]; then
  mv_expect_jq create "cloud workerConfig.weight matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.workerConfig.weight // empty) | tostring' "${WANT_WORKER_WEIGHT}"
else
  mv_expect_jq create "cloud workerConfig.weight has server default" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.workerConfig.weight // empty) | tostring' "1"
fi

WANT_SEC_WEIGHT="$(jq -r '.spec.secondaryWorkerConfig.weight // empty' "${SNAP}")"
if [[ -n "${WANT_SEC_WEIGHT}" ]]; then
  mv_expect_jq create "cloud secondaryWorkerConfig.weight matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.secondaryWorkerConfig.weight // empty) | tostring' "${WANT_SEC_WEIGHT}"
else
  mv_expect_jq create "cloud secondaryWorkerConfig.weight has server default" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '(.secondaryWorkerConfig.weight // empty) | tostring' "1"
fi

WANT_COOLDOWN="$(jq -r '.spec.basicAlgorithm.cooldownPeriod // empty' "${SNAP}")"
if [[ -n "${WANT_COOLDOWN}" ]]; then
  mv_expect_jq create "cloud cooldownPeriod matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '.basicAlgorithm.cooldownPeriod' "${WANT_COOLDOWN}"
else
  mv_expect_jq create "cloud cooldownPeriod has server default" \
    "${MV_RUN_DIR}/cloud/create-policy.json" '.basicAlgorithm.cooldownPeriod' "120s"
fi

WANT_CLUSTER_TYPE="$(jq -r '.spec.clusterType // empty' "${SNAP}")"
if [[ -n "${WANT_CLUSTER_TYPE}" ]]; then
  mv_expect_jq create "cloud clusterType matches spec" \
    "${MV_RUN_DIR}/cloud/create-policy.json" \
    'if .clusterType == 1 or .clusterType == "1" then "STANDARD" elif .clusterType == 2 or .clusterType == "2" then "ZERO_SCALE" else (.clusterType // empty) end' \
    "${WANT_CLUSTER_TYPE}"
fi

# Out-of-band: gcloud describe
mv_cli create gcloud-describe -- gcloud dataproc autoscaling-policies describe \
  "${POLICY_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe policy id matches" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.id' "${POLICY_ID}"
if [[ -n "${WANT_CLUSTER_TYPE}" ]]; then
  mv_expect_jq create "gcloud describe clusterType matches spec" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" \
    'if .clusterType == 1 or .clusterType == "1" then "STANDARD" elif .clusterType == 2 or .clusterType == "2" then "ZERO_SCALE" else (.clusterType // empty) end' \
    "${WANT_CLUSTER_TYPE}"
fi

# Out-of-band: Functional checks
mv_cli create gcloud-get-iam-policy -- gcloud dataproc autoscaling-policies get-iam-policy \
  "${POLICY_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-get-iam-policy.txt" "${MV_RUN_DIR}/cloud/create-gcloud-get-iam-policy.json"
mv_expect_jq create "functional check: gcloud get-iam-policy returns valid etag" \
  "${MV_RUN_DIR}/cloud/create-gcloud-get-iam-policy.json" '((.etag // empty) | length > 0) | tostring' "true"

mv_cli create gcloud-list -- gcloud dataproc autoscaling-policies list \
  --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
mv_expect_jq create "functional check: gcloud list contains created policy" \
  "${MV_RUN_DIR}/cloud/create-gcloud-list.json" '([.[] | select(.id=="'"${POLICY_ID}"'")] | length > 0) | tostring' "true"

mv_record create "cluster autoscaling workload" INFO "" \
  "full Dataproc cluster execution skipped as disproportionately slow/expensive (~10-15m, multiple GCE VMs); policy verified via describe, list, and IAM out-of-band"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update DataprocAutoscalingPolicy "${POLICY_K8S}" 300
  SNAP_UPD="$(mv_snapshot update DataprocAutoscalingPolicy "${POLICY_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"

  mv_wait_http update policy "${POLICY_URL}" 200 120

  UPD_TIMEOUT="$(jq -r '.spec.basicAlgorithm.yarnConfig.gracefulDecommissionTimeout // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_TIMEOUT}" ]]; then
    mv_expect_jq update "cloud gracefulDecommissionTimeout updated" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '.basicAlgorithm.yarnConfig.gracefulDecommissionTimeout' "${UPD_TIMEOUT}"
  fi

  UPD_SCALE_UP="$(jq -r '.spec.basicAlgorithm.yarnConfig.scaleUpFactor // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_SCALE_UP}" ]]; then
    mv_expect_jq update "cloud scaleUpFactor updated" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '(.basicAlgorithm.yarnConfig.scaleUpFactor // empty) | tostring' "${UPD_SCALE_UP}"
  fi

  UPD_SCALE_DOWN="$(jq -r '.spec.basicAlgorithm.yarnConfig.scaleDownFactor // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_SCALE_DOWN}" ]]; then
    # In proto JSON encoding, 0 is the default float value and is omitted or serialized as 0
    mv_expect_jq update "cloud scaleDownFactor updated (preserves 0)" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '(.basicAlgorithm.yarnConfig.scaleDownFactor // 0) | tostring' "${UPD_SCALE_DOWN}"
  fi

  UPD_SEC_MAX="$(jq -r '.spec.secondaryWorkerConfig.maxInstances // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_SEC_MAX}" ]]; then
    mv_expect_jq update "cloud secondaryWorkerConfig.maxInstances updated" \
      "${MV_RUN_DIR}/cloud/update-policy.json" '(.secondaryWorkerConfig.maxInstances // empty) | tostring' "${UPD_SEC_MAX}"
  fi

  # Verify server-defaulted / unset fields were preserved across update (crucial check for direct controller)
  mv_expect_jq update "cloud workerConfig.maxInstances intact after update" \
    "${MV_RUN_DIR}/cloud/update-policy.json" '(.workerConfig.maxInstances // empty) | tostring' "${WANT_WORKER_MAX}"
  mv_expect_jq update "cloud workerConfig.minInstances preserved across update" \
    "${MV_RUN_DIR}/cloud/update-policy.json" '(.workerConfig.minInstances // empty) | tostring' "2"
  mv_expect_jq update "cloud workerConfig.weight preserved across update" \
    "${MV_RUN_DIR}/cloud/update-policy.json" '(.workerConfig.weight // empty) | tostring' "1"
  mv_expect_jq update "cloud secondaryWorkerConfig.weight preserved across update" \
    "${MV_RUN_DIR}/cloud/update-policy.json" '(.secondaryWorkerConfig.weight // empty) | tostring' "1"
  mv_expect_jq update "cloud cooldownPeriod preserved across update" \
    "${MV_RUN_DIR}/cloud/update-policy.json" '.basicAlgorithm.cooldownPeriod' "120s"

  UPD_CLUSTER_TYPE="$(jq -r '.spec.clusterType // empty' "${SNAP_UPD}")"
  if [[ -n "${UPD_CLUSTER_TYPE}" ]]; then
    mv_expect_jq update "cloud clusterType preserved across update" \
      "${MV_RUN_DIR}/cloud/update-policy.json" \
      'if .clusterType == 1 or .clusterType == "1" then "STANDARD" elif .clusterType == 2 or .clusterType == "2" then "ZERO_SCALE" else (.clusterType // empty) end' \
      "${UPD_CLUSTER_TYPE}"
  fi

  # Out-of-band: gcloud describe
  mv_cli update gcloud-describe -- gcloud dataproc autoscaling-policies describe \
    "${POLICY_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe reflects updated secondaryWorkerConfig.maxInstances" \
    "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '(.secondaryWorkerConfig.maxInstances // empty) | tostring' "${UPD_SEC_MAX}"
  if [[ -n "${UPD_CLUSTER_TYPE}" ]]; then
    mv_expect_jq update "gcloud describe reflects clusterType preserved" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" \
      'if .clusterType == 1 or .clusterType == "1" then "STANDARD" elif .clusterType == 2 or .clusterType == "2" then "ZERO_SCALE" else (.clusterType // empty) end' \
      "${UPD_CLUSTER_TYPE}"
  fi
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
mv_snapshot steady DataprocAutoscalingPolicy "${POLICY_K8S}" >/dev/null
mv_expect_jq steady "still Ready, observedGeneration == generation" \
  "${MV_RUN_DIR}/k8s/steady-dataprocautoscalingpolicy-${POLICY_K8S}.json" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' \
  "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataprocAutoscalingPolicy "${POLICY_K8S}" 300
mv_wait_http delete policy-gone "${POLICY_URL}" 404 120

mv_cli delete gcloud-describe-gone -- gcloud dataproc autoscaling-policies describe \
  "${POLICY_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q -E 'NOT_FOUND|Not found' "${MV_RUN_DIR}/cloud/delete-gcloud-describe-gone.txt"; then
  mv_record delete "functional check: gcloud describe fails after delete" PASS \
    "cloud/delete-gcloud-describe-gone.txt" "NOT_FOUND"
else
  mv_record delete "functional check: gcloud describe fails after delete" FAIL \
    "cloud/delete-gcloud-describe-gone.txt" "expected NOT_FOUND, got: $(head -c 200 "${MV_RUN_DIR}/cloud/delete-gcloud-describe-gone.txt")"
fi

mv_expect_audit delete audit-policy "autoscalingPolicies/${POLICY_ID}" \
  "CreateAutoscalingPolicy,UpdateAutoscalingPolicy,DeleteAutoscalingPolicy" 300

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_record teardown "dependencies" INFO "" "none to tear down"
else
  mv_record teardown "dependencies" INFO "" "none required"
fi

grep -E 'panic:|DATA RACE' "${MV_RUN_DIR}/manager.log" >"${MV_RUN_DIR}/k8s/teardown-panics.txt" 2>&1 || true
mv_expect_eq teardown "manager log free of panics" "0" \
  "$(wc -l <"${MV_RUN_DIR}/k8s/teardown-panics.txt" | tr -d ' ')" "k8s/teardown-panics.txt"
