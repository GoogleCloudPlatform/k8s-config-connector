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

# Human-style validation of the AgentRegistrySkillRevision controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/agentregistryskillrevision/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the agentregistryskillrevision-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (gcloud download/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/agentregistry/v1alpha1/agentregistryskillrevision/agentregistryskillrevision-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AgentRegistrySkillRevision
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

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

# Resource identifiers derived from fixtures so out-of-band checks never ask KCC.
REVISION_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
REVISION_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
REVISION_ID="${REVISION_ID:-${REVISION_K8S}}"

SKILL_K8S=""
SKILL_ID=""
if [[ -n "${DEPS}" ]]; then
  SKILL_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
  SKILL_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
  SKILL_ID="${SKILL_ID:-${SKILL_K8S}}"
fi
if [[ -z "${SKILL_ID}" ]]; then
  SKILL_ID="$( (grep -A2 'parentRef:' "${CREATE}" | grep 'name:' | awk '{print $2}' | tr -d "\"'" ) || true )"
  SKILL_K8S="${SKILL_ID}"
fi

# GCP prefixes private skills without a publisher with 'private-'
GCP_SKILL_ID="${SKILL_ID}"
if [[ "${GCP_SKILL_ID}" != private-* ]]; then
  GCP_SKILL_ID="private-${GCP_SKILL_ID}"
fi

LOCATION="global"
if [[ -n "${DEPS}" ]]; then
  LOC="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" ) || true )"
  if [[ -n "${LOC}" ]]; then
    LOCATION="${LOC}"
  fi
fi

API_BASE="https://agentregistry.googleapis.com/v1"
SKILL_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/skills/${GCP_SKILL_ID}"
REVISION_URL="${SKILL_URL}/revisions/${REVISION_ID}"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/skills/${GCP_SKILL_ID}/revisions/${REVISION_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get agentregistryskillrevision "${REVISION_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup AgentRegistrySkillRevision "${REVISION_K8S}" 300
    if [[ -n "${SKILL_K8S}" ]]; then
      mv_kubectl get agentregistryskill "${SKILL_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup AgentRegistrySkill "${SKILL_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-revision GET "${REVISION_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (revision gone)" PASS cloud/cleanup-leakcheck-revision.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (revision gone)" FAIL cloud/cleanup-leakcheck-revision.json \
      "could not verify (HTTP ${code}); check manually: gcloud agent-registry skills revisions describe ${REVISION_ID} --skill=${GCP_SKILL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (revision gone)" FAIL cloud/cleanup-leakcheck-revision.json \
      "HTTP ${code}; clean up manually: gcloud agent-registry skills revisions delete ${REVISION_ID} --skill=${GCP_SKILL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${SKILL_K8S}" ]]; then
    code="$(mv_rest cleanup leakcheck-skill GET "${SKILL_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (skill gone)" PASS cloud/cleanup-leakcheck-skill.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (skill gone)" FAIL cloud/cleanup-leakcheck-skill.json \
        "could not verify (HTTP ${code}); check manually: gcloud agent-registry skills describe ${GCP_SKILL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID}"
    else
      mv_record cleanup "no leaked GCP resources (skill gone)" FAIL cloud/cleanup-leakcheck-skill.json \
        "HTTP ${code}; clean up manually: gcloud agent-registry skills delete ${GCP_SKILL_ID} --location=${LOCATION} --project=${GCP_PROJECT_ID} --quiet"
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
mv_enable_apis setup agentregistry.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps AgentRegistrySkill "${SKILL_K8S}" 300
  mv_wait_http deps skill "${SKILL_URL}" 200
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AgentRegistrySkillRevision "${REVISION_K8S}" 300
SNAP="$(mv_snapshot create AgentRegistrySkillRevision "${REVISION_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create revision "${REVISION_URL}" 200

# Verify spec fields against cloud response
mv_expect_jq create "cloud name matches expected resource path" "${MV_RUN_DIR}/cloud/create-revision.json" '.name' "${EXPECTED_NAME}"

ARCHIVE_B64="$(jq -r '.spec.archiveUploadSource.archiveContent // empty' "${SNAP}")"
if [[ -n "${ARCHIVE_B64}" ]]; then
  WANT_HASH="$(echo "${ARCHIVE_B64}" | base64 -d | sha256sum | awk '{print $1}')"
  WANT_SIZE="$(echo "${ARCHIVE_B64}" | base64 -d | wc -c | tr -d ' ')"
  mv_expect_jq create "cloud sha256Hash matches archive sha256" "${MV_RUN_DIR}/cloud/create-revision.json" '.sha256Hash' "${WANT_HASH}"
  mv_expect_jq create "cloud sizeBytes matches archive size" "${MV_RUN_DIR}/cloud/create-revision.json" '.sizeBytes' "${WANT_SIZE}"
  mv_expect_jq create "cloud frontmatter.name matches archive" "${MV_RUN_DIR}/cloud/create-revision.json" '.frontmatter.name' "maximal-skill"
  mv_expect_jq create "cloud frontmatter.description matches archive" "${MV_RUN_DIR}/cloud/create-revision.json" '.frontmatter.description' "Maximal test skill package with all metadata"
  mv_expect_jq create "cloud frontmatter.license matches archive" "${MV_RUN_DIR}/cloud/create-revision.json" '.frontmatter.license' "Apache-2.0"
  mv_expect_jq create "cloud frontmatter.compatibility matches archive" "${MV_RUN_DIR}/cloud/create-revision.json" '.frontmatter.compatibility' "python>=3.10"
fi

CLOUD_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/create-revision.json")"
mv_record create "cloud revision state" INFO "cloud/create-revision.json" "state=${CLOUD_STATE}"

# gcloud describe
mv_cli create gcloud-describe -- gcloud agent-registry skills revisions describe "${REVISION_ID}" \
  --skill="${GCP_SKILL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "revisions/${REVISION_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud describe confirms revision exists" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud describe confirms revision exists" FAIL cloud/create-gcloud-describe.txt "revision not found in describe output"
fi

# Functional check: gcloud download payload (if parent skill is ACTIVE/DEPRECATED) and list revisions
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud agent-registry skills revisions list \
    --skill="${GCP_SKILL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  FOUND_REV="$(sed -n '/^\[/,/^\]/p' "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" | jq -r --arg NAME "${EXPECTED_NAME}" '[.[]? | select(.name==$NAME)][0].name // empty' 2>/dev/null || true)"
  if [[ -n "${FOUND_REV}" ]]; then
    mv_expect_eq create "gcloud list confirms revision is listed" "${EXPECTED_NAME}" "${FOUND_REV}" cloud/create-gcloud-list.txt
  elif grep -q "revisions/${REVISION_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-list.txt"; then
    mv_record create "gcloud list confirms revision is listed" PASS cloud/create-gcloud-list.txt ""
  else
    mv_record create "gcloud list confirms revision is listed" FAIL cloud/create-gcloud-list.txt "revision not found in list output"
  fi

  PARENT_STATE="$(jq -r '.state // empty' "${MV_RUN_DIR}/cloud/deps-skill.json" 2>/dev/null || true)"
  if [[ "${PARENT_STATE}" == "STATE_ACTIVE" || "${PARENT_STATE}" == "STATE_DEPRECATED" ]]; then
    DEST_ZIP="${MV_RUN_DIR}/cloud/create-downloaded-payload.zip"
    mv_cli create gcloud-download -- gcloud agent-registry skills revisions download "${REVISION_ID}" \
      --skill="${GCP_SKILL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" \
      --destination="${DEST_ZIP}" --allow-overwrite || true
    if [[ -f "${DEST_ZIP}" ]]; then
      DOWNLOAD_HASH="$(sha256sum "${DEST_ZIP}" | awk '{print $1}')"
      if [[ -n "${WANT_HASH:-}" ]]; then
        mv_expect_eq create "downloaded revision payload sha256 matches archive" "${WANT_HASH}" "${DOWNLOAD_HASH}" "cloud/create-downloaded-payload.zip"
      else
        mv_record create "downloaded revision payload exists" PASS "cloud/create-downloaded-payload.zip" "sha256=${DOWNLOAD_HASH}"
      fi
    else
      mv_record create "downloaded revision payload exists" FAIL "cloud/create-downloaded-payload.zip" "destination file was not created"
    fi
  else
    mv_record create "download payload skipped for draft parent skill" INFO cloud/deps-skill.json \
      "parent skill state is ${PARENT_STATE:-unknown}; GCP requires ACTIVE or DEPRECATED state to download payload"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AgentRegistrySkillRevision "${REVISION_K8S}" 300
  SNAP="$(mv_snapshot update AgentRegistrySkillRevision "${REVISION_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"
  mv_wait_http update revision "${REVISION_URL}" 200
else
  mv_record update "immutable resource in GCP" INFO "${SNAP#"${MV_RUN_DIR}"/}" \
    "AgentRegistrySkillRevision is immutable in GCP (there is no UpdateSkillRevision RPC); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AgentRegistrySkillRevision "${REVISION_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AgentRegistrySkillRevision "${REVISION_K8S}" 300
mv_wait_http delete revision-gone "${REVISION_URL}" 404

# Audit logs: exactly CreateSkillRevision,DeleteSkillRevision
mv_expect_audit delete audit-revision "revisions/${REVISION_ID}" \
  "CreateSkillRevision,DeleteSkillRevision"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-deleted -- gcloud agent-registry skills revisions describe "${REVISION_ID}" \
    --skill="${GCP_SKILL_ID}" --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ ! -s "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt" ]] || grep -qi "not found\|error" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt"; then
    mv_record delete "gcloud describe confirms revision is gone" PASS cloud/delete-gcloud-describe-deleted.txt ""
  else
    mv_record delete "gcloud describe confirms revision is gone" FAIL cloud/delete-gcloud-describe-deleted.txt "revision still exists"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${SKILL_K8S}" ]]; then
  mv_delete teardown AgentRegistrySkill "${SKILL_K8S}" 300
  mv_wait_http teardown skill-gone "${SKILL_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
