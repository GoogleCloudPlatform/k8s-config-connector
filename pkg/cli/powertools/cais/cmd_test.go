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

package cais

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dns/v1beta1"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/apis/filestore/v1beta1"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/apis/identityplatform/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/kccscheme"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cais"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cais/caistesting"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/objects"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/controller"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"

	_ "github.com/GoogleCloudPlatform/k8s-config-connector/apis"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
)

func TestReadObjectsAndGetCAISIdentities(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()

	tempDir, err := os.MkdirTemp("", "cais-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	yamlContent := `
apiVersion: dns.cnrm.cloud.google.com/v1beta1
kind: DNSManagedZone
metadata:
  name: test-zone
  namespace: test-namespace
  annotations:
    cnrm.cloud.google.com/project-id: "my-project-id"
spec:
  dnsName: "test.example.com."
`

	tempFile := filepath.Join(tempDir, "zone.yaml")
	if err := os.WriteFile(tempFile, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	objects, err := cais.ReadObjects(false, tempFile, "")
	if err != nil {
		t.Fatalf("ReadObjects failed: %v", err)
	}

	if len(objects) != 1 {
		t.Fatalf("expected 1 object, got %d", len(objects))
	}

	u := objects[0]
	if u.GetName() != "test-zone" || u.GetNamespace() != "test-namespace" {
		t.Errorf("unexpected object metadata: %s/%s", u.GetNamespace(), u.GetName())
	}

	reader := cais.NewInMemoryReader(scheme, objects)

	results, err := cais.GetCAISIdentities(ctx, scheme, reader, objects)
	if err != nil {
		t.Fatalf("GetCAISIdentities failed: %v", err)
	}

	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}

	res := results[0]
	if res.Kind != "DNSManagedZone" {
		t.Errorf("expected Kind DNSManagedZone, got %s", res.Kind)
	}
	if res.CAISURL != "//dns.googleapis.com/projects/my-project-id/managedZones/test-zone" {
		t.Errorf("unexpected CAIS URL: %s", res.CAISURL)
	}

	// Test formatting
	var outBuf bytes.Buffer
	if err := formatResults(&outBuf, results, "yaml"); err != nil {
		t.Fatalf("formatting to yaml failed: %v", err)
	}

	wantYAML := "- caisURL: //dns.googleapis.com/projects/my-project-id/managedZones/test-zone\n  group: dns.cnrm.cloud.google.com\n  kind: DNSManagedZone\n  name: test-zone\n  namespace: test-namespace\n  version: v1beta1\n"
	if diff := cmp.Diff(wantYAML, outBuf.String()); diff != "" {
		t.Errorf("YAML output mismatch (-want +got):\n%s", diff)
	}

	outBuf.Reset()
	if err := formatResults(&outBuf, results, "json"); err != nil {
		t.Fatalf("formatting to json failed: %v", err)
	}

	wantJSON := `[
  {
    "group": "dns.cnrm.cloud.google.com",
    "version": "v1beta1",
    "kind": "DNSManagedZone",
    "namespace": "test-namespace",
    "name": "test-zone",
    "caisURL": "//dns.googleapis.com/projects/my-project-id/managedZones/test-zone"
  }
]
`
	if diff := cmp.Diff(wantJSON, outBuf.String()); diff != "" {
		t.Errorf("JSON output mismatch (-want +got):\n%s", diff)
	}

	outBuf.Reset()
	if err := formatResults(&outBuf, results, "text"); err != nil {
		t.Fatalf("formatting to text failed: %v", err)
	}

	wantText := "GROUP                       VERSION   KIND             NAMESPACE        NAME        CAIS_URL                                                             ERROR\ndns.cnrm.cloud.google.com   v1beta1   DNSManagedZone   test-namespace   test-zone   //dns.googleapis.com/projects/my-project-id/managedZones/test-zone   \n"
	if diff := cmp.Diff(wantText, outBuf.String()); diff != "" {
		t.Errorf("Text output mismatch (-want +got):\n%s", diff)
	}
}

func TestInMemoryReaderNotFound(t *testing.T) {
	scheme := runtime.NewScheme()

	reader := cais.NewInMemoryReader(scheme, []*unstructured.Unstructured{})

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "dns.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "DNSManagedZone",
	})

	err := reader.Get(context.Background(), client.ObjectKey{}, u)
	if err == nil {
		t.Fatalf("expected NotFound error, got nil")
	}
}

func TestGoldenIdentitiesYamlFiles(t *testing.T) {
	ctx := context.Background()
	scheme := cais.NewScheme()

	// Initialize the exact fake org/project/billing variables as E2E test harness using our refactored method
	caistesting.InitializeFakeGCPVariables()

	rootPath := filepath.Join("..", "..", "..", "test", "resourcefixture", "testdata")

	// Verify or generate _identities.yaml files for all test folders that contain create.yaml
	err := filepath.WalkDir(rootPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Name() != "create.yaml" {
			return nil
		}

		dir := filepath.Dir(path)

		var allObjs []*unstructured.Unstructured

		gcpProject := testgcp.GCPProject{ProjectID: "mock-project", ProjectNumber: 1234567890}

		var depBytes []byte

		// Parse dependencies.yaml first to exactly match the E2E test sequence/ordering
		depPath := filepath.Join(dir, "dependencies.yaml")
		if _, err := os.Stat(depPath); err == nil {
			var err error
			depBytes, err = os.ReadFile(depPath)
			if err != nil {
				t.Fatalf("failed to read dependencies.yaml for %s: %v", dir, err)
			}
			// Expand placeholders using ReplaceTestVars exactly like E2E tests
			depBytesExpanded := testcontroller.ReplaceTestVars(t, depBytes, "puxvndidajatl5i", gcpProject)
			depBytesExpanded = cleanDoubleQuotes(depBytesExpanded)

			depObjs, err := objects.ParseObjectsFromStream(bytes.NewReader(depBytesExpanded))
			if err != nil {
				t.Fatalf("failed to parse dependencies.yaml for %s: %v", dir, err)
			}
			allObjs = append(allObjs, depObjs...)
		}

		// Parse create.yaml (the primary resource under test) and append it last
		createBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read create.yaml for %s: %v", dir, err)
		}
		createBytesExpanded := testcontroller.ReplaceTestVars(t, createBytes, "puxvndidajatl5i", gcpProject)
		createBytesExpanded = cleanDoubleQuotes(createBytesExpanded)

		createObjs, err := objects.ParseObjectsFromStream(bytes.NewReader(createBytesExpanded))
		if err != nil {
			t.Fatalf("failed to parse create.yaml for %s: %v", dir, err)
		}
		allObjs = append(allObjs, createObjs...)

		// Filter to KCC resources only, exactly as in E2E tests
		var kccObjs []*unstructured.Unstructured
		for _, u := range allObjs {
			group := u.GroupVersionKind().Group
			if strings.HasSuffix(group, ".cnrm.cloud.google.com") && group != "core.cnrm.cloud.google.com" {
				kccObjs = append(kccObjs, u)
			}
		}

		// Pre-populate missing default namespaces and project ID annotations to emulate live Kube E2E tests
		for _, u := range kccObjs {
			if u.GetNamespace() == "" {
				u.SetNamespace("puxvndidajatl5i")
			}
			annotations := u.GetAnnotations()
			if annotations == nil {
				annotations = make(map[string]string)
			}
			if annotations["cnrm.cloud.google.com/project-id"] == "" {
				annotations["cnrm.cloud.google.com/project-id"] = "mock-project"
				u.SetAnnotations(annotations)
			}

			// Inject status.externalRef for CloudTalentSolutionTenant to simulate a reconciled tenant in static unit tests.
			if u.GetKind() == "CloudTalentSolutionTenant" && u.GroupVersionKind().Group == "cloudtalentsolution.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						} else if gu.GetKind() == "CloudTalentSolutionCompany" {
							if parentName, ok, _ := unstructured.NestedString(gu.Object, "spec", "parentRef", "name"); ok && parentName == u.GetName() {
								if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
									if parts := strings.Split(extRef, "/companies/"); len(parts) == 2 {
										_ = unstructured.SetNestedField(u.Object, parts[0], "status", "externalRef")
									}
								}
							}
						}
					}
				}
			}

			// Inject status.externalRef for CloudTalentSolutionCompany to simulate a reconciled company in static unit tests.
			if u.GetKind() == "CloudTalentSolutionCompany" && u.GroupVersionKind().Group == "cloudtalentsolution.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for RedisAuthToken to simulate a reconciled token in static unit tests.
			if u.GetKind() == "RedisAuthToken" && u.GroupVersionKind().Group == "redis.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for AgentRegistrySkill to simulate a reconciled skill in static unit tests.
			if u.GetKind() == "AgentRegistrySkill" && u.GroupVersionKind().Group == "agentregistry.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
						if parentName, _, _ := unstructured.NestedString(gu.Object, "spec", "parentRef", "name"); parentName == u.GetName() {
							if childExtRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && childExtRef != "" {
								if parts := strings.Split(childExtRef, "/revisions/"); len(parts) == 2 {
									_ = unstructured.SetNestedField(u.Object, parts[0], "status", "externalRef")
								}
							}
						}
					}
				}
			}

			// Inject status.externalRef for AdvisoryNotificationsSetting to simulate a reconciled settings in static unit tests.
			if u.GetKind() == "AdvisoryNotificationsSetting" && u.GroupVersionKind().Group == "advisorynotifications.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for BigQueryAnalyticsHubSubscription to simulate a reconciled subscription in static unit tests.
			if u.GetKind() == "BigQueryAnalyticsHubSubscription" && u.GroupVersionKind().Group == "bigqueryanalyticshub.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for AIPlatformRAGCorpus to simulate a reconciled corpus in static unit tests.
			if u.GetKind() == "AIPlatformRAGCorpus" && u.GroupVersionKind().Group == "aiplatform.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
						if parentName, _, _ := unstructured.NestedString(gu.Object, "spec", "parentRef", "name"); parentName == u.GetName() {
							if childExtRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && childExtRef != "" {
								if parts := strings.Split(childExtRef, "/ragFiles/"); len(parts) == 2 {
									_ = unstructured.SetNestedField(u.Object, parts[0], "status", "externalRef")
								}
							}
						}
					}
				}
			}

			// Inject status.externalRef for AIPlatformRAGFile to simulate a reconciled file in static unit tests.
			if u.GetKind() == "AIPlatformRAGFile" && u.GroupVersionKind().Group == "aiplatform.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for TranslateDataset to simulate a reconciled dataset in static unit tests.
			if u.GetKind() == "TranslateDataset" && u.GroupVersionKind().Group == "translate.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					datasetID := "490e724afa41cdec"
					if displayName, _, _ := unstructured.NestedString(u.Object, "spec", "displayName"); strings.HasPrefix(displayName, "dsmax") || strings.Contains(displayName, "-max-") || strings.Contains(displayName, "maximal") {
						datasetID = "44137ec33dbf6f80"
					}
					projectID := annotations["cnrm.cloud.google.com/project-id"]
					if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
						projectID = strings.TrimPrefix(proj, "projects/")
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/datasets/%s", projectID, location, datasetID)
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}

			// Inject status.externalRef for TranslateModel to simulate a reconciled model in static unit tests.
			if u.GetKind() == "TranslateModel" && u.GroupVersionKind().Group == "translate.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					modelID := "TRL490e724afa41cdec"
					if displayName, _, _ := unstructured.NestedString(u.Object, "spec", "displayName"); strings.HasPrefix(displayName, "modmax") || strings.Contains(displayName, "-max-") || strings.Contains(displayName, "maximal") {
						modelID = "TRL44137ec33dbf6f80"
					}
					projectID := annotations["cnrm.cloud.google.com/project-id"]
					if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
						projectID = strings.TrimPrefix(proj, "projects/")
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/models/%s", projectID, location, modelID)
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}

			// Inject status.externalRef for DLPJob to simulate a reconciled job in static unit tests.
			if u.GetKind() == "DLPJob" && u.GroupVersionKind().Group == "dlp.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for DataplexEntryGroup to simulate a reconciled entry group in static unit tests.
			if u.GetKind() == "DataplexEntryGroup" && u.GroupVersionKind().Group == "dataplex.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = proj
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				entryGroupID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if entryGroupID == "" {
					entryGroupID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/entryGroups/%s", projectID, location, entryGroupID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DataplexEntryGroup %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for DataplexEntryType to simulate a reconciled entry type in static unit tests.
			if u.GetKind() == "DataplexEntryType" && u.GroupVersionKind().Group == "dataplex.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = proj
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				entryTypeID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if entryTypeID == "" {
					entryTypeID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/entryTypes/%s", projectID, location, entryTypeID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DataplexEntryType %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for CCInsightsQaQuestion to simulate a reconciled question in static unit tests.
			if u.GetKind() == "CCInsightsQaQuestion" && u.GroupVersionKind().Group == "contactcenterinsights.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for CCInsightsIssueModel to simulate a reconciled issue model in static unit tests.
			if u.GetKind() == "CCInsightsIssueModel" && u.GroupVersionKind().Group == "contactcenterinsights.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for CCInsightsQAScorecardRevision to simulate a reconciled revision in static unit tests.
			if u.GetKind() == "CCInsightsQAScorecardRevision" && u.GroupVersionKind().Group == "contactcenterinsights.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					revID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if revID == "" {
						revID = u.GetName()
					}
					parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name")
					parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external")
					if parentExt != "" {
						extRef = fmt.Sprintf("%s/revisions/%s", strings.TrimSuffix(parentExt, "/"), revID)
						_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
					} else if parentName != "" {
						projectID := annotations["cnrm.cloud.google.com/project-id"]
						location := "us-central1"
						for _, other := range kccObjs {
							if other.GetKind() == "CCInsightsQAScorecard" && other.GetName() == parentName {
								if loc, _, _ := unstructured.NestedString(other.Object, "spec", "location"); loc != "" {
									location = loc
								}
								if proj, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external"); proj != "" {
									projectID = proj
								}
								break
							}
						}
						extRef = fmt.Sprintf("projects/%s/locations/%s/qaScorecards/%s/revisions/%s", projectID, location, parentName, revID)
						_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
					}
				}
			}

			// Inject status.externalRef for AIPlatformBatchPredictionJob to simulate a reconciled batch prediction job in static unit tests.
			if u.GetKind() == "AIPlatformBatchPredictionJob" && u.GroupVersionKind().Group == "aiplatform.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for AIPlatformNasJob to simulate a reconciled nas job in static unit tests.
			if u.GetKind() == "AIPlatformNasJob" && u.GroupVersionKind().Group == "aiplatform.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for StorageRapidCache to simulate a reconciled rapid cache in static unit tests.
			if u.GetKind() == "StorageRapidCache" && u.GroupVersionKind().Group == "storage.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for DialogflowConversationModel to simulate a reconciled conversation model in static unit tests.
			if u.GetKind() == "DialogflowConversationModel" && u.GroupVersionKind().Group == "dialogflow.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for DialogflowConversationProfile to simulate a reconciled conversation profile in static unit tests.
			if u.GetKind() == "DialogflowConversationProfile" && u.GroupVersionKind().Group == "dialogflow.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for DialogflowGeneratorEvaluation to simulate a reconciled generator evaluation in static unit tests.
			if u.GetKind() == "DialogflowGeneratorEvaluation" && u.GroupVersionKind().Group == "dialogflow.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for ResourceManagerTagHold to simulate a reconciled tag hold in static unit tests.
			if u.GetKind() == "ResourceManagerTagHold" && u.GroupVersionKind().Group == "resourcemanager.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for CloudBuildBuild to simulate a reconciled build in static unit tests.
			if u.GetKind() == "CloudBuildBuild" && u.GroupVersionKind().Group == "cloudbuild.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for BigLakeIcebergNamespace to simulate a reconciled iceberg namespace in static unit tests.
			if u.GetKind() == "BigLakeIcebergNamespace" && u.GroupVersionKind().Group == "bigquerybiglake.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for TestingTestMatrix to simulate a reconciled test matrix in static unit tests.
			if u.GetKind() == "TestingTestMatrix" && u.GroupVersionKind().Group == "testing.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for DataplexEntity to simulate a reconciled entity in static unit tests.
			if u.GetKind() == "DataplexEntity" && u.GroupVersionKind().Group == "dataplex.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					entityID, _, _ := unstructured.NestedString(u.Object, "spec", "id")
					if entityID == "" {
						entityID, _, _ = unstructured.NestedString(u.Object, "spec", "resourceID")
					}
					if entityID == "" {
						entityID = u.GetName()
					}
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/entities/%s", strings.TrimSuffix(parentExt, "/"), entityID)
						_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						projectID := annotations["cnrm.cloud.google.com/project-id"]
						location := "us-central1"
						lakeName := ""
						for _, other := range kccObjs {
							if other.GetKind() == "DataplexZone" && other.GetName() == parentName {
								if lake, _, _ := unstructured.NestedString(other.Object, "spec", "lakeRef", "name"); lake != "" {
									lakeName = lake
								}
								break
							}
						}
						if lakeName != "" {
							for _, other := range kccObjs {
								if other.GetKind() == "DataplexLake" && other.GetName() == lakeName {
									if loc, _, _ := unstructured.NestedString(other.Object, "spec", "location"); loc != "" {
										location = loc
									}
									if proj, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external"); proj != "" {
										projectID = proj
									}
									break
								}
							}
							extRef = fmt.Sprintf("projects/%s/locations/%s/lakes/%s/zones/%s/entities/%s", projectID, location, lakeName, parentName, entityID)
							_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
						}
					}
				}
			}

			// Inject status.externalRef for DataplexPartition to simulate a reconciled partition in static unit tests.
			if u.GetKind() == "DataplexPartition" && u.GroupVersionKind().Group == "dataplex.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for SecuritycenterEventThreatDetectionCustomModule and SecuritycenterSecurityHealthAnalyticsCustomModule to simulate a reconciled custom module in static unit tests.
			if (u.GetKind() == "SecuritycenterEventThreatDetectionCustomModule" || u.GetKind() == "SecuritycenterSecurityHealthAnalyticsCustomModule") && u.GroupVersionKind().Group == "securitycenter.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for SecurityCenterManagementSecurityHealthAnalyticsCustomModule to simulate a reconciled custom module in static unit tests.
			if u.GetKind() == "SecurityCenterManagementSecurityHealthAnalyticsCustomModule" && u.GroupVersionKind().Group == "securitycentermanagement.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								extRef = strings.ReplaceAll(extRef, "${organizationID}", testgcp.TestOrgID.Get())
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for CloudSupportSupportEventSubscription to simulate a reconciled subscription in static unit tests.
			if u.GetKind() == "CloudSupportSupportEventSubscription" && u.GroupVersionKind().Group == "cloudsupport.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								extRef = strings.ReplaceAll(extRef, "${organizationID}", testgcp.TestOrgID.Get())
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for AppEngineAuthorizedCertificate to simulate a reconciled certificate in static unit tests.
			if u.GetKind() == "AppEngineAuthorizedCertificate" && u.GroupVersionKind().Group == "appengine.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.name and status.externalRef for TagsTagValue to simulate a reconciled tag value in static unit tests.
			if u.GetKind() == "TagsTagValue" && u.GroupVersionKind().Group == "tags.cnrm.cloud.google.com" {
				tagValueID := "${tagValueID}"
				if err := unstructured.SetNestedField(u.Object, "tagValues/"+tagValueID, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for TagsTagValue %s: %v", u.GetName(), err)
				}
				if err := unstructured.SetNestedField(u.Object, tagValueID, "status", "name"); err != nil {
					t.Fatalf("failed to inject status.name for TagsTagValue %s: %v", u.GetName(), err)
				}
			}
			// Inject status.name and status.externalRef for Folders to simulate a reconciled folder in static unit tests.
			if u.GetKind() == "Folder" && u.GroupVersionKind().Group == "resourcemanager.cnrm.cloud.google.com" {
				folderID := u.GetName()
				if err := unstructured.SetNestedField(u.Object, "folders/"+folderID, "status", "name"); err != nil {
					t.Fatalf("failed to inject status.name for Folder %s: %v", u.GetName(), err)
				}
				if err := unstructured.SetNestedField(u.Object, "folders/"+folderID, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for Folder %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef and status.policyId for ComputeOrganizationSecurityPolicy to simulate a reconciled security policy in static unit tests.
			if u.GetKind() == "ComputeOrganizationSecurityPolicy" && u.GroupVersionKind().Group == "compute.cnrm.cloud.google.com" {
				policyID := "${securityPolicyID}"
				if err := unstructured.SetNestedField(u.Object, "locations/global/securityPolicies/"+policyID, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for ComputeOrganizationSecurityPolicy %s: %v", u.GetName(), err)
				}
				if err := unstructured.SetNestedField(u.Object, policyID, "status", "policyId"); err != nil {
					t.Fatalf("failed to inject status.policyId for ComputeOrganizationSecurityPolicy %s: %v", u.GetName(), err)
				}
			}

			// Inject status.name and status.externalRef for DialogflowCXAgent to simulate a reconciled agent in static unit tests.
			if u.GetKind() == "DialogflowCXAgent" && u.GroupVersionKind().Group == "dialogflowcx.cnrm.cloud.google.com" {
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "global"
				}
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				if projectID == "" {
					projectID = "mock-project"
				}
				agentName := fmt.Sprintf("projects/%s/locations/%s/agents/%s", projectID, location, u.GetName())
				if err := unstructured.SetNestedField(u.Object, agentName, "status", "name"); err != nil {
					t.Fatalf("failed to inject status.name for DialogflowCXAgent %s: %v", u.GetName(), err)
				}
				if err := unstructured.SetNestedField(u.Object, agentName, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DialogflowCXAgent %s: %v", u.GetName(), err)
				}
			}

			// Inject status.name and status.externalRef for DialogflowCXFlow to simulate a reconciled flow in static unit tests.
			if u.GetKind() == "DialogflowCXFlow" && u.GroupVersionKind().Group == "dialogflowcx.cnrm.cloud.google.com" {
				parent, _, _ := unstructured.NestedString(u.Object, "spec", "parent")
				flowID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if flowID == "" {
					flowID = u.GetName()
				}
				if parent == "" {
					projectID := annotations["cnrm.cloud.google.com/project-id"]
					if projectID == "" {
						projectID = "mock-project"
					}
					parent = fmt.Sprintf("projects/%s/locations/global/agents/mock-agent", projectID)
				}
				flowName := fmt.Sprintf("%s/flows/%s", strings.TrimSuffix(parent, "/"), flowID)
				if err := unstructured.SetNestedField(u.Object, flowName, "status", "name"); err != nil {
					t.Fatalf("failed to inject status.name for DialogflowCXFlow %s: %v", u.GetName(), err)
				}
				if err := unstructured.SetNestedField(u.Object, flowName, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DialogflowCXFlow %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for ComposerEnvironment to simulate a reconciled environment in static unit tests.
			if u.GetKind() == "ComposerEnvironment" && u.GroupVersionKind().Group == "composer.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				envID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if envID == "" {
					envID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/environments/%s", projectID, location, envID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for ComposerEnvironment %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for LiveStreamChannel to simulate a reconciled channel in static unit tests.
			if u.GetKind() == "LiveStreamChannel" && u.GroupVersionKind().Group == "livestream.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				channelID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if channelID == "" {
					channelID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/channels/%s", projectID, location, channelID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for LiveStreamChannel %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for ManagedKafkaConnectCluster to simulate a reconciled connect cluster in static unit tests.
			if u.GetKind() == "ManagedKafkaConnectCluster" && u.GroupVersionKind().Group == "managedkafka.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				clusterID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if clusterID == "" {
					clusterID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/connectClusters/%s", projectID, location, clusterID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for ManagedKafkaConnectCluster %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for ManagedKafkaSchemaRegistry to simulate a reconciled schema registry in static unit tests.
			if u.GetKind() == "ManagedKafkaSchemaRegistry" && u.GroupVersionKind().Group == "managedkafka.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					schemaRegistryID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if schemaRegistryID == "" {
						schemaRegistryID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/schemaRegistries/%s", projectID, location, schemaRegistryID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for ManagedKafkaSchemaRegistry %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for DataplexGlossary to simulate a reconciled glossary in static unit tests.
			if u.GetKind() == "DataplexGlossary" && u.GroupVersionKind().Group == "dataplex.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				glossaryID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if glossaryID == "" {
					glossaryID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/glossaries/%s", projectID, location, glossaryID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DataplexGlossary %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for ConfigDeliveryResourceBundle to simulate a reconciled bundle in static unit tests.
			if u.GetKind() == "ConfigDeliveryResourceBundle" && u.GroupVersionKind().Group == "configdelivery.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = proj
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				bundleID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if bundleID == "" {
					bundleID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/resourceBundles/%s", projectID, location, bundleID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for ConfigDeliveryResourceBundle %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for ConfigDeliveryRelease to simulate a reconciled release in static unit tests.
			if u.GetKind() == "ConfigDeliveryRelease" && u.GroupVersionKind().Group == "configdelivery.cnrm.cloud.google.com" {
				releaseID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if releaseID == "" {
					releaseID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/releases/%s", strings.TrimSuffix(parentExt, "/"), releaseID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					location := "us-central1"
					projectID := annotations["cnrm.cloud.google.com/project-id"]
					for _, other := range kccObjs {
						if other.GetKind() == "ConfigDeliveryResourceBundle" && other.GetName() == parentName {
							if loc, _, _ := unstructured.NestedString(other.Object, "spec", "location"); loc != "" {
								location = loc
							}
							if proj, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external"); proj != "" {
								projectID = proj
							}
							break
						}
					}
					extRef = fmt.Sprintf("projects/%s/locations/%s/resourceBundles/%s/releases/%s", projectID, location, parentName, releaseID)
				}
				if extRef != "" {
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for ConfigDeliveryRelease %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for MigrationCenterReportConfig to simulate a reconciled report config in static unit tests.
			if u.GetKind() == "MigrationCenterReportConfig" && u.GroupVersionKind().Group == "migrationcenter.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = strings.TrimPrefix(proj, "projects/")
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				reportConfigID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if reportConfigID == "" {
					reportConfigID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/reportConfigs/%s", projectID, location, reportConfigID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for MigrationCenterReportConfig %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for MigrationCenterImportJob to simulate a reconciled import job in static unit tests.
			if u.GetKind() == "MigrationCenterImportJob" && u.GroupVersionKind().Group == "migrationcenter.cnrm.cloud.google.com" {
				projectID := annotations["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = strings.TrimPrefix(proj, "projects/")
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				importJobID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if importJobID == "" {
					importJobID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/importJobs/%s", projectID, location, importJobID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for MigrationCenterImportJob %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for FinancialServicesInstance to simulate a reconciled instance in static unit tests.
			if u.GetKind() == "FinancialServicesInstance" && u.GroupVersionKind().Group == "financialservices.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				instanceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if instanceID == "" {
					instanceID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/instances/%s", projectID, location, instanceID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for FinancialServicesInstance %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for VertexAIMetadataStore to simulate a reconciled metadata store in static unit tests.
			if u.GetKind() == "VertexAIMetadataStore" && u.GroupVersionKind().Group == "vertexai.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				region, _, _ := unstructured.NestedString(u.Object, "spec", "region")
				if region == "" {
					region = "us-central1"
				}
				storeID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if storeID == "" {
					storeID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/metadataStores/%s", projectID, region, storeID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for VertexAIMetadataStore %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for CESApp to simulate a reconciled app in static unit tests.
			if u.GetKind() == "CESApp" && u.GroupVersionKind().Group == "ces.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us"
				}
				appID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if appID == "" {
					appID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/apps/%s", projectID, location, appID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for CESApp %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for CloudDeployDeliveryPipeline to simulate a reconciled delivery pipeline in static unit tests.
			if u.GetKind() == "CloudDeployDeliveryPipeline" && u.GroupVersionKind().Group == "clouddeploy.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				pipelineID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if pipelineID == "" {
					pipelineID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/deliveryPipelines/%s", projectID, location, pipelineID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for CloudDeployDeliveryPipeline %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for CloudDeployRelease to simulate a reconciled release in static unit tests.
			if u.GetKind() == "CloudDeployRelease" && u.GroupVersionKind().Group == "clouddeploy.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					releaseID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if releaseID == "" {
						releaseID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/releases/%s", strings.TrimSuffix(parentExt, "/"), releaseID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						for _, other := range kccObjs {
							if other.GetKind() == "CloudDeployDeliveryPipeline" && other.GetName() == parentName {
								if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
									extRef = fmt.Sprintf("%s/releases/%s", strings.TrimSuffix(otherExt, "/"), releaseID)
								} else {
									projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
									projectID = strings.TrimPrefix(projectID, "projects/")
									if projectID == "" {
										otherAnn := other.GetAnnotations()
										if otherAnn != nil {
											projectID = otherAnn["cnrm.cloud.google.com/project-id"]
										}
									}
									if projectID == "" {
										projectID = annotations["cnrm.cloud.google.com/project-id"]
									}
									if projectID == "" {
										projectID = "mock-project"
									}
									location, _, _ := unstructured.NestedString(other.Object, "spec", "location")
									if location == "" {
										location = "us-central1"
									}
									pipelineID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
									if pipelineID == "" {
										pipelineID = other.GetName()
									}
									extRef = fmt.Sprintf("projects/%s/locations/%s/deliveryPipelines/%s/releases/%s", projectID, location, pipelineID, releaseID)
								}
								break
							}
						}
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for CloudDeployRelease %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for DesignCenterSpace to simulate a reconciled space in static unit tests.
			if u.GetKind() == "DesignCenterSpace" && u.GroupVersionKind().Group == "designcenter.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				spaceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if spaceID == "" {
					spaceID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/spaces/%s", projectID, location, spaceID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DesignCenterSpace %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for DesignCenterCatalog to simulate a reconciled catalog in static unit tests.
			if u.GetKind() == "DesignCenterCatalog" && u.GroupVersionKind().Group == "designcenter.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					catalogID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if catalogID == "" {
						catalogID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/catalogs/%s", strings.TrimSuffix(parentExt, "/"), catalogID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						for _, other := range kccObjs {
							if other.GetKind() == "DesignCenterSpace" && other.GetName() == parentName {
								if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
									extRef = fmt.Sprintf("%s/catalogs/%s", strings.TrimSuffix(otherExt, "/"), catalogID)
								} else {
									projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
									projectID = strings.TrimPrefix(projectID, "projects/")
									if projectID == "" {
										otherAnn := other.GetAnnotations()
										if otherAnn != nil {
											projectID = otherAnn["cnrm.cloud.google.com/project-id"]
										}
									}
									if projectID == "" {
										projectID = annotations["cnrm.cloud.google.com/project-id"]
									}
									if projectID == "" {
										projectID = "mock-project"
									}
									location, _, _ := unstructured.NestedString(other.Object, "spec", "location")
									if location == "" {
										location = "us-central1"
									}
									spaceID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
									if spaceID == "" {
										spaceID = other.GetName()
									}
									extRef = fmt.Sprintf("projects/%s/locations/%s/spaces/%s/catalogs/%s", projectID, location, spaceID, catalogID)
								}
								break
							}
						}
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for DesignCenterCatalog %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for DesignCenterCatalogTemplate to simulate a reconciled template in static unit tests.
			if u.GetKind() == "DesignCenterCatalogTemplate" && u.GroupVersionKind().Group == "designcenter.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					templateID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if templateID == "" {
						templateID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/templates/%s", strings.TrimSuffix(parentExt, "/"), templateID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						for _, other := range kccObjs {
							if other.GetKind() == "DesignCenterCatalog" && other.GetName() == parentName {
								if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
									extRef = fmt.Sprintf("%s/templates/%s", strings.TrimSuffix(otherExt, "/"), templateID)
								}
								break
							}
						}
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for DesignCenterCatalogTemplate %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for DesignCenterApplicationTemplate to simulate a reconciled application template in static unit tests.
			if u.GetKind() == "DesignCenterApplicationTemplate" && u.GroupVersionKind().Group == "designcenter.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					templateID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if templateID == "" {
						templateID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/applicationTemplates/%s", strings.TrimSuffix(parentExt, "/"), templateID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						for _, other := range kccObjs {
							if other.GetKind() == "DesignCenterSpace" && other.GetName() == parentName {
								if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
									extRef = fmt.Sprintf("%s/applicationTemplates/%s", strings.TrimSuffix(otherExt, "/"), templateID)
								} else {
									projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
									projectID = strings.TrimPrefix(projectID, "projects/")
									if projectID == "" {
										otherAnn := other.GetAnnotations()
										if otherAnn != nil {
											projectID = otherAnn["cnrm.cloud.google.com/project-id"]
										}
									}
									if projectID == "" {
										projectID = annotations["cnrm.cloud.google.com/project-id"]
									}
									if projectID == "" {
										projectID = "mock-project"
									}
									location, _, _ := unstructured.NestedString(other.Object, "spec", "location")
									if location == "" {
										location = "us-central1"
									}
									spaceID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
									if spaceID == "" {
										spaceID = other.GetName()
									}
									extRef = fmt.Sprintf("projects/%s/locations/%s/spaces/%s/applicationTemplates/%s", projectID, location, spaceID, templateID)
								}
								break
							}
						}
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for DesignCenterApplicationTemplate %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for DesignCenterComponent to simulate a reconciled component in static unit tests.
			if u.GetKind() == "DesignCenterComponent" && u.GroupVersionKind().Group == "designcenter.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					componentID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if componentID == "" {
						componentID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/components/%s", strings.TrimSuffix(parentExt, "/"), componentID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						for _, other := range kccObjs {
							if other.GetKind() == "DesignCenterApplicationTemplate" && other.GetName() == parentName {
								if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
									extRef = fmt.Sprintf("%s/components/%s", strings.TrimSuffix(otherExt, "/"), componentID)
								}
								break
							}
						}
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for DesignCenterComponent %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for BigLakeIcebergCatalog and BigLakeHiveCatalog to simulate a reconciled catalog in static unit tests.
			if (u.GetKind() == "BigLakeIcebergCatalog" || u.GetKind() == "BigLakeHiveCatalog") && u.GroupVersionKind().Group == "bigquerybiglake.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				catalogID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if catalogID == "" {
					catalogID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/catalogs/%s", projectID, catalogID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for %s %s: %v", u.GetKind(), u.GetName(), err)
				}
			}

			// Inject status.externalRef for BigLakeHiveDatabase to simulate a reconciled database in static unit tests.
			if u.GetKind() == "BigLakeHiveDatabase" && u.GroupVersionKind().Group == "bigquerybiglake.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					databaseID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if databaseID == "" {
						databaseID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/databases/%s", strings.TrimSuffix(parentExt, "/"), databaseID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						for _, other := range kccObjs {
							if other.GetKind() == "BigLakeHiveCatalog" && other.GetName() == parentName {
								if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
									extRef = fmt.Sprintf("%s/databases/%s", strings.TrimSuffix(otherExt, "/"), databaseID)
								} else {
									projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
									projectID = strings.TrimPrefix(projectID, "projects/")
									if projectID == "" {
										otherAnn := other.GetAnnotations()
										if otherAnn != nil {
											projectID = otherAnn["cnrm.cloud.google.com/project-id"]
										}
									}
									if projectID == "" {
										projectID = annotations["cnrm.cloud.google.com/project-id"]
									}
									if projectID == "" {
										projectID = "mock-project"
									}
									catalogID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
									if catalogID == "" {
										catalogID = other.GetName()
									}
									extRef = fmt.Sprintf("projects/%s/catalogs/%s/databases/%s", projectID, catalogID, databaseID)
								}
								break
							}
						}
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for BigLakeHiveDatabase %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for FTPServer to simulate a reconciled server in static unit tests.
			if u.GetKind() == "FTPServer" && u.GroupVersionKind().Group == "ftp.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				serverID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if serverID == "" {
					serverID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/servers/%s", projectID, location, serverID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for FTPServer %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for NetAppStoragePool to simulate a reconciled storage pool in static unit tests.
			if u.GetKind() == "NetAppStoragePool" && u.GroupVersionKind().Group == "netapp.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					poolID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if poolID == "" {
						poolID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/storagePools/%s", projectID, location, poolID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for NetAppStoragePool %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for NetAppVolume to simulate a reconciled volume in static unit tests.
			if u.GetKind() == "NetAppVolume" && u.GroupVersionKind().Group == "netapp.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					volumeID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if volumeID == "" {
						volumeID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/volumes/%s", projectID, location, volumeID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for NetAppVolume %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for NetAppBackupVault to simulate a reconciled backup vault in static unit tests.
			if u.GetKind() == "NetAppBackupVault" && u.GroupVersionKind().Group == "netapp.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					vaultID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if vaultID == "" {
						vaultID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/backupVaults/%s", projectID, location, vaultID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for NetAppBackupVault %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for DatabaseMigrationConversionWorkspace to simulate a reconciled workspace in static unit tests.
			if u.GetKind() == "DatabaseMigrationConversionWorkspace" && u.GroupVersionKind().Group == "datamigration.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				workspaceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if workspaceID == "" {
					workspaceID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/conversionWorkspaces/%s", projectID, location, workspaceID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for DatabaseMigrationConversionWorkspace %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for LustreInstance to simulate a reconciled instance in static unit tests.
			if u.GetKind() == "LustreInstance" && u.GroupVersionKind().Group == "lustre.cnrm.cloud.google.com" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = annotations["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				instanceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if instanceID == "" {
					instanceID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/instances/%s", projectID, location, instanceID)
				if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
					t.Fatalf("failed to inject status.externalRef for LustreInstance %s: %v", u.GetName(), err)
				}
			}

			// Inject status.externalRef for RetailCatalog to simulate a reconciled catalog in static unit tests.
			if u.GetKind() == "RetailCatalog" && u.GroupVersionKind().Group == "retail.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "global"
					}
					catalogID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if catalogID == "" {
						catalogID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/catalogs/%s", projectID, location, catalogID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for RetailCatalog %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for BackupDRBackupVault to simulate a reconciled backup vault in static unit tests.
			if u.GetKind() == "BackupDRBackupVault" && u.GroupVersionKind().Group == "backupdr.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					vaultID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if vaultID == "" {
						vaultID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/backupVaults/%s", projectID, location, vaultID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for BackupDRBackupVault %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for ComputeCrossSiteNetwork to simulate a reconciled cross-site network in static unit tests.
			if u.GetKind() == "ComputeCrossSiteNetwork" && u.GroupVersionKind().Group == "compute.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					networkID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if networkID == "" {
						networkID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/global/crossSiteNetworks/%s", projectID, networkID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for ComputeCrossSiteNetwork %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for BackupDRRestoreVerificationPlan to simulate a reconciled restore verification plan in static unit tests.
			if u.GetKind() == "BackupDRRestoreVerificationPlan" && u.GroupVersionKind().Group == "backupdr.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					planID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if planID == "" {
						planID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/restoreVerificationPlans/%s", projectID, location, planID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for BackupDRRestoreVerificationPlan %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for BackupDRRestoreTemplate to simulate a reconciled restore template in static unit tests.
			if u.GetKind() == "BackupDRRestoreTemplate" && u.GroupVersionKind().Group == "backupdr.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					templateID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if templateID == "" {
						templateID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/restoreTemplates/%s", projectID, location, templateID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for BackupDRRestoreTemplate %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for NetworkConnectivityHub to simulate a reconciled hub in static unit tests.
			if u.GetKind() == "NetworkConnectivityHub" && u.GroupVersionKind().Group == "networkconnectivity.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					hubID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if hubID == "" {
						hubID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/global/hubs/%s", projectID, hubID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for NetworkConnectivityHub %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for RedisCluster to simulate a reconciled cluster in static unit tests.
			if u.GetKind() == "RedisCluster" && u.GroupVersionKind().Group == "redis.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					clusterID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if clusterID == "" {
						clusterID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/clusters/%s", projectID, location, clusterID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for RedisCluster %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for RedisTokenAuthUser to simulate a reconciled user in static unit tests.
			if u.GetKind() == "RedisTokenAuthUser" && u.GroupVersionKind().Group == "redis.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					parentExternal, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external")
					if parentExternal == "" {
						parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name")
						if parentName != "" {
							projectID := annotations["cnrm.cloud.google.com/project-id"]
							if projectID == "" {
								projectID = "mock-project"
							}
							parentExternal = fmt.Sprintf("projects/%s/locations/us-central1/clusters/%s", projectID, parentName)
						}
					}
					userID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if userID == "" {
						userID = u.GetName()
					}
					extRef := fmt.Sprintf("%s/tokenAuthUsers/%s", strings.TrimSuffix(parentExternal, "/"), userID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for RedisTokenAuthUser %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for AppHubApplication to simulate a reconciled application in static unit tests.
			if u.GetKind() == "AppHubApplication" && u.GroupVersionKind().Group == "apphub.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					applicationID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if applicationID == "" {
						applicationID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/applications/%s", projectID, location, applicationID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for AppHubApplication %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for APIHubVersion to simulate a reconciled version in static unit tests.
			if u.GetKind() == "APIHubVersion" && u.GroupVersionKind().Group == "apihub.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					versionID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if versionID == "" {
						versionID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/versions/%s", strings.TrimSuffix(parentExt, "/"), versionID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						projectID := annotations["cnrm.cloud.google.com/project-id"]
						location := "us-central1"
						apiID := parentName
						for _, other := range kccObjs {
							if other.GetKind() == "APIHubAPI" && other.GetName() == parentName {
								if loc, _, _ := unstructured.NestedString(other.Object, "spec", "location"); loc != "" {
									location = loc
								}
								if proj, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external"); proj != "" {
									projectID = strings.TrimPrefix(proj, "projects/")
								} else if otherAnn := other.GetAnnotations(); otherAnn != nil && otherAnn["cnrm.cloud.google.com/project-id"] != "" {
									projectID = otherAnn["cnrm.cloud.google.com/project-id"]
								}
								if resID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID"); resID != "" {
									apiID = resID
								}
								break
							}
						}
						if projectID == "" {
							projectID = "mock-project"
						}
						extRef = fmt.Sprintf("projects/%s/locations/%s/apis/%s/versions/%s", projectID, location, apiID, versionID)
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for APIHubVersion %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for ServiceManagementManagedService to simulate a reconciled managed service in static unit tests.
			if u.GetKind() == "ServiceManagementManagedService" && u.GroupVersionKind().Group == "servicemanagement.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					serviceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if serviceID == "" {
						serviceID = u.GetName()
					}
					extRef := fmt.Sprintf("services/%s", serviceID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for ServiceManagementManagedService %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for MemorystoreTokenAuthUser to simulate a reconciled token auth user in static unit tests.
			if u.GetKind() == "MemorystoreTokenAuthUser" && u.GroupVersionKind().Group == "memorystore.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					userID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if userID == "" {
						userID = u.GetName()
					}
					var extRef string
					if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
						extRef = fmt.Sprintf("%s/tokenAuthUsers/%s", strings.TrimSuffix(parentExt, "/"), userID)
					} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
						projectID := annotations["cnrm.cloud.google.com/project-id"]
						location := "us-central1"
						instanceID := parentName
						for _, other := range kccObjs {
							if other.GetKind() == "MemorystoreInstance" && other.GetName() == parentName {
								if loc, _, _ := unstructured.NestedString(other.Object, "spec", "location"); loc != "" {
									location = loc
								}
								if proj, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external"); proj != "" {
									projectID = strings.TrimPrefix(proj, "projects/")
								}
								if resID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID"); resID != "" {
									instanceID = resID
								}
								break
							}
						}
						if projectID == "" {
							projectID = "mock-project"
						}
						extRef = fmt.Sprintf("projects/%s/locations/%s/instances/%s/tokenAuthUsers/%s", projectID, location, instanceID, userID)
					}
					if extRef != "" {
						if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
							t.Fatalf("failed to inject status.externalRef for MemorystoreTokenAuthUser %s: %v", u.GetName(), err)
						}
					}
				}
			}

			// Inject status.externalRef for MemorystoreAuthToken to simulate a reconciled auth token in static unit tests.
			if u.GetKind() == "MemorystoreAuthToken" && u.GroupVersionKind().Group == "memorystore.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for BigQueryMigrationMigrationWorkflow to simulate a reconciled migration workflow in static unit tests.
			if u.GetKind() == "BigQueryMigrationMigrationWorkflow" && u.GroupVersionKind().Group == "bigquerymigration.cnrm.cloud.google.com" {
				goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
				for _, gPath := range goldens {
					for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
						if gu.GetKind() == u.GetKind() && gu.GetName() == u.GetName() {
							if extRef, ok, _ := unstructured.NestedString(gu.Object, "status", "externalRef"); ok && extRef != "" {
								_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
							}
						}
					}
				}
			}

			// Inject status.externalRef for VMwareEnginePrivateCloud to simulate a reconciled private cloud in static unit tests.
			if u.GetKind() == "VMwareEnginePrivateCloud" && u.GroupVersionKind().Group == "vmwareengine.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-west2-a"
					}
					cloudID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if cloudID == "" {
						cloudID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/privateClouds/%s", projectID, location, cloudID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for VMwareEnginePrivateCloud %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for OracleDatabaseODBNetwork to simulate a reconciled network in static unit tests.
			if u.GetKind() == "OracleDatabaseODBNetwork" && u.GroupVersionKind().Group == "oracledatabase.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
					if location == "" {
						location = "us-central1"
					}
					networkID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if networkID == "" {
						networkID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/locations/%s/odbNetworks/%s", projectID, location, networkID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for OracleDatabaseODBNetwork %s: %v", u.GetName(), err)
					}
				}
			}

			// Inject status.externalRef for SQLInstance to simulate a reconciled instance in static unit tests.
			if u.GetKind() == "SQLInstance" && u.GroupVersionKind().Group == "sql.cnrm.cloud.google.com" {
				if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
					projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
					projectID = strings.TrimPrefix(projectID, "projects/")
					if projectID == "" {
						projectID = annotations["cnrm.cloud.google.com/project-id"]
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					instanceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
					if instanceID == "" {
						instanceID = u.GetName()
					}
					extRef := fmt.Sprintf("projects/%s/instances/%s", projectID, instanceID)
					if err := unstructured.SetNestedField(u.Object, extRef, "status", "externalRef"); err != nil {
						t.Fatalf("failed to inject status.externalRef for SQLInstance %s: %v", u.GetName(), err)
					}
				}
			}

			// If the identity is server-generated, and not specified, inject a spec.resourceID value.
			gk := u.GroupVersionKind().GroupKind()
			if obj, err := kccscheme.NewObject(gk); err == nil {
				if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, obj); err == nil {
					if resource, ok := obj.(identity.Resource); ok {
						tempReader := cais.NewInMemoryReader(scheme, []*unstructured.Unstructured{u})
						if id, err := resource.GetIdentity(ctx, tempReader); err == nil && id != nil {
							if sgId, ok := id.(identity.ServerGeneratedIdentity); ok {
								if !sgId.HasIdentitySpecified() {
									if gk.Kind == "KMSKeyHandle" {
										placeholder := "${keyHandleID}"
										if err := unstructured.SetNestedField(u.Object, placeholder, "spec", "resourceID"); err != nil {
											t.Fatalf("failed to set spec.resourceID for %s: %v", u.GetName(), err)
										}
									} else if gk.Kind == "MonitoringAlertPolicy" {
										placeholder := "alertpolicy-placeholder"
										if err := unstructured.SetNestedField(u.Object, placeholder, "spec", "resourceID"); err != nil {
											t.Fatalf("failed to set spec.resourceID for %s: %v", u.GetName(), err)
										}
									} else if gk.Kind == "AIPlatformOnlineEvaluator" {
										placeholder := "${onlineEvaluatorID}"
										if err := unstructured.SetNestedField(u.Object, placeholder, "spec", "resourceID"); err != nil {
											t.Fatalf("failed to set spec.resourceID for %s: %v", u.GetName(), err)
										}
									}
								}
							}
						}
					}
				}
			}
		}

		reader := cais.NewInMemoryReader(scheme, kccObjs)

		results, err := cais.GetCAISIdentities(ctx, scheme, reader, kccObjs)
		if err != nil {
			t.Fatalf("failed to get CAIS identities for %s: %v", dir, err)
		}

		if len(results) == 0 {
			return nil
		}

		caisYAML, err := yaml.Marshal(results)
		if err != nil {
			t.Fatalf("failed to marshal CAIS identities to YAML for %s: %v", dir, err)
		}

		caisYAMLStr := string(caisYAML)

		// Leverage our refactored placeholder-replacement method
		caisYAMLStr = caistesting.ReplacePlaceholdersInCAIS(caisYAMLStr, dir, createBytes, depBytes)

		identitiesPath := filepath.Join(dir, "_identities.yaml")

		if _, err := os.Stat(identitiesPath); os.IsNotExist(err) && os.Getenv("WRITE_GOLDEN_OUTPUT") == "" {
			return nil
		}

		test.CompareGoldenFile(t, identitiesPath, caisYAMLStr, caistesting.NormalizeDynamicIDs)

		return nil
	})

	if err != nil {
		t.Fatalf("walking basic test fixtures failed: %v", err)
	}
}

// TestFixtureExternalRefEvidence verifies that for every resource fixture with a
// _generated_object_*.golden.yaml recording status.externalRef, the primary
// resource's IdentityV2 accepts the recorded status.externalRef and round-trips cleanly.
func TestFixtureExternalRefEvidence(t *testing.T) {
	ctx := context.Background()
	scheme := cais.NewScheme()
	caistesting.InitializeFakeGCPVariables()

	rootPath := filepath.Join("..", "..", "..", "test", "resourcefixture", "testdata")
	gcpProject := testgcp.GCPProject{ProjectID: "mock-project", ProjectNumber: 1234567890}

	checked := 0
	err := filepath.WalkDir(rootPath, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != "create.yaml" {
			return err
		}
		dir := filepath.Dir(path)
		goldens, _ := filepath.Glob(filepath.Join(dir, "_generated_object_*.golden.yaml"))
		if len(goldens) == 0 {
			return nil
		}
		idV2, kind := resolveFixtureIdentityV2(t, ctx, scheme, dir, gcpProject)
		if idV2 == nil {
			return nil
		}
		for _, extRef := range readGoldenExternalRefs(t, goldens, kind, gcpProject) {
			checked++
			if err := idV2.FromExternal(extRef); err != nil {
				t.Errorf("%s: recorded status.externalRef=%q rejected by %s IdentityV2.FromExternal: %v", dir, extRef, kind, err)
				continue
			}
			wantRel := strings.TrimPrefix(extRef, "//"+idV2.Host()+"/")
			if got := idV2.String(); got != wantRel {
				t.Errorf("%s: IdentityV2.String() after FromExternal(%q) = %q, want %q", dir, extRef, got, wantRel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir failed: %v", err)
	}
	if checked == 0 {
		t.Fatal("expected to verify at least 1 fixture golden status.externalRef, got 0")
	}
	t.Logf("Verified %d fixture golden status.externalRef evidence records against IdentityV2", checked)
}

func resolveFixtureIdentityV2(t *testing.T, ctx context.Context, scheme *runtime.Scheme, dir string, gcpProject testgcp.GCPProject) (identity.IdentityV2, string) {
	t.Helper()
	depObjs := parseFixtureYAML(t, filepath.Join(dir, "dependencies.yaml"), gcpProject)
	createObjs := parseFixtureYAML(t, filepath.Join(dir, "create.yaml"), gcpProject)
	if len(createObjs) == 0 {
		return nil, ""
	}
	primary := createObjs[len(createObjs)-1]
	kccObjs := normalizeFixtureKCCObjects(append(depObjs, createObjs...))

	gk := primary.GroupVersionKind().GroupKind()
	obj, err := kccscheme.NewObject(gk)
	if err != nil {
		return nil, ""
	}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(primary.Object, obj); err != nil {
		return nil, ""
	}
	res, ok := obj.(identity.Resource)
	if !ok {
		return nil, ""
	}
	id, err := res.GetIdentity(ctx, cais.NewInMemoryReader(scheme, kccObjs))
	if err != nil || id == nil {
		return nil, ""
	}
	if sg, ok := id.(identity.ServerGeneratedIdentity); ok && !sg.HasIdentitySpecified() {
		return nil, ""
	}
	idV2, ok := id.(identity.IdentityV2)
	if !ok {
		return nil, ""
	}
	return idV2, gk.Kind
}

func readGoldenExternalRefs(t *testing.T, goldens []string, kind string, gcpProject testgcp.GCPProject) []string {
	t.Helper()
	var refs []string
	for _, gPath := range goldens {
		for _, gu := range parseFixtureYAML(t, gPath, gcpProject) {
			if gu.GetKind() != kind {
				continue
			}
			extRef, found, err := unstructured.NestedString(gu.Object, "status", "externalRef")
			if err == nil && found && extRef != "" && !strings.Contains(extRef, "${") {
				refs = append(refs, extRef)
			}
		}
	}
	return refs
}

func parseFixtureYAML(t *testing.T, path string, gcpProject testgcp.GCPProject) []*unstructured.Unstructured {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	expanded := cleanDoubleQuotes(testcontroller.ReplaceTestVars(t, raw, "puxvndidajatl5i", gcpProject))
	objs, _ := objects.ParseObjectsFromStream(bytes.NewReader(expanded))
	return objs
}

func normalizeFixtureKCCObjects(allObjs []*unstructured.Unstructured) []*unstructured.Unstructured {
	var kccObjs []*unstructured.Unstructured
	for _, u := range allObjs {
		group := u.GroupVersionKind().Group
		if !strings.HasSuffix(group, ".cnrm.cloud.google.com") || group == "core.cnrm.cloud.google.com" {
			continue
		}
		if u.GetNamespace() == "" {
			u.SetNamespace("puxvndidajatl5i")
		}
		ann := u.GetAnnotations()
		if ann == nil {
			ann = make(map[string]string)
		}
		if ann["cnrm.cloud.google.com/project-id"] == "" {
			ann["cnrm.cloud.google.com/project-id"] = "mock-project"
			u.SetAnnotations(ann)
		}
		if u.GetKind() == "Folder" && group == "resourcemanager.cnrm.cloud.google.com" {
			folderRef := "folders/" + u.GetName()
			_ = unstructured.SetNestedField(u.Object, folderRef, "status", "name")
			_ = unstructured.SetNestedField(u.Object, folderRef, "status", "externalRef")
		}
		if u.GetKind() == "FinancialServicesInstance" && group == "financialservices.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			instanceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if instanceID == "" {
				instanceID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/instances/%s", projectID, location, instanceID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "LustreInstance" && group == "lustre.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			instanceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if instanceID == "" {
				instanceID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/instances/%s", projectID, location, instanceID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "CESApp" && group == "ces.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us"
			}
			appID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if appID == "" {
				appID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/apps/%s", projectID, location, appID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "CloudDeployDeliveryPipeline" && group == "clouddeploy.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			pipelineID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if pipelineID == "" {
				pipelineID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/deliveryPipelines/%s", projectID, location, pipelineID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "CloudDeployRelease" && group == "clouddeploy.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				releaseID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if releaseID == "" {
					releaseID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/releases/%s", strings.TrimSuffix(parentExt, "/"), releaseID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					for _, other := range allObjs {
						if other.GetKind() == "CloudDeployDeliveryPipeline" && other.GetName() == parentName {
							if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
								extRef = fmt.Sprintf("%s/releases/%s", strings.TrimSuffix(otherExt, "/"), releaseID)
							} else {
								projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
								projectID = strings.TrimPrefix(projectID, "projects/")
								if projectID == "" {
									otherAnn := other.GetAnnotations()
									if otherAnn != nil {
										projectID = otherAnn["cnrm.cloud.google.com/project-id"]
									}
								}
								if projectID == "" {
									projectID = ann["cnrm.cloud.google.com/project-id"]
								}
								if projectID == "" {
									projectID = "mock-project"
								}
								location, _, _ := unstructured.NestedString(other.Object, "spec", "location")
								if location == "" {
									location = "us-central1"
								}
								pipelineID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
								if pipelineID == "" {
									pipelineID = other.GetName()
								}
								extRef = fmt.Sprintf("projects/%s/locations/%s/deliveryPipelines/%s/releases/%s", projectID, location, pipelineID, releaseID)
							}
							break
						}
					}
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if u.GetKind() == "DesignCenterSpace" && group == "designcenter.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			spaceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if spaceID == "" {
				spaceID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/spaces/%s", projectID, location, spaceID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "DesignCenterCatalog" && group == "designcenter.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				catalogID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if catalogID == "" {
					catalogID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/catalogs/%s", strings.TrimSuffix(parentExt, "/"), catalogID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					for _, other := range allObjs {
						if other.GetKind() == "DesignCenterSpace" && other.GetName() == parentName {
							if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
								extRef = fmt.Sprintf("%s/catalogs/%s", strings.TrimSuffix(otherExt, "/"), catalogID)
							} else {
								projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
								projectID = strings.TrimPrefix(projectID, "projects/")
								if projectID == "" {
									otherAnn := other.GetAnnotations()
									if otherAnn != nil {
										projectID = otherAnn["cnrm.cloud.google.com/project-id"]
									}
								}
								if projectID == "" {
									projectID = ann["cnrm.cloud.google.com/project-id"]
								}
								if projectID == "" {
									projectID = "mock-project"
								}
								location, _, _ := unstructured.NestedString(other.Object, "spec", "location")
								if location == "" {
									location = "us-central1"
								}
								spaceID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
								if spaceID == "" {
									spaceID = other.GetName()
								}
								extRef = fmt.Sprintf("projects/%s/locations/%s/spaces/%s/catalogs/%s", projectID, location, spaceID, catalogID)
							}
							break
						}
					}
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if u.GetKind() == "DesignCenterCatalogTemplate" && group == "designcenter.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				templateID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if templateID == "" {
					templateID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/templates/%s", strings.TrimSuffix(parentExt, "/"), templateID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					for _, other := range allObjs {
						if other.GetKind() == "DesignCenterCatalog" && other.GetName() == parentName {
							if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
								extRef = fmt.Sprintf("%s/templates/%s", strings.TrimSuffix(otherExt, "/"), templateID)
							}
							break
						}
					}
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if u.GetKind() == "DesignCenterApplicationTemplate" && group == "designcenter.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				templateID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if templateID == "" {
					templateID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/applicationTemplates/%s", strings.TrimSuffix(parentExt, "/"), templateID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					for _, other := range allObjs {
						if other.GetKind() == "DesignCenterSpace" && other.GetName() == parentName {
							if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
								extRef = fmt.Sprintf("%s/applicationTemplates/%s", strings.TrimSuffix(otherExt, "/"), templateID)
							} else {
								projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
								projectID = strings.TrimPrefix(projectID, "projects/")
								if projectID == "" {
									otherAnn := other.GetAnnotations()
									if otherAnn != nil {
										projectID = otherAnn["cnrm.cloud.google.com/project-id"]
									}
								}
								if projectID == "" {
									projectID = ann["cnrm.cloud.google.com/project-id"]
								}
								if projectID == "" {
									projectID = "mock-project"
								}
								location, _, _ := unstructured.NestedString(other.Object, "spec", "location")
								if location == "" {
									location = "us-central1"
								}
								spaceID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
								if spaceID == "" {
									spaceID = other.GetName()
								}
								extRef = fmt.Sprintf("projects/%s/locations/%s/spaces/%s/applicationTemplates/%s", projectID, location, spaceID, templateID)
							}
							break
						}
					}
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if u.GetKind() == "DesignCenterComponent" && group == "designcenter.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				componentID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if componentID == "" {
					componentID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/components/%s", strings.TrimSuffix(parentExt, "/"), componentID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					for _, other := range allObjs {
						if other.GetKind() == "DesignCenterApplicationTemplate" && other.GetName() == parentName {
							if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
								extRef = fmt.Sprintf("%s/components/%s", strings.TrimSuffix(otherExt, "/"), componentID)
							}
							break
						}
					}
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if (u.GetKind() == "BigLakeIcebergCatalog" || u.GetKind() == "BigLakeHiveCatalog") && group == "bigquerybiglake.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			catalogID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if catalogID == "" {
				catalogID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/catalogs/%s", projectID, catalogID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "BigLakeHiveDatabase" && group == "bigquerybiglake.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				databaseID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if databaseID == "" {
					databaseID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/databases/%s", strings.TrimSuffix(parentExt, "/"), databaseID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					for _, other := range allObjs {
						if other.GetKind() == "BigLakeHiveCatalog" && other.GetName() == parentName {
							if otherExt, ok, _ := unstructured.NestedString(other.Object, "status", "externalRef"); ok && otherExt != "" {
								extRef = fmt.Sprintf("%s/databases/%s", strings.TrimSuffix(otherExt, "/"), databaseID)
							} else {
								projectID, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external")
								projectID = strings.TrimPrefix(projectID, "projects/")
								if projectID == "" {
									otherAnn := other.GetAnnotations()
									if otherAnn != nil {
										projectID = otherAnn["cnrm.cloud.google.com/project-id"]
									}
								}
								if projectID == "" {
									projectID = ann["cnrm.cloud.google.com/project-id"]
								}
								if projectID == "" {
									projectID = "mock-project"
								}
								catalogID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID")
								if catalogID == "" {
									catalogID = other.GetName()
								}
								extRef = fmt.Sprintf("projects/%s/catalogs/%s/databases/%s", projectID, catalogID, databaseID)
							}
							break
						}
					}
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if u.GetKind() == "MigrationCenterImportJob" && group == "migrationcenter.cnrm.cloud.google.com" {
			projectID := ann["cnrm.cloud.google.com/project-id"]
			if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
				projectID = strings.TrimPrefix(proj, "projects/")
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			importJobID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if importJobID == "" {
				importJobID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/importJobs/%s", projectID, location, importJobID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "FTPServer" && group == "ftp.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			serverID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if serverID == "" {
				serverID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/servers/%s", projectID, location, serverID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "NetAppStoragePool" && group == "netapp.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = ann["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				poolID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if poolID == "" {
					poolID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/storagePools/%s", projectID, location, poolID)
				_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
			}
		}
		if u.GetKind() == "NetAppVolume" && group == "netapp.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = ann["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				volumeID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if volumeID == "" {
					volumeID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/volumes/%s", projectID, location, volumeID)
				_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
			}
		}
		if u.GetKind() == "NetAppBackupVault" && group == "netapp.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
				projectID = strings.TrimPrefix(projectID, "projects/")
				if projectID == "" {
					projectID = ann["cnrm.cloud.google.com/project-id"]
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-central1"
				}
				vaultID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if vaultID == "" {
					vaultID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/backupVaults/%s", projectID, location, vaultID)
				_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
			}
		}
		if u.GetKind() == "DatabaseMigrationConversionWorkspace" && group == "datamigration.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			workspaceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if workspaceID == "" {
				workspaceID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/conversionWorkspaces/%s", projectID, location, workspaceID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "RetailCatalog" && group == "retail.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "global"
			}
			catalogID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if catalogID == "" {
				catalogID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/catalogs/%s", projectID, location, catalogID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "NetworkConnectivityHub" && group == "networkconnectivity.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			hubID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if hubID == "" {
				hubID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/global/hubs/%s", projectID, hubID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "RedisCluster" && group == "redis.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			clusterID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if clusterID == "" {
				clusterID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/clusters/%s", projectID, location, clusterID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "RedisTokenAuthUser" && group == "redis.cnrm.cloud.google.com" {
			parentExternal, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external")
			if parentExternal == "" {
				parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name")
				if parentName != "" {
					projectID := ann["cnrm.cloud.google.com/project-id"]
					if projectID == "" {
						projectID = "mock-project"
					}
					parentExternal = fmt.Sprintf("projects/%s/locations/us-central1/clusters/%s", projectID, parentName)
				}
			}
			userID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if userID == "" {
				userID = u.GetName()
			}
			extRef := fmt.Sprintf("%s/tokenAuthUsers/%s", strings.TrimSuffix(parentExternal, "/"), userID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "AppHubApplication" && group == "apphub.cnrm.cloud.google.com" {
			projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
			projectID = strings.TrimPrefix(projectID, "projects/")
			if projectID == "" {
				projectID = ann["cnrm.cloud.google.com/project-id"]
			}
			if projectID == "" {
				projectID = "mock-project"
			}
			location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
			if location == "" {
				location = "us-central1"
			}
			applicationID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
			if applicationID == "" {
				applicationID = u.GetName()
			}
			extRef := fmt.Sprintf("projects/%s/locations/%s/applications/%s", projectID, location, applicationID)
			_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
		}
		if u.GetKind() == "APIHubVersion" && group == "apihub.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				versionID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if versionID == "" {
					versionID = u.GetName()
				}
				var extRef string
				if parentExt, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "external"); parentExt != "" {
					extRef = fmt.Sprintf("%s/versions/%s", strings.TrimSuffix(parentExt, "/"), versionID)
				} else if parentName, _, _ := unstructured.NestedString(u.Object, "spec", "parentRef", "name"); parentName != "" {
					projectID := ann["cnrm.cloud.google.com/project-id"]
					location := "us-central1"
					apiID := parentName
					for _, other := range allObjs {
						if other.GetKind() == "APIHubAPI" && other.GetName() == parentName {
							if loc, _, _ := unstructured.NestedString(other.Object, "spec", "location"); loc != "" {
								location = loc
							}
							if proj, _, _ := unstructured.NestedString(other.Object, "spec", "projectRef", "external"); proj != "" {
								projectID = strings.TrimPrefix(proj, "projects/")
							} else if otherAnn := other.GetAnnotations(); otherAnn != nil && otherAnn["cnrm.cloud.google.com/project-id"] != "" {
								projectID = otherAnn["cnrm.cloud.google.com/project-id"]
							}
							if resID, _, _ := unstructured.NestedString(other.Object, "spec", "resourceID"); resID != "" {
								apiID = resID
							}
							break
						}
					}
					if projectID == "" {
						projectID = "mock-project"
					}
					extRef = fmt.Sprintf("projects/%s/locations/%s/apis/%s/versions/%s", projectID, location, apiID, versionID)
				}
				if extRef != "" {
					_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
				}
			}
		}
		if u.GetKind() == "AgentRegistrySkill" && group == "agentregistry.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				projectID := ann["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = strings.TrimPrefix(proj, "projects/")
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "global"
				}
				skillID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if skillID == "" {
					skillID = u.GetName()
				}
				prefix := ""
				for _, other := range allObjs {
					if other.GetKind() == "AgentRegistrySkillRevision" {
						if parentName, _, _ := unstructured.NestedString(other.Object, "spec", "parentRef", "name"); parentName == u.GetName() {
							prefix = "private-"
							break
						}
					}
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/skills/%s%s", projectID, location, prefix, skillID)
				_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
			}
		}
		if u.GetKind() == "VMwareEnginePrivateCloud" && group == "vmwareengine.cnrm.cloud.google.com" {
			if extRef, ok, _ := unstructured.NestedString(u.Object, "status", "externalRef"); !ok || extRef == "" {
				projectID := ann["cnrm.cloud.google.com/project-id"]
				if proj, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external"); proj != "" {
					projectID = strings.TrimPrefix(proj, "projects/")
				}
				if projectID == "" {
					projectID = "mock-project"
				}
				location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
				if location == "" {
					location = "us-west2-a"
				}
				cloudID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
				if cloudID == "" {
					cloudID = u.GetName()
				}
				extRef := fmt.Sprintf("projects/%s/locations/%s/privateClouds/%s", projectID, location, cloudID)
				_ = unstructured.SetNestedField(u.Object, extRef, "status", "externalRef")
			}
		}
		kccObjs = append(kccObjs, u)
	}
	return kccObjs
}

// cleanDoubleQuotes removes any duplicate double quotes created when placeholder expansion replaces inside quoted strings
func cleanDoubleQuotes(b []byte) []byte {
	s := string(b)
	s = strings.ReplaceAll(s, `""example-project-01""`, `"example-project-01"`)
	s = strings.ReplaceAll(s, `""example-project-02""`, `"example-project-02"`)
	s = strings.ReplaceAll(s, `""123450001""`, `"123450001"`)
	s = strings.ReplaceAll(s, `""123450002""`, `"123450002"`)
	s = strings.ReplaceAll(s, `""123451001""`, `"123451001"`)
	s = strings.ReplaceAll(s, `""123451002""`, `"123451002"`)
	s = strings.ReplaceAll(s, `""123456-777777-000001""`, `"123456-777777-000001"`)
	s = strings.ReplaceAll(s, `""123456-777777-000002""`, `"123456-777777-000002"`)
	s = strings.ReplaceAll(s, `""123456-777777-000003""`, `"123456-777777-000003"`)
	s = strings.ReplaceAll(s, `""mock-project""`, `"mock-project"`)
	return []byte(s)
}

func TestRun_AccurateCAIMappingAndCLIOptions(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	manifest := `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: my-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
---
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: Service
metadata:
  name: secretmanager.googleapis.com
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
---
apiVersion: monitoring.cnrm.cloud.google.com/v1beta1
kind: MonitoringDashboard
metadata:
  name: my-dashboard
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  displayName: My Dashboard
---
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogMetric
metadata:
  name: my-metric
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  filter: "severity>=ERROR"
---
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: my-sink
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  destination:
    storageBucketRef:
      external: my-bucket
---
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: folder-sink
  namespace: default
spec:
  folderRef:
    external: "123451001"
  destination:
    storageBucketRef:
      external: my-bucket
---
apiVersion: pubsub.cnrm.cloud.google.com/v1beta1
kind: PubSubSchema
metadata:
  name: my-schema
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  type: AVRO
---
apiVersion: bigtable.cnrm.cloud.google.com/v1beta1
kind: BigtableGCPolicy
metadata:
  name: my-gc-policy
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  columnFamily: cf1
---
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogExclusion
metadata:
  name: my-exclusion
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec:
  filter: "severity=DEBUG"
---
apiVersion: serviceusage.cnrm.cloud.google.com/v1beta1
kind: ServiceIdentity
metadata:
  name: secretmanager.googleapis.com
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
---
apiVersion: privilegedaccessmanager.cnrm.cloud.google.com/v1beta1
kind: PrivilegedAccessManagerEntitlement
metadata:
  name: my-entitlement
  namespace: default
spec:
  projectRef:
    external: my-project
  location: global
`
	manifestFile := filepath.Join(tempDir, "manifests.yaml")
	if err := os.WriteFile(manifestFile, []byte(manifest), 0644); err != nil {
		t.Fatalf("failed to write manifest file: %v", err)
	}

	t.Run("file with --project-number and json format", func(t *testing.T) {
		var out bytes.Buffer
		opts := Options{
			File:           manifestFile,
			Format:         "json",
			ProjectNumbers: []string{"my-project=123456789012"},
		}
		if err := Run(ctx, &out, opts); err != nil {
			t.Fatalf("Run failed: %v", err)
		}

		var got []cais.CAISIdentityResult
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("failed to unmarshal JSON output: %v\noutput:\n%s", err, out.String())
		}
		if len(got) != 11 {
			t.Fatalf("expected 11 results, got %d", len(got))
		}

		expected := []struct {
			kind    string
			name    string
			caisURL string
			wantErr string
		}{
			{"StorageBucket", "my-bucket", "//storage.googleapis.com/my-bucket", ""},
			{"Service", "secretmanager.googleapis.com", "//serviceusage.googleapis.com/projects/123456789012/services/secretmanager.googleapis.com", ""},
			{"MonitoringDashboard", "my-dashboard", "//monitoring.googleapis.com/projects/123456789012/dashboards/my-dashboard", ""},
			{"LoggingLogMetric", "my-metric", "//logging.googleapis.com/projects/123456789012/metrics/my-metric", ""},
			{"LoggingLogSink", "my-sink", "//logging.googleapis.com/projects/123456789012/sinks/my-sink", ""},
			{"LoggingLogSink", "folder-sink", "//logging.googleapis.com/folders/123451001/sinks/folder-sink", ""},
			{"PubSubSchema", "my-schema", "unknown", "@<revision>"},
			{"BigtableGCPolicy", "my-gc-policy", "unknown", "BigtableGCPolicy has no Cloud Asset Inventory asset type"},
			{"LoggingLogExclusion", "my-exclusion", "unknown", "LoggingLogExclusion has no Cloud Asset Inventory asset type"},
			{"ServiceIdentity", "secretmanager.googleapis.com", "unknown", "ServiceIdentity has no Cloud Asset Inventory asset type"},
			{"PrivilegedAccessManagerEntitlement", "my-entitlement", "//privilegedaccessmanager.googleapis.com/projects/my-project/locations/global/entitlements/my-entitlement", ""},
		}

		for i, want := range expected {
			r := got[i]
			if r.Kind != want.kind || r.Name != want.name {
				t.Errorf("result[%d] got (%s/%s), want (%s/%s)", i, r.Kind, r.Name, want.kind, want.name)
			}
			if r.CAISURL != want.caisURL {
				t.Errorf("result[%d] (%s/%s) CAISURL = %q, want %q (error=%q)", i, r.Kind, r.Name, r.CAISURL, want.caisURL, r.Error)
			}
			if want.wantErr == "" && r.Error != "" {
				t.Errorf("result[%d] (%s/%s) unexpected error: %q", i, r.Kind, r.Name, r.Error)
			}
			if want.wantErr != "" && !strings.Contains(r.Error, want.wantErr) {
				t.Errorf("result[%d] (%s/%s) error = %q, want substring %q", i, r.Kind, r.Name, r.Error, want.wantErr)
			}
		}
	})

	t.Run("stdin mode with yaml, yml, and text formats", func(t *testing.T) {
		bucketYAML := `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: stdin-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-project
spec: {}
`
		for _, format := range []string{"yaml", "yml", "text"} {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatalf("os.Pipe failed: %v", err)
			}
			origStdin := os.Stdin
			os.Stdin = r
			_, writeErr := w.WriteString(bucketYAML)
			closeErr := w.Close()
			if writeErr != nil || closeErr != nil {
				os.Stdin = origStdin
				_ = r.Close()
				t.Fatalf("writing stdin pipe failed: write=%v close=%v", writeErr, closeErr)
			}

			var out bytes.Buffer
			runErr := Run(ctx, &out, Options{Stdin: true, Format: format})
			os.Stdin = origStdin
			_ = r.Close()

			if runErr != nil {
				t.Fatalf("Run(--stdin --format %s) failed: %v", format, runErr)
			}
			if !strings.Contains(out.String(), "//storage.googleapis.com/stdin-bucket") {
				t.Errorf("format %s output missing expected CAI URL:\n%s", format, out.String())
			}
		}
	})

	t.Run("invalid format, missing file, and invalid --project-number fail fast", func(t *testing.T) {
		var out bytes.Buffer
		missingFile := filepath.Join(tempDir, "does-not-exist.yaml")

		// Invalid --format must fail fast BEFORE file I/O and --resolve-gcp client initialization.
		if err := Run(ctx, &out, Options{File: missingFile, Format: "xml", ResolveGCP: true}); err == nil {
			t.Errorf("expected error for invalid --format xml, got nil")
		} else if want := `unsupported format "xml", expected one of: yaml, json, text`; err.Error() != want {
			t.Errorf("invalid --format error = %q, want %q", err.Error(), want)
		}

		// Invalid --format must fail fast BEFORE parsing malformed YAML and preserve raw casing in error.
		badYAMLFile := filepath.Join(tempDir, "bad.yaml")
		if err := os.WriteFile(badYAMLFile, []byte(":\n  - [unclosed"), 0644); err != nil {
			t.Fatalf("failed to write bad yaml file: %v", err)
		}
		if err := Run(ctx, &out, Options{File: badYAMLFile, Format: "CSV"}); err == nil {
			t.Errorf("expected error for invalid --format CSV, got nil")
		} else if want := `unsupported format "CSV", expected one of: yaml, json, text`; err.Error() != want {
			t.Errorf("invalid --format CSV error = %q, want %q", err.Error(), want)
		}

		// Empty --format must fail fast BEFORE Live Cluster Mode kubecli.NewClient.
		if err := Run(ctx, &out, Options{Format: ""}); err == nil {
			t.Errorf("expected error for empty --format, got nil")
		} else if want := `unsupported format "", expected one of: yaml, json, text`; err.Error() != want {
			t.Errorf("empty --format error = %q, want %q", err.Error(), want)
		}

		// Case-insensitive valid formats succeed through Run().
		for _, format := range []string{"JSON", "YAML", "YML", "TEXT"} {
			out.Reset()
			err := Run(ctx, &out, Options{
				File:           manifestFile,
				Format:         format,
				ProjectNumbers: []string{"my-project=123456789012"},
			})
			if err != nil {
				t.Errorf("Run(--format %s) unexpected error: %v", format, err)
			}
			if !strings.Contains(out.String(), "//storage.googleapis.com/my-bucket") {
				t.Errorf("Run(--format %s) missing expected StorageBucket URL:\n%s", format, out.String())
			}
		}

		// Missing file returns error when format and flags are valid.
		if err := Run(ctx, &out, Options{File: missingFile, Format: "json"}); err == nil {
			t.Errorf("expected error for missing file, got nil")
		}

		// Invalid --project-number entries (including whitespace keys) fail fast BEFORE file I/O.
		for _, badMapping := range []string{
			"badformat",
			"my-project=notanumber",
			"my-project=012345",
			"=123456789012",
			"projects/ my-project=123456789012",
			"my project=123456789012",
			"my\tproject=123456789012",
		} {
			err := Run(ctx, &out, Options{
				File:           missingFile,
				Format:         "json",
				ProjectNumbers: []string{badMapping},
			})
			if err == nil {
				t.Errorf("expected error for invalid --project-number %q, got nil", badMapping)
			} else if !strings.Contains(err.Error(), "invalid --project-number") || strings.Contains(err.Error(), "failed to open file") {
				t.Errorf("invalid --project-number %q error = %q, want fail-fast 'invalid --project-number' error before file I/O", badMapping, err.Error())
			}
		}

		// Conflicting duplicate --project-number entries fail fast BEFORE file I/O.
		conflictCases := [][]string{
			{"my-project=111111111111", "my-project=222222222222"},
			{"my-project=111111111111", "projects/my-project=222222222222"},
		}
		for _, entries := range conflictCases {
			err := Run(ctx, &out, Options{
				File:           missingFile,
				Format:         "json",
				ProjectNumbers: entries,
			})
			if err == nil {
				t.Errorf("expected conflict error for --project-number %v, got nil", entries)
			} else if !strings.Contains(err.Error(), "conflicting") || !strings.Contains(err.Error(), "my-project") || strings.Contains(err.Error(), "failed to open file") {
				t.Errorf("conflicting --project-number %v error = %q, want fail-fast conflict error before file I/O", entries, err.Error())
			}
		}

		// Identical duplicate --project-number entries are idempotent and succeed.
		out.Reset()
		if err := Run(ctx, &out, Options{
			File:           manifestFile,
			Format:         "json",
			ProjectNumbers: []string{"my-project=123456789012", "projects/my-project=123456789012"},
		}); err != nil {
			t.Errorf("expected identical duplicate --project-number entries to succeed, got %v", err)
		}
	})
}

func TestRun_MatchKindPreservesUnfilteredProjectHarvest(t *testing.T) {
	ctx := context.Background()
	tempDir := t.TempDir()

	projectYAML := `
apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: my-project-cr
  namespace: default
spec:
  name: My GCP Project
  resourceID: my-gcp-project
status:
  number: "123456789012"
`
	sinkYAML := `
apiVersion: logging.cnrm.cloud.google.com/v1beta1
kind: LoggingLogSink
metadata:
  name: my-sink
  namespace: default
spec:
  projectRef:
    name: my-project-cr
  destination:
    storageBucketRef:
      external: my-bucket
`
	bucketYAML := `
apiVersion: storage.cnrm.cloud.google.com/v1beta1
kind: StorageBucket
metadata:
  name: my-bucket
  namespace: default
  annotations:
    cnrm.cloud.google.com/project-id: my-gcp-project
spec: {}
`
	if err := os.WriteFile(filepath.Join(tempDir, "01-project.yaml"), []byte(projectYAML), 0644); err != nil {
		t.Fatalf("failed to write project manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "02-sink.yaml"), []byte(sinkYAML), 0644); err != nil {
		t.Fatalf("failed to write sink manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "03-bucket.yaml"), []byte(bucketYAML), 0644); err != nil {
		t.Fatalf("failed to write bucket manifest: %v", err)
	}

	var out bytes.Buffer
	opts := Options{
		Directory: tempDir,
		MatchKind: "LoggingLogSink",
		Format:    "json",
	}
	if err := Run(ctx, &out, opts); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	var got []cais.CAISIdentityResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("failed to unmarshal JSON output: %v\noutput:\n%s", err, out.String())
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 filtered result, got %d: %+v", len(got), got)
	}
	wantURL := "//logging.googleapis.com/projects/123456789012/sinks/my-sink"
	if got[0].Kind != "LoggingLogSink" || got[0].CAISURL != wantURL || got[0].Error != "" {
		t.Errorf("got %+v, want Kind=LoggingLogSink CAISURL=%q Error=\"\"", got[0], wantURL)
	}
}
