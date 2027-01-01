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

BEYONDCORP_API_DIR="${REPO_ROOT}/apis/beyondcorp/v1alpha1"
cleanup_beyondcorp_temp_types() {
  rm -f "${BEYONDCORP_API_DIR}/types.generated.go"
}
trap cleanup_beyondcorp_temp_types EXIT

generate_types_file() {
  local target_file="$1"
  shift
  if [[ -f "${target_file}" ]]; then
    cp "${target_file}" "${BEYONDCORP_API_DIR}/types.generated.go"
  fi
  ${CONTROLLERBUILDER} generate-types "$@"
  mv "${BEYONDCORP_API_DIR}/types.generated.go" "${target_file}" || true
}

generate_types_file "${BEYONDCORP_API_DIR}/clientconnectorservice_types.generated.go" \
  --service google.cloud.beyondcorp.clientconnectorservices.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource BeyondCorpClientConnectorService:ClientConnectorService

generate_types_file "${BEYONDCORP_API_DIR}/appgateway_types.generated.go" \
  --service google.cloud.beyondcorp.appgateways.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource BeyondCorpAppGateway:AppGateway

generate_types_file "${BEYONDCORP_API_DIR}/appconnector_types.generated.go" \
  --service google.cloud.beyondcorp.appconnectors.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource BeyondCorpAppConnector:AppConnector

generate_types_file "${BEYONDCORP_API_DIR}/appconnection_types.generated.go" \
  --service google.cloud.beyondcorp.appconnections.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --resource BeyondCorpAppConnection:AppConnection

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.beyondcorp.appconnections.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --resource BeyondCorpAppConnection:AppConnection

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.beyondcorp.appconnectors.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --resource BeyondCorpAppConnector:AppConnector

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.beyondcorp.appgateways.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --resource BeyondCorpAppGateway:AppGateway

BEYONDCORP_CCS_DIR="${REPO_ROOT}/pkg/controller/direct/beyondcorp/beyondcorpclientconnectorservice"
mkdir -p "${BEYONDCORP_CCS_DIR}/beyondcorp"
if [[ -f "${BEYONDCORP_CCS_DIR}/mapper.generated.go" ]]; then
  sed 's/package beyondcorpclientconnectorservice/package beyondcorp/g' "${BEYONDCORP_CCS_DIR}/mapper.generated.go" > "${BEYONDCORP_CCS_DIR}/beyondcorp/mapper.generated.go"
fi

${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.beyondcorp.clientconnectorservices.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output \
  --output-dir "${BEYONDCORP_CCS_DIR}"

mv "${BEYONDCORP_CCS_DIR}/beyondcorp/mapper.generated.go" "${BEYONDCORP_CCS_DIR}/mapper.generated.go" || true
rmdir "${BEYONDCORP_CCS_DIR}/beyondcorp/" || true
sed -i 's/package beyondcorp/package beyondcorpclientconnectorservice/g' "${BEYONDCORP_CCS_DIR}/mapper.generated.go"

${CONTROLLERBUILDER} generate-mapper \
  --service google.cloud.beyondcorp.appconnections.v1 \
  --api-version beyondcorp.cnrm.cloud.google.com/v1alpha1 \
  --include-skipped-output

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/beyondcorp" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/beyondcorp/
fi
