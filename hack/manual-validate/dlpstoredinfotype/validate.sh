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

# Human-style validation of the DLPStoredInfoType controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dlpstoredinfotype/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the regexstoredinfotype test fixture)
#   FUNCTIONAL=1     run functional check (inspect content via DLP API using the stored info type)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dlp/v1beta1/dlpstoredinfotype/regexstoredinfotype}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DLPStoredInfoType
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if 'annotations:' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
with open(sys.argv[1], 'w') as f:
    f.write(content)
" "${manifest}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ensure_direct_reconciler "${CREATE}"

# Update manifest: use fixture update.yaml if present; otherwise synthesize one from create.yaml
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  ensure_direct_reconciler "${UPDATE}"
else
  mkdir -p "${MV_RUN_DIR}/rendered"
  UPDATE="${MV_RUN_DIR}/rendered/update.yaml"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    doc = yaml.safe_load(f)
spec = doc.get('spec', {})
if 'displayName' in spec:
    spec['displayName'] = spec['displayName'] + '-updated'
if 'description' in spec:
    spec['description'] = spec['description'] + ' (updated)'
if 'regex' in spec and isinstance(spec['regex'], dict):
    if 'pattern' in spec['regex']:
        spec['regex']['pattern'] = '([0-9]*)(.+)'
    if 'groupIndexes' in spec['regex']:
        spec['regex']['groupIndexes'] = [0]
elif 'dictionary' in spec and isinstance(spec['dictionary'], dict):
    wl = spec['dictionary'].get('wordList')
    if wl and 'words' in wl:
        wl['words'].append('maybe')
with open(sys.argv[2], 'w') as f:
    yaml.dump(doc, f)
" "${CREATE}" "${UPDATE}"
fi

K8S_NAME="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc["metadata"]["name"])' "${CREATE}")"
LOCATION="$(python3 -c 'import sys, yaml; doc = yaml.safe_load(open(sys.argv[1])); print(doc.get("spec", {}).get("location", "us-west2"))' "${CREATE}")"
LIST_URL="https://dlp.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/storedInfoTypes"

STORED_INFO_TYPE_ID=""
CLOUD_NAME=""
RESOURCE_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dlpstoredinfotype "${K8S_NAME}" >/dev/null 2>&1 && mv_delete cleanup DLPStoredInfoType "${K8S_NAME}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >/dev/null 2>&1 || true
    fi
  fi

  if [[ -n "${RESOURCE_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-storedinfotype GET "${RESOURCE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (storedInfoType gone)" PASS cloud/cleanup-leakcheck-storedinfotype.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (storedInfoType gone)" FAIL cloud/cleanup-leakcheck-storedinfotype.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${RESOURCE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (storedInfoType gone)" FAIL cloud/cleanup-leakcheck-storedinfotype.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${RESOURCE_URL}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (storedInfoType never created)" PASS "" "RESOURCE_URL unset"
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
mv_enable_apis setup dlp.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_record deps "dependencies" INFO "" "dependencies applied"
else
  mv_record deps "dependencies" INFO "" "none required for DLPStoredInfoType fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DLPStoredInfoType "${K8S_NAME}" 300
SNAP="$(mv_snapshot create DLPStoredInfoType "${K8S_NAME}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"

# Find the storedInfoType in GCP out-of-band via ListStoredInfoTypes
start=$(date +%s)
while :; do
  mv_rest create list-storedinfotypes GET "${LIST_URL}" >/dev/null
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="$(jq -r --arg ref "${STATUS_REF}" '[.storedInfoTypes[]? | select(.name==$ref)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-storedinfotypes.json" 2>/dev/null || true)"
  fi
  if [[ -z "${CLOUD_NAME}" && -n "${WANT_DISPLAY_NAME}" ]]; then
    CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.storedInfoTypes[]? | select(.currentVersion.config.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-storedinfotypes.json" 2>/dev/null || true)"
  fi
  if [[ -z "${CLOUD_NAME}" && -n "${WANT_DESCRIPTION}" ]]; then
    CLOUD_NAME="$(jq -r --arg desc "${WANT_DESCRIPTION}" '[.storedInfoTypes[]? | select(.currentVersion.config.description==$desc)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-storedinfotypes.json" 2>/dev/null || true)"
  fi
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 60)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListStoredInfoTypes contains created stored info type" PASS cloud/create-list-storedinfotypes.json "${CLOUD_NAME}"
  STORED_INFO_TYPE_ID="${CLOUD_NAME##*/}"
  RESOURCE_URL="https://dlp.googleapis.com/v2/${CLOUD_NAME}"
else
  mv_record create "ListStoredInfoTypes contains created stored info type" FAIL cloud/create-list-storedinfotypes.json "not found in ${LIST_URL}"
  if [[ -n "${STATUS_REF}" ]]; then
    CLOUD_NAME="${STATUS_REF}"
    STORED_INFO_TYPE_ID="${CLOUD_NAME##*/}"
    RESOURCE_URL="https://dlp.googleapis.com/v2/${CLOUD_NAME}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${CLOUD_NAME}" ]]; then
  mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

mv_wait_http create storedinfotype "${RESOURCE_URL}" 200
CREATE_JSON="${MV_RUN_DIR}/cloud/create-storedinfotype.json"

# CLI surface check
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no stable 'gcloud dlp stored-info-types' CLI command; validated via raw REST API"

# Verify every spec field against the cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${CREATE_JSON}" '.currentVersion.config.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CREATE_JSON}" '.currentVersion.config.description' "${WANT_DESCRIPTION}"
fi

WANT_REGEX_PATTERN="$(jq -r '.spec.regex.pattern // empty' "${SNAP}")"
if [[ -n "${WANT_REGEX_PATTERN}" ]]; then
  mv_expect_jq create "cloud regex pattern matches spec" "${CREATE_JSON}" '.currentVersion.config.regex.pattern' "${WANT_REGEX_PATTERN}"
  WANT_GROUP_INDEXES="$(jq -r '[.spec.regex.groupIndexes[]? // empty] | map(tostring) | join(",")' "${SNAP}")"
  mv_expect_jq create "cloud regex groupIndexes match spec" "${CREATE_JSON}" '[.currentVersion.config.regex.groupIndexes[]?] | map(tostring) | join(",")' "${WANT_GROUP_INDEXES}"
fi

WANT_WORDS="$(jq -r '[.spec.dictionary.wordList.words[]? // empty] | join(",")' "${SNAP}")"
if [[ -n "${WANT_WORDS}" ]]; then
  mv_expect_jq create "cloud dictionary wordList words match spec" "${CREATE_JSON}" '[.currentVersion.config.dictionary.wordList.words[]?] | join(",")' "${WANT_WORDS}"
fi

WANT_GCS_PATH="$(jq -r '.spec.dictionary.cloudStoragePath.path // empty' "${SNAP}")"
if [[ -n "${WANT_GCS_PATH}" ]]; then
  mv_expect_jq create "cloud dictionary cloudStoragePath matches spec" "${CREATE_JSON}" '.currentVersion.config.dictionary.cloudStoragePath.path' "${WANT_GCS_PATH}"
fi

# Functional check: call content:inspect referencing the stored info type
INSPECT_URL="https://dlp.googleapis.com/v2/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/content:inspect"
if [[ "${FUNCTIONAL}" == "1" && -n "${CLOUD_NAME}" ]]; then
  INSPECT_BODY='{"inspectConfig":{"customInfoTypes":[{"infoType":{"name":"CUSTOM_FINDING"},"storedType":{"name":"'"${CLOUD_NAME}"'"}}],"includeQuote":true},"item":{"value":"Scanning text: test123abc matching regex aye nay"}}'
  INSPECT_CODE="$(mv_rest create content-inspect POST "${INSPECT_URL}" "${INSPECT_BODY}")"
  mv_expect_http create "REST POST content:inspect returns 200" 200 "${INSPECT_CODE}" "cloud/create-content-inspect.json"
  FINDING_NAME="$(jq -r '[.result.findings[]? | select(.infoType.name=="CUSTOM_FINDING")][0].infoType.name // empty' "${MV_RUN_DIR}/cloud/create-content-inspect.json")"
  mv_expect_eq create "content:inspect successfully evaluated stored info type" "CUSTOM_FINDING" "${FINDING_NAME}" "cloud/create-content-inspect.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update DLPStoredInfoType "${K8S_NAME}" 300
  SNAP_UPD="$(mv_snapshot update DLPStoredInfoType "${K8S_NAME}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"

  mv_wait_http update storedinfotype "${RESOURCE_URL}" 200
  UPDATE_JSON="${MV_RUN_DIR}/cloud/update-storedinfotype.json"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated" "${UPDATE_JSON}" '.currentVersion.config.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi
  WANT_UPD_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated" "${UPDATE_JSON}" '.currentVersion.config.description' "${WANT_UPD_DESCRIPTION}"
  fi
  WANT_UPD_PATTERN="$(jq -r '.spec.regex.pattern // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_PATTERN}" ]]; then
    mv_expect_jq update "cloud regex pattern updated" "${UPDATE_JSON}" '.currentVersion.config.regex.pattern' "${WANT_UPD_PATTERN}"
  fi
  WANT_UPD_GROUP_INDEXES="$(jq -r '[.spec.regex.groupIndexes[]? // empty] | map(tostring) | join(",")' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_GROUP_INDEXES}" ]]; then
    mv_expect_jq update "cloud regex groupIndexes updated" "${UPDATE_JSON}" '[.currentVersion.config.regex.groupIndexes[]?] | map(tostring) | join(",")' "${WANT_UPD_GROUP_INDEXES}"
  fi
  WANT_UPD_WORDS="$(jq -r '[.spec.dictionary.wordList.words[]? // empty] | join(",")' "${SNAP_UPD}")"
  if [[ -n "${WANT_UPD_WORDS}" ]]; then
    mv_expect_jq update "cloud dictionary wordList words updated" "${UPDATE_JSON}" '[.currentVersion.config.dictionary.wordList.words[]?] | join(",")' "${WANT_UPD_WORDS}"
  fi

  CREATE_TIME="$(jq -r '.currentVersion.createTime // empty' "${CREATE_JSON}")"
  UPDATE_TIME="$(jq -r '.currentVersion.createTime // empty' "${UPDATE_JSON}")"
  mv_record update "currentVersion createTime before/after update" INFO cloud/update-storedinfotype.json "${CREATE_TIME} -> ${UPDATE_TIME}"

  # Functional check on updated resource
  if [[ "${FUNCTIONAL}" == "1" && -n "${CLOUD_NAME}" ]]; then
    UPD_INSPECT_BODY='{"inspectConfig":{"customInfoTypes":[{"infoType":{"name":"CUSTOM_FINDING"},"storedType":{"name":"'"${CLOUD_NAME}"'"}}],"includeQuote":true},"item":{"value":"Scanning text: 987654321 matching updated regex aye nay maybe"}}'
    UPD_INSPECT_CODE="$(mv_rest update content-inspect POST "${INSPECT_URL}" "${UPD_INSPECT_BODY}")"
    mv_expect_http update "REST POST content:inspect returns 200 on updated stored info type" 200 "${UPD_INSPECT_CODE}" "cloud/update-content-inspect.json"
    UPD_FINDING_NAME="$(jq -r '[.result.findings[]? | select(.infoType.name=="CUSTOM_FINDING")][0].infoType.name // empty' "${MV_RUN_DIR}/cloud/update-content-inspect.json")"
    mv_expect_eq update "content:inspect successfully evaluated updated stored info type" "CUSTOM_FINDING" "${UPD_FINDING_NAME}" "cloud/update-content-inspect.json"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady DLPStoredInfoType "${K8S_NAME}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DLPStoredInfoType "${K8S_NAME}" 300
mv_wait_http delete storedinfotype-gone "${RESOURCE_URL}" 404

# Verify CreateStoredInfoType call in audit logs since resource creation
CREATE_AUDIT_FILTER="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.methodName=\"google.privacy.dlp.v2.DlpService.CreateStoredInfoType\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${CREATE_AUDIT_FILTER}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
  >"${MV_RUN_DIR}/cloud/delete-audit-create.json" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/cloud/delete-audit-create.json"
if jq -e 'length > 0' "${MV_RUN_DIR}/cloud/delete-audit-create.json" >/dev/null 2>&1; then
  mv_record delete "audit log write call CreateStoredInfoType" PASS cloud/delete-audit-create.json "CreateStoredInfoType"
else
  mv_record delete "audit log write call CreateStoredInfoType" FAIL cloud/delete-audit-create.json "not found in audit logs"
fi

WANT_AUDIT="UpdateStoredInfoType,DeleteStoredInfoType"
if [[ -z "${UPDATE}" ]]; then
  WANT_AUDIT="DeleteStoredInfoType"
fi
mv_expect_audit delete audit-infotype "storedInfoTypes/${STORED_INFO_TYPE_ID}" "${WANT_AUDIT}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  DEL_INSPECT_BODY='{"inspectConfig":{"customInfoTypes":[{"infoType":{"name":"CUSTOM_FINDING"},"storedType":{"name":"'"${CLOUD_NAME}"'"}}],"includeQuote":true},"item":{"value":"Scanning text: test123abc matching regex aye nay"}}'
  DEL_INSPECT_CODE="$(mv_rest delete content-inspect-gone POST "${INSPECT_URL}" "${DEL_INSPECT_BODY}")"
  mv_expect_eq delete "content:inspect referencing deleted stored info type fails with 404" "404" "${DEL_INSPECT_CODE}" "cloud/delete-content-inspect-gone.json"
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_record teardown "dependencies" INFO "" "dependencies cleaned up"
else
  mv_record teardown "dependencies" INFO "" "none required"
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
