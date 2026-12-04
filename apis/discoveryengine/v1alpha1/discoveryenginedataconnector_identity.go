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

// +generated:identity
// krm.group: discoveryengine.cnrm.cloud.google.com
// krm.version: v1alpha1
// proto.message: google.cloud.discoveryengine.v1.DataConnector

package v1alpha1

import (
	"context"
	"fmt"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &DiscoveryEngineDataConnectorIdentity{}
	_ identity.Resource   = &DiscoveryEngineDataConnector{}
)

var DiscoveryEngineDataConnectorIdentityFormat = gcpurls.Template[DiscoveryEngineDataConnectorIdentity]("discoveryengine.googleapis.com", "projects/{project}/locations/{location}/collections/{collection}/dataConnector")

// DiscoveryEngineDataConnectorIdentity is the identity of a GCP DiscoveryEngineDataConnector resource.
// +k8s:deepcopy-gen=false
type DiscoveryEngineDataConnectorIdentity struct {
	Project    string
	Location   string
	Collection string
}

func (i *DiscoveryEngineDataConnectorIdentity) String() string {
	return DiscoveryEngineDataConnectorIdentityFormat.ToString(*i)
}

func (i *DiscoveryEngineDataConnectorIdentity) ID() string {
	return "dataConnector"
}

func (i *DiscoveryEngineDataConnectorIdentity) FromExternal(ref string) error {
	parsed, match, err := DiscoveryEngineDataConnectorIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of DiscoveryEngineDataConnector external=%q was not known (use %s): %w", ref, DiscoveryEngineDataConnectorIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of DiscoveryEngineDataConnector external=%q was not known (use %s)", ref, DiscoveryEngineDataConnectorIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *DiscoveryEngineDataConnectorIdentity) Host() string {
	return DiscoveryEngineDataConnectorIdentityFormat.Host()
}

func (i *DiscoveryEngineDataConnectorIdentity) ParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location + "/collections/" + i.Collection
}

func (i *DiscoveryEngineDataConnectorIdentity) LocationParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location
}

func getIdentityFromDiscoveryEngineDataConnectorSpec(ctx context.Context, reader client.Reader, obj *DiscoveryEngineDataConnector) (*DiscoveryEngineDataConnectorIdentity, error) {
	if obj.Spec.ProjectAndLocationRef == nil {
		return nil, fmt.Errorf("spec.projectRef and spec.location are required")
	}
	if obj.Spec.ProjectRef == nil {
		return nil, fmt.Errorf("spec.projectRef is required")
	}
	project, err := refs.ResolveProject(ctx, reader, obj.GetNamespace(), obj.Spec.ProjectRef)
	if err != nil {
		return nil, fmt.Errorf("resolving spec.projectRef: %w", err)
	}
	location := obj.Spec.Location
	if location == "" {
		return nil, fmt.Errorf("spec.location is required")
	}
	collection := direct.ValueOf(obj.Spec.CollectionID)
	if collection == "" {
		collection = obj.GetName()
	}
	return &DiscoveryEngineDataConnectorIdentity{
		Project:    project.ProjectID,
		Location:   location,
		Collection: collection,
	}, nil
}

func (obj *DiscoveryEngineDataConnector) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	if obj.Status.ExternalRef != nil && *obj.Status.ExternalRef != "" {
		id := &DiscoveryEngineDataConnectorIdentity{}
		if err := id.FromExternal(*obj.Status.ExternalRef); err == nil {
			return id, nil
		}
	}
	return getIdentityFromDiscoveryEngineDataConnectorSpec(ctx, reader, obj)
}
