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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &SecurityCenterResourceValueConfigIdentity{}
	_ identity.Resource   = &SecurityCenterResourceValueConfig{}
)

var SecurityCenterResourceValueConfigIdentityFormat = gcpurls.Template[SecurityCenterResourceValueConfigIdentity]("securitycenter.googleapis.com", "organizations/{organization}/resourceValueConfigs/{resourceValueConfig}")

// SecurityCenterResourceValueConfigIdentity is the identity of a GCP SecurityCenterResourceValueConfig resource.
// +k8s:deepcopy-gen=false
type SecurityCenterResourceValueConfigIdentity struct {
	Organization        string
	ResourceValueConfig string
}

func (i *SecurityCenterResourceValueConfigIdentity) String() string {
	return SecurityCenterResourceValueConfigIdentityFormat.ToString(*i)
}

func (i *SecurityCenterResourceValueConfigIdentity) FromExternal(ref string) error {
	parsed, match, err := SecurityCenterResourceValueConfigIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of SecurityCenterResourceValueConfig external=%q was not known (use %s): %w", ref, SecurityCenterResourceValueConfigIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of SecurityCenterResourceValueConfig external=%q was not known (use %s)", ref, SecurityCenterResourceValueConfigIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *SecurityCenterResourceValueConfigIdentity) Host() string {
	return SecurityCenterResourceValueConfigIdentityFormat.Host()
}

func (i *SecurityCenterResourceValueConfigIdentity) ParentString() string {
	return "organizations/" + i.Organization
}

func getIdentityFromSecurityCenterResourceValueConfigSpec(ctx context.Context, reader client.Reader, obj *SecurityCenterResourceValueConfig) (*SecurityCenterResourceValueConfigIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)
	if resourceID == "" {
		resourceID = obj.GetName()
	}
	if resourceID == "" {
		return nil, fmt.Errorf("cannot resolve resource ID: spec.resourceID and metadata.name are both unset")
	}

	var organizationID string
	if obj.Spec.OrganizationRef != nil {
		org, err := refs.ResolveOrganization(ctx, reader, obj, obj.Spec.OrganizationRef)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve organization: %w", err)
		}
		organizationID = org.OrganizationID
	} else {
		org, err := refs.ResolveOrganizationFromAnnotation(ctx, reader, obj)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve organization: %w", err)
		}
		organizationID = org.OrganizationID
	}

	return &SecurityCenterResourceValueConfigIdentity{
		Organization:        organizationID,
		ResourceValueConfig: resourceID,
	}, nil
}

func (obj *SecurityCenterResourceValueConfig) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromSecurityCenterResourceValueConfigSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &SecurityCenterResourceValueConfigIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change SecurityCenterResourceValueConfig identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
