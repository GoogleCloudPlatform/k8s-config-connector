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
	krmcomputerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	krmvertexaiv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/vertexai/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

// persistentResourceRefToID returns the ID that the API expects in place of the full resource name.
func persistentResourceRefToID(ref *krm.AIPlatformPersistentResourceRef) string {
	if ref == nil {
		return ""
	}
	id := &krm.AIPlatformPersistentResourceIdentity{}
	if err := id.FromExternal(ref.External); err != nil {
		// Not a full resource name: the bare ID set by CustomJobSpecWithRequired_FromProto.
		return ref.External
	}
	return id.PersistentResource
}

// expandPersistentResourceRef replaces the bare ID set by CustomJobSpecWithRequired_FromProto
// with the full resource name, the only format accepted when the exported object is applied.
func expandPersistentResourceRef(in *krm.CustomJobSpecWithRequired, project, location string) {
	if in == nil || in.PersistentResourceRef == nil {
		return
	}
	id := &krm.AIPlatformPersistentResourceIdentity{
		Project:            project,
		Location:           location,
		PersistentResource: in.PersistentResourceRef.External,
	}
	in.PersistentResourceRef.External = id.String()
}

func CustomJobSpecWithRequired_FromProto(mapCtx *direct.MapContext, in *pb.CustomJobSpec) *krm.CustomJobSpecWithRequired {
	if in == nil {
		return nil
	}
	out := &krm.CustomJobSpecWithRequired{}
	if in.GetPersistentResourceId() != "" {
		out.PersistentResourceRef = &krm.AIPlatformPersistentResourceRef{External: in.GetPersistentResourceId()}
	}
	out.WorkerPoolSpecs = direct.Slice_FromProto(mapCtx, in.WorkerPoolSpecs, WorkerPoolSpecWithRequired_FromProto)
	out.Scheduling = Scheduling_FromProto(mapCtx, in.GetScheduling())
	if in.GetServiceAccount() != "" {
		out.ServiceAccountRef = &refsv1beta1.IAMServiceAccountRef{External: in.GetServiceAccount()}
	}
	if in.GetNetwork() != "" {
		out.NetworkRef = &krmcomputerefs.ComputeNetworkRef{External: in.GetNetwork()}
	}
	out.ReservedIPRanges = in.ReservedIpRanges
	out.PSCInterfaceConfig = PSCInterfaceConfigWithRequired_FromProto(mapCtx, in.GetPscInterfaceConfig())
	out.BaseOutputDirectory = GCSDestinationWithRequired_FromProto(mapCtx, in.GetBaseOutputDirectory())
	out.ProtectedArtifactLocationID = direct.LazyPtr(in.GetProtectedArtifactLocationId())
	if in.GetTensorboard() != "" {
		out.TensorboardRef = &krmvertexaiv1alpha1.VertexAITensorboardRef{External: in.GetTensorboard()}
	}
	out.EnableWebAccess = direct.LazyPtr(in.GetEnableWebAccess())
	out.EnableDashboardAccess = direct.LazyPtr(in.GetEnableDashboardAccess())
	if in.GetExperiment() != "" {
		out.ExperimentRef = &krm.VertexAIExperimentRef{External: in.GetExperiment()}
	}
	if in.GetExperimentRun() != "" {
		out.ExperimentRunRef = &krm.VertexAIExperimentRunRef{External: in.GetExperimentRun()}
	}

	if v := in.GetModels(); len(v) != 0 {
		for i := range v {
			out.ModelRefs = append(out.ModelRefs, krm.AIPlatformModelRef{External: v[i]})
		}
	}

	return out
}

func CustomJobSpecWithRequired_ToProto(mapCtx *direct.MapContext, in *krm.CustomJobSpecWithRequired) *pb.CustomJobSpec {
	if in == nil {
		return nil
	}
	out := &pb.CustomJobSpec{}
	out.PersistentResourceId = persistentResourceRefToID(in.PersistentResourceRef)
	out.WorkerPoolSpecs = direct.Slice_ToProto(mapCtx, in.WorkerPoolSpecs, WorkerPoolSpecWithRequired_ToProto)
	out.Scheduling = Scheduling_ToProto(mapCtx, in.Scheduling)
	if in.ServiceAccountRef != nil {
		out.ServiceAccount = in.ServiceAccountRef.External
	}
	if in.NetworkRef != nil {
		out.Network = in.NetworkRef.External
	}
	out.ReservedIpRanges = in.ReservedIPRanges
	out.PscInterfaceConfig = PSCInterfaceConfigWithRequired_ToProto(mapCtx, in.PSCInterfaceConfig)
	out.BaseOutputDirectory = GCSDestinationWithRequired_ToProto(mapCtx, in.BaseOutputDirectory)
	out.ProtectedArtifactLocationId = direct.ValueOf(in.ProtectedArtifactLocationID)
	if in.TensorboardRef != nil {
		out.Tensorboard = in.TensorboardRef.External
	}
	out.EnableWebAccess = direct.ValueOf(in.EnableWebAccess)
	out.EnableDashboardAccess = direct.ValueOf(in.EnableDashboardAccess)
	if in.ExperimentRef != nil {
		out.Experiment = in.ExperimentRef.External
	}
	if in.ExperimentRunRef != nil {
		out.ExperimentRun = in.ExperimentRunRef.External
	}

	if v := in.ModelRefs; len(v) != 0 {
		for i := range v {
			out.Models = append(out.Models, v[i].External)
		}
	}

	return out
}
