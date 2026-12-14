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

package bigquery

import (
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigquery/v1alpha1"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	api "google.golang.org/api/bigquery/v2"
)

func BigQueryModelSpec_FromAPI(mapCtx *direct.MapContext, in *api.Model) *krm.BigQueryModelSpec {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryModelSpec{}
	out.Description = direct.LazyPtr(in.Description)
	out.FriendlyName = direct.LazyPtr(in.FriendlyName)
	out.Labels = in.Labels
	out.ExpirationTime = direct.LazyPtr(in.ExpirationTime)
	out.EncryptionConfiguration = EncryptionConfiguration_FromAPI(mapCtx, in.EncryptionConfiguration)
	return out
}

func BigQueryModelSpec_ToAPI(mapCtx *direct.MapContext, in *krm.BigQueryModelSpec) *api.Model {
	if in == nil {
		return nil
	}
	out := &api.Model{}
	out.Description = direct.ValueOf(in.Description)
	out.FriendlyName = direct.ValueOf(in.FriendlyName)
	out.Labels = in.Labels
	out.ExpirationTime = direct.ValueOf(in.ExpirationTime)
	out.EncryptionConfiguration = EncryptionConfiguration_ToAPI(mapCtx, in.EncryptionConfiguration)
	return out
}

func EncryptionConfiguration_FromAPI(mapCtx *direct.MapContext, in *api.EncryptionConfiguration) *krm.EncryptionConfiguration {
	if in == nil {
		return nil
	}
	out := &krm.EncryptionConfiguration{}
	if in.KmsKeyName != "" {
		out.KmsKeyRef = &kmsv1beta1.KMSCryptoKeyRef{External: in.KmsKeyName}
	}
	return out
}

func EncryptionConfiguration_ToAPI(mapCtx *direct.MapContext, in *krm.EncryptionConfiguration) *api.EncryptionConfiguration {
	if in == nil {
		return nil
	}
	out := &api.EncryptionConfiguration{}
	if in.KmsKeyRef != nil {
		out.KmsKeyName = in.KmsKeyRef.External
	}
	return out
}

func BigQueryModelStatus_FromAPI(mapCtx *direct.MapContext, in *api.Model) *krm.BigQueryModelStatus {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryModelStatus{}
	out.ObservedState = BigQueryModelObservedState_FromAPI(mapCtx, in)
	return out
}

func BigQueryModelStatus_ToAPI(mapCtx *direct.MapContext, in *krm.BigQueryModelStatus) *api.Model {
	if in == nil {
		return nil
	}
	out := &api.Model{}
	if in.ObservedState != nil {
		out.CreationTime = direct.ValueOf(in.ObservedState.CreationTime)
		out.LastModifiedTime = direct.ValueOf(in.ObservedState.LastModifiedTime)
		out.Location = direct.ValueOf(in.ObservedState.Location)
		out.ModelType = direct.ValueOf(in.ObservedState.ModelType)
		out.DefaultTrialId = direct.ValueOf(in.ObservedState.DefaultTrialID)
		out.OptimalTrialIds = in.ObservedState.OptimalTrialIDs
		out.Etag = direct.ValueOf(in.ObservedState.Etag)
	}
	return out
}

func BigQueryModelObservedState_FromAPI(mapCtx *direct.MapContext, in *api.Model) *krm.BigQueryModelObservedState {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryModelObservedState{}
	out.CreationTime = direct.LazyPtr(in.CreationTime)
	out.LastModifiedTime = direct.LazyPtr(in.LastModifiedTime)
	out.Location = direct.LazyPtr(in.Location)
	out.ModelType = direct.LazyPtr(in.ModelType)
	out.DefaultTrialID = direct.LazyPtr(in.DefaultTrialId)
	out.OptimalTrialIDs = in.OptimalTrialIds
	out.Etag = direct.LazyPtr(in.Etag)
	return out
}
