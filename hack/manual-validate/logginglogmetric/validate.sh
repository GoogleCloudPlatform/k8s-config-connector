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

# Human-style validation of the LoggingLogMetric controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/logginglogmetric/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/logging/v1beta1/logginglogmetric/linearlogmetric)
#   FUNCTIONAL=1     run functional check (list metrics and write test log entry)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/logging/v1beta1/logginglogmetric/linearlogmetric"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
fi
RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init LoggingLogMetric
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

CREATE_SRC="${FIXTURE_DIR}/create.yaml"
UPDATE_SRC="${FIXTURE_DIR}/update.yaml"
DEPS_SRC="${FIXTURE_DIR}/dependencies.yaml"

CREATE="$(mv_render "${CREATE_SRC}" create.yaml)"
METRIC_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" )"
METRIC_K8S="${METRIC_K8S:-logginglogmetric-${MV_UNIQUE_ID}}"

METRIC_ID="$(grep -m1 '^[[:space:]]*resourceID:[[:space:]]*' "${CREATE}" | awk '{print $2}' | tr -d "\"'" || true)"
METRIC_ID="${METRIC_ID:-${METRIC_K8S}}"

API_BASE="https://logging.googleapis.com/v2"
METRIC_URL="${API_BASE}/projects/${GCP_PROJECT_ID}/metrics/${METRIC_ID}"

# Helper to extract JSON payload from mv_cli output
mv_strip_cli_json() {
  local src="$1" dst="$2"
  python3 -c "
import sys, json
src = sys.argv[1]
dst = sys.argv[2]
with open(src) as f:
    text = f.read()
lines = [l for l in text.splitlines() if not l.startswith('$ ') and not l.startswith('exit_code: ')]
json_str = ''
for i in range(len(lines)):
    for j in range(len(lines), i, -1):
        candidate = '\n'.join(lines[i:j]).strip()
        if (candidate.startswith('{') and candidate.endswith('}')) or (candidate.startswith('[') and candidate.endswith(']')):
            try:
                json.loads(candidate)
                if len(candidate) > len(json_str):
                    json_str = candidate
            except:
                pass
if not json_str:
    json_str = '{}'
with open(dst, 'w') as f:
    f.write(json_str)
" "${src}" "${dst}"
}

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    if [[ -n "${METRIC_K8S:-}" ]]; then
      mv_kubectl get logginglogmetric "${METRIC_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup LoggingLogMetric "${METRIC_K8S}" 300
    fi
    if [[ -f "${DEPS_SRC}" && -n "${DEP_BUCKET_K8S:-}" ]]; then
      mv_kubectl get logginglogbucket "${DEP_BUCKET_K8S}" >/dev/null 2>&1 && \
        mv_delete cleanup LoggingLogBucket "${DEP_BUCKET_K8S}" 300
    fi
  fi

  local code
  code="$(mv_rest cleanup leakcheck-metric GET "${METRIC_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (metric gone)" PASS cloud/cleanup-leakcheck-metric.json "HTTP 404"
  elif [[ "${code}" == "200" ]]; then
    mv_record cleanup "no leaked GCP resources (metric active)" FAIL cloud/cleanup-leakcheck-metric.json \
      "HTTP 200; clean up manually: gcloud logging metrics delete ${METRIC_ID} --project=${GCP_PROJECT_ID} --quiet"
  else
    mv_record cleanup "no leaked GCP resources (metric check)" FAIL cloud/cleanup-leakcheck-metric.json \
      "could not verify (HTTP ${code}); check manually: gcloud logging metrics describe ${METRIC_ID} --project=${GCP_PROJECT_ID}"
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
# Every API the controller and out-of-band checks call
mv_enable_apis setup logging.googleapis.com cloudresourcemanager.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -f "${DEPS_SRC}" ]]; then
  DEPS="$(mv_render "${DEPS_SRC}" dependencies.yaml)"
  mv_apply deps "${DEPS}"
  DEP_BUCKET_K8S="$(grep -m1 '^[[:space:]]*name:[[:space:]]*' "${DEPS}" | awk '{print $2}' | tr -d "\"'" || true)"
  if [[ -n "${DEP_BUCKET_K8S}" ]]; then
    mv_wait_ready deps LoggingLogBucket "${DEP_BUCKET_K8S}" 300
  fi
else
  mv_record deps "dependencies" INFO "" "none required"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create LoggingLogMetric "${METRIC_K8S}" 60 || true
SNAP="$(mv_snapshot create LoggingLogMetric "${METRIC_K8S}")"
GEN_CREATE="$(jq -r '.metadata.generation // 1' "${SNAP}")"

# Record status.externalRef added in #18905
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

# Cloud REST read
mv_wait_http create metric "${METRIC_URL}" 200 30

# Verify every spec field against cloud value
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec.description" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.description // empty' "${WANT_DESC}"
fi

WANT_FILTER="$(jq -r '.spec.filter // empty' "${SNAP}")"
if [[ -n "${WANT_FILTER}" ]]; then
  mv_expect_jq create "cloud filter matches spec.filter" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.filter // empty' "${WANT_FILTER}"
fi

WANT_DISABLED="$(jq -r '(.spec.disabled // false) | tostring' "${SNAP}")"
mv_expect_jq create "cloud disabled matches spec.disabled" \
  "${MV_RUN_DIR}/cloud/create-metric.json" '(.disabled // false) | tostring' "${WANT_DISABLED}"

WANT_DISPLAY_NAME="$(jq -r '.spec.metricDescriptor.displayName // empty' "${SNAP}")"
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud metricDescriptor.displayName matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.metricDescriptor.displayName // empty' "${WANT_DISPLAY_NAME}"
fi

WANT_KIND="$(jq -r '.spec.metricDescriptor.metricKind // empty' "${SNAP}")"
if [[ -n "${WANT_KIND}" ]]; then
  mv_expect_jq create "cloud metricDescriptor.metricKind matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.metricDescriptor.metricKind // empty' "${WANT_KIND}"
fi

WANT_VALUE_TYPE="$(jq -r '.spec.metricDescriptor.valueType // empty' "${SNAP}")"
if [[ -n "${WANT_VALUE_TYPE}" ]]; then
  mv_expect_jq create "cloud metricDescriptor.valueType matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.metricDescriptor.valueType // empty' "${WANT_VALUE_TYPE}"
fi

WANT_UNIT="$(jq -r '.spec.metricDescriptor.unit // empty' "${SNAP}")"
if [[ -n "${WANT_UNIT}" ]]; then
  mv_expect_jq create "cloud metricDescriptor.unit matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.metricDescriptor.unit // empty' "${WANT_UNIT}"
fi

WANT_LABEL_KEYS="$(jq -r '[.spec.metricDescriptor.labels[]?.key] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_LABEL_KEYS}" ]]; then
  GOT_LABEL_KEYS="$(jq -r '[.metricDescriptor.labels[]?.key] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-metric.json")"
  mv_expect_eq create "cloud metricDescriptor label keys match spec" "${WANT_LABEL_KEYS}" "${GOT_LABEL_KEYS}" cloud/create-metric.json
fi

WANT_VAL_EXTRACTOR="$(jq -r '.spec.valueExtractor // empty' "${SNAP}")"
if [[ -n "${WANT_VAL_EXTRACTOR}" ]]; then
  mv_expect_jq create "cloud valueExtractor matches spec.valueExtractor" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.valueExtractor // empty' "${WANT_VAL_EXTRACTOR}"
fi

WANT_EXTRACTOR_KEYS="$(jq -r '[.spec.labelExtractors // {} | keys[]] | sort | join(",")' "${SNAP}")"
if [[ -n "${WANT_EXTRACTOR_KEYS}" ]]; then
  GOT_EXTRACTOR_KEYS="$(jq -r '[.labelExtractors // {} | keys[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/create-metric.json")"
  mv_expect_eq create "cloud labelExtractors keys match spec" "${WANT_EXTRACTOR_KEYS}" "${GOT_EXTRACTOR_KEYS}" cloud/create-metric.json
fi

# Linear buckets
WANT_NUM_BUCKETS="$(jq -r '.spec.bucketOptions.linearBuckets.numFiniteBuckets // empty' "${SNAP}")"
if [[ -n "${WANT_NUM_BUCKETS}" ]]; then
  mv_expect_jq create "cloud bucketOptions.linearBuckets.numFiniteBuckets matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '(.bucketOptions.linearBuckets.numFiniteBuckets // empty) | tostring' "${WANT_NUM_BUCKETS}"
  WANT_WIDTH="$(jq -r '.spec.bucketOptions.linearBuckets.width // empty' "${SNAP}")"
  mv_expect_jq create "cloud bucketOptions.linearBuckets.width matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '(.bucketOptions.linearBuckets.width // empty) | tostring' "${WANT_WIDTH}"
  WANT_OFFSET="$(jq -r '.spec.bucketOptions.linearBuckets.offset // empty' "${SNAP}")"
  mv_expect_jq create "cloud bucketOptions.linearBuckets.offset matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '(.bucketOptions.linearBuckets.offset // empty) | tostring' "${WANT_OFFSET}"
fi

# Explicit buckets (if variant sets it)
WANT_EXPLICIT_BOUNDS="$(jq -r '[.spec.bucketOptions.explicitBuckets.bounds[]?] | join(",")' "${SNAP}")"
if [[ -n "${WANT_EXPLICIT_BOUNDS}" ]]; then
  GOT_EXPLICIT_BOUNDS="$(jq -r '[.bucketOptions.explicitBuckets.bounds[]?] | join(",")' "${MV_RUN_DIR}/cloud/create-metric.json")"
  mv_expect_eq create "cloud bucketOptions.explicitBuckets.bounds match spec" "${WANT_EXPLICIT_BOUNDS}" "${GOT_EXPLICIT_BOUNDS}" cloud/create-metric.json
fi

# Exponential buckets (if variant sets it)
WANT_EXP_NUM="$(jq -r '.spec.bucketOptions.exponentialBuckets.numFiniteBuckets // empty' "${SNAP}")"
if [[ -n "${WANT_EXP_NUM}" ]]; then
  mv_expect_jq create "cloud bucketOptions.exponentialBuckets.numFiniteBuckets matches spec" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '(.bucketOptions.exponentialBuckets.numFiniteBuckets // empty) | tostring' "${WANT_EXP_NUM}"
fi

# Bucket name (if variant sets loggingLogBucketRef)
WANT_BUCKET_NAME="$(jq -r '.spec.loggingLogBucketRef.external // empty' "${SNAP}")"
if [[ -n "${WANT_BUCKET_NAME}" ]]; then
  mv_expect_jq create "cloud bucketName matches spec.loggingLogBucketRef" \
    "${MV_RUN_DIR}/cloud/create-metric.json" '.bucketName // empty' "${WANT_BUCKET_NAME}"
fi

# gcloud describe out-of-band check
mv_cli create gcloud-describe -- gcloud logging metrics describe "${METRIC_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe metric name matches metric ID" \
  "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name // empty' "${METRIC_ID}"

# Functional checks:
# 1. Metric is listed in gcloud logging metrics list
# 2. Write a test log entry matching the metric filter
if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli create gcloud-list -- gcloud logging metrics list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_METRIC="$(jq -r --arg id "${METRIC_ID}" 'if type=="array" then ([.[].name // empty] | contains([$id]) | tostring) else "false" end' "${MV_RUN_DIR}/cloud/create-gcloud-list.json" 2>/dev/null || echo "false")"
  mv_expect_eq create "functional check: metric is discoverable in gcloud logging metrics list" "true" "${FOUND_METRIC}" cloud/create-gcloud-list.json

  mv_cli create write-test-log -- gcloud logging write "mv-probe-${MV_UNIQUE_ID}" '{"request": 10, "id": 123}' \
    --payload-type=json --severity=ERROR --monitored-resource-type=gae_app \
    --monitored-resource-labels=module_id=default,version_id=v1 --project="${GCP_PROJECT_ID}" || true
  if grep -q "exit_code: 0" "${MV_RUN_DIR}/cloud/create-write-test-log.txt"; then
    mv_record create "functional check: wrote test log matching metric filter" PASS cloud/create-write-test-log.txt "exit_code: 0"
  else
    mv_record create "functional check: wrote test log matching metric filter" FAIL cloud/create-write-test-log.txt "exit_code non-zero"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -f "${UPDATE_SRC}" ]]; then
  UPDATE="$(mv_render "${UPDATE_SRC}" update.yaml)"
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update LoggingLogMetric "${METRIC_K8S}" 60 || true
  SNAP_UPD="$(mv_snapshot update LoggingLogMetric "${METRIC_K8S}")"
  WANT_GEN=$(( ${GEN_CREATE:-1} + 1 ))
  mv_expect_jq update "k8s generation advanced to ${WANT_GEN}" "${SNAP_UPD}" '.metadata.generation' "${WANT_GEN}"

  mv_record update "status.externalRef" INFO "${SNAP_UPD#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP_UPD}")"

  mv_wait_http update metric "${METRIC_URL}" 200 30

  WANT_DESC_UPD="$(jq -r '.spec.description // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_DESC_UPD}" ]]; then
    mv_expect_jq update "cloud description updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '.description // empty' "${WANT_DESC_UPD}"
  fi

  WANT_FILTER_UPD="$(jq -r '.spec.filter // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_FILTER_UPD}" ]]; then
    mv_expect_jq update "cloud filter updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '.filter // empty' "${WANT_FILTER_UPD}"
  fi

  WANT_DISABLED_UPD="$(jq -r '(.spec.disabled // false) | tostring' "${SNAP_UPD}")"
  mv_expect_jq update "cloud disabled updated to new spec value" \
    "${MV_RUN_DIR}/cloud/update-metric.json" '(.disabled // false) | tostring' "${WANT_DISABLED_UPD}"

  WANT_DISPLAY_NAME_UPD="$(jq -r '.spec.metricDescriptor.displayName // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_DISPLAY_NAME_UPD}" ]]; then
    mv_expect_jq update "cloud metricDescriptor.displayName updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '.metricDescriptor.displayName // empty' "${WANT_DISPLAY_NAME_UPD}"
  fi

  WANT_UNIT_UPD="$(jq -r '.spec.metricDescriptor.unit // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_UNIT_UPD}" ]]; then
    mv_expect_jq update "cloud metricDescriptor.unit updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '.metricDescriptor.unit // empty' "${WANT_UNIT_UPD}"
  fi

  WANT_LABEL_KEYS_UPD="$(jq -r '[.spec.metricDescriptor.labels[]?.key] | sort | join(",")' "${SNAP_UPD}")"
  if [[ -n "${WANT_LABEL_KEYS_UPD}" ]]; then
    GOT_LABEL_KEYS_UPD="$(jq -r '[.metricDescriptor.labels[]?.key] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-metric.json")"
    mv_expect_eq update "cloud metricDescriptor label keys updated to new spec" "${WANT_LABEL_KEYS_UPD}" "${GOT_LABEL_KEYS_UPD}" cloud/update-metric.json
  fi

  WANT_VAL_EXTRACTOR_UPD="$(jq -r '.spec.valueExtractor // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_VAL_EXTRACTOR_UPD}" ]]; then
    mv_expect_jq update "cloud valueExtractor updated to new spec value" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '.valueExtractor // empty' "${WANT_VAL_EXTRACTOR_UPD}"
  fi

  WANT_EXTRACTOR_KEYS_UPD="$(jq -r '[.spec.labelExtractors // {} | keys[]] | sort | join(",")' "${SNAP_UPD}")"
  if [[ -n "${WANT_EXTRACTOR_KEYS_UPD}" ]]; then
    GOT_EXTRACTOR_KEYS_UPD="$(jq -r '[.labelExtractors // {} | keys[]] | sort | join(",")' "${MV_RUN_DIR}/cloud/update-metric.json")"
    mv_expect_eq update "cloud labelExtractors keys updated to new spec" "${WANT_EXTRACTOR_KEYS_UPD}" "${GOT_EXTRACTOR_KEYS_UPD}" cloud/update-metric.json
  fi

  WANT_NUM_BUCKETS_UPD="$(jq -r '.spec.bucketOptions.linearBuckets.numFiniteBuckets // empty' "${SNAP_UPD}")"
  if [[ -n "${WANT_NUM_BUCKETS_UPD}" ]]; then
    mv_expect_jq update "cloud bucketOptions.linearBuckets.numFiniteBuckets updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '(.bucketOptions.linearBuckets.numFiniteBuckets // empty) | tostring' "${WANT_NUM_BUCKETS_UPD}"
    WANT_WIDTH_UPD="$(jq -r '.spec.bucketOptions.linearBuckets.width // empty' "${SNAP_UPD}")"
    mv_expect_jq update "cloud bucketOptions.linearBuckets.width updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '(.bucketOptions.linearBuckets.width // empty) | tostring' "${WANT_WIDTH_UPD}"
    WANT_OFFSET_UPD="$(jq -r '.spec.bucketOptions.linearBuckets.offset // empty' "${SNAP_UPD}")"
    mv_expect_jq update "cloud bucketOptions.linearBuckets.offset updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-metric.json" '(.bucketOptions.linearBuckets.offset // empty) | tostring' "${WANT_OFFSET_UPD}"
  fi

  mv_cli update gcloud-describe -- gcloud logging metrics describe "${METRIC_ID}" --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe disabled is true" \
    "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '(.disabled // false) | tostring' "true"
else
  mv_record update "update phase" INFO "" "no update.yaml in fixture"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady LoggingLogMetric "${METRIC_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '((([.status.conditions[]? | select(.type=="Ready")][0].status // "False") | tostring) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete LoggingLogMetric "${METRIC_K8S}" 300
mv_wait_http delete metric-gone "${METRIC_URL}" 404

EXPECTED_AUDIT="CreateLogMetric,DeleteLogMetric"
if [[ -f "${UPDATE_SRC}" ]]; then
  EXPECTED_AUDIT="CreateLogMetric,UpdateLogMetric,DeleteLogMetric"
fi
mv_expect_audit delete audit-metric "metrics/${METRIC_ID}" "${EXPECTED_AUDIT}" 90 || true

if [[ "${FUNCTIONAL}" == "1" ]]; then
  mv_cli delete gcloud-list-after-delete -- gcloud logging metrics list --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json"
  FOUND_AFTER_DEL="$(jq -r --arg id "${METRIC_ID}" 'if type=="array" then ([.[].name // empty] | contains([$id]) | tostring) else "false" end' "${MV_RUN_DIR}/cloud/delete-gcloud-list-after-delete.json" 2>/dev/null || echo "false")"
  mv_expect_eq delete "functional check: metric is no longer in gcloud logging metrics list" "false" "${FOUND_AFTER_DEL}" cloud/delete-gcloud-list-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
if [[ -f "${DEPS_SRC}" && -n "${DEP_BUCKET_K8S:-}" ]]; then
  mv_delete teardown LoggingLogBucket "${DEP_BUCKET_K8S}" 300
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
