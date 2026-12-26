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
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1alpha1 \
  --resource BigQueryDatasetAccess:Access \
  --skip-scaffold-files \
  --include-skipped-output

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1alpha1 \
  --resource BigQueryRowAccessPolicy:RowAccessPolicy \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1alpha1 \
  --resource BigQueryModel:Model \
  --prepopulate-resource

${CONTROLLERBUILDER} generate-types \
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1beta1 \
  --resource BigQueryTable:Table \
  --include-skipped-output

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1alpha1 \
  --resource BigQueryDatasetAccess:Access \
  --pattern BigQueryDatasetAccess=projects/{project}/datasets/{dataset}/access/{access}

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1alpha1 \
  --resource BigQueryRowAccessPolicy:RowAccessPolicy \
  --pattern BigQueryRowAccessPolicy=projects/{project}/datasets/{dataset}/tables/{table}/rowAccessPolicies/{rowAccessPolicy}

${CONTROLLERBUILDER} generate-identity \
  --service google.cloud.bigquery.v2 \
  --api-version bigquery.cnrm.cloud.google.com/v1alpha1 \
  --resource BigQueryModel:Model \
  --pattern BigQueryModel=projects/{project}/datasets/{dataset}/models/{model}

cd ${REPO_ROOT}
dev/tasks/generate-crds

if [ -d "${REPO_ROOT}/pkg/controller/direct/bigquery" ]; then
  go run -mod=readonly golang.org/x/tools/cmd/goimports@${GOLANG_X_TOOLS_VERSION} -w pkg/controller/direct/bigquery/
fi
