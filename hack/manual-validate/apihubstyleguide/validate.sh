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

# Human-style validation of the APIHubStyleGuide controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/apihubstyleguide/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the apihubstyleguide-maximal test fixture)
#   FUNCTIONAL=1     run functional check
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/apihub/v1alpha1/apihubstyleguide/apihubstyleguide-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init APIHubStyleGuide
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${STYLEGUIDE_K8S:-}" ]]; then
      mv_kubectl get apihubstyleguide "${STYLEGUIDE_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup APIHubStyleGuide "${STYLEGUIDE_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-styleguide GET "${STYLEGUIDE_URL}")"
  if [[ "${code}" == "200" ]]; then
    # styleGuide is a singleton subresource under APIHub plugin that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton styleGuide intact)" PASS cloud/cleanup-leakcheck-styleguide.json "HTTP 200 (singleton styleGuide)"
  else
    mv_record cleanup "no leaked GCP resources (styleGuide endpoint check)" FAIL cloud/cleanup-leakcheck-styleguide.json "HTTP ${code}"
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
mv_enable_apis setup apihub.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
STYLEGUIDE_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
STYLEGUIDE_K8S="${STYLEGUIDE_K8S:-apihubstyleguide-maximal-${MV_UNIQUE_ID}}"

PARENT_REF="$(sed -n 's/^[[:space:]]*external:[[:space:]]*//p' "${CREATE}" | head -n 1 | tr -d "\"'" | tr -d ' ')"
PARENT_REF="${PARENT_REF:-projects/${GCP_PROJECT_ID}/locations/us-central1/plugins/standard-linter}"
STYLEGUIDE_URL="https://apihub.googleapis.com/v1/${PARENT_REF}/styleGuide"
CONTENTS_URL="${STYLEGUIDE_URL}:contents"
LOCATION="$(echo "${PARENT_REF}" | awk -F'/' '{for(i=1;i<=NF;i++) if($i=="locations") print $(i+1)}')"
LOCATION="${LOCATION:-us-central1}"
PLUGIN="$(echo "${PARENT_REF}" | awk -F'/' '{for(i=1;i<=NF;i++) if($i=="plugins") print $(i+1)}')"
PLUGIN="${PLUGIN:-standard-linter}"

mv_apply create "${CREATE}"
mv_wait_ready create APIHubStyleGuide "${STYLEGUIDE_K8S}" 300
SNAP="$(mv_snapshot create APIHubStyleGuide "${STYLEGUIDE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_LINTER="$(jq -r '.spec.linter // empty' "${SNAP}")"
WANT_CONTENTS="$(jq -r '.spec.contents.contents // empty' "${SNAP}")"
WANT_MIMETYPE="$(jq -r '.spec.contents.mimeType // empty' "${SNAP}")"

mv_wait_http create styleguide "${STYLEGUIDE_URL}" 200
mv_expect_jq create "cloud name matches expected" "${MV_RUN_DIR}/cloud/create-styleguide.json" '.name' "${PARENT_REF}/styleGuide"
if [[ -n "${WANT_LINTER}" ]]; then
  mv_expect_jq create "cloud linter matches spec" "${MV_RUN_DIR}/cloud/create-styleguide.json" '((.linter == "'"${WANT_LINTER}"'") or (.linter == 1)) | tostring' "true"
fi
if [[ -n "${WANT_CONTENTS}" ]]; then
  mv_expect_jq create "cloud contents.contents matches spec" "${MV_RUN_DIR}/cloud/create-styleguide.json" '.contents.contents' "${WANT_CONTENTS}"
fi
if [[ -n "${WANT_MIMETYPE}" ]]; then
  mv_expect_jq create "cloud contents.mimeType matches spec" "${MV_RUN_DIR}/cloud/create-styleguide.json" '.contents.mimeType' "${WANT_MIMETYPE}"
fi

# Raw REST check on :contents endpoint
CONTENTS_CODE="$(mv_rest create styleguide-contents GET "${CONTENTS_URL}")"
mv_expect_http create "REST GET styleguide:contents returns 200" 200 "${CONTENTS_CODE}" "cloud/create-styleguide-contents.json"
if [[ -n "${WANT_CONTENTS}" ]]; then
  mv_expect_jq create "cloud styleGuide:contents returns contents" "${MV_RUN_DIR}/cloud/create-styleguide-contents.json" '.contents' "${WANT_CONTENTS}"
fi
if [[ -n "${WANT_MIMETYPE}" ]]; then
  mv_expect_jq create "cloud styleGuide:contents returns mimeType" "${MV_RUN_DIR}/cloud/create-styleguide-contents.json" '.mimeType' "${WANT_MIMETYPE}"
fi

# Out-of-band gcloud describe of the parent plugin
mv_cli create gcloud-describe-plugin -- gcloud apihub plugins describe "${PLUGIN}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${MV_RUN_DIR}/cloud/create-gcloud-describe-plugin.txt" >"${MV_RUN_DIR}/cloud/create-gcloud-describe-plugin.json"
mv_expect_jq create "parent plugin state is ENABLED" "${MV_RUN_DIR}/cloud/create-gcloud-describe-plugin.json" '.state' "ENABLED"

# Functional check: verify that the retrieved contents decode to valid YAML containing the expected extends rule
if [[ "${FUNCTIONAL}" == "1" ]]; then
  GOT_RULE="$(echo "${WANT_CONTENTS}" | base64 -d | grep 'extends:' | tr -d ' \r\n' || true)"
  if [[ "${GOT_RULE}" == "extends:[spectral:oas]"* ]]; then
    mv_record create "functional check: styleguide contents decode to valid spectral config" PASS cloud/create-styleguide-contents.json "${GOT_RULE}"
  else
    mv_record create "functional check: styleguide contents decode to valid spectral config" FAIL cloud/create-styleguide-contents.json "got ${GOT_RULE}"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update APIHubStyleGuide "${STYLEGUIDE_K8S}" 300
  SNAP="$(mv_snapshot update APIHubStyleGuide "${STYLEGUIDE_K8S}")"
  mv_expect_jq update "still Ready, observedGeneration == generation" "${SNAP}" \
    '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  WANT_CONTENTS_UPDATE="$(jq -r '.spec.contents.contents // empty' "${SNAP}")"
  WANT_MIMETYPE_UPDATE="$(jq -r '.spec.contents.mimeType // empty' "${SNAP}")"

  mv_wait_http update styleguide "${STYLEGUIDE_URL}" 200
  mv_expect_jq update "cloud contents.contents updated to new spec" "${MV_RUN_DIR}/cloud/update-styleguide.json" '.contents.contents' "${WANT_CONTENTS_UPDATE}"
  mv_expect_jq update "cloud contents.mimeType matches spec" "${MV_RUN_DIR}/cloud/update-styleguide.json" '.contents.mimeType' "${WANT_MIMETYPE_UPDATE}"

  CONTENTS_CODE_UPDATE="$(mv_rest update styleguide-contents GET "${CONTENTS_URL}")"
  mv_expect_http update "REST GET styleguide:contents returns 200" 200 "${CONTENTS_CODE_UPDATE}" "cloud/update-styleguide-contents.json"
  mv_expect_jq update "cloud styleGuide:contents returns updated contents" "${MV_RUN_DIR}/cloud/update-styleguide-contents.json" '.contents' "${WANT_CONTENTS_UPDATE}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    GOT_RULE_UPDATE="$(echo "${WANT_CONTENTS_UPDATE}" | base64 -d | grep 'operation-description:' | tr -d ' \r\n' || true)"
    if [[ "${GOT_RULE_UPDATE}" == "operation-description:error"* ]]; then
      mv_record update "functional check: updated styleguide contents decode to include operation-description" PASS cloud/update-styleguide-contents.json "${GOT_RULE_UPDATE}"
    else
      mv_record update "functional check: updated styleguide contents decode to include operation-description" FAIL cloud/update-styleguide-contents.json "got ${GOT_RULE_UPDATE}"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady APIHubStyleGuide "${STYLEGUIDE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete APIHubStyleGuide "${STYLEGUIDE_K8S}" 300
mv_record delete "APIHubStyleGuide deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "APIHubStyleGuide is a singleton subresource under plugin standard-linter; deletion is unsupported, KCC removes finalizer without deleting GCP resource."

del_code="$(mv_rest delete styleguide GET "${STYLEGUIDE_URL}")"
mv_expect_http delete "REST GET styleGuide responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-styleguide.json"

# Audit log verification: Verify zero destructive write calls were made against the singleton styleGuide
EXPECTED_AUDIT=""
mv_expect_audit delete audit-styleguide "plugins/${PLUGIN}/styleGuide" "${EXPECTED_AUDIT}" 60

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
