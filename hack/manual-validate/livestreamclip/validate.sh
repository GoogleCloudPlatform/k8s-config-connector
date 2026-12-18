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

# Human-style validation of the LiveStreamClip controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/livestreamclip/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the livestreamclip-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (GCS output verification & list checks)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/livestream/v1alpha1/livestreamclip/livestreamclip-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init LiveStreamClip
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests and parse names/values dynamically so out-of-band checks never ask KCC.
DEPS=""
BUCKET_K8S=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  BUCKET_K8S="$(python3 -c '
import sys, yaml
docs = list(yaml.safe_load_all(sys.stdin))
for doc in docs:
    if doc and doc.get("kind") == "StorageBucket":
        print(doc.get("metadata", {}).get("name", ""))
        break
' < "${DEPS}")"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
eval "$(python3 -c '
import sys, yaml
doc = yaml.safe_load(sys.stdin)
name = doc.get("metadata", {}).get("name", "")
spec = doc.get("spec", {})
resource_id = spec.get("resourceID", "") or name
parent_external = spec.get("parentRef", {}).get("external", "")
print(f"CLIP_K8S=\"{name}\"")
print(f"CLIP_ID=\"{resource_id}\"")
print(f"PARENT_PATH=\"{parent_external}\"")
' < "${CREATE}")"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

BUCKET_URL=""
if [[ -n "${BUCKET_K8S}" ]]; then
  BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}"
fi

EXPECTED_CLIP_NAME="${PARENT_PATH}/clips/${CLIP_ID}"
CLIP_URL="https://livestream.googleapis.com/v1/${EXPECTED_CLIP_NAME}"
CLIPS_LIST_URL="https://livestream.googleapis.com/v1/${PARENT_PATH}/clips"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get livestreamclip "${CLIP_K8S}" >/dev/null 2>&1 && mv_delete cleanup LiveStreamClip "${CLIP_K8S}" 300
    if [[ -n "${BUCKET_K8S}" ]]; then
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-clip GET "${CLIP_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (clip gone)" PASS cloud/cleanup-leakcheck-clip.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (clip gone)" FAIL cloud/cleanup-leakcheck-clip.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CLIP_URL}"
  else
    mv_record cleanup "no leaked GCP resources (clip gone)" FAIL cloud/cleanup-leakcheck-clip.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CLIP_URL}"
  fi

  if [[ -n "${BUCKET_K8S}" ]]; then
    local code_b
    code_b="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${code_b}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${code_b}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${code_b}); check manually: gcloud storage buckets describe gs://${BUCKET_K8S}"
    else
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP ${code_b}; clean up manually: gcloud storage rm --recursive gs://${BUCKET_K8S}"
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
mv_enable_apis setup livestream.googleapis.com storage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${BUCKET_K8S}" ]]; then
    mv_wait_ready deps StorageBucket "${BUCKET_K8S}" 300
    mv_wait_http deps bucket "${BUCKET_URL}" 200 60
    mv_cli deps gcloud-storage-bucket-describe -- gcloud storage buckets describe "gs://${BUCKET_K8S}" --format=json || true
  fi
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create LiveStreamClip "${CLIP_K8S}" 300
SNAP="$(mv_snapshot create LiveStreamClip "${CLIP_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"
mv_expect_eq create "status.externalRef matches expected GCP resource name" "${EXPECTED_CLIP_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create clip "${CLIP_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-clip.json"

# Assert every spec field set in create against GCP response
mv_expect_jq create "cloud name matches expected resource name" "${CREATE_RESP}" '.name' "${EXPECTED_CLIP_NAME}"

WANT_OUTPUT_URI="$(jq -r '.spec.outputURI // empty' "${SNAP}")"
if [[ -n "${WANT_OUTPUT_URI}" ]]; then
  mv_expect_jq create "cloud outputUri matches spec" "${CREATE_RESP}" '.outputUri // empty' "${WANT_OUTPUT_URI}"
fi

WANT_OUTPUT_TYPE="$(jq -r '.spec.outputType // empty' "${SNAP}")"
if [[ -n "${WANT_OUTPUT_TYPE}" ]]; then
  mv_expect_jq create "cloud outputType matches spec" "${CREATE_RESP}" \
    '(.outputType // "") | if . == 1 or . == "MANIFEST" then "MANIFEST" else tostring end' "${WANT_OUTPUT_TYPE}"
fi

for key in $(jq -r '.spec.labels // {} | keys[]' "${SNAP}"); do
  WANT_LABEL="$(jq -r ".spec.labels[\"${key}\"]" "${SNAP}")"
  mv_expect_jq create "cloud label ${key} matches spec" "${CREATE_RESP}" ".labels[\"${key}\"] // empty" "${WANT_LABEL}"
done

WANT_MANIFEST_KEYS="$(jq -r '[.spec.clipManifests[]?.manifestKey] | sort | join(",")' "${SNAP}")"
GOT_MANIFEST_KEYS="$(jq -r '[.clipManifests[]?.manifestKey] | sort | join(",")' "${CREATE_RESP}")"
mv_expect_eq create "cloud clipManifests manifestKeys match spec" "${WANT_MANIFEST_KEYS}" "${GOT_MANIFEST_KEYS}" "${CREATE_RESP#"${MV_RUN_DIR}"/}"

WANT_SLICES_COUNT="$(jq -r '.spec.slices // [] | length' "${SNAP}")"
GOT_SLICES_COUNT="$(jq -r '.slices // [] | length' "${CREATE_RESP}")"
mv_expect_eq create "cloud slices count matches spec" "${WANT_SLICES_COUNT}" "${GOT_SLICES_COUNT}" "${CREATE_RESP#"${MV_RUN_DIR}"/}"

for ((i=0; i<WANT_SLICES_COUNT; i++)); do
  WANT_IN="$(jq -r ".spec.slices[${i}].timeSlice.markinTime // empty" "${SNAP}")"
  WANT_OUT="$(jq -r ".spec.slices[${i}].timeSlice.markoutTime // empty" "${SNAP}")"
  if [[ -n "${WANT_IN}" ]]; then
    mv_expect_jq create "cloud slice[${i}] markinTime matches spec" "${CREATE_RESP}" ".slices[${i}].timeSlice.markinTime // empty" "${WANT_IN}"
  fi
  if [[ -n "${WANT_OUT}" ]]; then
    mv_expect_jq create "cloud slice[${i}] markoutTime matches spec" "${CREATE_RESP}" ".slices[${i}].timeSlice.markoutTime // empty" "${WANT_OUT}"
  fi
done

# Note out-of-band coverage: gcloud has no "gcloud livestream" command group in Google Cloud SDK.
mv_record create "gcloud command coverage" INFO "" "no 'gcloud livestream' command group in Google Cloud SDK; verifying via REST and audit logs"

# Functional checks
# 1. State of the clip in GCP is SUCCEEDED (3)
mv_expect_jq create "cloud clip state is SUCCEEDED" "${CREATE_RESP}" \
  '(.state // "") | if . == 3 or . == "SUCCEEDED" then "SUCCEEDED" else tostring end' "SUCCEEDED"

# 2. ListClips REST includes the created clip
if [[ "${FUNCTIONAL}" == "1" ]]; then
  code="$(mv_rest create list-clips GET "${CLIPS_LIST_URL}")"
  mv_expect_http create "REST GET list-clips returns 200" 200 "${code}" "cloud/create-list-clips.json"
  if jq -e --arg name "${EXPECTED_CLIP_NAME}" '.clips[]? | select(.name == $name)' "${MV_RUN_DIR}/cloud/create-list-clips.json" >/dev/null 2>&1; then
    mv_record create "functional check: clip listed under parent channel" PASS "cloud/create-list-clips.json" "found in clips[]"
  else
    mv_record create "functional check: clip listed under parent channel" FAIL "cloud/create-list-clips.json" "not found in clips[]"
  fi

  # 3. Clip output generated in Cloud Storage bucket
  if [[ -n "${BUCKET_K8S}" ]]; then
    mv_cli create gcloud-storage-objects-ls -- gcloud storage ls "gs://${BUCKET_K8S}/clip-output/**" || true
    code="$(mv_rest create gcs-objects GET "https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}/o?prefix=clip-output")"
    mv_expect_http create "REST GET storage bucket objects returns 200" 200 "${code}" "cloud/create-gcs-objects.json"
    MANIFEST_OBJ="$(jq -r '[.items[]?.name | select(endswith("manifest.m3u8"))][0] // empty' "${MV_RUN_DIR}/cloud/create-gcs-objects.json")"
    if [[ -n "${MANIFEST_OBJ}" ]]; then
      mv_record create "functional check: clip manifest.m3u8 generated in GCS bucket" PASS "cloud/create-gcs-objects.json" "found ${MANIFEST_OBJ}"
    else
      mv_record create "functional check: clip manifest.m3u8 generated in GCS bucket" FAIL "cloud/create-gcs-objects.json" "manifest.m3u8 not found"
    fi
  fi
fi

# --- Phase: update (LiveStreamClip is immutable in GCP API) ------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update LiveStreamClip "${CLIP_K8S}" 300
  SNAP="$(mv_snapshot update LiveStreamClip "${CLIP_K8S}")"
  mv_wait_http update clip "${CLIP_URL}" 200 60
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "LiveStreamClip has no Update RPC in GCP API; update phase skipped"
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady LiveStreamClip "${CLIP_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete LiveStreamClip "${CLIP_K8S}" 300
mv_wait_http delete clip-gone "${CLIP_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-clips GET "${CLIPS_LIST_URL}")"
  mv_expect_http delete "REST GET list-clips returns 200" 200 "${LIST_CODE}" "cloud/delete-list-clips.json"
  if jq -e --arg name "${EXPECTED_CLIP_NAME}" '.clips[]? | select(.name == $name)' "${MV_RUN_DIR}/cloud/delete-list-clips.json" >/dev/null 2>&1; then
    mv_record delete "functional check: clip removed from parent channel list" FAIL "cloud/delete-list-clips.json" "still in clips[]"
  else
    mv_record delete "functional check: clip removed from parent channel list" PASS "cloud/delete-list-clips.json" "not in clips[]"
  fi
fi

mv_expect_audit delete audit-clip "clips/${CLIP_ID}" "CreateClip,DeleteClip"

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${BUCKET_K8S}" ]]; then
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-gone "${BUCKET_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
