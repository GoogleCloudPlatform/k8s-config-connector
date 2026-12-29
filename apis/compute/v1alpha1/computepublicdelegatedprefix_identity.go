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
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	apirefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &ComputePublicDelegatedPrefixIdentity{}
	_ identity.Resource   = &ComputePublicDelegatedPrefix{}
)

var ComputeGlobalPublicDelegatedPrefixIdentityFormat = gcpurls.Template[ComputePublicDelegatedPrefixIdentity]("compute.googleapis.com", "projects/{project}/global/publicDelegatedPrefixes/{publicDelegatedPrefix}")
var ComputeRegionalPublicDelegatedPrefixIdentityFormat = gcpurls.Template[ComputePublicDelegatedPrefixIdentity]("compute.googleapis.com", "projects/{project}/regions/{region}/publicDelegatedPrefixes/{publicDelegatedPrefix}")

var ComputeGlobalPublicDelegatedPrefixIdentityPartialFormat = gcpurls.Template[ComputePublicDelegatedPrefixIdentity]("compute.googleapis.com", "global/publicDelegatedPrefixes/{publicDelegatedPrefix}")
var ComputeRegionalPublicDelegatedPrefixIdentityPartialFormat = gcpurls.Template[ComputePublicDelegatedPrefixIdentity]("compute.googleapis.com", "regions/{region}/publicDelegatedPrefixes/{publicDelegatedPrefix}")

// ComputePublicDelegatedPrefixIdentity is the identity of a GCP ComputePublicDelegatedPrefix resource.
// +k8s:deepcopy-gen=false
type ComputePublicDelegatedPrefixIdentity struct {
	Project               string
	Region                string
	PublicDelegatedPrefix string
}

func (i *ComputePublicDelegatedPrefixIdentity) IsGlobal() bool {
	return i.Region == "" || strings.EqualFold(i.Region, "global")
}

func (i *ComputePublicDelegatedPrefixIdentity) String() string {
	if !i.IsGlobal() {
		return ComputeRegionalPublicDelegatedPrefixIdentityFormat.ToString(*i)
	}
	return ComputeGlobalPublicDelegatedPrefixIdentityFormat.ToString(*i)
}

func (i *ComputePublicDelegatedPrefixIdentity) FromExternal(ref string) error {
	ref = apirefs.TrimComputeURIPrefix(ref)

	if parsed, match, _ := ComputeGlobalPublicDelegatedPrefixIdentityFormat.Parse(ref); match {
		*i = *parsed
		i.Region = "global"
		return nil
	}
	if parsed, match, _ := ComputeRegionalPublicDelegatedPrefixIdentityFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	if parsed, match, _ := ComputeGlobalPublicDelegatedPrefixIdentityPartialFormat.Parse(ref); match {
		*i = *parsed
		i.Region = "global"
		return nil
	}
	if parsed, match, _ := ComputeRegionalPublicDelegatedPrefixIdentityPartialFormat.Parse(ref); match {
		*i = *parsed
		return nil
	}
	return fmt.Errorf("format of ComputePublicDelegatedPrefix external=%q was not known (use %s or %s)", ref, ComputeGlobalPublicDelegatedPrefixIdentityFormat.CanonicalForm(), ComputeRegionalPublicDelegatedPrefixIdentityFormat.CanonicalForm())
}

func (i *ComputePublicDelegatedPrefixIdentity) Host() string {
	return ComputeGlobalPublicDelegatedPrefixIdentityFormat.Host()
}

func (i *ComputePublicDelegatedPrefixIdentity) ParentString() string {
	if !i.IsGlobal() {
		return fmt.Sprintf("projects/%s/regions/%s", i.Project, i.Region)
	}
	return fmt.Sprintf("projects/%s/global", i.Project)
}

func getIdentityFromComputePublicDelegatedPrefixSpec(ctx context.Context, reader client.Reader, obj *ComputePublicDelegatedPrefix) (*ComputePublicDelegatedPrefixIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID: %w", err)
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project: %w", err)
	}

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location: %w", err)
	}

	return &ComputePublicDelegatedPrefixIdentity{
		Project:               projectID,
		Region:                location,
		PublicDelegatedPrefix: resourceID,
	}, nil
}

func (obj *ComputePublicDelegatedPrefix) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromComputePublicDelegatedPrefixSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &ComputePublicDelegatedPrefixIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change ComputePublicDelegatedPrefix identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
