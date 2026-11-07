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

PROTO_SHA="665784f816da130b27edb566694b2441d0cfddf2"
PROTO_OUT="${REPO_ROOT}/.build/googleapis-${PROTO_SHA}.pb"

NEW_PROTO_SHA="6a1db32dc52fd9421c1743dc8f5faa7a15e518d1"
NEW_PROTO_OUT="${REPO_ROOT}/.build/googleapis-${NEW_PROTO_SHA}.pb"

# Unset SKIP_GENERATE_PROTOS so this specific script fetches the proto
OLD_SKIP_GENERATE_PROTOS="${SKIP_GENERATE_PROTOS:-}"
unset SKIP_GENERATE_PROTOS

./generate-proto.sh ${PROTO_SHA} ${PROTO_OUT}
./generate-proto.sh ${NEW_PROTO_SHA} ${NEW_PROTO_OUT}

# Restore SKIP_GENERATE_PROTOS
if [[ -n "${OLD_SKIP_GENERATE_PROTOS}" ]]; then
  export SKIP_GENERATE_PROTOS="${OLD_SKIP_GENERATE_PROTOS}"
fi

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.discoveryengine.v1 \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineControl:Control \
  --resource DiscoveryEngineDataStore:DataStore \
  --resource DiscoveryEngineEngine:Engine \
  --resource DiscoveryEngineIdentityMappingStore:IdentityMappingStore \
  --resource DiscoveryEngineDataStoreTargetSite:TargetSite \
  --resource DiscoveryEngineConversation:Conversation \
  --resource DiscoveryEngineSession:Session \
  --resource DiscoveryEngineSitemap:Sitemap \
  --resource DiscoveryEngineSchema:Schema
mv ../../../apis/discoveryengine/v1alpha1/types.generated.go ../../../apis/discoveryengine/v1alpha1/v1_types.generated.go

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.discoveryengine.v1beta \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineSampleQuerySet:SampleQuerySet \
  --resource DiscoveryEngineLicenseConfig:LicenseConfig \
  --resource DiscoveryEngineServingConfig:ServingConfig \
  --resource DiscoveryEngineUserStore:UserStore
mv ../../../apis/discoveryengine/v1alpha1/types.generated.go ../../../apis/discoveryengine/v1alpha1/v1beta_types.generated.go

# DiscoveryEngineDataConnector requires a newer proto commit containing data_connector.proto
DATA_CONNECTOR_PROTO_SHA="4d40dcbbad29b0ad0927d748796c6bb207a277de"
DATA_CONNECTOR_PROTO_OUT="${REPO_ROOT}/.build/googleapis-${DATA_CONNECTOR_PROTO_SHA}.pb"

# Unset SKIP_GENERATE_PROTOS so this specific script fetches the proto
unset SKIP_GENERATE_PROTOS

./generate-proto.sh ${DATA_CONNECTOR_PROTO_SHA} ${DATA_CONNECTOR_PROTO_OUT}

# Restore SKIP_GENERATE_PROTOS
if [[ -n "${OLD_SKIP_GENERATE_PROTOS}" ]]; then
  export SKIP_GENERATE_PROTOS="${OLD_SKIP_GENERATE_PROTOS}"
fi

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${DATA_CONNECTOR_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1 \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineDataConnector:DataConnector \
  --prepopulate-resource
mv ../../../apis/discoveryengine/v1alpha1/types.generated.go ../../../apis/discoveryengine/v1alpha1/dataconnector_types.generated.go

# HealthcareFhirConfig is provided by dataconnector_types.generated.go with the newer proto schema; keep it unreachable in v1_types.generated.go to avoid duplicate declaration
perl -0777 -i -pe 's|// \+kcc:proto=google\.cloud\.discoveryengine\.v1\.HealthcareFhirConfig\ntype HealthcareFhirConfig struct \{.*?\n\}|/* unreachable type HealthcareFhirConfig\n$&\n*/|s' "${REPO_ROOT}/apis/discoveryengine/v1alpha1/v1_types.generated.go"

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${DATA_CONNECTOR_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1 \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineDataConnector:DataConnector

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${NEW_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1 \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --allow-non-declarative \
  --prepopulate-resource \
  --resource DiscoveryEngineCollection:Collection \
  --resource DiscoveryEngineWidgetConfig:WidgetConfig \
  --resource DiscoveryEngineACLConfig:AclConfig \
  --resource DiscoveryEngineAssistant:Assistant \
  --resource DiscoveryEngineCMEKConfig:CmekConfig

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${NEW_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1 \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineCollection:Collection \
  --resource DiscoveryEngineWidgetConfig:WidgetConfig \
  --resource DiscoveryEngineACLConfig:AclConfig \
  --resource DiscoveryEngineAssistant:Assistant \
  --resource DiscoveryEngineCMEKConfig:CmekConfig \
  --pattern DiscoveryEngineWidgetConfig="projects/{project}/locations/{location}/collections/{collection}/dataStores/{dataStore}/widgetConfigs/{widgetConfig}" \
  --pattern DiscoveryEngineCMEKConfig="projects/{project}/locations/{location}/cmekConfigs/{cmek_config}"

# DataConnector_ConnectorMetadata, DataProtectionPolicy, and DataProtectionPolicy_SensitiveDataProtectionPolicy are provided by dataconnector_types.generated.go; keep them unreachable in types.generated.go to avoid duplicate declaration
perl -0777 -i -pe 's|// \+kcc:proto=google\.cloud\.discoveryengine\.v1\.DataConnector\.ConnectorMetadata\ntype DataConnector_ConnectorMetadata struct \{.*?\n\}|/* unreachable type DataConnector_ConnectorMetadata\n$&\n*/|s' "${REPO_ROOT}/apis/discoveryengine/v1alpha1/types.generated.go"
perl -0777 -i -pe 's|// \+kcc:proto=google\.cloud\.discoveryengine\.v1\.DataProtectionPolicy\ntype DataProtectionPolicy struct \{.*?\n\}|/* unreachable type DataProtectionPolicy\n$&\n*/|s' "${REPO_ROOT}/apis/discoveryengine/v1alpha1/types.generated.go"
perl -0777 -i -pe 's|// \+kcc:proto=google\.cloud\.discoveryengine\.v1\.DataProtectionPolicy\.SensitiveDataProtectionPolicy\ntype DataProtectionPolicy_SensitiveDataProtectionPolicy struct \{.*?\n\}|/* unreachable type DataProtectionPolicy_SensitiveDataProtectionPolicy\n$&\n*/|s' "${REPO_ROOT}/apis/discoveryengine/v1alpha1/types.generated.go"

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.discoveryengine.v1,google.cloud.discoveryengine.v1beta \
  --api-version "discoveryengine.cnrm.cloud.google.com/v1alpha1" \
  --multiversion \
  --prepopulate-resource \
  --skip-proto Schema

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${NEW_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1,google.cloud.discoveryengine.v1beta \
  --api-version "discoveryengine.cnrm.cloud.google.com/v1alpha1" \
  --multiversion \
  --prepopulate-resource \
  --skip-proto ActionConfig,AlertPolicyConfig,BAPConfig,ToolspecOverride,DataConnector,EndUserConfig,FederatedConfig,SourceEntity,Params,DestinationConfig,IdentityScheduleConfig,DateTime,Schema,Tenant

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/discoveryengine" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/discoveryengine/
fi
