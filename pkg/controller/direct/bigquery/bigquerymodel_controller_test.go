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

package bigquery

import (
	"reflect"
	"slices"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"google.golang.org/api/bigquery/v2"
)

func TestComputeModelPatch_EncryptionConfiguration(t *testing.T) {
	const (
		key1 = "projects/p1/locations/us/keyRings/r1/cryptoKeys/k1"
		key2 = "projects/p1/locations/us/keyRings/r1/cryptoKeys/k2"
	)

	tests := []struct {
		name       string
		actual     *bigquery.Model
		desired    *bigquery.Model
		wantDiff   bool
		wantPatch  *bigquery.Model
		wantReport bool
	}{
		{
			name: "acquired CMEK model with nil desired encryption does not trigger diff",
			actual: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			desired:   &bigquery.Model{},
			wantDiff:  false,
			wantPatch: &bigquery.Model{},
		},
		{
			name: "acquired CMEK model with empty desired kmsKeyName does not trigger diff",
			actual: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			desired: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: "",
				},
			},
			wantDiff:  false,
			wantPatch: &bigquery.Model{},
		},
		{
			name: "CMEK key rotation triggers diff and sets patchBody",
			actual: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			desired: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key2,
				},
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key2,
				},
			},
			wantReport: true,
		},
		{
			name:   "CMEK key addition triggers diff and sets patchBody",
			actual: &bigquery.Model{},
			desired: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			wantReport: true,
		},
		{
			name: "matching CMEK key does not trigger diff",
			actual: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			desired: &bigquery.Model{
				EncryptionConfiguration: &bigquery.EncryptionConfiguration{
					KmsKeyName: key1,
				},
			},
			wantDiff:  false,
			wantPatch: &bigquery.Model{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			report := &structuredreporting.Diff{}
			gotDiff, gotPatch := computeModelPatch(tc.actual, tc.desired, report)

			if gotDiff != tc.wantDiff {
				t.Fatalf("computeModelPatch() gotDiff = %v, want %v", gotDiff, tc.wantDiff)
			}
			if !reflect.DeepEqual(gotPatch, tc.wantPatch) {
				t.Errorf("computeModelPatch() gotPatch = %+v, want %+v", gotPatch, tc.wantPatch)
			}
			if tc.wantReport && len(report.Fields) == 0 {
				t.Errorf("expected report fields, got none")
			}
			if !tc.wantReport && len(report.Fields) > 0 {
				t.Errorf("expected no report fields, got %v", report.Fields)
			}
		})
	}
}

func TestComputeModelPatch_Fields(t *testing.T) {
	tests := []struct {
		name      string
		actual    *bigquery.Model
		desired   *bigquery.Model
		wantDiff  bool
		wantPatch *bigquery.Model
	}{
		{
			name: "update description",
			actual: &bigquery.Model{
				Description: "old desc",
			},
			desired: &bigquery.Model{
				Description: "new desc",
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				Description: "new desc",
			},
		},
		{
			name: "clear description sets NullFields",
			actual: &bigquery.Model{
				Description: "old desc",
			},
			desired: &bigquery.Model{
				Description: "",
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				Description: "",
				NullFields:  []string{"Description"},
			},
		},
		{
			name: "update friendlyName",
			actual: &bigquery.Model{
				FriendlyName: "old name",
			},
			desired: &bigquery.Model{
				FriendlyName: "new name",
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				FriendlyName: "new name",
			},
		},
		{
			name: "clear friendlyName sets NullFields",
			actual: &bigquery.Model{
				FriendlyName: "old name",
			},
			desired: &bigquery.Model{
				FriendlyName: "",
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				FriendlyName: "",
				NullFields:   []string{"FriendlyName"},
			},
		},
		{
			name: "update labels",
			actual: &bigquery.Model{
				Labels: map[string]string{"env": "test"},
			},
			desired: &bigquery.Model{
				Labels: map[string]string{"env": "prod"},
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				Labels: map[string]string{"env": "prod"},
			},
		},
		{
			name: "clear labels sets ForceSendFields",
			actual: &bigquery.Model{
				Labels: map[string]string{"env": "test"},
			},
			desired: &bigquery.Model{
				Labels: nil,
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				Labels:          nil,
				ForceSendFields: []string{"Labels"},
			},
		},
		{
			name: "update expirationTime",
			actual: &bigquery.Model{
				ExpirationTime: 1000,
			},
			desired: &bigquery.Model{
				ExpirationTime: 2000,
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				ExpirationTime: 2000,
			},
		},
		{
			name: "clear expirationTime sets NullFields",
			actual: &bigquery.Model{
				ExpirationTime: 1000,
			},
			desired: &bigquery.Model{
				ExpirationTime: 0,
			},
			wantDiff: true,
			wantPatch: &bigquery.Model{
				ExpirationTime: 0,
				NullFields:     []string{"ExpirationTime"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotDiff, gotPatch := computeModelPatch(tc.actual, tc.desired, nil)
			if gotDiff != tc.wantDiff {
				t.Fatalf("computeModelPatch() gotDiff = %v, want %v", gotDiff, tc.wantDiff)
			}
			if gotPatch.Description != tc.wantPatch.Description {
				t.Errorf("Description = %q, want %q", gotPatch.Description, tc.wantPatch.Description)
			}
			if gotPatch.FriendlyName != tc.wantPatch.FriendlyName {
				t.Errorf("FriendlyName = %q, want %q", gotPatch.FriendlyName, tc.wantPatch.FriendlyName)
			}
			if !reflect.DeepEqual(gotPatch.Labels, tc.wantPatch.Labels) {
				t.Errorf("Labels = %v, want %v", gotPatch.Labels, tc.wantPatch.Labels)
			}
			if gotPatch.ExpirationTime != tc.wantPatch.ExpirationTime {
				t.Errorf("ExpirationTime = %d, want %d", gotPatch.ExpirationTime, tc.wantPatch.ExpirationTime)
			}
			for _, nf := range tc.wantPatch.NullFields {
				if !slices.Contains(gotPatch.NullFields, nf) {
					t.Errorf("expected NullFields to contain %q, got %v", nf, gotPatch.NullFields)
				}
			}
			for _, ff := range tc.wantPatch.ForceSendFields {
				if !slices.Contains(gotPatch.ForceSendFields, ff) {
					t.Errorf("expected ForceSendFields to contain %q, got %v", ff, gotPatch.ForceSendFields)
				}
			}
		})
	}
}
