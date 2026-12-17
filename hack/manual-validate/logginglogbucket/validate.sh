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

# Human-style validation of the LoggingLogBucket controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/logginglogbucket/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/logging/v1beta1/logginglogbucket/projectlogbucket)
#   FUNCTIONAL=1     run functional check (query bucket views and route a test sink)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/logging/v1beta1/logginglogbucket/projectlogbucket"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init LoggingLogBucket
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

CREATE_SRC="${FIXTURE_DIR}/create.yaml"
UPDATE_SRC="${FIXTURE_DIR}/update.yaml"
DEPS_SRC="${FIXTURE_DIR}/dependencies.yaml"

CREATE="$(mv_render "${CREATE_SRC}" create.yaml)"
BUCKET_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
BUCKET_K8S="${BUCKET_K8S:-logginglogbucket-${MV_UNIQUE_ID}}"
BUCKET_ID="${BUCKET_K8S}"
LOCATION="$(grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
LOCATION="${LOCATION:-global}"

API_BASE="https://logging.googleapis.com/v2"
BUCKET_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/buckets/${BUCKET_ID}"

# Helper to extract JSON payload from mv_cli output
mv_strip_cli_json() {
  local src="$1" dst="$2"
  python3 -c "
import sys, json
src = sys.argv[1]
dst = sys.argv[2]
with open(src) as f:
    text = f.read()
lines = [l for l in text.splitlines() if not l.startswith('$ ') and not l.startswith('exit_code: ')]
json_str = ''
for i in range(len(lines)):
    for j in range(len(lines), i, -1):
        candidate = '\n'.join(lines[i:j]).strip()
        if (candidate.startswith('{') and candidate.endswith('}')) or (candidate.startswith('[') and candidate.endswith(']')):
            try:
                json.loads(candidate)
                if len(candidate) > len(json_str):
                    json_str = candidate
            except:
                pass
with open(dst, 'w') as f:
    f.write(json_str)
" "${src}" "${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${BUCKET_K8S:-}" ]]; then
      mv_kubectl get logginglogbucket "${BUCKET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup LoggingLogBucket "${BUCKET_K8S}" 300
    fi
    if [[ -f "${DEPS_SRC}" ]]; then
      # Delete dependencies in reverse order if any
      mv_apply cleanup "${DEPS}" delete 300 2>/dev/null || true
    fi
  fi

  # Leak check in GCP:
  # GCP Cloud Logging soft-deletes buckets (retention period applies, lifecycleState: DELETE_REQUESTED).
  # A deleted bucket either returns 404 or returns 200 with lifecycleState == "DELETE_REQUESTED".
  local code
  code="$(mv_rest cleanup leakcheck-bucket GET "${BUCKET_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (bucket gone)" PASS cloud/cleanup-leakcheck-bucket.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    local state
    state="$(jq -r '.lifecycleState // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-bucket.json" 2>/dev/null || true)"
    if [[ "${state}" == "DELETE_REQUESTED" ]]; then
      mv_record cleanup "no leaked GCP resources (bucket DELETE_REQUESTED)" PASS cloud/cleanup-leakcheck-bucket.json "lifecycleState: DELETE_REQUESTED"
    else
      mv_record cleanup "no leaked GCP resources (bucket active)" FAIL cloud/cleanup-leakcheck-bucket.json \
        "HTTP 200 with lifecycleState '${state}'; clean up manually: gcloud logging buckets delete ${BUCKET_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    fi
  else
    mv_record cleanup "no leaked GCP resources (bucket check)" FAIL cloud/cleanup-leakcheck-bucket.json \
      "could not verify (HTTP ${code}); check manually: gcloud logging buckets describe ${BUCKET_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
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
# Every API the controller and out-of-band checks call
mv_enable_apis setup logging.googleapis.com cloudresourcemanager.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${DEPS_SRC}" ]]; then
  DEPS="$(mv_render "${DEPS_SRC}" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create LoggingLogBucket "${BUCKET_K8S}" 300
SNAP="$(mv_snapshot create LoggingLogBucket "${BUCKET_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"

# Cloud REST read
mv_wait_http create bucket "${BUCKET_URL}" 200

# Verify every spec field against cloud value
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec.description" \
    "${MV_RUN_DIR}/cloud/create-bucket.json" '.description' "${WANT_DESC}"
fi

WANT_RETENTION="$(jq -r '.spec.retentionDays // empty' "${SNAP}")"
if [[ -n "${WANT_RETENTION}" ]]; then
  mv_expect_jq create "cloud retentionDays matches spec.retentionDays" \
    "${MV_RUN_DIR}/cloud/create-bucket.json" '.retentionDays' "${WANT_RETENTION}"
fi

WANT_LOCKED="$(jq -r '.spec.locked // empty' "${SNAP}")"
if [[ -n "${WANT_LOCKED}" ]]; then
  mv_expect_jq create "cloud locked matches spec.locked" \
    "${MV_RUN_DIR}/cloud/create-bucket.json" '(.locked // false) | tostring' "${WANT_LOCKED}"
fi

WANT_ANALYTICS="$(jq -r '.spec.enableAnalytics // empty' "${SNAP}")"
if [[ -n "${WANT_ANALYTICS}" ]]; then
  mv_expect_jq create "cloud analyticsEnabled matches spec.enableAnalytics" \
    "${MV_RUN_DIR}/cloud/create-bucket.json" '(.analyticsEnabled // false) | tostring' "${WANT_ANALYTICS}"
fi

# gcloud describe out-of-band check
mv_cli create gcloud-describe -- gcloud logging buckets describe "${BUCKET_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe lifecycleState is ACTIVE" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.lifecycleState' "ACTIVE"

# Functional check:
# 1. Bucket has default view _AllLogs
# 2. Can create a log sink routing to this bucket
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-views-list -- gcloud logging views list --bucket="${BUCKET_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-views-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-views-list.json"
  HAS_ALL_LOGS="$(jq -r '[.[].name | split("/") | last] | contains(["_AllLogs"]) | tostring' "${MV_RUN_DIR}/cloud/create-gcloud-views-list.json" 2>/dev/null || echo "false")"
  mv_expect_eq create "functional check: bucket has _AllLogs view" "true" "${HAS_ALL_LOGS}" cloud/create-gcloud-views-list.json

  SINK_ID="sink-mv-${MV_UNIQUE_ID}"
  SINK_DEST="logging.googleapis.com/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/buckets/${BUCKET_ID}"
  mv_cli create functional-sink-create -- gcloud logging sinks create "${SINK_ID}" "${SINK_DEST}" \
    --project="${GCP_PROJECT_ID}" --log-filter='logName="projects/'"${GCP_PROJECT_ID}"'/logs/mv-probe"' --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-functional-sink-create.txt" "${MV_RUN_DIR}/cloud/create-functional-sink-create.json"
  SINK_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-functional-sink-create.json" 2>/dev/null || true)"
  if [[ "${SINK_NAME}" == "${SINK_ID}" ]]; then
    mv_record create "functional check: log sink routing to bucket created successfully" PASS cloud/create-functional-sink-create.json "sink ${SINK_ID} active"
  else
    mv_record create "functional check: log sink routing to bucket created successfully" FAIL cloud/create-functional-sink-create.json "sink creation failed"
  fi
  # Clean up functional sink
  gcloud logging sinks delete "${SINK_ID}" --project="${GCP_PROJECT_ID}" --quiet >/dev/null 2>&1 || true
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${UPDATE_SRC}" ]]; then
  UPDATE="$(mv_render "${UPDATE_SRC}" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update LoggingLogBucket "${BUCKET_K8S}" 300
  SNAP_UPD="$(mv_snapshot update LoggingLogBucket "${BUCKET_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"

  mv_wait_http update bucket "${BUCKET_URL}" 200

  WANT_DESC_UPD="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_DESC_UPD}" ]]; then
    mv_expect_jq update "cloud description updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-bucket.json" '.description' "${WANT_DESC_UPD}"
  fi

  WANT_RETENTION_UPD="$(jq -r '.spec.retentionDays // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_RETENTION_UPD}" ]]; then
    mv_expect_jq update "cloud retentionDays updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-bucket.json" '.retentionDays' "${WANT_RETENTION_UPD}"
  fi

  WANT_LOCKED_UPD="$(jq -r '.spec.locked // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_LOCKED_UPD}" ]]; then
    mv_expect_jq update "cloud locked matches updated spec" \
      "${MV_RUN_DIR}/cloud/update-bucket.json" '(.locked // false) | tostring' "${WANT_LOCKED_UPD}"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady LoggingLogBucket "${BUCKET_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete LoggingLogBucket "${BUCKET_K8S}" 300

# Out-of-band verify deletion in GCP
# When a bucket is deleted via ConfigServiceV2.DeleteBucket, its state transitions to DELETE_REQUESTED
del_code="$(mv_rest delete bucket GET "${BUCKET_URL}")"
if [[ "${del_code}" == "404" ]]; then
  mv_record delete "REST GET bucket returns 404" PASS cloud/delete-bucket.json "HTTP 404"
elif [[ "${del_code}" == "200" ]]; then
  mv_expect_jq delete "bucket lifecycleState is DELETE_REQUESTED after delete" \
    "${MV_RUN_DIR}/cloud/delete-bucket.json" '.lifecycleState' "DELETE_REQUESTED"
else
  mv_record delete "REST GET bucket returns 404 or DELETE_REQUESTED" FAIL cloud/delete-bucket.json "HTTP ${del_code}"
fi

EXPECTED_AUDIT="CreateBucket,DeleteBucket"
if [[ -f "${UPDATE_SRC}" ]]; then
  EXPECTED_AUDIT="CreateBucket,UpdateBucket,DeleteBucket"
fi
mv_expect_audit delete audit-bucket "buckets/${BUCKET_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
