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


BATCH_API_DIR="${REPO_ROOT}/apis/batch/v1alpha1"
BATCH_TYPES_BACKUP="${REPO_ROOT}/.build/batch_types.generated.go.bak"
mkdir -p "${REPO_ROOT}/.build"
cleanup_batch_types() {
  if [[ -f "${BATCH_TYPES_BACKUP}" ]]; then
    mv -f "${BATCH_TYPES_BACKUP}" "${BATCH_API_DIR}/types.generated.go"
  fi
}
trap cleanup_batch_types EXIT

if [[ -f "${BATCH_API_DIR}/types.generated.go" ]]; then
  cp "${BATCH_API_DIR}/types.generated.go" "${BATCH_TYPES_BACKUP}"
fi
if [[ -f "${BATCH_API_DIR}/resourceallowance_types.generated.go" ]]; then
  cp "${BATCH_API_DIR}/resourceallowance_types.generated.go" "${BATCH_API_DIR}/types.generated.go"
fi

# Generate ResourceAllowance from v1alpha
${CONTROLLERBUILDER} generate-types \
    --service google.cloud.batch.v1alpha \
    --api-version "batch.cnrm.cloud.google.com/v1alpha1" \
    --overlay ${REPO_ROOT}/apis/batch/v1alpha1/overlay.proto \
    --resource CloudBatchResourceAllowance:ResourceAllowance

mv ${BATCH_API_DIR}/types.generated.go ${BATCH_API_DIR}/resourceallowance_types.generated.go

if [[ -f "${BATCH_TYPES_BACKUP}" ]]; then
  mv -f "${BATCH_TYPES_BACKUP}" "${BATCH_API_DIR}/types.generated.go"
fi

# Generate Job and Task from v1
${CONTROLLERBUILDER} generate-types \
    --service google.cloud.batch.v1 \
    --api-version "batch.cnrm.cloud.google.com/v1alpha1" \
    --overlay ${REPO_ROOT}/apis/batch/v1alpha1/overlay.proto \
    --include-skipped-output \
    --resource BatchJob:Job \
    --resource BatchTask:Task

${CONTROLLERBUILDER} generate-mapper \
    --service google.cloud.batch.v1 \
    --api-version "batch.cnrm.cloud.google.com/v1alpha1" \
    --overlay ${REPO_ROOT}/apis/batch/v1alpha1/overlay.proto

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/batch" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/batch/
fi
