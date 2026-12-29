// Copyright 2024 Google LLC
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
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.ServerGeneratedIdentity = &DiscoveryEngineDataStoreTargetSiteIdentity{}
	_ identity.Resource                = &DiscoveryEngineDataStoreTargetSite{}
)

var DiscoveryEngineDataStoreTargetSiteIdentityFormat = gcpurls.Template[DiscoveryEngineDataStoreTargetSiteIdentity]("discoveryengine.googleapis.com", "projects/{project}/locations/{location}/collections/{collection}/dataStores/{dataStore}/siteSearchEngine/targetSites/{targetSite}")

// DiscoveryEngineDataStoreTargetSiteIdentity is the identity of a GCP DiscoveryEngineDataStoreTargetSite resource.
// +k8s:deepcopy-gen=false
type DiscoveryEngineDataStoreTargetSiteIdentity struct {
	Project    string
	Location   string
	Collection string
	DataStore  string
	TargetSite string
}

// TargetSiteIdentity is an alias for DiscoveryEngineDataStoreTargetSiteIdentity.
type TargetSiteIdentity = DiscoveryEngineDataStoreTargetSiteIdentity

func (i *DiscoveryEngineDataStoreTargetSiteIdentity) HasIdentitySpecified() bool {
	return i.TargetSite != ""
}

func (i *DiscoveryEngineDataStoreTargetSiteIdentity) String() string {
	return DiscoveryEngineDataStoreTargetSiteIdentityFormat.ToString(*i)
}

func (i *DiscoveryEngineDataStoreTargetSiteIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s/collections/%s/dataStores/%s/siteSearchEngine", i.Project, i.Location, i.Collection, i.DataStore)
}

func (i *DiscoveryEngineDataStoreTargetSiteIdentity) FromExternal(ref string) error {
	parsed, match, err := DiscoveryEngineDataStoreTargetSiteIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of DiscoveryEngineDataStoreTargetSite external=%q was not known (use %s): %w", ref, DiscoveryEngineDataStoreTargetSiteIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of DiscoveryEngineDataStoreTargetSite external=%q was not known (use %s)", ref, DiscoveryEngineDataStoreTargetSiteIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *DiscoveryEngineDataStoreTargetSiteIdentity) Host() string {
	return DiscoveryEngineDataStoreTargetSiteIdentityFormat.Host()
}

func getIdentityFromDiscoveryEngineDataStoreTargetSiteSpec(ctx context.Context, reader client.Reader, obj *DiscoveryEngineDataStoreTargetSite) (*DiscoveryEngineDataStoreTargetSiteIdentity, error) {
	// For DiscoveryEngineDataStoreTargetSite, resourceID is optional / server-generated.
	// We retrieve it directly from Spec.ResourceID to avoid falling back to GetName().
	resourceID := common.ValueOf(obj.Spec.ResourceID)

	if obj.Spec.DataStoreRef == nil {
		return nil, fmt.Errorf("spec.dataStoreRef is not set")
	}

	dataStoreRef := *obj.Spec.DataStoreRef
	normalizedDataStore, err := dataStoreRef.NormalizedExternal(ctx, reader, obj.Namespace)
	if err != nil {
		return nil, fmt.Errorf("resolving spec.dataStoreRef: %w", err)
	}

	dataStoreLink, err := ParseDiscoveryEngineDataStoreExternal(normalizedDataStore)
	if err != nil {
		return nil, fmt.Errorf("parsing spec.dataStoreRef external: %w", err)
	}

	identity := &DiscoveryEngineDataStoreTargetSiteIdentity{
		Project:    dataStoreLink.ProjectID,
		Location:   dataStoreLink.Location,
		Collection: dataStoreLink.Collection,
		DataStore:  dataStoreLink.DataStore,
		TargetSite: resourceID,
	}
	return identity, nil
}

func (obj *DiscoveryEngineDataStoreTargetSite) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromDiscoveryEngineDataStoreTargetSiteSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		// Validate desired with actual
		statusIdentity := &DiscoveryEngineDataStoreTargetSiteIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if !IsProjectIDMatch(statusIdentity.Project, specIdentity.Project) || statusIdentity.Location != specIdentity.Location || statusIdentity.Collection != specIdentity.Collection || statusIdentity.DataStore != specIdentity.DataStore {
			return nil, fmt.Errorf("cannot change DiscoveryEngineDataStoreTargetSite parent identity (old=%q, new parent=%s/%s/%s/%s)", statusIdentity.String(), specIdentity.Project, specIdentity.Location, specIdentity.Collection, specIdentity.DataStore)
		}

		if specIdentity.TargetSite == "" {
			specIdentity.TargetSite = statusIdentity.TargetSite
		}

		if statusIdentity.TargetSite != specIdentity.TargetSite {
			return nil, fmt.Errorf("cannot change DiscoveryEngineDataStoreTargetSite identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}

		specIdentity.Project = statusIdentity.Project
	}

	return specIdentity, nil
}

func NewTargetSiteIdentity(ctx context.Context, reader client.Reader, obj *DiscoveryEngineDataStoreTargetSite) (*DiscoveryEngineDataStoreTargetSiteIdentity, error) {
	id, err := obj.GetIdentity(ctx, reader)
	if err != nil {
		return nil, err
	}
	return id.(*DiscoveryEngineDataStoreTargetSiteIdentity), nil
}

// NewTargetSiteIdentityFromObject builds a TargetSiteIdentity from the Config Connector object.
func NewTargetSiteIdentityFromObject(ctx context.Context, reader client.Reader, obj *DiscoveryEngineDataStoreTargetSite) (*DiscoveryEngineDataStoreID, *TargetSiteIdentity, error) {
	id, err := NewTargetSiteIdentity(ctx, reader, obj)
	if err != nil {
		return nil, nil, err
	}
	dataStoreID := &DiscoveryEngineDataStoreID{
		CollectionLink: &CollectionLink{
			ProjectAndLocation: &ProjectAndLocation{
				ProjectID: id.Project,
				Location:  id.Location,
			},
			Collection: id.Collection,
		},
		DataStore: id.DataStore,
	}
	return dataStoreID, id, nil
}

func ParseTargetSiteExternal(external string) (*TargetSiteIdentity, error) {
	id := &DiscoveryEngineDataStoreTargetSiteIdentity{}
	if err := id.FromExternal(external); err != nil {
		return nil, err
	}
	return id, nil
}

// ExternalIdentifier implements the identity.ExternalIdentifier interface.
func (obj *DiscoveryEngineDataStoreTargetSite) ExternalIdentifier() *string {
	return obj.Status.ExternalRef
}
