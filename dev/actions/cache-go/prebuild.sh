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

set -o errexit
set -o pipefail

# Avoid HTTP/2 RST_STREAM INTERNAL_ERROR flakes against proxy.golang.org and sum.golang.org
# when downloading and verifying hundreds of modules concurrently on GitHub runners.
export GODEBUG=http2client=0

REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "${REPO_ROOT}"

echo "Starting Go dependency pre-building..."

retry_cmd() {
  local max_attempts=3
  local delay=5
  local attempt=1
  while true; do
    if "$@"; then
      return 0
    fi
    if [[ "${attempt}" -ge "${max_attempts}" ]]; then
      echo "Command failed after ${max_attempts} attempts: $*" >&2
      return 1
    fi
    echo "Attempt ${attempt}/${max_attempts} failed for: $*; retrying in ${delay}s..." >&2
    sleep "${delay}"
    delay=$((delay * 3))
    attempt=$((attempt + 1))
  done
}

# Download workspace-mode (go.work) dependencies first, matching how CI jobs build and test.
# Warming only with GOWORK=off skips unpruned workspace-graph .mod/sumdb lookups and workspace MVS
# versions, forcing downstream jobs to hit sum.golang.org / proxy.golang.org even on cache hits.
echo "=== Downloading Go workspace modules (go.work) ==="
retry_cmd go mod download

# Also download per-module dependencies for active repo modules (for any GOWORK=off invocations),
# excluding vendored third_party modules.
MODULE_DIRS=$(find . -name "go.mod" -not -path "*/vendor/*" -not -path "./third_party/*" -exec dirname {} \; | sort)
for dir in ${MODULE_DIRS}; do
  echo "=== Downloading module in: ${dir} (GOWORK=off) ==="
  pushd "${dir}" > /dev/null
  retry_cmd env GOWORK=off go mod download
  popd > /dev/null
done

# Prebuild e2e tests in workspace mode using the exact flags prepare-test-matrix uses.
# This warms both GOCACHE and workspace sumdb verification tiles in GOMODCACHE.
echo "=== Prebuilding e2e tests (workspace mode) ==="
retry_cmd go test -c -ldflags="-s -w" -buildvcs=false -o /dev/null ./tests/e2e

# Walk package + test graphs of heavy CI jobs so any remaining transitive .mod/sumdb tiles
# are cached in GOMODCACHE without compiling everything and bloating GOCACHE.
echo "=== Warming workspace module/sumdb graph for CI targets ==="
retry_cmd go list -test -deps \
  ./pkg/fuzztesting/fuzztests \
  ./pkg/cli/preview/... \
  ./operator/pkg/... \
  ./operator/scripts/... \
  ./scripts/generate-google3-docs/... \
  ./scripts/generate-gvks \
  ./scripts/generate-crds \
  ./scripts/generate-cnrm-cluster-roles >/dev/null

# Pre-warm external CI Go tools into GOMODCACHE/GOCACHE (installed to a temp GOBIN).
echo "=== Pre-warming CI Go tools (kustomize, controller-gen, license-lint) ==="
TOOL_TMPBIN="$(mktemp -d)"
trap 'rm -rf "${TOOL_TMPBIN}"' EXIT
retry_cmd env GOBIN="${TOOL_TMPBIN}" go install sigs.k8s.io/kustomize/kustomize/v5@v5.3.0
retry_cmd env GOBIN="${TOOL_TMPBIN}" go install sigs.k8s.io/controller-tools/cmd/controller-gen@v0.16.5
retry_cmd env GOBIN="${TOOL_TMPBIN}" go install istio.io/tools/cmd/license-lint@1.16.0

echo "Pre-downloading envtest assets and prebuilding setup-envtest..."
retry_cmd ./dev/tasks/setup-envtest

echo "=== Cache Statistics ==="
echo "Total size of ~/.cache:"
du -h --max-depth=1 ~/.cache 2>/dev/null || true

echo "Any huge files in ~/.cache (larger than 100M):"
find ~/.cache -size +100M -exec ls -lh {} \; 2>/dev/null || true

echo "Total size of envtest assets:"
du -h --max-depth=2 ~/.local/share/kubebuilder-envtest 2>/dev/null || true

echo "Total size of Go module cache (GOMODCACHE):"
GOMOD_PATH=$(go env GOMODCACHE)
if [[ -d "${GOMOD_PATH}" ]]; then
  du -sh "${GOMOD_PATH}" 2>/dev/null || true
fi

echo "Dependency pre-building completed successfully!"
