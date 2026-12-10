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
	_ identity.IdentityV2 = &LoggingSettingIdentity{}
	_ identity.Resource   = &LoggingSetting{}
)

var (
	ProjectLoggingSettingIdentityFormat        = gcpurls.Template[LoggingSettingIdentity]("logging.googleapis.com", "projects/{project}/settings")
	FolderLoggingSettingIdentityFormat         = gcpurls.Template[LoggingSettingIdentity]("logging.googleapis.com", "folders/{folder}/settings")
	OrganizationLoggingSettingIdentityFormat   = gcpurls.Template[LoggingSettingIdentity]("logging.googleapis.com", "organizations/{organization}/settings")
	BillingAccountLoggingSettingIdentityFormat = gcpurls.Template[LoggingSettingIdentity]("logging.googleapis.com", "billingAccounts/{billingAccount}/settings")
)

// LoggingSettingIdentity is the identity of a GCP LoggingSetting resource.
// +k8s:deepcopy-gen=false
type LoggingSettingIdentity struct {
	Project        string
	Folder         string
	Organization   string
	BillingAccount string
}

func (i *LoggingSettingIdentity) String() string {
	if i.Project != "" {
		return ProjectLoggingSettingIdentityFormat.ToString(*i)
	}
	if i.Folder != "" {
		return FolderLoggingSettingIdentityFormat.ToString(*i)
	}
	if i.Organization != "" {
		return OrganizationLoggingSettingIdentityFormat.ToString(*i)
	}
	if i.BillingAccount != "" {
		return BillingAccountLoggingSettingIdentityFormat.ToString(*i)
	}
	return ""
}

func (i *LoggingSettingIdentity) FromExternal(ref string) error {
	if parsed, match, _ := ProjectLoggingSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := FolderLoggingSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := OrganizationLoggingSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := BillingAccountLoggingSettingIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	return fmt.Errorf("format of LoggingSetting external=%q was not known (use %s)", ref, ProjectLoggingSettingIdentityFormat.CanonicalForm())
}

func (i *LoggingSettingIdentity) Host() string {
	return ProjectLoggingSettingIdentityFormat.Host()
}

func (i *LoggingSettingIdentity) ParentString() string {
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

func getIdentityFromLoggingSettingSpec(ctx context.Context, reader client.Reader, obj *LoggingSetting) (*LoggingSettingIdentity, error) {
	specIdentity := &LoggingSettingIdentity{}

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

func (obj *LoggingSetting) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromLoggingSettingSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &LoggingSettingIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change LoggingSetting identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
