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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var (
	_ refs.Ref         = &ApigeeOrganizationRef{}
	_ refs.ExternalRef = &ApigeeOrganizationRef{}
)

func init() {
	refs.Register(&ApigeeOrganizationRef{}, &ApigeeOrganization{})
}

// ApigeeOrganizationRef is a reference to an ApigeeOrganization resource.
type ApigeeOrganizationRef struct {
	// A reference to an externally managed ApigeeOrganization resource.
	// Should be in the format "organizations/{{organizationID}}".
	External string `json:"external,omitempty"`

	// The name of an ApigeeOrganization resource.
	Name string `json:"name,omitempty"`

	// The namespace of an ApigeeOrganization resource.
	Namespace string `json:"namespace,omitempty"`
}

func (r *ApigeeOrganizationRef) GetGVK() schema.GroupVersionKind {
	return ApigeeOrganizationGVK
}

func (r *ApigeeOrganizationRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *ApigeeOrganizationRef) GetExternal() string {
	return r.External
}

func (r *ApigeeOrganizationRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *ApigeeOrganizationRef) ValidateExternal(ref string) error {
	id := &ApigeeOrganizationIdentity{}
	return id.FromExternal(ref)
}

func (r *ApigeeOrganizationRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &ApigeeOrganizationIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *ApigeeOrganizationRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	fallback := func(u *unstructured.Unstructured) string {
		projectID, _, _ := unstructured.NestedString(u.Object, "status", "projectId")
		if projectID == "" {
			return ""
		}
		return "organizations/" + projectID
	}
	return refs.NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}
