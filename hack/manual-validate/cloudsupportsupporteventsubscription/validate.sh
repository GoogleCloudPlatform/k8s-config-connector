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

# Human-style validation of the CloudSupportSupportEventSubscription controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/cloudsupportsupporteventsubscription/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: cloudsupportsupporteventsubscription-maximal test fixture)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudsupport/v1alpha1/cloudsupportsupporteventsubscription/cloudsupportsupporteventsubscription-maximal"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi

# Discover TEST_ORG_ID if not already set
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -z "${TEST_ORG_ID}" ]]; then
    TEST_ORG_ID="$(gcloud projects get-ancestors "${GCP_PROJECT_ID}" 2>/dev/null | grep organization | awk '{print $1}' || true)"
  fi
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID}"
  fi
fi

if [[ -z "${TEST_ORG_ID:-}" ]]; then
  mv_die "TEST_ORG_ID is not set and could not be discovered from project ${GCP_PROJECT_ID}"
fi

mv_init CloudSupportSupportEventSubscription
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

TOPIC1_ID="pubsubtopic-${MV_UNIQUE_ID}"
TOPIC2_ID="pubsubtopic-2-${MV_UNIQUE_ID}"
TOPIC1_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC1_ID}"
TOPIC2_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC2_ID}"
LIST_URL="https://cloudsupport.googleapis.com/v2/organizations/${TEST_ORG_ID}/supportEventSubscriptions"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

# Pre-render manifests to derive resource names
# Note: lib.sh mv_render substitutes ${TEST_ORG_ID} with "${TEST_ORG_ID}".
# In YAML string values like organizations/${TEST_ORG_ID}, that produces organizations/"123",
# which causes YAML parse errors. Strip redundant quotes around TEST_ORG_ID.
render_manifest() {
  local src="$1" name="$2" rendered
  rendered="$(mv_render "${src}" "${name}")"
  if [[ -n "${TEST_ORG_ID:-}" ]]; then
    sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${rendered}"
  fi
  echo "${rendered}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(render_manifest "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(render_manifest "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(render_manifest "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

SUB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudsupportsupporteventsubscription "${SUB_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudSupportSupportEventSubscription "${SUB_K8S}" 120
    for iam in $(mv_kubectl get iampolicymember -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
      mv_delete cleanup IAMPolicyMember "${iam}" 120
    done
    for t in $(mv_kubectl get pubsubtopic -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
      mv_delete cleanup PubSubTopic "${t}" 120
    done
  fi

  # Leak-check: PubSub topics
  local t1_code t2_code leaked=0
  t1_code="$(mv_rest cleanup leakcheck-topic1 GET "${TOPIC1_URL}")"
  t2_code="$(mv_rest cleanup leakcheck-topic2 GET "${TOPIC2_URL}")"
  if [[ "${t1_code}" == "404" && "${t2_code}" == "404" ]]; then
    mv_record cleanup "no leaked PubSub topics" PASS cloud/cleanup-leakcheck-topic1.json "both topics 404"
  else
    mv_record cleanup "no leaked PubSub topics" FAIL cloud/cleanup-leakcheck-topic1.json "topic1=${t1_code} topic2=${t2_code}"
    leaked=1
  fi

  # Leak-check: CloudSupport supportEventSubscriptions
  local list_code
  list_code="$(mv_rest cleanup leakcheck-subscriptions GET "${LIST_URL}")"
  if [[ "${list_code}" == "200" ]]; then
    local leaked_sub
    leaked_sub="$(jq -r --arg t1 "projects/${GCP_PROJECT_ID}/topics/${TOPIC1_ID}" --arg t2 "projects/${GCP_PROJECT_ID}/topics/${TOPIC2_ID}" \
      '[.supportEventSubscriptions[]? | select(.pubSubTopic == $t1 or .pubSubTopic == $t2)][0].name // empty' \
      "${MV_RUN_DIR}/cloud/cleanup-leakcheck-subscriptions.json")"
    if [[ -z "${leaked_sub}" ]]; then
      mv_record cleanup "no leaked supportEventSubscription in GCP" PASS cloud/cleanup-leakcheck-subscriptions.json "none found"
    else
      mv_record cleanup "no leaked supportEventSubscription in GCP" FAIL cloud/cleanup-leakcheck-subscriptions.json \
        "leaked subscription ${leaked_sub}; clean up manually: gcloud support support-event-subscriptions delete ${leaked_sub##*/} --organization=${TEST_ORG_ID}"
      leaked=1
    fi
  else
    mv_record cleanup "no leaked supportEventSubscription in GCP" FAIL cloud/cleanup-leakcheck-subscriptions.json "REST list returned ${list_code}"
    leaked=1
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
mv_enable_apis setup cloudsupport.googleapis.com pubsub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps PubSubTopic "${TOPIC1_ID}" 300
  mv_wait_ready deps PubSubTopic "${TOPIC2_ID}" 300
  mv_wait_http deps topic1 "${TOPIC1_URL}" 200
  mv_wait_http deps topic2 "${TOPIC2_URL}" 200
  for iam in $(mv_kubectl get iampolicymember -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
    mv_wait_ready deps IAMPolicyMember "${iam}" 300
  done

  # Verify IAM policy on PubSub topic out-of-band
  mv_cli deps gcloud-topic1-iam -- gcloud pubsub topics get-iam-policy "${TOPIC1_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/deps-gcloud-topic1-iam.txt" "${MV_RUN_DIR}/cloud/deps-gcloud-topic1-iam.json"
  HAS_PUBLISHER="$(jq -r '[.bindings[]? | select(.role=="roles/pubsub.publisher") | .members[]? | select(.=="serviceAccount:cloud-support-apievents@system.gserviceaccount.com")] | length' "${MV_RUN_DIR}/cloud/deps-gcloud-topic1-iam.json")"
  mv_expect_eq deps "cloud-support-apievents has publisher on topic1" "1" "${HAS_PUBLISHER}" cloud/deps-gcloud-topic1-iam.json

  # Functional check on dependency topic: publish a test message as operator
  mv_cli deps pubsub-publish-test -- gcloud pubsub topics publish "${TOPIC1_ID}" --project="${GCP_PROJECT_ID}" --message="test-event-from-manual-validate" || true
  if grep -q 'messageIds:' "${MV_RUN_DIR}/cloud/deps-pubsub-publish-test.txt"; then
    mv_record deps "functional: published message to dependency PubSub topic" PASS cloud/deps-pubsub-publish-test.txt ""
  else
    mv_record deps "functional: published message to dependency PubSub topic" FAIL cloud/deps-pubsub-publish-test.txt "publish did not return messageIds"
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
# Allow controller time to reconcile; if GCP denies creation (e.g. Premium support requirement), wait_ready times out.
mv_wait_ready create CloudSupportSupportEventSubscription "${SUB_K8S}" 60 || true
SNAP="$(mv_snapshot create CloudSupportSupportEventSubscription "${SUB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_TOPIC="$(jq -r '.spec.pubSubTopicRef.external // empty' "${SNAP}")"
if [[ -z "${WANT_TOPIC}" ]]; then
  TOPIC_NAME="$(jq -r '.spec.pubSubTopicRef.name // empty' "${SNAP}")"
  if [[ -n "${TOPIC_NAME}" ]]; then
    WANT_TOPIC="projects/${GCP_PROJECT_ID}/topics/${TOPIC_NAME}"
  fi
fi
WANT_ORG="$(jq -r '.spec.organizationRef.external // empty' "${SNAP}")"

# Query GCP out-of-band via REST list and gcloud list
mv_rest create list-subscriptions GET "${LIST_URL}" >/dev/null
mv_cli create gcloud-list-subscriptions -- gcloud support support-event-subscriptions list --organization="${TEST_ORG_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list-subscriptions.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list-subscriptions.json"

# Check if subscription exists in GCP
CLOUD_SUB_NAME="$(jq -r --arg t "${WANT_TOPIC}" '[.supportEventSubscriptions[]? | select(.pubSubTopic==$t)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-subscriptions.json")"
if [[ -z "${CLOUD_SUB_NAME}" && -n "${STATUS_REF}" ]]; then
  CLOUD_SUB_NAME="${STATUS_REF}"
fi

SUB_ID=""
SUB_URL=""
if [[ -n "${CLOUD_SUB_NAME}" ]]; then
  SUB_ID="${CLOUD_SUB_NAME##*/}"
  SUB_URL="https://cloudsupport.googleapis.com/v2/${CLOUD_SUB_NAME}"
  mv_record create "supportEventSubscription found in cloud" PASS cloud/create-list-subscriptions.json "${CLOUD_SUB_NAME}"
  mv_wait_http create sub "${SUB_URL}" 200

  # Spec field comparisons against cloud response
  mv_expect_jq create "cloud pubSubTopic matches spec" "${MV_RUN_DIR}/cloud/create-sub.json" '.pubSubTopic' "${WANT_TOPIC}"
  mv_expect_eq create "cloud organization matches spec" "${TEST_ORG_ID}" "$(echo "${CLOUD_SUB_NAME}" | cut -d/ -f2)" cloud/create-sub.json
  if [[ -n "${STATUS_REF}" ]]; then
    mv_expect_eq create "status.externalRef matches cloud name" "${CLOUD_SUB_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
  fi

  # gcloud describe
  mv_cli create gcloud-describe -- gcloud support support-event-subscriptions describe "${SUB_ID}" --organization="${TEST_ORG_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
  mv_expect_jq create "gcloud describe pubSubTopic matches spec" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.pubSubTopic' "${WANT_TOPIC}"
else
  # Capture failure detail from KCC status condition
  ERR_MSG="$(jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty' "${SNAP}")"
  mv_record create "supportEventSubscription found in cloud" FAIL cloud/create-list-subscriptions.json "not found in GCP (${ERR_MSG})"
  mv_record create "cloud pubSubTopic matches spec" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "resource not created in GCP: want ${WANT_TOPIC}"
  mv_record create "cloud organization matches spec" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "resource not created in GCP: want organizations/${TEST_ORG_ID}"
fi

mv_record create "functional event delivery check" INFO "" "generating actual support events requires filing real customer support tickets with Google Cloud; skipped"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update CloudSupportSupportEventSubscription "${SUB_K8S}" 60 || true
  SNAP_UP="$(mv_snapshot update CloudSupportSupportEventSubscription "${SUB_K8S}")"
  WANT_UPDATED_TOPIC="$(jq -r '.spec.pubSubTopicRef.external // empty' "${SNAP_UP}")"
  if [[ -z "${WANT_UPDATED_TOPIC}" ]]; then
    TOPIC_NAME="$(jq -r '.spec.pubSubTopicRef.name // empty' "${SNAP_UP}")"
    if [[ -n "${TOPIC_NAME}" ]]; then
      WANT_UPDATED_TOPIC="projects/${GCP_PROJECT_ID}/topics/${TOPIC_NAME}"
    fi
  fi

  if [[ -n "${SUB_URL}" ]]; then
    mv_wait_http update sub "${SUB_URL}" 200
    mv_expect_jq update "cloud pubSubTopic updated to new spec" "${MV_RUN_DIR}/cloud/update-sub.json" '.pubSubTopic' "${WANT_UPDATED_TOPIC}"
    # gcloud describe after update
    mv_cli update gcloud-describe -- gcloud support support-event-subscriptions describe "${SUB_ID}" --organization="${TEST_ORG_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
    mv_expect_jq update "gcloud describe pubSubTopic matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.pubSubTopic' "${WANT_UPDATED_TOPIC}"
  else
    mv_record update "cloud pubSubTopic updated to new spec" FAIL "${SNAP_UP#"${MV_RUN_DIR}"/}" "resource not created in GCP: want ${WANT_UPDATED_TOPIC}"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady CloudSupportSupportEventSubscription "${SUB_K8S}")"
mv_expect_jq steady "observedGeneration == generation" "${SNAP_STEADY}" \
  '((.status.observedGeneration == .metadata.generation) | tostring)' "true" || true

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudSupportSupportEventSubscription "${SUB_K8S}" 60 || true
if [[ -n "${SUB_URL}" ]]; then
  mv_wait_http delete sub-gone "${SUB_URL}" 404
  mv_expect_audit delete audit-sub "supportEventSubscriptions/${SUB_ID}" \
    "CreateSupportEventSubscription,UpdateSupportEventSubscription,DeleteSupportEventSubscription"
else
  # Verify via REST list that no subscription exists for this topic in GCP
  mv_rest delete verify-list-subscriptions GET "${LIST_URL}" >/dev/null
  STILL_EXISTS="$(jq -r --arg t "${WANT_TOPIC}" '[.supportEventSubscriptions[]? | select(.pubSubTopic==$t)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-verify-list-subscriptions.json")"
  if [[ -z "${STILL_EXISTS}" ]]; then
    mv_record delete "supportEventSubscription not present in cloud" PASS "cloud/delete-verify-list-subscriptions.json" "confirmed via list"
  else
    mv_record delete "supportEventSubscription not present in cloud" FAIL "cloud/delete-verify-list-subscriptions.json" "found leaked ${STILL_EXISTS}"
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  for iam in $(mv_kubectl get iampolicymember -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
    mv_delete teardown IAMPolicyMember "${iam}" 120
  done
  for t in $(mv_kubectl get pubsubtopic -o jsonpath='{.items[*].metadata.name}' 2>/dev/null); do
    mv_delete teardown PubSubTopic "${t}" 120
  done
  mv_wait_http teardown topic1-gone "${TOPIC1_URL}" 404
  mv_wait_http teardown topic2-gone "${TOPIC2_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
