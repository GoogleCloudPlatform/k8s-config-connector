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

# Backward-compatibility upgrade test for KCC Terraform field additions:
#   1. Starts a persistent envtest apiserver with ONLY the base branch's CRDs
#      needed for --kind and dependencies.yaml (plus operator CRDs).
#   2. Starts the OLD controller binary (built from --base-ref) and applies an
#      existing fixture (WITHOUT the newly added field); waits for Ready=True.
#   3. Kills the OLD controller binary.
#   4. Applies the NEW CRD(s) from HEAD and starts the NEW controller binary
#      (built from HEAD) with full GCP HTTP/gRPC traffic recording and
#      structured reconciliation lifecycle logging.
#   5. Triggers a no-op re-reconciliation of the existing resource, waits
#      deterministically on the controller's reconcile_end event, and asserts:
#        - the reconcile succeeded and the resource remains Ready=True (UpToDate),
#        - the new controller performed >=1 successful GCP read (2xx/OK) and 0
#          failed reads, and
#        - the new controller sent ZERO mutating requests (POST/PUT/PATCH/DELETE).
#   6. On --target=real PASS, emits a COMPAT_UPGRADE_VERIFIED marker to Cloud
#      Logging (kcc-e2e-actuation-audit) for deterministic PR assessment.
#   7. Cleans up all KRM/GCP resources via kubectl delete while the new
#      controller is still running, then stops all processes and temp worktrees.
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: hack/tf-compat-test/run.sh --kind <Kind> --fixture <fixture-dir> [options]

Required:
  --kind <Kind>            CamelCase KCC Kind (e.g. ComputeBackendService)
  --fixture <dir>          Fixture directory containing create.yaml (WITHOUT the new field)
                           and optional dependencies.yaml

Options:
  --base-ref <git-ref>     Base git ref for the old controller/CRDs (default: auto-detect
                           refs/factory/pr/base, upstream/master, or origin/master)
  --target <real|mock>     GCP target: real (default, authoritative) or mock (fast local)
  --reconciler <mode>      Reconciler mode: default (TF default) or direct (injects
                           alpha.cnrm.cloud.google.com/reconciler: direct on --kind
                           to test the Direct path on dual-controller resources)
  --state-into-spec <val>  Optional namespace annotation value (e.g. merge; default is
                           v1beta1 absent via StateIntoSpecDefaultValueV1Beta1)
  --crd-files <csv>        Comma-separated new CRD YAML files to apply on upgrade
                           (default: changed CRDs vs --base-ref, or Kind's CRD)
  --timeout <seconds>      Wait timeout for Ready/reconcile/delete (default: 900)
  --run-dir <dir>          Output directory for receipts/logs
                           (default: artifactz/tf-compat/<Kind>/<UTC timestamp>)
  --allow-same-sha         Allow running when base SHA equals HEAD SHA (for harness smoke tests)
  -h, --help               Show this help
EOF
}

KIND=""
FIXTURE_DIR=""
BASE_REF=""
TARGET="real"
RECONCILER="default"
STATE_INTO_SPEC=""
CRD_FILES_CSV=""
WAIT_TIMEOUT=900
RUN_DIR=""
ALLOW_SAME_SHA=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --kind) KIND="$2"; shift 2 ;;
    --fixture) FIXTURE_DIR="$2"; shift 2 ;;
    --base-ref) BASE_REF="$2"; shift 2 ;;
    --target) TARGET="$2"; shift 2 ;;
    --reconciler) RECONCILER="$2"; shift 2 ;;
    --state-into-spec) STATE_INTO_SPEC="$2"; shift 2 ;;
    --crd-files) CRD_FILES_CSV="$2"; shift 2 ;;
    --timeout) WAIT_TIMEOUT="$2"; shift 2 ;;
    --run-dir) RUN_DIR="$2"; shift 2 ;;
    --allow-same-sha) ALLOW_SAME_SHA=true; shift 1 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown argument: $1" >&2; usage; exit 2 ;;
  esac
done

if [[ -z "${KIND}" || -z "${FIXTURE_DIR}" ]]; then
  echo "ERROR: --kind and --fixture are required" >&2
  usage
  exit 2
fi
if [[ "${TARGET}" != "real" && "${TARGET}" != "mock" ]]; then
  echo "ERROR: --target must be 'real' or 'mock' (got '${TARGET}')" >&2
  exit 2
fi
if [[ "${RECONCILER}" != "default" && "${RECONCILER}" != "direct" ]]; then
  echo "ERROR: --reconciler must be 'default' or 'direct' (got '${RECONCILER}')" >&2
  exit 2
fi

REPO_ROOT="$(git rev-parse --show-toplevel)"
SCRIPT_DIR="${REPO_ROOT}/hack/tf-compat-test"
BIN_DIR="${REPO_ROOT}/.build/tf-compat-test"
mkdir -p "${BIN_DIR}"

if [[ ! -d "${FIXTURE_DIR}" ]]; then
  if [[ -d "${REPO_ROOT}/${FIXTURE_DIR}" ]]; then
    FIXTURE_DIR="${REPO_ROOT}/${FIXTURE_DIR}"
  else
    echo "ERROR: fixture directory not found: ${FIXTURE_DIR}" >&2
    exit 1
  fi
fi
if [[ ! -f "${FIXTURE_DIR}/create.yaml" ]]; then
  echo "ERROR: ${FIXTURE_DIR}/create.yaml not found" >&2
  exit 1
fi

# Resolve --base-ref automatically if omitted.
if [[ -z "${BASE_REF}" ]]; then
  for cand in refs/factory/pr/base upstream/master origin/master master; do
    if git -C "${REPO_ROOT}" rev-parse --verify "${cand}^{commit}" >/dev/null 2>&1; then
      BASE_REF="${cand}"
      break
    fi
  done
fi
if [[ -z "${BASE_REF}" ]]; then
  echo "ERROR: could not determine --base-ref; pass it explicitly" >&2
  exit 1
fi

BASE_SHA="$(git -C "${REPO_ROOT}" merge-base "${BASE_REF}" HEAD 2>/dev/null || git -C "${REPO_ROOT}" rev-parse "${BASE_REF}^{commit}")"
HEAD_SHA="$(git -C "${REPO_ROOT}" rev-parse HEAD)"

if [[ "${BASE_SHA}" == "${HEAD_SHA}" && "${ALLOW_SAME_SHA}" != "true" ]]; then
  echo "ERROR: resolved BASE_SHA (${BASE_SHA}) equals HEAD_SHA (${HEAD_SHA}); pass an explicit --base-ref (or --allow-same-sha for smoke testing)" >&2
  exit 1
fi

ts_utc() { date -u +%Y-%m-%dT%H:%M:%SZ; }

RUN_TS="$(date -u +%Y%m%dT%H%M%SZ)"
RUN_DIR="${RUN_DIR:-${REPO_ROOT}/artifactz/tf-compat/${KIND}/${RUN_TS}}"
mkdir -p "${RUN_DIR}/rendered" "${RUN_DIR}/k8s" "${RUN_DIR}/old-crds"

log() {
  local line="[$(ts_utc)] $*"
  echo "${line}" >&2
  echo "${line}" >>"${RUN_DIR}/run.log"
}

UNIQUE_ID="${COMPAT_UNIQUE_ID:-compat$(date +%s | tail -c 6)$(printf '%04x' "${RANDOM}")}"
NAMESPACE="${UNIQUE_ID}"

ENVTEST_PID=""
MOCKGCP_PID=""
OLD_MGR_PID=""
NEW_MGR_PID=""
OLD_WORKTREE=""
APPLIED_PRIMARY=""
APPLIED_DEPS=""

stop_pid() {
  local pid="$1" name="$2"
  if [[ -n "${pid}" ]] && kill -0 "${pid}" 2>/dev/null; then
    log "stopping ${name} (pid ${pid})..."
    kill -TERM "${pid}" 2>/dev/null || true
    for _ in $(seq 1 60); do
      kill -0 "${pid}" 2>/dev/null || break
      sleep 0.5
    done
    if kill -0 "${pid}" 2>/dev/null; then
      log "${name} did not exit after SIGTERM; sending SIGKILL"
      kill -KILL "${pid}" 2>/dev/null || true
    fi
    wait "${pid}" 2>/dev/null || true
  fi
}

cleanup() {
  local rc=$?
  set +e
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]]; then
    if [[ -n "${NEW_MGR_PID}" ]] && kill -0 "${NEW_MGR_PID}" 2>/dev/null; then
      if [[ -n "${APPLIED_PRIMARY}" && -f "${APPLIED_PRIMARY}" ]]; then
        log "cleanup: deleting primary resource..."
        kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" delete -f "${APPLIED_PRIMARY}" --ignore-not-found --wait=true --timeout="${WAIT_TIMEOUT}s" >>"${RUN_DIR}/cleanup.log" 2>&1 || true
      fi
      if [[ -n "${APPLIED_DEPS}" && -f "${APPLIED_DEPS}" ]]; then
        log "cleanup: deleting dependencies..."
        kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" delete -f "${APPLIED_DEPS}" --ignore-not-found --wait=true --timeout="${WAIT_TIMEOUT}s" >>"${RUN_DIR}/cleanup.log" 2>&1 || true
      fi
    elif [[ -n "${OLD_MGR_PID}" ]] && kill -0 "${OLD_MGR_PID}" 2>/dev/null; then
      if [[ -n "${APPLIED_PRIMARY}" && -f "${APPLIED_PRIMARY}" ]]; then
        log "cleanup: deleting primary resource via old controller..."
        kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" delete -f "${APPLIED_PRIMARY}" --ignore-not-found --wait=true --timeout="${WAIT_TIMEOUT}s" >>"${RUN_DIR}/cleanup.log" 2>&1 || true
      fi
      if [[ -n "${APPLIED_DEPS}" && -f "${APPLIED_DEPS}" ]]; then
        log "cleanup: deleting dependencies via old controller..."
        kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" delete -f "${APPLIED_DEPS}" --ignore-not-found --wait=true --timeout="${WAIT_TIMEOUT}s" >>"${RUN_DIR}/cleanup.log" 2>&1 || true
      fi
    fi
  fi
  stop_pid "${OLD_MGR_PID}" "old-kcc-runner"
  stop_pid "${NEW_MGR_PID}" "new-kcc-runner"
  stop_pid "${MOCKGCP_PID}" "mockgcp-server"
  stop_pid "${ENVTEST_PID}" "envtest-server"
  if [[ -n "${OLD_WORKTREE}" && -d "${OLD_WORKTREE}" ]]; then
    log "cleanup: removing temporary git worktree ${OLD_WORKTREE}"
    git -C "${REPO_ROOT}" worktree remove --force "${OLD_WORKTREE}" >/dev/null 2>&1 || rm -rf "${OLD_WORKTREE}"
  fi
  exit "${rc}"
}
trap cleanup EXIT

wait_for_file() {
  local path="$1" pid="$2" name="$3" limit="${4:-240}"
  for _ in $(seq 1 "${limit}"); do
    [[ -f "${path}" ]] && return 0
    if ! kill -0 "${pid}" 2>/dev/null; then
      log "ERROR: ${name} exited early; check logs in ${RUN_DIR}"
      return 1
    fi
    sleep 1
  done
  log "ERROR: timed out waiting for ${name} ready file ${path}"
  return 1
}

render_manifest() {
  local src="$1" dst="$2" reconciler="${3:-default}"
  python3 -B "${SCRIPT_DIR}/helpers.py" render \
    --src "${src}" \
    --dst "${dst}" \
    --unique-id "${UNIQUE_ID}" \
    --project-id "${GCP_PROJECT_ID}" \
    --project-number "${GCP_PROJECT_NUMBER}" \
    --test-org-id "${TEST_ORG_ID:-}" \
    --test-folder-id "${TEST_FOLDER_ID:-}" \
    --test-billing-account-id "${TEST_BILLING_ACCOUNT_ID:-}" \
    --reconciler "${reconciler}" \
    --kind "${KIND}"
}

# Wait until every object in a rendered YAML manifest reaches Ready=True with
# observedGeneration == generation.
wait_manifest_ready() {
  local manifest="$1" phase="$2"
  local objs
  objs="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get -f "${manifest}" -o jsonpath='{range .items[*]}{.kind}/{.metadata.name}{"\n"}{end}' 2>/dev/null || true)"
  if [[ -z "${objs}" ]]; then
    objs="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get -f "${manifest}" -o jsonpath='{.kind}/{.metadata.name}{"\n"}')"
  fi
  local start
  start="$(date +%s)"
  while IFS= read -r obj; do
    [[ -z "${obj}" ]] && continue
    log "${phase}: waiting for ${obj} to become Ready..."
    while :; do
      local json gen ogen ready reason msg
      json="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${obj}" -o json 2>/dev/null || echo '{}')"
      gen="$(echo "${json}" | jq -r '.metadata.generation // empty')"
      ogen="$(echo "${json}" | jq -r '.status.observedGeneration // empty')"
      ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
      reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
      msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
      if [[ "${ready}" == "True" && -n "${gen}" && "${gen}" == "${ogen}" ]]; then
        log "${phase}: ${obj} Ready (gen=${gen} reason=${reason})"
        break
      fi
      if [[ "${phase}" == "phase2" && "${ready}" == "False" && "${reason}" == "UpdateFailed" ]]; then
        log "ERROR: ${phase}: ${obj} entered UpdateFailed during upgrade reconcile: ${msg}"
        return 1
      fi
      if (($(date +%s) - start > WAIT_TIMEOUT)); then
        log "ERROR: ${phase}: timed out waiting for ${obj} (ready=${ready} gen=${gen} ogen=${ogen} reason=${reason} msg=${msg})"
        return 1
      fi
      sleep 3
    done
  done <<<"${objs}"
}

# Check current Ready condition of a single Kind/name object (returns 0 iff Ready=True && reason==UpToDate).
check_object_ready() {
  local obj="$1"
  local json ready reason msg
  json="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${obj}" -o json 2>/dev/null || echo '{}')"
  ready="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].status // empty')"
  reason="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].reason // empty')"
  msg="$(echo "${json}" | jq -r '[.status.conditions[]? | select(.type=="Ready")][0].message // empty')"
  if [[ "${ready}" != "True" || "${reason}" != "UpToDate" ]]; then
    log "ERROR: phase2: ${obj} not Ready/UpToDate after upgrade reconcile (ready=${ready} reason=${reason} msg=${msg})"
    return 1
  fi
  log "phase2: ${obj} verified Ready/UpToDate"
  return 0
}

log "=== TF Field Backward-Compatibility Upgrade Test ==="
log "kind=${KIND} target=${TARGET} reconciler=${RECONCILER} base=${BASE_SHA} head=${HEAD_SHA}"
log "fixture=${FIXTURE_DIR} run_dir=${RUN_DIR}"

# 1. Resolve target GCP project & credentials.
if [[ "${TARGET}" == "real" ]]; then
  if [[ -z "${GCP_PROJECT_ID:-}" ]]; then
    GCP_PROJECT_ID="$(gcloud config get-value project 2>/dev/null || true)"
  fi
  if [[ -z "${GCP_PROJECT_ID}" ]]; then
    log "ERROR: GCP_PROJECT_ID must be set (or configured in gcloud) for --target=real"
    exit 1
  fi
  gcloud auth application-default print-access-token >/dev/null 2>&1 || {
    log "ERROR: ADC token missing; run 'gcloud auth application-default login'"
    exit 1
  }
  GCP_PROJECT_NUMBER="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(projectNumber)')"
  if [[ -z "${TEST_FOLDER_ID:-}" ]]; then
    parent_type="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.type)' 2>/dev/null || true)"
    if [[ "${parent_type}" == "folder" ]]; then
      TEST_FOLDER_ID="$(gcloud projects describe "${GCP_PROJECT_ID}" --format='value(parent.id)' 2>/dev/null || true)"
    fi
  fi
  if [[ -z "${TEST_ORG_ID:-}" ]]; then
    TEST_ORG_ID="$(gcloud projects get-ancestors "${GCP_PROJECT_ID}" 2>/dev/null | grep organization | cut -f1 -d ' ' || true)"
  fi
  if [[ -z "${TEST_BILLING_ACCOUNT_ID:-}" ]]; then
    TEST_BILLING_ACCOUNT_ID="$(gcloud billing projects describe "${GCP_PROJECT_ID}" --format='value(billingAccountName)' 2>/dev/null | cut -f2 -d/ || true)"
  fi
fi

# 2. Setup envtest assets.
# shellcheck disable=SC1091
source "${REPO_ROOT}/dev/tasks/setup-envtest"
export KUBEBUILDER_ASSETS

# 3. Create temporary git worktree at BASE_SHA and build binaries.
OLD_WORKTREE="$(mktemp -d /tmp/kcc-compat-base.XXXXXX)"
log "checking out base worktree at ${BASE_SHA} -> ${OLD_WORKTREE}"
git -C "${REPO_ROOT}" worktree add --detach "${OLD_WORKTREE}" "${BASE_SHA}" >>"${RUN_DIR}/build.log" 2>&1

mkdir -p "${OLD_WORKTREE}/hack/tf-compat-test/kcc-runner"
cp "${SCRIPT_DIR}/kcc-runner/main.go" "${OLD_WORKTREE}/hack/tf-compat-test/kcc-runner/main.go"

log "building envtest-server and new-kcc-runner from HEAD (${HEAD_SHA:0:10})..."
[[ -f "${BIN_DIR}/envtest-server" ]] || (cd "${REPO_ROOT}" && go build -o "${BIN_DIR}/envtest-server" ./hack/tf-compat-test/envtest-server) >>"${RUN_DIR}/build.log" 2>&1
[[ -f "${BIN_DIR}/new-kcc-runner-${HEAD_SHA:0:10}" ]] || (cd "${REPO_ROOT}" && go build -o "${BIN_DIR}/new-kcc-runner-${HEAD_SHA:0:10}" ./hack/tf-compat-test/kcc-runner) >>"${RUN_DIR}/build.log" 2>&1
if [[ "${TARGET}" == "mock" ]]; then
  log "building mockgcp-server from HEAD..."
  [[ -f "${BIN_DIR}/mockgcp-server" ]] || (cd "${REPO_ROOT}" && go build -o "${BIN_DIR}/mockgcp-server" ./hack/tf-compat-test/mockgcp-server) >>"${RUN_DIR}/build.log" 2>&1
fi

log "building old-kcc-runner from base (${BASE_SHA:0:10})..."
[[ -f "${BIN_DIR}/old-kcc-runner-${BASE_SHA:0:10}" ]] || (cd "${OLD_WORKTREE}" && go build -o "${BIN_DIR}/old-kcc-runner-${BASE_SHA:0:10}" ./hack/tf-compat-test/kcc-runner) >>"${RUN_DIR}/build.log" 2>&1

# 4. Select ONLY the base CRDs needed for --kind and dependencies.yaml (fast startup).
FIXTURE_MANIFESTS=("${FIXTURE_DIR}/create.yaml")
if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  FIXTURE_MANIFESTS+=("${FIXTURE_DIR}/dependencies.yaml")
fi
log "selecting scoped base CRDs for ${KIND} and dependencies..."
python3 -B "${SCRIPT_DIR}/helpers.py" select-crds \
  --kind "${KIND}" \
  --src-crd-dir "${OLD_WORKTREE}/config/crds/resources" \
  --dst-crd-dir "${RUN_DIR}/old-crds" \
  --manifests "${FIXTURE_MANIFESTS[@]}" | while IFS= read -r l; do log "${l}"; done

# Determine new CRD file(s) to apply during upgrade.
NEW_CRD_FILES=()
if [[ -n "${CRD_FILES_CSV}" ]]; then
  IFS=',' read -ra NEW_CRD_FILES <<<"${CRD_FILES_CSV}"
else
  while IFS= read -r rel; do
    [[ -n "${rel}" && -f "${REPO_ROOT}/${rel}" ]] && NEW_CRD_FILES+=("${REPO_ROOT}/${rel}")
  done < <(git -C "${REPO_ROOT}" diff --name-only "${BASE_SHA}...HEAD" -- config/crds/resources/)
  if [[ ${#NEW_CRD_FILES[@]} -eq 0 ]]; then
    found_crd="$(python3 -B "${SCRIPT_DIR}/helpers.py" find-crd --kind "${KIND}" --crd-dir "${REPO_ROOT}/config/crds/resources" || true)"
    if [[ -n "${found_crd}" ]]; then
      NEW_CRD_FILES+=("${found_crd}")
    fi
  fi
fi
if [[ ${#NEW_CRD_FILES[@]} -eq 0 ]]; then
  log "ERROR: could not locate new CRD file(s) for ${KIND}; pass --crd-files"
  exit 1
fi
log "new CRD file(s) for upgrade: ${NEW_CRD_FILES[*]}"

# 5. Start persistent envtest-server with scoped OLD CRDs.
KUBECONFIG="${RUN_DIR}/kubeconfig"
export KUBECONFIG
ENVTEST_ENV="${RUN_DIR}/envtest.env"
ENVTEST_READY="${RUN_DIR}/.envtest-ready"
OLD_CRD_DIRS="${RUN_DIR}/old-crds,${OLD_WORKTREE}/operator/config/crd/bases"
log "starting envtest-server with scoped base CRDs..."
(cd "${OLD_WORKTREE}" && "${BIN_DIR}/envtest-server" \
  --crd-dirs "${OLD_CRD_DIRS}" \
  --kubeconfig-out "${KUBECONFIG}" \
  --env-out "${ENVTEST_ENV}" \
  --ready-file "${ENVTEST_READY}") >"${RUN_DIR}/envtest.log" 2>&1 &
ENVTEST_PID=$!
wait_for_file "${ENVTEST_READY}" "${ENVTEST_PID}" "envtest-server" 240
# shellcheck disable=SC1090
source "${ENVTEST_ENV}"

# 6. Optionally start persistent mockgcp-server.
MOCK_ARGS=()
if [[ "${TARGET}" == "mock" ]]; then
  MOCK_ENV="${RUN_DIR}/mockgcp.env"
  MOCK_READY="${RUN_DIR}/.mockgcp-ready"
  log "starting mockgcp-server..."
  (cd "${REPO_ROOT}" && "${BIN_DIR}/mockgcp-server" \
    --kubeconfig "${KUBECONFIG}" \
    --env-out "${MOCK_ENV}" \
    --ready-file "${MOCK_READY}") >"${RUN_DIR}/mockgcp.log" 2>&1 &
  MOCKGCP_PID=$!
  wait_for_file "${MOCK_READY}" "${MOCKGCP_PID}" "mockgcp-server" 120
  # shellcheck disable=SC1090
  source "${MOCK_ENV}"
  GCP_PROJECT_ID="${COMPAT_MOCK_PROJECT_ID}"
  GCP_PROJECT_NUMBER="${COMPAT_MOCK_PROJECT_NUMBER}"
  TEST_ORG_ID="${TEST_ORG_ID:-123450001}"
  TEST_FOLDER_ID="${TEST_FOLDER_ID:-123451001}"
  TEST_BILLING_ACCOUNT_ID="${TEST_BILLING_ACCOUNT_ID:-123456-777777-000001}"
  MOCK_ARGS=(--mock-http-url "${COMPAT_MOCK_HTTP_URL}" --mock-grpc-addr "${COMPAT_MOCK_GRPC_ADDR}")
fi

# 7. Create test namespace.
kubectl --kubeconfig "${KUBECONFIG}" create namespace "${NAMESPACE}" >/dev/null
kubectl --kubeconfig "${KUBECONFIG}" annotate namespace "${NAMESPACE}" "cnrm.cloud.google.com/project-id=${GCP_PROJECT_ID}" >/dev/null
if [[ -n "${STATE_INTO_SPEC}" ]]; then
  kubectl --kubeconfig "${KUBECONFIG}" annotate namespace "${NAMESPACE}" "cnrm.cloud.google.com/state-into-spec=${STATE_INTO_SPEC}" >/dev/null
fi

# 8. Phase 1: Start OLD controller and apply resource(s).
OLD_READY="${RUN_DIR}/.old-kcc-ready"
OLD_HTTP_LOG="${RUN_DIR}/phase1-old-http.jsonl"
log "Phase 1: starting old-kcc-runner (${BASE_SHA:0:10})..."
(cd "${OLD_WORKTREE}" && "${BIN_DIR}/old-kcc-runner-${BASE_SHA:0:10}" \
  --kubeconfig "${KUBECONFIG}" \
  --ready-file "${OLD_READY}" \
  --http-log-out "${OLD_HTTP_LOG}" \
  --webhook-host "${COMPAT_WEBHOOK_HOST}" \
  --webhook-port "${COMPAT_WEBHOOK_PORT}" \
  --webhook-cert-dir "${COMPAT_WEBHOOK_CERT_DIR}" \
  "${MOCK_ARGS[@]}") >"${RUN_DIR}/old-manager.log" 2>&1 &
OLD_MGR_PID=$!
wait_for_file "${OLD_READY}" "${OLD_MGR_PID}" "old-kcc-runner" 240

if [[ -f "${FIXTURE_DIR}/dependencies.yaml" ]]; then
  APPLIED_DEPS="${RUN_DIR}/rendered/dependencies.yaml"
  render_manifest "${FIXTURE_DIR}/dependencies.yaml" "${APPLIED_DEPS}"
  log "Phase 1: applying dependencies.yaml..."
  kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" apply -f "${APPLIED_DEPS}" >>"${RUN_DIR}/k8s/phase1-deps-apply.txt" 2>&1
  wait_manifest_ready "${APPLIED_DEPS}" "phase1-deps"
fi

APPLIED_PRIMARY="${RUN_DIR}/rendered/create.yaml"
render_manifest "${FIXTURE_DIR}/create.yaml" "${APPLIED_PRIMARY}" "${RECONCILER}"
log "Phase 1: applying create.yaml (without new field, reconciler=${RECONCILER})..."
kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" apply -f "${APPLIED_PRIMARY}" >>"${RUN_DIR}/k8s/phase1-create-apply.txt" 2>&1
wait_manifest_ready "${APPLIED_PRIMARY}" "phase1"

PRIMARY_REF="$(python3 -B "${SCRIPT_DIR}/helpers.py" primary-ref --kind "${KIND}" --create-yaml "${APPLIED_PRIMARY}")"
PRIMARY_KIND="${PRIMARY_REF%%/*}"
PRIMARY_NAME="${PRIMARY_REF#*/}"
kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${PRIMARY_REF}" -o yaml >"${RUN_DIR}/k8s/phase1-object.yaml"
PRE_UPGRADE_RV="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${PRIMARY_REF}" -o jsonpath='{.metadata.resourceVersion}')"
log "Phase 1 complete: ${PRIMARY_REF} Ready (rv=${PRE_UPGRADE_RV})"

# 9. Kill OLD controller.
stop_pid "${OLD_MGR_PID}" "old-kcc-runner"
OLD_MGR_PID=""

# 10. Apply NEW CRD(s) from HEAD.
for crd in "${NEW_CRD_FILES[@]}"; do
  log "Upgrade: applying new CRD $(basename "${crd}")..."
  kubectl --kubeconfig "${KUBECONFIG}" apply --server-side --force-conflicts -f "${crd}" >>"${RUN_DIR}/k8s/crd-upgrade.txt" 2>&1
done

# 11. Phase 2: Start NEW controller and wait deterministically for upgrade reconcile.
PHASE2_START_UTC="$(ts_utc)"
NEW_READY="${RUN_DIR}/.new-kcc-ready"
NEW_HTTP_LOG="${RUN_DIR}/phase2-new-http.jsonl"
NEW_RECONCILE_LOG="${RUN_DIR}/phase2-reconcile.jsonl"
: >"${NEW_HTTP_LOG}"
: >"${NEW_RECONCILE_LOG}"
log "Phase 2: starting new-kcc-runner (${HEAD_SHA:0:10})..."
(cd "${REPO_ROOT}" && "${BIN_DIR}/new-kcc-runner-${HEAD_SHA:0:10}" \
  --kubeconfig "${KUBECONFIG}" \
  --ready-file "${NEW_READY}" \
  --http-log-out "${NEW_HTTP_LOG}" \
  --reconcile-log-out "${NEW_RECONCILE_LOG}" \
  --webhook-host "${COMPAT_WEBHOOK_HOST}" \
  --webhook-port "${COMPAT_WEBHOOK_PORT}" \
  --webhook-cert-dir "${COMPAT_WEBHOOK_CERT_DIR}" \
  "${MOCK_ARGS[@]}") >"${RUN_DIR}/new-manager.log" 2>&1 &
NEW_MGR_PID=$!
wait_for_file "${NEW_READY}" "${NEW_MGR_PID}" "new-kcc-runner" 240

# Wait for initial controller registration/reconcile, then patch a no-op
# annotation to guarantee a full reconciliation pass after registration.
TOUCH_UTC="$(ts_utc)"
log "Phase 2: applying no-op reconcile annotation to ${PRIMARY_REF} at ${TOUCH_UTC}..."
kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" patch "${PRIMARY_REF}" --type=merge \
  -p '{"metadata":{"annotations":{"test.cnrm.cloud.google.com/reconcile-cookie":"compat-upgrade-v1"}}}' >>"${RUN_DIR}/k8s/phase2-touch.txt" 2>&1
POST_TOUCH_RV="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${PRIMARY_REF}" -o jsonpath='{.metadata.resourceVersion}')"
log "Phase 2: patched ${PRIMARY_REF} (post-touch rv=${POST_TOUCH_RV}); waiting for reconcile_end..."

# Deterministically wait for OnReconcileEnd from new-kcc-runner for PRIMARY_REF
# at or after TOUCH_UTC with resourceVersion >= POST_TOUCH_RV. Never abort
# before analyze.py and REPORT.md are written.
EXPECTED_RECONCILER=""
if [[ "${RECONCILER}" == "direct" ]]; then
  EXPECTED_RECONCILER="direct"
fi
PHASE2_STATUS_RC=0
PHASE2_RECONCILE_NOTE=""
set +e
RECONCILE_EVENT="$(python3 -B "${SCRIPT_DIR}/helpers.py" wait-reconcile \
  --log "${NEW_RECONCILE_LOG}" \
  --kind "${PRIMARY_KIND}" \
  --namespace "${NAMESPACE}" \
  --name "${PRIMARY_NAME}" \
  --after "${TOUCH_UTC}" \
  --min-rv "${POST_TOUCH_RV}" \
  --expected-reconciler "${EXPECTED_RECONCILER}" \
  --timeout "${WAIT_TIMEOUT}" \
  --pid "${NEW_MGR_PID}" 2>"${RUN_DIR}/phase2-wait.err")"
WAIT_RC=$?
set -e

if [[ "${WAIT_RC}" -ne 0 ]]; then
  PHASE2_STATUS_RC=1
  PHASE2_RECONCILE_NOTE="Phase 2 reconcile failed (exit ${WAIT_RC}): $(cat "${RUN_DIR}/phase2-wait.err" 2>/dev/null || true) ${RECONCILE_EVENT}"
  log "ERROR: ${PHASE2_RECONCILE_NOTE}"
else
  log "Phase 2: deterministic reconcile_end received: ${RECONCILE_EVENT}"
  set +e
  check_object_ready "${PRIMARY_REF}"
  READY_RC=$?
  set -e
  if [[ "${READY_RC}" -ne 0 ]]; then
    PHASE2_STATUS_RC=1
    PHASE2_RECONCILE_NOTE="Resource was not Ready/UpToDate after Phase 2 reconcile."
  fi
fi

PHASE2_END_UTC="$(ts_utc)"
kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${PRIMARY_REF}" -o yaml >"${RUN_DIR}/k8s/phase2-object.yaml" 2>&1 || true

# Freeze Phase 2 traffic snapshot BEFORE cleanup starts!
UPGRADE_HTTP_LOG="${RUN_DIR}/phase2-upgrade-http.jsonl"
cp "${NEW_HTTP_LOG}" "${UPGRADE_HTTP_LOG}"

# 12. Analyze Phase 2 traffic for >=1 successful read, 0 failed reads, 0 mutations.
ANALYZE_JSON="${RUN_DIR}/analyze.json"
ANALYZE_MD="${RUN_DIR}/analyze.md"
set +e
python3 -B "${SCRIPT_DIR}/analyze.py" \
  --log "${UPGRADE_HTTP_LOG}" \
  --report-out "${ANALYZE_MD}" \
  --json-out "${ANALYZE_JSON}"
ANALYZE_RC=$?
set -e

FINAL_RC=0
if [[ "${PHASE2_STATUS_RC}" -ne 0 || "${ANALYZE_RC}" -ne 0 ]]; then
  FINAL_RC=1
fi

ACTUAL_RECONCILER="$(echo "${RECONCILE_EVENT}" | jq -r '.reconciler // empty' 2>/dev/null || true)"
if [[ -z "${ACTUAL_RECONCILER}" ]]; then
  ACTUAL_RECONCILER="${RECONCILER}"
fi

{
  echo "# TF Field Backward-Compatibility Upgrade Report"
  echo ""
  echo "- **Kind:** \`${KIND}\`"
  echo "- **Primary resource:** \`${PRIMARY_REF}\`"
  echo "- **Reconciler:** \`${ACTUAL_RECONCILER}\` (requested: \`${RECONCILER}\`)"
  echo "- **Fixture:** \`${FIXTURE_DIR}\`"
  echo "- **Target:** \`${TARGET}\` (project: \`${GCP_PROJECT_ID}\`)"
  echo "- **Base SHA (old controller):** \`${BASE_SHA}\`"
  echo "- **Head SHA (new controller):** \`${HEAD_SHA}\`"
  echo "- **State-into-spec override:** \`${STATE_INTO_SPEC:-default (absent)}\`"
  echo "- **Phase 2 window (UTC):** \`${PHASE2_START_UTC}\` .. \`${PHASE2_END_UTC}\`"
  if [[ -n "${PHASE2_RECONCILE_NOTE}" ]]; then
    echo "- **Phase 2 reconcile status:** **FAIL** — ${PHASE2_RECONCILE_NOTE}"
  else
    echo "- **Phase 2 reconcile status:** **PASS** (reconcile_end verified, object Ready/UpToDate)"
  fi
  echo ""
  cat "${ANALYZE_MD}"
} >"${RUN_DIR}/REPORT.md"

# 13. Emit Cloud Logging audit marker on real-GCP PASS.
if [[ "${TARGET}" == "real" && "${FINAL_RC}" -eq 0 ]]; then
  READ_COUNT="$(jq -r '.ok_read_count' "${ANALYZE_JSON}")"
  MUTATION_COUNT="$(jq -r '.mutation_count' "${ANALYZE_JSON}")"
  TOKEN="$(gcloud auth application-default print-access-token 2>/dev/null || true)"
  if [[ -n "${TOKEN}" ]]; then
    MARKER_PAYLOAD="$(jq -n \
      --arg logName "projects/${GCP_PROJECT_ID}/logs/kcc-e2e-actuation-audit" \
      --arg kind "${KIND}" \
      --arg reconciler "${ACTUAL_RECONCILER}" \
      --arg fixture "${FIXTURE_DIR#${REPO_ROOT}/}" \
      --arg baseSha "${BASE_SHA}" \
      --arg headSha "${HEAD_SHA}" \
      --arg phase2Start "${PHASE2_START_UTC}" \
      --arg phase2End "${PHASE2_END_UTC}" \
      --argjson readCount "${READ_COUNT}" \
      --argjson mutationCount "${MUTATION_COUNT}" \
      '{
        entries: [{
          logName: $logName,
          resource: { type: "global" },
          jsonPayload: {
            event: "COMPAT_UPGRADE_VERIFIED",
            kind: $kind,
            reconciler: $reconciler,
            fixture: $fixture,
            baseSha: $baseSha,
            headSha: $headSha,
            phase2Start: $phase2Start,
            phase2End: $phase2End,
            readCount: $readCount,
            mutationCount: $mutationCount
          }
        }]
      }')"
    MARKER_STATUS="$(curl -s -o "${RUN_DIR}/audit-marker-resp.json" -w "%{http_code}" \
      -X POST "https://logging.googleapis.com/v2/entries:write" \
      -H "Authorization: Bearer ${TOKEN}" \
      -H "Content-Type: application/json" \
      -H "X-Goog-User-Project: ${GCP_PROJECT_ID}" \
      -d "${MARKER_PAYLOAD}" || true)"
    log "emitted COMPAT_UPGRADE_VERIFIED audit marker (HTTP ${MARKER_STATUS})"
  else
    log "WARNING: could not obtain ADC token to emit COMPAT_UPGRADE_VERIFIED marker"
  fi
fi

cat "${RUN_DIR}/REPORT.md"
log "full receipts written to ${RUN_DIR}"
exit "${FINAL_RC}"
