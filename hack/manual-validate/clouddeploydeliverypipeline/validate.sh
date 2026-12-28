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

# Human-style validation of the CloudDeployDeliveryPipeline controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/clouddeploydeliverypipeline/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: deliverypipeline-standard-strategy)
#   FUNCTIONAL=0     skip gcloud export/describe functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/clouddeploy/v1beta1/clouddeploydeliverypipeline/deliverypipeline-standard-strategy"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init CloudDeployDeliveryPipeline
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

PIPELINE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['spec'].get('location', ''))")"
LOCATION="${LOCATION:-us-central1}"
RESOURCE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['spec'].get('resourceID', ''))")"
if [[ -z "${RESOURCE_ID}" ]]; then
  PIPELINE_ID="${PIPELINE_K8S}"
else
  PIPELINE_ID="${RESOURCE_ID}"
fi

DEPLOY_API="https://clouddeploy.googleapis.com/v1"
PARENT_URL="${DEPLOY_API}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
PIPELINE_URL="${PARENT_URL}/deliveryPipelines/${PIPELINE_ID}"
EXPECTED_EXTERNAL_REF="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/deliveryPipelines/${PIPELINE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get clouddeploydeliverypipeline "${PIPELINE_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup CloudDeployDeliveryPipeline "${PIPELINE_K8S}" 300
    if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
      python3 -c "import yaml
docs = list(yaml.safe_load_all(open('${DEPS}')))
for d in reversed(docs):
    if d:
        print(f\"{d['kind']} {d['metadata']['name']}\")" 2>/dev/null | while read -r dkind dname; do
        mv_kubectl get "${dkind}" "${dname}" >/dev/null 2>&1 && \
          mv_delete cleanup "${dkind}" "${dname}" 300
      done
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-pipeline GET "${PIPELINE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (pipeline gone)" PASS cloud/cleanup-leakcheck-pipeline.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (pipeline gone)" FAIL cloud/cleanup-leakcheck-pipeline.json \
      "could not verify (HTTP ${code}); check manually: gcloud deploy delivery-pipelines describe ${PIPELINE_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (pipeline gone)" FAIL cloud/cleanup-leakcheck-pipeline.json \
      "HTTP ${code}; clean up manually: gcloud deploy delivery-pipelines delete ${PIPELINE_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --force --quiet"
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
mv_enable_apis setup clouddeploy.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  python3 -c "import yaml
docs = list(yaml.safe_load_all(open('${DEPS}')))
for d in docs:
    if d:
        print(f\"{d['kind']} {d['metadata']['name']}\")" | while read -r dkind dname; do
    mv_wait_ready deps "${dkind}" "${dname}" 300
  done
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudDeployDeliveryPipeline "${PIPELINE_K8S}" 300
SNAP="$(mv_snapshot create CloudDeployDeliveryPipeline "${PIPELINE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "k8s status.externalRef matches expected" "${SNAP}" '.status.externalRef' "${EXPECTED_EXTERNAL_REF}"

# Verify out-of-band via raw REST
mv_wait_http create pipeline "${PIPELINE_URL}" 200
mv_expect_jq create "cloud pipeline name matches expected" "${MV_RUN_DIR}/cloud/create-pipeline.json" '.name' "${EXPECTED_EXTERNAL_REF}"

# Verify all spec fields against cloud response
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-pipeline.json" '.description' "${WANT_DESC}"
fi

WANT_SUSPENDED="$(jq -r 'if .spec.suspended == null then "false" else (.spec.suspended | tostring) end' "${SNAP}")"
mv_expect_jq create "cloud suspended matches spec" "${MV_RUN_DIR}/cloud/create-pipeline.json" '(.suspended // false | tostring)' "${WANT_SUSPENDED}"

WANT_TARGET_ID="$(jq -r '.spec.serialPipeline.stages[0].targetID // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_ID}" ]]; then
  mv_expect_jq create "cloud stage[0].targetId matches spec" "${MV_RUN_DIR}/cloud/create-pipeline.json" '.serialPipeline.stages[0].targetId' "${WANT_TARGET_ID}"
fi

WANT_PROFILES="$(jq -r '[.spec.serialPipeline.stages[0].profiles[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_PROFILES}" ]]; then
  CLOUD_PROFILES="$(jq -r '[.serialPipeline.stages[0].profiles[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-pipeline.json")"
  mv_expect_eq create "cloud stage[0].profiles match spec" "${WANT_PROFILES}" "${CLOUD_PROFILES}" "cloud/create-pipeline.json"
fi

WANT_VERIFY="$(jq -r 'if .spec.serialPipeline.stages[0].strategy.standard.verify == null then "" else (.spec.serialPipeline.stages[0].strategy.standard.verify | tostring) end' "${SNAP}")"
if [[ -n "${WANT_VERIFY}" ]]; then
  mv_expect_jq create "cloud stage[0] standard.verify matches spec" "${MV_RUN_DIR}/cloud/create-pipeline.json" '(.serialPipeline.stages[0].strategy.standard.verify // false | tostring)' "${WANT_VERIFY}"
fi

WANT_PREDEPLOY="$(jq -r '[.spec.serialPipeline.stages[0].strategy.standard.predeploy.actions[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_PREDEPLOY}" ]]; then
  CLOUD_PREDEPLOY="$(jq -r '[.serialPipeline.stages[0].strategy.standard.predeploy.actions[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-pipeline.json")"
  mv_expect_eq create "cloud stage[0] standard.predeploy.actions match spec" "${WANT_PREDEPLOY}" "${CLOUD_PREDEPLOY}" "cloud/create-pipeline.json"
fi

WANT_POSTDEPLOY="$(jq -r '[.spec.serialPipeline.stages[0].strategy.standard.postdeploy.actions[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_POSTDEPLOY}" ]]; then
  CLOUD_POSTDEPLOY="$(jq -r '[.serialPipeline.stages[0].strategy.standard.postdeploy.actions[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-pipeline.json")"
  mv_expect_eq create "cloud stage[0] standard.postdeploy.actions match spec" "${WANT_POSTDEPLOY}" "${CLOUD_POSTDEPLOY}" "cloud/create-pipeline.json"
fi

# Out-of-band CLI describe
mv_cli create describe-pipeline -- gcloud deploy delivery-pipelines describe "${PIPELINE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
if grep -q '^exit_code: 0$' "${MV_RUN_DIR}/cloud/create-describe-pipeline.txt"; then
  mv_record create "gcloud deploy delivery-pipelines describe succeeds" PASS cloud/create-describe-pipeline.txt ""
else
  mv_record create "gcloud deploy delivery-pipelines describe succeeds" FAIL cloud/create-describe-pipeline.txt "exit code non-zero"
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create export-pipeline -- gcloud deploy delivery-pipelines export "${PIPELINE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}"
  if grep -q "${PIPELINE_ID}" "${MV_RUN_DIR}/cloud/create-export-pipeline.txt"; then
    mv_record create "gcloud deploy delivery-pipelines export outputs valid pipeline YAML" PASS cloud/create-export-pipeline.txt ""
  else
    mv_record create "gcloud deploy delivery-pipelines export outputs valid pipeline YAML" FAIL cloud/create-export-pipeline.txt "pipeline ID not found in export"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudDeployDeliveryPipeline "${PIPELINE_K8S}" 300
  SNAP="$(mv_snapshot update CloudDeployDeliveryPipeline "${PIPELINE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Issue #19910 / PR #19913 verification: status.externalRef must be populated on update
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
  mv_expect_jq update "k8s status.externalRef populated on update" "${SNAP}" '.status.externalRef' "${EXPECTED_EXTERNAL_REF}"

  mv_wait_http update pipeline "${PIPELINE_URL}" 200

  # Prove in-place update (not recreation)
  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-pipeline.json")"
  UPDATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/update-pipeline.json")"
  mv_record update "createTime before/after update" INFO cloud/update-pipeline.json "${CREATE_T} -> ${UPDATE_T}"
  mv_expect_eq update "createTime unchanged (in-place update)" "${CREATE_T}" "${UPDATE_T}" cloud/update-pipeline.json

  CREATE_UID="$(jq -r '.uid // empty' "${MV_RUN_DIR}/cloud/create-pipeline.json")"
  UPDATE_UID="$(jq -r '.uid // empty' "${MV_RUN_DIR}/cloud/update-pipeline.json")"
  mv_expect_eq update "uid unchanged (in-place update)" "${CREATE_UID}" "${UPDATE_UID}" cloud/update-pipeline.json

  # Verify updated spec fields against cloud response
  WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-pipeline.json" '.description' "${WANT_DESC}"
  fi

  WANT_SUSPENDED="$(jq -r 'if .spec.suspended == null then "false" else (.spec.suspended | tostring) end' "${SNAP}")"
  mv_expect_jq update "cloud suspended updated to true" "${MV_RUN_DIR}/cloud/update-pipeline.json" '(.suspended // false | tostring)' "${WANT_SUSPENDED}"

  WANT_PROFILES="$(jq -r '[.spec.serialPipeline.stages[0].profiles[]?] | join(",")' "${SNAP}")"
  if [[ -n "${WANT_PROFILES}" ]]; then
    CLOUD_PROFILES="$(jq -r '[.serialPipeline.stages[0].profiles[]?] | join(",")' "${MV_RUN_DIR}/cloud/update-pipeline.json")"
    mv_expect_eq update "cloud profiles updated to match spec" "${WANT_PROFILES}" "${CLOUD_PROFILES}" "cloud/update-pipeline.json"
  fi

  WANT_PCTS="$(jq -r '[.spec.serialPipeline.stages[0].strategy.canary.canaryDeployment.percentages[]?] | map(tostring) | join(",")' "${SNAP}")"
  if [[ -n "${WANT_PCTS}" ]]; then
    CLOUD_PCTS="$(jq -r '[.serialPipeline.stages[0].strategy.canary.canaryDeployment.percentages[]?] | map(tostring) | join(",")' "${MV_RUN_DIR}/cloud/update-pipeline.json")"
    mv_expect_eq update "cloud canary percentages match spec" "${WANT_PCTS}" "${CLOUD_PCTS}" "cloud/update-pipeline.json"
  fi

  WANT_CANARY_VERIFY="$(jq -r 'if .spec.serialPipeline.stages[0].strategy.canary.canaryDeployment.verify == null then "" else (.spec.serialPipeline.stages[0].strategy.canary.canaryDeployment.verify | tostring) end' "${SNAP}")"
  if [[ -n "${WANT_CANARY_VERIFY}" ]]; then
    mv_expect_jq update "cloud canary verify matches spec" "${MV_RUN_DIR}/cloud/update-pipeline.json" '(.serialPipeline.stages[0].strategy.canary.canaryDeployment.verify // false | tostring)' "${WANT_CANARY_VERIFY}"
  fi

  WANT_SVC="$(jq -r '.spec.serialPipeline.stages[0].strategy.canary.runtimeConfig.kubernetes.serviceNetworking.service // empty' "${SNAP}")"
  if [[ -n "${WANT_SVC}" ]]; then
    mv_expect_jq update "cloud canary runtimeConfig service matches spec" "${MV_RUN_DIR}/cloud/update-pipeline.json" '.serialPipeline.stages[0].strategy.canary.runtimeConfig.kubernetes.serviceNetworking.service' "${WANT_SVC}"
  fi

  WANT_DEP="$(jq -r '.spec.serialPipeline.stages[0].strategy.canary.runtimeConfig.kubernetes.serviceNetworking.deployment // empty' "${SNAP}")"
  if [[ -n "${WANT_DEP}" ]]; then
    mv_expect_jq update "cloud canary runtimeConfig deployment matches spec" "${MV_RUN_DIR}/cloud/update-pipeline.json" '.serialPipeline.stages[0].strategy.canary.runtimeConfig.kubernetes.serviceNetworking.deployment' "${WANT_DEP}"
  fi

  mv_cli update describe-pipeline -- gcloud deploy delivery-pipelines describe "${PIPELINE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  if grep -q '^exit_code: 0$' "${MV_RUN_DIR}/cloud/update-describe-pipeline.txt"; then
    mv_record update "gcloud deploy delivery-pipelines describe succeeds after update" PASS cloud/update-describe-pipeline.txt ""
  else
    mv_record update "gcloud deploy delivery-pipelines describe succeeds after update" FAIL cloud/update-describe-pipeline.txt "exit code non-zero"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update export-pipeline -- gcloud deploy delivery-pipelines export "${PIPELINE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}"
    if grep -q "${PIPELINE_ID}" "${MV_RUN_DIR}/cloud/update-export-pipeline.txt"; then
      mv_record update "gcloud deploy delivery-pipelines export outputs updated pipeline YAML" PASS cloud/update-export-pipeline.txt ""
    else
      mv_record update "gcloud deploy delivery-pipelines export outputs updated pipeline YAML" FAIL cloud/update-export-pipeline.txt "pipeline ID not found in export"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady CloudDeployDeliveryPipeline "${PIPELINE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
# Also verify status.externalRef persists across no-diff re-reconciliation
mv_expect_jq steady "k8s status.externalRef persists in steady state" "${SNAP}" '.status.externalRef' "${EXPECTED_EXTERNAL_REF}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudDeployDeliveryPipeline "${PIPELINE_K8S}" 300
mv_wait_http delete pipeline-gone "${PIPELINE_URL}" 404

# Audit log verification: proves GCP received Create, Update, Delete without recreation
mv_expect_audit delete audit-pipeline "deliveryPipelines/${PIPELINE_ID}" \
  "CreateDeliveryPipeline,UpdateDeliveryPipeline,DeleteDeliveryPipeline"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete describe-pipeline-gone -- gcloud deploy delivery-pipelines describe "${PIPELINE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" || true
  if grep -q -i 'not found' "${MV_RUN_DIR}/cloud/delete-describe-pipeline-gone.txt"; then
    mv_record delete "gcloud describe after delete reports not found" PASS cloud/delete-describe-pipeline-gone.txt ""
  else
    mv_record delete "gcloud describe after delete reports not found" FAIL cloud/delete-describe-pipeline-gone.txt "still found"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  python3 -c "import yaml
docs = list(yaml.safe_load_all(open('${DEPS}')))
for d in reversed(docs):
    if d:
        print(f\"{d['kind']} {d['metadata']['name']}\")" | while read -r dkind dname; do
    mv_delete teardown "${dkind}" "${dname}" 300
  done
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
