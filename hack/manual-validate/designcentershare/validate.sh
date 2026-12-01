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

# Human-style validation of the DesignCenterShare controller against real GCP.
#
# Usage: GCP_PROJECT_ID=<project> hack/manual-validate/designcentershare/validate.sh
#
# Optional env:
#   FIXTURE_DIR      fixture folder with dependencies.yaml/create.yaml/update.yaml
#                    (default: the designcentershare-maximal test fixture)
#   FUNCTIONAL=0     skip the functional check (listing shares)
#   KEEP_ENV=1       leave envtest + manager running at the end (prints KUBECONFIG)

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=../lib.sh
. "${HERE}/../lib.sh"

FIXTURE_DIR="${FIXTURE_DIR:-${MV_REPO_ROOT}/pkg/test/resourcefixture/testdata/basic/designcenter/v1alpha1/designcentershare/designcentershare-maximal}"
FUNCTIONAL="${FUNCTIONAL:-1}"

mv_init DesignCenterShare
echo "fixture_dir: ${FIXTURE_DIR#"${MV_REPO_ROOT}"/}" >>"${MV_RUN_DIR}/env.yaml"

# Pre-render manifests to derive resource IDs
DEPS="$(mv_render "${FIXTURE_DIR}/dependencies.yaml" dependencies.yaml)"
CREATE="$(mv_render "${FIXTURE_DIR}/create.yaml" create.yaml)"
UPDATE="$(mv_render "${FIXTURE_DIR}/update.yaml" update.yaml)"

# Names derived from the fixtures so out-of-band checks never ask KCC.
SPACE_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print([d['metadata']['name'] for d in docs if d.get('kind')=='DesignCenterSpace'][0])")"
CATALOG_K8S="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); print([d['metadata']['name'] for d in docs if d.get('kind')=='DesignCenterCatalog'][0])")"
SHARE_K8S="$(python3 -c "import yaml; doc = yaml.safe_load(open('${CREATE}')); print(doc['metadata']['name'])")"

SPACE_ID="${SPACE_K8S}"
CATALOG_ID="${CATALOG_K8S}"
SHARE_ID="${SHARE_K8S}"
LOCATION="$(python3 -c "import yaml; docs = list(yaml.safe_load_all(open('${DEPS}'))); locs = [d['spec'].get('location') for d in docs if d.get('kind')=='DesignCenterSpace']; print(locs[0] if locs and locs[0] else 'us-central1')")"
LOCATION="${LOCATION:-us-central1}"

DC="https://designcenter.googleapis.com/v1/projects/${GCP_PROJECT_ID}/locations/${LOCATION}"
SPACE_URL="${DC}/spaces/${SPACE_ID}"
CATALOG_URL="${SPACE_URL}/catalogs/${CATALOG_ID}"
SHARE_URL="${CATALOG_URL}/shares/${SHARE_ID}"
EXPECTED_NAME="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/spaces/${SPACE_ID}/catalogs/${CATALOG_ID}/shares/${SHARE_ID}"
EXPECTED_DEST_SPACE="projects/${GCP_PROJECT_ID}/locations/${LOCATION}/spaces/${SPACE_ID}"

cleanup() {
  local rc=$?
  set +e
  mv_log "cleanup: deleting any remaining KCC objects, then checking GCP for leaks"
  if [[ -n "${KUBECONFIG:-}" && -f "${KUBECONFIG}" ]] && kill -0 "${MV_MANAGER_PID:-0}" 2>/dev/null; then
    mv_kubectl get designcentershare "${SHARE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterShare "${SHARE_K8S}" 300
    mv_kubectl get designcentercatalog "${CATALOG_K8S}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterCatalog "${CATALOG_K8S}" 300
    mv_kubectl get designcenterspace "${SPACE_K8S}" >/dev/null 2>&1 && mv_delete cleanup DesignCenterSpace "${SPACE_K8S}" 300
  fi
  local code_share code_cat code_space
  code_share="$(mv_rest cleanup leakcheck-share GET "${SHARE_URL}")"
  if [[ "${code_share}" == "404" ]]; then
    mv_record cleanup "no leaked GCP share" PASS cloud/cleanup-leakcheck-share.json "HTTP 404"
  elif [[ "${code_share}" != "200" ]]; then
    mv_record cleanup "no leaked GCP share" FAIL cloud/cleanup-leakcheck-share.json \
      "could not verify (HTTP ${code_share}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SHARE_URL}"
  else
    mv_record cleanup "no leaked GCP share" FAIL cloud/cleanup-leakcheck-share.json \
      "HTTP ${code_share}; clean up manually: DELETE ${SHARE_URL}"
  fi

  code_cat="$(mv_rest cleanup leakcheck-catalog GET "${CATALOG_URL}")"
  if [[ "${code_cat}" == "404" ]]; then
    mv_record cleanup "no leaked GCP catalog" PASS cloud/cleanup-leakcheck-catalog.json "HTTP 404"
  elif [[ "${code_cat}" != "200" ]]; then
    mv_record cleanup "no leaked GCP catalog" FAIL cloud/cleanup-leakcheck-catalog.json \
      "could not verify (HTTP ${code_cat}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${CATALOG_URL}"
  else
    mv_record cleanup "no leaked GCP catalog" FAIL cloud/cleanup-leakcheck-catalog.json \
      "HTTP ${code_cat}; clean up manually: DELETE ${CATALOG_URL}"
  fi

  code_space="$(mv_rest cleanup leakcheck-space GET "${SPACE_URL}")"
  if [[ "${code_space}" == "404" ]]; then
    mv_record cleanup "no leaked GCP space" PASS cloud/cleanup-leakcheck-space.json "HTTP 404"
  elif [[ "${code_space}" != "200" ]]; then
    mv_record cleanup "no leaked GCP space" FAIL cloud/cleanup-leakcheck-space.json \
      "could not verify (HTTP ${code_space}); check manually: curl -H \"Authorization: Bearer \$(${MV_REST_TOKEN_CMD})\" ${SPACE_URL}"
  else
    mv_record cleanup "no leaked GCP space" FAIL cloud/cleanup-leakcheck-space.json \
      "HTTP ${code_space}; clean up manually: DELETE ${SPACE_URL}"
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
mv_enable_apis setup designcenter.googleapis.com logging.googleapis.com
mv_up

# --- Phase: dependencies -----------------------------------------------------
mv_apply deps "${DEPS}"
mv_wait_ready deps DesignCenterSpace "${SPACE_K8S}" 300
mv_wait_http deps space "${SPACE_URL}" 200
mv_wait_ready deps DesignCenterCatalog "${CATALOG_K8S}" 300
mv_wait_http deps catalog "${CATALOG_URL}" 200

# --- Phase: create -----------------------------------------------------------
mv_apply create "${CREATE}"
mv_wait_ready create DesignCenterShare "${SHARE_K8S}" 300
SNAP="$(mv_snapshot create DesignCenterShare "${SHARE_K8S}")"
mv_record create "status.externalRef" INFO "${SNAP#"${MV_RUN_DIR}"/}" "$(jq -r '.status.externalRef // "<none>"' "${SNAP}")"

mv_wait_http create share "${SHARE_URL}" 200

# Compare spec fields against cloud response
mv_expect_jq create "cloud destinationSpace matches spec" "${MV_RUN_DIR}/cloud/create-share.json" '.destinationSpace' "${EXPECTED_DEST_SPACE}"
mv_expect_jq create "cloud resource name matches expected ID" "${MV_RUN_DIR}/cloud/create-share.json" '.name' "${EXPECTED_NAME}"

# Out of band gcloud describe
if mv_cli create gcloud-describe -- gcloud alpha design-center spaces catalogs shares describe "${SHARE_ID}" --catalog="${CATALOG_ID}" --space="${SPACE_ID}" --project="${GCP_PROJECT_ID}" --location="${LOCATION}"; then
  if grep -q "${EXPECTED_NAME}" "${MV_RUN_DIR}/cloud/create-gcloud-describe.txt"; then
    mv_record create "gcloud alpha describe returns created share" PASS cloud/create-gcloud-describe.txt ""
  else
    mv_record create "gcloud alpha describe returns created share" FAIL cloud/create-gcloud-describe.txt "share name not found in gcloud output"
  fi
else
  mv_record create "gcloud alpha describe command executed" INFO cloud/create-gcloud-describe.txt "gcloud alpha command returned non-zero"
fi

# Functional check: ListShares contains the newly created share
if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest create list-shares GET "${CATALOG_URL}/shares")"
  mv_expect_http create "REST GET list-shares returns 200" 200 "${LIST_CODE}" "cloud/create-list-shares.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.shares[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/create-list-shares.json")"
  mv_expect_eq create "ListShares returns created share" "${EXPECTED_NAME}" "${FOUND_NAME}" cloud/create-list-shares.json
fi

# --- Phase: update -----------------------------------------------------------
mv_apply update "${UPDATE}"
sleep 2
mv_wait_ready update DesignCenterShare "${SHARE_K8S}" 300
SNAP="$(mv_snapshot update DesignCenterShare "${SHARE_K8S}")"
mv_expect_jq update "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

mv_wait_http update share "${SHARE_URL}" 200
mv_expect_jq update "cloud destinationSpace matches spec after update" "${MV_RUN_DIR}/cloud/update-share.json" '.destinationSpace' "${EXPECTED_DEST_SPACE}"
mv_expect_jq update "cloud resource name matches expected ID after update" "${MV_RUN_DIR}/cloud/update-share.json" '.name' "${EXPECTED_NAME}"

# --- Phase: steady state (no flapping) ---------------------------------------
sleep 20
SNAP="$(mv_snapshot steady DesignCenterShare "${SHARE_K8S}")"
mv_expect_jq steady "still Ready, observedGeneration == generation" "${SNAP}" \
  '(([.status.conditions[]? | select(.type=="Ready")][0].status) + ":" + ((.status.observedGeneration == .metadata.generation) | tostring))' "True:true"

# --- Phase: delete -----------------------------------------------------------
mv_delete delete DesignCenterShare "${SHARE_K8S}" 300
mv_wait_http delete share-gone "${SHARE_URL}" 404

# Audit-log check: verify CreateShare (DesignCenter API does not emit DeleteShare audit log entries)
mv_expect_audit delete audit-share "catalogs/${CATALOG_ID}/shares/${SHARE_ID}" "CreateShare"

if [[ "${FUNCTIONAL}" == "1" ]]; then
  LIST_CODE="$(mv_rest delete list-shares-after-delete GET "${CATALOG_URL}/shares")"
  mv_expect_http delete "REST GET list-shares after delete returns 200" 200 "${LIST_CODE}" "cloud/delete-list-shares-after-delete.json"
  FOUND_NAME="$(jq -r --arg NAME "${EXPECTED_NAME}" '[.shares[]? | select(.name==$NAME)][0].name // empty' "${MV_RUN_DIR}/cloud/delete-list-shares-after-delete.json")"
  mv_expect_eq delete "ListShares no longer returns deleted share" "" "${FOUND_NAME}" cloud/delete-list-shares-after-delete.json
fi

# --- Phase: dependency teardown ----------------------------------------------
mv_delete teardown DesignCenterCatalog "${CATALOG_K8S}" 300
mv_wait_http teardown catalog-gone "${CATALOG_URL}" 404
mv_delete teardown DesignCenterSpace "${SPACE_K8S}" 300
mv_wait_http teardown space-gone "${SPACE_URL}" 404

if grep -qi 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log"; then
  mv_record teardown "manager log free of panics" FAIL manager.log "$(grep -m1 -i 'panic\|DATA RACE' "${MV_RUN_DIR}/manager.log")"
else
  mv_record teardown "manager log free of panics" PASS manager.log ""
fi
