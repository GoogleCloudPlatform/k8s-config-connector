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

# Human-style validation of the ColabRuntimeTemplate controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/colabruntimetemplate/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/colab/v1alpha1/colabruntimetemplate/basiccolabruntimetemplate)
#   FUNCTIONAL=1     run functional check (gcloud colab runtime-templates list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/colab/v1alpha1/colabruntimetemplate/basiccolabruntimetemplate}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ColabRuntimeTemplate
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command, exit_code, and CLI banner lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Using endpoint /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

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

TEMPLATE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
TEMPLATE_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or doc['metadata']['name'])")"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1beta1"
TEMPLATES_URL="${AI_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/notebookRuntimeTemplates"
TEMPLATE_URL="${TEMPLATES_URL}/${TEMPLATE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get colabruntimetemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ColabRuntimeTemplate "${TEMPLATE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --timeout=300s >/dev/null 2>&1 || true
    fi
  fi

  # Leak check ColabRuntimeTemplate via REST
  local code
  code="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (template gone)" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${TEMPLATE_URL}"
  else
    mv_record cleanup "no leaked GCP resources (template gone)" FAIL cloud/cleanup-leakcheck-template.json \
      "HTTP ${code}; clean up manually: gcloud colab runtime-templates delete ${TEMPLATE_ID} --region=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup aiplatform.googleapis.com compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"

  NET_NAMES="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeNetwork']))" 2>/dev/null || true)"
  for net in ${NET_NAMES}; do
    mv_wait_ready deps ComputeNetwork "${net}" 300
    mv_wait_http deps "net-${net}" "https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/global/networks/default" 200
  done

  SUBNET_NAMES="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join([d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeSubnetwork']))" 2>/dev/null || true)"
  for subnet in ${SUBNET_NAMES}; do
    mv_wait_ready deps ComputeSubnetwork "${subnet}" 300
    mv_wait_http deps "subnet-${subnet}" "https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/subnetworks/default" 200
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ColabRuntimeTemplate "${TEMPLATE_K8S}" 300
SNAP="$(mv_snapshot create ColabRuntimeTemplate "${TEMPLATE_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

if [[ -n "${STATUS_REF}" ]]; then
  mv_record create "status.externalRef is populated" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF}"
else
  mv_record create "status.externalRef is populated" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "status.externalRef was empty"
fi

# Verify GET on resource URL directly
mv_wait_http create template "${TEMPLATE_URL}" 200
TEMPLATE_RESP="${MV_RUN_DIR}/cloud/create-template.json"

# Out-of-band CLI check: gcloud colab runtime-templates describe
mv_cli create describe-template -- gcloud colab runtime-templates describe "${TEMPLATE_ID}" --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
DESC_RESP="${MV_RUN_DIR}/cloud/create-describe-template.txt"
DESC_JSON="${MV_RUN_DIR}/cloud/create-describe-template.json"
mv_strip_cli_json "${DESC_RESP}" "${DESC_JSON}"
if [[ -f "${DESC_JSON}" ]] && jq -e . "${DESC_JSON}" >/dev/null 2>&1; then
  mv_record create "gcloud colab runtime-templates describe" PASS "${DESC_JSON#"${MV_RUN_DIR}"/}" "template described successfully"
else
  mv_record create "gcloud colab runtime-templates describe" FAIL "${DESC_RESP#"${MV_RUN_DIR}"/}" "failed to describe template via gcloud"
fi

# Functional check: gcloud colab runtime-templates list contains our template
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create list-templates -- gcloud colab runtime-templates list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  LIST_RESP="${MV_RUN_DIR}/cloud/create-list-templates.txt"
  LIST_JSON="${MV_RUN_DIR}/cloud/create-list-templates.json"
  mv_strip_cli_json "${LIST_RESP}" "${LIST_JSON}"
  if jq -e --arg id "${TEMPLATE_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length > 0' "${LIST_JSON}" >/dev/null 2>&1; then
    mv_record create "functional check: list contains created template" PASS "${LIST_JSON#"${MV_RUN_DIR}"/}" "found template ${TEMPLATE_ID} in list"
  else
    mv_record create "functional check: list contains created template" FAIL "${LIST_JSON#"${MV_RUN_DIR}"/}" "template ${TEMPLATE_ID} not found in list"
  fi
fi

# Compare spec fields against cloud response
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${TEMPLATE_RESP}" '.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_MACHINE_TYPE="$(jq -r '.spec.machineSpec.machineType // empty' "${SNAP}")"
if [[ -n "${WANT_MACHINE_TYPE}" ]]; then
  mv_expect_jq create "cloud machineSpec.machineType matches spec" "${TEMPLATE_RESP}" '.machineSpec.machineType // empty' "${WANT_MACHINE_TYPE}"
fi

WANT_NETWORK="$(jq -r '.spec.networkSpec.networkRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_NETWORK}" ]]; then
  mv_expect_jq create "cloud networkSpec.network ends with default" "${TEMPLATE_RESP}" '.networkSpec.network | endswith("/global/networks/default") | tostring' "true"
fi

WANT_SUBNETWORK="$(jq -r '.spec.networkSpec.subnetworkRef.name // empty' "${SNAP}")"
if [[ -n "${WANT_SUBNETWORK}" ]]; then
  mv_expect_jq create "cloud networkSpec.subnetwork ends with /subnetworks/default" "${TEMPLATE_RESP}" '.networkSpec.subnetwork | endswith("/subnetworks/default") | tostring' "true"
fi

# Record observed fields
CREATE_TIME="$(jq -r '.createTime // empty' "${TEMPLATE_RESP}")"
mv_record create "cloud createTime" INFO "${TEMPLATE_RESP#"${MV_RUN_DIR}"/}" "${CREATE_TIME:-<none>}"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ColabRuntimeTemplate "${TEMPLATE_K8S}" 300
  SNAP="$(mv_snapshot update ColabRuntimeTemplate "${TEMPLATE_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update template "${TEMPLATE_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-template.json"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (ColabRuntimeTemplate has only encryptionSpec updatable in GCP API); update phase skipped"
fi

# --- Phase: steady state (no flapping after Ready) ---------------------------
sleep 20
SNAP="$(mv_snapshot steady ColabRuntimeTemplate "${TEMPLATE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ColabRuntimeTemplate "${TEMPLATE_K8S}" 300
mv_wait_http delete template-gone "${TEMPLATE_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete list-templates-after-delete -- gcloud colab runtime-templates list --region="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  LIST_DEL_RESP="${MV_RUN_DIR}/cloud/delete-list-templates-after-delete.txt"
  LIST_DEL_JSON="${MV_RUN_DIR}/cloud/delete-list-templates-after-delete.json"
  mv_strip_cli_json "${LIST_DEL_RESP}" "${LIST_DEL_JSON}"
  if jq -e --arg id "${TEMPLATE_ID}" '[.[]? | select(.name | endswith("/" + $id))] | length == 0' "${LIST_DEL_JSON}" >/dev/null 2>&1; then
    mv_record delete "functional check: deleted template no longer in list" PASS "${LIST_DEL_JSON#"${MV_RUN_DIR}"/}" ""
  else
    mv_record delete "functional check: deleted template no longer in list" FAIL "${LIST_DEL_JSON#"${MV_RUN_DIR}"/}" "template ${TEMPLATE_ID} still present in list"
  fi
fi

# Audit log verification:
# Verify DeleteNotebookRuntimeTemplate in Cloud Audit Logs
EXPECTED_AUDIT="DeleteNotebookRuntimeTemplate"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="UpdateNotebookRuntimeTemplate,DeleteNotebookRuntimeTemplate"
fi
mv_expect_audit delete audit-template-delete "notebookRuntimeTemplates/${TEMPLATE_ID}" "${EXPECTED_AUDIT}" 180

# Verify CreateNotebookRuntimeTemplate in Cloud Audit Logs
CREATE_AUDIT_OUT="cloud/delete-audit-template-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND protoPayload.methodName:\"CreateNotebookRuntimeTemplate\" AND (protoPayload.request.notebookRuntimeTemplateId=\"${TEMPLATE_ID}\" OR protoPayload.response.name:\"${TEMPLATE_ID}\" OR operation.id:\"${TEMPLATE_ID}\") AND timestamp>=\"${MV_STARTED_UTC}\""
start=$(date +%s)
while :; do
  gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
    >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
  GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
  [[ "${GOT_CREATE}" == "CreateNotebookRuntimeTemplate" ]] && break
  (($(date +%s) - start > 120)) && break
  sleep 10
done
mv_expect_eq delete "audit log CreateNotebookRuntimeTemplate called" "CreateNotebookRuntimeTemplate" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --timeout=300s >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
