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
// proto.message: google.golang.org/api/iam/v1.WorkforcePool
// api.group: iam.cnrm.cloud.google.com

package iam

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
	api "google.golang.org/api/iam/v1"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(iamWorkforcePoolFuzzer())
}

func iamWorkforcePoolFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.WorkforcePool{},
		IAMWorkforcePoolSpec_FromAPI, IAMWorkforcePoolSpec_ToAPI,
		IAMWorkforcePoolStatus_FromAPI, IAMWorkforcePoolStatus_ToAPI,
	)

	// Field Comparison & Mapping Status:
	//
	// KRM Spec Fields:
	// - description maps to .Description (SpecField)
	// - disabled maps to .Disabled (SpecField)
	// - displayName maps to .DisplayName (SpecField)
	// - location: Resource location identifier in URL path, not a field in api.WorkforcePool
	// - organizationRef: Parent organization reference (Format: organizations/{org-id}), corresponds to .Parent
	// - resourceID: Resource identity, not an API field
	// - sessionDuration maps to .SessionDuration (SpecField)
	//
	// KRM Status Fields:
	// - conditions: Standard KCC Status condition list, not an API field
	// - externalRef: Standard KCC Status external reference (Format: locations/{location}/workforcePools/{workforce_pool_id})
	// - observedGeneration: Standard KCC Status generation tracking, not an API field
	// - selfLink: Output-only format (Format: locations/{location}/workforcePools/{workforce_pool_id}), corresponds to .Name
	// - state maps to .State (StatusField)
	//
	// API Fields:
	// - .AccessRestrictions: Not yet implemented in KRM Spec/Status
	// - .Description: Mapped in Spec (SpecField)
	// - .Disabled: Mapped in Spec (SpecField)
	// - .DisplayName: Mapped in Spec (SpecField)
	// - .ExpireTime: Output-only expiration time, not yet implemented in KRM Status
	// - .Name: Resource identity URL path segment (IdentityField)
	// - .Parent: Parent resource identifier (IdentityField)
	// - .SessionDuration: Mapped in Spec (SpecField)
	// - .State: Mapped in Status (StatusField)

	f.SpecField(".Description")
	f.SpecField(".Disabled")
	f.SpecField(".DisplayName")
	f.SpecField(".SessionDuration")

	f.StatusField(".State")

	f.IdentityField(".Name")
	f.IdentityField(".Parent")

	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")

	f.Unimplemented_NotYetTriaged(".AccessRestrictions")
	f.Unimplemented_NotYetTriaged(".ExpireTime")

	return f
}
