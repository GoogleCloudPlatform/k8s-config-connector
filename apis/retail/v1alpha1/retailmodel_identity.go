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
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpurls"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ identity.IdentityV2 = &RetailModelIdentity{}
	_ identity.Resource   = &RetailModel{}
)

var RetailModelIdentityFormat = gcpurls.Template[RetailModelIdentity]("retail.googleapis.com", "projects/{project}/locations/{location}/catalogs/{catalog}/models/{model}")

// +k8s:deepcopy-gen=false
type RetailModelIdentity struct {
	Project  string
	Location string
	Catalog  string
	Model    string
}

func (i *RetailModelIdentity) String() string {
	return RetailModelIdentityFormat.ToString(*i)
}

func (i *RetailModelIdentity) FromExternal(ref string) error {
	parsed, match, err := RetailModelIdentityFormat.Parse(ref)
	if err != nil {
		return fmt.Errorf("format of RetailModel external=%q was not known (use %s): %w", ref, RetailModelIdentityFormat.CanonicalForm(), err)
	}
	if !match {
		return fmt.Errorf("format of RetailModel external=%q was not known (use %s)", ref, RetailModelIdentityFormat.CanonicalForm())
	}

	*i = *parsed
	return nil
}

func (i *RetailModelIdentity) Host() string {
	return RetailModelIdentityFormat.Host()
}

func (i *RetailModelIdentity) ParentString() string {
	return "projects/" + i.Project + "/locations/" + i.Location + "/catalogs/" + i.Catalog
}

func getIdentityFromRetailModelSpec(ctx context.Context, reader client.Reader, obj *RetailModel) (*RetailModelIdentity, error) {
	resourceID, err := refs.GetResourceID(obj)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve resource ID: %w", err)
	}

	if obj.Spec.ParentRef == nil {
		return nil, fmt.Errorf("spec.parentRef is required")
	}
	parentRef := *obj.Spec.ParentRef
	if err := parentRef.Normalize(ctx, reader, obj.GetNamespace()); err != nil {
		return nil, fmt.Errorf("resolving spec.parentRef: %w", err)
	}
	parsed := &RetailModelIdentity{}
	if err := parsed.FromExternal(strings.TrimSuffix(parentRef.GetExternal(), "/") + "/models" + "/_"); err != nil {
		return nil, fmt.Errorf("parsing spec.parentRef external=%q: %w", parentRef.GetExternal(), err)
	}
	parsed.Model = resourceID
	return parsed, nil
}

func (obj *RetailModel) GetIdentity(ctx context.Context, reader client.Reader) (identity.Identity, error) {
	specIdentity, err := getIdentityFromRetailModelSpec(ctx, reader, obj)
	if err != nil {
		return nil, err
	}

	// Cross-check the identity against the status value, if present.
	externalRef := common.ValueOf(obj.Status.ExternalRef)
	if externalRef != "" {
		statusIdentity := &RetailModelIdentity{}
		if err := statusIdentity.FromExternal(externalRef); err != nil {
			return nil, err
		}

		if statusIdentity.String() != specIdentity.String() {
			return nil, fmt.Errorf("cannot change RetailModel identity (old=%q, new=%q)", statusIdentity.String(), specIdentity.String())
		}
	}

	return specIdentity, nil
}
