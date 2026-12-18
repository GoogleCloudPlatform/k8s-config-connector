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
// proto.message: google.iam.v1beta.WorkloadIdentityPool
// api.group: iam.cnrm.cloud.google.com

package iam

import (
	pb "google.golang.org/genproto/googleapis/iam/v1beta"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(iamWorkloadIdentityPoolFuzzer())
}

func iamWorkloadIdentityPoolFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.WorkloadIdentityPool{},
		IAMWorkloadIdentityPoolSpec_FromProto, IAMWorkloadIdentityPoolSpec_ToProto,
		IAMWorkloadIdentityPoolStatus_FromProto, IAMWorkloadIdentityPoolStatus_ToProto,
	)

	// Field comparison of KRM IAMWorkloadIdentityPoolSpec vs Proto:
	// - description maps to .description
	// - disabled maps to .disabled
	// - displayName maps to .display_name
	// - location: GCP resource URL parameter (part of identity)
	// - projectRef: GCP project reference (part of identity)
	// - resourceID: KCC-specific resource ID (part of identity)
	f.SpecField(".description")
	f.SpecField(".disabled")
	f.SpecField(".display_name")

	// Field comparison of KRM IAMWorkloadIdentityPoolStatus vs Proto:
	// - conditions: KRM condition list (not in proto)
	// - observedGeneration: KRM metadata observation (not in proto)
	// - externalRef: KCC external reference (maps to .name identity)
	// - state: maps to .state
	f.StatusField(".state")

	// Identity fields:
	// - .name is the GCP resource name (projects/{project}/locations/{location}/workloadIdentityPools/{workloadIdentityPool})
	f.Unimplemented_Identity(".name")

	return f
}
