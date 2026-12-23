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

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.binaryauthorization.v1 \
    --api-version "binaryauthorization.cnrm.cloud.google.com/v1beta1" \
    --include-skipped-output \
    --resource BinaryAuthorizationAttestor:Attestor

# Hand-coded OpenAPI / REST mappers: mapper.generated.go (PlatformPolicy) and mappers.go (Attestor)
# are based on google.golang.org/api/binaryauthorization/v1 (openapi-to-krm / REST API).
# controllerbuilder generate-mapper cannot be used here as it generates gRPC protobuf mappers.

cd ${REPO_ROOT}
dev/tasks/generate-crds
