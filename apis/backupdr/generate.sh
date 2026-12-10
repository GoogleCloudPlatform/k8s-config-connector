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
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --include-skipped-output \
    --resource BackupDRManagementServer:ManagementServer

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --include-skipped-output \
    --resource BackupDRRestoreVerificationPlan:RestoreVerificationPlan \
    --prepopulate-resource \
    --allow-non-declarative

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --include-skipped-output \
    --prepopulate-resource \
    --resource BackupDRAutoProtectionPolicy:AutoProtectionPolicy

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --include-skipped-output \
    --resource BackupDRRestoreTemplate:RestoreTemplate \
    --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --include-skipped-output \
    --resource BackupDRDataSource:DataSource \
    --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --include-skipped-output \
    --resource BackupDRRestoreVerificationPlanAssociation:RestoreVerificationPlanAssociation \
    --prepopulate-resource

${CONTROLLERBUILDER} generate-identity \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1alpha1 \
    --resource BackupDRRestoreVerificationPlan:RestoreVerificationPlan \
    --resource BackupDRAutoProtectionPolicy:AutoProtectionPolicy \
    --resource BackupDRRestoreTemplate:RestoreTemplate \
    --resource BackupDRDataSource:DataSource \
    --pattern "BackupDRDataSource=projects/{project}/locations/{location}/backupVaults/{backupVault}/dataSources/{dataSource}" \
    --resource BackupDRRestoreVerificationPlanAssociation:RestoreVerificationPlanAssociation

# --- v1beta1 ---
${CONTROLLERBUILDER} generate-types \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1beta1 \
    --include-skipped-output \
    --resource BackupDRBackupPlanAssociation:BackupPlanAssociation \
    --resource BackupDRBackupPlan:BackupPlan \
    --resource BackupDRBackupVault:BackupVault \

sed -i 's/\*common.Status/\*common.DeprecatedStatusWithDetails/g' ${REPO_ROOT}/apis/backupdr/v1beta1/types.generated.go

${CONTROLLERBUILDER} generate-mapper \
    --multiversion \
    --service google.cloud.backupdr.v1 \
    --api-version backupdr.cnrm.cloud.google.com/v1beta1 \
    --include-skipped-output \
    --prepopulate-resource

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/backupdr" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/backupdr/
fi
