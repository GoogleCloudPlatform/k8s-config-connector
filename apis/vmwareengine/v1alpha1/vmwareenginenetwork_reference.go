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

package v1alpha1

import (
	"context"
	"fmt"

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ refsv1beta1.ExternalNormalizer = &VmwareEngineNetworkRef{}
var _ refsv1beta1.Ref = &VmwareEngineNetworkRef{}

// VmwareEngineNetworkRef is a reference to a VMwareEngineNetwork.
type VmwareEngineNetworkRef struct {
	// A reference to an externally managed VMwareEngineNetwork resource.
	// Should be in the format "projects/{{projectID}}/locations/{{location}}/vmwareEngineNetworks/{{vmwareenginenetworkID}}".
	External string `json:"external,omitempty"`

	// The name of a VMwareEngineNetwork resource.
	Name string `json:"name,omitempty"`

	// The namespace of a VMwareEngineNetwork resource.
	Namespace string `json:"namespace,omitempty"`
}

func (r *VmwareEngineNetworkRef) GetGVK() schema.GroupVersionKind {
	return VMwareEngineNetworkGVK
}

func (r *VmwareEngineNetworkRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *VmwareEngineNetworkRef) GetExternal() string {
	return r.External
}

func (r *VmwareEngineNetworkRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *VmwareEngineNetworkRef) ValidateExternal(ref string) error {
	if _, _, err := ParseVmwareEngineNetworkExternal(ref); err != nil {
		return err
	}
	return nil
}

func (r *VmwareEngineNetworkRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	external, err := r.NormalizedExternal(ctx, reader, defaultNamespace)
	if err != nil {
		return err
	}
	r.SetExternal(external)
	return nil
}

// NormalizedExternal provision the "External" value for other resource that depends on VMwareEngineNetwork.
// If the "External" is given in the other resource's spec.VMwareEngineNetworkRef, the given value will be used.
// Otherwise, the "Name" and "Namespace" will be used to query the actual VMwareEngineNetwork object from the cluster.
func (r *VmwareEngineNetworkRef) NormalizedExternal(ctx context.Context, reader client.Reader, otherNamespace string) (string, error) {
	if r.External != "" && r.Name != "" {
		return "", fmt.Errorf("cannot specify both name and external on %s reference", VMwareEngineNetworkGVK.Kind)
	}
	// From given External
	if r.External != "" {
		if _, _, err := ParseVmwareEngineNetworkExternal(r.External); err != nil {
			return "", err
		}
		return r.External, nil
	}

	// From the Config Connector object
	if r.Namespace == "" {
		r.Namespace = otherNamespace
	}
	key := types.NamespacedName{Name: r.Name, Namespace: r.Namespace}
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(VMwareEngineNetworkGVK)
	if err := reader.Get(ctx, key, u); err != nil {
		if apierrors.IsNotFound(err) {
			return "", k8s.NewReferenceNotFoundError(u.GroupVersionKind(), key)
		}
		return "", fmt.Errorf("reading referenced %s %s: %w", VMwareEngineNetworkGVK, key, err)
	}
	// Get external from status.externalRef. This is the most trustworthy place.
	actualExternalRef, _, err := unstructured.NestedString(u.Object, "status", "externalRef")
	if err != nil {
		return "", fmt.Errorf("reading status.externalRef: %w", err)
	}
	if actualExternalRef == "" {
		return "", k8s.NewReferenceNotReadyError(u.GroupVersionKind(), key)
	}
	r.External = actualExternalRef
	return r.External, nil
}
