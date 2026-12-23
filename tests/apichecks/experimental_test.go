// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package lint

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
)

const (
	// ExperimentalCRDLabel marks v1alpha1-only CRDs approved to ship as
	// experimental (mock-only verified, without live-GCP E2E recordings).
	ExperimentalCRDLabel = "cnrm.cloud.google.com/experimental"

	experimentalKindsAllowlistPath = "testdata/experimental_kinds.txt"
)

// legacyReleasedMockOnlyV1Alpha1Kinds are pre-existing released v1alpha1 Kinds
// that shipped with _http_mock.log and no _http.log before ExperimentalCRDLabel
// enforcement was introduced. Do not add new entries here; approve new
// mock-only Kinds via testdata/experimental_kinds.txt and stamp
// `cnrm.cloud.google.com/experimental=true` on their CRD instead.
var legacyReleasedMockOnlyV1Alpha1Kinds = map[string]bool{
	"ApigeeSyncAuthorization": true,
	"AppEngineDomainMapping":  true,
	"BeyondCorpAppGateway":    true,
	"EventarcEnrollment":      true,
	"HealthcareDataset":       true,
	"OSLoginSSHPublicKey":     true,
}

var blockedKindsBlockRE = regexp.MustCompile(`(?s)BLOCKED_KINDS=\((.*?)\)`)

func loadExperimentalKindsAllowlist(t *testing.T, path string) map[string]bool {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open %s: %v", path, err)
	}
	defer f.Close()

	allowlist := make(map[string]bool)
	var ordered []string
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		kind := strings.TrimSpace(line)
		if kind == "" {
			continue
		}
		if strings.ContainsAny(kind, " \t") {
			t.Errorf("%s:%d: invalid Kind entry %q (expected a single Kind name)", path, lineNo, kind)
			continue
		}
		if allowlist[kind] {
			t.Errorf("%s:%d: duplicate Kind %q", path, lineNo, kind)
			continue
		}
		allowlist[kind] = true
		ordered = append(ordered, kind)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("failed reading %s: %v", path, err)
	}
	if !slices.IsSorted(ordered) {
		t.Errorf("%s entries must be sorted alphabetically", path)
	}
	return allowlist
}

func loadBlockedKinds(t *testing.T, path string) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	m := blockedKindsBlockRE.FindSubmatch(raw)
	if m == nil {
		t.Fatalf("could not locate BLOCKED_KINDS=(...) in %s", path)
	}
	blocked := make(map[string]bool)
	scanner := bufio.NewScanner(strings.NewReader(string(m[1])))
	for scanner.Scan() {
		line := scanner.Text()
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		for _, tok := range strings.Fields(line) {
			kind := strings.Trim(tok, `"'`)
			if kind != "" {
				blocked[kind] = true
			}
		}
	}
	return blocked
}

func isV1Alpha1Only(crd *apiextensions.CustomResourceDefinition) bool {
	if len(crd.Spec.Versions) == 0 {
		return false
	}
	for _, v := range crd.Spec.Versions {
		if v.Name != "v1alpha1" {
			return false
		}
	}
	return true
}

func scanFixtureLogKinds(t *testing.T, fixturesRoot string) (realKinds, mockKinds map[string]bool) {
	t.Helper()
	realKinds = make(map[string]bool)
	mockKinds = make(map[string]bool)
	err := filepath.WalkDir(fixturesRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if name != "_http.log" && name != "_http_mock.log" {
			return nil
		}
		rel, err := filepath.Rel(fixturesRoot, filepath.Dir(path))
		if err != nil {
			return err
		}
		target := realKinds
		if name == "_http_mock.log" {
			target = mockKinds
		}
		for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
			if seg != "" && seg != "." {
				target[strings.ToLower(seg)] = true
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("failed scanning %s: %v", fixturesRoot, err)
	}
	return realKinds, mockKinds
}

// TestExperimentalCRDs enforces governance for experimental (mock-only) CRDs:
//  1. Every CRD carrying `cnrm.cloud.google.com/experimental` must set it to
//     "true", must be v1alpha1-only, and must be listed in
//     testdata/experimental_kinds.txt.
//  2. Every Kind in testdata/experimental_kinds.txt whose CRD exists must be
//     v1alpha1-only.
//  3. Every newly released (not in BLOCKED_KINDS) v1alpha1-only CRD whose E2E
//     fixtures only have _http_mock.log (and no live-GCP _http.log) must carry
//     `cnrm.cloud.google.com/experimental: "true"`.
func TestExperimentalCRDs(t *testing.T) {
	t.Parallel()

	allowlist := loadExperimentalKindsAllowlist(t, experimentalKindsAllowlistPath)
	blocked := loadBlockedKinds(t, "../../dev/tasks/build-release-bundle")
	realKinds, mockKinds := scanFixtureLogKinds(t, "../../pkg/test/resourcefixture/testdata/basic")

	crds, err := crdloader.LoadAllCRDs()
	if err != nil {
		t.Fatalf("error loading crds: %v", err)
	}

	for i := range crds {
		crd := &crds[i]
		kind := crd.Spec.Names.Kind
		v1alpha1Only := isV1Alpha1Only(crd)
		val, hasLabel := crd.Labels[ExperimentalCRDLabel]

		if hasLabel {
			if val != "true" {
				t.Errorf("CRD %s (%s): label %s must be \"true\", got %q", crd.Name, kind, ExperimentalCRDLabel, val)
			}
			if !v1alpha1Only {
				t.Errorf("CRD %s (%s): label %s is only allowed on v1alpha1-only CRDs", crd.Name, kind, ExperimentalCRDLabel)
			}
			if !allowlist[kind] {
				t.Errorf("CRD %s (%s): carries %s=%q but %s is not in %s", crd.Name, kind, ExperimentalCRDLabel, val, kind, experimentalKindsAllowlistPath)
			}
		}

		if allowlist[kind] && !v1alpha1Only {
			t.Errorf("CRD %s (%s): listed in %s, but only v1alpha1-only CRDs may be experimental", crd.Name, kind, experimentalKindsAllowlistPath)
		}

		if v1alpha1Only && !blocked[kind] && !hasLabel && !legacyReleasedMockOnlyV1Alpha1Kinds[kind] {
			kl := strings.ToLower(kind)
			if mockKinds[kl] && !realKinds[kl] {
				t.Errorf("CRD %s (%s): released v1alpha1 Kind has mock-only fixtures (_http_mock.log without _http.log) but is missing label %s: \"true\" (add // +kubebuilder:metadata:labels=%q on type %s struct, list %s in %s, and run dev/tasks/generate-crds)",
					crd.Name, kind, ExperimentalCRDLabel, ExperimentalCRDLabel+"=true", kind, kind, experimentalKindsAllowlistPath)
			}
		}
	}
}
