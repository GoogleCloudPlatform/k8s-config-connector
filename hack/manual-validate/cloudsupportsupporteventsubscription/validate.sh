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
#   TEST_ORG_ID      GCP organization ID (auto-discovered from project parent if unset)
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the cloudsupportsupporteventsubscription-maximal test fixture)
#   FUNCTIONAL=0     skip functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/cloudsupport/v1alpha1/cloudsupportsupporteventsubscription/cloudsupportsupporteventsubscription-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

# Discover TEST_ORG_ID from project parent if not set.
if [[ -z "${TEST_ORG_ID:-}" ]]; then
  TEST_ORG_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
  if [[ -n "${TEST_ORG_ID}" ]]; then
    export TEST_ORG_ID
    mv_log "discovered TEST_ORG_ID=${TEST_ORG_ID} from project parent"
  fi
fi
[[ -n "${TEST_ORG_ID:-}" ]] || mv_die "TEST_ORG_ID is required for CloudSupportSupportEventSubscription; set it or run with an org-parented project"

mv_init CloudSupportSupportEventSubscription
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"
echo "test_org_id: ${TEST_ORG_ID}" >>"${MV_RUN_DIR}/env.yaml"

SUB_K8S="cloudsupportsupporteventsubscription-${MV_UNIQUE_ID}"
TOPIC_1_K8S="pubsubtopic-${MV_UNIQUE_ID}"
TOPIC_2_K8S="pubsubtopic-2-${MV_UNIQUE_ID}"
IAM_1_K8S="iampolicymember-${MV_UNIQUE_ID}"
IAM_2_K8S="iampolicymember-2-${MV_UNIQUE_ID}"

PUBSUB_V1="https://pubsub.googleapis.com/v1"
TOPIC_1_NAME="projects/${GCP_PROJECT_ID}/topics/${TOPIC_1_K8S}"
TOPIC_2_NAME="projects/${GCP_PROJECT_ID}/topics/${TOPIC_2_K8S}"
TOPIC_1_URL="${PUBSUB_V1}/${TOPIC_1_NAME}"
TOPIC_2_URL="${PUBSUB_V1}/${TOPIC_2_NAME}"

CLOUDSUPPORT_V2="https://cloudsupport.googleapis.com/v2"
PARENT="organizations/${TEST_ORG_ID}"
LIST_URL="${CLOUDSUPPORT_V2}/${PARENT}/supportEventSubscriptions"

SUB_NAME=""
SUB_ID=""
SUB_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get cloudsupportsupporteventsubscription "${SUB_K8S}" >/dev/null 2>&1 && mv_delete cleanup CloudSupportSupportEventSubscription "${SUB_K8S}" 60
    mv_kubectl get iampolicymember "${IAM_2_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_2_K8S}" 60
    mv_kubectl get iampolicymember "${IAM_1_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAM_1_K8S}" 60
    mv_kubectl get pubsubtopic "${TOPIC_2_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_2_K8S}" 60
    mv_kubectl get pubsubtopic "${TOPIC_1_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_1_K8S}" 60
  fi
  # Leak-check: verify subscription does not leak in GCP
  if [[ -n "${SUB_URL}" ]]; then
    local scode
    scode="$(mv_rest cleanup leakcheck-subscription GET "${SUB_URL}")"
    if [[ "${scode}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (subscription gone)" PASS cloud/cleanup-leakcheck-subscription.json "HTTP 404"
    elif [[ "${scode}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (subscription gone)" FAIL cloud/cleanup-leakcheck-subscription.json \
        "could not verify (HTTP ${scode}); check manually: gcloud support support-event-subscriptions describe ${SUB_ID} --organization=${TEST_ORG_ID}"
    else
      mv_record cleanup "no leaked GCP resources (subscription gone)" FAIL cloud/cleanup-leakcheck-subscription.json \
        "HTTP ${scode}; clean up manually: gcloud support support-event-subscriptions delete ${SUB_ID} --organization=${TEST_ORG_ID}"
    fi
  else
    # Subscription was never confirmed created; check list endpoint
    local lcode
    lcode="$(mv_rest cleanup leakcheck-list GET "${LIST_URL}")"
    if [[ "${lcode}" == "200" ]]; then
      local leaked
      leaked="$(jq -r --arg t "${TOPIC_1_NAME}" '[.supportEventSubscriptions[]? | select(.pubsubTopic==$t)][0].name // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-list.json")"
      if [[ -z "${leaked}" ]]; then
        mv_record cleanup "no leaked GCP resources (subscription not in list)" PASS cloud/cleanup-leakcheck-list.json ""
      else
        mv_record cleanup "no leaked GCP resources (subscription not in list)" FAIL cloud/cleanup-leakcheck-list.json \
          "found leaked subscription ${leaked}; clean up manually: gcloud support support-event-subscriptions delete ${leaked##*/} --organization=${TEST_ORG_ID}"
      fi
    else
      mv_record cleanup "no leaked GCP resources (subscription list check)" INFO cloud/cleanup-leakcheck-list.json "HTTP ${lcode}"
    fi
  fi

  local t1code t2code
  t1code="$(mv_rest cleanup leakcheck-topic-1 GET "${TOPIC_1_URL}")"
  t2code="$(mv_rest cleanup leakcheck-topic-2 GET "${TOPIC_2_URL}")"
  if [[ "${t1code}" == "404" && "${t2code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (pubsub topics gone)" PASS cloud/cleanup-leakcheck-topic-1.json "HTTP 404"
  else
    mv_record cleanup "no leaked GCP resources (pubsub topics gone)" FAIL cloud/cleanup-leakcheck-topic-1.json \
      "topic-1 HTTP ${t1code}, topic-2 HTTP ${t2code}; check manually with gcloud pubsub topics delete"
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
mv_enable_apis setup cloudsupport.googleapis.com pubsub.googleapis.com iam.googleapis.com logging.googleapis.com
mv_up

# --- Render manifests --------------------------------------------------------
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Fix YAML quotes around ${TEST_ORG_ID} produced by mv_render
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${CREATE}"
sed -i "s/organizations\/\"${TEST_ORG_ID}\"/organizations\/${TEST_ORG_ID}/g" "${UPDATE}"

# --- Phase: dependencies -----------------------------------------------------
mv_apply deps "${DEPS}"
mv_wait_ready deps PubSubTopic "${TOPIC_1_K8S}" 300
mv_wait_ready deps PubSubTopic "${TOPIC_2_K8S}" 300
mv_wait_ready deps IAMPolicyMember "${IAM_1_K8S}" 300
mv_wait_ready deps IAMPolicyMember "${IAM_2_K8S}" 300

mv_wait_http deps topic-1 "${TOPIC_1_URL}" 200
mv_wait_http deps topic-2 "${TOPIC_2_URL}" 200
mv_cli deps gcloud-describe-topic-1 -- gcloud pubsub topics describe "${TOPIC_1_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create CloudSupportSupportEventSubscription "${SUB_K8S}" 60 || true
SNAP="$(mv_snapshot create CloudSupportSupportEventSubscription "${SUB_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_TOPIC="$(jq -r '.spec.pubSubTopicRef.external // empty' "${SNAP}")"
if [[ -z "${WANT_TOPIC}" ]]; then
  WANT_TOPIC="projects/${GCP_PROJECT_ID}/topics/$(jq -r '.spec.pubSubTopicRef.name' "${SNAP}")"
fi

# Find the subscription out-of-band via ListSupportEventSubscriptions
start=$(date +%s)
while :; do
  mv_rest create list-subscriptions GET "${LIST_URL}" >/dev/null
  CLOUD_NAME="$(jq -r --arg t "${WANT_TOPIC}" '[.supportEventSubscriptions[]? | select(.pubsubTopic==$t)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-subscriptions.json")"
  [[ -n "${CLOUD_NAME}" ]] && break
  (($(date +%s) - start > 30)) && break
  sleep 3
done

if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "ListSupportEventSubscriptions contains subscription matching pubSubTopic" PASS cloud/create-list-subscriptions.json "${CLOUD_NAME}"
  SUB_NAME="${CLOUD_NAME}"
  SUB_ID="${CLOUD_NAME##*/}"
  SUB_URL="${CLOUDSUPPORT_V2}/${SUB_NAME}"
  if [[ -n "${STATUS_REF}" ]]; then
    mv_expect_eq create "status.externalRef matches cloud resource name" "${CLOUD_NAME}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"
  fi

  # REST GET on subscription
  mv_wait_http create subscription "${SUB_URL}" 200
  mv_expect_jq create "cloud pubsubTopic matches spec" "${MV_RUN_DIR}/cloud/create-subscription.json" '.pubsubTopic' "${WANT_TOPIC}"
  mv_expect_eq create "cloud organization matches spec" "${TEST_ORG_ID}" "$(echo "${SUB_NAME}" | cut -d'/' -f2)" cloud/create-subscription.json

  # Out-of-band gcloud CLI describe
  mv_cli create gcloud-describe-subscription -- gcloud support support-event-subscriptions describe "${SUB_ID}" --organization="${TEST_ORG_ID}" --format=json || true
  if grep -q "\"${SUB_ID}\"" "${MV_RUN_DIR}/cloud/create-gcloud-describe-subscription.txt"; then
    mv_record create "gcloud support support-event-subscriptions describe succeeds" PASS cloud/create-gcloud-describe-subscription.txt ""
  else
    mv_record create "gcloud support support-event-subscriptions describe succeeds" FAIL cloud/create-gcloud-describe-subscription.txt "failed to describe"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-subscription.json")"
    if [[ "${STATE}" == "ACTIVE" || "${STATE}" == "STATE_ACTIVE" ]]; then
      mv_record create "functional: subscription state is ACTIVE" PASS cloud/create-subscription.json "state: ${STATE}"
    else
      mv_record create "functional: subscription state is ACTIVE" FAIL cloud/create-subscription.json "state: ${STATE}"
    fi
  fi
else
  mv_record create "ListSupportEventSubscriptions contains subscription matching pubSubTopic" FAIL cloud/create-list-subscriptions.json "not found in ${LIST_URL}"
  mv_record create "cloud pubsubTopic matches spec" FAIL cloud/create-list-subscriptions.json "subscription was not created in GCP"
  mv_record create "cloud organization matches spec" FAIL cloud/create-list-subscriptions.json "subscription was not created in GCP"
  mv_record create "gcloud support support-event-subscriptions describe succeeds" FAIL cloud/create-list-subscriptions.json "subscription was not created in GCP"
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_record create "functional: subscription state is ACTIVE" FAIL cloud/create-list-subscriptions.json "subscription was not created in GCP"
  fi
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update CloudSupportSupportEventSubscription "${SUB_K8S}" 60 || true
SNAP="$(mv_snapshot update CloudSupportSupportEventSubscription "${SUB_K8S}")"
mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

WANT_TOPIC_2="$(jq -r '.spec.pubSubTopicRef.external // empty' "${SNAP}")"
if [[ -z "${WANT_TOPIC_2}" ]]; then
  WANT_TOPIC_2="projects/${GCP_PROJECT_ID}/topics/$(jq -r '.spec.pubSubTopicRef.name' "${SNAP}")"
fi

if [[ -n "${SUB_URL}" ]]; then
  mv_wait_http update subscription "${SUB_URL}" 200
  mv_expect_jq update "cloud pubsubTopic updated to new spec" "${MV_RUN_DIR}/cloud/update-subscription.json" '.pubsubTopic' "${WANT_TOPIC_2}"
  mv_expect_jq update "subscription name unchanged after update" "${MV_RUN_DIR}/cloud/update-subscription.json" '.name' "${SUB_NAME}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/update-subscription.json")"
    if [[ "${STATE}" == "ACTIVE" || "${STATE}" == "STATE_ACTIVE" ]]; then
      mv_record update "functional: updated subscription state is ACTIVE" PASS cloud/update-subscription.json "state: ${STATE}"
    else
      mv_record update "functional: updated subscription state is ACTIVE" FAIL cloud/update-subscription.json "state: ${STATE:-empty}"
    fi
  fi
else
  mv_record update "cloud pubsubTopic updated to new spec" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "subscription was not created in GCP"
  mv_record update "subscription name unchanged after update" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "subscription was not created in GCP"
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_record update "functional: updated subscription state is ACTIVE" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "subscription was not created in GCP"
  fi
fi

# --- Phase: steady state -----------------------------------------------------
sleep 20
SNAP="$(mv_snapshot steady CloudSupportSupportEventSubscription "${SUB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete CloudSupportSupportEventSubscription "${SUB_K8S}" 60 || true
if [[ -n "${SUB_URL}" ]]; then
  mv_wait_http delete subscription-gone "${SUB_URL}" 404
else
  mv_record delete "subscription not present in cloud" PASS cloud/create-list-subscriptions.json "not present"
fi

# Audit logs check
AUDIT_ENTRIES="$(gcloud logging read "logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND \"${SUB_ID:-supportEventSubscriptions}\" AND timestamp>=\"${MV_STARTED_UTC}\"" --project="${GCP_PROJECT_ID}" --order=asc --format=json 2>/dev/null || echo '[]')"
echo "${AUDIT_ENTRIES}" >"${MV_RUN_DIR}/cloud/delete-audit.json"
AUDIT_CALLS="$(mv_audit_calls "${MV_RUN_DIR}/cloud/delete-audit.json" 2>/dev/null || true)"
if [[ -n "${AUDIT_CALLS}" ]]; then
  mv_expect_eq delete "audit log write calls on supportEventSubscriptions" "CreateSupportEventSubscription,UpdateSupportEventSubscription,DeleteSupportEventSubscription" "${AUDIT_CALLS}" "cloud/delete-audit.json"
else
  mv_record delete "audit log write calls on supportEventSubscriptions" INFO "cloud/delete-audit.json" \
    "no audit entries in project log (org-scoped resource logs reside in organization log bucket)"
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown IAMPolicyMember "${IAM_2_K8S}" 300
mv_delete teardown IAMPolicyMember "${IAM_1_K8S}" 300
mv_delete teardown PubSubTopic "${TOPIC_2_K8S}" 300
mv_wait_http teardown topic-2-gone "${TOPIC_2_URL}" 404
mv_delete teardown PubSubTopic "${TOPIC_1_K8S}" 300
mv_wait_http teardown topic-1-gone "${TOPIC_1_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
