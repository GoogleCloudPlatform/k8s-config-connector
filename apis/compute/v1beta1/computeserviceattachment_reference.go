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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common"
	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	apirefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ refs.Ref = &ComputeServiceAttachmentRef{}

// ComputeServiceAttachmentRef is a reference to a GCP ComputeServiceAttachment.
type ComputeServiceAttachmentRef struct {
	// A reference to an externally managed ComputeServiceAttachment resource.
	// Should be in the format "projects/{{projectID}}/regions/{{region}}/serviceAttachments/{{serviceAttachmentID}}".
	External string `json:"external,omitempty"`

	// The name of a ComputeServiceAttachment resource.
	Name string `json:"name,omitempty"`

	// The namespace of a ComputeServiceAttachment resource.
	Namespace string `json:"namespace,omitempty"`
}

func init() {
	refs.Register(&ComputeServiceAttachmentRef{}, &ComputeServiceAttachment{})
}

func (r *ComputeServiceAttachmentRef) GetGVK() schema.GroupVersionKind {
	return ComputeServiceAttachmentGVK
}

func (r *ComputeServiceAttachmentRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *ComputeServiceAttachmentRef) GetExternal() string {
	return r.External
}

func (r *ComputeServiceAttachmentRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *ComputeServiceAttachmentRef) ValidateExternal(ref string) error {
	trimmedRef := apirefs.TrimComputeURIPrefix(ref)
	id := &ComputeServiceAttachmentIdentity{}
	if err := id.FromExternal(trimmedRef); err != nil {
		return err
	}
	return nil
}

func (r *ComputeServiceAttachmentRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &ComputeServiceAttachmentIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *ComputeServiceAttachmentRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	if r.External != "" {
		r.External = apirefs.TrimComputeURIPrefix(r.External)
	}

	fallback := func(u *unstructured.Unstructured) string {
		ready, err := isResourceReady(u)
		if err != nil || !ready {
			return ""
		}
		selfLink, _, _ := unstructured.NestedString(u.Object, "status", "selfLink")
		if selfLink != "" {
			trimmed := apirefs.TrimComputeURIPrefix(selfLink)
			id := &ComputeServiceAttachmentIdentity{}
			if err := id.FromExternal(trimmed); err == nil {
				return id.String()
			}
		}
		obj, err := common.ToStructuredType[*ComputeServiceAttachment](u)
		if err != nil {
			return ""
		}
		identity, err := getIdentityFromComputeServiceAttachmentSpec(ctx, reader, obj)
		if err != nil {
			return ""
		}
		return identity.String()
	}
	return refs.NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}
