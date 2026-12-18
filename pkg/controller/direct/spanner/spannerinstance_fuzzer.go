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

// +tool:fuzz-gen
// proto.message: google.spanner.admin.instance.v1.Instance
// api.group: spanner.cnrm.cloud.google.com

package spanner

import (
	pb "cloud.google.com/go/spanner/admin/instance/apiv1/instancepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/spanner/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMSpecFuzzer(spannerInstanceFuzzer())
}

func spannerInstanceFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedSpecFuzzer(&pb.Instance{},
		func(mapCtx *direct.MapContext, in *pb.Instance) *krm.SpannerInstanceSpec {
			return SpannerInstanceSpec_FromProto(mapCtx, in, "")
		},
		func(mapCtx *direct.MapContext, in *krm.SpannerInstanceSpec) *pb.Instance {
			return SpannerInstanceSpec_ToProto(mapCtx, in, "")
		},
	)

	f.SpecField(".config")
	f.SpecField(".display_name")
	f.SpecField(".node_count")
	f.SpecField(".processing_units")
	f.SpecField(".autoscaling_config")
	f.SpecField(".labels")
	f.SpecField(".instance_type")
	f.SpecField(".edition")
	f.SpecField(".default_backup_schedule_type")

	f.StatusField(".state")

	f.Unimplemented_Identity(".name")
	f.Unimplemented_NotYetTriaged(".replica_compute_capacity")
	f.Unimplemented_NotYetTriaged(".endpoint_uris")
	f.Unimplemented_NotYetTriaged(".create_time")
	f.Unimplemented_NotYetTriaged(".update_time")
	f.Unimplemented_NotYetTriaged(".free_instance_metadata")

	return f
}
