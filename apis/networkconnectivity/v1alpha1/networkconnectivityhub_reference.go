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

	"github.com/GoogleCloudPlatform/k8s-config-connector/apis/common/identity"
	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ refs.Ref = &NetworkConnectivityHubRef{}

var NetworkConnectivityHubGVK = schema.GroupVersionKind{
	Group:   "networkconnectivity.cnrm.cloud.google.com",
	Version: "v1beta1",
	Kind:    "NetworkConnectivityHub",
}

// NetworkConnectivityHubRef is a reference to a GCP NetworkConnectivityHub.
type NetworkConnectivityHubRef struct {
	// A reference to an externally managed NetworkConnectivityHub resource.
	// Should be in the format "projects/{{projectID}}/locations/global/hubs/{{hubID}}".
	External string `json:"external,omitempty"`

	// The name of a NetworkConnectivityHub resource.
	Name string `json:"name,omitempty"`

	// The namespace of a NetworkConnectivityHub resource.
	Namespace string `json:"namespace,omitempty"`
}

func init() {
	refs.Register(&NetworkConnectivityHubRef{})
}

func (r *NetworkConnectivityHubRef) GetGVK() schema.GroupVersionKind {
	return NetworkConnectivityHubGVK
}

func (r *NetworkConnectivityHubRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *NetworkConnectivityHubRef) GetExternal() string {
	return r.External
}

func (r *NetworkConnectivityHubRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *NetworkConnectivityHubRef) ValidateExternal(ref string) error {
	id := &NetworkConnectivityHubIdentity{}
	if err := id.FromExternal(ref); err != nil {
		return err
	}
	return nil
}

func (r *NetworkConnectivityHubRef) ParseExternalToIdentity() (identity.Identity, error) {
	id := &NetworkConnectivityHubIdentity{}
	if err := id.FromExternal(r.External); err != nil {
		return nil, err
	}
	return id, nil
}

func (r *NetworkConnectivityHubRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	fallback := func(u *unstructured.Unstructured) string {
		ready, err := isHubResourceReady(u)
		if err != nil || !ready {
			return ""
		}
		projectID, err := refs.ResolveProjectID(ctx, reader, u)
		if err != nil {
			return ""
		}
		resourceID, err := refs.GetResourceID(u)
		if err != nil {
			return ""
		}
		id := &NetworkConnectivityHubIdentity{
			Project: projectID,
			Hub:     resourceID,
		}
		return id.String()
	}
	return refs.NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}

func isHubResourceReady(u *unstructured.Unstructured) (bool, error) {
	conditions, found, err := unstructured.NestedSlice(u.Object, "status", "conditions")
	if err != nil {
		return false, fmt.Errorf("getting status.conditions: %w", err)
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
