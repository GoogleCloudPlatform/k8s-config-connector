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

# Human-style validation of the PubSubSubscription controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/pubsubsubscription/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/pubsub/v1beta1/pubsubsubscription/pubsubsubscription-cloudstorage)
#   FUNCTIONAL=1     run functional checks (publish messages via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/pubsub/v1beta1/pubsubsubscription/pubsubsubscription-cloudstorage"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init PubSubSubscription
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

# Resource identifiers derived from fixture
SUB_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
SUB_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SUB_ID="${SUB_ID:-${SUB_K8S}}"
SUB_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/subscriptions/${SUB_ID}"

TOPIC_K8S=""
IAMPOLICYMEMBER_K8S=""
BUCKET_NAMES=""
if [[ -n "${DEPS}" ]]; then
  TOPIC_K8S="$(grep -A 5 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  IAMPOLICYMEMBER_K8S="$(grep -A 5 'kind:[[:space:]]*IAMPolicyMember' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  BUCKET_NAMES="$(awk '/kind:[[:space:]]*StorageBucket/{flag=1; next} flag && /^[[:space:]]*name:[[:space:]]*/{print $2; flag=0}' "${DEPS}")"
fi

if [[ -z "${TOPIC_K8S}" ]]; then
  TOPIC_K8S="$(grep -A 3 'topicRef:' "${CREATE}" | grep -m1 'name:' | awk '{print $2}' || true)"
fi
TOPIC_ID="${TOPIC_K8S}"
TOPIC_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"
EXPECTED_TOPIC="projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${SUB_K8S:-}" ]]; then
      mv_kubectl get pubsubsubscription "${SUB_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubSubscription "${SUB_K8S}" 300
    fi
    for b in ${BUCKET_NAMES:-}; do
      gcloud storage rm --recursive --quiet "gs://${b}/**" 2>/dev/null || true
      mv_kubectl get storagebucket "${b}" >/dev/null 2>&1 && mv_delete cleanup StorageBucket "${b}" 300
    done
    if [[ -n "${TOPIC_K8S:-}" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
    fi
    if [[ -n "${IAMPOLICYMEMBER_K8S:-}" ]]; then
      mv_kubectl get iampolicymember "${IAMPOLICYMEMBER_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAMPOLICYMEMBER_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-subscription GET "${SUB_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP subscription (HTTP 404)" PASS cloud/cleanup-leakcheck-subscription.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP subscription" FAIL cloud/cleanup-leakcheck-subscription.json \
      "could not verify (HTTP ${code}); check manually: gcloud pubsub subscriptions describe ${SUB_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP subscription" FAIL cloud/cleanup-leakcheck-subscription.json \
      "HTTP ${code}; clean up manually: gcloud pubsub subscriptions delete ${SUB_ID} --project=${GCP_PROJECT_ID}"
  fi

  if [[ -n "${TOPIC_URL:-}" ]]; then
    code="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP topic (HTTP 404)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP topic" FAIL cloud/cleanup-leakcheck-topic.json \
        "could not verify (HTTP ${code}); check manually: gcloud pubsub topics describe ${TOPIC_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP topic" FAIL cloud/cleanup-leakcheck-topic.json \
        "HTTP ${code}; clean up manually: gcloud pubsub topics delete ${TOPIC_ID} --project=${GCP_PROJECT_ID}"
    fi
  fi

  for b in ${BUCKET_NAMES:-}; do
    code="$(mv_rest cleanup "leakcheck-bucket-${b}" GET "https://storage.googleapis.com/storage/v1/b/${b}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP bucket ${b} (HTTP 404)" PASS "cloud/cleanup-leakcheck-bucket-${b}.json" "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP bucket ${b}" FAIL "cloud/cleanup-leakcheck-bucket-${b}.json" \
        "could not verify (HTTP ${code}); check manually: gcloud storage buckets describe gs://${b}"
    else
      mv_record cleanup "no leaked GCP bucket ${b}" FAIL "cloud/cleanup-leakcheck-bucket-${b}.json" \
        "HTTP ${code}; clean up manually: gcloud storage rm --recursive gs://${b}"
    fi
  done

  if [[ "${KEEP_ENV:-0}" == "1" ]]; then
    mv_log "KEEP_ENV=1: envtest + manager left running. export KUBECONFIG=${KUBECONFIG}; pids:${MV_PIDS}"
  else
    mv_down
  fi
  mv_report || rc=1
  exit ${rc}
}
trap cleanup EXIT

# Enable required APIs and ensure PubSub service identity exists
mv_enable_apis setup pubsub.googleapis.com storage.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_cli setup create-pubsub-sa -- gcloud beta services identity create --service=pubsub.googleapis.com --project="${GCP_PROJECT_ID}" || true
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${IAMPOLICYMEMBER_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAMPOLICYMEMBER_K8S}" 300
  fi
  if [[ -n "${TOPIC_K8S}" ]]; then
    mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
    mv_wait_http deps topic "${TOPIC_URL}" 200
  fi
  for b in ${BUCKET_NAMES}; do
    mv_wait_ready deps StorageBucket "${b}" 300
    mv_wait_http deps "bucket-${b}" "https://storage.googleapis.com/storage/v1/b/${b}" 200
  done
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# Helper to verify subscription spec fields against GCP cloud response
verify_subscription_fields() {
  local phase="$1" snap_file="$2" cloud_json="$3"

  local want_topic_ref want_ack_deadline want_retention want_retain_acked
  local want_ordering want_filter want_ttl want_min_backoff want_max_backoff
  local want_dl_topic want_dl_attempts has_cs_config want_cs_bucket
  local want_cs_prefix want_cs_suffix want_cs_max_bytes want_cs_max_duration
  local has_avro_config want_write_metadata

  want_topic_ref="$(jq -r '.spec.topicRef.name // empty' "${snap_file}")"
  want_ack_deadline="$(jq -r '.spec.ackDeadlineSeconds // empty' "${snap_file}")"
  want_retention="$(jq -r '.spec.messageRetentionDuration // empty' "${snap_file}")"
  want_retain_acked="$(jq -r '.spec.retainAckedMessages // empty' "${snap_file}")"
  want_ordering="$(jq -r '.spec.enableMessageOrdering // empty' "${snap_file}")"
  want_filter="$(jq -r '.spec.filter // empty' "${snap_file}")"
  want_ttl="$(jq -r '.spec.expirationPolicy.ttl // empty' "${snap_file}")"
  want_min_backoff="$(jq -r '.spec.retryPolicy.minimumBackoff // empty' "${snap_file}")"
  want_max_backoff="$(jq -r '.spec.retryPolicy.maximumBackoff // empty' "${snap_file}")"
  want_dl_topic="$(jq -r '.spec.deadLetterPolicy.deadLetterTopicRef.name // empty' "${snap_file}")"
  want_dl_attempts="$(jq -r '.spec.deadLetterPolicy.maxDeliveryAttempts // empty' "${snap_file}")"

  if [[ -n "${want_topic_ref}" ]]; then
    local expected_topic="projects/${GCP_PROJECT_ID}/topics/${want_topic_ref}"
    mv_expect_jq "${phase}" "cloud topic matches spec" "${cloud_json}" '.topic' "${expected_topic}"
  fi
  if [[ -n "${want_ack_deadline}" ]]; then
    mv_expect_jq "${phase}" "cloud ackDeadlineSeconds matches spec" "${cloud_json}" '(.ackDeadlineSeconds // empty | tostring)' "${want_ack_deadline}"
  fi
  if [[ -n "${want_retention}" ]]; then
    mv_expect_jq "${phase}" "cloud messageRetentionDuration matches spec" "${cloud_json}" '.messageRetentionDuration' "${want_retention}"
  fi
  if [[ -n "${want_retain_acked}" ]]; then
    mv_expect_jq "${phase}" "cloud retainAckedMessages matches spec" "${cloud_json}" '(.retainAckedMessages // false | tostring)' "${want_retain_acked}"
  fi
  if [[ -n "${want_ordering}" ]]; then
    mv_expect_jq "${phase}" "cloud enableMessageOrdering matches spec" "${cloud_json}" '(.enableMessageOrdering // false | tostring)' "${want_ordering}"
  fi
  if [[ -n "${want_filter}" ]]; then
    mv_expect_jq "${phase}" "cloud filter matches spec" "${cloud_json}" '.filter' "${want_filter}"
  fi
  if [[ -n "${want_ttl}" ]]; then
    mv_expect_jq "${phase}" "cloud expirationPolicy.ttl matches spec" "${cloud_json}" '.expirationPolicy.ttl' "${want_ttl}"
  fi
  if [[ -n "${want_min_backoff}" ]]; then
    mv_expect_jq "${phase}" "cloud retryPolicy.minimumBackoff matches spec" "${cloud_json}" '.retryPolicy.minimumBackoff' "${want_min_backoff}"
  fi
  if [[ -n "${want_max_backoff}" ]]; then
    mv_expect_jq "${phase}" "cloud retryPolicy.maximumBackoff matches spec" "${cloud_json}" '.retryPolicy.maximumBackoff' "${want_max_backoff}"
  fi
  if [[ -n "${want_dl_topic}" ]]; then
    local expected_dl_topic="projects/${GCP_PROJECT_ID}/topics/${want_dl_topic}"
    mv_expect_jq "${phase}" "cloud deadLetterPolicy.deadLetterTopic matches spec" "${cloud_json}" '.deadLetterPolicy.deadLetterTopic' "${expected_dl_topic}"
  fi
  if [[ -n "${want_dl_attempts}" ]]; then
    mv_expect_jq "${phase}" "cloud deadLetterPolicy.maxDeliveryAttempts matches spec" "${cloud_json}" '(.deadLetterPolicy.maxDeliveryAttempts // empty | tostring)' "${want_dl_attempts}"
  fi

  has_cs_config="$(jq -r 'if .spec.cloudStorageConfig != null then "true" else "false" end' "${snap_file}")"
  if [[ "${has_cs_config}" == "true" ]]; then
    want_cs_bucket="$(jq -r '.spec.cloudStorageConfig.bucketRef.name // empty' "${snap_file}")"
    want_cs_prefix="$(jq -r '.spec.cloudStorageConfig.filenamePrefix // empty' "${snap_file}")"
    want_cs_suffix="$(jq -r '.spec.cloudStorageConfig.filenameSuffix // empty' "${snap_file}")"
    want_cs_max_bytes="$(jq -r '.spec.cloudStorageConfig.maxBytes // empty' "${snap_file}")"
    want_cs_max_duration="$(jq -r '.spec.cloudStorageConfig.maxDuration // empty' "${snap_file}")"

    if [[ -n "${want_cs_bucket}" ]]; then
      mv_expect_jq "${phase}" "cloud cloudStorageConfig.bucket matches spec" "${cloud_json}" '.cloudStorageConfig.bucket' "${want_cs_bucket}"
    fi
    if [[ -n "${want_cs_prefix}" ]]; then
      mv_expect_jq "${phase}" "cloud cloudStorageConfig.filenamePrefix matches spec" "${cloud_json}" '.cloudStorageConfig.filenamePrefix' "${want_cs_prefix}"
    fi
    if [[ -n "${want_cs_suffix}" ]]; then
      mv_expect_jq "${phase}" "cloud cloudStorageConfig.filenameSuffix matches spec" "${cloud_json}" '.cloudStorageConfig.filenameSuffix' "${want_cs_suffix}"
    fi
    if [[ -n "${want_cs_max_bytes}" ]]; then
      mv_expect_jq "${phase}" "cloud cloudStorageConfig.maxBytes matches spec" "${cloud_json}" '(.cloudStorageConfig.maxBytes // empty | tostring)' "${want_cs_max_bytes}"
    fi
    if [[ -n "${want_cs_max_duration}" ]]; then
      mv_expect_jq "${phase}" "cloud cloudStorageConfig.maxDuration matches spec" "${cloud_json}" '.cloudStorageConfig.maxDuration' "${want_cs_max_duration}"
    fi

    mv_expect_jq "${phase}" "cloud cloudStorageConfig.state is ACTIVE" "${cloud_json}" '((.cloudStorageConfig.state == "ACTIVE") or (.cloudStorageConfig.state == 1) | tostring)' "true"

    has_avro_config="$(jq -r 'if .spec.cloudStorageConfig.avroConfig != null then "true" else "false" end' "${snap_file}")"
    if [[ "${has_avro_config}" == "true" ]]; then
      # Crucial: verify that avroConfig is present and PubSub did NOT fall back to textConfig
      mv_expect_jq "${phase}" "cloud cloudStorageConfig uses avroConfig (not textConfig)" "${cloud_json}" \
        '((.cloudStorageConfig.avroConfig != null) and (.cloudStorageConfig.textConfig == null) | tostring)' "true"

      want_write_metadata="$(jq -r 'if .spec.cloudStorageConfig.avroConfig.writeMetadata != null then (.spec.cloudStorageConfig.avroConfig.writeMetadata | tostring) else "empty" end' "${snap_file}")"
      if [[ "${want_write_metadata}" == "true" ]]; then
        mv_expect_jq "${phase}" "cloud avroConfig.writeMetadata matches spec (true)" "${cloud_json}" \
          '(.cloudStorageConfig.avroConfig.writeMetadata // false | tostring)' "true"
      elif [[ "${want_write_metadata}" == "false" ]]; then
        mv_expect_jq "${phase}" "cloud avroConfig.writeMetadata matches spec (false)" "${cloud_json}" \
          '(.cloudStorageConfig.avroConfig.writeMetadata // false | tostring)' "false"
      else
        mv_expect_jq "${phase}" "cloud avroConfig is empty object" "${cloud_json}" \
          '(.cloudStorageConfig.avroConfig == {} | tostring)' "true"
      fi
    fi
  fi
}

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create PubSubSubscription "${SUB_K8S}" 300
SNAP="$(mv_snapshot create PubSubSubscription "${SUB_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create sub "${SUB_URL}" 200
CREATE_RESP="${MV_RUN_DIR}/cloud/create-sub.json"

verify_subscription_fields create "${SNAP}" "${CREATE_RESP}"

# Out-of-band gcloud describe
mv_cli create gcloud-describe-sub -- gcloud pubsub subscriptions describe "${SUB_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe-sub.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe-sub.json"
mv_expect_jq create "gcloud describe topic matches expected" "${MV_RUN_DIR}/cloud/create-gcloud-describe-sub.json" '.topic' "${EXPECTED_TOPIC}"

if [[ "${FUNCTIONAL}" == "1" && -n "${TOPIC_ID}" ]]; then
  WANT_FILTER="$(jq -r '.spec.filter // empty' "${SNAP}")"
  if [[ -n "${WANT_FILTER}" ]]; then
    mv_cli create pubsub-publish -- gcloud pubsub topics publish "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --attribute=type=key --message="manual validation create"
  else
    mv_cli create pubsub-publish -- gcloud pubsub topics publish "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --message="manual validation create"
  fi
  if grep -q "messageIds:" "${MV_RUN_DIR}/cloud/create-pubsub-publish.txt"; then
    mv_record create "functional check: publish message to topic" PASS cloud/create-pubsub-publish.txt ""
  else
    mv_record create "functional check: publish message to topic" FAIL cloud/create-pubsub-publish.txt "failed to publish message"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update PubSubSubscription "${SUB_K8S}" 300
  SNAP="$(mv_snapshot update PubSubSubscription "${SUB_K8S}")"
  mv_expect_jq update "k8s generation advanced" "${SNAP}" '((.metadata.generation | tonumber) >= 2 | tostring)' "true"

  mv_wait_http update sub "${SUB_URL}" 200
  UPDATE_RESP="${MV_RUN_DIR}/cloud/update-sub.json"

  verify_subscription_fields update "${SNAP}" "${UPDATE_RESP}"

  mv_cli update gcloud-describe-sub -- gcloud pubsub subscriptions describe "${SUB_ID}" --project="${GCP_PROJECT_ID}" --format=json
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe-sub.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe-sub.json"
  mv_expect_jq update "gcloud describe topic matches expected" "${MV_RUN_DIR}/cloud/update-gcloud-describe-sub.json" '.topic' "${EXPECTED_TOPIC}"

  if [[ "${FUNCTIONAL}" == "1" && -n "${TOPIC_ID}" ]]; then
    WANT_FILTER="$(jq -r '.spec.filter // empty' "${SNAP}")"
    if [[ -n "${WANT_FILTER}" ]]; then
      mv_cli update pubsub-publish -- gcloud pubsub topics publish "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --attribute=type=key --message="manual validation update"
    else
      mv_cli update pubsub-publish -- gcloud pubsub topics publish "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --message="manual validation update"
    fi
    if grep -q "messageIds:" "${MV_RUN_DIR}/cloud/update-pubsub-publish.txt"; then
      mv_record update "functional check: publish message to topic after update" PASS cloud/update-pubsub-publish.txt ""
    else
      mv_record update "functional check: publish message to topic after update" FAIL cloud/update-pubsub-publish.txt "failed to publish message"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady PubSubSubscription "${SUB_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete PubSubSubscription "${SUB_K8S}" 300
mv_wait_http delete sub-gone "${SUB_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-sub-gone -- gcloud pubsub subscriptions describe "${SUB_ID}" --project="${GCP_PROJECT_ID}" || true
  if grep -qi "not_found\|not found" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-sub-gone.txt"; then
    mv_record delete "functional check: gcloud describe subscription returns NOT_FOUND after delete" PASS cloud/delete-gcloud-describe-sub-gone.txt ""
  else
    mv_record delete "functional check: gcloud describe subscription returns NOT_FOUND after delete" FAIL cloud/delete-gcloud-describe-sub-gone.txt "subscription still found by gcloud"
  fi
fi

# Audit log check: verify in-place update and clean deletion
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateSubscription,UpdateSubscription,DeleteSubscription"
else
  EXPECTED_AUDIT="CreateSubscription,DeleteSubscription"
fi
mv_expect_audit delete audit-subscription "subscriptions/${SUB_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: dependency teardown ----------------------------------------------
for b in ${BUCKET_NAMES}; do
  gcloud storage rm --recursive --quiet "gs://${b}/**" 2>/dev/null || true
  mv_delete teardown StorageBucket "${b}" 300
  mv_wait_http teardown "bucket-${b}-gone" "https://storage.googleapis.com/storage/v1/b/${b}" 404
done

if [[ -n "${TOPIC_K8S}" ]]; then
  mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http teardown topic-gone "${TOPIC_URL}" 404
fi

if [[ -n "${IAMPOLICYMEMBER_K8S}" ]]; then
  mv_delete teardown IAMPolicyMember "${IAMPOLICYMEMBER_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
