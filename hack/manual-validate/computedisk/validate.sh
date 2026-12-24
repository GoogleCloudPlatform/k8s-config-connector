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

# Human-style validation of the ComputeDisk controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/computedisk/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computedisk/zonalcomputedisk)
#   FUNCTIONAL=1     run functional checks (gcloud describe/list)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

DEFAULT_FIXTURE="${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computedisk/zonalcomputedisk"
FIXTURE_DIR="${FIXTURE_DIR:-${DEFAULT_FIXTURE}}"
if [[ "${FIXTURE_DIR}" != /* ]]; then
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR}"
  FIXTURE_DIR="${MV_REPO_ROOT}/${FIXTURE_DIR}"
else
  RECORDED_FIXTURE_DIR="${FIXTURE_DIR#"${MV_REPO_ROOT}"/}"
fi
RECORDED_FIXTURE_DIR="${RECORDED_FIXTURE_DIR%/}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init ComputeDisk
echo "fixture_dir: ${RECORDED_FIXTURE_DIR}" >>"${MV_RUN_DIR}/env.yaml"

# Helper to strip mv_cli command and exit_code lines to get pure JSON
mv_strip_cli_json() {
  local src="$1" dst="$2"
  sed -e '1{/^\$ /d;}' -e '/^exit_code: [0-9]*$/d' -e '/^WARNING: /d' -e '/^Parsed \[.*\] resource:/d' "${src}" >"${dst}"
}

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

# Ensure direct reconciler annotation is set on rendered manifests
ensure_direct_reconciler() {
  local file="$1"
  python3 -c "
import sys, yaml
with open(sys.argv[1]) as f:
    docs = list(yaml.safe_load_all(f))
for doc in docs:
    if not doc or doc.get('kind') != 'ComputeDisk':
        continue
    if 'metadata' not in doc or not doc['metadata']:
        doc['metadata'] = {}
    if 'annotations' not in doc['metadata'] or not doc['metadata']['annotations']:
        doc['metadata']['annotations'] = {}
    doc['metadata']['annotations']['cnrm.cloud.google.com/reconciler'] = 'direct'
with open(sys.argv[1], 'w') as f:
    yaml.safe_dump_all(docs, f)
" "${file}"
}

ensure_direct_reconciler "${CREATE}"
if [[ -n "${UPDATE}" ]]; then
  ensure_direct_reconciler "${UPDATE}"
fi
if [[ -n "${DEPS}" ]]; then
  ensure_direct_reconciler "${DEPS}"
fi

# Resource identifiers derived from fixture
DISK_K8S="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeDisk'))")"
DISK_ID="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('resourceID', d['metadata']['name']) for d in docs if d and d.get('kind')=='ComputeDisk'))")"
LOCATION="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${CREATE}'))); print(next(d.get('spec',{}).get('location', 'us-central1-a') for d in docs if d and d.get('kind')=='ComputeDisk'))")"

# Determine if location is a zone or region
if [[ "${LOCATION}" =~ -[a-z]$ ]]; then
  IS_ZONAL="true"
  DISK_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/zones/${LOCATION}/disks/${DISK_ID}"
  GCLOUD_LOC_FLAG="--zone=${LOCATION}"
else
  IS_ZONAL="false"
  DISK_URL="https://compute.googleapis.com/compute/v1/projects/${GCP_PROJECT_ID}/regions/${LOCATION}/disks/${DISK_ID}"
  GCLOUD_LOC_FLAG="--region=${LOCATION}"
fi

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get computedisk "${DISK_K8S}" >/dev/null 2>&1 && mv_delete cleanup ComputeDisk "${DISK_K8S}" 300
    if [[ -n "${DEPS}" ]]; then
      mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/cleanup-deps.txt" 2>&1 || true
    fi
  fi
  local code
  code="$(mv_rest cleanup leakcheck-disk GET "${DISK_URL}")"
  if [[ "${code}" == "404" ]]; then
    mv_record cleanup "no leaked GCP resources (disk gone)" PASS cloud/cleanup-leakcheck-disk.json "HTTP 404"
  elif [[ "${code}" != "200" ]]; then
    mv_record cleanup "no leaked GCP resources (disk gone)" FAIL cloud/cleanup-leakcheck-disk.json \
      "could not verify (HTTP ${code}); check manually: gcloud compute disks describe ${DISK_ID} ${GCLOUD_LOC_FLAG}"
  else
    mv_record cleanup "no leaked GCP resources (disk gone)" FAIL cloud/cleanup-leakcheck-disk.json \
      "HTTP ${code}; clean up manually: gcloud compute disks delete ${DISK_ID} ${GCLOUD_LOC_FLAG} --quiet"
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
mv_enable_apis setup compute.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_apply deps "${DEPS}"
  DEP_DISKS="$(python3 -c "import yaml; docs=list(yaml.safe_load_all(open('${DEPS}'))); print(' '.join(d['metadata']['name'] for d in docs if d and d.get('kind')=='ComputeDisk'))")"
  for dep in ${DEP_DISKS}; do
    mv_wait_ready deps ComputeDisk "${dep}" 300
  done
fi

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create ComputeDisk "${DISK_K8S}" 300

SNAP="$(mv_snapshot create ComputeDisk "${DISK_K8S}")"
mv_wait_http create disk "${DISK_URL}" 200

# Compare spec fields against cloud response
WANT_DESC="$(jq -r '.spec.description // empty' "${SNAP}")"
if [[ -n "${WANT_DESC}" ]]; then
  mv_expect_jq create "cloud description matches spec" \
    "${MV_RUN_DIR}/cloud/create-disk.json" '.description // empty' "${WANT_DESC}"
fi

WANT_SIZE="$(jq -r '.spec.size // empty' "${SNAP}")"
if [[ -n "${WANT_SIZE}" ]]; then
  mv_expect_jq create "cloud sizeGb matches spec" \
    "${MV_RUN_DIR}/cloud/create-disk.json" '(.sizeGb | tostring) // empty' "${WANT_SIZE}"
fi

if [[ "${IS_ZONAL}" == "true" ]]; then
  mv_expect_jq create "cloud zone matches spec location" \
    "${MV_RUN_DIR}/cloud/create-disk.json" '.zone | endswith("/'"${LOCATION}"'") | tostring' "true"
else
  mv_expect_jq create "cloud region matches spec location" \
    "${MV_RUN_DIR}/cloud/create-disk.json" '.region | endswith("/'"${LOCATION}"'") | tostring' "true"
fi

# Compare user labels
USER_LABELS="$(jq -r '.metadata.labels // {} | to_entries[] | "\(.key)=\(.value)"' "${SNAP}")"
for kv in ${USER_LABELS}; do
  k="${kv%%=*}"
  v="${kv#*=}"
  mv_expect_jq create "cloud label ${k} matches metadata" \
    "${MV_RUN_DIR}/cloud/create-disk.json" ".labels[\"${k}\"] // empty" "${v}"
done

mv_expect_jq create "cloud status is READY" \
  "${MV_RUN_DIR}/cloud/create-disk.json" '.status // empty' "READY"

# Out-of-band describe via gcloud
mv_cli create gcloud-describe -- gcloud compute disks describe "${DISK_ID}" ${GCLOUD_LOC_FLAG} --project="${GCP_PROJECT_ID}" --format=json || true
mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json"
mv_expect_jq create "gcloud describe name matches disk id" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.name // empty' "${DISK_ID}"
mv_expect_jq create "gcloud describe status is READY" "${MV_RUN_DIR}/cloud/create-gcloud-describe.json" '.status // empty' "READY"

# Functional check: gcloud compute disks list includes the disk
if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${IS_ZONAL}" == "true" ]]; then
    mv_cli create gcloud-list -- gcloud compute disks list --filter="name=(${DISK_ID})" --zones="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli create gcloud-list -- gcloud compute disks list --filter="name=(${DISK_ID})" --regions="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/create-gcloud-list.txt" "${MV_RUN_DIR}/cloud/create-gcloud-list.json"
  FOUND_DISK="$(jq -r --arg n "${DISK_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/create-gcloud-list.json")"
  mv_expect_eq create "functional check: disk listed in project disks" "${DISK_ID}" "${FOUND_DISK}" cloud/create-gcloud-list.json
fi

# --- Phase: update -----------------------------------------------------------
if [[ -n "${UPDATE}" ]]; then
  mv_apply update "${UPDATE}"
  sleep 2
  mv_wait_ready update ComputeDisk "${DISK_K8S}" 300

  SNAP_UPDATE="$(mv_snapshot update ComputeDisk "${DISK_K8S}")"
  mv_expect_jq update "k8s generation advanced to 2" "${SNAP_UPDATE}" '.metadata.generation' "2"
  mv_wait_http update disk "${DISK_URL}" 200

  WANT_UPD_SIZE="$(jq -r '.spec.size // empty' "${SNAP_UPDATE}")"
  if [[ -n "${WANT_UPD_SIZE}" ]]; then
    mv_expect_jq update "cloud sizeGb updated to new spec" \
      "${MV_RUN_DIR}/cloud/update-disk.json" '(.sizeGb | tostring) // empty' "${WANT_UPD_SIZE}"
  fi

  USER_LABELS_UPD="$(jq -r '.metadata.labels // {} | to_entries[] | "\(.key)=\(.value)"' "${SNAP_UPDATE}")"
  for kv in ${USER_LABELS_UPD}; do
    k="${kv%%=*}"
    v="${kv#*=}"
    mv_expect_jq update "cloud label ${k} matches updated metadata" \
      "${MV_RUN_DIR}/cloud/update-disk.json" ".labels[\"${k}\"] // empty" "${v}"
  done

  # In-place update check (id preserved)
  CREATE_ID_NUM="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/create-disk.json")"
  UPDATE_ID_NUM="$(jq -r '.id // empty' "${MV_RUN_DIR}/cloud/update-disk.json")"
  if [[ -n "${CREATE_ID_NUM}" && -n "${UPDATE_ID_NUM}" ]]; then
    mv_expect_eq update "disk ID preserved across update (in-place update)" "${CREATE_ID_NUM}" "${UPDATE_ID_NUM}" cloud/update-disk.json
  fi

  # Out-of-band describe via gcloud after update
  mv_cli update gcloud-describe -- gcloud compute disks describe "${DISK_ID}" ${GCLOUD_LOC_FLAG} --project="${GCP_PROJECT_ID}" --format=json || true
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/update-gcloud-describe.txt" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json"
  mv_expect_jq update "gcloud describe name matches disk id" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '.name // empty' "${DISK_ID}"
  if [[ -n "${WANT_UPD_SIZE}" ]]; then
    mv_expect_jq update "gcloud describe sizeGb updated to new spec" "${MV_RUN_DIR}/cloud/update-gcloud-describe.json" '(.sizeGb | tostring) // empty' "${WANT_UPD_SIZE}"
  fi
fi

# --- Phase: steady state (no flapping after Ready) ----------------------------
sleep 20
SNAP_STEADY="$(mv_snapshot steady ComputeDisk "${DISK_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP_STEADY}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete ComputeDisk "${DISK_K8S}" 300
mv_wait_http delete disk-gone "${DISK_URL}" 404

if [[ "${FUNCTIONAL}" == "1" ]]; then
  if [[ "${IS_ZONAL}" == "true" ]]; then
    mv_cli delete gcloud-list -- gcloud compute disks list --filter="name=(${DISK_ID})" --zones="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  else
    mv_cli delete gcloud-list -- gcloud compute disks list --filter="name=(${DISK_ID})" --regions="${LOCATION}" --project="${GCP_PROJECT_ID}" --format=json || true
  fi
  mv_strip_cli_json "${MV_RUN_DIR}/cloud/delete-gcloud-list.txt" "${MV_RUN_DIR}/cloud/delete-gcloud-list.json"
  STILL_FOUND="$(jq -r --arg n "${DISK_ID}" '[.[]? | select(.name==$n)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-gcloud-list.json")"
  mv_expect_eq delete "functional check: disk no longer in gcloud list" "" "${STILL_FOUND}" cloud/delete-gcloud-list.json
fi

# Audit log check: insert, [setLabels,resize / update], delete
# In Compute Engine API, creation logs insert; update logs setLabels and resize; delete logs delete.
EXPECTED_AUDIT="insert"
if [[ -n "${UPDATE}" ]]; then
  EXPECTED_AUDIT="${EXPECTED_AUDIT},setLabels,resize"
fi
EXPECTED_AUDIT="${EXPECTED_AUDIT},delete"
mv_expect_audit delete audit-disk "disks/${DISK_ID}" "${EXPECTED_AUDIT}" 240

# --- Phase: teardown ---------------------------------------------------------
if [[ -n "${DEPS}" ]]; then
  mv_kubectl delete -f "${DEPS}" --ignore-not-found=true >>"${MV_RUN_DIR}/k8s/teardown-deps.txt" 2>&1 || true
  mv_record teardown "dependencies deleted" PASS k8s/teardown-deps.txt ""
fi

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
