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
#   1. Starts a persistent envtest apiserver with the base branch's CRDs.
#   2. Starts the OLD controller binary (built from --base-ref) and applies an
#      existing fixture (WITHOUT the newly added field); waits for Ready=True.
#   3. Kills the OLD controller binary.
#   4. Applies the NEW CRD(s) from HEAD and starts the NEW controller binary
#      (built from HEAD) with full GCP HTTP/gRPC traffic recording.
#   5. Triggers a no-op re-reconciliation of the existing resource and asserts:
#        - the resource remains Ready=True (UpToDate),
#        - the new controller performed >=1 GCP read (GET), and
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
  --state-into-spec <val>  Optional namespace annotation value (e.g. absent); default unset
  --crd-files <csv>        Comma-separated new CRD YAML files to apply on upgrade
                           (default: changed CRDs vs --base-ref, or Kind's CRD)
  --timeout <seconds>      Wait timeout for Ready/delete (default: 900)
  --run-dir <dir>          Output directory for receipts/logs
                           (default: artifactz/tf-compat/<Kind>/<UTC timestamp>)
  -h, --help               Show this help
EOF
}

KIND=""
FIXTURE_DIR=""
BASE_REF=""
TARGET="real"
STATE_INTO_SPEC=""
CRD_FILES_CSV=""
WAIT_TIMEOUT=900
RUN_DIR=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --kind) KIND="$2"; shift 2 ;;
    --fixture) FIXTURE_DIR="$2"; shift 2 ;;
    --base-ref) BASE_REF="$2"; shift 2 ;;
    --target) TARGET="$2"; shift 2 ;;
    --state-into-spec) STATE_INTO_SPEC="$2"; shift 2 ;;
    --crd-files) CRD_FILES_CSV="$2"; shift 2 ;;
    --timeout) WAIT_TIMEOUT="$2"; shift 2 ;;
    --run-dir) RUN_DIR="$2"; shift 2 ;;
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

ts_utc() { date -u +%Y-%m-%dT%H:%M:%SZ; }

RUN_TS="$(date -u +%Y%m%dT%H%M%SZ)"
RUN_DIR="${RUN_DIR:-${REPO_ROOT}/artifactz/tf-compat/${KIND}/${RUN_TS}}"
mkdir -p "${RUN_DIR}/rendered" "${RUN_DIR}/k8s"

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
  local src="$1" dst="$2"
  sed -e "s|\${uniqueId}|${UNIQUE_ID}|g" \
    -e "s|\${projectId}|${GCP_PROJECT_ID}|g" \
    -e "s|\${projectNumber}|${GCP_PROJECT_NUMBER}|g" \
    -e "s|\${futureTimestamp}|2035-01-01T10:00:00Z|g" \
    -e "s|\${TEST_ORG_ID}|\"${TEST_ORG_ID:-}\"|g" \
    -e "s|folders/\${TEST_FOLDER_ID}|folders/${TEST_FOLDER_ID:-}|g" \
    -e "s|\${TEST_FOLDER_ID}|\"${TEST_FOLDER_ID:-}\"|g" \
    -e "s|\${TEST_BILLING_ACCOUNT_ID}|${TEST_BILLING_ACCOUNT_ID:-}|g" \
    "${src}" >"${dst}"
  if grep -n '\${[A-Za-z_]*}' "${dst}" >&2; then
    log "ERROR: unresolved placeholder(s) remain in ${dst}"
    return 1
  fi
}

# Wait until every object in a rendered YAML manifest reaches Ready=True with observedGeneration == generation.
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

log "=== TF Field Backward-Compatibility Upgrade Test ==="
log "kind=${KIND} target=${TARGET} base=${BASE_SHA} head=${HEAD_SHA}"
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

if [[ ! -f "${OLD_WORKTREE}/hack/tf-compat-test/kcc-runner/main.go" ]]; then
  log "base commit predates hack/tf-compat-test; overlaying kcc-runner into temp worktree"
  mkdir -p "${OLD_WORKTREE}/hack/tf-compat-test/kcc-runner"
  cp "${SCRIPT_DIR}/kcc-runner/main.go" "${OLD_WORKTREE}/hack/tf-compat-test/kcc-runner/main.go"
fi

log "building envtest-server and new-kcc-runner from HEAD (${HEAD_SHA:0:10})..."
(cd "${REPO_ROOT}" && go build -o "${BIN_DIR}/envtest-server" ./hack/tf-compat-test/envtest-server) >>"${RUN_DIR}/build.log" 2>&1
(cd "${REPO_ROOT}" && go build -o "${BIN_DIR}/new-kcc-runner-${HEAD_SHA:0:10}" ./hack/tf-compat-test/kcc-runner) >>"${RUN_DIR}/build.log" 2>&1
if [[ "${TARGET}" == "mock" ]]; then
  log "building mockgcp-server from HEAD..."
  (cd "${REPO_ROOT}" && go build -o "${BIN_DIR}/mockgcp-server" ./hack/tf-compat-test/mockgcp-server) >>"${RUN_DIR}/build.log" 2>&1
fi

log "building old-kcc-runner from base (${BASE_SHA:0:10})..."
(cd "${OLD_WORKTREE}" && go build -o "${BIN_DIR}/old-kcc-runner-${BASE_SHA:0:10}" ./hack/tf-compat-test/kcc-runner) >>"${RUN_DIR}/build.log" 2>&1

# 4. Determine new CRD file(s) to apply during upgrade.
NEW_CRD_FILES=()
if [[ -n "${CRD_FILES_CSV}" ]]; then
  IFS=',' read -ra NEW_CRD_FILES <<<"${CRD_FILES_CSV}"
else
  while IFS= read -r rel; do
    [[ -n "${rel}" && -f "${REPO_ROOT}/${rel}" ]] && NEW_CRD_FILES+=("${REPO_ROOT}/${rel}")
  done < <(git -C "${REPO_ROOT}" diff --name-only "${BASE_SHA}...HEAD" -- config/crds/resources/)
  if [[ ${#NEW_CRD_FILES[@]} -eq 0 ]]; then
    # Fallback: locate CRD matching KIND.
    while IFS= read -r f; do
      [[ -n "${f}" ]] && NEW_CRD_FILES+=("${f}")
    done < <(grep -rl "kind: ${KIND}$" "${REPO_ROOT}/config/crds/resources/" || true)
  fi
fi
if [[ ${#NEW_CRD_FILES[@]} -eq 0 ]]; then
  log "ERROR: could not locate new CRD file(s) for ${KIND}; pass --crd-files"
  exit 1
fi
log "new CRD file(s) for upgrade: ${NEW_CRD_FILES[*]}"

# 5. Start persistent envtest-server with OLD CRDs.
KUBECONFIG="${RUN_DIR}/kubeconfig"
export KUBECONFIG
ENVTEST_ENV="${RUN_DIR}/envtest.env"
ENVTEST_READY="${RUN_DIR}/.envtest-ready"
OLD_CRD_DIRS="${OLD_WORKTREE}/config/crds/resources,${OLD_WORKTREE}/operator/config/crd/bases"
log "starting envtest-server with base CRDs..."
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
render_manifest "${FIXTURE_DIR}/create.yaml" "${APPLIED_PRIMARY}"
log "Phase 1: applying create.yaml (without new field)..."
kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" apply -f "${APPLIED_PRIMARY}" >>"${RUN_DIR}/k8s/phase1-create-apply.txt" 2>&1
wait_manifest_ready "${APPLIED_PRIMARY}" "phase1"

PRIMARY_REF="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get -f "${APPLIED_PRIMARY}" -o jsonpath='{.kind}/{.metadata.name}')"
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

# 11. Phase 2: Start NEW controller and trigger no-op reconciliation.
PHASE2_START_UTC="$(ts_utc)"
NEW_READY="${RUN_DIR}/.new-kcc-ready"
NEW_HTTP_LOG="${RUN_DIR}/phase2-new-http.jsonl"
: >"${NEW_HTTP_LOG}"
log "Phase 2: starting new-kcc-runner (${HEAD_SHA:0:10})..."
(cd "${REPO_ROOT}" && "${BIN_DIR}/new-kcc-runner-${HEAD_SHA:0:10}" \
  --kubeconfig "${KUBECONFIG}" \
  --ready-file "${NEW_READY}" \
  --http-log-out "${NEW_HTTP_LOG}" \
  --webhook-host "${COMPAT_WEBHOOK_HOST}" \
  --webhook-port "${COMPAT_WEBHOOK_PORT}" \
  --webhook-cert-dir "${COMPAT_WEBHOOK_CERT_DIR}" \
  "${MOCK_ARGS[@]}") >"${RUN_DIR}/new-manager.log" 2>&1 &
NEW_MGR_PID=$!
wait_for_file "${NEW_READY}" "${NEW_MGR_PID}" "new-kcc-runner" 240

# Wait briefly for initial informer sync reconciliation, then patch a no-op
# annotation to guarantee a full reconciliation pass by the new controller.
sleep 3
PRE_TOUCH_RV="$(kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${PRIMARY_REF}" -o jsonpath='{.metadata.resourceVersion}')"
log "Phase 2: applying no-op reconcile annotation to ${PRIMARY_REF} (rv=${PRE_TOUCH_RV})..."
kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" patch "${PRIMARY_REF}" --type=merge \
  -p '{"metadata":{"annotations":{"test.cnrm.cloud.google.com/reconcile-cookie":"compat-upgrade-v1"}}}' >>"${RUN_DIR}/k8s/phase2-touch.txt" 2>&1

# Wait for the new controller to process the reconcile and settle as Ready=True.
sleep 5
wait_manifest_ready "${APPLIED_PRIMARY}" "phase2"
sleep 3
PHASE2_END_UTC="$(ts_utc)"

kubectl --kubeconfig "${KUBECONFIG}" -n "${NAMESPACE}" get "${PRIMARY_REF}" -o yaml >"${RUN_DIR}/k8s/phase2-object.yaml"

# Freeze Phase 2 traffic snapshot BEFORE cleanup starts!
UPGRADE_HTTP_LOG="${RUN_DIR}/phase2-upgrade-http.jsonl"
cp "${NEW_HTTP_LOG}" "${UPGRADE_HTTP_LOG}"

# 12. Analyze Phase 2 traffic for ZERO mutating GCP API calls.
ANALYZE_JSON="${RUN_DIR}/analyze.json"
ANALYZE_MD="${RUN_DIR}/analyze.md"
set +e
python3 "${SCRIPT_DIR}/analyze.py" \
  --log "${UPGRADE_HTTP_LOG}" \
  --report-out "${ANALYZE_MD}" \
  --json-out "${ANALYZE_JSON}"
ANALYZE_RC=$?
set -e

{
  echo "# TF Field Backward-Compatibility Upgrade Report"
  echo ""
  echo "- **Kind:** \`${KIND}\`"
  echo "- **Fixture:** \`${FIXTURE_DIR}\`"
  echo "- **Target:** \`${TARGET}\` (project: \`${GCP_PROJECT_ID}\`)"
  echo "- **Base SHA (old controller):** \`${BASE_SHA}\`"
  echo "- **Head SHA (new controller):** \`${HEAD_SHA}\`"
  echo "- **State-into-spec override:** \`${STATE_INTO_SPEC:-default}\`"
  echo "- **Phase 2 window (UTC):** \`${PHASE2_START_UTC}\` .. \`${PHASE2_END_UTC}\`"
  echo ""
  cat "${ANALYZE_MD}"
} >"${RUN_DIR}/REPORT.md"

# 13. Emit Cloud Logging audit marker on real-GCP PASS.
if [[ "${TARGET}" == "real" && "${ANALYZE_RC}" -eq 0 ]]; then
  READ_COUNT="$(jq -r '.read_count' "${ANALYZE_JSON}")"
  MUTATION_COUNT="$(jq -r '.mutation_count' "${ANALYZE_JSON}")"
  TOKEN="$(gcloud auth application-default print-access-token 2>/dev/null || true)"
  if [[ -n "${TOKEN}" ]]; then
    MARKER_PAYLOAD="$(jq -n \
      --arg logName "projects/${GCP_PROJECT_ID}/logs/kcc-e2e-actuation-audit" \
      --arg kind "${KIND}" \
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
exit "${ANALYZE_RC}"
