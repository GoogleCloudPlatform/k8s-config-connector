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

PROTO_SHA="9c0bfc06db6841da058b88c7054153ac22fc2465"
PROTO_OUT="${REPO_ROOT}/.build/googleapis-${PROTO_SHA}.pb"
./generate-proto.sh ${PROTO_SHA} ${PROTO_OUT}

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.oracledatabase.v1 \
  --api-version oracledatabase.cnrm.cloud.google.com/v1alpha1 \
  --resource OracleDatabaseExadbVMCluster:ExadbVmCluster \
  --resource OracleDatabaseAutonomousDatabase:AutonomousDatabase \
  --proto-source-path ${PROTO_OUT}

${CONTROLLERBUILDER} generate-types \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.oracledatabase.v1 \
  --api-version oracledatabase.cnrm.cloud.google.com/v1alpha1 \
  --prepopulate-resource \
  --resource OracleDatabaseCloudExadataInfrastructure:CloudExadataInfrastructure \
  --resource OracleDatabaseCloudVMCluster:CloudVmCluster \
  --resource OracleDatabaseDBSystem:DbSystem \
  --resource OracleDatabaseDatabaseConnection:DatabaseConnection \
  --resource OracleDatabaseExascaleDBStorageVault:ExascaleDbStorageVault \
  --resource OracleDatabaseGoldengateConnection:GoldengateConnection \
  --resource OracleDatabaseGoldengateConnectionAssignment:GoldengateConnectionAssignment \
  --resource OracleDatabaseGoldengateDeployment:GoldengateDeployment \
  --resource OracleDatabaseODBDNSZone:OdbDnsZone \
  --resource OracleDatabaseODBNetwork:OdbNetwork \
  --resource OracleDatabaseODBSubnet:OdbSubnet

${CONTROLLERBUILDER} generate-identity \
  --proto-source-path ${PROTO_OUT} \
  --service google.cloud.oracledatabase.v1 \
  --api-version oracledatabase.cnrm.cloud.google.com/v1alpha1 \
  --resource OracleDatabaseCloudExadataInfrastructure:CloudExadataInfrastructure \
  --resource OracleDatabaseCloudVMCluster:CloudVmCluster \
  --resource OracleDatabaseDBSystem:DbSystem \
  --resource OracleDatabaseDatabaseConnection:DatabaseConnection \
  --resource OracleDatabaseExascaleDBStorageVault:ExascaleDbStorageVault \
  --resource OracleDatabaseGoldengateConnection:GoldengateConnection \
  --resource OracleDatabaseGoldengateConnectionAssignment:GoldengateConnectionAssignment \
  --resource OracleDatabaseGoldengateDeployment:GoldengateDeployment \
  --resource OracleDatabaseODBDNSZone:OdbDnsZone \
  --resource OracleDatabaseODBNetwork:OdbNetwork \
  --resource OracleDatabaseODBSubnet:OdbSubnet

${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.oracledatabase.v1 \
  --api-version oracledatabase.cnrm.cloud.google.com/v1alpha1 \
  --proto-source-path ${PROTO_OUT} \
  --prepopulate-resource

cd ${REPO_ROOT}
if [[ -z "${SKIP_GENERATE_CRDS:-}" ]]; then
  dev/tasks/generate-crds
fi

if [ -d "${REPO_ROOT}/pkg/controller/direct/oracledatabase" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/oracledatabase/
fi
