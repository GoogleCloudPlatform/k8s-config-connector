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

package v1alpha1

import (
	"context"
	"fmt"

	billingv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billing/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &LoggingCMEKSettingIdentity{}
	_ identity.Resource   = &LoggingCMEKSetting{}
)

var (
	ProjectLoggingCMEKSettingIdentityFormat        = gcpurls.Template[LoggingCMEKSettingIdentity]("logging.googleapis.com", "projects/{project}/cmekSettings")
	FolderLoggingCMEKSettingIdentityFormat         = gcpurls.Template[LoggingCMEKSettingIdentity]("logging.googleapis.com", "folders/{folder}/cmekSettings")
	OrganizationLoggingCMEKSettingIdentityFormat   = gcpurls.Template[LoggingCMEKSettingIdentity]("logging.googleapis.com", "organizations/{organization}/cmekSettings")
	BillingAccountLoggingCMEKSettingIdentityFormat = gcpurls.Template[LoggingCMEKSettingIdentity]("logging.googleapis.com", "billingAccounts/{billingAccount}/cmekSettings")
)

// LoggingCMEKSettingIdentity is the identity of a GCP LoggingCMEKSetting resource.
// +k8s:deepcopy-gen=false
type LoggingCMEKSettingIdentity struct {
	Project        string
	Folder         string
	Organization   string
	BillingAccount string
}

func (i *LoggingCMEKSettingIdentity) String() string {
	if i.Project != "" {
		return ProjectLoggingCMEKSettingIdentityFormat.ToString(*i)
	}
	if i.Folder != "" {
		return FolderLoggingCMEKSettingIdentityFormat.ToString(*i)
	}
	if i.Organization != "" {
		return OrganizationLoggingCMEKSettingIdentityFormat.ToString(*i)
	}
	if i.BillingAccount != "" {
		return BillingAccountLoggingCMEKSettingIdentityFormat.ToString(*i)
	}
	return ""
}

func (i *LoggingCMEKSettingIdentity) FromExternal(ref string) error {
	if parsed, match, _ := ProjectLoggingCMEKSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := FolderLoggingCMEKSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := OrganizationLoggingCMEKSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := BillingAccountLoggingCMEKSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	return fmt.Errorf("format of LoggingCMEKSetting external=%q was not known (use %s)", ref, ProjectLoggingCMEKSettingIdentityFormat.CanonicalForm())
}

func (i *LoggingCMEKSettingIdentity) Host() string {
	return ProjectLoggingCMEKSettingIdentityFormat.Host()
}

func (i *LoggingCMEKSettingIdentity) ParentString() string {
	if i.Project != "" {
		return "projects/" + i.Project
	}
	if i.Folder != "" {
		return "folders/" + i.Folder
	}
	if i.Organization != "" {
		return "organizations/" + i.Organization
	}
	if i.BillingAccount != "" {
		return "billingAccounts/" + i.BillingAccount
	}
	return ""
}

func getIdentityFromLoggingCMEKSettingSpec(ctx context.Context, reader client.Reader, obj *LoggingCMEKSetting) (*LoggingCMEKSettingIdentity, error) {
	specIdentity := &LoggingCMEKSettingIdentity{}

	parentCount := 0
	if obj.Spec.ProjectRef != nil {
		parentCount++
	}
	if obj.Spec.FolderRef != nil {
		parentCount++
	}
	if obj.Spec.OrganizationRef != nil {
		parentCount++
	}
	if obj.Spec.BillingAccountRef != nil {
		parentCount++
	}
	if parentCount > 1 {
		return nil, fmt.Errorf("at most one of spec.projectRef, spec.folderRef, spec.organizationRef, spec.billingAccountRef can be set")
	}

	if obj.Spec.ProjectRef != nil {
		projectID, err := refsv1beta1.ResolveProjectID(ctx, reader, obj)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve project: %w", err)
		}
		specIdentity.Project = projectID
	} else if obj.Spec.FolderRef != nil {
		folder, err := refsv1beta1.ResolveFolder(ctx, reader, obj, obj.Spec.FolderRef)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve folder: %w", err)
		}
		specIdentity.Folder = folder.FolderID
	} else if obj.Spec.OrganizationRef != nil {
		org, err := refsv1beta1.ResolveOrganization(ctx, reader, obj, obj.Spec.OrganizationRef)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve organization: %w", err)
		}
		specIdentity.Organization = org.OrganizationID
	} else if obj.Spec.BillingAccountRef != nil {
		if err := obj.Spec.BillingAccountRef.Normalize(ctx, reader, obj.GetNamespace()); err != nil {
			return nil, fmt.Errorf("resolving spec.billingAccountRef: %w", err)
		}
		billingIdentity := &billingv1alpha1.BillingAccountIdentity{}
		if err := billingIdentity.FromExternal(obj.Spec.BillingAccountRef.External); err != nil {
			return nil, fmt.Errorf("parsing spec.billingAccountRef external=%q: %w", obj.Spec.BillingAccountRef.External, err)
		}
		specIdentity.BillingAccount = billingIdentity.BillingAccount
	} else {
		projectID, err := refsv1beta1.ResolveProjectID(ctx, reader, obj)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve project: %w", err)
		}
		specIdentity.Project = projectID
	}

	return specIdentity, nil
}

func (obj *LoggingCMEKSetting) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromLoggingCMEKSettingSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &LoggingCMEKSettingIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change LoggingCMEKSetting identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
