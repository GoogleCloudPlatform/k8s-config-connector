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

# Human-style validation of the DesignCenterConnection controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/designcenterconnection/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the designcenterconnection-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing connections and checking destination component)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/designcenter/v1alpha1/designcenterconnection/designcenterconnection-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DesignCenterConnection
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
SPACE_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print([d['metadata']['name'] for d in docs if d.get('kind')=='DesignCenterSpace'][0])")"
TEMPLATE_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print([d['metadata']['name'] for d in docs if d.get('kind')=='DesignCenterApplicationTemplate'][0])")"
LOCATION="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); locs = [d['spec'].get('location') for d in docs if d.get('kind')=='DesignCenterSpace']; print(locs[0] if locs and locs[0] else 'us-central1')")"
LOCATION="${LOCATION:-us-central1}"

# List of component dependency names in definition order
mapfile -t COMP_NAMES < <(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print('\n'.join([d['metadata']['name'] for d in docs if d.get('kind')=='DesignCenterComponent']))")

SRC_COMP_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); p = doc['spec']['parentRef']; print(p.get('name') or p.get('external','').split('/')[-1])")"
DEST_COMP_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); d = doc['spec']['destinationComponentRef']; print(d.get('name') or d.get('external','').split('/')[-1])")"
CONNECTION_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
CONNECTION_ID="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['spec'].get('resourceID') or doc['metadata']['name'])")"

SPACE_ID="${SPACE_K8S}"
TEMPLATE_ID="${TEMPLATE_K8S}"

DC="https://designcenter.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
SPACE_URL="${DC}/spaces/${SPACE_ID}"
TEMPLATE_URL="${SPACE_URL}/applicationTemplates/${TEMPLATE_ID}"
SRC_COMP_URL="${TEMPLATE_URL}/components/${SRC_COMP_K8S}"
DEST_COMP_URL="${TEMPLATE_URL}/components/${DEST_COMP_K8S}"
CONNECTION_URL="${SRC_COMP_URL}/connections/${CONNECTION_ID}"

EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/spaces/${SPACE_ID}/applicationTemplates/${TEMPLATE_ID}/components/${SRC_COMP_K8S}/connections/${CONNECTION_ID}"
EXPECTED_DEST_COMP_URI="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/spaces/${SPACE_ID}/applicationTemplates/${TEMPLATE_ID}/components/${DEST_COMP_K8S}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get designcenterconnection "${CONNECTION_K8S}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterConnection "${CONNECTION_K8S}" 300
    for ((i=${#COMP_NAMES[@]}-1; i>=0; i--)); do
      local comp="${COMP_NAMES[i]}"
      mv_kubectl get designcentercomponent "${comp}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterComponent "${comp}" 300
    done
    mv_kubectl get designcenterapplicationtemplate "${TEMPLATE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterApplicationTemplate "${TEMPLATE_K8S}" 300
    mv_kubectl get designcenterspace "${SPACE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterSpace "${SPACE_K8S}" 300
  fi

  local code_conn
  code_conn="$(mv_rest cleanup leakcheck-connection GET "${CONNECTION_URL}")"
  if [[ "${code_conn}" == "404" ]]; then
    mv_record cleanup "no leaked GCP connection" PASS cloud/cleanup-leakcheck-connection.json "HTTP 404"
  elif [[ "${code_conn}" != "200" ]]; then
    mv_record cleanup "no leaked GCP connection" FAIL cloud/cleanup-leakcheck-connection.json \
      "could not verify (HTTP ${code_conn}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CONNECTION_URL}"
  else
    mv_record cleanup "no leaked GCP connection" FAIL cloud/cleanup-leakcheck-connection.json \
      "HTTP ${code_conn}; clean up manually: DELETE ${CONNECTION_URL}"
  fi

  for comp in "${COMP_NAMES[@]}"; do
    local c_url="${TEMPLATE_URL}/components/${comp}"
    local code_comp
    code_comp="$(mv_rest cleanup "leakcheck-comp-${comp}" GET "${c_url}")"
    if [[ "${code_comp}" == "404" ]]; then
      mv_record cleanup "no leaked GCP component ${comp}" PASS "cloud/cleanup-leakcheck-comp-${comp}.json" "HTTP 404"
    elif [[ "${code_comp}" != "200" ]]; then
      mv_record cleanup "no leaked GCP component ${comp}" FAIL "cloud/cleanup-leakcheck-comp-${comp}.json" \
        "could not verify (HTTP ${code_comp}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${c_url}"
    else
      mv_record cleanup "no leaked GCP component ${comp}" FAIL "cloud/cleanup-leakcheck-comp-${comp}.json" \
        "HTTP ${code_comp}; clean up manually: DELETE ${c_url}"
    fi
  done

  local code_tpl
  code_tpl="$(mv_rest cleanup leakcheck-template GET "${TEMPLATE_URL}")"
  if [[ "${code_tpl}" == "404" ]]; then
    mv_record cleanup "no leaked GCP application template" PASS cloud/cleanup-leakcheck-template.json "HTTP 404"
  elif [[ "${code_tpl}" != "200" ]]; then
    mv_record cleanup "no leaked GCP application template" FAIL cloud/cleanup-leakcheck-template.json \
      "could not verify (HTTP ${code_tpl}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${TEMPLATE_URL}"
  else
    mv_record cleanup "no leaked GCP application template" FAIL cloud/cleanup-leakcheck-template.json \
      "HTTP ${code_tpl}; clean up manually: DELETE ${TEMPLATE_URL}"
  fi

  local code_space
  code_space="$(mv_rest cleanup leakcheck-space GET "${SPACE_URL}")"
  if [[ "${code_space}" == "404" ]]; then
    mv_record cleanup "no leaked GCP space" PASS cloud/cleanup-leakcheck-space.json "HTTP 404"
  elif [[ "${code_space}" != "200" ]]; then
    mv_record cleanup "no leaked GCP space" FAIL cloud/cleanup-leakcheck-space.json \
      "could not verify (HTTP ${code_space}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SPACE_URL}"
  else
    mv_record cleanup "no leaked GCP space" FAIL cloud/cleanup-leakcheck-space.json \
      "HTTP ${code_space}; clean up manually: DELETE ${SPACE_URL}"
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
# Every API the controller, the dependencies and the out-of-band checks call.
mv_enable_apis setup designcenter.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
mv_apply deps "${DEPS}"
mv_wait_ready deps DesignCenterSpace "${SPACE_K8S}" 300
mv_wait_http deps space "${SPACE_URL}" 200
mv_wait_ready deps DesignCenterApplicationTemplate "${TEMPLATE_K8S}" 300
mv_wait_http deps template "${TEMPLATE_URL}" 200

for comp in "${COMP_NAMES[@]}"; do
  mv_wait_ready deps DesignCenterComponent "${comp}" 300
  mv_wait_http deps "comp-${comp}" "${TEMPLATE_URL}/components/${comp}" 200
done

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DesignCenterConnection "${CONNECTION_K8S}" 300
SNAP="$(mv_snapshot create DesignCenterConnection "${CONNECTION_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create connection "${CONNECTION_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud resource name matches expected ID" "${MV_RUN_DIR}/cloud/create-connection.json" '.name' "${EXPECTED_NAME}"
mv_expect_jq create "cloud destinationComponentUri matches spec" "${MV_RUN_DIR}/cloud/create-connection.json" '.destinationComponentUri' "${EXPECTED_DEST_COMP_URI}"

WANT_SRC_ROLES="$(jq -r '(.spec.sourceComponentParameters[]? | select(.key=="service_account_project_roles") | .value.listValue.values[0].stringValue) // empty' "${SNAP}")"
if [[ -n "${WANT_SRC_ROLES}" ]]; then
  mv_expect_jq create "cloud parameter service_account_project_roles matches spec" "${MV_RUN_DIR}/cloud/create-connection.json" \
    '(.sourceComponentParameters[]? | select(.key=="service_account_project_roles") | .value[0]) // empty' "${WANT_SRC_ROLES}"
fi

WANT_DEST_SECRET="$(jq -r '(.spec.destinationComponentParameters[]? | select(.key=="secret_data") | .value.stringValue) // empty' "${SNAP}")"
if [[ -n "${WANT_DEST_SECRET}" ]]; then
  mv_expect_jq create "cloud parameter secret_data matches spec" "${MV_RUN_DIR}/cloud/create-connection.json" \
    '(.destinationComponentParameters[]? | select(.key=="secret_data") | .value) // empty' "${WANT_DEST_SECRET}"
fi

mv_record create "gcloud CLI surface" INFO "cloud/create-connection.json" "no gcloud CLI command for designcenter; REST GET used out of band"

# Functional check: ListConnections contains the newly created connection
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-connections GET "${SRC_COMP_URL}/connections")"
  mv_expect_http create "REST GET list-connections returns 200" 200 "${LIST_CODE}" "cloud/create-list-connections.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.connections[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-connections.json")"
  mv_expect_eq create "ListConnections returns created connection" "${EXPECTED_NAME}" "${FOUND_NAME}" cloud/create-list-connections.json

  DEST_COMP_CODE="$(mv_rest create dest-component GET "${DEST_COMP_URL}")"
  mv_expect_http create "REST GET dest-component returns 200" 200 "${DEST_COMP_CODE}" "cloud/create-dest-component.json"
  FOUND_CONN_ON_DEST="$(jq -r --arg CONN "${EXPECTED_NAME}" '[.connectionsParameters[]? | select(.connection==$CONN)][0].connection // empty' "${MV_RUN_DIR}/cloud/create-dest-component.json")"
  if [[ -n "${FOUND_CONN_ON_DEST}" ]]; then
    mv_record create "destination component reflects connection" PASS cloud/create-dest-component.json "${FOUND_CONN_ON_DEST}"
  else
    mv_record create "destination component reflects connection" INFO cloud/create-dest-component.json "not present in connectionsParameters"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DesignCenterConnection "${CONNECTION_K8S}" 300
SNAP="$(mv_snapshot update DesignCenterConnection "${CONNECTION_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

mv_wait_http update connection "${CONNECTION_URL}" 200

# Verify preserved and updated fields
mv_expect_jq update "cloud destinationComponentUri preserved" "${MV_RUN_DIR}/cloud/update-connection.json" '.destinationComponentUri' "${EXPECTED_DEST_COMP_URI}"

WANT_SRC_ROLES="$(jq -r '(.spec.sourceComponentParameters[]? | select(.key=="service_account_project_roles") | .value.listValue.values[0].stringValue) // empty' "${SNAP}")"
if [[ -n "${WANT_SRC_ROLES}" ]]; then
  mv_expect_jq update "cloud parameter service_account_project_roles matches spec" "${MV_RUN_DIR}/cloud/update-connection.json" \
    '(.sourceComponentParameters[]? | select(.key=="service_account_project_roles") | .value[0]) // empty' "${WANT_SRC_ROLES}"
fi

WANT_DEST_SECRET="$(jq -r '(.spec.destinationComponentParameters[]? | select(.key=="secret_data") | .value.stringValue) // empty' "${SNAP}")"
if [[ -n "${WANT_DEST_SECRET}" ]]; then
  mv_expect_jq update "cloud parameter secret_data updated to new spec" "${MV_RUN_DIR}/cloud/update-connection.json" \
    '(.destinationComponentParameters[]? | select(.key=="secret_data") | .value) // empty' "${WANT_DEST_SECRET}"
fi

CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-connection.json")"
UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-connection.json")"
mv_record update "createTime preserved, updateTime updated" INFO cloud/update-connection.json "createTime=${CREATE_T} updateTime=${UPDATE_T}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest update list-connections GET "${SRC_COMP_URL}/connections")"
  mv_expect_http update "REST GET list-connections returns 200" 200 "${LIST_CODE}" "cloud/update-list-connections.json"
  if [[ -n "${WANT_DEST_SECRET}" ]]; then
    UPDATED_PARAM="$(jq -r --arg NAME "${EXPECTED_NAME}" '([.connections[]? | select(.name==$NAME)][0].destinationComponentParameters[]? | select(.key=="secret_data") | .value) // empty' "${MV_RUN_DIR}/cloud/update-list-connections.json")"
    mv_expect_eq update "ListConnections reflects updated secret_data" "${WANT_DEST_SECRET}" "${UPDATED_PARAM}" cloud/update-list-connections.json
  fi

  DEST_COMP_CODE="$(mv_rest update dest-component GET "${DEST_COMP_URL}")"
  mv_expect_http update "REST GET dest-component returns 200" 200 "${DEST_COMP_CODE}" "cloud/update-dest-component.json"
  if [[ -n "${WANT_DEST_SECRET}" ]]; then
    DEST_CONNECTED_PARAM="$(jq -r --arg CONN "${EXPECTED_NAME}" '([.connectionsParameters[]? | select(.connection==$CONN)][0].parameters[]? | select(.key=="secret_data") | .value) // empty' "${MV_RUN_DIR}/cloud/update-dest-component.json")"
    mv_expect_eq update "destination component reflects connection parameter secret_data" "${WANT_DEST_SECRET}" "${DEST_CONNECTED_PARAM}" cloud/update-dest-component.json
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DesignCenterConnection "${CONNECTION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# Audit log check for DesignCenterConnection:
# In Cloud Audit Logs:
# 1) CreateConnection has protoPayload.resourceName as parent component and
#    request.connectionId as the connection ID.
# 2) UpdateConnection and DeleteConnection have protoPayload.resourceName
#    as the full connection resource name.
# Filtering on the connection ID catches all three methods.
expect_connection_audit() {
  local phase="$1" label="$2" connection_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"designcenter.googleapis.com\" AND \"${connection_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 15
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${connection_id}" "${want}" "${got}" "${out}"
}

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DesignCenterConnection "${CONNECTION_K8S}" 300
mv_wait_http delete connection-gone "${CONNECTION_URL}" 404
expect_connection_audit delete audit-connection "${CONNECTION_ID}" \
  "CreateConnection,UpdateConnection,DeleteConnection"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-connections GET "${SRC_COMP_URL}/connections")"
  mv_expect_http delete "REST GET list-connections returns 200" 200 "${LIST_CODE}" "cloud/delete-list-connections.json"
  FOUND_DELETED="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.connections[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-connections.json")"
  mv_expect_eq delete "ListConnections no longer contains deleted connection" "" "${FOUND_DELETED}" cloud/delete-list-connections.json
fi

# --- Phase: dependency teardown ----------------------------------------------
for ((i=${#COMP_NAMES[@]}-1; i>=0; i--)); do
  comp="${COMP_NAMES[i]}"
  mv_delete teardown DesignCenterComponent "${comp}" 300
  mv_wait_http teardown "comp-gone-${comp}" "${TEMPLATE_URL}/components/${comp}" 404
done

mv_delete teardown DesignCenterApplicationTemplate "${TEMPLATE_K8S}" 300
mv_wait_http teardown template-gone "${TEMPLATE_URL}" 404

mv_delete teardown DesignCenterSpace "${SPACE_K8S}" 300
mv_wait_http teardown space-gone "${SPACE_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
