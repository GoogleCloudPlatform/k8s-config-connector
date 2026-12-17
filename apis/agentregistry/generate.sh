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
# Pin a specific commit of googleapis to ensure consistent generation
PROTO_SHA="25fb8ea2d4bfa8fd41e24b28029e34a4adc35db0"
PROTO_OUT="${REPO_ROOT}/.build/googleapis-${PROTO_SHA}.pb"

# Unset SKIP_GENERATE_PROTOS so this specific script fetches the newer proto
OLD_SKIP_GENERATE_PROTOS="${SKIP_GENERATE_PROTOS:-}"
unset SKIP_GENERATE_PROTOS

./generate-proto.sh ${PROTO_SHA} ${PROTO_OUT}

# Restore SKIP_GENERATE_PROTOS
if [[ -n "${OLD_SKIP_GENERATE_PROTOS}" ]]; then
  export SKIP_GENERATE_PROTOS="${OLD_SKIP_GENERATE_PROTOS}"
fi

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --resource AgentRegistryBinding:Binding

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource AgentRegistryService:Service \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --resource AgentRegistryService:Service

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource AgentRegistrySkill:Skill \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource AgentRegistrySkillEncryptionSpec:SkillEncryptionSpec \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --resource AgentRegistrySkillEncryptionSpec:SkillEncryptionSpec

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource AgentRegistrySkillRevision:SkillRevision \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --resource AgentRegistrySkillRevision:SkillRevision

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.agentregistry.v1 \
  --api-version agentregistry.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --skip-proto SkillEncryptionSpec \
  --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/agentregistry" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/agentregistry/
fi
