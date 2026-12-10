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

# Pin a googleapis SHA that contains the google.cloud.observability.v1 service definition
PROTO_SHA="9f84face29bd2b2333f1927a24512b9ff2d195bc"
PROTO_OUT="${REPO_ROOT}/.build/googleapis-${PROTO_SHA}.pb"

if [[ -z "${SKIP_GENERATE_PROTOS:-}" ]]; then
  ./generate-proto.sh ${PROTO_SHA} ${PROTO_OUT}
fi

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ObservabilityBucket:Bucket \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ObservabilityTraceScope:TraceScope \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ObservabilityLink:Link \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ObservabilityScope:Scope \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ObservabilitySetting:Settings \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --resource ObservabilityBucket:Bucket

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --resource ObservabilityTraceScope:TraceScope

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --resource ObservabilityLink:Link

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --resource ObservabilityScope:Scope

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --resource ObservabilitySetting:Settings

${CONTROLLERBUILDER} generate-mapper \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.observability.v1 \
  --api-version observability.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/observability" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/observability/
fi
