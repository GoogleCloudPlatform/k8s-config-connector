// Copyright 2025 Google LLC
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

package v1beta1

import (
	"context"
	"fmt"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &ApigeeOrganizationIdentity{}
	_ identity.Resource   = &ApigeeOrganization{}
)

var ApigeeOrganizationIdentityFormat = gcpurls.Template[ApigeeOrganizationIdentity]("apigee.googleapis.com", "organizations/{organization}")

const (
	ApigeeOrganizationIDToken   = "organizations"
	ApigeeOrganizationURLFormat = ApigeeOrganizationIDToken + "/{{organizationID}}"
)

// ApigeeOrganizationIdentity is the identity of a GCP ApigeeOrganization resource.
// +k8s:deepcopy-gen=false
type ApigeeOrganizationIdentity struct {
	Organization string
}

func (i *ApigeeOrganizationIdentity) String() string {
	return ApigeeOrganizationIdentityFormat.ToString(*i)
}

func (i *ApigeeOrganizationIdentity) FromExternal(ref string) error {
	parsed, match, err := ApigeeOrganizationIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of ApigeeOrganization external=%q was not known (use %s): %w", ref, ApigeeOrganizationIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of ApigeeOrganization external=%q was not known (use %s)", ref, ApigeeOrganizationIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *ApigeeOrganizationIdentity) Host() string {
	return ApigeeOrganizationIdentityFormat.Host()
}

func (i *ApigeeOrganizationIdentity) ParentString() string {
	return ""
}

func (i *ApigeeOrganizationIdentity) ID() string {
	return i.Organization
}

func getIdentityFromApigeeOrganizationSpec(ctx context.Context, reader client.Reader, obj *ApigeeOrganization) (*ApigeeOrganizationIdentity, error) {
	// First check spec.resourceID if specified.
	resourceID := common.ValueOf(obj.Spec.ResourceID)
	if resourceID != "" {
		resourceID = strings.TrimPrefix(resourceID, "organizations/")
		return &ApigeeOrganizationIdentity{
			Organization: resourceID,
		}, nil
	}

	// In GCP Apigee, the organization name matches the GCP project ID.
	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	return &ApigeeOrganizationIdentity{
		Organization: projectID,
	}, nil
}

func (obj *ApigeeOrganization) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromApigeeOrganizationSpec(ctx, reader, obj)
	if err != nil {
		// If spec resolution fails (e.g. reader is nil) but status has identity, use status
		externalRef := common.ValueOf(obj.Status.ExternalRef)
		if externalRef == "" && obj.Status.ProjectID != nil && *obj.Status.ProjectID != "" {
			externalRef = "organizations/" + *obj.Status.ProjectID
		}
		if externalRef != "" {
			statusIdentity := &ApigeeOrganizationIdentity{}
			if err := statusIdentity.FromExternal(externalRef); err == nil {
				return statusIdentity, nil
			}
		}
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef == "" && obj.Status.ProjectID != nil && *obj.Status.ProjectID != "" {
		externalRef = "organizations/" + *obj.Status.ProjectID
	}
	if externalRef != "" {
		statusIdentity := &ApigeeOrganizationIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change ApigeeOrganization identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}

func (obj *ApigeeOrganization) GetParentIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	return nil, nil
}
