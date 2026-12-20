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

# Human-style validation of the DataflowFlexTemplateJob controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/dataflowflextemplatejob/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/dataflow/v1beta1/dataflowflextemplatejob/streamingdataflowflextemplatejob2)
#   FUNCTIONAL=0     skip the functional checks (gcloud jobs list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

# Override mv_trace to avoid SIGPIPE under pipefail when pretty-printing large multi-megabyte CLI JSON responses
mv_trace() {
  local cmd="$1" result="$2" evidence="${3:-}" limit="${MV_TRACE_LINES:-40}" pretty total
  [[ -n "${MV_RUN_DIR:-}" ]] || return 0
  {
    printf '[%s] $ %s\n' "$(mv_ts_utc)" "${cmd}"
    printf '    -> %s\n' "${result}"
    if [[ -n "${evidence}" && -s "${MV_RUN_DIR}/${evidence}" ]]; then
      pretty="$(jq . "${MV_RUN_DIR}/${evidence}" 2>/dev/null || sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/${evidence}")"
      total="$(printf '%s\n' "${pretty}" | wc -l | tr -d ' ')"
      printf '%s\n' "${pretty}" | sed -n "1,${limit}s/^/    /p"
      if [[ "${total}" -gt "${limit}" ]]; then
        printf '    ... (%s more lines in %s)\n' "$((total - limit))" "${evidence}"
      fi
    fi
  } >>"${MV_RUN_DIR}/run.log"
}

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/dataflow/v1beta1/dataflowflextemplatejob/streamingdataflowflextemplatejob2"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DataflowFlexTemplateJob
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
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

JOB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
REGION="$(grep -m1 '^[[:space:]]*region:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
REGION="${REGION:-us-central1}"
REGION="${REGION//\"/}"
REGION="${REGION//\'/}"

TOPIC_K8S="pubsubtopic0-${MV_UNIQUE_ID}"
SUB_K8S="pubsubsubscription-${MV_UNIQUE_ID}"

TOPIC_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC_K8S}"
SUB_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/subscriptions/${SUB_K8S}"
DF_BASE_URL="https://dataflow.googleapis.com/v1b3/projects/${GCP_PROJECT_ID}/locations/${REGION}/jobs"

# Global tracking of active job ID
CURRENT_JOB_ID=""
ORIGINAL_JOB_ID=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get dataflowflextemplatejob "${JOB_K8S}" >/dev/null 2>&1 && mv_delete cleanup DataflowFlexTemplateJob "${JOB_K8S}" 600
    mv_kubectl get pubsubsubscription "${SUB_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubSubscription "${SUB_K8S}" 300
    mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
  fi

  # Leak check for Dataflow job:
  # Check CURRENT_JOB_ID and ORIGINAL_JOB_ID to ensure they are in a terminal state (or cancel them if not)
  local any_active=0
  for jid in "${CURRENT_JOB_ID}" "${ORIGINAL_JOB_ID}"; do
    if [[ -n "${jid}" ]]; then
      local code
      code="$(mv_rest cleanup "leakcheck-job-${jid}" GET "${DF_BASE_URL}/${jid}?view=JOB_VIEW_SUMMARY")"
      if [[ "${code}" == "200" ]]; then
        local state
        state="$(jq -r '.currentState // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-job-${jid}.json")"
        # Terminal states in Dataflow: JOB_STATE_DONE (3), JOB_STATE_FAILED (4), JOB_STATE_CANCELLED (5), JOB_STATE_UPDATED (6), JOB_STATE_DRAINED (7)
        if [[ "${state}" != "JOB_STATE_DONE" && "${state}" != "JOB_STATE_FAILED" && \
              "${state}" != "JOB_STATE_CANCELLED" && "${state}" != "JOB_STATE_UPDATED" && \
              "${state}" != "JOB_STATE_DRAINED" && "${state}" != "3" && "${state}" != "4" && \
              "${state}" != "5" && "${state}" != "6" && "${state}" != "7" ]]; then
          any_active=1
          mv_log "WARNING: Dataflow job ${jid} is still in state ${state}; attempting cancel..."
          gcloud dataflow jobs cancel "${jid}" --region="${REGION}" --project="${GCP_PROJECT_ID}" --quiet || true
        fi
      fi
    fi
  done

  if [[ "${any_active}" == "0" ]]; then
    mv_record cleanup "no leaked GCP Dataflow jobs (all terminated)" PASS "cloud/cleanup-leakcheck.txt" "all jobs terminal"
  else
    mv_record cleanup "no leaked GCP Dataflow jobs (all terminated)" FAIL "cloud/cleanup-leakcheck.txt" "active jobs found and cancelled"
  fi

  # Leak check PubSub dependencies
  local sub_code
  sub_code="$(mv_rest cleanup leakcheck-sub GET "${SUB_URL}")"
  if [[ "${sub_code}" == "404" ]]; then
    mv_record cleanup "no leaked PubSubSubscription" PASS cloud/cleanup-leakcheck-sub.json "HTTP 404"
  else
    mv_record cleanup "no leaked PubSubSubscription" FAIL cloud/cleanup-leakcheck-sub.json "HTTP ${sub_code}"
  fi

  local top_code
  top_code="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
  if [[ "${top_code}" == "404" ]]; then
    mv_record cleanup "no leaked PubSubTopic" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
  else
    mv_record cleanup "no leaked PubSubTopic" FAIL cloud/cleanup-leakcheck-topic.json "HTTP ${top_code}"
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
mv_enable_apis setup dataflow.googleapis.com pubsub.googleapis.com storage.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_ready deps PubSubSubscription "${SUB_K8S}" 300
  mv_wait_http deps pubsub-topic "${TOPIC_URL}" 200
  mv_wait_http deps pubsub-subscription "${SUB_URL}" 200
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
# Dataflow jobs take a couple minutes to launch and reach Ready
mv_wait_ready create DataflowFlexTemplateJob "${JOB_K8S}" 600
SNAP="$(mv_snapshot create DataflowFlexTemplateJob "${JOB_K8S}")"
mv_record create "status.jobId" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.jobId // "<none>"' "${SNAP}")"

CURRENT_JOB_ID="$(jq -r '.status.jobId' "${SNAP}")"
ORIGINAL_JOB_ID="${CURRENT_JOB_ID}"
JOB_URL="${DF_BASE_URL}/${CURRENT_JOB_ID}"

WANT_REGION="$(jq -r '.spec.region' "${SNAP}")"
WANT_WORKER_ZONE="$(jq -r '.spec.workerZone // empty' "${SNAP}")"
WANT_LABEL_ONE="$(jq -r '.metadata.labels["label-one"] // empty' "${SNAP}")"

mv_wait_http create job "${JOB_URL}?view=JOB_VIEW_ALL" 200
mv_expect_jq create "cloud job name matches expected" "${MV_RUN_DIR}/cloud/create-job.json" '.name' "${JOB_K8S}"
mv_expect_jq create "cloud job location matches spec region" "${MV_RUN_DIR}/cloud/create-job.json" '.location' "${WANT_REGION}"

if [[ -n "${WANT_WORKER_ZONE}" ]]; then
  # The workerZone requested in launchParameter is reflected in serviceResources.zones
  mv_expect_jq create "cloud job serviceResources.zones matches spec workerZone" \
    "${MV_RUN_DIR}/cloud/create-job.json" '.serviceResources.zones[0]' "${WANT_WORKER_ZONE}"
fi

# gcloud describe out-of-band verification
mv_cli create gcloud-describe-job -- gcloud dataflow jobs describe "${CURRENT_JOB_ID}" --region="${REGION}" --project="${GCP_PROJECT_ID}" --full --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.json"
mv_expect_jq create "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.json" '.name' "${JOB_K8S}"
if [[ -n "${WANT_WORKER_ZONE}" ]]; then
  mv_expect_jq create "gcloud describe serviceResources.zones matches spec workerZone" \
    "${MV_RUN_DIR}/cloud/create-gcloud-describe-job.json" '.serviceResources.zones[0]' "${WANT_WORKER_ZONE}"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list-jobs -- gcloud dataflow jobs list --region="${REGION}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-jobs.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-jobs.json"
  if jq -e --arg id "${CURRENT_JOB_ID}" 'map(select(.id == $id)) | length > 0' "${MV_RUN_DIR}/cloud/create-gcloud-list-jobs.json" >/dev/null 2>&1; then
    mv_record create "functional check: gcloud list returns created job" PASS cloud/create-gcloud-list-jobs.json "found ${CURRENT_JOB_ID} in list"
  else
    mv_record create "functional check: gcloud list returns created job" FAIL cloud/create-gcloud-list-jobs.json "job not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 5
  mv_wait_ready update DataflowFlexTemplateJob "${JOB_K8S}" 600
  SNAP="$(mv_snapshot update DataflowFlexTemplateJob "${JOB_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  NEW_JOB_ID="$(jq -r '.status.jobId' "${SNAP}")"
  mv_record update "status.jobId before/after update" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${CURRENT_JOB_ID} -> ${NEW_JOB_ID}"
  CURRENT_JOB_ID="${NEW_JOB_ID}"
  NEW_JOB_URL="${DF_BASE_URL}/${CURRENT_JOB_ID}"

  WANT_UPD_REGION="$(jq -r '.spec.region' "${SNAP}")"
  WANT_UPD_WORKER_ZONE="$(jq -r '.spec.workerZone // empty' "${SNAP}")"
  WANT_UPD_LABEL_ONE="$(jq -r '.metadata.labels["label-one"] // empty' "${SNAP}")"

  mv_wait_http update job "${NEW_JOB_URL}?view=JOB_VIEW_ALL" 200
  mv_expect_jq update "updated job location matches spec region" "${MV_RUN_DIR}/cloud/update-job.json" '.location' "${WANT_UPD_REGION}"

  if [[ -n "${WANT_UPD_WORKER_ZONE}" ]]; then
    mv_expect_jq update "updated job serviceResources.zones matches spec workerZone" \
      "${MV_RUN_DIR}/cloud/update-job.json" '.serviceResources.zones[0]' "${WANT_UPD_WORKER_ZONE}"
  fi

  # Verify in Dataflow API that the update was performed via job replacement (update=true in FlexTemplate launch)
  # The new job has replaceJobId pointing to the old job, or the old job has replacedByJobId pointing to the new job
  mv_wait_http update old-job "${DF_BASE_URL}/${ORIGINAL_JOB_ID}?view=JOB_VIEW_ALL" 200
  OLD_STATE="$(jq -r '.currentState' "${MV_RUN_DIR}/cloud/update-old-job.json")"
  REPLACE_JOB_ID="$(jq -r '.replaceJobId // empty' "${MV_RUN_DIR}/cloud/update-job.json")"
  REPLACED_BY_JOB_ID="$(jq -r '.replacedByJobId // empty' "${MV_RUN_DIR}/cloud/update-old-job.json")"

  if [[ "${REPLACE_JOB_ID}" == "${ORIGINAL_JOB_ID}" || "${REPLACED_BY_JOB_ID}" == "${CURRENT_JOB_ID}" ]]; then
    mv_record update "job was updated via in-place Dataflow replacement (replaceJobId links jobs)" PASS \
      cloud/update-job.json "replaceJobId: ${REPLACE_JOB_ID}, replacedByJobId: ${REPLACED_BY_JOB_ID}, old job state: ${OLD_STATE}"
  else
    mv_record update "job was updated via in-place Dataflow replacement (replaceJobId links jobs)" FAIL \
      cloud/update-job.json "expected replace link between ${ORIGINAL_JOB_ID} and ${CURRENT_JOB_ID}, got replaceJobId: ${REPLACE_JOB_ID}, replacedByJobId: ${REPLACED_BY_JOB_ID}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe-job -- gcloud dataflow jobs describe "${CURRENT_JOB_ID}" --region="${REGION}" --project="${GCP_PROJECT_ID}" --full --format=json
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.json"
    mv_expect_jq update "gcloud describe name matches expected" "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.json" '.name' "${JOB_K8S}"
    if [[ -n "${WANT_UPD_WORKER_ZONE}" ]]; then
      mv_expect_jq update "gcloud describe serviceResources.zones matches spec workerZone" \
        "${MV_RUN_DIR}/cloud/update-gcloud-describe-job.json" '.serviceResources.zones[0]' "${WANT_UPD_WORKER_ZONE}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady DataflowFlexTemplateJob "${JOB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DataflowFlexTemplateJob "${JOB_K8S}" 600

# When cnrm.cloud.google.com/on-delete: "cancel" is set, the Dataflow job is cancelled
# Polling the Dataflow job until it reaches a terminal state (JOB_STATE_CANCELLED / 5)
start_poll=$(date +%s)
JOB_CANCELLED="false"
while (($(date +%s) - start_poll < 300)); do
  code="$(mv_rest delete "poll-job-state" GET "${DF_BASE_URL}/${CURRENT_JOB_ID}?view=JOB_VIEW_SUMMARY")"
  if [[ "${code}" == "200" ]]; then
    cstate="$(jq -r '.currentState // empty' "${MV_RUN_DIR}/cloud/delete-poll-job-state.json")"
    if [[ "${cstate}" == "JOB_STATE_CANCELLED" || "${cstate}" == "5" || "${cstate}" == "JOB_STATE_DRAINED" || "${cstate}" == "7" ]]; then
      JOB_CANCELLED="true"
      break
    fi
  fi
  sleep 5
done

if [[ "${JOB_CANCELLED}" == "true" ]]; then
  mv_record delete "cloud job transitioned to cancelled state upon deletion" PASS "cloud/delete-poll-job-state.json" "currentState: ${cstate}"
else
  mv_record delete "cloud job transitioned to cancelled state upon deletion" FAIL "cloud/delete-poll-job-state.json" "job not cancelled within timeout"
fi

# Audit logs check: verify create and cancel events for the jobs
mv_expect_audit delete audit-initial-job "jobs/${ORIGINAL_JOB_ID}" "create" 240
if [[ -n "${UPDATE}" ]]; then
  mv_expect_audit delete audit-updated-job "jobs/${CURRENT_JOB_ID}" "create,cancel" 240
else
  mv_expect_audit delete audit-initial-job-cancel "jobs/${ORIGINAL_JOB_ID}" "create,cancel" 240
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-jobs -- gcloud dataflow jobs list --region="${REGION}" --project="${GCP_PROJECT_ID}" --status=active --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-jobs.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-jobs.json"
  if jq -e --arg id "${CURRENT_JOB_ID}" 'map(select(.id == $id)) | length == 0' "${MV_RUN_DIR}/cloud/delete-gcloud-list-jobs.json" >/dev/null 2>&1; then
    mv_record delete "functional check: active gcloud list no longer returns deleted job" PASS cloud/delete-gcloud-list-jobs.json "job no longer active"
  else
    mv_record delete "functional check: active gcloud list no longer returns deleted job" FAIL cloud/delete-gcloud-list-jobs.json "job still active in list"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown PubSubSubscription "${SUB_K8S}" 300
  mv_wait_http teardown sub-gone "${SUB_URL}" 404
  mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http teardown topic-gone "${TOPIC_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
