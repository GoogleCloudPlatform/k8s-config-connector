// Copyright 2025 Google LLC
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
// proto.message: google.cloud.run.v2.Job
// api.group: run.cnrm.cloud.google.com

package run

import (
	pb "cloud.google.com/go/run/apiv2/runpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(runJobFuzzer())
}

func runJobFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.Job{},
		RunJobSpec_v1beta1_FromProto, RunJobSpec_v1beta1_ToProto,
		RunJobObservedState_v1beta1_FromProto, RunJobObservedState_v1beta1_ToProto,
	)

	f.SpecFields.Insert(".annotations")
	f.SpecFields.Insert(".binary_authorization")
	f.SpecFields.Insert(".client")
	f.SpecFields.Insert(".client_version")
	f.SpecFields.Insert(".launch_stage")
	f.SpecFields.Insert(".template")

	f.StatusFields.Insert(".create_time")
	f.StatusFields.Insert(".creator")
	f.StatusFields.Insert(".delete_time")
	f.StatusFields.Insert(".execution_count")
	f.StatusFields.Insert(".expire_time")
	f.StatusFields.Insert(".etag")
	f.StatusFields.Insert(".last_modifier")
	f.StatusFields.Insert(".latest_created_execution")
	f.StatusFields.Insert(".reconciling")
	f.StatusFields.Insert(".terminal_condition")
	f.StatusFields.Insert(".uid")
	f.StatusFields.Insert(".update_time")

	f.IdentityField(".name")

	f.Unimplemented_LabelsAnnotations(".labels")

	f.Unimplemented_NotYetTriaged(".binary_authorization.policy")
	f.Unimplemented_NotYetTriaged(".binary_authorization.use_default")
	f.Unimplemented_NotYetTriaged(".conditions")
	f.Unimplemented_NotYetTriaged(".generation")
	f.Unimplemented_NotYetTriaged(".observed_generation")
	f.Unimplemented_NotYetTriaged(".run_execution_token")
	f.Unimplemented_NotYetTriaged(".satisfies_pzs")
	f.Unimplemented_NotYetTriaged(".start_execution_token")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].base_image_uri")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].build_info")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].depends_on")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].resources.startup_cpu_boost")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].resources.cpu_idle")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].startup_probe.grpc")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].startup_probe.http_get")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].liveness_probe.grpc")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].liveness_probe.http_get")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].sandbox_launcher")
	f.Unimplemented_NotYetTriaged(".template.client")
	f.Unimplemented_NotYetTriaged(".template.client_version")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].source_code")
	f.Unimplemented_NotYetTriaged(".template.template.containers[].volume_mounts[].sub_path")
	f.Unimplemented_NotYetTriaged(".template.template.gpu_zonal_redundancy_disabled")
	f.Unimplemented_NotYetTriaged(".template.template.node_selector")
	f.Unimplemented_NotYetTriaged(".template.template.sandboxes")
	f.Unimplemented_NotYetTriaged(".template.template.workload_identity_config")
	f.Unimplemented_NotYetTriaged(".template.delay_execution")
	f.Unimplemented_NotYetTriaged(".template.labels")
	f.Unimplemented_NotYetTriaged(".terminal_condition.execution_reason")
	f.Unimplemented_NotYetTriaged(".terminal_condition.instance_reason")
	f.Unimplemented_NotYetTriaged(".terminal_condition.reason")
	f.Unimplemented_NotYetTriaged(".terminal_condition.revision_reason")
	f.Unimplemented_NotYetTriaged(".functional_type")

	f.Unimplemented_NotYetTriaged(".template.template.containers[].readiness_probe")

	return f
}
