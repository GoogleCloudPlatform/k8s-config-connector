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

# Human-style validation of the BigQueryDataTransferConfig controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/bigquerydatatransferconfig/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/bigquerydatatransfer/v1beta1/bigquerydatatransferconfig/bigquerydatatransferconfig-scheduledquery)
#   FUNCTIONAL=1     run functional checks (bq/REST list runs)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/bigquerydatatransfer/v1beta1/bigquerydatatransferconfig/bigquerydatatransferconfig-scheduledquery"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"

FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BigQueryDataTransferConfig
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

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
CONFIG_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location', 'us-central1'))")"

SA_K8S=""
if [[ -n "${DEPS}" ]]; then
  SA_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print(next((d['metadata']['name'] for d in docs if d and d.get('kind') == 'IAMServiceAccount'), ''))" 2>/dev/null || true)"
fi

CONFIG_BASE="https://bigquerydatatransfer.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs"
CONFIG_ID=""
CONFIG_URL=""

SA_URL=""
SA_EMAIL=""
if [[ -n "${SA_K8S}" ]]; then
  SA_EMAIL="${SA_K8S}@${GCP_PROJECT_ID}.iam.gserviceaccount.com"
  SA_URL="https://iam.googleapis.com/v1/projects/${GCP_PROJECT_ID}/serviceAccounts/${SA_EMAIL}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get bigquerydatatransferconfig "${CONFIG_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup BigQueryDataTransferConfig "${CONFIG_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      # Delete dependencies in reverse order
      while IFS=$'\t' read -r dep_kind dep_name; do
        if [[ -n "${dep_kind}" && -n "${dep_name}" ]]; then
          mv_kubectl get "${dep_kind}" "${dep_name}" >/dev/null 2>&1 && mv_delete cleanup "${dep_kind}" "${dep_name}" 300 || true
        fi
      done < <(python3 -c "
import sys, yaml
with open('${DEPS}') as f:
    docs = list(yaml.safe_load_all(f))
for doc in reversed(docs):
    if doc and 'kind' in doc and 'metadata' in doc and 'name' in doc['metadata']:
        print(f\"{doc['kind']}\t{doc['metadata']['name']}\")
" 2>/dev/null || true)
    fi
  fi

  # Leak check transfer config
  if [[ -n "${CONFIG_URL}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-config GET "${CONFIG_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (transferConfig gone)" PASS cloud/cleanup-leakcheck-config.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (transferConfig gone)" FAIL cloud/cleanup-leakcheck-config.json \
        "could not verify (HTTP ${code}); check manually: bq show --transfer_config projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}"
    else
      mv_record cleanup "no leaked GCP resources (transferConfig gone)" FAIL cloud/cleanup-leakcheck-config.json \
        "HTTP ${code}; clean up manually: bq rm -f --transfer_config projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}"
    fi
  fi

  # Leak check IAM service account
  if [[ -n "${SA_URL}" ]]; then
    local sa_code
    sa_code="$(mv_rest cleanup leakcheck-sa GET "${SA_URL}")"
    if [[ "${sa_code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (serviceAccount gone)" PASS cloud/cleanup-leakcheck-sa.json "HTTP 404"
    elif [[ "${sa_code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (serviceAccount gone)" FAIL cloud/cleanup-leakcheck-sa.json \
        "could not verify (HTTP ${sa_code}); check manually: gcloud iam service-accounts describe ${SA_EMAIL}"
    else
      mv_record cleanup "no leaked GCP resources (serviceAccount gone)" FAIL cloud/cleanup-leakcheck-sa.json \
        "HTTP ${sa_code}; clean up manually: gcloud iam service-accounts delete ${SA_EMAIL} --quiet"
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
mv_enable_apis setup bigquerydatatransfer.googleapis.com iam.googleapis.com bigquery.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  if [[ -n "${SA_K8S}" ]]; then
    mv_wait_ready deps IAMServiceAccount "${SA_K8S}" 300
    mv_wait_http deps sa "${SA_URL}" 200
    mv_cli deps gcloud-describe-sa -- gcloud iam service-accounts describe "${SA_EMAIL}" --project="${GCP_PROJECT_ID}" --format=json
  fi
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BigQueryDataTransferConfig "${CONFIG_K8S}" 300
SNAP="$(mv_snapshot create BigQueryDataTransferConfig "${CONFIG_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

if [[ -n "${STATUS_REF}" ]]; then
  mv_record create "status.externalRef is populated on create" PASS "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF}"
else
  mv_record create "status.externalRef is populated on create" FAIL "${SNAP#"${MV_RUN_DIR}"/}" "empty status.externalRef"
fi

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_DATA_SOURCE_ID="$(jq -r '.spec.dataSourceID // empty' "${SNAP}")"
WANT_SCHEDULE="$(jq -r '.spec.schedule // empty' "${SNAP}")"
WANT_DEST_TABLE="$(jq -r '.spec.params.destination_table_name_template // empty' "${SNAP}")"
WANT_WRITE_DISP="$(jq -r '.spec.params.write_disposition // empty' "${SNAP}")"
WANT_QUERY="$(jq -r '.spec.params.query // empty' "${SNAP}")"

# Find transferConfig out-of-band via ListTransferConfigs
mv_rest create list-configs GET "${CONFIG_BASE}"
CLOUD_NAME="$(jq -r --arg dn "${WANT_DISPLAY_NAME}" '.transferConfigs[]? | select(.displayName == $dn) | .name' "${MV_RUN_DIR}/cloud/create-list-configs.json" | head -1)"
if [[ -n "${CLOUD_NAME}" ]]; then
  CONFIG_ID="${CLOUD_NAME##*/}"
  mv_record create "ListTransferConfigs found config by displayName" PASS cloud/create-list-configs.json "${CLOUD_NAME}"
else
  if [[ -n "${STATUS_REF}" ]]; then
    CONFIG_ID="${STATUS_REF##*/}"
  fi
  mv_record create "ListTransferConfigs found config by displayName" FAIL cloud/create-list-configs.json "displayName ${WANT_DISPLAY_NAME} not found in list"
fi

[[ -n "${CONFIG_ID}" ]] || mv_die "could not determine transferConfig ID"
CONFIG_URL="${CONFIG_BASE}/${CONFIG_ID}"

EXPECTED_EXTERNAL_REF="//bigquerydatatransfer.googleapis.com/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}"
mv_expect_eq create "status.externalRef matches canonical format" "${EXPECTED_EXTERNAL_REF}" "${STATUS_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

# Verify GET on resource URL directly
mv_wait_http create config "${CONFIG_URL}" 200

# Compare every spec field against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi
if [[ -n "${WANT_DATA_SOURCE_ID}" ]]; then
  mv_expect_jq create "cloud dataSourceId matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.dataSourceId' "${WANT_DATA_SOURCE_ID}"
fi
if [[ -n "${WANT_SCHEDULE}" ]]; then
  mv_expect_jq create "cloud schedule matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.schedule' "${WANT_SCHEDULE}"
fi
if [[ -n "${WANT_DEST_TABLE}" ]]; then
  mv_expect_jq create "cloud params.destination_table_name_template matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.params.destination_table_name_template' "${WANT_DEST_TABLE}"
fi
if [[ -n "${WANT_WRITE_DISP}" ]]; then
  mv_expect_jq create "cloud params.write_disposition matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.params.write_disposition' "${WANT_WRITE_DISP}"
fi
if [[ -n "${WANT_QUERY}" ]]; then
  mv_expect_jq create "cloud params.query matches spec" "${MV_RUN_DIR}/cloud/create-config.json" '.params.query' "${WANT_QUERY}"
fi

# Out-of-band CLI describe
mv_cli create bq-show-config -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson --transfer_config "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}"
if grep -q "${CONFIG_ID}" "${MV_RUN_DIR}/cloud/create-bq-show-config.txt"; then
  mv_record create "bq show lists the transfer config" PASS cloud/create-bq-show-config.txt "found ${CONFIG_ID}"
else
  mv_record create "bq show lists the transfer config" FAIL cloud/create-bq-show-config.txt "not found in bq show output"
fi

# Functional check: query transfer runs out of band
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create bq-ls-runs -- bq --project_id="${GCP_PROJECT_ID}" ls --format=prettyjson --transfer_run "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}"
  RUNS_CODE="$(mv_rest create list-runs GET "${CONFIG_URL}/runs")"
  mv_expect_http create "REST list runs for transferConfig returns 200" 200 "${RUNS_CODE}" "cloud/create-list-runs.json"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BigQueryDataTransferConfig "${CONFIG_K8S}" 300
  SNAP_UPD="$(mv_snapshot update BigQueryDataTransferConfig "${CONFIG_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  STATUS_REF_UPD="$(jq -r '.status.externalRef // empty' "${SNAP_UPD}")"
  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "${STATUS_REF_UPD:-<none>}"
  mv_expect_eq update "status.externalRef is populated and preserved on update" "${STATUS_REF}" "${STATUS_REF_UPD}" "${SNAP_UPD#"${MV_RUN_DIR}"/}"

  WANT_UPD_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP_UPD}")"
  WANT_UPD_SCHEDULE="$(jq -r '.spec.schedule // empty' "${SNAP_UPD}")"
  WANT_UPD_DEST_TABLE="$(jq -r '.spec.params.destination_table_name_template // empty' "${SNAP_UPD}")"
  WANT_UPD_WRITE_DISP="$(jq -r '.spec.params.write_disposition // empty' "${SNAP_UPD}")"
  WANT_UPD_QUERY="$(jq -r '.spec.params.query // empty' "${SNAP_UPD}")"

  mv_wait_http update config "${CONFIG_URL}" 200

  if [[ -n "${WANT_UPD_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated" "${MV_RUN_DIR}/cloud/update-config.json" '.displayName' "${WANT_UPD_DISPLAY_NAME}"
  fi
  if [[ -n "${WANT_UPD_SCHEDULE}" ]]; then
    mv_expect_jq update "cloud schedule updated" "${MV_RUN_DIR}/cloud/update-config.json" '.schedule' "${WANT_UPD_SCHEDULE}"
  fi
  if [[ -n "${WANT_UPD_DEST_TABLE}" ]]; then
    mv_expect_jq update "cloud params.destination_table_name_template updated" "${MV_RUN_DIR}/cloud/update-config.json" '.params.destination_table_name_template' "${WANT_UPD_DEST_TABLE}"
  fi
  if [[ -n "${WANT_UPD_WRITE_DISP}" ]]; then
    mv_expect_jq update "cloud params.write_disposition updated" "${MV_RUN_DIR}/cloud/update-config.json" '.params.write_disposition' "${WANT_UPD_WRITE_DISP}"
  fi
  if [[ -n "${WANT_UPD_QUERY}" ]]; then
    mv_expect_jq update "cloud params.query updated" "${MV_RUN_DIR}/cloud/update-config.json" '.params.query' "${WANT_UPD_QUERY}"
  fi

  mv_cli update bq-show-config -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson --transfer_config "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady BigQueryDataTransferConfig "${CONFIG_K8S}")"
STATUS_REF_STEADY="$(jq -r '.status.externalRef // empty' "${SNAP_STEADY}")"
mv_expect_eq steady "status.externalRef is preserved in steady state" "${STATUS_REF}" "${STATUS_REF_STEADY}" "${SNAP_STEADY#"${MV_RUN_DIR}"/}"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BigQueryDataTransferConfig "${CONFIG_K8S}" 300
mv_wait_http delete config-gone "${CONFIG_URL}" 404

if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="CreateTransferConfig,UpdateTransferConfig,DeleteTransferConfig"
else
  EXPECTED_AUDIT="CreateTransferConfig,DeleteTransferConfig"
fi
AUDIT_SUBSTR="transferConfigs/${CONFIG_ID}\" OR protoPayload.response.name:\"transferConfigs/${CONFIG_ID}"
mv_expect_audit delete audit-config "${AUDIT_SUBSTR}" "${EXPECTED_AUDIT}"

mv_cli delete bq-show-gone -- bq --project_id="${GCP_PROJECT_ID}" show --format=prettyjson --transfer_config "projects/${GCP_PROJECT_ID}/locations/${LOCATION}/transferConfigs/${CONFIG_ID}" || true
if grep -q -i 'not found' "${MV_RUN_DIR}/cloud/delete-bq-show-gone.txt"; then
  mv_record delete "bq show confirms transferConfig is gone" PASS cloud/delete-bq-show-gone.txt ""
else
  mv_record delete "bq show confirms transferConfig is gone" FAIL cloud/delete-bq-show-gone.txt "expected not found"
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${DEPS}" ]]; then
  if [[ -n "${SA_K8S}" ]]; then
    mv_delete teardown IAMServiceAccount "${SA_K8S}" 300
    mv_wait_http teardown sa-gone "${SA_URL}" 404
  fi
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
