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
	"encoding/json"
	"slices"
	"testing"

	krmv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/google/go-cmp/cmp"
	pb "google.golang.org/api/bigquery/v2"
)

func TestBigtableOptions_Nil(t *testing.T) {
	mapCtx := &direct.MapContext{}
	if got := BigtableOptions_FromProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableOptions_FromProto(nil) = %v, want nil", got)
	}
	if got := BigtableOptions_ToProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableOptions_ToProto(nil) = %v, want nil", got)
	}
	if got := BigtableColumnFamily_FromProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableColumnFamily_FromProto(nil) = %v, want nil", got)
	}
	if got := BigtableColumnFamily_ToProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableColumnFamily_ToProto(nil) = %v, want nil", got)
	}
	if got := BigtableColumn_FromProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableColumn_FromProto(nil) = %v, want nil", got)
	}
	if got := BigtableColumn_ToProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableColumn_ToProto(nil) = %v, want nil", got)
	}
	if got := BigtableProtoConfig_FromProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableProtoConfig_FromProto(nil) = %v, want nil", got)
	}
	if got := BigtableProtoConfig_ToProto(mapCtx, nil); got != nil {
		t.Errorf("BigtableProtoConfig_ToProto(nil) = %v, want nil", got)
	}
	if mapCtx.Err() != nil {
		t.Fatalf("unexpected MapContext error: %v", mapCtx.Err())
	}
}

func TestBigtableOptions_Minimal(t *testing.T) {
	mapCtx := &direct.MapContext{}
	krmIn := &krmv1beta1.BigtableOptions{}
	protoOut := BigtableOptions_ToProto(mapCtx, krmIn)
	if mapCtx.Err() != nil {
		t.Fatalf("BigtableOptions_ToProto error: %v", mapCtx.Err())
	}
	if protoOut == nil {
		t.Fatal("BigtableOptions_ToProto returned nil for non-nil input")
	}
	if len(protoOut.ForceSendFields) != 0 {
		t.Errorf("expected empty ForceSendFields for minimal input, got %v", protoOut.ForceSendFields)
	}
	raw, err := json.Marshal(protoOut)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if string(raw) != "{}" {
		t.Errorf("json.Marshal minimal BigtableOptions = %s, want {}", string(raw))
	}

	krmRoundtrip := BigtableOptions_FromProto(mapCtx, protoOut)
	if mapCtx.Err() != nil {
		t.Fatalf("BigtableOptions_FromProto error: %v", mapCtx.Err())
	}
	if diff := cmp.Diff(krmIn, krmRoundtrip); diff != "" {
		t.Errorf("minimal roundtrip mismatch (-want +got):\n%s", diff)
	}
}

func TestBigtableOptions_FullRoundtrip(t *testing.T) {
	mapCtx := &direct.MapContext{}
	krmIn := &krmv1beta1.ExternalDataConfiguration{
		Autodetect:   direct.PtrTo(false),
		Compression:  direct.PtrTo("NONE"),
		SourceFormat: direct.PtrTo("BIGTABLE"),
		SourceUris:   []string{"https://googleapis.com/bigtable/projects/my-proj/instances/my-inst/tables/my-table"},
		BigtableOptions: &krmv1beta1.BigtableOptions{
			IgnoreUnspecifiedColumnFamilies: direct.PtrTo(true),
			ReadRowkeyAsString:              direct.PtrTo(true),
			OutputColumnFamiliesAsJson:      direct.PtrTo(true),
			ColumnFamilies: []krmv1beta1.BigtableColumnFamily{
				{
					FamilyID:       direct.PtrTo("family1"),
					Type:           direct.PtrTo("JSON"),
					Encoding:       direct.PtrTo("PROTO_BINARY"),
					OnlyReadLatest: direct.PtrTo(true),
					ProtoConfig: &krmv1beta1.BigtableProtoConfig{
						SchemaBundleID:   direct.PtrTo("family-bundle"),
						ProtoMessageName: direct.PtrTo("example.pkg.FamilyMessage"),
					},
					Columns: []krmv1beta1.BigtableColumn{
						{
							QualifierEncoded: direct.PtrTo("Y29sMQ=="),
							FieldName:        direct.PtrTo("col_one"),
							Type:             direct.PtrTo("INTEGER"),
							Encoding:         direct.PtrTo("BINARY"),
							OnlyReadLatest:   direct.PtrTo(true),
						},
						{
							QualifierString: direct.PtrTo("proto_col"),
							FieldName:       direct.PtrTo("proto_field"),
							Type:            direct.PtrTo("JSON"),
							Encoding:        direct.PtrTo("PROTO_BINARY"),
							OnlyReadLatest:  direct.PtrTo(true),
							ProtoConfig: &krmv1beta1.BigtableProtoConfig{
								SchemaBundleID:   direct.PtrTo("col-bundle"),
								ProtoMessageName: direct.PtrTo("example.pkg.ColMessage"),
							},
						},
					},
				},
			},
		},
	}

	protoOut := ExternalDataConfiguration_ToProto(mapCtx, krmIn)
	if mapCtx.Err() != nil {
		t.Fatalf("ExternalDataConfiguration_ToProto error: %v", mapCtx.Err())
	}

	wantProto := &pb.ExternalDataConfiguration{
		Autodetect:   false,
		Compression:  "NONE",
		SourceFormat: "BIGTABLE",
		SourceUris:   []string{"https://googleapis.com/bigtable/projects/my-proj/instances/my-inst/tables/my-table"},
		BigtableOptions: &pb.BigtableOptions{
			IgnoreUnspecifiedColumnFamilies: true,
			ReadRowkeyAsString:              true,
			OutputColumnFamiliesAsJson:      true,
			ForceSendFields: []string{
				"IgnoreUnspecifiedColumnFamilies",
				"ReadRowkeyAsString",
				"OutputColumnFamiliesAsJson",
			},
			ColumnFamilies: []*pb.BigtableColumnFamily{
				{
					FamilyId:        "family1",
					Type:            "JSON",
					Encoding:        "PROTO_BINARY",
					OnlyReadLatest:  true,
					ForceSendFields: []string{"OnlyReadLatest"},
					ProtoConfig: &pb.BigtableProtoConfig{
						SchemaBundleId:   "family-bundle",
						ProtoMessageName: "example.pkg.FamilyMessage",
					},
					Columns: []*pb.BigtableColumn{
						{
							QualifierEncoded: "Y29sMQ==",
							FieldName:        "col_one",
							Type:             "INTEGER",
							Encoding:         "BINARY",
							OnlyReadLatest:   true,
							ForceSendFields:  []string{"QualifierEncoded", "OnlyReadLatest"},
						},
						{
							QualifierString: "proto_col",
							FieldName:       "proto_field",
							Type:            "JSON",
							Encoding:        "PROTO_BINARY",
							OnlyReadLatest:  true,
							ForceSendFields: []string{"QualifierString", "OnlyReadLatest"},
							ProtoConfig: &pb.BigtableProtoConfig{
								SchemaBundleId:   "col-bundle",
								ProtoMessageName: "example.pkg.ColMessage",
							},
						},
					},
				},
			},
		},
	}

	if diff := cmp.Diff(wantProto, protoOut); diff != "" {
		t.Fatalf("ExternalDataConfiguration_ToProto mismatch (-want +got):\n%s", diff)
	}

	krmRoundtrip := ExternalDataConfiguration_FromProto(mapCtx, protoOut)
	if mapCtx.Err() != nil {
		t.Fatalf("ExternalDataConfiguration_FromProto error: %v", mapCtx.Err())
	}
	// Note: ExternalDataConfiguration.Autodetect=false maps to nil via direct.LazyPtr.
	wantKRM := krmIn.DeepCopy()
	wantKRM.Autodetect = nil
	if diff := cmp.Diff(wantKRM, krmRoundtrip); diff != "" {
		t.Errorf("ExternalDataConfiguration roundtrip mismatch (-want +got):\n%s", diff)
	}
}

func TestBigtableOptions_ForceSendFields_ExplicitFalseAndEmptyQualifiers(t *testing.T) {
	mapCtx := &direct.MapContext{}
	krmIn := &krmv1beta1.BigtableOptions{
		IgnoreUnspecifiedColumnFamilies: direct.PtrTo(false),
		ReadRowkeyAsString:              direct.PtrTo(false),
		OutputColumnFamiliesAsJson:      direct.PtrTo(false),
		ColumnFamilies: []krmv1beta1.BigtableColumnFamily{
			{
				FamilyID:       direct.PtrTo("cf1"),
				OnlyReadLatest: direct.PtrTo(true),
				Columns: []krmv1beta1.BigtableColumn{
					{
						QualifierString: direct.PtrTo(""),
						FieldName:       direct.PtrTo("empty_str_qual"),
						OnlyReadLatest:  direct.PtrTo(false),
					},
					{
						QualifierEncoded: direct.PtrTo(""),
						FieldName:        direct.PtrTo("empty_enc_qual"),
						OnlyReadLatest:   direct.PtrTo(false),
					},
				},
			},
			{
				FamilyID:       direct.PtrTo("cf2"),
				OnlyReadLatest: direct.PtrTo(false),
			},
		},
	}

	protoOut := BigtableOptions_ToProto(mapCtx, krmIn)
	if mapCtx.Err() != nil {
		t.Fatalf("BigtableOptions_ToProto error: %v", mapCtx.Err())
	}

	for _, field := range []string{"IgnoreUnspecifiedColumnFamilies", "ReadRowkeyAsString", "OutputColumnFamiliesAsJson"} {
		if !slices.Contains(protoOut.ForceSendFields, field) {
			t.Errorf("BigtableOptions.ForceSendFields missing %q, got %v", field, protoOut.ForceSendFields)
		}
	}
	if !slices.Contains(protoOut.ColumnFamilies[1].ForceSendFields, "OnlyReadLatest") {
		t.Errorf("BigtableColumnFamily.ForceSendFields missing OnlyReadLatest, got %v", protoOut.ColumnFamilies[1].ForceSendFields)
	}
	if !slices.Contains(protoOut.ColumnFamilies[0].Columns[0].ForceSendFields, "OnlyReadLatest") ||
		!slices.Contains(protoOut.ColumnFamilies[0].Columns[0].ForceSendFields, "QualifierString") {
		t.Errorf("BigtableColumn[0].ForceSendFields = %v, want OnlyReadLatest and QualifierString", protoOut.ColumnFamilies[0].Columns[0].ForceSendFields)
	}
	if !slices.Contains(protoOut.ColumnFamilies[0].Columns[1].ForceSendFields, "OnlyReadLatest") ||
		!slices.Contains(protoOut.ColumnFamilies[0].Columns[1].ForceSendFields, "QualifierEncoded") {
		t.Errorf("BigtableColumn[1].ForceSendFields = %v, want OnlyReadLatest and QualifierEncoded", protoOut.ColumnFamilies[0].Columns[1].ForceSendFields)
	}

	// Verify JSON serialization emits explicit false booleans and empty qualifier strings on the wire.
	raw, err := json.Marshal(protoOut)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	for _, key := range []string{"ignoreUnspecifiedColumnFamilies", "readRowkeyAsString", "outputColumnFamiliesAsJson"} {
		val, ok := decoded[key]
		if !ok {
			t.Errorf("serialized JSON missing explicit false field %q: %s", key, string(raw))
		} else if val != false {
			t.Errorf("serialized JSON field %q = %v, want false", key, val)
		}
	}

	families := decoded["columnFamilies"].([]any)
	cf0 := families[0].(map[string]any)
	cols := cf0["columns"].([]any)
	col0 := cols[0].(map[string]any)
	if val, ok := col0["onlyReadLatest"]; !ok || val != false {
		t.Errorf("column[0].onlyReadLatest = (%v, ok=%v), want (false, true); raw=%s", val, ok, string(raw))
	}
	if val, ok := col0["qualifierString"]; !ok || val != "" {
		t.Errorf("column[0].qualifierString = (%v, ok=%v), want (\"\", true); raw=%s", val, ok, string(raw))
	}
	col1 := cols[1].(map[string]any)
	if val, ok := col1["qualifierEncoded"]; !ok || val != "" {
		t.Errorf("column[1].qualifierEncoded = (%v, ok=%v), want (\"\", true); raw=%s", val, ok, string(raw))
	}

	cf1 := families[1].(map[string]any)
	if val, ok := cf1["onlyReadLatest"]; !ok || val != false {
		t.Errorf("columnFamilies[1].onlyReadLatest = (%v, ok=%v), want (false, true); raw=%s", val, ok, string(raw))
	}
}
