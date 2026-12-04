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
# HealthcareFhirConfig is generated in types.generated.go for DiscoveryEngineDataConnector (using NEW_PROTO_OUT).
# In v1_types.generated.go it is unreachable for the v1 resources, so keep it commented out to prevent duplicate type declarations.
python3 -c '
path = "../../../apis/discoveryengine/v1alpha1/v1_types.generated.go"
with open(path, "r") as f:
    content = f.read()
target = "// +kcc:proto=google.cloud.discoveryengine.v1.HealthcareFhirConfig\ntype HealthcareFhirConfig struct {"
if target in content and "/* unreachable type HealthcareFhirConfig" not in content:
    idx = content.find(target)
    end_idx = content.find("}\n", idx) + 2
    block = content[idx:end_idx]
    new_block = "/* unreachable type HealthcareFhirConfig\n" + block + "*/\n"
    content = content[:idx] + new_block + content[end_idx:]
    with open(path, "w") as f:
        f.write(content)
'

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.discoveryengine.v1beta \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineSampleQuerySet:SampleQuerySet \
  --resource DiscoveryEngineLicenseConfig:LicenseConfig \
  --resource DiscoveryEngineServingConfig:ServingConfig \
  --resource DiscoveryEngineUserStore:UserStore
mv ../../../apis/discoveryengine/v1alpha1/types.generated.go ../../../apis/discoveryengine/v1alpha1/v1beta_types.generated.go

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
  --resource DiscoveryEngineCMEKConfig:CmekConfig \
  --resource DiscoveryEngineDataConnector:DataConnector

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${NEW_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1 \
  --api-version discoveryengine.cnrm.cloud.google.com/v1alpha1 \
  --resource DiscoveryEngineCollection:Collection \
  --resource DiscoveryEngineWidgetConfig:WidgetConfig \
  --resource DiscoveryEngineACLConfig:AclConfig \
  --resource DiscoveryEngineAssistant:Assistant \
  --resource DiscoveryEngineCMEKConfig:CmekConfig \
  --resource DiscoveryEngineDataConnector:DataConnector \
  --pattern DiscoveryEngineWidgetConfig="projects/{project}/locations/{location}/collections/{collection}/dataStores/{dataStore}/widgetConfigs/{widgetConfig}" \
  --pattern DiscoveryEngineCMEKConfig="projects/{project}/locations/{location}/cmekConfigs/{cmek_config}"

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.discoveryengine.v1,google.cloud.discoveryengine.v1beta,google.type \
  --api-version "discoveryengine.cnrm.cloud.google.com/v1alpha1" \
  --multiversion \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${NEW_PROTO_OUT} \
  --service google.cloud.discoveryengine.v1,google.cloud.discoveryengine.v1beta,google.type \
  --api-version "discoveryengine.cnrm.cloud.google.com/v1alpha1" \
  --multiversion \
  --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/discoveryengine" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/discoveryengine/
fi
