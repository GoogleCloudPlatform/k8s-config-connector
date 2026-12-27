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

# Human-style validation of the ApigeeEnvgroup controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apigeeenvgroup/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/apigee/v1beta1/apigeeenvgroup/apigeeenvgroup-full)
#   FUNCTIONAL=1     run functional check (REST list envgroups and attachments)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apigee/v1beta1/apigeeenvgroup/apigeeenvgroup-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ApigeeEnvgroup
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

ENVGROUP_K8S="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
ENVGROUP_RES_ID="$(python3 -c "import yaml; doc=yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('resourceID') or '')")"
ENVGROUP_ID="${ENVGROUP_RES_ID:-${ENVGROUP_K8S}}"

PARSED_ORG="$(python3 -c "
import yaml
create_doc = yaml.safe_load(open('${CREATE}'))
org_ref = create_doc.get('spec', {}).get('organizationRef', {}).get('external', '')
org_id = '${GCP_PROJECT_ID}'
if 'organizations/' in org_ref:
    org_id = org_ref.split('organizations/')[1].split('/')[0]
print(org_id)
")"
ORG_ID="${PARSED_ORG:-${GCP_PROJECT_ID}}"

APIGEE_API="https://apigee.googleapis.com/v1"
ORG_URL="${APIGEE_API}/organizations/${ORG_ID}"
ENVGROUP_URL="${ORG_URL}/envgroups/${ENVGROUP_ID}"
ENVGROUP_LIST_URL="${ORG_URL}/envgroups"
ENVGROUP_ATTACHMENTS_URL="${ENVGROUP_URL}/attachments"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${ENVGROUP_K8S}" ]]; then
      mv_kubectl get apigeeenvgroup "${ENVGROUP_K8S}" >/dev/null 2>&1 && mv_delete cleanup ApigeeEnvgroup "${ENVGROUP_K8S}" 300
    fi
    if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-envgroup GET "${ENVGROUP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (envgroup gone)" PASS cloud/cleanup-leakcheck-envgroup.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (envgroup gone)" FAIL cloud/cleanup-leakcheck-envgroup.json \
      "could not verify (HTTP ${code}); check manually via REST ${ENVGROUP_URL}"
  else
    mv_record cleanup "no leaked GCP resources (envgroup gone)" FAIL cloud/cleanup-leakcheck-envgroup.json \
      "HTTP ${code}; clean up manually via REST: DELETE ${ENVGROUP_URL}"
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
mv_enable_apis setup apigee.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  sleep 5
else
  mv_record deps "dependencies" INFO "" "no dependencies required (Apigee organization already exists)"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ApigeeEnvgroup "${ENVGROUP_K8S}" 600
SNAP="$(mv_snapshot create ApigeeEnvgroup "${ENVGROUP_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "status.externalRef matches expected format" "${SNAP}" '.status.externalRef' "organizations/${ORG_ID}/envgroups/${ENVGROUP_ID}"

mv_wait_http create envgroup "${ENVGROUP_URL}" 200 300
WANT_NAME="$(jq -r '.spec.resourceID // .metadata.name' "${SNAP}")"
WANT_HOSTNAMES="$(jq -r '[.spec.hostnames[]?] | sort | join(",")' "${SNAP}")"

mv_expect_jq create "cloud envgroup name matches resourceID" "${MV_RUN_DIR}/cloud/create-envgroup.json" '.name' "${WANT_NAME}"
mv_expect_eq create "cloud hostnames match spec" "${WANT_HOSTNAMES}" "$(jq -r '[.hostnames[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-envgroup.json")" cloud/create-envgroup.json
mv_expect_jq create "cloud envgroup state is ACTIVE" "${MV_RUN_DIR}/cloud/create-envgroup.json" '.state' "ACTIVE"

mv_expect_jq create "status.observedState.state matches cloud state" "${SNAP}" '.status.observedState.state' "ACTIVE"
mv_expect_jq create "status.observedState.name matches cloud name" "${SNAP}" '.status.observedState.name' "${ENVGROUP_ID}"

mv_record create "gcloud apigee cli surface" INFO "" "gcloud apigee CLI has no envgroups command; verified out of band via REST API"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-envgroups GET "${ENVGROUP_LIST_URL}")"
  mv_expect_http create "REST list envgroups responds 200" 200 "${LIST_CODE}" "cloud/create-list-envgroups.json"
  if grep -q "\"${ENVGROUP_ID}\"" "${MV_RUN_DIR}/cloud/create-list-envgroups.json"; then
    mv_record create "envgroup is listed in organization envgroups" PASS cloud/create-list-envgroups.json "found ${ENVGROUP_ID}"
  else
    mv_record create "envgroup is listed in organization envgroups" FAIL cloud/create-list-envgroups.json "not found in list"
  fi

  ATT_CODE="$(mv_rest create list-attachments GET "${ENVGROUP_ATTACHMENTS_URL}")"
  mv_expect_http create "REST list envgroup attachments responds 200" 200 "${ATT_CODE}" "cloud/create-list-attachments.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ApigeeEnvgroup "${ENVGROUP_K8S}" 300
  UPD_SNAP="$(mv_snapshot update ApigeeEnvgroup "${ENVGROUP_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${UPD_SNAP}" '.metadata.generation' "2"
  mv_expect_jq update "status.externalRef still matches after update" "${UPD_SNAP}" '.status.externalRef' "organizations/${ORG_ID}/envgroups/${ENVGROUP_ID}"

  mv_wait_http update envgroup "${ENVGROUP_URL}" 200 300
  WANT_UPD_HOSTNAMES="$(jq -r '[.spec.hostnames[]?] | sort | join(",")' "${UPD_SNAP}")"
  mv_expect_eq update "cloud hostnames updated to new spec" "${WANT_UPD_HOSTNAMES}" "$(jq -r '[.hostnames[]?] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-envgroup.json")" cloud/update-envgroup.json

  CREATED_AT="$(jq -r '.createdAt // empty' "${MV_RUN_DIR}/cloud/create-envgroup.json")"
  LAST_MOD_AT="$(jq -r '.lastModifiedAt // empty' "${MV_RUN_DIR}/cloud/update-envgroup.json")"
  mv_record update "createdAt / lastModifiedAt after update" INFO cloud/update-envgroup.json "createdAt: ${CREATED_AT}, lastModifiedAt: ${LAST_MOD_AT}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    LIST_UPD_CODE="$(mv_rest update list-envgroups GET "${ENVGROUP_LIST_URL}")"
    mv_expect_http update "REST list envgroups responds 200 after update" 200 "${LIST_UPD_CODE}" "cloud/update-list-envgroups.json"
    if grep -q "\"${ENVGROUP_ID}\"" "${MV_RUN_DIR}/cloud/update-list-envgroups.json"; then
      mv_record update "envgroup still listed in organization envgroups" PASS cloud/update-list-envgroups.json "found ${ENVGROUP_ID}"
    else
      mv_record update "envgroup still listed in organization envgroups" FAIL cloud/update-list-envgroups.json "not found in list"
    fi
  fi
else
  mv_record update "no update manifest provided" INFO "${SNAP#"${MV_RUN_DIR}"/}" "update phase skipped"
fi

# Audit log check for ApigeeEnvgroup:
# In Cloud Audit Logs:
# 1) CreateEnvironmentGroup has protoPayload.resourceName as parent organization (organizations/<org>)
#    and request.environmentGroup.name as the envgroup ID.
# 2) UpdateEnvironmentGroup and DeleteEnvironmentGroup have protoPayload.resourceName
#    as the full envgroup resource name (organizations/<org>/envgroups/<id>).
# Filtering by protoPayload.serviceName="apigee.googleapis.com" AND "${envgroup_id}" catches all three methods.
expect_envgroup_audit() {
  local phase="$1" label="$2" envgroup_id="$3" want="$4" timeout="${5:-180}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"apigee.googleapis.com\" AND \"${envgroup_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(mv_audit_calls "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 10
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on ${envgroup_id}" "${want}" "${got}" "${out}"
}

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ApigeeEnvgroup "${ENVGROUP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ApigeeEnvgroup "${ENVGROUP_K8S}" 300
mv_wait_http delete envgroup-gone "${ENVGROUP_URL}" 404 300

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_DEL_CODE="$(mv_rest delete list-envgroups-after-delete GET "${ENVGROUP_LIST_URL}")"
  if [[ "${LIST_DEL_CODE}" == "200" ]]; then
    if grep -q "\"${ENVGROUP_ID}\"" "${MV_RUN_DIR}/cloud/delete-list-envgroups-after-delete.json"; then
      mv_record delete "envgroup absent from organization list after deletion" FAIL cloud/delete-list-envgroups-after-delete.json "still present"
    else
      mv_record delete "envgroup absent from organization list after deletion" PASS cloud/delete-list-envgroups-after-delete.json "not present"
    fi
  else
    mv_record delete "list envgroups after deletion" INFO cloud/delete-list-envgroups-after-delete.json "HTTP ${LIST_DEL_CODE}"
  fi
fi

# Audit logs check:
EXPECTED_AUDIT="CreateEnvironmentGroup,DeleteEnvironmentGroup"
if [[ -n "${UPDATE:-}" && -f "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateEnvironmentGroup,UpdateEnvironmentGroup,DeleteEnvironmentGroup"
fi
expect_envgroup_audit delete audit-envgroup "${ENVGROUP_ID}" "${EXPECTED_AUDIT}"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS:-}" && -f "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
