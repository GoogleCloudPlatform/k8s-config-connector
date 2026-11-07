#!/bin/bash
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

set -o errexit
set -o nounset
set -o pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"

CONTROLLERBUILDER="${CONTROLLERBUILDER:-}"
if [[ -z "${CONTROLLERBUILDER}" ]]; then
  if [[ -x "${REPO_ROOT}/bin/controllerbuilder" ]]; then
    CONTROLLERBUILDER="${REPO_ROOT}/bin/controllerbuilder"
  else
    CONTROLLERBUILDER="go run ${REPO_ROOT}/dev/tools/controllerbuilder"
  fi
fi
source "${REPO_ROOT}/dev/tools/goimports.sh"
cd ${REPO_ROOT}/dev/tools/controllerbuilder
./generate-proto.sh

PROTO_SHA="0e66c1130c431fd5a28e8d2e7f2dee012b1e76b6"
PROTO_OUT="${REPO_ROOT}/.build/googleapis-${PROTO_SHA}.pb"
./generate-proto.sh ${PROTO_SHA} ${PROTO_OUT}

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.aiplatform.v1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --allow-non-declarative \
  --resource AIPlatformAgentAnomalyDetectionScope:AgentAnomalyDetectionScope

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${REPO_ROOT}/.build/googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb \
  --service google.cloud.aiplatform.v1beta1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --resource AIPlatformModelMonitor:ModelMonitor

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.aiplatform.v1,google.cloud.aiplatform.v1beta1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --resource AIPlatformPersistentResource:PersistentResource \
  --resource AIPlatformSpecialistPool:SpecialistPool \
  --resource AIPlatformModel:Model \
  --resource AIPlatformModelDeploymentMonitoringJob:ModelDeploymentMonitoringJob \
  --resource VertexAIFeatureOnlineStore:FeatureOnlineStore \
  --resource AIPlatformPipelineJob:PipelineJob \
  --resource VertexAITuningJob:TuningJob \
  --resource VertexAIStudy:Study \
  --resource VertexAITrainingPipeline:TrainingPipeline \
  --resource AIPlatformSchedule:Schedule \
  --resource AIPlatformReasoningEngine:ReasoningEngine \
  --resource AIPlatformCustomJob:CustomJob

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${REPO_ROOT}/.build/googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb \
  --service google.cloud.aiplatform.v1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --allow-non-declarative \
  --resource AIPlatformArtifact:Artifact \
  --resource AIPlatformBatchPredictionJob:BatchPredictionJob \
  --resource AIPlatformCachedContent:CachedContent \
  --resource AIPlatformContext:Context \
  --resource AIPlatformExecution:Execution \
  --resource AIPlatformFeatureView:FeatureView \
  --resource AIPlatformHyperparameterTuningJob:HyperparameterTuningJob \
  --resource AIPlatformMetadataSchema:MetadataSchema \
  --resource AIPlatformNasJob:NasJob \
  --resource AIPlatformNotebookExecutionJob:NotebookExecutionJob \
  --resource AIPlatformNotebookRuntimeTemplate:NotebookRuntimeTemplate \
  --resource AIPlatformRAGCorpus:RagCorpus \
  --resource AIPlatformRAGFile:RagFile \
  --resource AIPlatformRAGEngineConfig:RagEngineConfig \
  --resource AIPlatformTensorboardRun:TensorboardRun

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${REPO_ROOT}/.build/googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb \
  --service google.cloud.aiplatform.v1beta1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --resource AIPlatformOnlineEvaluator:OnlineEvaluator

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${REPO_ROOT}/.build/googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb \
  --service google.cloud.aiplatform.v1,google.cloud.aiplatform.v1beta1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --resource AIPlatformArtifact:Artifact \
  --resource AIPlatformBatchPredictionJob:BatchPredictionJob \
  --resource AIPlatformCachedContent:CachedContent \
  --resource AIPlatformContext:Context \
  --resource AIPlatformExecution:Execution \
  --resource AIPlatformFeatureView:FeatureView \
  --resource AIPlatformHyperparameterTuningJob:HyperparameterTuningJob \
  --resource AIPlatformMetadataSchema:MetadataSchema \
  --resource AIPlatformNasJob:NasJob \
  --resource AIPlatformNotebookExecutionJob:NotebookExecutionJob \
  --resource AIPlatformNotebookRuntimeTemplate:NotebookRuntimeTemplate \
  --resource AIPlatformOnlineEvaluator:OnlineEvaluator \
  --resource AIPlatformRAGCorpus:RagCorpus \
  --resource AIPlatformRAGFile:RagFile \
  --resource AIPlatformRAGEngineConfig:RagEngineConfig \
  --resource AIPlatformTensorboardRun:TensorboardRun

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${REPO_ROOT}/.build/googleapis-e7513c828b8db536fa12fc5493d541f323aedf90.pb \
  --service google.cloud.aiplatform.v1beta1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --resource AIPlatformModelMonitor:ModelMonitor

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.aiplatform.v1 \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --resource AIPlatformAgentAnomalyDetectionScope:AgentAnomalyDetectionScope

${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.aiplatform.v1,google.cloud.aiplatform.v1beta1,google.type \
  --api-version aiplatform.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --prepopulate-resource

cd ${REPO_ROOT}
if [[ -z "${SKIP_GENERATE_CRDS:-}" ]]; then
  dev/tasks/generate-crds
fi

if [ -d "${REPO_ROOT}/pkg/controller/direct/aiplatform" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/aiplatform/
fi
