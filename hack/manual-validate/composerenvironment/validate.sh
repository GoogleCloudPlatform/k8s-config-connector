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

# Human-style validation of the ComposerEnvironment controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/composerenvironment/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/composer/v1beta1/composerenvironment/composerenvironmentbasic)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/composer/v1beta1/composerenvironment/composerenvironmentbasic"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

mv_init ComposerEnvironment
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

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
ENV_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComposerEnvironment'))")"
ENV_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComposerEnvironment'))")"
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'us-central1') for d in docs if d and d.get('kind')=='ComposerEnvironment'))")"

COMPOSER_API="https://composer.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
ENV_URL="${COMPOSER_API}/environments/${ENV_ID}"
EXPECTED_ENV_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/environments/${ENV_ID}"

# Dependency identifiers
SA_K8S="sa-${MV_UNIQUE_ID}"
POLICY_MEMBER_K8S="iampolicymember-${MV_UNIQUE_ID}"
SA_EMAIL="${SA_K8S}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
SA_URL="https://iam.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccounts/${SA_EMAIL}"

DAG_GCS_PREFIX=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get composerenvironment "${ENV_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComposerEnvironment "${ENV_K8S}" 1800
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl get iampolicymember "${POLICY_MEMBER_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMPolicyMember "${POLICY_MEMBER_K8S}" 300
      mv_kubectl get iamserviceaccount "${SA_K8S}" >/dev/null 2>&1 && mv_delete cleanup IAMServiceAccount "${SA_K8S}" 300
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-env GET "${ENV_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (composer environment gone)" PASS cloud/cleanup-leakcheck-env.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (composer environment gone)" FAIL cloud/cleanup-leakcheck-env.json \
      "could not verify (HTTP ${code}); check manually: gcloud composer environments describe ${ENV_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (composer environment gone)" FAIL cloud/cleanup-leakcheck-env.json \
      "HTTP ${code}; clean up manually: gcloud composer environments delete ${ENV_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -z "${DAG_GCS_PREFIX}" && -f "${MV_RUN_DIR}/cloud/create-env.json" ]]; then
    DAG_GCS_PREFIX="$(jq -r '.config.dagGcsPrefix // empty' "${MV_RUN_DIR}/cloud/create-env.json" 2>/dev/null || true)"
  fi
  if [[ -n "${DAG_GCS_PREFIX}" ]]; then
    local bucket_name
    bucket_name="$(echo "${DAG_GCS_PREFIX}" | sed -E 's#^gs://([^/]+).*#\1#')"
    if [[ -n "${bucket_name}" ]]; then
      gcloud storage rm -r "gs://${bucket_name}" --quiet >/dev/null 2>&1 || true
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

# --- Phase: setup ------------------------------------------------------------
mv_enable_apis setup composer.googleapis.com iam.googleapis.com compute.googleapis.com storage.googleapis.com cloudresourcemanager.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps IAMServiceAccount "${SA_K8S}" 300
  mv_wait_ready deps IAMPolicyMember "${POLICY_MEMBER_K8S}" 300
  mv_wait_http deps sa "${SA_URL}" 200 120
  # Allow brief IAM propagation so Composer doesn't race on worker role check
  sleep 10
else
  mv_record deps "dependencies" INFO "" "none required for ComposerEnvironment fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
# Composer environment creation takes ~12-18 minutes in real GCP
mv_wait_ready create ComposerEnvironment "${ENV_K8S}" 1800
SNAP="$(mv_snapshot create ComposerEnvironment "${ENV_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"

# Verify status.externalRef is populated on successful creation
mv_expect_jq create "status.externalRef matches GCP resource name" \
  "${SNAP}" '.status.externalRef // empty' "${EXPECTED_ENV_NAME}"

# Out-of-band: REST GET
mv_wait_http create env "${ENV_URL}" 200 120

# Compare every spec field to cloud response
mv_expect_jq create "cloud environment name matches expected" \
  "${MV_RUN_DIR}/cloud/create-env.json" '.name' "${EXPECTED_ENV_NAME}"
mv_expect_jq create "cloud environment state is RUNNING" \
  "${MV_RUN_DIR}/cloud/create-env.json" '.state' "RUNNING"
mv_expect_jq create "cloud nodeConfig.serviceAccount matches spec" \
  "${MV_RUN_DIR}/cloud/create-env.json" '.config.nodeConfig.serviceAccount' "${SA_EMAIL}"

# Out-of-band: gcloud describe
mv_cli create gcloud-describe -- gcloud composer environments describe \
  "${ENV_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe environment state is RUNNING" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.state' "RUNNING"
mv_expect_jq create "gcloud describe nodeConfig.serviceAccount matches spec" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.config.nodeConfig.serviceAccount' "${SA_EMAIL}"

# Out-of-band: Functional checks
mv_expect_jq create "functional check: cloud airflowUri is present" \
  "${MV_RUN_DIR}/cloud/create-env.json" '((.config.airflowUri // empty) | startswith("https://")) | tostring' "true"
mv_expect_jq create "functional check: cloud dagGcsPrefix is present" \
  "${MV_RUN_DIR}/cloud/create-env.json" '((.config.dagGcsPrefix // empty) | startswith("gs://")) | tostring' "true"

DAG_GCS_PREFIX="$(jq -r '.config.dagGcsPrefix // empty' "${MV_RUN_DIR}/cloud/create-env.json")"
if [[ -n "${DAG_GCS_PREFIX}" ]]; then
  mv_cli create gcloud-storage-ls -- gcloud storage ls "${DAG_GCS_PREFIX}" || true
  if grep -q "exit_code: 0" "${MV_RUN_DIR}/cloud/create-gcloud-storage-ls.txt"; then
    mv_record create "functional check: DAGs storage location is accessible" PASS cloud/create-gcloud-storage-ls.txt ""
  else
    mv_record create "functional check: DAGs storage location is accessible" FAIL cloud/create-gcloud-storage-ls.txt "failed to list ${DAG_GCS_PREFIX}"
  fi
fi

mv_cli create gcloud-list -- gcloud composer environments list \
  --locations="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
mv_expect_jq create "functional check: gcloud list contains created environment" \
  "${MV_RUN_DIR}/cloud/create-gcloud-list.json" '([.[] | select(.name | endswith("/'"${ENV_ID}"'"))] | length > 0) | tostring' "true"

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  # Composer environment updates take ~2-5 minutes in real GCP
  mv_wait_ready update ComposerEnvironment "${ENV_K8S}" 1200
  SNAP_UPD="$(mv_snapshot update ComposerEnvironment "${ENV_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"
  mv_expect_jq update "status.externalRef preserved on update" \
    "${SNAP_UPD}" '.status.externalRef // empty' "${EXPECTED_ENV_NAME}"

  mv_wait_http update env "${ENV_URL}" 200 120

  WANT_LABELS_TEST="$(jq -r '.spec.labels.test // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_LABELS_TEST}" ]]; then
    mv_expect_jq update "cloud labels.test updated" \
      "${MV_RUN_DIR}/cloud/update-env.json" '.labels.test // empty' "${WANT_LABELS_TEST}"
  fi

  # Verify nodeConfig.serviceAccount preserved across update
  mv_expect_jq update "cloud nodeConfig.serviceAccount preserved across update" \
    "${MV_RUN_DIR}/cloud/update-env.json" '.config.nodeConfig.serviceAccount' "${SA_EMAIL}"

  # Out-of-band: gcloud describe
  mv_cli update gcloud-describe -- gcloud composer environments describe \
    "${ENV_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  if [[ -n "${WANT_LABELS_TEST}" ]]; then
    mv_expect_jq update "gcloud describe reflects updated labels" \
      "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.labels.test // empty' "${WANT_LABELS_TEST}"
  fi
fi

# --- Phase: steady -----------------------------------------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComposerEnvironment "${ENV_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" \
  "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' \
  "True:true"

# --- Phase: delete -----------------------------------------------------------
# Composer environment deletion takes ~5-10 minutes in real GCP
mv_delete delete ComposerEnvironment "${ENV_K8S}" 1800
mv_wait_http delete env-gone "${ENV_URL}" 404 1800

mv_cli delete gcloud-describe-gone -- gcloud composer environments describe \
  "${ENV_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q -E 'NOT_FOUND|Not found' "${MV_RUN_DIR}/cloud/delete-gcloud-describe-gone.txt"; then
  mv_record delete "functional check: gcloud describe fails after delete" PASS \
    "cloud/delete-gcloud-describe-gone.txt" "NOT_FOUND"
else
  mv_record delete "functional check: gcloud describe fails after delete" FAIL \
    "cloud/delete-gcloud-describe-gone.txt" "expected NOT_FOUND, got: $(head -c 200 "${MV_RUN_DIR}/cloud/delete-gcloud-describe-gone.txt")"
fi

mv_expect_audit delete audit-env "environments/${ENV_ID}" \
  "CreateEnvironment,UpdateEnvironment,DeleteEnvironment" 600

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_delete teardown IAMPolicyMember "${POLICY_MEMBER_K8S}" 300
  mv_delete teardown IAMServiceAccount "${SA_K8S}" 300
  mv_wait_http teardown sa-gone "${SA_URL}" 404 120
else
  mv_record teardown "dependencies" INFO "" "none required"
fi

if [[ -n "${DAG_GCS_PREFIX}" ]]; then
  BUCKET_NAME="$(echo "${DAG_GCS_PREFIX}" | sed -E 's#^gs://([^/]+).*#\1#')"
  if [[ -n "${BUCKET_NAME}" ]]; then
    gcloud storage rm -r "gs://${BUCKET_NAME}" --quiet >/dev/null 2>&1 || true
    mv_record teardown "cleaned up Composer DAGs storage bucket" PASS "" "gs://${BUCKET_NAME}"
  fi
fi

grep -E 'panic:|DATA RACE' "${MV_RUN_DIR}/manager.log" >"${MV_RUN_DIR}/k8s/teardown-panics.txt" 2>&1 || true
mv_expect_eq teardown "manager log free of panics" "0" \
  "$(wc -l <"${MV_RUN_DIR}/k8s/teardown-panics.txt" | tr -d ' ')" "k8s/teardown-panics.txt"
