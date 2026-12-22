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
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var IdentityPlatformConfigGVK = schema.GroupVersionKind{
	Group:   "identityplatform.cnrm.cloud.google.com",
	Version: "v1beta1",
	Kind:    "IdentityPlatformConfig",
}

var _ refs.Ref = &IdentityPlatformConfigRef{}

// IdentityPlatformConfigRef is a reference to a GCP IdentityPlatformConfig.
type IdentityPlatformConfigRef struct {
	// A reference to an externally managed IdentityPlatformConfig resource.
	// Should be in the format "projects/{{projectID}}/config".
	External string `json:"external,omitempty"`

	// The name of an IdentityPlatformConfig resource.
	Name string `json:"name,omitempty"`

	// The namespace of an IdentityPlatformConfig resource.
	Namespace string `json:"namespace,omitempty"`
}

func init() {
	refs.Register(&IdentityPlatformConfigRef{}, &IdentityPlatformConfig{})
}

func (r *IdentityPlatformConfigRef) GetGVK() schema.GroupVersionKind {
	return IdentityPlatformConfigGVK
}

func (r *IdentityPlatformConfigRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *IdentityPlatformConfigRef) GetExternal() string {
	return r.External
}

func (r *IdentityPlatformConfigRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *IdentityPlatformConfigRef) ValidateExternal(ref string) error {
	id := &IdentityPlatformConfigIdentity{}
	return id.FromExternal(ref)
}

func (r *IdentityPlatformConfigRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &IdentityPlatformConfigIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *IdentityPlatformConfigRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	fallback := func(u *unstructured.Unstructured) string {
		ready, err := isResourceReady(u)
		if err != nil || !ready {
			return ""
		}
		obj, err := common.ToStructuredType[*IdentityPlatformConfig](u)
		if err != nil {
			return ""
		}
		identity, err := getIdentityFromIdentityPlatformConfigSpec(ctx, reader, obj)
		if err != nil {
			return ""
		}
		return identity.String()
	}
	return refs.NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}

func isResourceReady(u *unstructured.Unstructured) (bool, error) {
	conditions, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil {
		return false, err
	}
	if !found {
		return false, nil
	}
	for _, c := range conditions {
		condition, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		t, ok := condition["type"].(string)
		if !ok {
			continue
		}
		status, ok := condition["status"].(string)
		if !ok {
			continue
		}
		if t == "Ready" && status == "True" {
			return true, nil
		}
	}
	return false, nil
}
