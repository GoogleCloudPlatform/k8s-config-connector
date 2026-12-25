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
	_ identity.IdentityV2 = &CommerceProducerPrivateOfferIdentity{}
	_ identity.Resource   = &CommerceProducerPrivateOffer{}
)

var CommerceProducerPrivateOfferIdentityFormat = gcpurls.Template[CommerceProducerPrivateOfferIdentity]("commerceproducer.googleapis.com", "projects/{project}/locations/{location}/privateOffers/{privateOffer}")

// CommerceProducerPrivateOfferIdentity is the identity of a GCP CommerceProducerPrivateOffer resource.
// +k8s:deepcopy-gen=false
type CommerceProducerPrivateOfferIdentity struct {
	Project      string
	Location     string
	PrivateOffer string
}

func (i *CommerceProducerPrivateOfferIdentity) String() string {
	return CommerceProducerPrivateOfferIdentityFormat.ToString(*i)
}

func (i *CommerceProducerPrivateOfferIdentity) FromExternal(ref string) error {
	parsed, match, err := CommerceProducerPrivateOfferIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of CommerceProducerPrivateOffer external=%q was not known (use %s): %w", ref, CommerceProducerPrivateOfferIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of CommerceProducerPrivateOffer external=%q was not known (use %s)", ref, CommerceProducerPrivateOfferIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *CommerceProducerPrivateOfferIdentity) HasIdentitySpecified() bool {
	return i.PrivateOffer != ""
}

func (i *CommerceProducerPrivateOfferIdentity) Host() string {
	return CommerceProducerPrivateOfferIdentityFormat.Host()
}

func (i *CommerceProducerPrivateOfferIdentity) ParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location
}

func getIdentityFromCommerceProducerPrivateOfferSpec(ctx context.Context, reader client.Reader, obj *CommerceProducerPrivateOffer) (*CommerceProducerPrivateOfferIdentity, error) {
	// For CommerceProducerPrivateOffer, resourceID is optional / server-generated.
	// We retrieve it directly from Spec.ResourceID to avoid falling back to GetName().
	resourceID := common.ValueOf(obj.Spec.ResourceID)

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location: %w", err)
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project: %w", err)
	}

	identity := &CommerceProducerPrivateOfferIdentity{
		Project:      projectID,
		Location:     location,
		PrivateOffer: resourceID,
	}
	return identity, nil
}

func (obj *CommerceProducerPrivateOffer) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromCommerceProducerPrivateOfferSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &CommerceProducerPrivateOfferIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if specIdentity.PrivateOffer == "" {
			specIdentity.PrivateOffer = statusIdentity.PrivateOffer
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change CommerceProducerPrivateOffer identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}

func (obj *CommerceProducerPrivateOffer) ExternalIdentifier() *string {
	if obj.Status.ExternalRef != nil {
		return obj.Status.ExternalRef
	}
	return nil
}
