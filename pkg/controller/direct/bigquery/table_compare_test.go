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
func makeFullBigtableOptions() *bigquery.BigtableOptions {
	return &bigquery.BigtableOptions{
		IgnoreUnspecifiedColumnFamilies: true,
		ReadRowkeyAsString:              true,
		OutputColumnFamiliesAsJson:      false,
		ColumnFamilies: []*bigquery.BigtableColumnFamily{
			{
				FamilyId:       "cf1",
				Type:           "JSON",
				Encoding:       "PROTO_BINARY",
				OnlyReadLatest: true,
				ProtoConfig: &bigquery.BigtableProtoConfig{
					SchemaBundleId:   "family-bundle",
					ProtoMessageName: "pkg.FamilyMsg",
				},
				Columns: []*bigquery.BigtableColumn{
					{
						QualifierEncoded: "Y29sMQ==",
						QualifierString:  "col1",
						FieldName:        "col_one",
						Type:             "JSON",
						Encoding:         "PROTO_BINARY",
						OnlyReadLatest:   false,
						ProtoConfig: &bigquery.BigtableProtoConfig{
							SchemaBundleId:   "col-bundle",
							ProtoMessageName: "pkg.ColMsg",
						},
					},
				},
			},
		},
	}
}

func TestBigtableOptionsEq(t *testing.T) {
	withForceSend := makeFullBigtableOptions()
	withForceSend.ForceSendFields = []string{"IgnoreUnspecifiedColumnFamilies", "ReadRowkeyAsString", "OutputColumnFamiliesAsJson"}
	withForceSend.ColumnFamilies[0].ForceSendFields = []string{"OnlyReadLatest"}
	withForceSend.ColumnFamilies[0].Columns[0].ForceSendFields = []string{"QualifierEncoded", "QualifierString", "OnlyReadLatest"}
	withForceSend.NullFields = []string{"OutputColumnFamiliesAsJson"}

	tests := []struct {
		name      string
		actual    *bigquery.BigtableOptions
		desired   *bigquery.BigtableOptions
		wantEq    bool
		wantField string
	}{
		{
			name:    "both nil",
			actual:  nil,
			desired: nil,
			wantEq:  true,
		},
		{
			name:      "actual nil desired non-nil",
			actual:    nil,
			desired:   &bigquery.BigtableOptions{},
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options",
		},
		{
			name:      "actual non-nil desired nil",
			actual:    &bigquery.BigtableOptions{},
			desired:   nil,
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options",
		},
		{
			name:    "ignores ForceSendFields and NullFields",
			actual:  makeFullBigtableOptions(),
			desired: withForceSend,
			wantEq:  true,
		},
		{
			name:    "nil vs empty columnFamilies and columns slices equal",
			actual:  &bigquery.BigtableOptions{ColumnFamilies: nil},
			desired: &bigquery.BigtableOptions{ColumnFamilies: []*bigquery.BigtableColumnFamily{}},
			wantEq:  true,
		},
		{
			name: "nil vs empty nested columns slice equal",
			actual: &bigquery.BigtableOptions{
				ColumnFamilies: []*bigquery.BigtableColumnFamily{{FamilyId: "cf1", Columns: nil}},
			},
			desired: &bigquery.BigtableOptions{
				ColumnFamilies: []*bigquery.BigtableColumnFamily{{FamilyId: "cf1", Columns: []*bigquery.BigtableColumn{}}},
			},
			wantEq: true,
		},
		{
			name: "diff on ignoreUnspecifiedColumnFamilies",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.IgnoreUnspecifiedColumnFamilies = false
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.ignore_unspecified_column_families",
		},
		{
			name: "diff on readRowkeyAsString",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ReadRowkeyAsString = false
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.read_rowkey_as_string",
		},
		{
			name: "diff on outputColumnFamiliesAsJson",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.OutputColumnFamiliesAsJson = true
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.output_column_families_as_json",
		},
		{
			name: "diff on columnFamilies length",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies = nil
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families",
		},
		{
			name: "diff on family nil vs non-nil element",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies = []*bigquery.BigtableColumnFamily{nil}
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0]",
		},
		{
			name: "diff on family familyId",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].FamilyId = "cf2"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].family_id",
		},
		{
			name: "diff on family type",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Type = "STRING"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].type",
		},
		{
			name: "diff on family encoding",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Encoding = "TEXT"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].encoding",
		},
		{
			name: "diff on family onlyReadLatest",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].OnlyReadLatest = false
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].only_read_latest",
		},
		{
			name: "diff on family protoConfig nil vs non-nil",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].ProtoConfig = nil
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].proto_config",
		},
		{
			name: "diff on family protoConfig schemaBundleId",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].ProtoConfig.SchemaBundleId = "other-bundle"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].proto_config.schema_bundle_id",
		},
		{
			name: "diff on family protoConfig protoMessageName",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].ProtoConfig.ProtoMessageName = "pkg.OtherMsg"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].proto_config.proto_message_name",
		},
		{
			name: "diff on columns length",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns = nil
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns",
		},
		{
			name: "diff on column nil vs non-nil element",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns = []*bigquery.BigtableColumn{nil}
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0]",
		},
		{
			name: "diff on column qualifierEncoded",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].QualifierEncoded = "Y29sMg=="
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].qualifier_encoded",
		},
		{
			name: "diff on column qualifierString",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].QualifierString = "col2"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].qualifier_string",
		},
		{
			name: "diff on column fieldName",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].FieldName = "col_two"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].field_name",
		},
		{
			name: "diff on column type",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].Type = "STRING"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].type",
		},
		{
			name: "diff on column encoding",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].Encoding = "TEXT"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].encoding",
		},
		{
			name: "diff on column onlyReadLatest",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].OnlyReadLatest = true
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].only_read_latest",
		},
		{
			name: "diff on column protoConfig schemaBundleId",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].ProtoConfig.SchemaBundleId = "other-col-bundle"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].proto_config.schema_bundle_id",
		},
		{
			name: "diff on column protoConfig protoMessageName",
			actual: func() *bigquery.BigtableOptions {
				o := makeFullBigtableOptions()
				o.ColumnFamilies[0].Columns[0].ProtoConfig.ProtoMessageName = "pkg.OtherColMsg"
				return o
			}(),
			desired:   makeFullBigtableOptions(),
			wantEq:    false,
			wantField: "external_data_configuration.bigtable_options.column_families[0].columns[0].proto_config.proto_message_name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actualTable := &bigquery.Table{
				ExternalDataConfiguration: &bigquery.ExternalDataConfiguration{
					SourceFormat:    "BIGTABLE",
					BigtableOptions: tt.actual,
				},
			}
			desiredTable := &bigquery.Table{
				ExternalDataConfiguration: &bigquery.ExternalDataConfiguration{
					SourceFormat:    "BIGTABLE",
					BigtableOptions: tt.desired,
				},
			}
			diff := &structuredreporting.Diff{}
			eq, err := TableEq(actualTable, desiredTable, diff)
			if err != nil {
				t.Fatalf("TableEq() unexpected error: %v", err)
			}
			if eq != tt.wantEq {
				t.Errorf("TableEq() = %v, want %v (diff fields: %v)", eq, tt.wantEq, diff.Fields)
			}
			if !tt.wantEq {
				if len(diff.Fields) != 1 || diff.Fields[0].ID != tt.wantField {
					t.Errorf("diff.Fields = %+v, want single field with ID %q", diff.Fields, tt.wantField)
				}
			} else if len(diff.Fields) != 0 {
				t.Errorf("expected no diff fields when equal, got %+v", diff.Fields)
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
