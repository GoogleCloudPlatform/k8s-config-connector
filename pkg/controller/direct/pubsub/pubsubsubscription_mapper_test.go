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

package pubsub

import (
	"testing"

	pb "cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	krmbigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	krmstoragev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestBigQueryTableRefConversions(t *testing.T) {
	tests := []struct {
		name          string
		external      string
		expectedProto string
		expectedKRM   string
	}{
		{
			name:          "standard resource path",
			external:      "projects/my-proj/datasets/my-ds/tables/my-tbl",
			expectedProto: "my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/my-proj/datasets/my-ds/tables/my-tbl",
		},
		{
			name:          "full URL",
			external:      "//bigquery.googleapis.com/projects/my-proj/datasets/my-ds/tables/my-tbl",
			expectedProto: "my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/my-proj/datasets/my-ds/tables/my-tbl",
		},
		{
			name:          "dot separated format",
			external:      "my-proj.my-ds.my-tbl",
			expectedProto: "my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/my-proj/datasets/my-ds/tables/my-tbl",
		},
		{
			name:          "colon separated format",
			external:      "my-proj:my-ds.my-tbl",
			expectedProto: "my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/my-proj/datasets/my-ds/tables/my-tbl",
		},
		{
			name:          "domain-scoped project standard resource path",
			external:      "projects/google.com:my-proj/datasets/my-ds/tables/my-tbl",
			expectedProto: "google.com:my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/google.com:my-proj/datasets/my-ds/tables/my-tbl",
		},
		{
			name:          "domain-scoped project dot separated format",
			external:      "google.com:my-proj.my-ds.my-tbl",
			expectedProto: "google.com:my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/google.com:my-proj/datasets/my-ds/tables/my-tbl",
		},
		{
			name:          "domain-scoped project colon separated format",
			external:      "google.com:my-proj:my-ds.my-tbl",
			expectedProto: "google.com:my-proj.my-ds.my-tbl",
			expectedKRM:   "projects/google.com:my-proj/datasets/my-ds/tables/my-tbl",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotProto := bigqueryTableRefToProto(tc.external)
			if gotProto != tc.expectedProto {
				t.Errorf("bigqueryTableRefToProto(%q) = %q, want %q", tc.external, gotProto, tc.expectedProto)
			}
			gotKRM := bigqueryTableRefFromProto(gotProto)
			if gotKRM != tc.expectedKRM {
				t.Errorf("bigqueryTableRefFromProto(%q) = %q, want %q", gotProto, gotKRM, tc.expectedKRM)
			}
		})
	}
}

func TestCloudStorageBucketRefConversions(t *testing.T) {
	tests := []struct {
		name          string
		external      string
		expectedProto string
	}{
		{
			name:          "standard resource path",
			external:      "projects/my-proj/buckets/my-bucket",
			expectedProto: "my-bucket",
		},
		{
			name:          "full URL",
			external:      "//storage.googleapis.com/projects/my-proj/buckets/my-bucket",
			expectedProto: "my-bucket",
		},
		{
			name:          "gs scheme",
			external:      "gs://my-bucket",
			expectedProto: "my-bucket",
		},
		{
			name:          "plain bucket name",
			external:      "my-bucket",
			expectedProto: "my-bucket",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotProto := cloudStorageBucketRefToProto(tc.external)
			if gotProto != tc.expectedProto {
				t.Errorf("cloudStorageBucketRefToProto(%q) = %q, want %q", tc.external, gotProto, tc.expectedProto)
			}
		})
	}
}

func TestBigQueryConfigMapping(t *testing.T) {
	mapCtx := &direct.MapContext{}
	dropUnknown := true
	useTopicSchema := false
	writeMetadata := true

	in := &krm.BigQueryConfig{
		TableRef: &krmbigqueryv1beta1.BigQueryTableRef{
			External: "projects/p/datasets/d/tables/t",
		},
		DropUnknownFields: &dropUnknown,
		UseTopicSchema:    &useTopicSchema,
		WriteMetadata:     &writeMetadata,
	}

	protoObj := BigQueryConfig_ToProto(mapCtx, in)
	if protoObj.Table != "p.d.t" {
		t.Errorf("expected Table 'p.d.t', got %q", protoObj.Table)
	}
	if !protoObj.DropUnknownFields {
		t.Errorf("expected DropUnknownFields true")
	}
	if protoObj.UseTopicSchema {
		t.Errorf("expected UseTopicSchema false")
	}
	if !protoObj.WriteMetadata {
		t.Errorf("expected WriteMetadata true")
	}

	// FromProto: LazyPtr returns nil for zero value (false)
	krmObj := BigQueryConfig_FromProto(mapCtx, protoObj)
	if krmObj.TableRef == nil || krmObj.TableRef.External != "projects/p/datasets/d/tables/t" {
		t.Errorf("expected TableRef.External 'projects/p/datasets/d/tables/t', got %v", krmObj.TableRef)
	}
	if krmObj.DropUnknownFields == nil || !*krmObj.DropUnknownFields {
		t.Errorf("expected DropUnknownFields true")
	}
	if krmObj.UseTopicSchema != nil {
		t.Errorf("expected UseTopicSchema nil (zero-value for LazyPtr)")
	}
	if krmObj.WriteMetadata == nil || !*krmObj.WriteMetadata {
		t.Errorf("expected WriteMetadata true")
	}

	// Verify true booleans are returned as pointers to true
	protoObj.UseTopicSchema = true
	krmObj2 := BigQueryConfig_FromProto(mapCtx, protoObj)
	if krmObj2.UseTopicSchema == nil || !*krmObj2.UseTopicSchema {
		t.Errorf("expected UseTopicSchema true")
	}
}

func TestCloudStorageConfigMapping(t *testing.T) {
	mapCtx := &direct.MapContext{}
	prefix := "test-prefix"
	suffix := "test-suffix"
	maxBytes := int64(1024)
	maxDuration := "600s"
	writeMetadata := true
	state := "ACTIVE"

	in := &krm.CloudStorageConfig{
		BucketRef: &krmstoragev1beta1.StorageBucketRef{
			External: "projects/p/buckets/b",
		},
		FilenamePrefix: &prefix,
		FilenameSuffix: &suffix,
		MaxBytes:       &maxBytes,
		MaxDuration:    &maxDuration,
		AvroConfig: &krm.CloudStorageConfigAvroConfig{
			WriteMetadata: &writeMetadata,
		},
		State: &state,
	}

	protoObj := CloudStorageConfig_ToProto(mapCtx, in)
	if protoObj.Bucket != "b" {
		t.Errorf("expected Bucket 'b', got %q", protoObj.Bucket)
	}
	// Output-only field State must NOT be set to proto
	if protoObj.State != pb.CloudStorageConfig_STATE_UNSPECIFIED {
		t.Errorf("expected State STATE_UNSPECIFIED, got %v", protoObj.State)
	}
	if protoObj.FilenamePrefix != prefix {
		t.Errorf("expected FilenamePrefix %q, got %q", prefix, protoObj.FilenamePrefix)
	}

	// Set State in proto as real GCP would
	protoObj.State = pb.CloudStorageConfig_ACTIVE

	krmObj := CloudStorageConfig_FromProto(mapCtx, protoObj)
	if krmObj.BucketRef == nil || krmObj.BucketRef.External != "b" {
		t.Errorf("expected BucketRef.External 'b', got %v", krmObj.BucketRef)
	}
	if krmObj.State == nil || *krmObj.State != "ACTIVE" {
		t.Errorf("expected State ACTIVE, got %v", krmObj.State)
	}
}
