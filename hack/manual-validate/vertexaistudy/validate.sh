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

# Human-style validation of the VertexAIStudy controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/vertexaistudy/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the vertexaistudy-maximal test fixture)
#   FUNCTIONAL=0     skip functional checks (create and list trials in the study)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/aiplatform/v1alpha1/vertexaistudy/vertexaistudy-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init VertexAIStudy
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

STUDY_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"
LOCATION="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('location') or 'us-central1')")"
DISPLAY_NAME="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc.get('spec', {}).get('displayName') or '')")"

AI_BASE="https://${LOCATION}-aiplatform.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
STUDIES_URL="${AI_BASE}/studies"
LOOKUP_URL="${STUDIES_URL}:lookup"
STUDY_ID=""
STUDY_URL=""

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get vertexaistudy "${STUDY_K8S}" >/dev/null 2>&1 && mv_delete cleanup VertexAIStudy "${STUDY_K8S}" 300
  fi

  # Leak check GCP via REST
  if [[ -n "${STUDY_URL:-}" ]]; then
    local code
    code="$(mv_rest cleanup leakcheck-study GET "${STUDY_URL}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (study gone)" PASS cloud/cleanup-leakcheck-study.json "HTTP 404"
    elif [[ "${code}" != "200" ]]; then
      mv_record cleanup "no leaked GCP resources (study gone)" FAIL cloud/cleanup-leakcheck-study.json \
        "could not verify (HTTP ${code}); check manually: curl -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${STUDY_URL}"
    else
      mv_record cleanup "no leaked GCP resources (study gone)" FAIL cloud/cleanup-leakcheck-study.json \
        "HTTP ${code}; clean up manually: curl -X DELETE -H \"Authorization: Bearer \$(gcloud auth application-default print-access-token)\" ${STUDY_URL}"
    fi
  else
    local lookup_body code
    lookup_body="{\"displayName\": \"${DISPLAY_NAME}\"}"
    code="$(mv_rest cleanup leakcheck-lookup POST "${LOOKUP_URL}" "${lookup_body}")"
    if [[ "${code}" == "404" ]]; then
      mv_record cleanup "no leaked GCP resources (study not found by lookup)" PASS cloud/cleanup-leakcheck-lookup.json "HTTP 404"
    elif [[ "${code}" == "200" ]]; then
      local found_name
      found_name="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/cleanup-leakcheck-lookup.json")"
      mv_record cleanup "no leaked GCP resources (study not found by lookup)" FAIL cloud/cleanup-leakcheck-lookup.json \
        "study still exists: ${found_name}"
    else
      mv_record cleanup "no leaked GCP resources" PASS cloud/cleanup-leakcheck-lookup.json "HTTP ${code}"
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

# Custom audit log check for Vizier Study:
# In Cloud Audit Logs:
# - CreateStudy request parent is projects/.../locations/..., and response.name contains the study ID.
# - DeleteStudy request resourceName is projects/.../locations/.../studies/{study_id}.
# Both write operations log methodName under VizierService ending in "Study" and contain the study_id.
expect_study_audit() {
  local phase="$1" label="$2" study_id="$3" want="$4" timeout="${5:-240}" start got out filter
  out="cloud/${phase}-${label}.json"
  filter="logName=\"projects/${GCP_PROJECT_ID}/logs/cloudaudit.googleapis.com%2Factivity\" AND protoPayload.serviceName=\"aiplatform.googleapis.com\" AND \"${study_id}\" AND timestamp>=\"${MV_STARTED_UTC}\""
  start=$(date +%s)
  while :; do
    gcloud logging read "${filter}" --project "${GCP_PROJECT_ID}" --order=asc --format=json \
      >"${MV_RUN_DIR}/${out}" 2>/dev/null || echo '[]' >"${MV_RUN_DIR}/${out}"
    got="$(jq -r '[.[] | select(.protoPayload.methodName | endswith("Study")) | .protoPayload.methodName | split(".") | last] | join(",")' "${MV_RUN_DIR}/${out}" 2>/dev/null || true)"
    [[ "${got}" == "${want}" ]] && break
    (($(date +%s) - start > timeout)) && break
    sleep 10
  done
  echo "filter: ${filter}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.filter.txt"
  jq -r '.[] | "\(.timestamp)  \(.protoPayload.methodName)  \(.protoPayload.authenticationInfo.principalEmail // "-")"' \
    "${MV_RUN_DIR}/${out}" >"${MV_RUN_DIR}/cloud/${phase}-${label}.summary.txt" 2>/dev/null || true
  mv_trace "gcloud logging read '${filter}' --project ${GCP_PROJECT_ID} --order=asc --format=json" \
    "$(jq 'length' "${MV_RUN_DIR}/${out}" 2>/dev/null || echo 0) entries: ${got:-none}" "cloud/${phase}-${label}.summary.txt"
  mv_expect_eq "${phase}" "audit log write calls on study ${study_id}" "${want}" "${got}" "${out}"
}

# ---------------------------------------------------------------------------
# Every API the controller, dependencies and out-of-band checks call.
mv_enable_apis setup aiplatform.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS:-}" ]]; then
  mv_apply deps "${DEPS}"
else
  mv_record deps "dependencies" INFO "" "none required for VertexAIStudy"
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create VertexAIStudy "${STUDY_K8S}" 300
SNAP="$(mv_snapshot create VertexAIStudy "${STUDY_K8S}")"
STATUS_REF="$(jq -r '.status.externalRef // empty' "${SNAP}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "${STATUS_REF:-<none>}"

WANT_DISPLAY_NAME="$(jq -r '.spec.displayName // empty' "${SNAP}")"
WANT_LOCATION="$(jq -r '.spec.location // empty' "${SNAP}")"

# Find the server-generated study out-of-band via LookupStudy
LOOKUP_BODY="{\"displayName\": \"${WANT_DISPLAY_NAME}\"}"
LOOKUP_CODE="$(mv_rest create lookup-study POST "${LOOKUP_URL}" "${LOOKUP_BODY}")"
mv_expect_http create "REST LookupStudy by displayName returns 200" 200 "${LOOKUP_CODE}" "cloud/create-lookup-study.json"

CLOUD_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-lookup-study.json")"
if [[ -n "${CLOUD_NAME}" ]]; then
  mv_record create "LookupStudy found study by displayName" PASS cloud/create-lookup-study.json "${CLOUD_NAME}"
  STUDY_ID="${CLOUD_NAME##*/}"
  STUDY_URL="${AI_BASE}/studies/${STUDY_ID}"
else
  mv_record create "LookupStudy found study by displayName" FAIL cloud/create-lookup-study.json "name not found"
  if [[ -n "${STATUS_REF}" ]]; then
    STUDY_ID="${STATUS_REF##*/}"
    STUDY_URL="${AI_BASE}/studies/${STUDY_ID}"
  fi
fi

if [[ -n "${STATUS_REF}" && -n "${STUDY_ID}" ]]; then
  mv_expect_eq create "status.externalRef study ID matches cloud study ID" "${STUDY_ID}" "${STATUS_REF##*/}" "${SNAP#"${MV_RUN_DIR}"/}"
fi

# Verify GET on resource URL directly
mv_wait_http create study "${STUDY_URL}" 200
STUDY_RESP="${MV_RUN_DIR}/cloud/create-study.json"

# Out-of-band CLI note: gcloud has no CLI surface for Vertex AI Vizier studies
mv_record create "out-of-band CLI describe" INFO "" "gcloud has no CLI surface for Vertex AI Vizier studies; validated via raw REST API"

# Verify ListStudies also lists the created study
mv_rest create list-studies GET "${STUDIES_URL}" >/dev/null
if jq -e --arg id "${STUDY_ID}" '[.studies[]? | select(.name | endswith("/" + $id))] | length > 0' "${MV_RUN_DIR}/cloud/create-list-studies.json" >/dev/null; then
  mv_record create "ListStudies contains created study" PASS cloud/create-list-studies.json ""
else
  mv_record create "ListStudies contains created study" FAIL cloud/create-list-studies.json "study ID ${STUDY_ID} not found in list"
fi

# Compare spec fields against cloud response
if [[ -n "${WANT_DISPLAY_NAME}" ]]; then
  mv_expect_jq create "cloud displayName matches spec" "${STUDY_RESP}" '.displayName' "${WANT_DISPLAY_NAME}"
fi

mv_expect_jq create "cloud state is ACTIVE" "${STUDY_RESP}" '.state' "ACTIVE"

WANT_ALGORITHM="$(jq -r '.spec.studySpec.algorithm // empty' "${SNAP}")"
if [[ -n "${WANT_ALGORITHM}" ]]; then
  mv_expect_jq create "cloud studySpec.algorithm matches spec" "${STUDY_RESP}" '.studySpec.algorithm' "${WANT_ALGORITHM}"
fi

WANT_OBSERVATION_NOISE="$(jq -r '.spec.studySpec.observationNoise // empty' "${SNAP}")"
if [[ -n "${WANT_OBSERVATION_NOISE}" ]]; then
  mv_expect_jq create "cloud studySpec.observationNoise matches spec" "${STUDY_RESP}" '.studySpec.observationNoise' "${WANT_OBSERVATION_NOISE}"
fi

WANT_DECAY_CURVE="$(jq -r '.spec.studySpec.decayCurveStoppingSpec.useElapsedDuration // empty' "${SNAP}")"
if [[ -n "${WANT_DECAY_CURVE}" ]]; then
  mv_expect_jq create "cloud decayCurveStoppingSpec.useElapsedDuration matches spec" "${STUDY_RESP}" \
    '(.studySpec.decayCurveStoppingSpec.useElapsedDuration // empty) | tostring' "${WANT_DECAY_CURVE}"
fi

WANT_STOP_ASAP="$(jq -r '.spec.studySpec.studyStoppingConfig.shouldStopAsap // empty' "${SNAP}")"
if [[ -n "${WANT_STOP_ASAP}" ]]; then
  mv_expect_jq create "cloud studyStoppingConfig.shouldStopAsap matches spec" "${STUDY_RESP}" \
    '(.studySpec.studyStoppingConfig.shouldStopAsap // empty) | tostring' "${WANT_STOP_ASAP}"
fi

WANT_MIN_TRIALS="$(jq -r '.spec.studySpec.studyStoppingConfig.minNumTrials.value // empty' "${SNAP}")"
if [[ -n "${WANT_MIN_TRIALS}" ]]; then
  mv_expect_jq create "cloud studyStoppingConfig.minNumTrials matches spec" "${STUDY_RESP}" \
    '(.studySpec.studyStoppingConfig.minNumTrials // empty) | tostring' "${WANT_MIN_TRIALS}"
fi

WANT_MAX_TRIALS="$(jq -r '.spec.studySpec.studyStoppingConfig.maxNumTrials.value // empty' "${SNAP}")"
if [[ -n "${WANT_MAX_TRIALS}" ]]; then
  mv_expect_jq create "cloud studyStoppingConfig.maxNumTrials matches spec" "${STUDY_RESP}" \
    '(.studySpec.studyStoppingConfig.maxNumTrials // empty) | tostring' "${WANT_MAX_TRIALS}"
fi

WANT_MAX_NO_PROGRESS="$(jq -r '.spec.studySpec.studyStoppingConfig.maxNumTrialsNoProgress.value // empty' "${SNAP}")"
if [[ -n "${WANT_MAX_NO_PROGRESS}" ]]; then
  mv_expect_jq create "cloud studyStoppingConfig.maxNumTrialsNoProgress matches spec" "${STUDY_RESP}" \
    '(.studySpec.studyStoppingConfig.maxNumTrialsNoProgress // empty) | tostring' "${WANT_MAX_NO_PROGRESS}"
fi

WANT_MAX_DURATION_NO_PROGRESS="$(jq -r '.spec.studySpec.studyStoppingConfig.maxDurationNoProgress // empty' "${SNAP}")"
if [[ -n "${WANT_MAX_DURATION_NO_PROGRESS}" ]]; then
  mv_expect_jq create "cloud studyStoppingConfig.maxDurationNoProgress matches spec" "${STUDY_RESP}" \
    '.studySpec.studyStoppingConfig.maxDurationNoProgress // empty' "${WANT_MAX_DURATION_NO_PROGRESS}"
fi

WANT_MIN_RUNTIME="$(jq -r '.spec.studySpec.studyStoppingConfig.minimumRuntimeConstraint.maxDuration // empty' "${SNAP}")"
if [[ -n "${WANT_MIN_RUNTIME}" ]]; then
  mv_expect_jq create "cloud minimumRuntimeConstraint.maxDuration matches spec" "${STUDY_RESP}" \
    '.studySpec.studyStoppingConfig.minimumRuntimeConstraint.maxDuration // empty' "${WANT_MIN_RUNTIME}"
fi

WANT_MAX_RUNTIME="$(jq -r '.spec.studySpec.studyStoppingConfig.maximumRuntimeConstraint.maxDuration // empty' "${SNAP}")"
if [[ -n "${WANT_MAX_RUNTIME}" ]]; then
  mv_expect_jq create "cloud maximumRuntimeConstraint.maxDuration matches spec" "${STUDY_RESP}" \
    '.studySpec.studyStoppingConfig.maximumRuntimeConstraint.maxDuration // empty' "${WANT_MAX_RUNTIME}"
fi

# Metrics verification
NUM_METRICS="$(jq -r '.spec.studySpec.metrics // [] | length' "${SNAP}")"
if [[ "${NUM_METRICS}" -gt 0 ]]; then
  for ((i=0; i<NUM_METRICS; i++)); do
    METRIC_ID="$(jq -r ".spec.studySpec.metrics[$i].metricID" "${SNAP}")"
    METRIC_GOAL="$(jq -r ".spec.studySpec.metrics[$i].goal" "${SNAP}")"
    mv_expect_jq create "cloud metric $METRIC_ID goal matches spec" "${STUDY_RESP}" \
      "([.studySpec.metrics[]? | select(.metricId==\"$METRIC_ID\")][0].goal // empty)" "${METRIC_GOAL}"

    SAFETY_THRESH="$(jq -r ".spec.studySpec.metrics[$i].safetyConfig.safetyThreshold // empty" "${SNAP}")"
    if [[ -n "${SAFETY_THRESH}" ]]; then
      mv_expect_jq create "cloud metric $METRIC_ID safetyThreshold matches spec" "${STUDY_RESP}" \
        "([.studySpec.metrics[]? | select(.metricId==\"$METRIC_ID\")][0].safetyConfig.safetyThreshold | tostring)" "${SAFETY_THRESH}"
    fi
    SAFE_FRAC="$(jq -r ".spec.studySpec.metrics[$i].safetyConfig.desiredMinSafeTrialsFraction // empty" "${SNAP}")"
    if [[ -n "${SAFE_FRAC}" ]]; then
      mv_expect_jq create "cloud metric $METRIC_ID desiredMinSafeTrialsFraction matches spec" "${STUDY_RESP}" \
        "([.studySpec.metrics[]? | select(.metricId==\"$METRIC_ID\")][0].safetyConfig.desiredMinSafeTrialsFraction | tostring)" "${SAFE_FRAC}"
    fi
  done
fi

# Parameters verification
NUM_PARAMS="$(jq -r '.spec.studySpec.parameters // [] | length' "${SNAP}")"
if [[ "${NUM_PARAMS}" -gt 0 ]]; then
  for ((i=0; i<NUM_PARAMS; i++)); do
    PARAM_ID="$(jq -r ".spec.studySpec.parameters[$i].parameterID" "${SNAP}")"
    PARAM_SCALE="$(jq -r ".spec.studySpec.parameters[$i].scaleType // empty" "${SNAP}")"
    if [[ -n "${PARAM_SCALE}" ]]; then
      mv_expect_jq create "cloud parameter $PARAM_ID scaleType matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].scaleType // empty)" "${PARAM_SCALE}"
    fi

    # double value spec
    PARAM_DOUBLE_DEF="$(jq -r ".spec.studySpec.parameters[$i].doubleValueSpec.defaultValue // empty" "${SNAP}")"
    if [[ -n "${PARAM_DOUBLE_DEF}" ]]; then
      mv_expect_jq create "cloud parameter $PARAM_ID double defaultValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].doubleValueSpec.defaultValue | tostring)" "${PARAM_DOUBLE_DEF}"
      mv_expect_jq create "cloud parameter $PARAM_ID double minValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].doubleValueSpec.minValue | tostring)" \
        "$(jq -r ".spec.studySpec.parameters[$i].doubleValueSpec.minValue" "${SNAP}")"
      mv_expect_jq create "cloud parameter $PARAM_ID double maxValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].doubleValueSpec.maxValue | tostring)" \
        "$(jq -r ".spec.studySpec.parameters[$i].doubleValueSpec.maxValue" "${SNAP}")"
    fi

    # discrete value spec
    PARAM_DISCRETE_DEF="$(jq -r ".spec.studySpec.parameters[$i].discreteValueSpec.defaultValue // empty" "${SNAP}")"
    if [[ -n "${PARAM_DISCRETE_DEF}" ]]; then
      mv_expect_jq create "cloud parameter $PARAM_ID discrete defaultValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].discreteValueSpec.defaultValue | tostring)" "${PARAM_DISCRETE_DEF}"
      WANT_DISCRETE_VALS="$(jq -c ".spec.studySpec.parameters[$i].discreteValueSpec.values | sort" "${SNAP}")"
      mv_expect_jq create "cloud parameter $PARAM_ID discrete values match spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].discreteValueSpec.values | sort | tostring)" "${WANT_DISCRETE_VALS}"
    fi

    # integer value spec
    PARAM_INT_DEF="$(jq -r ".spec.studySpec.parameters[$i].integerValueSpec.defaultValue // empty" "${SNAP}")"
    if [[ -n "${PARAM_INT_DEF}" ]]; then
      mv_expect_jq create "cloud parameter $PARAM_ID integer defaultValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].integerValueSpec.defaultValue | tostring)" "${PARAM_INT_DEF}"
      mv_expect_jq create "cloud parameter $PARAM_ID integer minValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].integerValueSpec.minValue | tostring)" \
        "$(jq -r ".spec.studySpec.parameters[$i].integerValueSpec.minValue" "${SNAP}")"
      mv_expect_jq create "cloud parameter $PARAM_ID integer maxValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].integerValueSpec.maxValue | tostring)" \
        "$(jq -r ".spec.studySpec.parameters[$i].integerValueSpec.maxValue" "${SNAP}")"
    fi

    # categorical value spec
    PARAM_CAT_DEF="$(jq -r ".spec.studySpec.parameters[$i].categoricalValueSpec.defaultValue // empty" "${SNAP}")"
    if [[ -n "${PARAM_CAT_DEF}" ]]; then
      mv_expect_jq create "cloud parameter $PARAM_ID categorical defaultValue matches spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].categoricalValueSpec.defaultValue // empty)" "${PARAM_CAT_DEF}"
      WANT_CAT_VALS="$(jq -c ".spec.studySpec.parameters[$i].categoricalValueSpec.values | sort" "${SNAP}")"
      mv_expect_jq create "cloud parameter $PARAM_ID categorical values match spec" "${STUDY_RESP}" \
        "([.studySpec.parameters[]? | select(.parameterId==\"$PARAM_ID\")][0].categoricalValueSpec.values | sort | tostring)" "${WANT_CAT_VALS}"
    fi
  done
fi

# Functional check: create an active trial and list trials in the study
if [[ "${FUNCTIONAL}" == "1" ]]; then
  TRIAL_BODY='{"state": "ACTIVE", "parameters": [{"parameterId": "learning_rate", "value": 0.01}]}'
  TRIAL_CODE="$(mv_rest create trial POST "${STUDY_URL}/trials" "${TRIAL_BODY}")"
  mv_expect_http create "REST create trial in study returns 200" 200 "${TRIAL_CODE}" "cloud/create-trial.json"
  TRIAL_NAME="$(jq -r '.name // empty' "${MV_RUN_DIR}/cloud/create-trial.json")"
  if [[ -n "${TRIAL_NAME}" ]]; then
    mv_record create "trial created in study" PASS cloud/create-trial.json "${TRIAL_NAME}"
  else
    mv_record create "trial created in study" FAIL cloud/create-trial.json "no name returned"
  fi

  LIST_TRIALS_CODE="$(mv_rest create list-trials GET "${STUDY_URL}/trials")"
  mv_expect_http create "REST list trials in study returns 200" 200 "${LIST_TRIALS_CODE}" "cloud/create-list-trials.json"
  if grep -q "${TRIAL_NAME}" "${MV_RUN_DIR}/cloud/create-list-trials.json"; then
    mv_record create "ListTrials lists the created trial" PASS cloud/create-list-trials.json ""
  else
    mv_record create "ListTrials lists the created trial" FAIL cloud/create-list-trials.json "trial not found in list"
  fi
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE:-}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update VertexAIStudy "${STUDY_K8S}" 300
else
  mv_record update "update manifest" INFO "" "no update.yaml in fixture (VertexAIStudy is immutable in GCP API); update phase skipped"
fi

# --- Phase: steady state (no spurious writes after Ready) --------------------
sleep 20
SNAP="$(mv_snapshot steady VertexAIStudy "${STUDY_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete VertexAIStudy "${STUDY_K8S}" 300
mv_wait_http delete study-gone "${STUDY_URL}" 404

# Cloud Audit Logs check:
# Verify exact CreateStudy,DeleteStudy methods recorded in Cloud Audit Logs for this study.
expect_study_audit delete audit-study "${STUDY_ID}" "CreateStudy,DeleteStudy"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  CODE="$(mv_rest delete trials-gone GET "${STUDY_URL}/trials")"
  mv_expect_http delete "REST GET trials on deleted study returns 404" 404 "${CODE}" "cloud/delete-trials-gone.json"
fi

# --- Phase: teardown ---------------------------------------------------------
if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
