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
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ identity.IdentityV2 = &IdentityPlatformInboundSAMLConfigIdentity{}
var _ identity.Resource = &IdentityPlatformInboundSAMLConfig{}

var IdentityPlatformInboundSAMLConfigIdentityFormat = gcpurls.Template[IdentityPlatformInboundSAMLConfigIdentity](
	"identitytoolkit.googleapis.com",
	"projects/{project}/inboundSamlConfigs/{inboundSamlConfigId}",
)

// +k8s:deepcopy-gen=false
// IdentityPlatformInboundSAMLConfigIdentity is the identity of a GCP IdentityPlatformInboundSAMLConfig resource.
type IdentityPlatformInboundSAMLConfigIdentity struct {
	Project             string
	InboundSAMLConfigID string
}

func (i *IdentityPlatformInboundSAMLConfigIdentity) String() string {
	return IdentityPlatformInboundSAMLConfigIdentityFormat.ToString(*i)
}

func (i *IdentityPlatformInboundSAMLConfigIdentity) FromExternal(ref string) error {
	parsed, match, err := IdentityPlatformInboundSAMLConfigIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of IdentityPlatformInboundSAMLConfig external=%q was not known (use %s): %w", ref, IdentityPlatformInboundSAMLConfigIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of IdentityPlatformInboundSAMLConfig external=%q was not known (use %s)", ref, IdentityPlatformInboundSAMLConfigIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *IdentityPlatformInboundSAMLConfigIdentity) Host() string {
	return IdentityPlatformInboundSAMLConfigIdentityFormat.Host()
}

func (i *IdentityPlatformInboundSAMLConfigIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s", i.Project)
}

func getIdentityFromIdentityPlatformInboundSAMLConfigSpec(ctx context.Context, reader client.Reader, obj *IdentityPlatformInboundSAMLConfig) (*IdentityPlatformInboundSAMLConfigIdentity, error) {
	projectID, err := refsv1beta1.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	resourceID := common.ValueOf(obj.Spec.ResourceID)
	if resourceID == "" {
		resourceID = obj.GetName()
	}
	if resourceID == "" {
		return nil, fmt.Errorf("cannot resolve resource ID")
	}

	return &IdentityPlatformInboundSAMLConfigIdentity{
		Project:             projectID,
		InboundSAMLConfigID: resourceID,
	}, nil
}

func (obj *IdentityPlatformInboundSAMLConfig) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		id := &IdentityPlatformInboundSAMLConfigIdentity{}
		if err := id.FromExternal(externalRef); err != nil {
			return nil, err
		}
		return id, nil
	}

	return getIdentityFromIdentityPlatformInboundSAMLConfigSpec(ctx, reader, obj)
}
