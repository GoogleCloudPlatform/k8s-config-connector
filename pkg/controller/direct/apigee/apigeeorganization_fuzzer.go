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
// proto.message: google.golang.org/api/apigee/v1.GoogleCloudApigeeV1Organization
// api.group: apigee.cnrm.cloud.google.com

package apigee

import (
	"sort"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/fuzztesting"
	api "google.golang.org/api/apigee/v1"
)

func init() {
	fuzztesting.RegisterKRMFuzzer_NoProto(apigeeOrganizationFuzzer())
}

func apigeeOrganizationFuzzer() fuzztesting.KRMFuzzer_NoProto {
	f := fuzztesting.NewKRMTypedFuzzer_NoProto(&api.GoogleCloudApigeeV1Organization{},
		ApigeeOrganizationSpec_FromAPI, ApigeeOrganizationSpec_ToAPI,
		ApigeeOrganizationStatus_FromAPI, ApigeeOrganizationStatus_ToAPI,
	)

	// Field Comparison & Mapping Status:
	//
	// KRM Spec Fields:
	// - spec.resourceID                          -> Resource name in URL / acquisition only (Identity)
	// - spec.projectRef                          -> Project parent reference in URL (Identity)
	// - spec.addonsConfig.advancedApiOpsConfig   -> Maps to .AddonsConfig.AdvancedApiOpsConfig (SpecField)
	// - spec.addonsConfig.monetizationConfig     -> Maps to .AddonsConfig.MonetizationConfig (SpecField)
	// - spec.analyticsRegion                     -> Maps to .AnalyticsRegion (SpecField)
	// - spec.authorizedNetworkRef                -> Maps to .AuthorizedNetwork (SpecField)
	// - spec.description                         -> Maps to .Description (SpecField)
	// - spec.displayName                         -> Maps to .DisplayName (SpecField)
	// - spec.properties                          -> Maps to .Properties (SpecField)
	// - spec.runtimeDatabaseEncryptionKeyRef     -> Maps to .RuntimeDatabaseEncryptionKeyName (SpecField)
	// - spec.runtimeType                         -> Maps to .RuntimeType (SpecField)
	//
	// KRM Status Fields:
	// - status.conditions                        -> Standard KCC conditions, not part of GCP API
	// - status.observedGeneration                -> Standard KCC observed generation, not part of GCP API
	// - status.externalRef                       -> Standard KCC external reference, not part of GCP API
	// - status.observedState                     -> Empty placeholder, not used in brownfield Status mapping
	// - status.billingType                       -> Maps to .BillingType (StatusField)
	// - status.caCertificate                     -> Maps to .CaCertificate (StatusField)
	// - status.createdAt                         -> Maps to .CreatedAt (StatusField)
	// - status.environments                      -> Maps to .Environments (StatusField)
	// - status.expiresAt                         -> Maps to .ExpiresAt (StatusField)
	// - status.lastModifiedAt                    -> Maps to .LastModifiedAt (StatusField)
	// - status.projectId                         -> Maps to .ProjectId (StatusField)
	// - status.state                             -> Maps to .State (StatusField)
	// - status.subscriptionType                  -> Maps to .SubscriptionType (StatusField)
	//
	// Untriaged / Unimplemented API Fields:
	// - .AddonsConfig.AnalyticsConfig            -> Not implemented in v1beta1 (used in environment addons)
	// - .AddonsConfig.ApiSecurityConfig          -> Not yet implemented in v1beta1
	// - .AddonsConfig.ConnectorsPlatformConfig   -> Not yet implemented in v1beta1
	// - .AddonsConfig.IntegrationConfig          -> Not yet implemented in v1beta1
	// - .ApiConsumerDataEncryptionKeyName        -> Not yet implemented in v1beta1
	// - .ApiConsumerDataLocation                 -> Not yet implemented in v1beta1
	// - .ApigeeProjectId                         -> Output-only PSC ID, not yet implemented in v1beta1
	// - .Attributes                              -> Not used by Apigee
	// - .CaCertificates                          -> Plural CA cert list, not in v1beta1
	// - .ControlPlaneEncryptionKeyName           -> Not yet implemented in v1beta1
	// - .CustomerName                            -> Not used by Apigee
	// - .DisableVpcPeering                       -> Not yet implemented in v1beta1
	// - .NetworkEgressRestricted                 -> Not yet implemented in v1beta1
	// - .PortalDisabled                          -> Not yet implemented in v1beta1
	// - .SubscriptionPlan                        -> Not yet implemented in v1beta1
	// - .Type                                    -> Not used by Apigee

	f.SpecField(".AddonsConfig")
	f.SpecField(".AddonsConfig.AdvancedApiOpsConfig")
	f.SpecField(".AddonsConfig.MonetizationConfig")
	f.SpecField(".AnalyticsRegion")
	f.SpecField(".AuthorizedNetwork")
	f.SpecField(".Description")
	f.SpecField(".DisplayName")
	f.SpecField(".Properties")
	f.SpecField(".RuntimeDatabaseEncryptionKeyName")
	f.SpecField(".RuntimeType")

	f.StatusField(".BillingType")
	f.StatusField(".CaCertificate")
	f.StatusField(".CreatedAt")
	f.StatusField(".Environments")
	f.StatusField(".ExpiresAt")
	f.StatusField(".LastModifiedAt")
	f.StatusField(".ProjectId")
	f.StatusField(".State")
	f.StatusField(".SubscriptionType")

	f.IdentityField(".Name")

	f.Unimplemented_NotYetTriaged(".AddonsConfig.AnalyticsConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ApiSecurityConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ConnectorsPlatformConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.IntegrationConfig")
	f.Unimplemented_NotYetTriaged(".ApiConsumerDataEncryptionKeyName")
	f.Unimplemented_NotYetTriaged(".ApiConsumerDataLocation")
	f.Unimplemented_NotYetTriaged(".ApigeeProjectId")
	f.Unimplemented_NotYetTriaged(".Attributes")
	f.Unimplemented_NotYetTriaged(".CaCertificates")
	f.Unimplemented_NotYetTriaged(".ControlPlaneEncryptionKeyName")
	f.Unimplemented_NotYetTriaged(".CustomerName")
	f.Unimplemented_NotYetTriaged(".DisableVpcPeering")
	f.Unimplemented_NotYetTriaged(".NetworkEgressRestricted")
	f.Unimplemented_NotYetTriaged(".PortalDisabled")
	f.Unimplemented_NotYetTriaged(".SubscriptionPlan")
	f.Unimplemented_NotYetTriaged(".Type")

	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")
	f.Ignore_JSONBookkeeping(".AddonsConfig.ForceSendFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.NullFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.ServerResponse")
	f.Ignore_JSONBookkeeping(".AddonsConfig.AdvancedApiOpsConfig.ForceSendFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.AdvancedApiOpsConfig.NullFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.MonetizationConfig.ForceSendFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.MonetizationConfig.NullFields")
	f.Ignore_JSONBookkeeping(".Properties.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Properties.NullFields")
	f.Ignore_JSONBookkeeping(".Properties.Property[].ForceSendFields")
	f.Ignore_JSONBookkeeping(".Properties.Property[].NullFields")

	f.FilterSpec = func(in *api.GoogleCloudApigeeV1Organization) {
		if in.Properties != nil {
			var cleanProps []*api.GoogleCloudApigeeV1Property
			seen := make(map[string]bool)
			for _, p := range in.Properties.Property {
				if p == nil {
					continue
				}
				if seen[p.Name] {
					continue
				}
				seen[p.Name] = true
				cleanProps = append(cleanProps, p)
			}
			sort.Slice(cleanProps, func(i, j int) bool {
				return cleanProps[i].Name < cleanProps[j].Name
			})
			if len(cleanProps) == 0 {
				in.Properties = nil
			} else {
				in.Properties.Property = cleanProps
			}
		}
	}

	return f
}
