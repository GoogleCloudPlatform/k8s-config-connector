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

# --- v1alpha1 ---
${CONTROLLERBUILDER} generate-types \
  --service google.devtools.cloudbuild.v2 \
  --api-version cloudbuild.cnrm.cloud.google.com/v1alpha1 \
  --resource CloudBuildConnection:Connection \
  --include-skipped-output

${CONTROLLERBUILDER} generate-types \
  --service google.devtools.cloudbuild.v1 \
  --api-version cloudbuild.cnrm.cloud.google.com/v1alpha1 \
  --resource CloudBuildBuild:Build \
  --include-skipped-output \
  --prepopulate-resource \
  --allow-non-declarative

${CONTROLLERBUILDER} generate-identity \
  --service google.devtools.cloudbuild.v1 \
  --api-version cloudbuild.cnrm.cloud.google.com/v1alpha1 \
  --resource CloudBuildBuild:Build \
  --pattern CloudBuildBuild=projects/{project}/locations/{location}/builds/{build}

${CONTROLLERBUILDER} generate-types \
  --service google.devtools.cloudbuild.v2 \
  --api-version cloudbuild.cnrm.cloud.google.com/v1alpha1 \
  --resource CloudBuildRepository:Repository \
  --include-skipped-output \
  --prepopulate-resource \
  --allow-non-declarative

${CONTROLLERBUILDER} generate-identity \
  --service google.devtools.cloudbuild.v2 \
  --api-version cloudbuild.cnrm.cloud.google.com/v1alpha1 \
  --resource CloudBuildRepository:Repository

# --- v1beta1 ---
${CONTROLLERBUILDER} generate-types \
  --service google.devtools.cloudbuild.v1 \
  --api-version cloudbuild.cnrm.cloud.google.com/v1beta1 \
  --resource CloudBuildTrigger:BuildTrigger \
  --include-skipped-output

${CONTROLLERBUILDER} generate-mapper \
  --service google.devtools.cloudbuild.v1,google.devtools.cloudbuild.v2 \
  --api-version "cloudbuild.cnrm.cloud.google.com/v1beta1" \
  --include-skipped-output \
  --multiversion \
  --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/cloudbuild" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/cloudbuild/
fi
