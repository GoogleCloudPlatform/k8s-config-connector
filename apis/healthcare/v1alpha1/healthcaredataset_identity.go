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
	_ identity.IdentityV2 = &HealthcareDatasetIdentity{}
	_ identity.Resource   = &HealthcareDataset{}
)

var HealthcareDatasetIdentityFormat = gcpurls.Template[HealthcareDatasetIdentity](
	"healthcare.googleapis.com",
	"projects/{project}/locations/{location}/datasets/{dataset}",
)

var DatasetIdentityFormat = HealthcareDatasetIdentityFormat

// HealthcareDatasetIdentity is the identity of a GCP HealthcareDataset resource.
// +k8s:deepcopy-gen=false
type HealthcareDatasetIdentity struct {
	Project  string
	Location string
	Dataset  string
}

func (i *HealthcareDatasetIdentity) String() string {
	return HealthcareDatasetIdentityFormat.ToString(*i)
}

func (i *HealthcareDatasetIdentity) FromExternal(ref string) error {
	parsed, match, err := HealthcareDatasetIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of HealthcareDataset external=%q was not known (use %s): %w", ref, HealthcareDatasetIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of HealthcareDataset external=%q was not known (use %s)", ref, HealthcareDatasetIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *HealthcareDatasetIdentity) Host() string {
	return HealthcareDatasetIdentityFormat.Host()
}

func (i *HealthcareDatasetIdentity) ParentString() string {
	return fmt.Sprintf("projects/%s/locations/%s", i.Project, i.Location)
}

func getIdentityFromHealthcareDatasetSpec(ctx context.Context, reader client.Reader, obj *HealthcareDataset) (*HealthcareDatasetIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID: %w", err)
	}

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location: %w", err)
	}

	projectID, err := refs.ResolveProjectID(ctx, reader, obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project: %w", err)
	}

	return &HealthcareDatasetIdentity{
		Project:  projectID,
		Location: location,
		Dataset:  resourceID,
	}, nil
}

func (obj *HealthcareDataset) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromHealthcareDatasetSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against status.externalRef or status.selfLink, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef == "" {
		externalRef = common.ValueOf(obj.Status.SelfLink)
	}
	if externalRef != "" {
		statusIdentity := &HealthcareDatasetIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change HealthcareDataset identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
