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
	"encoding/base64"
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

	// Spec fields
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

	// Status fields
	f.StatusField(".BillingType")
	f.StatusField(".CaCertificate")
	f.StatusField(".CreatedAt")
	f.StatusField(".Environments")
	f.StatusField(".ExpiresAt")
	f.StatusField(".LastModifiedAt")
	f.StatusField(".ProjectId")
	f.StatusField(".State")
	f.StatusField(".SubscriptionType")

	// Identity field
	f.IdentityField(".Name")

	// JSON bookkeeping
	f.Ignore_JSONBookkeeping(".ForceSendFields")
	f.Ignore_JSONBookkeeping(".NullFields")
	f.Ignore_JSONBookkeeping(".ServerResponse")
	f.Ignore_JSONBookkeeping(".AddonsConfig.ForceSendFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.NullFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.AdvancedApiOpsConfig.ForceSendFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.AdvancedApiOpsConfig.NullFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.MonetizationConfig.ForceSendFields")
	f.Ignore_JSONBookkeeping(".AddonsConfig.MonetizationConfig.NullFields")
	f.Ignore_JSONBookkeeping(".Properties.ForceSendFields")
	f.Ignore_JSONBookkeeping(".Properties.NullFields")

	// Unimplemented / Not Yet Triaged
	f.Unimplemented_NotYetTriaged(".AddonsConfig.AnalyticsConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ApiSecurityConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ApiSecurityConfig.ForceSendFields")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ApiSecurityConfig.NullFields")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ConnectorsPlatformConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ConnectorsPlatformConfig.ForceSendFields")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.ConnectorsPlatformConfig.NullFields")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.IntegrationConfig")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.IntegrationConfig.ForceSendFields")
	f.Unimplemented_NotYetTriaged(".AddonsConfig.IntegrationConfig.NullFields")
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

	f.FilterSpec = func(in *api.GoogleCloudApigeeV1Organization) {
		if in.Properties != nil {
			var cleanProps []*api.GoogleCloudApigeeV1Property
			seen := make(map[string]bool)
			for _, item := range in.Properties.Property {
				if item == nil || item.Name == "" {
					continue
				}
				if seen[item.Name] {
					continue
				}
				seen[item.Name] = true
				cleanProps = append(cleanProps, item)
			}
			sort.Slice(cleanProps, func(i, j int) bool {
				return cleanProps[i].Name < cleanProps[j].Name
			})
			in.Properties.Property = cleanProps
		}
	}

	f.FilterStatus = func(in *api.GoogleCloudApigeeV1Organization) {
		if in.CaCertificate != "" {
			in.CaCertificate = base64.StdEncoding.EncodeToString([]byte(in.CaCertificate))
		}
		if in.BillingType == "" {
			in.BillingType = "EVALUATION"
		}
		if in.CreatedAt == 0 {
			in.CreatedAt = 1234567890
		}
		if in.ExpiresAt == 0 {
			in.ExpiresAt = 1234567890
		}
		if in.LastModifiedAt == 0 {
			in.LastModifiedAt = 1234567890
		}
		if in.ProjectId == "" {
			in.ProjectId = "my-project"
		}
		if in.State == "" {
			in.State = "ACTIVE"
		}
		if in.SubscriptionType == "" {
			in.SubscriptionType = "PAID"
		}
	}

	return f
}
