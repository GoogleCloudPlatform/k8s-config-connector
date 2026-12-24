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
  --service google.privacy.dlp.v2 \
  --api-version dlp.cnrm.cloud.google.com/v1alpha1 \
  --resource DLPDiscoveryConfig:DiscoveryConfig \
  --resource DLPContentPolicy:ContentPolicy \
  --resource DLPConnection:Connection \
  --resource DLPJob:DlpJob \
  --include-skipped-output \
  --allow-non-declarative \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
  --service google.privacy.dlp.v2 \
  --api-version dlp.cnrm.cloud.google.com/v1alpha1 \
  --resource DLPDiscoveryConfig:DiscoveryConfig \
  --resource DLPContentPolicy:ContentPolicy \
  --resource DLPConnection:Connection \
  --resource DLPJob:DlpJob \
  --pattern DLPConnection=projects/{project}/locations/{location}/connections/{connection} \
  --pattern DLPDiscoveryConfig=projects/{project}/locations/{location}/discoveryConfigs/{discovery_config} \
  --pattern DLPJob=projects/{project}/locations/{location}/dlpJobs/{dlpJob}

${CONTROLLERBUILDER} generate-types \
  --service google.privacy.dlp.v2 \
  --api-version dlp.cnrm.cloud.google.com/v1beta1 \
  --resource DLPStoredInfoType:StoredInfoType \
  --include-skipped-output

${CONTROLLERBUILDER} generate-identity \
  --service google.privacy.dlp.v2 \
  --api-version dlp.cnrm.cloud.google.com/v1beta1 \
  --resource DLPStoredInfoType:StoredInfoType

${CONTROLLERBUILDER} generate-mapper \
  --service google.privacy.dlp.v2,google.type \
  --api-version dlp.cnrm.cloud.google.com/v1beta1 \
  --multiversion \
  --include-skipped-output \
  --prepopulate-resource



# Format generated code

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/dlp" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/dlp/
fi
