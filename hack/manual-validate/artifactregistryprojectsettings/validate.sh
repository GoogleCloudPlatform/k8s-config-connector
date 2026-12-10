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

# Human-style validation of the ArtifactRegistryProjectSettings controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/artifactregistryprojectsettings/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with create.yaml/update.yaml
#                    (default: the artifactregistryprojectsettings-maximal test fixture)
#   FUNCTIONAL=1     run functional check (list repositories via gcloud)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/artifactregistry/v1alpha1/artifactregistryprojectsettings/artifactregistryprojectsettings-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ArtifactRegistryProjectSettings
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

API_BASE="https://artifactregistry.googleapis.com/v1"
SETTINGS_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/projectSettings"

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
    if [[ -n "${SETTINGS_K8S:-}" ]]; then
      mv_kubectl get artifactregistryprojectsettings "${SETTINGS_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup ArtifactRegistryProjectSettings "${SETTINGS_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-projectsettings GET "${SETTINGS_URL}")"
  if [[ "${code}" == "200" ]]; then
    # projectSettings is a project-level singleton resource in GCP Artifact Registry that cannot be deleted.
    mv_record cleanup "no leaked GCP resources (singleton projectSettings intact)" PASS cloud/cleanup-leakcheck-projectsettings.json "HTTP 200 (singleton projectSettings)"
  else
    mv_record cleanup "no leaked GCP resources (projectSettings endpoint check)" FAIL cloud/cleanup-leakcheck-projectsettings.json "HTTP ${code}"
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
# Every API the controller and the out-of-band checks call.
mv_enable_apis setup artifactregistry.googleapis.com logging.googleapis.com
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
SETTINGS_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
SETTINGS_K8S="${SETTINGS_K8S:-arprojectsettings-${MV_UNIQUE_ID}}"

mv_apply create "${CREATE}"
mv_wait_ready create ArtifactRegistryProjectSettings "${SETTINGS_K8S}" 300
SNAP="$(mv_snapshot create ArtifactRegistryProjectSettings "${SETTINGS_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create projectsettings "${SETTINGS_URL}" 200

# Compare spec fields to cloud settings
WANT_REDIRECTION="$(jq -r '.spec.legacyRedirectionState // empty' "${SNAP}")"
if [[ -n "${WANT_REDIRECTION}" ]]; then
  mv_expect_jq create "cloud legacyRedirectionState matches spec" \
    "${MV_RUN_DIR}/cloud/create-projectsettings.json" '.legacyRedirectionState' "${WANT_REDIRECTION}"
fi

WANT_PULL_PERCENT="$(jq -r '.spec.pullPercent // empty' "${SNAP}")"
if [[ -n "${WANT_PULL_PERCENT}" ]]; then
  mv_expect_jq create "cloud pullPercent matches spec (normalized to 0 in non-partial mode)" \
    "${MV_RUN_DIR}/cloud/create-projectsettings.json" '(.pullPercent // 0) | tostring' "${WANT_PULL_PERCENT}"
fi

# Check CLI describe
mv_cli create gcloud-settings-describe -- gcloud artifacts settings describe --project="${GCP_PROJECT_ID}" --format=json
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.json"
if [[ -n "${WANT_REDIRECTION}" ]]; then
  mv_expect_jq create "gcloud describe legacyRedirectionState matches spec" \
    "${MV_RUN_DIR}/cloud/create-gcloud-settings-describe.json" '.legacyRedirectionState' "${WANT_REDIRECTION}"
fi

# Functional check: query Artifact Registry service in project
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-repos-list -- gcloud artifacts repositories list --project="${GCP_PROJECT_ID}" --format=json
  mv_record create "functional check: gcloud artifacts repositories list succeeds" PASS cloud/create-gcloud-repos-list.txt "exit code 0"
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ArtifactRegistryProjectSettings "${SETTINGS_K8S}" 300
  SNAP_UPD="$(mv_snapshot update ArtifactRegistryProjectSettings "${SETTINGS_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPD}" '.metadata.generation' "2"

  mv_wait_http update projectsettings "${SETTINGS_URL}" 200

  WANT_REDIRECTION_UPD="$(jq -r '.spec.legacyRedirectionState // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_REDIRECTION_UPD}" ]]; then
    mv_expect_jq update "cloud legacyRedirectionState matches updated spec" \
      "${MV_RUN_DIR}/cloud/update-projectsettings.json" '.legacyRedirectionState' "${WANT_REDIRECTION_UPD}"
  fi
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture (singleton settings with immutable legacyRedirectionState in GCP)"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ArtifactRegistryProjectSettings "${SETTINGS_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ArtifactRegistryProjectSettings "${SETTINGS_K8S}" 300
mv_record delete "ArtifactRegistryProjectSettings deletion lifecycle in GCP" INFO "k8s/delete-delete.txt" \
  "GCP Artifact Registry API does not support deleting ProjectSettings (singleton resource). KCC removes finalizer without calling GCP Delete."

# In GCP, projectSettings remains accessible as a singleton
del_code="$(mv_rest delete projectsettings GET "${SETTINGS_URL}")"
mv_expect_http delete "REST GET projectSettings responds 200 (singleton resource exists)" 200 "${del_code}" "cloud/delete-projectsettings.json"

EXPECTED_AUDIT=""
mv_expect_audit delete audit-projectsettings "projectSettings" "${EXPECTED_AUDIT}"

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
