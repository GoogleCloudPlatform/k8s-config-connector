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

package v1beta1

import (
	"context"
	"fmt"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	apirefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &ComputeServiceAttachmentIdentity{}
	_ identity.Resource   = &ComputeServiceAttachment{}
)

var ComputeServiceAttachmentIdentityFormat = gcpurls.Template[ComputeServiceAttachmentIdentity]("compute.googleapis.com", "projects/{project}/regions/{region}/serviceAttachments/{serviceattachment}")

// ComputeServiceAttachmentIdentity is the identity of a GCP ComputeServiceAttachment resource.
// +k8s:deepcopy-gen=false
type ComputeServiceAttachmentIdentity struct {
	Project           string
	Region            string
	ServiceAttachment string
}

func (i *ComputeServiceAttachmentIdentity) String() string {
	return ComputeServiceAttachmentIdentityFormat.ToString(*i)
}

func (i *ComputeServiceAttachmentIdentity) FromExternal(ref string) error {
	trimmedRef := apirefs.TrimComputeURIPrefix(ref)
	parsed, match, err := ComputeServiceAttachmentIdentityFormat.Parse(trimmedRef)
	if err != nil {
		return fmt.Errorf("format of ComputeServiceAttachment external=%q was not known (use %s): %w", ref, ComputeServiceAttachmentIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of ComputeServiceAttachment external=%q was not known (use %s)", ref, ComputeServiceAttachmentIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *ComputeServiceAttachmentIdentity) Host() string {
	return ComputeServiceAttachmentIdentityFormat.Host()
}

func (i *ComputeServiceAttachmentIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s/regions/%s", i.Project, i.Region)
}

func ParseComputeServiceAttachmentExternal(external string) (*ComputeServiceAttachmentIdentity, error) {
	if external == "" {
		return nil, fmt.Errorf("empty ComputeServiceAttachment external value")
	}
	id := &ComputeServiceAttachmentIdentity{}
	if err := id.FromExternal(external); err != nil {
		return nil, err
	}
	return id, nil
}

func getIdentityFromComputeServiceAttachmentSpec(ctx context.Context, reader client.Reader, obj *ComputeServiceAttachment) (*ComputeServiceAttachmentIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID")
	}

	region := obj.Spec.Location
	if region == "" {
		return nil, fmt.Errorf("cannot resolve region: spec.location is empty")
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project")
	}

	identity := &ComputeServiceAttachmentIdentity{
		Project:           projectID,
		Region:            region,
		ServiceAttachment: resourceID,
	}
	return identity, nil
}

func (obj *ComputeServiceAttachment) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromComputeServiceAttachmentSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against status.selfLink, if present.
	selfLink := common.ValueOf(obj.Status.SelfLink)
	if selfLink != "" {
		statusIdentity := &ComputeServiceAttachmentIdentity{}
		if err := statusIdentity.FromExternal(selfLink); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change ComputeServiceAttachment identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
