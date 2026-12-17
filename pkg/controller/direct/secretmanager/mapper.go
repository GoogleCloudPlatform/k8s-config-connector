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

package secretmanager

import (
	"strconv"

	pb "cloud.google.com/go/secretmanager/apiv1/secretmanagerpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/secretmanager/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func SecretManagerSecretStatusObservedState_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Secret) *krm.SecretManagerSecretObservedState {
	return SecretManagerSecretStatusObservedState_FromProto(mapCtx, in)
}

func SecretManagerSecretObservedState_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Secret) *krm.SecretManagerSecretObservedState {
	if in == nil {
		return nil
	}
	out := &krm.SecretManagerSecretObservedState{}
	out.VersionAliases = MapStringInt64_ToMapStringString(mapCtx, in.VersionAliases)
	return out
}

func SecretManagerSecretObservedState_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.SecretManagerSecretObservedState) *pb.Secret {
	if in == nil {
		return nil
	}
	out := &pb.Secret{}
	out.VersionAliases = MapStringString_ToMapStringInt64(mapCtx, in.VersionAliases)
	return out
}

func CustomerManagedEncryption_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.CustomerManagedEncryption) *krm.CustomerManagedEncryption {
	return CustomerManagedEncryption_FromProto(mapCtx, in)
}

func CustomerManagedEncryption_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.CustomerManagedEncryption) *pb.CustomerManagedEncryption {
	return CustomerManagedEncryption_ToProto(mapCtx, in)
}

func Replication_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Replication) *krm.Replication {
	return Replication_FromProto(mapCtx, in)
}

func Replication_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.Replication) *pb.Replication {
	return Replication_ToProto(mapCtx, in)
}

func SecretManagerSecretSpec_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Secret) *krm.SecretManagerSecretSpec {
	if in == nil {
		return nil
	}
	out := &krm.SecretManagerSecretSpec{}
	out.Replication = Replication_v1beta1_FromProto(mapCtx, in.GetReplication())
	out.ExpireTime = direct.StringTimestamp_FromProto(mapCtx, in.GetExpireTime())
	out.Rotation = Rotation_v1beta1_FromProto(mapCtx, in.GetRotation())
	if in.VersionAliases != nil {
		out.VersionAliases = make(map[string]string)
		for k, v := range in.VersionAliases {
			out.VersionAliases[k] = strconv.FormatInt(v, 10)
		}
	}
	out.Annotations = in.Annotations
	out.Labels = in.Labels
	return out
}

func SecretManagerSecretSpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.SecretManagerSecretSpec) *pb.Secret {
	return SecretManagerSecretSpec_ToProto(mapCtx, in)
}

func Topic_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Topic) *krm.Topic {
	return Topic_FromProto(mapCtx, in)
}

func Topic_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.Topic) *pb.Topic {
	return Topic_ToProto(mapCtx, in)
}

func SecretManagerSecretSpec_FromProto(mapCtx *direct.MapContext, in *pb.Secret) *krm.SecretManagerSecretSpec {
	return SecretManagerSecretSpec_v1beta1_FromProto(mapCtx, in)
}

var (
	Replication_Automatic_FromProto                   = Replication_Automatic_v1beta1_FromProto
	Replication_Automatic_ToProto                     = Replication_Automatic_v1beta1_ToProto
	Replication_UserManaged_FromProto                 = Replication_UserManaged_v1beta1_FromProto
	Replication_UserManaged_ToProto                   = Replication_UserManaged_v1beta1_ToProto
	Rotation_FromProto                                = Rotation_v1beta1_FromProto
	Rotation_ToProto                                  = Rotation_v1beta1_ToProto
	CustomerManagedEncryptionStatus_FromProto         = CustomerManagedEncryptionStatus_v1beta1_FromProto
	CustomerManagedEncryptionStatus_ToProto           = CustomerManagedEncryptionStatus_v1beta1_ToProto
	ReplicationStatus_FromProto                       = ReplicationStatus_v1beta1_FromProto
	ReplicationStatus_ToProto                         = ReplicationStatus_v1beta1_ToProto
	SecretManagerSecretVersionObservedState_FromProto = SecretManagerSecretVersionObservedState_v1beta1_FromProto
	SecretManagerSecretVersionObservedState_ToProto   = SecretManagerSecretVersionObservedState_v1beta1_ToProto
	SecretManagerSecretVersionSpec_FromProto          = SecretManagerSecretVersionSpec_v1beta1_FromProto
	SecretManagerSecretVersionSpec_ToProto            = SecretManagerSecretVersionSpec_v1beta1_ToProto
	SecretVersion_FromProto                           = SecretVersion_v1beta1_FromProto
	SecretVersion_ToProto                             = SecretVersion_v1beta1_ToProto
)
