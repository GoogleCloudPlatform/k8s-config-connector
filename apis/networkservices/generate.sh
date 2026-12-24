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
# Pin googleapis to a known-good SHA instead of unpinned HEAD to avoid upstream breakage.
# TODO: switch to default `./generate-proto.sh` once apis/git.versions is bumped past this SHA.
./generate-proto.sh 37c1b22822d27cfc3fe13f2332128bbc9febfe5d

# --- v1alpha1 ---
${CONTROLLERBUILDER} generate-types \
    --service google.cloud.networkservices.v1 \
    --api-version "networkservices.cnrm.cloud.google.com/v1alpha1" \
    --resource NetworkServicesServiceBinding:ServiceBinding \
    --resource NetworkServicesLBRouteExtension:LbRouteExtension \
    --resource NetworkServicesLBEdgeExtension:LbEdgeExtension \
    --resource NetworkServicesLBTrafficExtension:LbTrafficExtension \
    --resource NetworkServicesWasmPlugin:WasmPlugin \
    --resource NetworkServicesAuthzExtension:AuthzExtension \
    --resource NetworkServicesServiceLBPolicy:ServiceLbPolicy

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.networkservices.v1 \
    --api-version "networkservices.cnrm.cloud.google.com/v1alpha1" \
    --include-skipped-output \
    --resource NetworkServicesAgentGateway:AgentGateway \
    --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
    --service google.cloud.networkservices.v1 \
    --api-version "networkservices.cnrm.cloud.google.com/v1alpha1" \
    --resource NetworkServicesAgentGateway:AgentGateway
# Note: NetworkServicesEdgeCacheService is handcoded under apis/networkservices/v1alpha1/edgecacheservice_types.go
# because its proto definition is not published in the public googleapis repository.




# --- v1beta1 ---
${CONTROLLERBUILDER} generate-types \
    --service google.cloud.networkservices.v1 \
    --api-version "networkservices.cnrm.cloud.google.com/v1beta1" \
    --include-skipped-output \
    --resource NetworkServicesGateway:Gateway \
    --resource NetworkServicesHTTPRoute:HttpRoute \
    --resource NetworkServicesEndpointPolicy:EndpointPolicy

${CONTROLLERBUILDER} generate-identity \
    --service google.cloud.networkservices.v1 \
    --api-version "networkservices.cnrm.cloud.google.com/v1beta1" \
    --resource NetworkServicesEndpointPolicy:EndpointPolicy


${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.networkservices.v1 \
  --api-version "networkservices.cnrm.cloud.google.com/v1beta1" \
  --include-skipped-output \
  --multiversion \
  --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/networkservices" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/networkservices/
fi
