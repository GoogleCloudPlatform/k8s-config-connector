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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	apirefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ refs.Ref = &ComputePublicDelegatedPrefixRef{}

// ComputePublicDelegatedPrefixRef is a reference to a GCP ComputePublicDelegatedPrefix resource.
type ComputePublicDelegatedPrefixRef struct {
	// A reference to an externally managed ComputePublicDelegatedPrefix resource.
	// Should be in the format "projects/{{projectID}}/global/publicDelegatedPrefixes/{{publicDelegatedPrefixID}}"
	// or "projects/{{projectID}}/regions/{{region}}/publicDelegatedPrefixes/{{publicDelegatedPrefixID}}".
	External string `json:"external,omitempty"`

	// The name of a ComputePublicDelegatedPrefix resource.
	Name string `json:"name,omitempty"`

	// The namespace of a ComputePublicDelegatedPrefix resource.
	Namespace string `json:"namespace,omitempty"`
}

func init() {
	refs.Register(&ComputePublicDelegatedPrefixRef{}, &ComputePublicDelegatedPrefix{})
}

func (r *ComputePublicDelegatedPrefixRef) GetGVK() schema.GroupVersionKind {
	return ComputePublicDelegatedPrefixGVK
}

func (r *ComputePublicDelegatedPrefixRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *ComputePublicDelegatedPrefixRef) GetExternal() string {
	return r.External
}

func (r *ComputePublicDelegatedPrefixRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *ComputePublicDelegatedPrefixRef) ValidateExternal(ref string) error {
	trimmedRef := apirefs.TrimComputeURIPrefix(ref)
	id := &ComputePublicDelegatedPrefixIdentity{}
	if err := id.FromExternal(trimmedRef); err != nil {
		return err
	}
	return nil
}

func (r *ComputePublicDelegatedPrefixRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &ComputePublicDelegatedPrefixIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *ComputePublicDelegatedPrefixRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	if r.External != "" {
		r.External = apirefs.TrimComputeURIPrefix(r.External)
	}
	return refs.Normalize(ctx, reader, r, defaultNamespace)
}
