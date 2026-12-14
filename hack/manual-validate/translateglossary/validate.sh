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

# Human-style validation of the TranslateGlossary controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/translateglossary/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the translateglossary-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (REST list glossaries, translate text)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/translate/v1alpha1/translateglossary/translateglossary-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init TranslateGlossary
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

GLOSSARY_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-us-central1}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get translateglossary "${GLOSSARY_K8S}" >/dev/null 2>&1 && mv_delete cleanup TranslateGlossary "${GLOSSARY_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --timeout=120s >/dev/null 2>&1 || true
    fi
  fi

  if [[ -n "${GLOSSARY_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-glossary GET "${GLOSSARY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (glossary gone)" PASS cloud/cleanup-leakcheck-glossary.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (glossary gone)" FAIL cloud/cleanup-leakcheck-glossary.json \
        "could not verify (HTTP ${code}); check manually via REST GET ${GLOSSARY_URL}"
    else
      mv_record cleanup "no leaked GCP resources (glossary gone)" FAIL cloud/cleanup-leakcheck-glossary.json \
        "HTTP ${code}; clean up manually via REST DELETE ${GLOSSARY_URL}"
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
# Every API the controller, the dependencies and the out-of-band checks call.
# TranslateGlossary has no gcloud CLI surface; verified via raw REST and audit logs.
mv_enable_apis setup translate.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create TranslateGlossary "${GLOSSARY_K8S}" 300
SNAP="$(mv_snapshot create TranslateGlossary "${GLOSSARY_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

EXTERNAL_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
[[ -n "${EXTERNAL_REF}" ]] || mv_die "status.externalRef was not populated"

GLOSSARY_ID="$(echo "${EXTERNAL_REF}" | awk -F'/' '{print $NF}')"
GLOSSARY_URL="https://translate.googleapis.com/v3/${EXTERNAL_REF}"
GLOSSARY_LIST_URL="https://translate.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/glossaries"

mv_wait_http create glossary "${GLOSSARY_URL}" 200

# Spec field assertions against cloud state
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-glossary.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_LANG_CODES="$(jq -r '[(.spec.languageCodesSet.languageCodes // [])[]] | join(",")' "${SNAP}")"
if [[ -n "${WANT_LANG_CODES}" ]]; then
  mv_expect_jq create "cloud languageCodesSet matches spec" "${MV_RUN_DIR}/cloud/create-glossary.json" '([.languageCodesSet.languageCodes[]?] | join(","))' "${WANT_LANG_CODES}"
fi

WANT_SRC_LANG="$(jq -r '.spec.languagePair.sourceLanguageCode // empty' "${SNAP}")"
if [[ -n "${WANT_SRC_LANG}" ]]; then
  mv_expect_jq create "cloud languagePair sourceLanguageCode matches spec" "${MV_RUN_DIR}/cloud/create-glossary.json" '.languagePair.sourceLanguageCode' "${WANT_SRC_LANG}"
fi

WANT_TGT_LANG="$(jq -r '.spec.languagePair.targetLanguageCode // empty' "${SNAP}")"
if [[ -n "${WANT_TGT_LANG}" ]]; then
  mv_expect_jq create "cloud languagePair targetLanguageCode matches spec" "${MV_RUN_DIR}/cloud/create-glossary.json" '.languagePair.targetLanguageCode' "${WANT_TGT_LANG}"
fi

WANT_INPUT_URI="$(jq -r '.spec.inputConfig.gcsSource.inputURI // empty' "${SNAP}")"
if [[ -n "${WANT_INPUT_URI}" ]]; then
  mv_expect_jq create "cloud inputConfig gcsSource inputUri matches spec" "${MV_RUN_DIR}/cloud/create-glossary.json" '.inputConfig.gcsSource.inputUri' "${WANT_INPUT_URI}"
fi

# Functional checks: REST GET list glossaries + translateText with glossary
SRC_LANG="${WANT_SRC_LANG:-en}"
TGT_LANG="${WANT_TGT_LANG:-es}"
if [[ -n "${WANT_LANG_CODES}" ]]; then
  SRC_LANG="$(echo "${WANT_LANG_CODES}" | cut -d',' -f1)"
  TGT_LANG="$(echo "${WANT_LANG_CODES}" | cut -d',' -f2)"
fi
TRANSLATE_URL="https://translate.googleapis.com/v3/projects/${GCP_PROJECT_ID}/locations/${LOCATION}:translateText"
TRANSLATE_BODY="{\"sourceLanguageCode\":\"${SRC_LANG}\",\"targetLanguageCode\":\"${TGT_LANG}\",\"contents\":[\"directions\"],\"glossaryConfig\":{\"glossary\":\"projects/${GCP_PROJECT_ID}/locations/${LOCATION}/glossaries/${GLOSSARY_ID}\"}}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create rest-list GET "${GLOSSARY_LIST_URL}")"
  mv_expect_http create "REST GET list glossaries returns 200" 200 "${LIST_CODE}" "cloud/create-rest-list.json"
  FOUND_NAME="$(jq -r --arg id "${GLOSSARY_ID}" '[.glossaries[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/create-rest-list.json")"
  if [[ -n "${FOUND_NAME}" ]]; then
    mv_record create "functional check: REST list returns created glossary" PASS cloud/create-rest-list.json "found glossary ${GLOSSARY_ID} in list"
  else
    mv_record create "functional check: REST list returns created glossary" FAIL cloud/create-rest-list.json "glossary ${GLOSSARY_ID} not found in list"
  fi

  TRANS_CODE="$(mv_rest create functional-translate-text POST "${TRANSLATE_URL}" "${TRANSLATE_BODY}")"
  mv_expect_http create "functional check: translateText with glossary returns 200" 200 "${TRANS_CODE}" "cloud/create-functional-translate-text.json"
  TRANS_RESULT="$(jq -r '.glossaryTranslations[0].translatedText // empty' "${MV_RUN_DIR}/cloud/create-functional-translate-text.json" 2>/dev/null || true)"
  if [[ -n "${TRANS_RESULT}" ]]; then
    mv_record create "functional check: glossary translation returned" PASS cloud/create-functional-translate-text.json "translatedText='${TRANS_RESULT}'"
  else
    mv_record create "functional check: glossary translation returned" FAIL cloud/create-functional-translate-text.json "no glossary translation returned"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update TranslateGlossary "${GLOSSARY_K8S}" 300
  SNAP="$(mv_snapshot update TranslateGlossary "${GLOSSARY_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update glossary "${GLOSSARY_URL}" 200

  WANT_UPDATED_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_UPDATED_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName matches updated spec" "${MV_RUN_DIR}/cloud/update-glossary.json" '.displayName' "${WANT_UPDATED_DISPLAY_NAME}"
  fi

  # Verify unchanged fields intact
  if [[ -n "${WANT_LANG_CODES}" ]]; then
    mv_expect_jq update "cloud languageCodesSet remains intact" "${MV_RUN_DIR}/cloud/update-glossary.json" '([.languageCodesSet.languageCodes[]?] | join(","))' "${WANT_LANG_CODES}"
  fi
  if [[ -n "${WANT_SRC_LANG}" ]]; then
    mv_expect_jq update "cloud languagePair sourceLanguageCode remains intact" "${MV_RUN_DIR}/cloud/update-glossary.json" '.languagePair.sourceLanguageCode' "${WANT_SRC_LANG}"
  fi
  if [[ -n "${WANT_INPUT_URI}" ]]; then
    mv_expect_jq update "cloud inputConfig remains intact" "${MV_RUN_DIR}/cloud/update-glossary.json" '.inputConfig.gcsSource.inputUri' "${WANT_INPUT_URI}"
  fi
else
  mv_record update "immutable resource in GCP" INFO "" \
    "update manifest not provided; update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady TranslateGlossary "${GLOSSARY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete TranslateGlossary "${GLOSSARY_K8S}" 300
mv_wait_http delete glossary-gone "${GLOSSARY_URL}" 404

# Audit logs check: DeleteGlossary has resourceName matching glossaries/${GLOSSARY_ID},
# while CreateGlossary has resourceName matching parent location (locations/${LOCATION}).
mv_expect_audit delete audit-glossary "glossaries/${GLOSSARY_ID}" "DeleteGlossary"

CREATE_AUDIT_OUT="cloud/delete-audit-create.json"
FILTER_CREATE="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"translate.googleapis.com\" AND protoPayload.methodName=\"google.cloud.translation.v3.TranslationService.CreateGlossary\" AND timestamp>=\"${MV_STARTED_UTC}\""
gcloud logging read "${FILTER_CREATE}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
  >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${CREATE_AUDIT_OUT}"
GOT_CREATE="$(jq -r '.[0].protoPayload.methodName | split(".") | last // empty' "${MV_RUN_DIR}/${CREATE_AUDIT_OUT}")"
mv_expect_eq delete "audit log CreateGlossary called" "CreateGlossary" "${GOT_CREATE}" "${CREATE_AUDIT_OUT}"

if [[ -n "${UPDATE}" ]]; then
  mv_record delete "audit logs UpdateGlossary" INFO "" \
    "GCP Translation API does not emit admin activity audit logs for UpdateGlossary; in-place update verified via REST GET"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete rest-list GET "${GLOSSARY_LIST_URL}")"
  mv_expect_http delete "REST GET list glossaries after delete returns 200" 200 "${LIST_CODE}" "cloud/delete-rest-list.json"
  FOUND_NAME="$(jq -r --arg id "${GLOSSARY_ID}" '[.glossaries[]? | select((.name | split("/") | last) == $id)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-rest-list.json")"
  if [[ -z "${FOUND_NAME}" ]]; then
    mv_record delete "functional check: glossary no longer listed in location" PASS cloud/delete-rest-list.json "glossary confirmed absent"
  else
    mv_record delete "functional check: glossary no longer listed in location" FAIL cloud/delete-rest-list.json "glossary still in list"
  fi

  TRANS_CODE="$(mv_rest delete functional-translate-text POST "${TRANSLATE_URL}" "${TRANSLATE_BODY}")"
  if [[ "${TRANS_CODE}" != "200" ]]; then
    mv_record delete "functional check: translateText with deleted glossary rejected" PASS cloud/delete-functional-translate-text.json "HTTP ${TRANS_CODE}"
  else
    mv_record delete "functional check: translateText with deleted glossary rejected" FAIL cloud/delete-functional-translate-text.json "HTTP ${TRANS_CODE}"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
