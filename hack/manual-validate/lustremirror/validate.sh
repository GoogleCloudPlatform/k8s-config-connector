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

# Human-style validation of the LustreMirror controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/lustremirror/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the lustremirror-maximal test fixture)
#   FUNCTIONAL=0     skip GCS upload and list mirrors functional checks
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/lustre/v1alpha1/lustremirror/lustremirror-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init LustreMirror
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Render manifests and parse names/values dynamically so out-of-band checks never ask KCC.
DEPS=""
BUCKET_K8S=""
IAM_K8S=""
INSTANCE_K8S=""
LOCATION="us-east4-b"
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  DEPS_JSON="${MV_RUN_DIR}/rendered/dependencies.json"
  python3 -c '
import sys, yaml, json
docs = list(yaml.safe_load_all(sys.stdin))
json.dump(docs, sys.stdout)
' < "${DEPS}" > "${DEPS_JSON}"
  BUCKET_K8S="$(jq -r '.[] | select(.kind=="StorageBucket") | .metadata.name // empty' "${DEPS_JSON}")"
  IAM_K8S="$(jq -r '.[] | select(.kind=="IAMPolicyMember") | .metadata.name // empty' "${DEPS_JSON}")"
  INSTANCE_K8S="$(jq -r '.[] | select(.kind=="LustreInstance") | .metadata.name // empty' "${DEPS_JSON}")"
  LOCATION="$(jq -r '.[] | select(.kind=="LustreInstance") | .spec.location // "us-east4-b"' "${DEPS_JSON}")"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
CREATE_JSON="${MV_RUN_DIR}/rendered/create.json"
python3 -c '
import sys, yaml, json
doc = yaml.safe_load(sys.stdin)
json.dump(doc, sys.stdout)
' < "${CREATE}" > "${CREATE_JSON}"

MIRROR_K8S="$(jq -r '.metadata.name' "${CREATE_JSON}")"
MIRROR_ID="$(jq -r '.spec.resourceID // .metadata.name' "${CREATE_JSON}")"
PARENT_INSTANCE="$(jq -r '.spec.parentRef.name // empty' "${CREATE_JSON}")"
INSTANCE_ID="${PARENT_INSTANCE:-${INSTANCE_K8S}}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

LUSTRE_API="https://lustre.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
INSTANCE_URL="${LUSTRE_API}/instances/${INSTANCE_ID}"
MIRROR_URL="${INSTANCE_URL}/mirrors/${MIRROR_ID}"
LIST_MIRRORS_URL="${INSTANCE_URL}/mirrors"
BUCKET_URL=""
if [[ -n "${BUCKET_K8S}" ]]; then
  BUCKET_URL="https://storage.googleapis.com/storage/v1/b/${BUCKET_K8S}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get lustremirror "${MIRROR_K8S}" >/dev/null 2>&1 && mv_delete cleanup LustreMirror "${MIRROR_K8S}" 600
    if [[ -n "${INSTANCE_K8S}" ]]; then
      mv_kubectl get lustreinstance "${INSTANCE_K8S}" >/dev/null 2>&1 && mv_delete cleanup LustreInstance "${INSTANCE_K8S}" 1200
    fi
    if [[ -n "${IAM_K8S}" ]]; then
      mv_kubectl get iampolicymember "${IAM_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_K8S}" 300
    fi
    if [[ -n "${BUCKET_K8S}" ]]; then
      mv_kubectl get storagebucket "${BUCKET_K8S}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${BUCKET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-mirror GET "${MIRROR_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (mirror gone)" PASS cloud/cleanup-leakcheck-mirror.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (mirror gone)" FAIL cloud/cleanup-leakcheck-mirror.json \
      "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${MIRROR_URL}"
  else
    mv_record cleanup "no leaked GCP resources (mirror gone)" FAIL cloud/cleanup-leakcheck-mirror.json \
      "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${MIRROR_URL}"
  fi

  if [[ -n "${INSTANCE_ID}" ]]; then
    code="$(mv_rest cleanup leakcheck-instance GET "${INSTANCE_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" PASS cloud/cleanup-leakcheck-instance.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "could not verify (HTTP ${code}); check manually: gcloud lustre instances describe ${INSTANCE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (instance gone)" FAIL cloud/cleanup-leakcheck-instance.json \
        "HTTP ${code}; clean up manually: gcloud lustre instances delete ${INSTANCE_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
    fi
  fi

  if [[ -n "${BUCKET_K8S}" ]]; then
    local code_b
    code_b="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
    if [[ "${code_b}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
    elif [[ "${code_b}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket gone)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "could not verify (HTTP ${code_b}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth print-access-token)\" ${BUCKET_URL}"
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
mv_enable_apis setup lustre.googleapis.com storage.googleapis.com compute.googleapis.com logging.googleapis.com

# Ensure Lustre service agent identity exists for IAM policy binding
mv_cli setup create-service-identity -- gcloud beta services identity create --service=lustre.googleapis.com --project="${GCP_PROJECT_ID}" || true

mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${BUCKET_K8S}" ]]; then
    mv_wait_ready deps StorageBucket "${BUCKET_K8S}" 300
    mv_wait_http deps bucket "${BUCKET_URL}" 200 60
  fi
  if [[ -n "${IAM_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAM_K8S}" 300
  fi
  if [[ -n "${INSTANCE_K8S}" ]]; then
    mv_wait_ready deps LustreInstance "${INSTANCE_K8S}" 1200
    mv_wait_http deps instance "${INSTANCE_URL}" 200 60
    mv_cli deps gcloud-describe-instance -- gcloud lustre instances describe "${INSTANCE_ID}" \
      --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
CREATE_MANIFEST="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
mv_apply create "${CREATE_MANIFEST}"
mv_wait_ready create LustreMirror "${MIRROR_K8S}" 600
SNAP="$(mv_snapshot create LustreMirror "${MIRROR_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

EXPECTED_RESOURCE_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/instances/${INSTANCE_ID}/mirrors/${MIRROR_ID}"
mv_expect_eq create "status.externalRef matches expected GCP resource name" "${EXPECTED_RESOURCE_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

mv_wait_http create mirror "${MIRROR_URL}" 200 60
CREATE_RESP="${MV_RUN_DIR}/cloud/create-mirror.json"

# Assert every spec field set in create against GCP response
mv_expect_jq create "cloud name matches expected resource name" "${CREATE_RESP}" '.name' "${EXPECTED_RESOURCE_NAME}"

WANT_DIRECTION="$(jq -r '.spec.direction' "${SNAP}")"
mv_expect_jq create "cloud direction matches spec" "${CREATE_RESP}" \
  '(.direction // "") | if . == 1 or . == "FROM_CLOUD_STORAGE" then "FROM_CLOUD_STORAGE" elif . == 2 or . == "TO_CLOUD_STORAGE" then "TO_CLOUD_STORAGE" else tostring end' \
  "${WANT_DIRECTION}"

WANT_GCS_URI="$(jq -r '.spec.gcsPath.uri' "${SNAP}")"
mv_expect_jq create "cloud gcsPath.uri matches spec" "${CREATE_RESP}" '.gcsPath.uri' "${WANT_GCS_URI}"

WANT_LUSTRE_PATH="$(jq -r '.spec.lustrePath.path' "${SNAP}")"
mv_expect_jq create "cloud lustrePath.path matches spec" "${CREATE_RESP}" '.lustrePath.path' "${WANT_LUSTRE_PATH}"

if jq -e '.spec.deletedFilesRetained != null' "${SNAP}" >/dev/null; then
  WANT_DFR="$(jq -r '.spec.deletedFilesRetained | tostring' "${SNAP}")"
  mv_expect_jq create "cloud deletedFilesRetained matches spec" "${CREATE_RESP}" '(.deletedFilesRetained // false) | tostring' "${WANT_DFR}"
fi

if jq -e '.spec.description != null' "${SNAP}" >/dev/null; then
  WANT_DESC="$(jq -r '.spec.description' "${SNAP}")"
  mv_expect_jq create "cloud description matches spec" "${CREATE_RESP}" '.description // empty' "${WANT_DESC}"
fi

for key in $(jq -r '.metadata.labels // {} | keys[]' "${SNAP}"); do
  WANT_LABEL="$(jq -r ".metadata.labels[\"${key}\"]" "${SNAP}")"
  mv_expect_jq create "cloud label ${key} matches metadata.labels" "${CREATE_RESP}" ".labels[\"${key}\"] // empty" "${WANT_LABEL}"
done

mv_expect_jq create "cloud state is ACTIVE" "${CREATE_RESP}" \
  '(.state // "") | if . == 4 or . == "ACTIVE" then "ACTIVE" else tostring end' "ACTIVE"

# Note out-of-band coverage: gcloud has no "gcloud lustre mirrors" command group.
mv_record create "gcloud command coverage" INFO "" "no 'gcloud lustre mirrors' command group in gcloud; verifying via REST ListMirrors and audit logs"

# Functional check 1: ListMirrors REST includes the mirror
code="$(mv_rest create list-mirrors GET "${LIST_MIRRORS_URL}")"
mv_expect_http create "REST GET list-mirrors returns 200" 200 "${code}" "cloud/create-list-mirrors.json"
if jq -e --arg name "${EXPECTED_RESOURCE_NAME}" '.mirrors[]? | select(.name == $name)' "${MV_RUN_DIR}/cloud/create-list-mirrors.json" >/dev/null 2>&1; then
  mv_record create "functional check: mirror listed under parent instance" PASS "cloud/create-list-mirrors.json" "found in mirrors[]"
else
  mv_record create "functional check: mirror listed under parent instance" FAIL "cloud/create-list-mirrors.json" "not found in mirrors[]"
fi

# Functional check 2: upload test file to Cloud Storage bucket to exercise mirror source/destination bucket
if [[ "${FUNCTIONAL}" == "1" && -n "${BUCKET_K8S}" ]]; then
  echo "test content for lustre mirror validation ${MV_UNIQUE_ID}" > "${MV_RUN_DIR}/cloud/test-file.txt"
  if mv_cli create upload-test-file -- gcloud storage cp "${MV_RUN_DIR}/cloud/test-file.txt" "gs://${BUCKET_K8S}/test-${MV_UNIQUE_ID}.txt"; then
    mv_record create "functional check: upload file to mirror GCS bucket" PASS "cloud/create-upload-test-file.txt" "uploaded gs://${BUCKET_K8S}/test-${MV_UNIQUE_ID}.txt"
  else
    mv_record create "functional check: upload file to mirror GCS bucket" FAIL "cloud/create-upload-test-file.txt" "gcloud storage cp failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update LustreMirror "${MIRROR_K8S}" 600
  SNAP_UPDATE="$(mv_snapshot update LustreMirror "${MIRROR_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"

  mv_wait_http update mirror "${MIRROR_URL}" 200 60
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-mirror.json"

  if jq -e '.spec.deletedFilesRetained != null' "${SNAP_UPDATE}" >/dev/null; then
    WANT_DFR_UPDATED="$(jq -r '.spec.deletedFilesRetained | tostring' "${SNAP_UPDATE}")"
    mv_expect_jq update "cloud deletedFilesRetained updated to new spec" "${UPDATE_RESP}" '(.deletedFilesRetained // false) | tostring' "${WANT_DFR_UPDATED}"
  fi

  if jq -e '.spec.description != null' "${SNAP_UPDATE}" >/dev/null; then
    WANT_DESC_UPDATED="$(jq -r '.spec.description' "${SNAP_UPDATE}")"
    mv_expect_jq update "cloud description updated to new spec" "${UPDATE_RESP}" '.description // empty' "${WANT_DESC_UPDATED}"
  fi

  for key in $(jq -r '.metadata.labels // {} | keys[]' "${SNAP_UPDATE}"); do
    WANT_LABEL_UPDATED="$(jq -r ".metadata.labels[\"${key}\"]" "${SNAP_UPDATE}")"
    mv_expect_jq update "cloud label ${key} updated to new metadata.labels" "${UPDATE_RESP}" ".labels[\"${key}\"] // empty" "${WANT_LABEL_UPDATED}"
  done

  # Verify unchanged fields intact
  mv_expect_jq update "cloud gcsPath.uri intact" "${UPDATE_RESP}" '.gcsPath.uri' "${WANT_GCS_URI}"
  mv_expect_jq update "cloud lustrePath.path intact" "${UPDATE_RESP}" '.lustrePath.path' "${WANT_LUSTRE_PATH}"
  mv_expect_jq update "cloud direction intact" "${UPDATE_RESP}" \
    '(.direction // "") | if . == 1 or . == "FROM_CLOUD_STORAGE" then "FROM_CLOUD_STORAGE" elif . == 2 or . == "TO_CLOUD_STORAGE" then "TO_CLOUD_STORAGE" else tostring end' \
    "${WANT_DIRECTION}"

  CREATE_T="$(jq -r '.createTime // empty' "${CREATE_RESP}")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${UPDATE_RESP}")"
  mv_record update "createTime preserved across update" INFO "cloud/update-mirror.json" "${CREATE_T} (updateTime: ${UPDATE_T})"
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no flapping / spurious reconciles) ----------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady LustreMirror "${MIRROR_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete LustreMirror "${MIRROR_K8S}" 600
mv_wait_http delete mirror-gone "${MIRROR_URL}" 404 180

# Functional check after delete: mirror no longer listed under parent instance
code="$(mv_rest delete list-mirrors-after-delete GET "${LIST_MIRRORS_URL}")"
mv_expect_http delete "REST GET list-mirrors returns 200" 200 "${code}" "cloud/delete-list-mirrors-after-delete.json"
if jq -e --arg name "${EXPECTED_RESOURCE_NAME}" '.mirrors[]? | select(.name == $name)' "${MV_RUN_DIR}/cloud/delete-list-mirrors-after-delete.json" >/dev/null 2>&1; then
  mv_record delete "functional check: mirror removed from list" FAIL "cloud/delete-list-mirrors-after-delete.json" "still in mirrors[]"
else
  mv_record delete "functional check: mirror removed from list" PASS "cloud/delete-list-mirrors-after-delete.json" "not in mirrors[]"
fi

# Clean up uploaded test file if any
if [[ "${FUNCTIONAL}" == "1" && -n "${BUCKET_K8S}" ]]; then
  mv_cli delete remove-test-file -- gcloud storage rm "gs://${BUCKET_K8S}/test-${MV_UNIQUE_ID}.txt" || true
fi

# Audit log check: verify Admin Activity audit log calls
mv_expect_audit delete audit-mirror "mirrors/${MIRROR_ID}" \
  "CreateMirror,UpdateMirror,DeleteMirror" 300

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${INSTANCE_K8S}" ]]; then
  mv_delete teardown LustreInstance "${INSTANCE_K8S}" 1200
  mv_wait_http teardown instance-gone "${INSTANCE_URL}" 404 300
fi

if [[ -n "${IAM_K8S}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAM_K8S}" 300
fi

if [[ -n "${BUCKET_K8S}" ]]; then
  mv_delete teardown StorageBucket "${BUCKET_K8S}" 300
  mv_wait_http teardown bucket-gone "${BUCKET_URL}" 404 120
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log "clean"
fi
