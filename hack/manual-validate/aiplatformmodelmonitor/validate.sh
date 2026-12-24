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

# Human-style validation of the AIPlatformModelMonitor controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformmodelmonitor/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformmodelmonitor-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformmodelmonitor/aiplatformmodelmonitor-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformModelMonitor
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

MM_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
MM_ID="${MM_K8S}"

MODEL_K8S=""
if [[ -n "${DEPS}" ]]; then
  MODEL_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc['metadata']['name'])")"
fi

AI_BASE_V1="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
AI_BASE_V1BETA1="https://${LOCATION}-aiplatform.googleapis.com/v1beta1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
MM_URL="${AI_BASE_V1BETA1}/modelMonitors/${MM_ID}"
MODEL_URL="${AI_BASE_V1}/models/${MODEL_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformmodelmonitor "${MM_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformModelMonitor "${MM_K8S}" 300
    if [[ -n "${MODEL_K8S}" ]]; then
      mv_kubectl get aiplatformmodel "${MODEL_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformModel "${MODEL_K8S}" 300
    fi
  fi

  # Leak check ModelMonitor via REST GET
  local code
  code="$(mv_rest cleanup leakcheck-modelmonitor GET "${MM_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (modelMonitor gone)" PASS cloud/cleanup-leakcheck-modelmonitor.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (modelMonitor gone)" FAIL cloud/cleanup-leakcheck-modelmonitor.json \
      "could not verify (HTTP ${code})"
  else
    mv_record cleanup "no leaked GCP resources (modelMonitor gone)" FAIL cloud/cleanup-leakcheck-modelmonitor.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${MM_URL}'"
  fi

  # Leak check AIPlatformModel via REST GET
  if [[ -n "${MODEL_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-model GET "${MODEL_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (model dependency gone)" PASS cloud/cleanup-leakcheck-model.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (model dependency gone)" FAIL cloud/cleanup-leakcheck-model.json \
        "could not verify (HTTP ${code})"
    else
      mv_record cleanup "no leaked GCP resources (model dependency gone)" FAIL cloud/cleanup-leakcheck-model.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H 'Authorization: Bearer \$(gcloud auth application-default print-access-token)' '${MODEL_URL}'"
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
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  # Model uploading in Vertex AI takes 1-3 minutes on real GCP
  mv_wait_ready deps AIPlatformModel "${MODEL_K8S}" 600
  mv_wait_http deps model "${MODEL_URL}" 200
  mv_record deps "model dependency Ready and verified via REST" PASS cloud/deps-model.json "HTTP 200"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformModelMonitor "${MM_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformModelMonitor "${MM_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create modelmonitor "${MM_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-modelmonitor.json"

# Compare every set spec field against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CLOUD_JSON}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_TARGET_MODEL="$(jq -r '.spec.modelMonitoringTarget.vertexModel.modelRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_MODEL}" ]]; then
  EXPECTED_MODEL_URI="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/models/${WANT_TARGET_MODEL}"
  mv_expect_jq create "cloud modelMonitoringTarget model matches spec" "${CLOUD_JSON}" \
    '.modelMonitoringTarget.vertexModel.model' "${EXPECTED_MODEL_URI}"
fi

WANT_TARGET_VER="$(jq -r '.spec.modelMonitoringTarget.vertexModel.modelVersionID // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_VER}" ]]; then
  mv_expect_jq create "cloud modelMonitoringTarget modelVersionId matches spec" "${CLOUD_JSON}" \
    '.modelMonitoringTarget.vertexModel.modelVersionId' "${WANT_TARGET_VER}"
fi

# Compare modelMonitoringSchema if set
WANT_SCHEMA="$(jq -c '.spec.modelMonitoringSchema // empty' "${SNAP}")"
if [[ -n "${WANT_SCHEMA}" && "${WANT_SCHEMA}" != "null" ]]; then
  WANT_FEATURE_COUNT="$(jq -r '(.spec.modelMonitoringSchema.featureFields // []) | length' "${SNAP}")"
  mv_expect_jq create "cloud schema featureFields count matches spec" "${CLOUD_JSON}" \
    '(.modelMonitoringSchema.featureFields // []) | length | tostring' "${WANT_FEATURE_COUNT}"
  WANT_PRED_COUNT="$(jq -r '(.spec.modelMonitoringSchema.predictionFields // []) | length' "${SNAP}")"
  mv_expect_jq create "cloud schema predictionFields count matches spec" "${CLOUD_JSON}" \
    '(.modelMonitoringSchema.predictionFields // []) | length | tostring' "${WANT_PRED_COUNT}"
fi

# Compare notificationSpec if set
WANT_NOTIF="$(jq -c '.spec.notificationSpec // empty' "${SNAP}")"
if [[ -n "${WANT_NOTIF}" && "${WANT_NOTIF}" != "null" ]]; then
  WANT_EMAILS="$(jq -r '(.spec.notificationSpec.emailConfig.userEmails // []) | join(",")' "${SNAP}")"
  if [[ -n "${WANT_EMAILS}" ]]; then
    mv_expect_jq create "cloud notificationSpec userEmails match spec" "${CLOUD_JSON}" \
      '(.notificationSpec.emailConfig.userEmails // []) | join(",")' "${WANT_EMAILS}"
  fi
  WANT_LOGGING="$(jq -r '.spec.notificationSpec.enableCloudLogging // empty' "${SNAP}")"
  if [[ -n "${WANT_LOGGING}" ]]; then
    mv_expect_jq create "cloud notificationSpec enableCloudLogging matches spec" "${CLOUD_JSON}" \
      '(.notificationSpec.enableCloudLogging // false) | tostring' "${WANT_LOGGING}"
  fi
fi

# Compare tabularObjective featureDriftSpec if set
WANT_FD_METRIC="$(jq -r '.spec.tabularObjective.featureDriftSpec.categoricalMetricType // empty' "${SNAP}")"
if [[ -n "${WANT_FD_METRIC}" ]]; then
  mv_expect_jq create "cloud featureDriftSpec categoricalMetricType matches spec" "${CLOUD_JSON}" \
    '.tabularObjective.featureDriftSpec.categoricalMetricType' "${WANT_FD_METRIC}"
fi
WANT_FD_THRESH="$(jq -r '.spec.tabularObjective.featureDriftSpec.defaultCategoricalAlertCondition.threshold // empty' "${SNAP}")"
if [[ -n "${WANT_FD_THRESH}" ]]; then
  mv_expect_jq create "cloud featureDriftSpec defaultCategoricalAlertCondition threshold matches spec" "${CLOUD_JSON}" \
    '(.tabularObjective.featureDriftSpec.defaultCategoricalAlertCondition.threshold // "") | tostring' "${WANT_FD_THRESH}"
fi

# Compare tabularObjective featureAttributionSpec if set
WANT_FA_FEATURES="$(jq -r '(.spec.tabularObjective.featureAttributionSpec.features // []) | join(",")' "${SNAP}")"
if [[ -n "${WANT_FA_FEATURES}" ]]; then
  mv_expect_jq create "cloud featureAttributionSpec features match spec" "${CLOUD_JSON}" \
    '(.tabularObjective.featureAttributionSpec.features // []) | join(",")' "${WANT_FA_FEATURES}"
fi
WANT_FA_DEF_ALERT="$(jq -r '.spec.tabularObjective.featureAttributionSpec.defaultAlertCondition.threshold // empty' "${SNAP}")"
if [[ -n "${WANT_FA_DEF_ALERT}" ]]; then
  mv_expect_jq create "cloud featureAttributionSpec defaultAlertCondition threshold matches spec" "${CLOUD_JSON}" \
    '(.tabularObjective.featureAttributionSpec.defaultAlertCondition.threshold // "") | tostring' "${WANT_FA_DEF_ALERT}"
fi
WANT_FA_COND_F1="$(jq -r '.spec.tabularObjective.featureAttributionSpec.featureAlertConditions.feature1.threshold // empty' "${SNAP}")"
if [[ -n "${WANT_FA_COND_F1}" ]]; then
  mv_expect_jq create "cloud featureAttributionSpec featureAlertConditions[feature1] threshold matches spec" "${CLOUD_JSON}" \
    '(.tabularObjective.featureAttributionSpec.featureAlertConditions.feature1.threshold // "") | tostring' "${WANT_FA_COND_F1}"
fi
WANT_BDR_MACH="$(jq -r '.spec.tabularObjective.featureAttributionSpec.batchExplanationDedicatedResources.machineSpec.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_BDR_MACH}" ]]; then
  mv_expect_jq create "cloud batchExplanationDedicatedResources machineType matches spec" "${CLOUD_JSON}" \
    '.tabularObjective.featureAttributionSpec.batchExplanationDedicatedResources.machineSpec.machineType' "${WANT_BDR_MACH}"
fi
WANT_BDR_START="$(jq -r '.spec.tabularObjective.featureAttributionSpec.batchExplanationDedicatedResources.startingReplicaCount // empty' "${SNAP}")"
if [[ -n "${WANT_BDR_START}" ]]; then
  mv_expect_jq create "cloud batchExplanationDedicatedResources startingReplicaCount matches spec" "${CLOUD_JSON}" \
    '(.tabularObjective.featureAttributionSpec.batchExplanationDedicatedResources.startingReplicaCount // "") | tostring' "${WANT_BDR_START}"
fi
WANT_BDR_MAX="$(jq -r '.spec.tabularObjective.featureAttributionSpec.batchExplanationDedicatedResources.maxReplicaCount // empty' "${SNAP}")"
if [[ -n "${WANT_BDR_MAX}" ]]; then
  mv_expect_jq create "cloud batchExplanationDedicatedResources maxReplicaCount matches spec" "${CLOUD_JSON}" \
    '(.tabularObjective.featureAttributionSpec.batchExplanationDedicatedResources.maxReplicaCount // "") | tostring' "${WANT_BDR_MAX}"
fi

# Compare explanationSpec if set
WANT_EXP_PATH_COUNT="$(jq -r '.spec.explanationSpec.parameters.sampledShapleyAttribution.pathCount // empty' "${SNAP}")"
if [[ -n "${WANT_EXP_PATH_COUNT}" ]]; then
  mv_expect_jq create "cloud explanationSpec sampledShapleyAttribution pathCount matches spec" "${CLOUD_JSON}" \
    '(.explanationSpec.parameters.sampledShapleyAttribution.pathCount // "") | tostring' "${WANT_EXP_PATH_COUNT}"
fi
WANT_EXP_TOPK="$(jq -r '.spec.explanationSpec.parameters.topK // empty' "${SNAP}")"
if [[ -n "${WANT_EXP_TOPK}" ]]; then
  mv_expect_jq create "cloud explanationSpec topK matches spec" "${CLOUD_JSON}" \
    '(.explanationSpec.parameters.topK // "") | tostring' "${WANT_EXP_TOPK}"
fi
WANT_EXP_INPUTS="$(jq -r '(.spec.explanationSpec.metadata.inputs // {}) | keys | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_EXP_INPUTS}" ]]; then
  mv_expect_jq create "cloud explanationSpec metadata inputs match spec" "${CLOUD_JSON}" \
    '(.explanationSpec.metadata.inputs // {}) | keys | sort | join(",")' "${WANT_EXP_INPUTS}"
fi
WANT_EXP_OUTPUTS="$(jq -r '(.spec.explanationSpec.metadata.outputs // {}) | keys | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_EXP_OUTPUTS}" ]]; then
  mv_expect_jq create "cloud explanationSpec metadata outputs match spec" "${CLOUD_JSON}" \
    '(.explanationSpec.metadata.outputs // {}) | keys | sort | join(",")' "${WANT_EXP_OUTPUTS}"
fi

# Functional check: call searchModelMonitoringAlerts and searchModelMonitoringStats on the created ModelMonitor
if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE_ALERTS="$(mv_rest create search-alerts POST "${MM_URL}:searchModelMonitoringAlerts" '{}')"
  mv_expect_http create "REST searchModelMonitoringAlerts on created ModelMonitor" 200 "${CODE_ALERTS}" "cloud/create-search-alerts.json"

  CODE_STATS="$(mv_rest create search-stats POST "${MM_URL}:searchModelMonitoringStats" '{}')"
  mv_expect_http create "REST searchModelMonitoringStats on created ModelMonitor" 200 "${CODE_STATS}" "cloud/create-search-stats.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AIPlatformModelMonitor "${MM_K8S}" 300
  SNAP_UPDATED="$(mv_snapshot update AIPlatformModelMonitor "${MM_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATED}" '.metadata.generation' "2"

  mv_wait_http update modelmonitor "${MM_URL}" 200
  CLOUD_UPDATED_JSON="${MV_RUN_DIR}/cloud/update-modelmonitor.json"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${CLOUD_UPDATED_JSON}" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi

  # Check updated schema
  WANT_UPD_FEATURE_COUNT="$(jq -r '(.spec.modelMonitoringSchema.featureFields // []) | length' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_FEATURE_COUNT}" && "${WANT_UPD_FEATURE_COUNT}" != "0" ]]; then
    mv_expect_jq update "cloud schema featureFields count updated to new spec" "${CLOUD_UPDATED_JSON}" \
      '(.modelMonitoringSchema.featureFields // []) | length | tostring' "${WANT_UPD_FEATURE_COUNT}"
  fi

  # Check updated notificationSpec
  WANT_UPD_EMAILS="$(jq -r '(.spec.notificationSpec.emailConfig.userEmails // []) | join(",")' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_EMAILS}" ]]; then
    mv_expect_jq update "cloud notificationSpec userEmails updated to new spec" "${CLOUD_UPDATED_JSON}" \
      '(.notificationSpec.emailConfig.userEmails // []) | join(",")' "${WANT_UPD_EMAILS}"
  fi
  WANT_UPD_LOGGING="$(jq -r '.spec.notificationSpec.enableCloudLogging // empty' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_LOGGING}" ]]; then
    mv_expect_jq update "cloud notificationSpec enableCloudLogging updated to new spec" "${CLOUD_UPDATED_JSON}" \
      '(.notificationSpec.enableCloudLogging // false) | tostring' "${WANT_UPD_LOGGING}"
  fi

  # Check updated featureDriftSpec
  WANT_UPD_FD_THRESH="$(jq -r '.spec.tabularObjective.featureDriftSpec.defaultCategoricalAlertCondition.threshold // empty' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_FD_THRESH}" ]]; then
    mv_expect_jq update "cloud featureDriftSpec defaultCategoricalAlertCondition threshold updated to new spec" "${CLOUD_UPDATED_JSON}" \
      '(.tabularObjective.featureDriftSpec.defaultCategoricalAlertCondition.threshold // "") | tostring' "${WANT_UPD_FD_THRESH}"
  fi

  # Check updated featureAttributionSpec if set
  WANT_UPD_FA_DEF_ALERT="$(jq -r '.spec.tabularObjective.featureAttributionSpec.defaultAlertCondition.threshold // empty' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_FA_DEF_ALERT}" ]]; then
    mv_expect_jq update "cloud featureAttributionSpec defaultAlertCondition threshold updated to new spec" "${CLOUD_UPDATED_JSON}" \
      '(.tabularObjective.featureAttributionSpec.defaultAlertCondition.threshold // "") | tostring' "${WANT_UPD_FA_DEF_ALERT}"
  fi
  WANT_UPD_FA_COND_F1="$(jq -r '.spec.tabularObjective.featureAttributionSpec.featureAlertConditions.feature1.threshold // empty' "${SNAP_UPDATED}")"
  if [[ -n "${WANT_UPD_FA_COND_F1}" ]]; then
    mv_expect_jq update "cloud featureAttributionSpec featureAlertConditions[feature1] threshold updated to new spec" "${CLOUD_UPDATED_JSON}" \
      '(.tabularObjective.featureAttributionSpec.featureAlertConditions.feature1.threshold // "") | tostring' "${WANT_UPD_FA_COND_F1}"
  fi
fi

# --- Phase: steady state (no flapping after Ready) ---------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AIPlatformModelMonitor "${MM_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformModelMonitor "${MM_K8S}" 300
mv_wait_http delete modelmonitor-gone "${MM_URL}" 404

# Audit log verification:
# In Vertex AI Model Monitoring Service, CreateModelMonitor is logged with resourceName set
# to parent location (locations/${LOCATION}), with modelMonitorId in protoPayload.request.modelMonitorId
# (and protoPayload.response.name), while UpdateModelMonitor and DeleteModelMonitor log with
# resourceName set to modelMonitors/${MM_ID}.
mv_expect_audit delete audit-modelmonitor-update-delete "modelMonitors/${MM_ID}" \
  "UpdateModelMonitor,DeleteModelMonitor" 240

CREATE_AUDIT_OUT="cloud/delete-audit-modelmonitor-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName=\"google.cloud.aiplatform.v1beta1.ModelMonitoringService.CreateModelMonitor\" AND (protoPayload.request.modelMonitorId=\"${MM_ID}\" OR protoPayload.response.name:\"${MM_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateModelMonitor" ]] && break
  (($(date +%s) - start > 180)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateModelMonitor called" "CreateModelMonitor" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown dependencies --------------------------------------------
if [[ -n "${MODEL_K8S}" ]]; then
  mv_delete teardown AIPlatformModel "${MODEL_K8S}" 300
  mv_wait_http teardown model-gone "${MODEL_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
