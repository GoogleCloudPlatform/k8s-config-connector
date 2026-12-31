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

# Human-style validation of the SecretManagerSecret controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/secretmanagersecret/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: fixtures/secretmanagersecret)
#   FUNCTIONAL=1     run functional check (add and access secret version)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/secretmanager/v1beta1/secretmanagersecret/secretmanagersecret-maximal"
if [[ ! -d "${DEFAULT_FIXTURE}" ]]; then
  DEFAULT_FIXTURE="${HERE}/fixtures/secretmanagersecret"
fi
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init SecretManagerSecret
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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

SECRET_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
SECRET_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
SECRET_ID="${SECRET_ID:-${SECRET_K8S}}"

SECRET_URL="https://secretmanager.googleapis.com/v1/projects/${GCP_PROJECT_ID}/secrets/${SECRET_ID}"

TOPIC_K8S=""
TOPIC2_K8S=""
TOPIC_URL=""
TOPIC2_URL=""
IAMPOLICY_K8S=""
IAMPOLICY2_K8S=""
if [[ -n "${DEPS}" ]]; then
  TOPIC_K8S="$(grep -A 5 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  TOPIC2_K8S="$(grep -A 10 'kind:[[:space:]]*PubSubTopic' "${DEPS}" | grep '^[[:space:]]*name:[[:space:]]*' | sed -n '2p' | awk '{print $2}' || true)"
  if [[ -n "${TOPIC_K8S}" ]]; then
    TOPIC_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC_K8S}"
  fi
  if [[ -n "${TOPIC2_K8S}" ]]; then
    TOPIC2_URL="https://pubsub.googleapis.com/v1/projects/${GCP_PROJECT_ID}/topics/${TOPIC2_K8S}"
  fi
  IAMPOLICY_K8S="$(grep -A 5 'kind:[[:space:]]*IAMPolicyMember' "${DEPS}" | grep -m1 '^[[:space:]]*name:[[:space:]]*' | awk '{print $2}' || true)"
  IAMPOLICY2_K8S="$(grep -A 10 'kind:[[:space:]]*IAMPolicyMember' "${DEPS}" | grep '^[[:space:]]*name:[[:space:]]*' | sed -n '2p' | awk '{print $2}' || true)"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get secretmanagersecret "${SECRET_K8S}" >/dev/null 2>&1 && mv_delete cleanup SecretManagerSecret "${SECRET_K8S}" 300
    if [[ -n "${IAMPOLICY2_K8S}" ]]; then
      mv_kubectl get iampolicymember "${IAMPOLICY2_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAMPOLICY2_K8S}" 300
    fi
    if [[ -n "${IAMPOLICY_K8S}" ]]; then
      mv_kubectl get iampolicymember "${IAMPOLICY_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${IAMPOLICY_K8S}" 300
    fi
    if [[ -n "${TOPIC2_K8S}" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC2_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC2_K8S}" 300
    fi
    if [[ -n "${TOPIC_K8S}" ]]; then
      mv_kubectl get pubsubtopic "${TOPIC_K8S}" >/dev/null 2>&1 && mv_delete cleanup PubSubTopic "${TOPIC_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-secret GET "${SECRET_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (secret gone)" PASS cloud/cleanup-leakcheck-secret.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (secret gone)" FAIL cloud/cleanup-leakcheck-secret.json \
      "could not verify (HTTP ${code}); check manually: gcloud secrets describe ${SECRET_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (secret gone)" FAIL cloud/cleanup-leakcheck-secret.json \
      "HTTP ${code}; clean up manually: gcloud secrets delete ${SECRET_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${TOPIC_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-topic GET "${TOPIC_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (topic 1 gone)" PASS cloud/cleanup-leakcheck-topic.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (topic 1 gone)" FAIL cloud/cleanup-leakcheck-topic.json "HTTP ${code}"
    fi
  fi

  if [[ -n "${TOPIC2_URL}" ]]; then
    code="$(mv_rest cleanup leakcheck-topic-2 GET "${TOPIC2_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (topic 2 gone)" PASS cloud/cleanup-leakcheck-topic-2.json "HTTP 404"
    else
      mv_record cleanup "no leaked GCP resources (topic 2 gone)" FAIL cloud/cleanup-leakcheck-topic-2.json "HTTP ${code}"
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
mv_enable_apis setup secretmanager.googleapis.com pubsub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${TOPIC_K8S}" ]]; then
    mv_wait_ready deps PubSubTopic "${TOPIC_K8S}" 300
    mv_wait_http deps topic-1 "${TOPIC_URL}" 200
  fi
  if [[ -n "${TOPIC2_K8S}" ]]; then
    mv_wait_ready deps PubSubTopic "${TOPIC2_K8S}" 300
    mv_wait_http deps topic-2 "${TOPIC2_URL}" 200
  fi
  if [[ -n "${IAMPOLICY_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAMPOLICY_K8S}" 300
  fi
  if [[ -n "${IAMPOLICY2_K8S}" ]]; then
    mv_wait_ready deps IAMPolicyMember "${IAMPOLICY2_K8S}" 300
  fi
  if [[ -n "${TOPIC_K8S}" ]]; then
    mv_cli deps get-topic-iam -- gcloud pubsub topics get-iam-policy "${TOPIC_K8S}" --project="${GCP_PROJECT_ID}" --format=json || true
    if grep -q "serviceAccount:service-${GCP_PROJECT_NUMBER}@gcp-sa-secretmanager.iam.gserviceaccount.com" "${MV_RUN_DIR}/cloud/deps-get-topic-iam.txt"; then
      mv_record deps "Secret Manager P4SA has pubsub.publisher on topic" PASS cloud/deps-get-topic-iam.txt ""
    else
      mv_record deps "Secret Manager P4SA has pubsub.publisher on topic" FAIL cloud/deps-get-topic-iam.txt "binding not found"
    fi
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create SecretManagerSecret "${SECRET_K8S}" 300
SNAP="$(mv_snapshot create SecretManagerSecret "${SECRET_K8S}")"

# Verify Identity implementation (Issue #12451)
WANT_EXTERNAL="projects/${GCP_PROJECT_ID}/secrets/${SECRET_ID}"
mv_expect_jq create "status.externalRef matches canonical secret identity" "${SNAP}" '.status.externalRef' "${WANT_EXTERNAL}"
mv_record create "status.name" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.name // "<none>"' "${SNAP}")"

# Out-of-band cloud verification via REST
mv_wait_http create secret "${SECRET_URL}" 200
mv_expect_jq create "cloud secret name matches project number and id" "${MV_RUN_DIR}/cloud/create-secret.json" \
  '.name' "projects/${GCP_PROJECT_NUMBER}/secrets/${SECRET_ID}"

# Check replication policy
USER_MANAGED="$(jq -r '.spec.replication.userManaged // empty' "${SNAP}")"
if [[ -n "${USER_MANAGED}" ]]; then
  WANT_LOC="$(jq -r '.spec.replication.userManaged.replicas[0].location // empty' "${SNAP}")"
  mv_expect_jq create "cloud replication is userManaged at ${WANT_LOC}" "${MV_RUN_DIR}/cloud/create-secret.json" \
    '.replication.userManaged.replicas[0].location' "${WANT_LOC}"
fi

# Check labels
WANT_LABEL="$(jq -r '.spec.labels["spec-label-one"] // empty' "${SNAP}")"
if [[ -n "${WANT_LABEL}" ]]; then
  mv_expect_jq create "cloud label spec-label-one matches spec" "${MV_RUN_DIR}/cloud/create-secret.json" \
    '.labels["spec-label-one"]' "${WANT_LABEL}"
fi

# Check annotations
WANT_ANN="$(jq -r '.spec.annotations["description"] // empty' "${SNAP}")"
if [[ -n "${WANT_ANN}" ]]; then
  mv_expect_jq create "cloud annotation description matches spec" "${MV_RUN_DIR}/cloud/create-secret.json" \
    '.annotations["description"]' "${WANT_ANN}"
fi

# Check topics
if [[ -n "${TOPIC_K8S}" ]]; then
  mv_expect_jq create "cloud topic matches configured pubsub topic" "${MV_RUN_DIR}/cloud/create-secret.json" \
    '.topics[0].name' "projects/${GCP_PROJECT_ID}/topics/${TOPIC_K8S}"
fi

# Out-of-band CLI verification via gcloud
mv_cli create gcloud-describe -- gcloud secrets describe "${SECRET_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "projects/${GCP_PROJECT_NUMBER}/secrets/${SECRET_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud secrets describe returns secret" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud secrets describe returns secret" FAIL cloud/create-gcloud-describe.txt "secret name not found"
fi

# Functional check: add a secret version and access it out of band
PAYLOAD="test-secret-payload-${MV_UNIQUE_ID}"
if [[ "${FUNCTIONAL}" == "1" ]]; then
  echo "${PAYLOAD}" >"${MV_RUN_DIR}/payload.txt"
  mv_cli create add-version -- gcloud secrets versions add "${SECRET_ID}" --data-file="${MV_RUN_DIR}/payload.txt" --project="${GCP_PROJECT_ID}" || true
  mv_cli create access-version -- gcloud secrets versions access latest --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" || true
  GOT_PAYLOAD="$(sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e 's/exit_code: [0-9]*$//' "${MV_RUN_DIR}/cloud/create-access-version.txt" | tr -d '\r\n')"
  mv_expect_eq create "functional check: secret version payload accessed" "${PAYLOAD}" "${GOT_PAYLOAD}" cloud/create-access-version.txt
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update SecretManagerSecret "${SECRET_K8S}" 300
  SNAP="$(mv_snapshot update SecretManagerSecret "${SECRET_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  # Verify status.externalRef is preserved on update (PR #20108)
  mv_record update "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
  mv_expect_eq update "status.externalRef preserved on update" "${WANT_EXTERNAL}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")" "${SNAP#"${MV_RUN_DIR}"/}"

  mv_wait_http update secret "${SECRET_URL}" 200

  # Verify updated and new labels
  mv_expect_jq update "cloud label spec-label-one updated" "${MV_RUN_DIR}/cloud/update-secret.json" \
    '.labels["spec-label-one"]' "value-one-updated"
  mv_expect_jq update "cloud label spec-label-two added" "${MV_RUN_DIR}/cloud/update-secret.json" \
    '.labels["spec-label-two"]' "value-two"

  # Verify updated and new annotations
  mv_expect_jq update "cloud annotation description updated" "${MV_RUN_DIR}/cloud/update-secret.json" \
    '.annotations["description"]' "validation-test-secret-updated"
  mv_expect_jq update "cloud annotation environment added" "${MV_RUN_DIR}/cloud/update-secret.json" \
    '.annotations["environment"]' "validation"

  # Verify updated topic
  if [[ -n "${TOPIC2_K8S}" ]]; then
    mv_expect_jq update "cloud topic updated to topic-2" "${MV_RUN_DIR}/cloud/update-secret.json" \
      '.topics[0].name' "projects/${GCP_PROJECT_ID}/topics/${TOPIC2_K8S}"
  fi

  # Verify replication was preserved in-place
  if [[ -n "${USER_MANAGED}" ]]; then
    WANT_LOC="$(jq -r '.spec.replication.userManaged.replicas[0].location // empty' "${SNAP}")"
    mv_expect_jq update "cloud replication still userManaged at ${WANT_LOC}" "${MV_RUN_DIR}/cloud/update-secret.json" \
      '.replication.userManaged.replicas[0].location' "${WANT_LOC}"
  fi

  # Functional check on updated secret
  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update access-version -- gcloud secrets versions access latest --secret="${SECRET_ID}" --project="${GCP_PROJECT_ID}" || true
    GOT_PAYLOAD_UPDATED="$(sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e 's/exit_code: [0-9]*$//' "${MV_RUN_DIR}/cloud/update-access-version.txt" | tr -d '\r\n')"
    mv_expect_eq update "functional check: secret version payload intact after update" "${PAYLOAD}" "${GOT_PAYLOAD_UPDATED}" cloud/update-access-version.txt
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady SecretManagerSecret "${SECRET_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
# Verify status.externalRef is preserved on steady reconcile (no-diff reconcile path, PR #20108)
mv_record steady "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"
mv_expect_eq steady "status.externalRef preserved on steady reconcile" "${WANT_EXTERNAL}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")" "${SNAP#"${MV_RUN_DIR}"/}"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete SecretManagerSecret "${SECRET_K8S}" 300
mv_wait_http delete secret-gone "${SECRET_URL}" 404

set +e
gcloud secrets describe "${SECRET_ID}" --project="${GCP_PROJECT_ID}" >/dev/null 2>&1
DESC_RC=$?
set -e
if [[ "${DESC_RC}" -ne 0 ]]; then
  mv_record delete "gcloud describe fails after secret deletion" PASS "" "exit code ${DESC_RC}"
else
  mv_record delete "gcloud describe fails after secret deletion" FAIL "" "secret still exists according to gcloud"
fi

# Prove GCP received Create, Update, Delete with no recreate or spurious writes
WANT_AUDIT="CreateSecret,UpdateSecret,DeleteSecret"
if [[ "${FUNCTIONAL}" == "1" ]]; then
  WANT_AUDIT="CreateSecret,AddSecretVersion,UpdateSecret,DeleteSecret"
fi
mv_expect_audit delete audit-secret "secrets/${SECRET_ID}" "${WANT_AUDIT}"

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  if [[ -n "${IAMPOLICY2_K8S}" ]]; then
    mv_delete teardown IAMPolicyMember "${IAMPOLICY2_K8S}" 300
  fi
  if [[ -n "${IAMPOLICY_K8S}" ]]; then
    mv_delete teardown IAMPolicyMember "${IAMPOLICY_K8S}" 300
  fi
  if [[ -n "${TOPIC2_K8S}" ]]; then
    mv_delete teardown PubSubTopic "${TOPIC2_K8S}" 300
    mv_wait_http teardown topic-2-gone "${TOPIC2_URL}" 404
  fi
  if [[ -n "${TOPIC_K8S}" ]]; then
    mv_delete teardown PubSubTopic "${TOPIC_K8S}" 300
    mv_wait_http teardown topic-1-gone "${TOPIC_URL}" 404
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
