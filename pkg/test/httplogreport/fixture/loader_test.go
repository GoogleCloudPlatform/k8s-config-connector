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

package fixture

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndDiscoverDirs(t *testing.T) {
	tests := []struct {
		name             string
		files            map[string]string
		wantLoadErr      bool
		wantDiscovered   int
		wantPrimaryKind  string
		wantPrimaryResID string
		wantHasUpdate    bool
		wantDepCount     int
		wantNonDeletable bool
	}{
		{
			name: "single fixture with create.yaml, update.yaml, dependencies.yaml, and golden file",
			files: map[string]string{
				"create.yaml": `apiVersion: widgets.cnrm.cloud.google.com/v1alpha1
kind: ExampleWidget
metadata:
  name: widget-${uniqueId}
spec:
  resourceID: custom-id-${uniqueId}
  description: initial
`,
				"update.yaml": `apiVersion: widgets.cnrm.cloud.google.com/v1alpha1
kind: ExampleWidget
metadata:
  name: widget-${uniqueId}
  annotations:
    cnrm.cloud.google.com/deletion-policy: abandon
spec:
  resourceID: custom-id-${uniqueId}
  description: updated
`,
				"dependencies.yaml": `apiVersion: resourcemanager.cnrm.cloud.google.com/v1beta1
kind: Project
metadata:
  name: dep-project
`,
				"_http.log": "# Phase: CREATE\nGET https://example.googleapis.com/v1/w\n\n200 OK\n",
			},
			wantLoadErr:      false,
			wantDiscovered:   1,
			wantPrimaryKind:  "ExampleWidget",
			wantPrimaryResID: "custom-id-${uniqueId}",
			wantHasUpdate:    true,
			wantDepCount:     1,
			wantNonDeletable: true,
		},
		{
			name: "fixture with only create.yaml",
			files: map[string]string{
				"create.yaml": `apiVersion: widgets.cnrm.cloud.google.com/v1alpha1
kind: ExampleWidget
metadata:
  name: widget-only
spec:
  description: initial
`,
				"_http.log": "# Phase: CREATE\nGET https://example.googleapis.com/v1/w\n\n200 OK\n",
			},
			wantLoadErr:      false,
			wantDiscovered:   1,
			wantPrimaryKind:  "ExampleWidget",
			wantPrimaryResID: "",
			wantHasUpdate:    false,
			wantDepCount:     0,
			wantNonDeletable: false,
		},
		{
			name:           "invalid or missing fixture error",
			files:          map[string]string{},
			wantLoadErr:    true,
			wantDiscovered: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			root := t.TempDir()
			fixDir := filepath.Join(root, "widgets", "v1alpha1", "examplewidget", "widget-case")
			if err := os.MkdirAll(fixDir, 0755); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			for fname, content := range tc.files {
				if err := os.WriteFile(filepath.Join(fixDir, fname), []byte(content), 0644); err != nil {
					t.Fatalf("WriteFile(%s): %v", fname, err)
				}
			}

			// Act
			dirs, discoverErr := DiscoverDirs(root)
			data, loadErr := Load(fixDir)

			// Assert
			if discoverErr != nil {
				t.Fatalf("DiscoverDirs() returned unexpected error: %v", discoverErr)
			}
			if len(dirs) != tc.wantDiscovered {
				t.Errorf("len(DiscoverDirs()) = %d, want %d (%v)", len(dirs), tc.wantDiscovered, dirs)
			}
			if (loadErr != nil) != tc.wantLoadErr {
				t.Fatalf("Load() error = %v, wantLoadErr %v", loadErr, tc.wantLoadErr)
			}
			if tc.wantLoadErr {
				return
			}
			if data.PrimaryCreate == nil || data.PrimaryCreate.Kind != tc.wantPrimaryKind || data.PrimaryCreate.ResourceID != tc.wantPrimaryResID {
				t.Errorf("PrimaryCreate = %+v, want Kind=%q ResourceID=%q", data.PrimaryCreate, tc.wantPrimaryKind, tc.wantPrimaryResID)
			}
			if (data.PrimaryUpdate != nil) != tc.wantHasUpdate {
				t.Errorf("PrimaryUpdate != nil is %v, want %v", data.PrimaryUpdate != nil, tc.wantHasUpdate)
			}
			if len(data.Dependencies) != tc.wantDepCount {
				t.Errorf("len(Dependencies) = %d, want %d", len(data.Dependencies), tc.wantDepCount)
			}
			if data.IsNonDeletable() != tc.wantNonDeletable {
				t.Errorf("IsNonDeletable() = %v, want %v", data.IsNonDeletable(), tc.wantNonDeletable)
			}
		})
	}
}

func TestData_IsNonDeletable(t *testing.T) {
	tests := []struct {
		kind string
		want bool
	}{
		{kind: "APIHubStyleGuide", want: true},
		{kind: "AdvisoryNotificationsSetting", want: true},
		{kind: "AgentRegistrySkillEncryptionSpec", want: true},
		{kind: "AIPlatformMetadataSchema", want: true},
		{kind: "AIPlatformRAGEngineConfig", want: true},
		{kind: "APIQuotaPreference", want: true},
		{kind: "APIQuotaAdjusterSettings", want: true},
		{kind: "AppHubBoundary", want: true},
		{kind: "ArtifactRegistryProjectSettings", want: true},
		{kind: "ArtifactRegistryVPCSCConfig", want: true},
		{kind: "AuditManagerAuditSchedule", want: true},
		{kind: "BackupDRDataSource", want: true},
		{kind: "BigQueryReservationBIReservation", want: true},
		{kind: "CCInsightsEncryptionSpec", want: true},
		{kind: "CCInsightsSetting", want: true},
		{kind: "ComputeGlobalFrontendSetting", want: true},
		{kind: "ComputePreviewFeature", want: true},
		{kind: "ComputeSnapshotSetting", want: true},
		{kind: "DataformConfig", want: true},
		{kind: "DataLineageConfig", want: true},
		{kind: "DataprocNodeGroup", want: true},
		{kind: "DialogflowCXGenerativeSetting", want: true},
		{kind: "DiscoveryEngineACLConfig", want: true},
		{kind: "DiscoveryEngineUserStore", want: true},
		{kind: "DiscoveryEngineWidgetConfig", want: true},
		{kind: "FirestoreField", want: true},
		{kind: "IAPSettings", want: true},
		{kind: "LiveStreamPool", want: true},
		{kind: "MigrationCenterSetting", want: true},
		{kind: "ReCAPTCHAEnterprisePolicy", want: true},
		{kind: "RetailCatalog", want: true},
		{kind: "StorageControlFolderIntelligenceConfig", want: true},
		{kind: "StorageIntelligenceConfig", want: true},
		{kind: "SpeechConfig", want: true},
		{kind: "LoggingCMEKSetting", want: true},
		{kind: "LoggingSetting", want: true},
		{kind: "NetworkConnectivityGroup", want: true},
		{kind: "TasksCMEKConfig", want: true},
		{kind: "ObservabilitySetting", want: true},
		{kind: "SecurityCenterManagementSecurityCenterService", want: true},
		{kind: "ServiceManagementRollout", want: true},
		{kind: "APIKeysKey", want: false},
		{kind: "PrivateCACertificateAuthority", want: false},
		{kind: "SecretManagerSecretVersion", want: false},
		{kind: "ServiceNetworkingConnection", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.kind, func(t *testing.T) {
			d := &Data{PrimaryCreate: &KRMResource{Kind: tc.kind}}
			if got := d.IsNonDeletable(); got != tc.want {
				t.Errorf("IsNonDeletable() for %q = %v, want %v", tc.kind, got, tc.want)
			}
		})
	}
}

func TestIsNonDeletable_AppEngineFirewallRuleDefaultPriority(t *testing.T) {
	// Arrange
	fixDir := t.TempDir()
	createYAML := `apiVersion: appengine.cnrm.cloud.google.com/v1alpha1
kind: AppEngineFirewallRule
metadata:
  name: appenginefirewallruledefault-${uniqueId}
spec:
  project: ${projectId}
  resourceID: "2147483647"
  action: DENY
  sourceRange: "*"
`
	if err := os.WriteFile(filepath.Join(fixDir, "create.yaml"), []byte(createYAML), 0644); err != nil {
		t.Fatalf("WriteFile(create.yaml): %v", err)
	}
	if err := os.WriteFile(filepath.Join(fixDir, "_http.log"), []byte("# Phase: CREATE\n"), 0644); err != nil {
		t.Fatalf("WriteFile(_http.log): %v", err)
	}
	data, err := Load(fixDir)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	// Act
	got := data.IsNonDeletable()

	// Assert
	if !got {
		t.Errorf("IsNonDeletable() = false, want true for default AppEngineFirewallRule (2147483647)")
	}
}

func TestIsNonDeletable_AppEngineFirewallRuleCustomPriority(t *testing.T) {
	// Arrange
	fixDir := t.TempDir()
	createYAML := `apiVersion: appengine.cnrm.cloud.google.com/v1alpha1
kind: AppEngineFirewallRule
metadata:
  name: "200"
spec:
  project: ${projectId}
  action: ALLOW
  sourceRange: 192.0.2.0/24
`
	if err := os.WriteFile(filepath.Join(fixDir, "create.yaml"), []byte(createYAML), 0644); err != nil {
		t.Fatalf("WriteFile(create.yaml): %v", err)
	}
	if err := os.WriteFile(filepath.Join(fixDir, "_http.log"), []byte("# Phase: CREATE\n"), 0644); err != nil {
		t.Fatalf("WriteFile(_http.log): %v", err)
	}
	data, err := Load(fixDir)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	// Act
	got := data.IsNonDeletable()

	// Assert
	if got {
		t.Errorf("IsNonDeletable() = true, want false for custom AppEngineFirewallRule (200)")
	}
}
