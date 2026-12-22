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

if [[ -z "${SKIP_GENERATE_PROTOS:-}" ]]; then
  ./generate-proto.sh
fi

# Hand-coded KRM types: generate-types is not applicable because IdentityPlatform has no proto definition in googleapis.

# Generate OpenAPI mappers
go run "${REPO_ROOT}/dev/tools/openapi-to-krm/cmd/generate-mapper/main.go" \
  --mapper "github.com/GoogleCloudPlatform/k8s-config-connector/apis/identityplatform/v1beta1/IdentityPlatformConfigSpec::google.golang.org/api/identitytoolkit/v2/GoogleCloudIdentitytoolkitAdminV2Config" \
  --mapper "github.com/GoogleCloudPlatform/k8s-config-connector/apis/identityplatform/v1beta1/IdentityPlatformConfigStatus::google.golang.org/api/identitytoolkit/v2/GoogleCloudIdentitytoolkitAdminV2Config" \
  --output-file "${REPO_ROOT}/pkg/controller/direct/identityplatform/zz_generated.mappers.go"

cd ${REPO_ROOT}
if [[ -z "${SKIP_GENERATE_CRDS:-}" ]]; then
  dev/tasks/generate-crds
fi

if [ -d "${REPO_ROOT}/pkg/controller/direct/identityplatform" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/identityplatform/
fi
