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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/iam/iamsupport"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/schema/dclschemaloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/version"
)

// TestMissingIAMTests enforces per-kind IAM fixture coverage for every beta resource
// kind that IAM kinds can reference (from iamsupport.All()).
//
// For each beta kind, it requires:
//   - iampolicies/iampartialpolicy/resources/<kind>/ (if IAMPartialPolicy is supported)
//   - iampolicies/iampolicymember/resources/<kind>/ (if IAMPolicyMember is supported)
//   - iampolicies/iampartialpolicy/resources/<kind>-conditions/ (if IAM conditions are supported)
//   - iampolicies/iamauditconfig/resources/<kind>/ (if IAMAuditConfig is supported)
//
// Each existing fixture must contain _http.log and _http_mock.log.
// Any fixture for a kind or capability no longer supporting IAM is flagged as stale.
//
// This check uses ratchet semantics against testdata/exceptions/missingiamtests.txt.
func TestMissingIAMTests(t *testing.T) {
	t.Parallel()

	smLoader, err := servicemappingloader.New()
	if err != nil {
		t.Fatalf("error loading service mappings: %v", err)
	}
	dclLoader := dclmetadata.New()
	dclSchemaLoader, err := dclschemaloader.New()
	if err != nil {
		t.Fatalf("error loading dcl schemas: %v", err)
	}
	allIAMSupport, err := iamsupport.All(iamsupport.Loaders{
		ServiceMappingLoader:  smLoader,
		ServiceMetadataLoader: dclLoader,
		DCLSchemaLoader:       dclSchemaLoader,
	})
	if err != nil {
		t.Fatalf("error computing IAM support: %v", err)
	}

	crds, err := crdloader.LoadAllCRDs()
	if err != nil {
		t.Fatalf("error loading crds: %v", err)
	}

	crdByGK := make(map[schema.GroupKind]*apiextensionsv1.CustomResourceDefinition)
	for i := range crds {
		crd := &crds[i]
		gk := schema.GroupKind{
			Group: crd.Spec.Group,
			Kind:  crd.Spec.Names.Kind,
		}
		crdByGK[gk] = crd
	}

	repoRoot := "../.."
	fixtureBase := filepath.Join(repoRoot, "pkg/test/resourcefixture/testdata/iampolicies")
	if _, err := os.Stat(fixtureBase); os.IsNotExist(err) {
		fixtureBase = filepath.Join(repoRoot, "pkg/test/resourcefixture/testdata/iam")
	}

	violations := findMissingIAMTests(allIAMSupport, crdByGK, fixtureBase)

	test.CompareRatchetFile(t, "testdata/exceptions/missingiamtests.txt", strings.Join(violations, "\n"))
}

// findMissingIAMTests inspects allIAMSupport for beta kinds and checks for required
// IAM fixtures and logs under fixtureBase, as well as stale fixtures.
func findMissingIAMTests(
	allIAMSupport []iamsupport.Support,
	crdByGK map[schema.GroupKind]*apiextensionsv1.CustomResourceDefinition,
	fixtureBase string,
) []string {
	var betaSupport []iamsupport.Support
	for _, s := range allIAMSupport {
		if s.Path == iamsupport.PathExternalOnly {
			// ExternalOnly kinds (Organization, BillingAccount) have v1beta1 external GVKs.
			betaSupport = append(betaSupport, s)
			continue
		}
		gk := s.GVK.GroupKind()
		crd, ok := crdByGK[gk]
		if !ok {
			continue
		}
		highestVersion := ""
		for _, v := range crd.Spec.Versions {
			if highestVersion == "" || version.CompareKubeAwareVersionStrings(highestVersion, v.Name) < 0 {
				highestVersion = v.Name
			}
		}
		if !strings.HasPrefix(highestVersion, "v1alpha") {
			betaSupport = append(betaSupport, s)
		}
	}

	// Sort betaSupport by Kind for deterministic results
	sort.Slice(betaSupport, func(i, j int) bool {
		return betaSupport[i].GVK.Kind < betaSupport[j].GVK.Kind
	})

	// Map of lower-cased kind to Support for all known kinds supporting IAM
	allByLowerKind := make(map[string]iamsupport.Support)
	for _, s := range allIAMSupport {
		allByLowerKind[strings.ToLower(s.GVK.Kind)] = s
	}

	var violations []string

	// Check required fixtures for each beta IAM kind
	for _, s := range betaSupport {
		kind := s.GVK.Kind
		kindLower := strings.ToLower(kind)

		// 1. IAMPartialPolicy
		if s.IAMPartialPolicy.Supported {
			fixRel := fmt.Sprintf("iampartialpolicy/resources/%s", kindLower)
			fixLogical := "iampolicies/" + fixRel
			dir := filepath.Join(fixtureBase, fixRel)
			if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
				violations = append(violations, fmt.Sprintf("[missing_iampartialpolicy] kind=%s", kind))
			} else {
				if _, err := os.Stat(filepath.Join(dir, "_http.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_log] fixture=%s", fixLogical))
				}
				if _, err := os.Stat(filepath.Join(dir, "_http_mock.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_mock_log] fixture=%s", fixLogical))
				}
			}
		}

		// 2. IAMPolicyMember
		if s.IAMPolicyMember.Supported {
			fixRel := fmt.Sprintf("iampolicymember/resources/%s", kindLower)
			fixLogical := "iampolicies/" + fixRel
			dir := filepath.Join(fixtureBase, fixRel)
			if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
				violations = append(violations, fmt.Sprintf("[missing_iampolicymember] kind=%s", kind))
			} else {
				if _, err := os.Stat(filepath.Join(dir, "_http.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_log] fixture=%s", fixLogical))
				}
				if _, err := os.Stat(filepath.Join(dir, "_http_mock.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_mock_log] fixture=%s", fixLogical))
				}
			}
		}

		// 3. IAM conditions (on IAMPartialPolicy)
		if s.IAMPartialPolicy.SupportsConditions {
			fixRel := fmt.Sprintf("iampartialpolicy/resources/%s-conditions", kindLower)
			fixLogical := "iampolicies/" + fixRel
			dir := filepath.Join(fixtureBase, fixRel)
			if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
				violations = append(violations, fmt.Sprintf("[missing_conditions] kind=%s", kind))
			} else {
				if _, err := os.Stat(filepath.Join(dir, "_http.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_log] fixture=%s", fixLogical))
				}
				if _, err := os.Stat(filepath.Join(dir, "_http_mock.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_mock_log] fixture=%s", fixLogical))
				}
			}
		}

		// 4. IAMAuditConfig
		if s.IAMAuditConfig {
			fixRel := fmt.Sprintf("iamauditconfig/resources/%s", kindLower)
			fixLogical := "iampolicies/" + fixRel
			dir := filepath.Join(fixtureBase, fixRel)
			if stat, err := os.Stat(dir); err != nil || !stat.IsDir() {
				violations = append(violations, fmt.Sprintf("[missing_iamauditconfig] kind=%s", kind))
			} else {
				if _, err := os.Stat(filepath.Join(dir, "_http.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_log] fixture=%s", fixLogical))
				}
				if _, err := os.Stat(filepath.Join(dir, "_http_mock.log")); err != nil {
					violations = append(violations, fmt.Sprintf("[missing_http_mock_log] fixture=%s", fixLogical))
				}
			}
		}
	}

	// Check stale fixtures under fixtureBase
	iamDirs := []string{"iampartialpolicy", "iampolicymember", "iamauditconfig", "iampolicy"}
	for _, iamDir := range iamDirs {
		resourcesDir := filepath.Join(fixtureBase, iamDir, "resources")
		entries, err := os.ReadDir(resourcesDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			name := entry.Name()
			fixLogical := fmt.Sprintf("iampolicies/%s/resources/%s", iamDir, name)

			if strings.HasSuffix(name, "-conditions") {
				baseKind := strings.TrimSuffix(name, "-conditions")
				s, ok := allByLowerKind[baseKind]
				if !ok || !s.IAMPartialPolicy.SupportsConditions {
					violations = append(violations, fmt.Sprintf("[stale_fixture] fixture=%s", fixLogical))
				}
			} else {
				s, ok := allByLowerKind[name]
				if !ok {
					violations = append(violations, fmt.Sprintf("[stale_fixture] fixture=%s", fixLogical))
				} else {
					switch iamDir {
					case "iampartialpolicy":
						if !s.IAMPartialPolicy.Supported {
							violations = append(violations, fmt.Sprintf("[stale_fixture] fixture=%s", fixLogical))
						}
					case "iampolicymember":
						if !s.IAMPolicyMember.Supported {
							violations = append(violations, fmt.Sprintf("[stale_fixture] fixture=%s", fixLogical))
						}
					case "iamauditconfig":
						if !s.IAMAuditConfig {
							violations = append(violations, fmt.Sprintf("[stale_fixture] fixture=%s", fixLogical))
						}
					case "iampolicy":
						if !s.IAMPolicy.Supported {
							violations = append(violations, fmt.Sprintf("[stale_fixture] fixture=%s", fixLogical))
						}
					}
				}
			}
		}
	}

	sort.Strings(violations)
	return violations
}

func TestFindMissingIAMTestsUnit(t *testing.T) {
	fixtureDir := t.TempDir()

	group := "example.cnrm.cloud.google.com"
	kindAlpha := "ExampleAlpha"
	kindBeta := "ExampleBeta"

	crdByGK := map[schema.GroupKind]*apiextensionsv1.CustomResourceDefinition{
		{Group: group, Kind: kindAlpha}: {
			Spec: apiextensionsv1.CustomResourceDefinitionSpec{
				Group: group,
				Names: apiextensionsv1.CustomResourceDefinitionNames{Kind: kindAlpha},
				Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
					{Name: "v1alpha1"},
				},
			},
		},
		{Group: group, Kind: kindBeta}: {
			Spec: apiextensionsv1.CustomResourceDefinitionSpec{
				Group: group,
				Names: apiextensionsv1.CustomResourceDefinitionNames{Kind: kindBeta},
				Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
					{Name: "v1alpha1"},
					{Name: "v1beta1"},
				},
			},
		},
	}

	allIAMSupport := []iamsupport.Support{
		{
			GVK:              schema.GroupVersionKind{Group: group, Version: "v1alpha1", Kind: kindAlpha},
			Path:             iamsupport.PathTerraform,
			IAMPartialPolicy: iamsupport.Capability{Supported: true, SupportsConditions: true},
			IAMPolicyMember:  iamsupport.Capability{Supported: true, SupportsConditions: true},
		},
		{
			GVK:              schema.GroupVersionKind{Group: group, Version: "v1beta1", Kind: kindBeta},
			Path:             iamsupport.PathTerraform,
			IAMPartialPolicy: iamsupport.Capability{Supported: true, SupportsConditions: true},
			IAMPolicyMember:  iamsupport.Capability{Supported: true, SupportsConditions: true},
			IAMAuditConfig:   true,
		},
	}

	// 1. Initial state: ExampleAlpha is alpha, so it requires no fixtures.
	// ExampleBeta is beta, so it requires:
	// - iampartialpolicy
	// - iampolicymember
	// - conditions
	// - iamauditconfig
	violations := findMissingIAMTests(allIAMSupport, crdByGK, fixtureDir)
	wantViolations := []string{
		"[missing_conditions] kind=ExampleBeta",
		"[missing_iamauditconfig] kind=ExampleBeta",
		"[missing_iampartialpolicy] kind=ExampleBeta",
		"[missing_iampolicymember] kind=ExampleBeta",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}

	// 2. Create the fixture folders without logs.
	betaLower := strings.ToLower(kindBeta)
	ppDir := filepath.Join(fixtureDir, "iampartialpolicy/resources", betaLower)
	pmDir := filepath.Join(fixtureDir, "iampolicymember/resources", betaLower)
	condDir := filepath.Join(fixtureDir, "iampartialpolicy/resources", betaLower+"-conditions")
	auditDir := filepath.Join(fixtureDir, "iamauditconfig/resources", betaLower)
	for _, d := range []string{ppDir, pmDir, condDir, auditDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}

	violations = findMissingIAMTests(allIAMSupport, crdByGK, fixtureDir)
	wantViolations = []string{
		"[missing_http_log] fixture=iampolicies/iamauditconfig/resources/examplebeta",
		"[missing_http_log] fixture=iampolicies/iampartialpolicy/resources/examplebeta",
		"[missing_http_log] fixture=iampolicies/iampartialpolicy/resources/examplebeta-conditions",
		"[missing_http_log] fixture=iampolicies/iampolicymember/resources/examplebeta",
		"[missing_http_mock_log] fixture=iampolicies/iamauditconfig/resources/examplebeta",
		"[missing_http_mock_log] fixture=iampolicies/iampartialpolicy/resources/examplebeta",
		"[missing_http_mock_log] fixture=iampolicies/iampartialpolicy/resources/examplebeta-conditions",
		"[missing_http_mock_log] fixture=iampolicies/iampolicymember/resources/examplebeta",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}

	// 3. Add _http.log to all fixtures.
	for _, d := range []string{ppDir, pmDir, condDir, auditDir} {
		if err := os.WriteFile(filepath.Join(d, "_http.log"), []byte("log"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	violations = findMissingIAMTests(allIAMSupport, crdByGK, fixtureDir)
	wantViolations = []string{
		"[missing_http_mock_log] fixture=iampolicies/iamauditconfig/resources/examplebeta",
		"[missing_http_mock_log] fixture=iampolicies/iampartialpolicy/resources/examplebeta",
		"[missing_http_mock_log] fixture=iampolicies/iampartialpolicy/resources/examplebeta-conditions",
		"[missing_http_mock_log] fixture=iampolicies/iampolicymember/resources/examplebeta",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}

	// 4. Add _http_mock.log to all fixtures. Now zero violations.
	for _, d := range []string{ppDir, pmDir, condDir, auditDir} {
		if err := os.WriteFile(filepath.Join(d, "_http_mock.log"), []byte("mock log"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	violations = findMissingIAMTests(allIAMSupport, crdByGK, fixtureDir)
	if len(violations) != 0 {
		t.Fatalf("expected 0 violations, got %v", violations)
	}

	// 5. Stale fixtures: add an unknown fixture directory.
	staleDir := filepath.Join(fixtureDir, "iampartialpolicy/resources/unknownkind")
	if err := os.MkdirAll(staleDir, 0755); err != nil {
		t.Fatal(err)
	}
	violations = findMissingIAMTests(allIAMSupport, crdByGK, fixtureDir)
	wantViolations = []string{
		"[stale_fixture] fixture=iampolicies/iampartialpolicy/resources/unknownkind",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}
	if err := os.RemoveAll(staleDir); err != nil {
		t.Fatal(err)
	}

	// 6. Stale conditions: kind exists but does not support conditions.
	allIAMSupportNoCond := []iamsupport.Support{
		{
			GVK:              schema.GroupVersionKind{Group: group, Version: "v1beta1", Kind: kindBeta},
			Path:             iamsupport.PathTerraform,
			IAMPartialPolicy: iamsupport.Capability{Supported: true, SupportsConditions: false},
			IAMPolicyMember:  iamsupport.Capability{Supported: true, SupportsConditions: true},
			IAMAuditConfig:   true,
		},
	}
	violations = findMissingIAMTests(allIAMSupportNoCond, crdByGK, fixtureDir)
	wantViolations = []string{
		"[stale_fixture] fixture=iampolicies/iampartialpolicy/resources/examplebeta-conditions",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}

	// 7. Promoting alpha to beta: ExampleAlpha gains v1beta1 version in CRD.
	crdByGKPromoted := map[schema.GroupKind]*apiextensionsv1.CustomResourceDefinition{
		{Group: group, Kind: kindAlpha}: {
			Spec: apiextensionsv1.CustomResourceDefinitionSpec{
				Group: group,
				Names: apiextensionsv1.CustomResourceDefinitionNames{Kind: kindAlpha},
				Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
					{Name: "v1alpha1"},
					{Name: "v1beta1"},
				},
			},
		},
		schema.GroupKind{Group: group, Kind: kindBeta}: crdByGK[schema.GroupKind{Group: group, Kind: kindBeta}],
	}
	violations = findMissingIAMTests(allIAMSupport, crdByGKPromoted, fixtureDir)
	wantViolations = []string{
		"[missing_conditions] kind=ExampleAlpha",
		"[missing_iampartialpolicy] kind=ExampleAlpha",
		"[missing_iampolicymember] kind=ExampleAlpha",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}

	// 8. ExternalOnly kind without CRD is treated as beta.
	allIAMSupportWithExt := append([]iamsupport.Support(nil), allIAMSupport...)
	allIAMSupportWithExt = append(allIAMSupportWithExt, iamsupport.Support{
		GVK:              schema.GroupVersionKind{Group: "resourcemanager.cnrm.cloud.google.com", Version: "v1beta1", Kind: "Organization"},
		Path:             iamsupport.PathExternalOnly,
		IAMPartialPolicy: iamsupport.Capability{Supported: true, SupportsConditions: true},
		IAMPolicyMember:  iamsupport.Capability{Supported: true, SupportsConditions: true},
		IAMAuditConfig:   true,
	})
	violations = findMissingIAMTests(allIAMSupportWithExt, crdByGK, fixtureDir)
	wantViolations = []string{
		"[missing_conditions] kind=Organization",
		"[missing_iamauditconfig] kind=Organization",
		"[missing_iampartialpolicy] kind=Organization",
		"[missing_iampolicymember] kind=Organization",
	}
	if !slices.Equal(violations, wantViolations) {
		t.Fatalf("findMissingIAMTests() = %v, want %v", violations, wantViolations)
	}
}
