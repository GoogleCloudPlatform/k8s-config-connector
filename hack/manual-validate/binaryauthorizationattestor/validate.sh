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

# Human-style validation of the BinaryAuthorizationAttestor controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/binaryauthorizationattestor/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/binaryauthorization/v1beta1/binaryauthorizationattestor)
#   FUNCTIONAL=1     run functional check (gcloud attestor list/describe, attestations list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/binaryauthorization/v1beta1/binaryauthorizationattestor"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init BinaryAuthorizationAttestor
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Ensure direct reconciler annotation is set on rendered manifests so the direct controller handles reconciliation
ensure_direct_reconciler() {
  local manifest="$1"
  python3 -c "
import sys, re
with open(sys.argv[1], 'r') as f:
    content = f.read()
if 'cnrm.cloud.google.com/reconciler' not in content:
    if '\n  annotations:\n' in content:
        content = re.sub(r'(\n  annotations:\n)', r'\1    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
    else:
        content = re.sub(r'(\nmetadata:\n)', r'\1  annotations:\n    cnrm.cloud.google.com/reconciler: direct\n', content, count=1)
with open(sys.argv[1], 'w') as f:
    f.write(content)
" "${manifest}"
}

DEPS=""
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
fi

CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
ensure_direct_reconciler "${CREATE}"

UPDATE=""
if [[ -f "${FIXTURE_DIR}/update.yaml" ]]; then
  UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"
  ensure_direct_reconciler "${UPDATE}"
fi

ATTESTOR_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}')"
ATTESTOR_RES_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' || true)"
ATTESTOR_ID="${ATTESTOR_RES_ID:-${ATTESTOR_K8S}}"

NOTE_K8S=""
NOTE_ID=""
if [[ -n "${DEPS:-}" ]]; then
  NOTE_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}')"
  NOTE_RES_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${DEPS}" | awk '{print $2}' || true)"
  NOTE_ID="${NOTE_RES_ID:-${NOTE_K8S}}"
fi

BINAUTHZ_API="https://binaryauthorization.googleapis.com/v1/projects/${GCP_PROJECT_ID}"
ATTESTOR_URL="${BINAUTHZ_API}/attestors/${ATTESTOR_ID}"
CONTAINER_ANALYSIS_API="https://containeranalysis.googleapis.com/v1/projects/${GCP_PROJECT_ID}"
NOTE_URL="${CONTAINER_ANALYSIS_API}/notes/${NOTE_ID}"

mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' "${src}" >"${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get binaryauthorizationattestor "${ATTESTOR_K8S}" >/dev/null 2>&1 && mv_delete cleanup BinaryAuthorizationAttestor "${ATTESTOR_K8S}" 300
    if [[ -n "${NOTE_K8S}" ]]; then
      mv_kubectl get containeranalysisnote "${NOTE_K8S}" >/dev/null 2>&1 && mv_delete cleanup ContainerAnalysisNote "${NOTE_K8S}" 300
    fi
  fi

  local code_attestor
  code_attestor="$(mv_rest cleanup leakcheck-attestor GET "${ATTESTOR_URL}")"
  if [[ "${code_attestor}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (attestor gone)" PASS cloud/cleanup-leakcheck-attestor.json "HTTP 404"
  elif [[ "${code_attestor}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (attestor gone)" FAIL cloud/cleanup-leakcheck-attestor.json \
      "could not verify (HTTP ${code_attestor}); check manually: gcloud container binauthz attestors describe ${ATTESTOR_ID} --project=${GCP_PROJECT_ID}"
  else
    mv_record cleanup "no leaked GCP resources (attestor gone)" FAIL cloud/cleanup-leakcheck-attestor.json \
      "HTTP ${code_attestor}; clean up manually: gcloud container binauthz attestors delete ${ATTESTOR_ID} --project=${GCP_PROJECT_ID} --quiet"
  fi

  if [[ -n "${NOTE_URL}" ]]; then
    local code_note
    code_note="$(mv_rest cleanup leakcheck-note GET "${NOTE_URL}")"
    if [[ "${code_note}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (note gone)" PASS cloud/cleanup-leakcheck-note.json "HTTP 404"
    elif [[ "${code_note}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (note gone)" FAIL cloud/cleanup-leakcheck-note.json \
        "could not verify (HTTP ${code_note}); check manually: curl REST GET ${NOTE_URL}"
    else
      mv_record cleanup "no leaked GCP resources (note gone)" FAIL cloud/cleanup-leakcheck-note.json \
        "HTTP ${code_note}; clean up manually: curl REST DELETE ${NOTE_URL}"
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
mv_enable_apis setup binaryauthorization.googleapis.com containeranalysis.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
  mv_wait_ready deps ContainerAnalysisNote "${NOTE_K8S}" 300
  mv_wait_http deps note "${NOTE_URL}" 200
  SNAP_DEPS="$(mv_snapshot deps ContainerAnalysisNote "${NOTE_K8S}")"
  mv_record deps "status.externalRef" INFO "${SNAP_DEPS#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_DEPS}")"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create BinaryAuthorizationAttestor "${ATTESTOR_K8S}" 300
SNAP="$(mv_snapshot create BinaryAuthorizationAttestor "${ATTESTOR_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
WANT_NOTE_REF="$(jq -r '.spec.userOwnedDrydockNote.noteRef.external // empty' "${SNAP}")"
if [[ -z "${WANT_NOTE_REF}" && -n "${NOTE_ID}" ]]; then
  WANT_NOTE_REF="projects/${GCP_PROJECT_ID}/notes/${NOTE_ID}"
fi

mv_wait_http create attestor "${ATTESTOR_URL}" 200
CLOUD_JSON="${MV_RUN_DIR}/cloud/create-attestor.json"

mv_expect_jq create "cloud attestor name matches expected" "${CLOUD_JSON}" '.name' "projects/${GCP_PROJECT_ID}/attestors/${ATTESTOR_ID}"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" "${CLOUD_JSON}" '.description // empty' "${WANT_DESC}"
fi
if [[ -n "${WANT_NOTE_REF}" ]]; then
  mv_expect_jq create "cloud noteReference matches spec noteRef" "${CLOUD_JSON}" '.userOwnedGrafeasNote.noteReference // empty' "${WANT_NOTE_REF}"
fi

DELEGATION_SA="$(jq -r '.userOwnedGrafeasNote.delegationServiceAccountEmail // empty' "${CLOUD_JSON}")"
mv_record create "cloud delegationServiceAccountEmail" INFO "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${DELEGATION_SA:-<none>}"

mv_cli create gcloud-describe -- gcloud container binauthz attestors describe "${ATTESTOR_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  # 1. Verify attestor appears in gcloud attestors list
  mv_cli create gcloud-list -- gcloud container binauthz attestors list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  if jq -e --arg name "projects/${GCP_PROJECT_ID}/attestors/${ATTESTOR_ID}" 'map(select(.name == $name)) | length > 0' \
    "${MV_RUN_DIR}/cloud/create-gcloud-list.json" >/dev/null 2>&1; then
    mv_record create "gcloud list includes created attestor" PASS cloud/create-gcloud-list.json "found ${ATTESTOR_ID} in list"
  else
    mv_record create "gcloud list includes created attestor" FAIL cloud/create-gcloud-list.json "attestor ${ATTESTOR_ID} not found in list"
  fi

  # 2. Query attestations for this attestor (proves attestor and note binding are functional)
  mv_cli create gcloud-attestations -- gcloud container binauthz attestations list \
    --attestor="projects/${GCP_PROJECT_ID}/attestors/${ATTESTOR_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-attestations.txt" "${MV_RUN_DIR}/cloud/create-gcloud-attestations.json"
  if jq -e 'type == "array"' "${MV_RUN_DIR}/cloud/create-gcloud-attestations.json" >/dev/null 2>&1; then
    mv_record create "gcloud attestations query succeeds on attestor" PASS cloud/create-gcloud-attestations.json "query returned valid array"
  else
    mv_record create "gcloud attestations query succeeds on attestor" FAIL cloud/create-gcloud-attestations.json "attestations query failed or returned invalid json"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update BinaryAuthorizationAttestor "${ATTESTOR_K8S}" 300
  SNAP="$(mv_snapshot update BinaryAuthorizationAttestor "${ATTESTOR_K8S}")"
  WANT_GEN=$(( GEN_CREATE + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP}" '.metadata.generation' "${WANT_GEN}"

  WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
  WANT_PK_COMMENT="$(jq -r '.spec.userOwnedDrydockNote.publicKeys[0].comment // empty' "${SNAP}")"
  WANT_PK_PEM="$(jq -r '.spec.userOwnedDrydockNote.publicKeys[0].pkixPublicKey.publicKeyPem // empty' "${SNAP}")"
  WANT_PK_ALG="$(jq -r '.spec.userOwnedDrydockNote.publicKeys[0].pkixPublicKey.signatureAlgorithm // empty' "${SNAP}")"

  mv_wait_http update attestor "${ATTESTOR_URL}" 200
  CLOUD_JSON="${MV_RUN_DIR}/cloud/update-attestor.json"

  if [[ -n "${WANT_DESC}" ]]; then
    mv_expect_jq update "cloud description updated to new spec" "${CLOUD_JSON}" '.description // empty' "${WANT_DESC}"
  fi
  if [[ -n "${WANT_NOTE_REF}" ]]; then
    mv_expect_jq update "cloud noteReference still matches noteRef" "${CLOUD_JSON}" '.userOwnedGrafeasNote.noteReference // empty' "${WANT_NOTE_REF}"
  fi
  if [[ -n "${WANT_PK_COMMENT}" ]]; then
    mv_expect_jq update "cloud publicKey comment matches spec" "${CLOUD_JSON}" \
      '.userOwnedGrafeasNote.publicKeys[0].comment // empty' "${WANT_PK_COMMENT}"
  fi
  if [[ -n "${WANT_PK_PEM}" ]]; then
    mv_expect_jq update "cloud publicKeyPem matches spec" "${CLOUD_JSON}" \
      '.userOwnedGrafeasNote.publicKeys[0].pkixPublicKey.publicKeyPem // empty' "${WANT_PK_PEM}"
  fi
  if [[ -n "${WANT_PK_ALG}" ]]; then
    mv_expect_jq update "cloud signatureAlgorithm matches spec" "${CLOUD_JSON}" \
      '.userOwnedGrafeasNote.publicKeys[0].pkixPublicKey.signatureAlgorithm // empty' "${WANT_PK_ALG}"
  fi

  PK_ID="$(jq -r '.userOwnedGrafeasNote.publicKeys[0].id // empty' "${CLOUD_JSON}")"
  mv_record update "cloud publicKey id generated" INFO "${CLOUD_JSON#"${MV_RUN_DIR}"/}" "${PK_ID:-<none>}"

  mv_cli update gcloud-describe -- gcloud container binauthz attestors describe "${ATTESTOR_ID}" --project="${GCP_PROJECT_ID}" --format=json || true

  if [[ "${FUNCTIONAL}" == "1" ]]; then
    mv_cli update gcloud-attestations -- gcloud container binauthz attestations list \
      --attestor="projects/${GCP_PROJECT_ID}/attestors/${ATTESTOR_ID}" --format=json || true
    mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-attestations.txt" "${MV_RUN_DIR}/cloud/update-gcloud-attestations.json"
    if jq -e 'type == "array"' "${MV_RUN_DIR}/cloud/update-gcloud-attestations.json" >/dev/null 2>&1; then
      mv_record update "gcloud attestations query succeeds on updated attestor" PASS cloud/update-gcloud-attestations.json "query returned valid array"
    else
      mv_record update "gcloud attestations query succeeds on updated attestor" FAIL cloud/update-gcloud-attestations.json "attestations query failed or returned invalid json"
    fi
  fi
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady BinaryAuthorizationAttestor "${ATTESTOR_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete BinaryAuthorizationAttestor "${ATTESTOR_K8S}" 300
mv_wait_http delete attestor-gone "${ATTESTOR_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list -- gcloud container binauthz attestors list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  if jq -e --arg name "projects/${GCP_PROJECT_ID}/attestors/${ATTESTOR_ID}" 'map(select(.name == $name)) | length == 0' \
    "${MV_RUN_DIR}/cloud/delete-gcloud-list.json" >/dev/null 2>&1; then
    mv_record delete "attestor removed from gcloud list" PASS cloud/delete-gcloud-list.json ""
  else
    mv_record delete "attestor removed from gcloud list" FAIL cloud/delete-gcloud-list.json "attestor still listed in gcloud output"
  fi

  # Querying attestations for deleted attestor should fail (NOT_FOUND)
  if gcloud container binauthz attestations list --attestor="projects/${GCP_PROJECT_ID}/attestors/${ATTESTOR_ID}" --format=json >/dev/null 2>&1; then
    mv_record delete "attestations query fails for deleted attestor" FAIL cloud/delete-gcloud-list.json "attestations query unexpectedly succeeded on deleted attestor"
  else
    mv_record delete "attestations query fails for deleted attestor" PASS cloud/delete-gcloud-list.json "attestations query properly returned error for deleted attestor"
  fi
fi

# What GCP actually received for the attestor over its whole life: exactly one create,
# one in-place update, one delete. No recreate, no spurious writes while steady.
mv_expect_audit delete audit-attestor "attestors/${ATTESTOR_ID}" "CreateAttestor,UpdateAttestor,DeleteAttestor" 240

# --- Phase: dependency teardown ----------------------------------------------
if [[ -n "${NOTE_K8S}" ]]; then
  mv_delete teardown ContainerAnalysisNote "${NOTE_K8S}" 300
  mv_wait_http teardown note-gone "${NOTE_URL}" 404
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
