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
// proto.message: google.identity.accesscontextmanager.v1.AccessPolicy
// api.group: accesscontextmanager.cnrm.cloud.google.com

package accesscontextmanager

import (
	pb "cloud.google.com/go/accesscontextmanager/apiv1/accesscontextmanagerpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(accessContextManagerAccessPolicyFuzzer())
}

func accessContextManagerAccessPolicyFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.AccessPolicy{},
		AccessContextManagerAccessPolicySpec_FromProto, AccessContextManagerAccessPolicySpec_ToProto,
		AccessContextManagerAccessPolicyObservedState_FromProto, AccessContextManagerAccessPolicyObservedState_ToProto,
	)

	// +----------------------------------+-----------------------+---------------------------------------------+
	// | KRM Spec Field                   | Proto Field           | Fuzzer/Mapping Status                       |
	// +----------------------------------+-----------------------+---------------------------------------------+
	// | resourceID                       | N/A                   | KRM acquisition ID (maps to proto .name)    |
	// | title                            | title                 | SpecField (".title")                        |
	// +----------------------------------+-----------------------+---------------------------------------------+
	// | KRM Status Field                 | Proto Field           | Fuzzer/Mapping Status                       |
	// +----------------------------------+-----------------------+---------------------------------------------+
	// | conditions                       | N/A                   | KRM status condition list                   |
	// | createTime                       | create_time           | Output-only timestamp (Unimplemented)       |
	// | name                             | name                  | Identity (URL)                              |
	// | observedGeneration               | N/A                   | KRM status observed generation              |
	// | updateTime                       | update_time           | Output-only timestamp (Unimplemented)       |
	// +----------------------------------+-----------------------+---------------------------------------------+
	// | Proto Field                      | KRM Field             | Fuzzer/Mapping Status                       |
	// +----------------------------------+-----------------------+---------------------------------------------+
	// | name                             | status.name           | Unimplemented_Identity (".name")            |
	// | parent                           | metadata.annotations  | Unimplemented_Identity (".parent")          |
	// | title                            | spec.title            | SpecField (".title")                        |
	// | scopes                           | N/A                   | Unimplemented_NotYetTriaged (".scopes")     |
	// | create_time                      | status.createTime     | Unimplemented_NotYetTriaged (".create_time")|
	// | update_time                      | status.updateTime     | Unimplemented_NotYetTriaged (".update_time")|
	// | etag                             | N/A                   | Unimplemented_Etag ()                       |
	// +----------------------------------+-----------------------+---------------------------------------------+

	// Spec fields
	f.SpecField(".title")

	// Identity/URL fields
	f.Unimplemented_Identity(".name")
	f.Unimplemented_Identity(".parent")

	// Fields not mapped
	f.Unimplemented_NotYetTriaged(".scopes")
	f.Unimplemented_NotYetTriaged(".create_time")
	f.Unimplemented_NotYetTriaged(".update_time")

	// Etag
	f.Unimplemented_Etag()

	return f
}
