#!/usr/bin/env bash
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

# Human-style validation of the AIPlatformMetadataSchema controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformmetadataschema/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the aiplatformmetadataschema-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformmetadataschema/aiplatformmetadataschema-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformMetadataSchema
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource names
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

SCHEMA_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
SCHEMA_ID="${SCHEMA_K8S}"

STORE_K8S=""
STORE_ID=""
LOCATION="us-central1"
if [[ -n "${DEPS}" ]]; then
  STORE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc['metadata']['name'])")"
  STORE_ID="${STORE_K8S}"
  LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${DEPS}')); print(doc.get('spec', {}).get('region') or 'us-central1')")"
fi

STORE_URL="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/metadataStores/${STORE_ID}"
SCHEMA_URL="${STORE_URL}/metadataSchemas/${SCHEMA_ID}"
SCHEMAS_LIST_URL="${STORE_URL}/metadataSchemas"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformmetadataschema "${SCHEMA_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformMetadataSchema "${SCHEMA_K8S}" 300
    if [[ -n "${STORE_K8S:-}" ]]; then
      mv_kubectl get vertexaimetadatastore "${STORE_K8S}" >/dev/null 2>&1 && mv_delete cleanup VertexAIMetadataStore "${STORE_K8S}" 300
    fi
  fi

  local code
  if [[ -n "${STORE_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-metadatastore GET "${STORE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (metadatastore gone)" PASS cloud/cleanup-leakcheck-metadatastore.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (metadatastore gone)" FAIL cloud/cleanup-leakcheck-metadatastore.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${STORE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (metadatastore gone)" FAIL cloud/cleanup-leakcheck-metadatastore.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${STORE_URL}"
    fi
  fi

  if [[ -n "${SCHEMA_URL:-}" ]]; then
    local s_code
    s_code="$(mv_rest cleanup leakcheck-schema GET "${SCHEMA_URL}")"
    if [[ "${s_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (metadataschema gone)" PASS cloud/cleanup-leakcheck-schema.json "HTTP 404"
    elif [[ "${s_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (metadataschema gone)" FAIL cloud/cleanup-leakcheck-schema.json \
        "could not verify (HTTP ${s_code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SCHEMA_URL}"
    else
      mv_record cleanup "no leaked GCP resources (metadataschema gone)" FAIL cloud/cleanup-leakcheck-schema.json \
        "HTTP ${s_code}; parent metadataStore leak check above handles deletion"
    fi
  fi

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || rc=1
  exit ${rc}
}
trap cleanup EXIT

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps VertexAIMetadataStore "${STORE_K8S}" 300
  mv_wait_http deps metadatastore "${STORE_URL}" 200
  mv_expect_jq deps "cloud metadataStore name matches resource" "${MV_RUN_DIR}/cloud/deps-metadatastore.json" \
    '.name | split("/") | last' "${STORE_ID}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformMetadataSchema "${SCHEMA_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformMetadataSchema "${SCHEMA_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_SCHEMA_VERSION="$(jq -r '.spec.schemaVersion // empty' "${SNAP}")"
WANT_SCHEMA_TYPE="$(jq -r '.spec.schemaType // empty' "${SNAP}")"
WANT_SCHEMA="$(jq -r '.spec.schema // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

mv_wait_http create schema "${SCHEMA_URL}" 200
mv_expect_jq create "cloud schema id matches resourceID" "${MV_RUN_DIR}/cloud/create-schema.json" \
  '.name | split("/") | last' "${SCHEMA_ID}"
if [[ -n "${WANT_SCHEMA_VERSION}" ]]; then
  mv_expect_jq create "cloud schemaVersion matches spec" "${MV_RUN_DIR}/cloud/create-schema.json" \
    '.schemaVersion' "${WANT_SCHEMA_VERSION}"
fi
if [[ -n "${WANT_SCHEMA_TYPE}" ]]; then
  mv_expect_jq create "cloud schemaType matches spec" "${MV_RUN_DIR}/cloud/create-schema.json" \
    '.schemaType' "${WANT_SCHEMA_TYPE}"
fi
if [[ -n "${WANT_SCHEMA}" ]]; then
  mv_expect_jq create "cloud schema matches spec" "${MV_RUN_DIR}/cloud/create-schema.json" \
    '.schema' "${WANT_SCHEMA}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  # Vertex AI MetadataService GetMetadataSchema and ListMetadataSchemas APIs omit the description field on read.
  if jq -e '.description' "${MV_RUN_DIR}/cloud/create-schema.json" >/dev/null 2>&1; then
    mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-schema.json" \
      '.description' "${WANT_DESCRIPTION}"
  else
    mv_record create "cloud description write-only field omitted on GET" INFO cloud/create-schema.json \
      "spec requested description='${WANT_DESCRIPTION}', Vertex AI MetadataService API omits description on GET"
  fi
fi

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI MetadataSchema
mv_record create "gcloud CLI surface" INFO env.yaml "no gcloud CLI surface for Vertex AI MetadataSchema; verified via REST"

# Functional check:
# List metadata schemas from parent metadataStore via REST to verify registration and accessibility
if [[ "${FUNCTIONAL}" == "1" ]]; then
  FUNC_LIST_CODE="$(mv_rest create list-schemas GET "${SCHEMAS_LIST_URL}")"
  mv_expect_http create "REST GET list-schemas functional check" 200 "${FUNC_LIST_CODE}" "cloud/create-list-schemas.json"
  if grep -q "${SCHEMA_ID}" "${MV_RUN_DIR}/cloud/create-list-schemas.json"; then
    mv_record create "functional check: metadata schema listed in metadata store via REST" PASS cloud/create-list-schemas.json "schema present in list"
  else
    mv_record create "functional check: metadata schema listed in metadata store via REST" FAIL cloud/create-list-schemas.json "schema not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AIPlatformMetadataSchema "${SCHEMA_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AIPlatformMetadataSchema "${SCHEMA_K8S}")"
  mv_wait_http update schema "${SCHEMA_URL}" 200
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture (AIPlatformMetadataSchema is immutable in GCP API; update not supported)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady AIPlatformMetadataSchema "${SCHEMA_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformMetadataSchema "${SCHEMA_K8S}" 300

DEL_CODE="$(mv_rest delete get-schema GET "${SCHEMA_URL}")"
mv_expect_http delete "REST GET schema after K8s delete (GCP resource intact)" 200 "${DEL_CODE}" "cloud/delete-get-schema.json"
mv_record delete "AIPlatformMetadataSchema deletion lifecycle in GCP" INFO "cloud/delete-get-schema.json" \
  "GCP Vertex AI MetadataService does not support deleting MetadataSchema. KCC removes finalizer without calling GCP Delete."

# Cloud Audit Logs: verify CreateMetadataSchema was called on the parent metadataStore, no unexpected writes
mv_expect_audit delete audit-schema "metadataStores/${STORE_ID}" "CreateMetadataSchema" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${STORE_K8S}" ]]; then
  mv_delete teardown VertexAIMetadataStore "${STORE_K8S}" 300
  mv_wait_http teardown metadatastore "${STORE_URL}" 404
  mv_wait_http teardown schema "${SCHEMA_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
