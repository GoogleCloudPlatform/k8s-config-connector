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
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func getIdentityFromDLPStoredInfoTypeSpec(ctx context.Context, reader client.Reader, obj *DLPStoredInfoType) (*DLPStoredInfoTypeIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)

	location, err := refs.GetLocation(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve location: %w", err)
	}

	parentCount := 0
	if obj.Spec.ProjectRef != nil {
		parentCount++
	}
	if obj.Spec.OrganizationRef != nil {
		parentCount++
	}
	if parentCount > 1 {
		return nil, fmt.Errorf("at most one of spec.projectRef, spec.organizationRef can be set")
	}

	specIdentity := &DLPStoredInfoTypeIdentity{
		Location:       location,
		StoredInfoType: resourceID,
	}

	if obj.Spec.ProjectRef != nil {
		projectID, err := refs.ResolveProjectID(ctx, reader, obj)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve project: %w", err)
		}
		specIdentity.Project = projectID
	} else if obj.Spec.OrganizationRef != nil {
		external := obj.Spec.OrganizationRef.External
		if external != "" && !strings.Contains(external, "/") {
			external = "organizations/" + external
		}
		ref := &refs.OrganizationRef{
			External: external,
		}
		org, err := refs.ResolveOrganization(ctx, reader, obj, ref)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve organization: %w", err)
		}
		specIdentity.Organization = org.OrganizationID
	} else {
		if org, err := refs.ResolveOrganizationFromAnnotation(ctx, reader, obj); err == nil && org != nil {
			specIdentity.Organization = strings.TrimPrefix(org.OrganizationID, "organizations/")
		} else {
			projectID, err := refs.ResolveProjectID(ctx, reader, obj)
			if err != nil {
				return nil, fmt.Errorf("cannot resolve project: %w", err)
			}
			specIdentity.Project = projectID
		}
	}

	return specIdentity, nil
}
