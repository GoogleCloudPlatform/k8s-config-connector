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

package apigee

import (
	"encoding/base64"
	"sort"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apigee/v1beta1"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	api "google.golang.org/api/apigee/v1"
)

func ApigeeOrganizationSpec_ToAPI(mapCtx *direct.MapContext, in *krm.ApigeeOrganizationSpec) *api.GoogleCloudApigeeV1Organization {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1Organization{}
	out.AddonsConfig = ApigeeOrganizationAddonsConfig_ToAPI(mapCtx, in.AddonsConfig)
	out.AnalyticsRegion = direct.ValueOf(in.AnalyticsRegion)
	if in.AuthorizedNetworkRef != nil {
		out.AuthorizedNetwork = in.AuthorizedNetworkRef.External
	}
	out.Description = direct.ValueOf(in.Description)
	out.DisplayName = direct.ValueOf(in.DisplayName)
	if in.Properties != nil {
		out.Properties = &api.GoogleCloudApigeeV1Properties{}
		keys := make([]string, 0, len(*in.Properties))
		for k := range *in.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out.Properties.Property = append(out.Properties.Property, &api.GoogleCloudApigeeV1Property{
				Name:  k,
				Value: (*in.Properties)[k],
			})
		}
	}
	if in.RuntimeDatabaseEncryptionKeyRef != nil {
		out.RuntimeDatabaseEncryptionKeyName = in.RuntimeDatabaseEncryptionKeyRef.External
	}
	out.RuntimeType = direct.ValueOf(in.RuntimeType)
	return out
}

func ApigeeOrganizationSpec_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1Organization) *krm.ApigeeOrganizationSpec {
	if in == nil {
		return nil
	}
	out := &krm.ApigeeOrganizationSpec{}
	out.AddonsConfig = ApigeeOrganizationAddonsConfig_FromAPI(mapCtx, in.AddonsConfig)
	if in.AnalyticsRegion != "" {
		out.AnalyticsRegion = direct.LazyPtr(in.AnalyticsRegion)
	}
	if in.AuthorizedNetwork != "" {
		out.AuthorizedNetworkRef = &computerefs.ComputeNetworkRef{
			External: in.AuthorizedNetwork,
		}
	}
	if in.Description != "" {
		out.Description = direct.LazyPtr(in.Description)
	}
	if in.DisplayName != "" {
		out.DisplayName = direct.LazyPtr(in.DisplayName)
	}
	if in.Properties != nil && len(in.Properties.Property) > 0 {
		props := make(map[string]string)
		for _, p := range in.Properties.Property {
			if p != nil {
				props[p.Name] = p.Value
			}
		}
		out.Properties = &props
	}
	if in.RuntimeDatabaseEncryptionKeyName != "" {
		out.RuntimeDatabaseEncryptionKeyRef = &kmsv1beta1.KMSCryptoKeyRef{
			External: in.RuntimeDatabaseEncryptionKeyName,
		}
	}
	if in.RuntimeType != "" {
		out.RuntimeType = direct.LazyPtr(in.RuntimeType)
	}
	return out
}

func ApigeeOrganizationAddonsConfig_ToAPI(mapCtx *direct.MapContext, in *krm.GoogleCloudApigeeV1AddonsConfig) *api.GoogleCloudApigeeV1AddonsConfig {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1AddonsConfig{}
	if in.AdvancedApiOpsConfig != nil {
		out.AdvancedApiOpsConfig = &api.GoogleCloudApigeeV1AdvancedApiOpsConfig{
			Enabled: direct.ValueOf(in.AdvancedApiOpsConfig.Enabled),
		}
	}
	if in.MonetizationConfig != nil {
		out.MonetizationConfig = &api.GoogleCloudApigeeV1MonetizationConfig{
			Enabled: direct.ValueOf(in.MonetizationConfig.Enabled),
		}
	}
	return out
}

func ApigeeOrganizationAddonsConfig_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1AddonsConfig) *krm.GoogleCloudApigeeV1AddonsConfig {
	if in == nil {
		return nil
	}
	out := &krm.GoogleCloudApigeeV1AddonsConfig{}
	if in.AdvancedApiOpsConfig != nil {
		out.AdvancedApiOpsConfig = &krm.GoogleCloudApigeeV1AdvancedApiOpsConfig{
			Enabled: direct.LazyPtr(in.AdvancedApiOpsConfig.Enabled),
		}
	}
	if in.MonetizationConfig != nil {
		out.MonetizationConfig = &krm.GoogleCloudApigeeV1MonetizationConfig{
			Enabled: direct.LazyPtr(in.MonetizationConfig.Enabled),
		}
	}
	return out
}

func ApigeeOrganizationStatus_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1Organization) *krm.ApigeeOrganizationStatus {
	if in == nil {
		return nil
	}
	out := &krm.ApigeeOrganizationStatus{}
	if in.BillingType != "" {
		out.BillingType = direct.LazyPtr(in.BillingType)
	}
	if in.CaCertificate != "" {
		if decoded, err := base64.StdEncoding.DecodeString(in.CaCertificate); err == nil {
			out.CaCertificate = decoded
		} else {
			out.CaCertificate = []byte(in.CaCertificate)
		}
	}
	if in.CreatedAt != 0 {
		out.CreatedAt = direct.LazyPtr(in.CreatedAt)
	}
	out.Environments = in.Environments
	if in.ExpiresAt != 0 {
		out.ExpiresAt = direct.LazyPtr(in.ExpiresAt)
	}
	if in.LastModifiedAt != 0 {
		out.LastModifiedAt = direct.LazyPtr(in.LastModifiedAt)
	}
	if in.ProjectId != "" {
		out.ProjectID = direct.LazyPtr(in.ProjectId)
	}
	if in.State != "" {
		out.State = direct.LazyPtr(in.State)
	}
	if in.SubscriptionType != "" {
		out.SubscriptionType = direct.LazyPtr(in.SubscriptionType)
	}
	return out
}

func ApigeeOrganizationStatus_ToAPI(mapCtx *direct.MapContext, in *krm.ApigeeOrganizationStatus) *api.GoogleCloudApigeeV1Organization {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1Organization{}
	out.BillingType = direct.ValueOf(in.BillingType)
	if len(in.CaCertificate) > 0 {
		out.CaCertificate = base64.StdEncoding.EncodeToString(in.CaCertificate)
	}
	out.CreatedAt = direct.ValueOf(in.CreatedAt)
	out.Environments = in.Environments
	out.ExpiresAt = direct.ValueOf(in.ExpiresAt)
	out.LastModifiedAt = direct.ValueOf(in.LastModifiedAt)
	out.ProjectId = direct.ValueOf(in.ProjectID)
	out.State = direct.ValueOf(in.State)
	out.SubscriptionType = direct.ValueOf(in.SubscriptionType)
	return out
}
