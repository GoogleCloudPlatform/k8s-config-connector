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

// +generated:mapper
// krm.group: pubsub.cnrm.cloud.google.com
// krm.version: v1beta1
// proto.service: google.pubsub.v1

package pubsub

import (
	"fmt"
	"strings"

	pb "cloud.google.com/go/pubsub/v2/apiv1/pubsubpb"
	krmbigqueryv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1beta1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/pubsub/v1beta1"
	krmstoragev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func BigQueryConfig_FromProto(mapCtx *direct.MapContext, in *pb.BigQueryConfig) *krm.BigQueryConfig {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryConfig{}
	if in.GetTable() != "" {
		out.TableRef = &krmbigqueryv1beta1.BigQueryTableRef{
			External: bigqueryTableRefFromProto(in.GetTable()),
		}
	}
	out.UseTopicSchema = direct.LazyPtr(in.GetUseTopicSchema())
	out.WriteMetadata = direct.LazyPtr(in.GetWriteMetadata())
	out.DropUnknownFields = direct.LazyPtr(in.GetDropUnknownFields())
	return out
}

func BigQueryConfig_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryConfig) *pb.BigQueryConfig {
	if in == nil {
		return nil
	}
	out := &pb.BigQueryConfig{}
	if in.TableRef != nil && in.TableRef.External != "" {
		out.Table = bigqueryTableRefToProto(in.TableRef.External)
	}
	out.UseTopicSchema = direct.ValueOf(in.UseTopicSchema)
	out.WriteMetadata = direct.ValueOf(in.WriteMetadata)
	out.DropUnknownFields = direct.ValueOf(in.DropUnknownFields)
	return out
}

func bigqueryTableRefToProto(external string) string {
	id := &krmbigqueryv1beta1.BigQueryTableIdentity{}
	if err := id.FromExternal(external); err == nil {
		return fmt.Sprintf("%s.%s.%s", id.Project, id.Dataset, id.Table)
	}
	// Fallback for internal round-trip or alternative formats
	external = strings.TrimPrefix(external, "//bigquery.googleapis.com/")
	tokens := strings.Split(external, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "datasets" && tokens[4] == "tables" {
		return fmt.Sprintf("%s.%s.%s", tokens[1], tokens[3], tokens[5])
	}
	// If already in dot/colon format, parse from the right
	lastDot := strings.LastIndex(external, ".")
	if lastDot != -1 {
		tableName := external[lastDot+1:]
		rest := external[:lastDot]
		lastDelim := strings.LastIndexAny(rest, ":.")
		if lastDelim != -1 {
			datasetName := rest[lastDelim+1:]
			projectName := rest[:lastDelim]
			return fmt.Sprintf("%s.%s.%s", projectName, datasetName, tableName)
		}
	}
	return external
}

func bigqueryTableRefFromProto(table string) string {
	if strings.HasPrefix(table, "projects/") {
		return table
	}
	// Parse from the right to handle domain-scoped project IDs (e.g. "google.com:my-proj.my-ds.my-tbl")
	lastDot := strings.LastIndex(table, ".")
	if lastDot == -1 {
		return table
	}
	tableName := table[lastDot+1:]
	rest := table[:lastDot]

	lastDelim := strings.LastIndexAny(rest, ":.")
	if lastDelim == -1 {
		return table
	}
	datasetName := rest[lastDelim+1:]
	projectName := rest[:lastDelim]

	if projectName == "" || datasetName == "" || tableName == "" {
		return table
	}
	return fmt.Sprintf("projects/%s/datasets/%s/tables/%s", projectName, datasetName, tableName)
}

func CloudStorageConfig_ToProto(mapCtx *direct.MapContext, in *krm.CloudStorageConfig) *pb.CloudStorageConfig {
	if in == nil {
		return nil
	}
	out := &pb.CloudStorageConfig{}
	if in.BucketRef != nil && in.BucketRef.External != "" {
		out.Bucket = cloudStorageBucketRefToProto(in.BucketRef.External)
	}
	out.FilenamePrefix = direct.ValueOf(in.FilenamePrefix)
	out.FilenameSuffix = direct.ValueOf(in.FilenameSuffix)
	if oneof := CloudStorageConfigAvroConfig_ToProto(mapCtx, in.AvroConfig); oneof != nil {
		out.OutputFormat = &pb.CloudStorageConfig_AvroConfig_{AvroConfig: oneof}
	}
	out.MaxDuration = direct.StringDuration_ToProto(mapCtx, in.MaxDuration)
	out.MaxBytes = direct.ValueOf(in.MaxBytes)
	// Output-only: State is not mapped to proto
	return out
}

func cloudStorageBucketRefToProto(external string) string {
	id := &krmstoragev1beta1.StorageBucketIdentity{}
	if err := id.FromExternal(external); err == nil {
		return id.Bucket
	}
	// Fallback for bare bucket name or URL
	external = strings.TrimPrefix(external, "//storage.googleapis.com/")
	external = strings.TrimPrefix(external, "gs://")
	tokens := strings.Split(external, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "buckets" {
		return tokens[3]
	}
	return external
}

func ExpirationPolicy_FromProto(mapCtx *direct.MapContext, in *pb.ExpirationPolicy) *krm.ExpirationPolicy {
	if in == nil {
		return nil
	}
	out := &krm.ExpirationPolicy{}
	out.Ttl = direct.StringDuration_FromProto(mapCtx, in.GetTtl())
	return out
}

func ExpirationPolicy_ToProto(mapCtx *direct.MapContext, in *krm.ExpirationPolicy) *pb.ExpirationPolicy {
	if in == nil {
		return nil
	}
	out := &pb.ExpirationPolicy{}
	out.Ttl = direct.StringDuration_ToProto(mapCtx, in.Ttl)
	return out
}

func PushConfig_FromProto(mapCtx *direct.MapContext, in *pb.PushConfig) *krm.PushConfig {
	if in == nil {
		return nil
	}
	out := &krm.PushConfig{}
	out.PushEndpoint = direct.LazyPtr(in.GetPushEndpoint())
	out.Attributes = in.Attributes
	out.OidcToken = PushConfigOidcToken_FromProto(mapCtx, in.GetOidcToken())
	out.NoWrapper = PushConfigNoWrapper_FromProto(mapCtx, in.GetNoWrapper())
	return out
}

func PushConfig_ToProto(mapCtx *direct.MapContext, in *krm.PushConfig) *pb.PushConfig {
	if in == nil {
		return nil
	}
	out := &pb.PushConfig{}
	out.PushEndpoint = direct.ValueOf(in.PushEndpoint)
	out.Attributes = in.Attributes
	if in.OidcToken != nil {
		out.AuthenticationMethod = &pb.PushConfig_OidcToken_{OidcToken: PushConfigOidcToken_ToProto(mapCtx, in.OidcToken)}
	}
	if oneof := PushConfigNoWrapper_ToProto(mapCtx, in.NoWrapper); oneof != nil {
		out.Wrapper = &pb.PushConfig_NoWrapper_{NoWrapper: oneof}
	}
	return out
}
