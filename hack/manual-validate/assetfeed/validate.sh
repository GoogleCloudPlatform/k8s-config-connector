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

# Human-style validation of the AssetFeed controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/assetfeed/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/asset/v1beta1/assetfeed/assetfeed-full)
#   FUNCTIONAL=1     run functional check (gcloud list feeds)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/asset/v1beta1/assetfeed/assetfeed-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AssetFeed
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  # Strip invalid spec.projectRef from PubSubTopic (rejected by k8s strict decoding)
  sed -i '/^[[:space:]]*projectRef:/d; /^[[:space:]]*external:/d' "${DEPS}"
  sed -i 's/^spec:[[:space:]]*$/spec: {}/' "${DEPS}"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

FEED_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
FEED_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
FEED_ID="${FEED_ID:-${FEED_K8S}}"

TOPIC_K8S=""
if [[ -n "${DEPS}" ]]; then
  TOPIC_K8S="$(grep -A 5 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
fi
if [[ -z "${TOPIC_K8S}" ]]; then
  TOPIC_K8S="$(grep -A 4 'topicRef:' "${CREATE}" | grep -m1 'name:' | awk '{print $2}' || true)"
fi
TOPIC_ID="${TOPIC_K8S}"

PROJECT_REF_VAL="$(grep -A 2 'projectRef:' "${CREATE}" | grep -m1 'external:' | awk '{print $2}' | tr -d '"'\'' ' || true)"
PARENT_ID="${GCP_PROJECT_NUMBER}"
if [[ "${PROJECT_REF_VAL}" == "${GCP_PROJECT_ID}" ]]; then
  PARENT_ID="${GCP_PROJECT_ID}"
fi
EXPECTED_FEED_NAME="projects/${PARENT_ID}/feeds/${FEED_ID}"
FEED_URL="https://cloudasset.googleapis.com/v1/${EXPECTED_FEED_NAME}"
TOPIC_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${FEED_K8S:-}" ]]; then
      mv_kubectl get assetfeed "${FEED_K8S}" >/dev/null 2>&1 && mv_delete cleanup AssetFeed "${FEED_K8S}" 300
    fi
    if [[ -n "${TOPIC_K8S:-}" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-feed GET "${FEED_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (feed gone)" PASS cloud/cleanup-leakcheck-feed.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (feed gone)" FAIL cloud/cleanup-leakcheck-feed.json \
      "could not verify (HTTP ${code}); check manually: gcloud asset feeds describe ${FEED_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (feed gone)" FAIL cloud/cleanup-leakcheck-feed.json \
      "HTTP ${code}; clean up manually: gcloud asset feeds delete ${FEED_ID} --project=${GCP_PROJECT_ID}"
  fi
  if [[ -n "${TOPIC_URL:-}" ]]; then
    local topic_code
    topic_code="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
    if [[ "${topic_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (topic gone)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
    elif [[ "${topic_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
        "could not verify (HTTP ${topic_code}); check manually: gcloud pubsub topics describe ${TOPIC_ID} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (topic gone)" FAIL cloud/cleanup-leakcheck-topic.json \
        "HTTP ${topic_code}; clean up manually: gcloud pubsub topics delete ${TOPIC_ID} --project=${GCP_PROJECT_ID}"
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
mv_enable_apis setup cloudasset.googleapis.com pubsub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http deps topic "${TOPIC_URL}" 200
  mv_cli deps gcloud-topic-describe -- gcloud pubsub topics describe "${TOPIC_ID}" --project="${GCP_PROJECT_ID}" --format=json
fi

# --- Phase: create -----------------------------------------------------------
CREATE_RENDERED="${CREATE}"
mv_apply create "${CREATE_RENDERED}"
mv_wait_ready create AssetFeed "${FEED_K8S}" 300
SNAP="$(mv_snapshot create AssetFeed "${FEED_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_jq create "k8s status.externalRef populated" "${SNAP}" '.status.externalRef' "${EXPECTED_FEED_NAME}"

# Read cloud feed via REST
mv_wait_http create feed "${FEED_URL}" 200
CLOUD_FEED="${MV_RUN_DIR}/cloud/create-feed.json"

GOT_FEED_NAME="$(jq -r '.name // ""' "${CLOUD_FEED}")"
mv_expect_eq create "cloud feed name matches expected" "${EXPECTED_FEED_NAME}" "${GOT_FEED_NAME}" "cloud/create-feed.json"

if [[ "$(jq -r '.spec.assetNames // empty' "${SNAP}")" != "" ]]; then
  WANT_ASSET_NAMES="$(jq -r '[.spec.assetNames[]?] | sort | join(",")' "${SNAP}")"
  GOT_ASSET_NAMES="$(jq -r '[.assetNames[]?] | sort | join(",")' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud assetNames matches spec" "${WANT_ASSET_NAMES}" "${GOT_ASSET_NAMES}" "cloud/create-feed.json"
fi

if [[ "$(jq -r '.spec.assetTypes // empty' "${SNAP}")" != "" ]]; then
  WANT_ASSET_TYPES="$(jq -r '[.spec.assetTypes[]?] | sort | join(",")' "${SNAP}")"
  GOT_ASSET_TYPES="$(jq -r '[.assetTypes[]?] | sort | join(",")' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud assetTypes matches spec" "${WANT_ASSET_TYPES}" "${GOT_ASSET_TYPES}" "cloud/create-feed.json"
fi

if [[ "$(jq -r '.spec.contentType // empty' "${SNAP}")" != "" ]]; then
  WANT_CONTENT_TYPE="$(jq -r '.spec.contentType' "${SNAP}")"
  GOT_CONTENT_TYPE="$(jq -r '.contentType // ""' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud contentType matches spec" "${WANT_CONTENT_TYPE}" "${GOT_CONTENT_TYPE}" "cloud/create-feed.json"
fi

WANT_TOPIC_REF="$(jq -r '.spec.feedOutputConfig.pubsubDestination.topicRef.name // ""' "${SNAP}")"
if [[ -n "${WANT_TOPIC_REF}" ]]; then
  EXPECTED_PUB_TOPIC="projects/${GCP_PROJECT_ID}/topics/${WANT_TOPIC_REF}"
  GOT_TOPIC="$(jq -r '.feedOutputConfig.pubsubDestination.topic // ""' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud pubsubDestination topic matches spec" "${EXPECTED_PUB_TOPIC}" "${GOT_TOPIC}" "cloud/create-feed.json"
fi

if [[ "$(jq -r '.spec.condition // empty' "${SNAP}")" != "" ]]; then
  WANT_CONDITION_EXPR="$(jq -r '.spec.condition.expression // ""' "${SNAP}")"
  GOT_CONDITION_EXPR="$(jq -r '.condition.expression // ""' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud condition.expression matches spec" "${WANT_CONDITION_EXPR}" "${GOT_CONDITION_EXPR}" "cloud/create-feed.json"

  WANT_CONDITION_TITLE="$(jq -r '.spec.condition.title // ""' "${SNAP}")"
  GOT_CONDITION_TITLE="$(jq -r '.condition.title // ""' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud condition.title matches spec" "${WANT_CONDITION_TITLE}" "${GOT_CONDITION_TITLE}" "cloud/create-feed.json"

  WANT_CONDITION_DESC="$(jq -r '.spec.condition.description // ""' "${SNAP}")"
  GOT_CONDITION_DESC="$(jq -r '.condition.description // ""' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud condition.description matches spec" "${WANT_CONDITION_DESC}" "${GOT_CONDITION_DESC}" "cloud/create-feed.json"
fi

if [[ "$(jq -r '.spec.relationshipTypes // empty' "${SNAP}")" != "" ]]; then
  WANT_RELATIONSHIPS="$(jq -r '[.spec.relationshipTypes[]?] | sort | join(",")' "${SNAP}")"
  GOT_RELATIONSHIPS="$(jq -r '[.relationshipTypes[]?] | sort | join(",")' "${CLOUD_FEED}")"
  mv_expect_eq create "cloud relationshipTypes matches spec" "${WANT_RELATIONSHIPS}" "${GOT_RELATIONSHIPS}" "cloud/create-feed.json"
fi

# Out-of-band CLI describe and list
mv_cli create gcloud-describe-feed -- gcloud asset feeds describe "${FEED_ID}" --project="${GCP_PROJECT_ID}" --format=json
mv_cli create gcloud-list-feeds -- gcloud asset feeds list --project="${GCP_PROJECT_ID}" --format=json

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if grep -q "${FEED_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list-feeds.txt"; then
    mv_record create "functional check: gcloud list contains created feed" PASS cloud/create-gcloud-list-feeds.txt "found ${FEED_ID} in feed list"
  else
    mv_record create "functional check: gcloud list contains created feed" FAIL cloud/create-gcloud-list-feeds.txt "${FEED_ID} not found in feed list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AssetFeed "${FEED_K8S}" 300
  SNAP="$(mv_snapshot update AssetFeed "${FEED_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_expect_jq update "k8s status.externalRef preserved on update" "${SNAP}" '.status.externalRef' "${EXPECTED_FEED_NAME}"

  mv_wait_http update feed "${FEED_URL}" 200
  CLOUD_FEED_UPD="${MV_RUN_DIR}/cloud/update-feed.json"

  if [[ "$(jq -r '.spec.assetNames // empty' "${SNAP}")" != "" ]]; then
    WANT_ASSET_NAMES_UPD="$(jq -r '[.spec.assetNames[]?] | sort | join(",")' "${SNAP}")"
    GOT_ASSET_NAMES_UPD="$(jq -r '[.assetNames[]?] | sort | join(",")' "${CLOUD_FEED_UPD}")"
    mv_expect_eq update "cloud assetNames updated" "${WANT_ASSET_NAMES_UPD}" "${GOT_ASSET_NAMES_UPD}" "cloud/update-feed.json"
  fi

  if [[ "$(jq -r '.spec.assetTypes // empty' "${SNAP}")" != "" ]]; then
    WANT_ASSET_TYPES_UPD="$(jq -r '[.spec.assetTypes[]?] | sort | join(",")' "${SNAP}")"
    GOT_ASSET_TYPES_UPD="$(jq -r '[.assetTypes[]?] | sort | join(",")' "${CLOUD_FEED_UPD}")"
    mv_expect_eq update "cloud assetTypes updated" "${WANT_ASSET_TYPES_UPD}" "${GOT_ASSET_TYPES_UPD}" "cloud/update-feed.json"
  fi

  if [[ "$(jq -r '.spec.condition // empty' "${SNAP}")" != "" ]]; then
    WANT_CONDITION_EXPR_UPD="$(jq -r '.spec.condition.expression // ""' "${SNAP}")"
    GOT_CONDITION_EXPR_UPD="$(jq -r '.condition.expression // ""' "${CLOUD_FEED_UPD}")"
    mv_expect_eq update "cloud condition.expression updated" "${WANT_CONDITION_EXPR_UPD}" "${GOT_CONDITION_EXPR_UPD}" "cloud/update-feed.json"

    WANT_CONDITION_LOC_UPD="$(jq -r '.spec.condition.location // ""' "${SNAP}")"
    GOT_CONDITION_LOC_UPD="$(jq -r '.condition.location // ""' "${CLOUD_FEED_UPD}")"
    if [[ -n "${WANT_CONDITION_LOC_UPD}" ]]; then
      mv_expect_eq update "cloud condition.location updated" "${WANT_CONDITION_LOC_UPD}" "${GOT_CONDITION_LOC_UPD}" "cloud/update-feed.json"
    fi
  fi

  if [[ "$(jq -r '.spec.relationshipTypes // empty' "${SNAP}")" != "" ]]; then
    WANT_RELATIONSHIPS_UPD="$(jq -r '[.spec.relationshipTypes[]?] | sort | join(",")' "${SNAP}")"
    GOT_RELATIONSHIPS_UPD="$(jq -r '[.relationshipTypes[]?] | sort | join(",")' "${CLOUD_FEED_UPD}")"
    mv_expect_eq update "cloud relationshipTypes updated" "${WANT_RELATIONSHIPS_UPD}" "${GOT_RELATIONSHIPS_UPD}" "cloud/update-feed.json"
  fi

  mv_cli update gcloud-describe-feed -- gcloud asset feeds describe "${FEED_ID}" --project="${GCP_PROJECT_ID}" --format=json
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AssetFeed "${FEED_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AssetFeed "${FEED_K8S}" 300
mv_wait_http delete feed-gone "${FEED_URL}" 404

EXPECTED_METHODS="CreateFeed,DeleteFeed"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_METHODS="CreateFeed,UpdateFeed,DeleteFeed"
fi
# In Cloud Asset, protoPayload.resourceName is the parent project (projects/PROJECT_NUMBER)
# while the feed ID is in request/response. Match parent resourceName and the feed ID.
AUDIT_SUBSTR="projects/${GCP_PROJECT_NUMBER}\" AND \"${FEED_ID}"
mv_expect_audit delete audit-feed "${AUDIT_SUBSTR}" "${EXPECTED_METHODS}"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-feeds -- gcloud asset feeds list --project="${GCP_PROJECT_ID}" --format=json
  if grep -q "${FEED_ID}" "${MV_RUN_DIR}/cloud/delete-gcloud-list-feeds.txt"; then
    mv_record delete "functional check: feed removed from gcloud list" FAIL cloud/delete-gcloud-list-feeds.txt "feed ${FEED_ID} still present in feed list"
  else
    mv_record delete "functional check: feed removed from gcloud list" PASS cloud/delete-gcloud-list-feeds.txt ""
  fi
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" && -n "${TOPIC_K8S}" ]]; then
  mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
  mv_wait_http teardown topic-gone "${TOPIC_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
