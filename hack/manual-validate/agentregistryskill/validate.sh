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

# Human-style validation of the AgentRegistrySkill controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/agentregistryskill/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the agentregistryskill-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (gcloud search/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/agentregistry/v1alpha1/agentregistryskill/agentregistryskill-maximal}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init AgentRegistrySkill
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
fi

# Resource identifiers derived from fixtures so out-of-band checks never ask KCC.
SKILL_K8S="$( (grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SKILL_ID="$( (grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
SKILL_ID="${SKILL_ID:-${SKILL_K8S}}"
LOCATION="$( (grep -m1 '^[[:space:]]*location:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" ) || true )"
LOCATION="${LOCATION:-global}"

# GCP prefixes private skills without a publisher with 'private-'
GCP_SKILL_ID="${SKILL_ID}"
if [[ "${GCP_SKILL_ID}" != private-* ]]; then
  GCP_SKILL_ID="private-${GCP_SKILL_ID}"
fi

API_BASE="https://agentregistry.googleapis.com/v1"
SKILL_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/locations/${LOCATION}/skills/${GCP_SKILL_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"

  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get agentregistryskill "${SKILL_K8S}" >/dev/null 2>&1 && \
      mv_delete cleanup AgentRegistrySkill "${SKILL_K8S}" 300
    if [[ -n "${DEPS:-}" && -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
      mv_kubectl delete -f "${DEPS}" --wait=false >/dev/null 2>&1 || true
    fi
  fi

  local code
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
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "no dependencies required" INFO "" "no dependencies.yaml in fixture"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create AgentRegistrySkill "${SKILL_K8S}" 300
SNAP="$(mv_snapshot create AgentRegistrySkill "${SKILL_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create skill "${SKILL_URL}" 200

# Verify spec fields
WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${MV_RUN_DIR}/cloud/create-skill.json" '.displayName' "${WANT_DISPLAY_NAME}"
fi

WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESCRIPTION}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${MV_RUN_DIR}/cloud/create-skill.json" '.description' "${WANT_DESCRIPTION}"
fi

WANT_TYPE="$(jq -r '.spec.type // empty' "${SNAP}")"
if [[ -n "${WANT_TYPE}" ]]; then
  mv_expect_jq create "cloud type matches spec" "${MV_RUN_DIR}/cloud/create-skill.json" '.type' "${WANT_TYPE}"
fi

WANT_TARGET_STATE="$(jq -r '.spec.targetState // empty' "${SNAP}")"
if [[ -n "${WANT_TARGET_STATE}" ]]; then
  mv_expect_jq create "cloud targetState matches spec" "${MV_RUN_DIR}/cloud/create-skill.json" '.targetState' "${WANT_TARGET_STATE}"
fi

WANT_POLICY="$(jq -r '.spec.scanningConfig.policy // empty' "${SNAP}")"
if [[ -n "${WANT_POLICY}" ]]; then
  mv_expect_jq create "cloud scanningConfig.policy matches spec" "${MV_RUN_DIR}/cloud/create-skill.json" '.scanningConfig.policy' "${WANT_POLICY}"
fi

# gcloud describe
mv_cli create gcloud-describe -- gcloud agent-registry skills describe "${GCP_SKILL_ID}" \
  --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
if grep -q "skills/${GCP_SKILL_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
  mv_record create "gcloud describe confirms skill exists" PASS cloud/create-gcloud-describe.txt ""
else
  mv_record create "gcloud describe confirms skill exists" FAIL cloud/create-gcloud-describe.txt "skill not found in describe output"
fi

# Functional check
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-search -- gcloud agent-registry skills search \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --query="${GCP_SKILL_ID}" --format=json || true
  if grep -q "skills/${GCP_SKILL_ID}" "${MV_RUN_DIR}/cloud/create-gcloud-search.txt"; then
    mv_record create "gcloud search discovers created skill" PASS cloud/create-gcloud-search.txt ""
  else
    mv_record create "gcloud search discovers created skill" FAIL cloud/create-gcloud-search.txt "skill not found in search results"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update AgentRegistrySkill "${SKILL_K8S}" 300
  SNAP="$(mv_snapshot update AgentRegistrySkill "${SKILL_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP}" '.metadata.generation' "2"

  mv_wait_http update skill "${SKILL_URL}" 200

  WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
  if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
    mv_expect_jq update "cloud displayName updated to new spec" "${MV_RUN_DIR}/cloud/update-skill.json" '.displayName' "${WANT_DISPLAY_NAME}"
  fi

  WANT_DESCRIPTION="$(jq -r '.spec.description // empty' "${SNAP}")"
  if [[ -n "${WANT_DESCRIPTION}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${MV_RUN_DIR}/cloud/update-skill.json" '.description' "${WANT_DESCRIPTION}"
  fi

  WANT_TARGET_STATE="$(jq -r '.spec.targetState // empty' "${SNAP}")"
  if [[ -n "${WANT_TARGET_STATE}" ]]; then
    mv_expect_jq update "cloud targetState updated to new spec" "${MV_RUN_DIR}/cloud/update-skill.json" '.targetState' "${WANT_TARGET_STATE}"
  fi

  WANT_POLICY="$(jq -r '.spec.scanningConfig.policy // empty' "${SNAP}")"
  if [[ -n "${WANT_POLICY}" ]]; then
    mv_expect_jq update "cloud scanningConfig.policy updated to new spec" "${MV_RUN_DIR}/cloud/update-skill.json" '.scanningConfig.policy' "${WANT_POLICY}"
  fi

  # In-place update check: uid is unchanged
  UID_BEFORE="$(jq -r '.uid // empty' "${MV_RUN_DIR}/cloud/create-skill.json")"
  UID_AFTER="$(jq -r '.uid // empty' "${MV_RUN_DIR}/cloud/update-skill.json")"
  if [[ -n "${UID_BEFORE}" && -n "${UID_AFTER}" ]]; then
    mv_expect_eq update "cloud uid unchanged after update (in-place update)" "${UID_BEFORE}" "${UID_AFTER}" cloud/update-skill.json
  fi

  CREATE_T="$(jq -r '.createTime // empty' "${MV_RUN_DIR}/cloud/create-skill.json")"
  UPDATE_T="$(jq -r '.updateTime // empty' "${MV_RUN_DIR}/cloud/update-skill.json")"
  mv_record update "createTime and updateTime in cloud" INFO cloud/update-skill.json "createTime=${CREATE_T} updateTime=${UPDATE_T}"

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-describe -- gcloud agent-registry skills describe "${GCP_SKILL_ID}" \
      --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
    if grep -q "\"${WANT_DISPLAY_NAME}\"" "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt"; then
      mv_record update "gcloud describe reflects updated displayName" PASS cloud/update-gcloud-describe.txt ""
    else
      mv_record update "gcloud describe reflects updated displayName" FAIL cloud/update-gcloud-describe.txt "updated displayName not found"
    fi
  fi
else
  mv_record update "no update manifest in fixture" INFO "" "skipping update phase"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady AgentRegistrySkill "${SKILL_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete AgentRegistrySkill "${SKILL_K8S}" 300
mv_wait_http delete skill-gone "${SKILL_URL}" 404

# Audit logs: exactly CreateSkill,UpdateSkill,DeleteSkill
mv_expect_audit delete audit-skill "skills/${GCP_SKILL_ID}" \
  "CreateSkill,UpdateSkill,DeleteSkill"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-describe-deleted -- gcloud agent-registry skills describe "${GCP_SKILL_ID}" \
    --location="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  if [[ ! -s "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt" ]] || grep -qi "not found\|error" "${MV_RUN_DIR}/cloud/delete-gcloud-describe-deleted.txt"; then
    mv_record delete "gcloud describe confirms skill is gone" PASS cloud/delete-gcloud-describe-deleted.txt ""
  else
    mv_record delete "gcloud describe confirms skill is gone" FAIL cloud/delete-gcloud-describe-deleted.txt "skill still exists"
  fi
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
