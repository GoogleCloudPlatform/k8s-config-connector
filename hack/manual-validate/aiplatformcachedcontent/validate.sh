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

# Human-style validation of the AIPlatformCachedContent controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/aiplatformcachedcontent/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: aiplatformcachedcontent-maximal)
#   FUNCTIONAL=0     skip functional checks (generateContent inference)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/aiplatformcachedcontent/aiplatformcachedcontent-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AIPlatformCachedContent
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

CACHE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
CACHE_K8S="${CACHE_K8S:-aiplatformcachedcontent-${MV_UNIQUE_ID}}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
LOCATION="${LOCATION:-asia-northeast1}"
WANT_DISPLAY_NAME="$(grep -m1 '^[[:space:]]*displayName:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
WANT_DISPLAY_NAME="${WANT_DISPLAY_NAME:-cachedcontent-${MV_UNIQUE_ID}}"

API_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1"
LIST_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/cachedContents"

CLOUD_NAME=""
CACHE_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get aiplatformcachedcontent "${CACHE_K8S}" >/dev/null 2>&1 && mv_delete cleanup AIPlatformCachedContent "${CACHE_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  if [[ -z "${CACHE_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
    if [[ "${code}" == "200" ]]; then
      CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.cachedContents[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json" 2>/dev/null || true)"
      if [[ -n "${CLOUD_NAME}" ]]; then
        CACHE_URL="${API_BASE}/${CLOUD_NAME}"
      fi
    fi
  fi

  if [[ -n "${CACHE_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-cachedcontent GET "${CACHE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (cached content gone)" PASS cloud/cleanup-leakcheck-cachedcontent.json "HTTP 404"
    elif [[ "${code}" == "200" ]]; then
      mv_record cleanup "no leaked GCP resources (cached content gone)" FAIL cloud/cleanup-leakcheck-cachedcontent.json \
        "HTTP 200; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${CACHE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (cached content gone)" FAIL cloud/cleanup-leakcheck-cachedcontent.json "HTTP ${code}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (cached content gone)" PASS cloud/cleanup-leakcheck-list.json "not present in ${LIST_URL}"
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
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AIPlatformCachedContent "${CACHE_K8S}" 300
SNAP="$(mv_snapshot create AIPlatformCachedContent "${CACHE_K8S}")"

# Out-of-band: Find resource in GCP via ListCachedContents
start=$(date +%s)
while :; do
  code="$(mv_rest create list-cachedcontents GET "${LIST_URL}")"
  if [[ "${code}" == "200" ]]; then
    CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '[.cachedContents[]? | select(.displayName==$dn)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-cachedcontents.json")"
    [[ -n "${CLOUD_NAME}" ]] && break
  fi
  (($(date +%s) - start > 120)) && break
  sleep 5
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListCachedContents contains resource matching displayName" PASS cloud/create-list-cachedcontents.json "${CLOUD_NAME}"
  CACHE_URL="${API_BASE}/${CLOUD_NAME}"
else
  mv_record create "ListCachedContents contains resource matching displayName" FAIL cloud/create-list-cachedcontents.json "not found in ${LIST_URL} after 120s"
  exit 1
fi

mv_wait_http create cachedcontent-get "${CACHE_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-cachedcontent-get.json"

# Check fields against spec
WANT_DN="$(jq -r '.spec.displayName // empty' "${SNAP}")"
GOT_DN="$(jq -r '.displayName // empty' "${CREATE_RESP}")"
mv_expect_eq create "cloud displayName matches spec" "${WANT_DN}" "${GOT_DN}" cloud/create-cachedcontent-get.json

WANT_MODEL="$(jq -r '.spec.modelRef.external // empty' "${SNAP}")"
GOT_MODEL="$(jq -r '.model // empty' "${CREATE_RESP}")"
WANT_MODEL_SUFFIX="${WANT_MODEL##*/}"
GOT_MODEL_SUFFIX="${GOT_MODEL##*/}"
mv_expect_eq create "cloud model matches spec" "${WANT_MODEL_SUFFIX}" "${GOT_MODEL_SUFFIX}" cloud/create-cachedcontent-get.json

CREATE_TIME="$(jq -r '.createTime // empty' "${CREATE_RESP}")"
EXPIRE_TIME="$(jq -r '.expireTime // empty' "${CREATE_RESP}")"
mv_record create "cloud createTime present" "$([[ -n "${CREATE_TIME}" ]] && echo PASS || echo FAIL)" cloud/create-cachedcontent-get.json "${CREATE_TIME}"
mv_record create "cloud expireTime present" "$([[ -n "${EXPIRE_TIME}" ]] && echo PASS || echo FAIL)" cloud/create-cachedcontent-get.json "${EXPIRE_TIME}"

TOTAL_TOKENS="$(jq -r '.usageMetadata.totalTokenCount // empty' "${CREATE_RESP}")"
mv_record create "cloud usageMetadata.totalTokenCount present" "$([[ -n "${TOTAL_TOKENS}" && "${TOTAL_TOKENS}" -gt 0 ]] && echo PASS || echo FAIL)" cloud/create-cachedcontent-get.json "${TOTAL_TOKENS} tokens"

# Note on gcloud CLI
mv_record create "gcloud CLI coverage" INFO cloud/create-cachedcontent-get.json "no gcloud command surface for CachedContent; verified via REST and functional inference"

# Note on input-only fields
mv_record create "input-only spec fields (contents, systemInstruction, toolConfig, ttl)" INFO cloud/create-cachedcontent-get.json "input-only in GCP API; verified via cache creation, token count (${TOTAL_TOKENS}), and functional inference"

# Functional check: query model using the cached content
if [[ "${FUNCTIONAL}" == "1" && -n "${CLOUD_NAME}" ]]; then
  MODEL_NAME="${WANT_MODEL_SUFFIX}"
  GEN_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/publishers/google/models/${MODEL_NAME}:generateContent"
  GEN_BODY="$(jq -n --arg cc "${CLOUD_NAME}" '{cachedContent: $cc, contents: [{role: "user", parts: [{text: "What does Config Connector manage?"}]}]}')"
  gen_code="$(mv_rest create functional-generatecontent POST "${GEN_URL}" "${GEN_BODY}")"
  mv_expect_http create "functional: generateContent using cached content succeeds" 200 "${gen_code}" "cloud/create-functional-generatecontent.json"
  CANDIDATE_TEXT="$(jq -r '.candidates[0].content.parts[0].text // empty' "${MV_RUN_DIR}/cloud/create-functional-generatecontent.json" 2>/dev/null || true)"
  if [[ -n "${CANDIDATE_TEXT}" ]]; then
    mv_record create "functional: model generated response from cache" PASS "cloud/create-functional-generatecontent.json" "$(echo "${CANDIDATE_TEXT}" | tr '\n' ' ' | head -c 100)..."
  else
    mv_record create "functional: model generated response from cache" FAIL "cloud/create-functional-generatecontent.json" "no candidates in response"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  mv_wait_ready update AIPlatformCachedContent "${CACHE_K8S}" 300
  SNAP_UPD="$(mv_snapshot update AIPlatformCachedContent "${CACHE_K8S}")"

  mv_wait_http update cachedcontent-get "${CACHE_URL}" 200 60
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-cachedcontent-get.json"

  GOT_UPD_DN="$(jq -r '.displayName // empty' "${UPDATE_RESP}")"
  mv_expect_eq update "cloud displayName unchanged" "${WANT_DN}" "${GOT_UPD_DN}" cloud/update-cachedcontent-get.json

  GOT_UPD_MODEL="$(jq -r '.model // empty' "${UPDATE_RESP}")"
  mv_expect_eq update "cloud model unchanged" "${GOT_MODEL_SUFFIX}" "${GOT_UPD_MODEL##*/}" cloud/update-cachedcontent-get.json

  UPD_UPDATE_TIME="$(jq -r '.updateTime // empty' "${UPDATE_RESP}")"
  UPD_EXPIRE_TIME="$(jq -r '.expireTime // empty' "${UPDATE_RESP}")"
  mv_record update "cloud updateTime advanced" "$([[ -n "${UPD_UPDATE_TIME}" && "${UPD_UPDATE_TIME}" != "${CREATE_TIME}" ]] && echo PASS || echo FAIL)" cloud/update-cachedcontent-get.json "createTime=${CREATE_TIME} -> updateTime=${UPD_UPDATE_TIME}"
  mv_record update "cloud expireTime extended" "$([[ -n "${UPD_EXPIRE_TIME}" && "${UPD_EXPIRE_TIME}" > "${EXPIRE_TIME}" ]] && echo PASS || echo FAIL)" cloud/update-cachedcontent-get.json "expireTime=${EXPIRE_TIME} -> ${UPD_EXPIRE_TIME}"

  if [[ "${FUNCTIONAL}" == "1" && -n "${CLOUD_NAME}" ]]; then
    gen_code="$(mv_rest update functional-generatecontent POST "${GEN_URL}" "${GEN_BODY}")"
    mv_expect_http update "functional: generateContent using cached content still succeeds after update" 200 "${gen_code}" "cloud/update-functional-generatecontent.json"
  fi
fi

# --- Phase: steady -----------------------------------------------------------
mv_log "steady: waiting 20s to ensure controller does not flap"
sleep 20
mv_wait_ready steady AIPlatformCachedContent "${CACHE_K8S}" 30

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AIPlatformCachedContent "${CACHE_K8S}" 300
mv_wait_http delete cachedcontent-deleted "${CACHE_URL}" 404 120

if [[ "${FUNCTIONAL}" == "1" && -n "${CLOUD_NAME}" ]]; then
  del_gen_code="$(mv_rest delete functional-generatecontent-after-delete POST "${GEN_URL}" "${GEN_BODY}")"
  if [[ "${del_gen_code}" == "400" || "${del_gen_code}" == "404" ]]; then
    mv_record delete "functional: generateContent fails after cache deletion" PASS "cloud/delete-functional-generatecontent-after-delete.json" "HTTP ${del_gen_code}: $(jq -r '.error.message // empty' "${MV_RUN_DIR}/cloud/delete-functional-generatecontent-after-delete.json" 2>/dev/null)"
  else
    mv_record delete "functional: generateContent fails after cache deletion" FAIL "cloud/delete-functional-generatecontent-after-delete.json" "want HTTP 400/404, got ${del_gen_code}"
  fi
fi

CACHED_CONTENT_ID="${CLOUD_NAME##*/}"
mv_expect_audit delete audit-cachedcontent "locations/${LOCATION}/cachedContents/${CACHED_CONTENT_ID}" "" 60
mv_record delete "audit log activity coverage" INFO "cloud/delete-audit-cachedcontent.summary.txt" \
  "GenAiCacheService operations are data plane calls not logged in Cloud Audit Admin Activity (activity) logs"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown dependencies "${DEPS}" 300
fi

# Check manager.log for panics
if grep -i "panic:" "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "controller manager has no panics" FAIL manager.log "panic detected in manager.log"
else
  mv_record teardown "controller manager has no panics" PASS manager.log "clean log"
fi
