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

PROTO_SHA="e7513c828b8db536fa12fc5493d541f323aedf90"
PROTO_OUT="${REPO_ROOT}/.build/googleapis-${PROTO_SHA}.pb"
./generate-proto.sh ${PROTO_SHA} ${PROTO_OUT}

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --allow-non-declarative \
  --resource DialogflowKnowledgeBase:KnowledgeBase \
  --resource DialogflowGenerator:Generator \
  --resource DialogflowConversationDataset:ConversationDataset \
  --resource DialogflowAgent:Agent \
  --resource DialogflowEntityType:EntityType \
  --resource DialogflowFulfillment:Fulfillment

DIALOGFLOW_API_DIR="${REPO_ROOT}/apis/dialogflow/v1alpha1"
DIALOGFLOW_TYPES_BACKUP="${REPO_ROOT}/.build/dialogflow_types.generated.go.bak"
mkdir -p "${REPO_ROOT}/.build"
cleanup_dialogflow_types() {
  if [[ -f "${DIALOGFLOW_TYPES_BACKUP}" ]]; then
    mv -f "${DIALOGFLOW_TYPES_BACKUP}" "${DIALOGFLOW_API_DIR}/types.generated.go"
  fi
}
trap cleanup_dialogflow_types EXIT

if [[ -f "${DIALOGFLOW_API_DIR}/types.generated.go" ]]; then
  cp "${DIALOGFLOW_API_DIR}/types.generated.go" "${DIALOGFLOW_TYPES_BACKUP}"
fi
if [[ -f "${DIALOGFLOW_API_DIR}/siptrunk_types.generated.go" ]]; then
  cp "${DIALOGFLOW_API_DIR}/siptrunk_types.generated.go" "${DIALOGFLOW_API_DIR}/types.generated.go"
fi

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.dialogflow.v2beta1 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowSipTrunk:SipTrunk
mv ${DIALOGFLOW_API_DIR}/types.generated.go ${DIALOGFLOW_API_DIR}/siptrunk_types.generated.go

if [[ -f "${DIALOGFLOW_TYPES_BACKUP}" ]]; then
  mv -f "${DIALOGFLOW_TYPES_BACKUP}" "${DIALOGFLOW_API_DIR}/types.generated.go"
fi

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --allow-non-declarative \
  --resource DialogflowKnowledgeBase:KnowledgeBase \
  --resource DialogflowGenerator:Generator \
  --resource DialogflowConversationDataset:ConversationDataset \
  --resource DialogflowAgent:Agent \
  --resource DialogflowEntityType:EntityType \
  --resource DialogflowFulfillment:Fulfillment

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowEntityType:EntityType

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowAgent:Agent \
  --pattern DialogflowAgent=projects/{project}/agent

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowFulfillment:Fulfillment \
  --pattern DialogflowFulfillment=projects/{project}/agent/fulfillment

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --allow-non-declarative \
  --prepopulate-resource \
  --resource DialogflowEncryptionSpec:EncryptionSpec

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowEncryptionSpec:EncryptionSpec

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --resource DialogflowConversationModel:ConversationModel \
  --resource DialogflowConversationProfile:ConversationProfile

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowConversationModel:ConversationModel \
  --resource DialogflowConversationProfile:ConversationProfile \
  --pattern DialogflowConversationModel=projects/{project}/locations/{location}/conversationModels/{conversationModel} \
  --pattern DialogflowConversationProfile=projects/{project}/locations/{location}/conversationProfiles/{conversationProfile}

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --resource DialogflowCompanionAgent:CompanionAgent \
  --resource DialogflowGeneratorEvaluation:GeneratorEvaluation

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowCompanionAgent:CompanionAgent \
  --resource DialogflowGeneratorEvaluation:GeneratorEvaluation

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --resource DialogflowEnvironment:Environment \
  --resource DialogflowTool:Tool

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --resource DialogflowTool:Tool

mkdir -p "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/dialogflow"
if [[ -f "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/mapper.generated.go" ]]; then
  sed 's/package siptrunk/package dialogflow/g' "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/mapper.generated.go" > "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/dialogflow/mapper.generated.go"
fi

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.dialogflow.v2beta1 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --output-dir "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk"
mv "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/dialogflow/mapper.generated.go" "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/mapper.generated.go" || true
rmdir "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/dialogflow/" || true
sed -i 's/package dialogflow/package siptrunk/g' "${REPO_ROOT}/pkg/controller/direct/dialogflow/siptrunk/mapper.generated.go"

mkdir -p "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/dialogflow"
sed 's/package generator/package dialogflow/g' "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/mapper.generated.go" > "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/dialogflow/mapper.generated.go"

${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --skip-proto Agent,EntityType,Entity,GeneratorEvaluation,GeneratorEvaluationConfig,SummarizationEvaluationMetrics,EvaluationStatus,SummarySection,SummarizationContext,FewShotExample,GeneratorSuggestion,FreeFormSuggestion,SummarySuggestion,Generator,Fulfillment,Feature,GenericWebService,Environment,TextToSpeechSettings \
  --output-dir "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator"
mv "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/dialogflow/mapper.generated.go" "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/mapper.generated.go" || true
rmdir "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/dialogflow/" || true
sed -i 's/package dialogflow/package generator/g' "${REPO_ROOT}/pkg/controller/direct/dialogflow/generator/mapper.generated.go"

mkdir -p "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/dialogflow"
sed 's/package conversationdataset/package dialogflow/g' "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/mapper.generated.go" > "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/dialogflow/mapper.generated.go"

${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.dialogflow.v2 \
  --api-version dialogflow.cnrm.cloud.google.com/v1alpha1 \
  --skip-proto Agent,EntityType,Entity,GeneratorEvaluation,GeneratorEvaluationConfig,SummarizationEvaluationMetrics,EvaluationStatus,SummarySection,SummarizationContext,FewShotExample,GeneratorSuggestion,FreeFormSuggestion,SummarySuggestion,Generator,Fulfillment,Feature,GenericWebService,Environment,TextToSpeechSettings \
  --output-dir "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset"
mv "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/dialogflow/mapper.generated.go" "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/mapper.generated.go" || true
rmdir "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/dialogflow/" || true
sed -i 's/package dialogflow/package conversationdataset/g' "${REPO_ROOT}/pkg/controller/direct/dialogflow/conversationdataset/mapper.generated.go"

cd ${REPO_ROOT}
if [[ -z "${SKIP_GENERATE_CRDS:-}" ]]; then
  dev/tasks/generate-crds
fi

if [ -d "${REPO_ROOT}/pkg/controller/direct/dialogflow" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/dialogflow/
fi
