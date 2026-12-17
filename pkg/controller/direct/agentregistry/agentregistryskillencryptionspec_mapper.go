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

package agentregistry

import (
	pb "cloud.google.com/go/agentregistry/apiv1/agentregistrypb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/agentregistry/v1alpha1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func AgentRegistrySkillEncryptionSpecSpec_FromProto(mapCtx *direct.MapContext, in *pb.SkillEncryptionSpec) *krm.AgentRegistrySkillEncryptionSpecSpec {
	if in == nil {
		return nil
	}
	out := &krm.AgentRegistrySkillEncryptionSpecSpec{}
	if in.GetCryptoKeyName() != "" {
		out.CryptoKeyRef = &kmsv1beta1.KMSCryptoKeyRef{
			External: in.GetCryptoKeyName(),
		}
	}
	return out
}

func AgentRegistrySkillEncryptionSpecSpec_ToProto(mapCtx *direct.MapContext, in *krm.AgentRegistrySkillEncryptionSpecSpec) *pb.SkillEncryptionSpec {
	if in == nil {
		return nil
	}
	out := &pb.SkillEncryptionSpec{}
	if in.CryptoKeyRef != nil && in.CryptoKeyRef.External != "" {
		out.CryptoKeyName = in.CryptoKeyRef.External
	}
	return out
}

func AgentRegistrySkillEncryptionSpecObservedState_FromProto(mapCtx *direct.MapContext, in *pb.SkillEncryptionSpec) *krm.AgentRegistrySkillEncryptionSpecObservedState {
	if in == nil {
		return nil
	}
	out := &krm.AgentRegistrySkillEncryptionSpecObservedState{}
	out.CreateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetCreateTime())
	out.UpdateTime = direct.StringTimestamp_FromProto(mapCtx, in.GetUpdateTime())
	return out
}

func AgentRegistrySkillEncryptionSpecObservedState_ToProto(mapCtx *direct.MapContext, in *krm.AgentRegistrySkillEncryptionSpecObservedState) *pb.SkillEncryptionSpec {
	if in == nil {
		return nil
	}
	out := &pb.SkillEncryptionSpec{}
	out.CreateTime = direct.StringTimestamp_ToProto(mapCtx, in.CreateTime)
	out.UpdateTime = direct.StringTimestamp_ToProto(mapCtx, in.UpdateTime)
	return out
}
