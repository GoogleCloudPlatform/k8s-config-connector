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
	"sort"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/apigee/v1beta1"
	computerefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/refs"
	kmsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/kms/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	api "google.golang.org/api/apigee/v1"
)

func ApigeeOrganizationSpec_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1Organization) *krm.ApigeeOrganizationSpec {
	if in == nil {
		return nil
	}
	out := &krm.ApigeeOrganizationSpec{}
	out.AddonsConfig = ApigeeOrganization_GoogleCloudApigeeV1AddonsConfig_FromAPI(mapCtx, in.AddonsConfig)
	out.AnalyticsRegion = in.AnalyticsRegion
	out.AuthorizedNetworkRef = ApigeeOrganizationSpec_AuthorizedNetworkRef_FromAPI(mapCtx, in.AuthorizedNetwork)
	out.Description = direct.LazyPtr(in.Description)
	out.DisplayName = direct.LazyPtr(in.DisplayName)
	out.Properties = ApigeeOrganizationProperties_FromAPI(mapCtx, in.Properties)
	out.RuntimeDatabaseEncryptionKeyRef = ApigeeOrganizationSpec_RuntimeDatabaseEncryptionKeyRef_FromAPI(mapCtx, in.RuntimeDatabaseEncryptionKeyName)
	out.RuntimeType = in.RuntimeType
	return out
}

func ApigeeOrganizationSpec_ToAPI(mapCtx *direct.MapContext, in *krm.ApigeeOrganizationSpec) *api.GoogleCloudApigeeV1Organization {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1Organization{}
	out.AddonsConfig = ApigeeOrganization_GoogleCloudApigeeV1AddonsConfig_ToAPI(mapCtx, in.AddonsConfig)
	out.AnalyticsRegion = in.AnalyticsRegion
	out.AuthorizedNetwork = ApigeeOrganizationSpec_AuthorizedNetworkRef_ToAPI(mapCtx, in.AuthorizedNetworkRef)
	out.Description = direct.ValueOf(in.Description)
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Properties = ApigeeOrganizationProperties_ToAPI(mapCtx, in.Properties)
	out.RuntimeDatabaseEncryptionKeyName = ApigeeOrganizationSpec_RuntimeDatabaseEncryptionKeyRef_ToAPI(mapCtx, in.RuntimeDatabaseEncryptionKeyRef)
	out.RuntimeType = in.RuntimeType
	return out
}

func ApigeeOrganizationSpec_AuthorizedNetworkRef_FromAPI(mapCtx *direct.MapContext, in string) *computerefs.ComputeNetworkRef {
	if in == "" {
		return nil
	}
	return &computerefs.ComputeNetworkRef{External: in}
}

func ApigeeOrganizationSpec_AuthorizedNetworkRef_ToAPI(mapCtx *direct.MapContext, in *computerefs.ComputeNetworkRef) string {
	if in == nil {
		return ""
	}
	return in.External
}

func ApigeeOrganizationSpec_RuntimeDatabaseEncryptionKeyRef_FromAPI(mapCtx *direct.MapContext, in string) *kmsv1beta1.KMSCryptoKeyRef {
	if in == "" {
		return nil
	}
	return &kmsv1beta1.KMSCryptoKeyRef{External: in}
}

func ApigeeOrganizationSpec_RuntimeDatabaseEncryptionKeyRef_ToAPI(mapCtx *direct.MapContext, in *kmsv1beta1.KMSCryptoKeyRef) string {
	if in == nil {
		return ""
	}
	return in.External
}

func ApigeeOrganizationProperties_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1Properties) map[string]string {
	if in == nil {
		return nil
	}
	if len(in.Property) == 0 {
		return nil
	}
	out := make(map[string]string, len(in.Property))
	for _, prop := range in.Property {
		if prop != nil {
			out[prop.Name] = prop.Value
		}
	}
	return out
}

func ApigeeOrganizationProperties_ToAPI(mapCtx *direct.MapContext, in map[string]string) *api.GoogleCloudApigeeV1Properties {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1Properties{}
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out.Property = append(out.Property, &api.GoogleCloudApigeeV1Property{
			Name:  k,
			Value: in[k],
		})
	}
	return out
}

func ApigeeOrganization_GoogleCloudApigeeV1AddonsConfig_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1AddonsConfig) *krm.GoogleCloudApigeeV1AddonsConfig {
	if in == nil {
		return nil
	}
	out := &krm.GoogleCloudApigeeV1AddonsConfig{}
	out.AdvancedApiOpsConfig = ApigeeOrganization_GoogleCloudApigeeV1AdvancedApiOpsConfig_FromAPI(mapCtx, in.AdvancedApiOpsConfig)
	out.MonetizationConfig = ApigeeOrganization_GoogleCloudApigeeV1MonetizationConfig_FromAPI(mapCtx, in.MonetizationConfig)
	return out
}

func ApigeeOrganization_GoogleCloudApigeeV1AddonsConfig_ToAPI(mapCtx *direct.MapContext, in *krm.GoogleCloudApigeeV1AddonsConfig) *api.GoogleCloudApigeeV1AddonsConfig {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1AddonsConfig{}
	out.AdvancedApiOpsConfig = ApigeeOrganization_GoogleCloudApigeeV1AdvancedApiOpsConfig_ToAPI(mapCtx, in.AdvancedApiOpsConfig)
	out.MonetizationConfig = ApigeeOrganization_GoogleCloudApigeeV1MonetizationConfig_ToAPI(mapCtx, in.MonetizationConfig)
	return out
}

func ApigeeOrganization_GoogleCloudApigeeV1AdvancedApiOpsConfig_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1AdvancedApiOpsConfig) *krm.GoogleCloudApigeeV1AdvancedApiOpsConfig {
	if in == nil {
		return nil
	}
	out := &krm.GoogleCloudApigeeV1AdvancedApiOpsConfig{}
	out.Enabled = direct.LazyPtr(in.Enabled)
	return out
}

func ApigeeOrganization_GoogleCloudApigeeV1AdvancedApiOpsConfig_ToAPI(mapCtx *direct.MapContext, in *krm.GoogleCloudApigeeV1AdvancedApiOpsConfig) *api.GoogleCloudApigeeV1AdvancedApiOpsConfig {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1AdvancedApiOpsConfig{}
	out.Enabled = direct.ValueOf(in.Enabled)
	return out
}

func ApigeeOrganization_GoogleCloudApigeeV1MonetizationConfig_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1MonetizationConfig) *krm.GoogleCloudApigeeV1MonetizationConfig {
	if in == nil {
		return nil
	}
	out := &krm.GoogleCloudApigeeV1MonetizationConfig{}
	out.Enabled = direct.LazyPtr(in.Enabled)
	return out
}

func ApigeeOrganization_GoogleCloudApigeeV1MonetizationConfig_ToAPI(mapCtx *direct.MapContext, in *krm.GoogleCloudApigeeV1MonetizationConfig) *api.GoogleCloudApigeeV1MonetizationConfig {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1MonetizationConfig{}
	out.Enabled = direct.ValueOf(in.Enabled)
	return out
}

func ApigeeOrganizationStatus_FromAPI(mapCtx *direct.MapContext, in *api.GoogleCloudApigeeV1Organization) *krm.ApigeeOrganizationStatus {
	if in == nil {
		return nil
	}
	out := &krm.ApigeeOrganizationStatus{}
	out.BillingType = direct.LazyPtr(in.BillingType)
	if in.CaCertificate != "" {
		out.CaCertificate = []byte(in.CaCertificate)
	}
	out.CreatedAt = direct.LazyPtr(in.CreatedAt)
	out.Environments = in.Environments
	out.ExpiresAt = direct.LazyPtr(in.ExpiresAt)
	out.LastModifiedAt = direct.LazyPtr(in.LastModifiedAt)
	out.ProjectID = direct.LazyPtr(in.ProjectId)
	out.State = direct.LazyPtr(in.State)
	out.SubscriptionType = direct.LazyPtr(in.SubscriptionType)
	return out
}

func ApigeeOrganizationStatus_ToAPI(mapCtx *direct.MapContext, in *krm.ApigeeOrganizationStatus) *api.GoogleCloudApigeeV1Organization {
	if in == nil {
		return nil
	}
	out := &api.GoogleCloudApigeeV1Organization{}
	out.BillingType = direct.ValueOf(in.BillingType)
	if in.CaCertificate != nil {
		out.CaCertificate = string(in.CaCertificate)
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
