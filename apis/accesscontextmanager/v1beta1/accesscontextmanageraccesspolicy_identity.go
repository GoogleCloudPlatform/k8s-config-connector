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
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ identity.Resource = &AccessContextManagerAccessPolicy{}

func getIdentityFromAccessContextManagerAccessPolicySpec(ctx context.Context, reader client.Reader, obj *AccessContextManagerAccessPolicy) (*AccessContextManagerAccessPolicyIdentity, error) {
	resourceID := common.ValueOf(obj.Spec.ResourceID)
	if resourceID != "" {
		resourceID = strings.TrimPrefix(resourceID, "accessPolicies/")
	}

	return &AccessContextManagerAccessPolicyIdentity{
		AccessPolicy: resourceID,
	}, nil
}

func (obj *AccessContextManagerAccessPolicy) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromAccessContextManagerAccessPolicySpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := obj.Status.Name
	if externalRef != "" {
		if !strings.HasPrefix(externalRef, "accessPolicies/") {
			externalRef = "accessPolicies/" + externalRef
		}
		statusIdentity := &AccessContextManagerAccessPolicyIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if specIdentity.AccessPolicy == "" {
			specIdentity.AccessPolicy = statusIdentity.AccessPolicy
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change AccessContextManagerAccessPolicy identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
