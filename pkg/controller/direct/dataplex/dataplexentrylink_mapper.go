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

package dataplex

import (
	pb "cloud.google.com/go/dataplex/apiv1/dataplexpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/dataplex/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func EntryLink_EntryReference_FromProto(mapCtx *direct.MapContext, in *pb.EntryLink_EntryReference) *krm.EntryLink_EntryReference {
	if in == nil {
		return nil
	}
	out := &krm.EntryLink_EntryReference{}
	if in.GetName() != "" {
		out.EntryRef = &krm.DataplexEntryRef{External: in.GetName()}
	}
	out.Path = direct.LazyPtr(in.GetPath())
	out.Type = direct.Enum_FromProto(mapCtx, in.GetType())
	return out
}

func EntryLink_EntryReference_ToProto(mapCtx *direct.MapContext, in *krm.EntryLink_EntryReference) *pb.EntryLink_EntryReference {
	if in == nil {
		return nil
	}
	out := &pb.EntryLink_EntryReference{}
	if in.EntryRef != nil {
		out.Name = in.EntryRef.External
	}
	out.Path = direct.ValueOf(in.Path)
	out.Type = direct.Enum_ToProto[pb.EntryLink_EntryReference_Type](mapCtx, in.Type)
	return out
}
