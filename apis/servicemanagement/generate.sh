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
  --service google.api.servicemanagement.v1 \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ServiceManagementManagedService:ManagedService \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --service google.api.servicemanagement.v1 \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --resource ServiceManagementManagedService:ManagedService \
  --pattern ServiceManagementManagedService=services/{service}

${CONTROLLERBUILDER} generate-types \
  --service google.api.servicemanagement.v1 \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ServiceManagementRollout:Rollout \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --service google.api.servicemanagement.v1 \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --resource ServiceManagementRollout:Rollout

${CONTROLLERBUILDER} generate-types \
  --service google.api.servicemanagement.v1 \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource ServiceManagementService:google.api.Service \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --service google.api.servicemanagement.v1 \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --resource ServiceManagementService:google.api.Service \
  --pattern ServiceManagementService=services/{service}/configs/{config}

${CONTROLLERBUILDER} generate-mapper \
  --service google.api.servicemanagement.v1,google.api,google.protobuf \
  --api-version servicemanagement.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/servicemanagement" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/servicemanagement/
fi
