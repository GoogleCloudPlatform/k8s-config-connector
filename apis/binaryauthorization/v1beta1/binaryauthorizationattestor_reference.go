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

var _ refs.Ref = &BinaryAuthorizationAttestorRef{}

// BinaryAuthorizationAttestorRef is a reference to a GCP BinaryAuthorizationAttestor.
type BinaryAuthorizationAttestorRef struct {
	// A reference to an externally managed BinaryAuthorizationAttestor resource.
	// Should be in the format "projects/{{projectID}}/attestors/{{attestorID}}".
	External string `json:"external,omitempty"`

	// The name of a BinaryAuthorizationAttestor resource.
	Name string `json:"name,omitempty"`

	// The namespace of a BinaryAuthorizationAttestor resource.
	Namespace string `json:"namespace,omitempty"`
}

func init() {
	refs.Register(&BinaryAuthorizationAttestorRef{}, &BinaryAuthorizationAttestor{})
}

func (r *BinaryAuthorizationAttestorRef) GetGVK() schema.GroupVersionKind {
	return BinaryAuthorizationAttestorGVK
}

func (r *BinaryAuthorizationAttestorRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *BinaryAuthorizationAttestorRef) GetExternal() string {
	return r.External
}

func (r *BinaryAuthorizationAttestorRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *BinaryAuthorizationAttestorRef) ValidateExternal(ref string) error {
	id := &BinaryAuthorizationAttestorIdentity{}
	if err := id.FromExternal(ref); err != nil {
		return err
	}
	return nil
}

func (r *BinaryAuthorizationAttestorRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &BinaryAuthorizationAttestorIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *BinaryAuthorizationAttestorRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	fallback := func(u *unstructured.Unstructured) string {
		ready, err := isBinaryAuthorizationAttestorReady(u)
		if err != nil || !ready {
			return ""
		}

		obj, err := common.ToStructuredType[*BinaryAuthorizationAttestor](u)
		if err != nil {
			return ""
		}
		identity, err := getIdentityFromBinaryAuthorizationAttestorSpec(ctx, reader, obj)
		if err != nil {
			return ""
		}
		return identity.String()
	}
	return refs.NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}

func isBinaryAuthorizationAttestorReady(u *unstructured.Unstructured) (bool, error) {
	if externalRef, _, _ := unstructured.NestedString(u.Object, "status", "externalRef"); externalRef != "" {
		return true, nil
	}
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
		if condition["type"] == "Ready" && condition["status"] == "True" {
			return true, nil
		}
	}
	return false, nil
}
