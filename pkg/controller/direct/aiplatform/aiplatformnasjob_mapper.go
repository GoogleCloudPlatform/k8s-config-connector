// Copyright 2027 Google LLC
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

package aiplatform

import (
	pb "cloud.google.com/go/aiplatform/apiv1/aiplatformpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/aiplatform/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

// nasJobRefToID returns the ID that the API expects in place of the full resource name.
func nasJobRefToID(ref *krm.AIPlatformNasJobRef) string {
	if ref == nil {
		return ""
	}
	id := &krm.AIPlatformNasJobIdentity{}
	if err := id.FromExternal(ref.External); err != nil {
		// Not a full resource name: the bare ID set by NasJobSpec_FromProto.
		return ref.External
	}
	return id.NasJob
}

// expandNasJobSpecRefs replaces the bare IDs set by NasJobSpec_FromProto with full
// resource names, the only format accepted when the exported object is applied.
func expandNasJobSpecRefs(in *krm.NasJobSpec, project, location string) {
	if in == nil {
		return
	}
	if in.ResumeNasJobRef != nil {
		id := &krm.AIPlatformNasJobIdentity{Project: project, Location: location, NasJob: in.ResumeNasJobRef.External}
		in.ResumeNasJobRef.External = id.String()
	}
	if spec := in.MultiTrialAlgorithmSpec; spec != nil {
		if spec.SearchTrialSpec != nil {
			expandPersistentResourceRef(spec.SearchTrialSpec.SearchTrialJobSpec, project, location)
		}
		if spec.TrainTrialSpec != nil {
			expandPersistentResourceRef(spec.TrainTrialSpec.TrainTrialJobSpec, project, location)
		}
	}
}

func NasJobSpec_FromProto(mapCtx *direct.MapContext, in *pb.NasJobSpec) *krm.NasJobSpec {
	if in == nil {
		return nil
	}
	out := &krm.NasJobSpec{}
	out.MultiTrialAlgorithmSpec = NasJobSpec_MultiTrialAlgorithmSpec_FromProto(mapCtx, in.GetMultiTrialAlgorithmSpec())
	if in.GetResumeNasJobId() != "" {
		out.ResumeNasJobRef = &krm.AIPlatformNasJobRef{External: in.GetResumeNasJobId()}
	}
	out.SearchSpaceSpec = direct.LazyPtr(in.GetSearchSpaceSpec())
	return out
}

func NasJobSpec_ToProto(mapCtx *direct.MapContext, in *krm.NasJobSpec) *pb.NasJobSpec {
	if in == nil {
		return nil
	}
	out := &pb.NasJobSpec{}
	if oneof := NasJobSpec_MultiTrialAlgorithmSpec_ToProto(mapCtx, in.MultiTrialAlgorithmSpec); oneof != nil {
		out.NasAlgorithmSpec = &pb.NasJobSpec_MultiTrialAlgorithmSpec_{MultiTrialAlgorithmSpec: oneof}
	}
	out.ResumeNasJobId = nasJobRefToID(in.ResumeNasJobRef)
	out.SearchSpaceSpec = direct.ValueOf(in.SearchSpaceSpec)
	return out
}
