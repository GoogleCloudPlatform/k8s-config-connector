// Copyright 2025 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// +tool:fuzz-gen
// proto.message: google.firestore.admin.v1.Index
// api.group: firestore.cnrm.cloud.google.com

package firestore

import (
	pb "cloud.google.com/go/firestore/apiv1/admin/adminpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
)

func init() {
	fuzztesting.RegisterKRMFuzzer(firestoreIndexFuzzer())
}

func firestoreIndexFuzzer() fuzztesting.KRMFuzzer {
	f := fuzztesting.NewKRMTypedFuzzer(&pb.Index{},
		FirestoreIndexSpec_v1beta1_FromProto, FirestoreIndexSpec_v1beta1_ToProto,
		FirestoreIndexStatus_v1beta1_FromProto, FirestoreIndexStatus_v1beta1_ToProto,
	)

	f.FilterSpec = func(in *pb.Index) {
		for _, field := range in.GetFields() {
			if x, ok := field.GetValueMode().(*pb.Index_IndexField_ArrayConfig_); ok {
				// If we specify an ArrayConfig, it should not be the unspecified value.
				if x.ArrayConfig == pb.Index_IndexField_ARRAY_CONFIG_UNSPECIFIED {
					x.ArrayConfig = pb.Index_IndexField_CONTAINS
				}
			}

			if x, ok := field.GetValueMode().(*pb.Index_IndexField_Order_); ok {
				// If we specify an order, it should not be the unspecified value.
				if x.Order == pb.Index_IndexField_ORDER_UNSPECIFIED {
					x.Order = pb.Index_IndexField_ASCENDING
				}
			}
		}
	}

	// Field comparison of KRM FirestoreIndexSpec / FirestoreIndexStatus vs Proto:
	// - apiScope (KRM Spec) maps to api_scope
	// - queryScope (KRM Spec) maps to query_scope
	// - fields (KRM Spec) maps to fields
	//   - fields[].fieldPath maps to fields[].field_path
	//   - fields[].order maps to fields[].order
	//   - fields[].arrayConfig maps to fields[].array_config
	// - database (KRM Spec) is part of resource identity / parent URL
	// - collection (KRM Spec) is part of resource identity / parent URL
	// - name (KRM Status) maps to name

	f.SpecField(".query_scope")
	f.SpecField(".api_scope")
	f.SpecField(".fields")
	f.SpecField(".fields[].field_path")
	f.SpecField(".fields[].order")
	f.SpecField(".fields[].array_config")

	f.StatusField(".name")

	f.Unimplemented_NotYetTriaged(".state")
	f.Unimplemented_NotYetTriaged(".density")
	f.Unimplemented_NotYetTriaged(".multikey")
	f.Unimplemented_NotYetTriaged(".shard_count")
	f.Unimplemented_NotYetTriaged(".unique")
	f.Unimplemented_NotYetTriaged(".search_index_options")
	f.Unimplemented_NotYetTriaged(".fields[].vector_config")
	f.Unimplemented_NotYetTriaged(".fields[].search_config")

	return f
}
