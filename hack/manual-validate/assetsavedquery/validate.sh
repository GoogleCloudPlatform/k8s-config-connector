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

# Human-style validation of the AssetSavedQuery controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/assetsavedquery/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/asset/v1beta1/assetsavedquery/assetsavedquery-full)
#   FUNCTIONAL=1     run functional check (gcloud asset analyze-iam-policy with --saved-analysis-query)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/asset/v1beta1/assetsavedquery/assetsavedquery-full"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AssetSavedQuery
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

QUERY_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
QUERY_RES_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
QUERY_RES_ID="${QUERY_RES_ID%\"}"
QUERY_RES_ID="${QUERY_RES_ID#\"}"
QUERY_ID="${QUERY_RES_ID:-${QUERY_K8S}}"

PROJECT_NUMBER="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(projectNumber)')"

ASSET_API="https://cloudasset.googleapis.com/v1"
QUERY_URL_PROJECT_NUMBER="${ASSET_API}/projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}"

mv_strip_cli_json() {
  local src="$1" dst="$2" rc="${3:-0}"
  if [[ "${rc}" -ne 0 ]]; then
    echo "{}" >"${dst}"
    return
  fi
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get assetsavedquery "${QUERY_K8S}" >/dev/null 2>&1 && mv_delete cleanup AssetSavedQuery "${QUERY_K8S}" 60 || true
    if [[ -n "${DEPS:-}" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-savedquery GET "${QUERY_URL_PROJECT_NUMBER}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (savedQuery gone)" PASS cloud/cleanup-leakcheck-savedquery.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (savedQuery gone)" FAIL cloud/cleanup-leakcheck-savedquery.json \
      "could not verify (HTTP ${code}); check manually: gcloud asset saved-queries describe ${QUERY_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (savedQuery gone)" FAIL cloud/cleanup-leakcheck-savedquery.json \
      "HTTP ${code}; clean up manually: gcloud asset saved-queries delete ${QUERY_ID} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup cloudasset.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AssetSavedQuery "${QUERY_K8S}" 90 || true
SNAP="$(mv_snapshot create AssetSavedQuery "${QUERY_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${EXT_REF:-<none>}"

WANT_EXT_REF="projects/${GCP_PROJECT_ID}/savedQueries/${QUERY_ID}"
mv_expect_eq create "status.externalRef preserves user project ID" "${WANT_EXT_REF}" "${EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_SCOPE="$(jq -r '.spec.content.iamPolicyAnalysisQuery.scope // empty' "${SNAP}")"
WANT_RESOURCE="$(jq -r '.spec.content.iamPolicyAnalysisQuery.resourceSelector.fullResourceName // empty' "${SNAP}")"
WANT_IDENTITY="$(jq -r '.spec.content.iamPolicyAnalysisQuery.identitySelector.identity // empty' "${SNAP}")"
WANT_ROLES="$(jq -r '[.spec.content.iamPolicyAnalysisQuery.accessSelector.roles[]?] | sort | join(",")' "${SNAP}")"
WANT_PERMS="$(jq -r '[.spec.content.iamPolicyAnalysisQuery.accessSelector.permissions[]?] | sort | join(",")' "${SNAP}")"
WANT_LABELS="$(jq -r '(.spec.labels // {}) | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"

mv_wait_http create savedquery "${QUERY_URL_PROJECT_NUMBER}" 200 || true
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-savedquery.json"

# GCP returns the canonical resource name with project number
mv_expect_jq create "cloud savedQuery name matches canonical project number format" "${CLOUD_JSON}" '.name // empty' "projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}"

if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CLOUD_JSON}" '.description // empty' "${WANT_DESC}"
fi
if [[ -n "${WANT_SCOPE}" ]]; then
  mv_expect_jq create "cloud scope matches spec" "${CLOUD_JSON}" '.content.iamPolicyAnalysisQuery.scope // empty' "${WANT_SCOPE}"
fi
if [[ -n "${WANT_RESOURCE}" ]]; then
  mv_expect_jq create "cloud resourceSelector matches spec" "${CLOUD_JSON}" '.content.iamPolicyAnalysisQuery.resourceSelector.fullResourceName // empty' "${WANT_RESOURCE}"
fi
if [[ -n "${WANT_IDENTITY}" ]]; then
  mv_expect_jq create "cloud identitySelector matches spec" "${CLOUD_JSON}" '.content.iamPolicyAnalysisQuery.identitySelector.identity // empty' "${WANT_IDENTITY}"
fi
if [[ -n "${WANT_ROLES}" ]]; then
  GOT_ROLES="$(jq -r '[.content.iamPolicyAnalysisQuery.accessSelector.roles[]?] | sort | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud accessSelector roles match spec" "${WANT_ROLES}" "${GOT_ROLES}" "${CLOUD_JSON#"${MV_RUN_DIR}"/}"
fi
if [[ -n "${WANT_PERMS}" ]]; then
  GOT_PERMS="$(jq -r '[.content.iamPolicyAnalysisQuery.accessSelector.permissions[]?] | sort | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud accessSelector permissions match spec" "${WANT_PERMS}" "${GOT_PERMS}" "${CLOUD_JSON#"${MV_RUN_DIR}"/}"
fi
if [[ -n "${WANT_LABELS}" ]]; then
  GOT_LABELS="$(jq -r '(.labels // {}) | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${CLOUD_JSON}")"
  mv_expect_eq create "cloud labels match spec" "${WANT_LABELS}" "${GOT_LABELS}" "${CLOUD_JSON#"${MV_RUN_DIR}"/}"
fi

# Compare options fields if present
for opt in expandGroups expandRoles expandResources outputGroupEdges outputResourceEdges analyzeServiceAccountImpersonation; do
  want_opt="$(jq -r ".spec.content.iamPolicyAnalysisQuery.options.${opt} // empty" "${SNAP}")"
  if [[ -n "${want_opt}" ]]; then
    mv_expect_jq create "cloud options.${opt} matches spec" "${CLOUD_JSON}" "(.content.iamPolicyAnalysisQuery.options.${opt} // false) | tostring" "${want_opt}"
  fi
done

# gcloud describe check
gcloud_desc_rc=0
mv_cli create gcloud-describe -- gcloud asset saved-queries describe "${QUERY_ID}" --project="${GCP_PROJECT_ID}" --format=json || gcloud_desc_rc=$?
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" "${gcloud_desc_rc}"
mv_expect_jq create "gcloud describe name matches canonical name" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name // empty' "projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}"

# gcloud list check
gcloud_list_rc=0
mv_cli create gcloud-list -- gcloud asset saved-queries list --project="${GCP_PROJECT_ID}" --format=json || gcloud_list_rc=$?
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json" "${gcloud_list_rc}"
if jq -e --arg name "projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}" '(.savedQueries // []) | map(select(.name == $name)) | length > 0' \
  "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
  mv_record create "gcloud list includes created savedQuery" PASS cloud/create-gcloud-list.json "found ${QUERY_ID} in list"
else
  mv_record create "gcloud list includes created savedQuery" FAIL cloud/create-gcloud-list.json "savedQuery ${QUERY_ID} not found in list"
fi

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Functional check: analyze IAM policy referencing the saved analysis query
  gcloud_ana_rc=0
  mv_cli create gcloud-analyze -- gcloud asset analyze-iam-policy --project="${GCP_PROJECT_ID}" \
    --saved-analysis-query="projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}" --format=json --show-response || gcloud_ana_rc=$?
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-analyze.txt" "${MV_RUN_DIR}/cloud/create-gcloud-analyze.json" "${gcloud_ana_rc}"
  if jq -e '.mainAnalysis.analysisQuery != null' "${MV_RUN_DIR}/cloud/create-gcloud-analyze.json" >/dev/null 2>&1; then
    mv_record create "gcloud analyze-iam-policy succeeds with saved query" PASS cloud/create-gcloud-analyze.json "analysisQuery returned in response"
  else
    mv_record create "gcloud analyze-iam-policy succeeds with saved query" FAIL cloud/create-gcloud-analyze.json "analysisQuery missing or failed"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AssetSavedQuery "${QUERY_K8S}" 90 || true
  SNAP="$(mv_snapshot update AssetSavedQuery "${QUERY_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

  UPD_EXT_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
  mv_expect_eq update "status.externalRef preserves user project ID after update" "${WANT_EXT_REF}" "${UPD_EXT_REF}" "${SNAP#"${MV_RUN_DIR}"/}"

  WANT_UPD_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_UPD_LABELS="$(jq -r '(.spec.labels // {}) | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${SNAP}")"

  mv_wait_http update savedquery "${QUERY_URL_PROJECT_NUMBER}" 200 || true
  CLOUD_JSON="${MV_RUN_DIR}/cloud/update-savedquery.json"

  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${CLOUD_JSON}" '.description // empty' "${WANT_UPD_DESC}"
  fi
  if [[ -n "${WANT_UPD_LABELS}" ]]; then
    GOT_UPD_LABELS="$(jq -r '(.labels // {}) | to_entries | sort_by(.key) | map("\(.key)=\(.value)") | join(",")' "${CLOUD_JSON}")"
    mv_expect_eq update "cloud labels updated to new spec" "${WANT_UPD_LABELS}" "${GOT_UPD_LABELS}" "${CLOUD_JSON#"${MV_RUN_DIR}"/}"
  fi

  gcloud_upd_desc_rc=0
  mv_cli update gcloud-describe -- gcloud asset saved-queries describe "${QUERY_ID}" --project="${GCP_PROJECT_ID}" --format=json || gcloud_upd_desc_rc=$?
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" "${gcloud_upd_desc_rc}"
  if [[ -n "${WANT_UPD_DESC}" ]]; then
    mv_expect_jq update "gcloud describe description matches updated spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.description // empty' "${WANT_UPD_DESC}"
  fi

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    gcloud_upd_ana_rc=0
    mv_cli update gcloud-analyze -- gcloud asset analyze-iam-policy --project="${GCP_PROJECT_ID}" \
      --saved-analysis-query="projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}" --format=json --show-response || gcloud_upd_ana_rc=$?
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-analyze.txt" "${MV_RUN_DIR}/cloud/update-gcloud-analyze.json" "${gcloud_upd_ana_rc}"
    if jq -e '.mainAnalysis.analysisQuery != null' "${MV_RUN_DIR}/cloud/update-gcloud-analyze.json" >/dev/null 2>&1; then
      mv_record update "gcloud analyze-iam-policy succeeds with updated saved query" PASS cloud/update-gcloud-analyze.json "analysisQuery returned in response"
    else
      mv_record update "gcloud analyze-iam-policy succeeds with updated saved query" FAIL cloud/update-gcloud-analyze.json "analysisQuery missing or failed"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 10
SNAP="$(mv_snapshot steady AssetSavedQuery "${QUERY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status // "False") + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AssetSavedQuery "${QUERY_K8S}" 60 || true
mv_wait_http delete savedquery-gone "${QUERY_URL_PROJECT_NUMBER}" 404 || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # Verify gcloud describe fails with 404 (exit code 1)
  if gcloud asset saved-queries describe "${QUERY_ID}" --project="${GCP_PROJECT_ID}" >/dev/null 2>&1; then
    mv_record delete "gcloud describe fails for deleted savedQuery" FAIL cloud/delete-gcloud-describe.json "savedQuery unexpectedly still describes successfully"
  else
    mv_record delete "gcloud describe fails for deleted savedQuery" PASS cloud/delete-gcloud-describe.json "gcloud describe returned not found error"
  fi

  # Verify analyze-iam-policy referencing deleted saved query fails
  if gcloud asset analyze-iam-policy --project="${GCP_PROJECT_ID}" \
    --saved-analysis-query="projects/${PROJECT_NUMBER}/savedQueries/${QUERY_ID}" >/dev/null 2>&1; then
    mv_record delete "analyze-iam-policy fails for deleted savedQuery" FAIL cloud/delete-gcloud-analyze.json "analyze-iam-policy unexpectedly succeeded with deleted saved query"
  else
    mv_record delete "analyze-iam-policy fails for deleted savedQuery" PASS cloud/delete-gcloud-analyze.json "analyze-iam-policy failed with deleted saved query as expected"
  fi
fi

# Audit log check: verify admin-activity audit-log methods
EXPECTED_AUDIT="CreateSavedQuery,DeleteSavedQuery"
if [[ -n "${UPDATE:-}" ]]; then
  EXPECTED_AUDIT="CreateSavedQuery,UpdateSavedQuery,DeleteSavedQuery"
fi
mv_expect_audit delete audit-savedquery "savedQueries/${QUERY_ID}" "${EXPECTED_AUDIT}" 60 || true

# --- Phase: dependency teardown ----------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
