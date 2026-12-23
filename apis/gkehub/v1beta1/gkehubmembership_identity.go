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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ identity.IdentityV2 = &GKEHubMembershipIdentity{}
var _ identity.Resource = &GKEHubMembership{}

// type: "gkehub.googleapis.com/Membership"
// pattern: "projects/{project}/locations/{location}/memberships/{membership_id}"
// parent_type: "gkehub.googleapis.com/Location"
// parent_name_extractor: "projects/{project}/locations/{location}"

var membershipURL = gcpurls.Template[GKEHubMembershipIdentity](
	"gkehub.googleapis.com",
	"projects/{projectID}/locations/{location}/memberships/{membershipID}",
)

var GKEHubMembershipIdentityFormat = membershipURL

// GKEHubMembershipIdentity is the identity of a GKEHubMembership.
// +k8s:deepcopy-gen=false
type GKEHubMembershipIdentity struct {
	ProjectID    string
	Location     string
	MembershipID string
}

func (i *GKEHubMembershipIdentity) Host() string {
	return membershipURL.Host()
}

func (i *GKEHubMembershipIdentity) String() string {
	return membershipURL.ToString(*i)
}

func (i *GKEHubMembershipIdentity) ID() string {
	return i.MembershipID
}

func (i *GKEHubMembershipIdentity) Parent() string {
	return fmt.Sprintf("projects/%s/locations/%s", i.ProjectID, i.Location)
}

func (i *GKEHubMembershipIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s", i.ProjectID, i.Location)
}

func (i *GKEHubMembershipIdentity) FromExternal(external string) error {
	out, match, err := membershipURL.Parse(external)
	if err != nil {
		return err
	}
	if !match {
		return fmt.Errorf("format of GKEHubMembership external=%q was not known (use %s)", external, membershipURL.CanonicalForm())
	}
	*i = *out
	return nil
}

func NewGKEHubMembershipIdentity(project, location, membershipID string) *GKEHubMembershipIdentity {
	return &GKEHubMembershipIdentity{
		ProjectID:    project,
		Location:     location,
		MembershipID: membershipID,
	}
}

func (i *GKEHubMembershipIdentity) DefaultProjectState(project string) {
	if i.ProjectID == "" {
		i.ProjectID = project
	}
}

func (i *GKEHubMembershipIdentity) DefaultLocationState(location string) {
	if i.Location == "" {
		i.Location = location
	}
}

func getIdentityFromGKEHubMembershipSpec(ctx context.Context, reader client.Reader, obj *GKEHubMembership) (*GKEHubMembershipIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID: %w", err)
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project: %w", err)
	}

	location := obj.Spec.Location
	if location == "" {
		return nil, fmt.Errorf("cannot resolve location: spec.location is required")
	}

	identity := &GKEHubMembershipIdentity{
		ProjectID:    projectID,
		Location:     location,
		MembershipID: resourceID,
	}
	return identity, nil
}

func (obj *GKEHubMembership) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromGKEHubMembershipSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &GKEHubMembershipIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change GKEHubMembership identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
