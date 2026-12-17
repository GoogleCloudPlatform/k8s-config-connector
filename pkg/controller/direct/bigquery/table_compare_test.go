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
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	bigquery "google.golang.org/api/bigquery/v2"
)

func TestPolicyTagsEqual(t *testing.T) {
	tests := []struct {
		name string
		a    *bigquery.TableFieldSchemaPolicyTags
		b    *bigquery.TableFieldSchemaPolicyTags
		want bool
	}{
		{
			name: "both nil",
			a:    nil,
			b:    nil,
			want: true,
		},
		{
			name: "one nil, one empty",
			a:    nil,
			b:    &bigquery.TableFieldSchemaPolicyTags{},
			want: true, // This is what we want to fix
		},
		{
			name: "one empty, one nil",
			a:    &bigquery.TableFieldSchemaPolicyTags{},
			b:    nil,
			want: true, // This is what we want to fix
		},
		{
			name: "both empty",
			a:    &bigquery.TableFieldSchemaPolicyTags{},
			b:    &bigquery.TableFieldSchemaPolicyTags{},
			want: true,
		},
		{
			name: "one with nil names, one with empty names",
			a:    &bigquery.TableFieldSchemaPolicyTags{Names: nil},
			b:    &bigquery.TableFieldSchemaPolicyTags{Names: []string{}},
			want: true,
		},
		{
			name: "one with names, one nil",
			a:    &bigquery.TableFieldSchemaPolicyTags{Names: []string{"tag1"}},
			b:    nil,
			want: false,
		},
		{
			name: "both with same names",
			a:    &bigquery.TableFieldSchemaPolicyTags{Names: []string{"tag1", "tag2"}},
			b:    &bigquery.TableFieldSchemaPolicyTags{Names: []string{"tag2", "tag1"}},
			want: true,
		},
		{
			name: "different names",
			a:    &bigquery.TableFieldSchemaPolicyTags{Names: []string{"tag1"}},
			b:    &bigquery.TableFieldSchemaPolicyTags{Names: []string{"tag2"}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policyTagsEqual(tt.a, tt.b); got != tt.want {
				t.Errorf("policyTagsEqual() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExternalDataConfigurationEqual_DecimalTargetTypes(t *testing.T) {
	tests := []struct {
		name    string
		actual  *bigquery.ExternalDataConfiguration
		desired *bigquery.ExternalDataConfiguration
		want    bool
	}{
		{
			name:    "both nil",
			actual:  nil,
			desired: nil,
			want:    true,
		},
		{
			name:    "one nil, one non-nil",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"NUMERIC"}},
			desired: nil,
			want:    false,
		},
		{
			name:    "both with nil DecimalTargetTypes",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: nil},
			desired: &bigquery.ExternalDataConfiguration{DecimalTargetTypes: nil},
			want:    true,
		},
		{
			name:    "nil vs empty DecimalTargetTypes",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: nil},
			desired: &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{}},
			want:    false,
		},
		{
			name:    "both empty DecimalTargetTypes",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{}},
			desired: &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{}},
			want:    true,
		},
		{
			name:    "identical DecimalTargetTypes",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"NUMERIC", "BIGNUMERIC"}},
			desired: &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"NUMERIC", "BIGNUMERIC"}},
			want:    true,
		},
		{
			name:    "different DecimalTargetTypes values",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"NUMERIC"}},
			desired: &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"NUMERIC", "BIGNUMERIC"}},
			want:    false,
		},
		{
			name:    "reordered DecimalTargetTypes",
			actual:  &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"NUMERIC", "BIGNUMERIC"}},
			desired: &bigquery.ExternalDataConfiguration{DecimalTargetTypes: []string{"BIGNUMERIC", "NUMERIC"}},
			want:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diff := &structuredreporting.Diff{}
			got, err := externalDataConfigurationEqual(tt.actual, tt.desired, "external_data_configuration", diff)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("externalDataConfigurationEqual() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTableEq_ViewSchemaDescription(t *testing.T) {
	// For standard tables (non-views), schema description difference is detected as diff.
	standardActual := &bigquery.Table{
		Schema: &bigquery.TableSchema{
			Fields: []*bigquery.TableFieldSchema{
				{Name: "col1", Type: "STRING", Description: ""},
			},
		},
	}
	standardDesired := &bigquery.Table{
		Schema: &bigquery.TableSchema{
			Fields: []*bigquery.TableFieldSchema{
				{Name: "col1", Type: "STRING", Description: "user description"},
			},
		},
	}
	diffStandard := &structuredreporting.Diff{}
	eqStandard, err := TableEq(standardActual, standardDesired, diffStandard)
	if err != nil {
		t.Fatalf("TableEq returned error: %v", err)
	}
	if eqStandard {
		t.Errorf("expected diff for standard table with differing column descriptions, got equal")
	}

	// For views, column descriptions dropped by GCP should be ignored so re-reconciliation is idempotent.
	viewActual := &bigquery.Table{
		View: &bigquery.ViewDefinition{
			Query: "SELECT 1 as col1",
		},
		Schema: &bigquery.TableSchema{
			Fields: []*bigquery.TableFieldSchema{
				{Name: "col1", Type: "STRING", Description: ""},
			},
		},
	}
	viewDesired := &bigquery.Table{
		View: &bigquery.ViewDefinition{
			Query: "SELECT 1 as col1",
		},
		Schema: &bigquery.TableSchema{
			Fields: []*bigquery.TableFieldSchema{
				{Name: "col1", Type: "STRING", Description: "user description"},
			},
		},
	}
	diffView := &structuredreporting.Diff{}
	eqView, err := TableEq(viewActual, viewDesired, diffView)
	if err != nil {
		t.Fatalf("TableEq returned error: %v", err)
	}
	if !eqView {
		t.Errorf("expected view table with dropped column descriptions to be equal, got diff")
	}
}
