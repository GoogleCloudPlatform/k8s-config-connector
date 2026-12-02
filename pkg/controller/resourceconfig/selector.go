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

package resourceconfig

import (
	"fmt"

	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type ControllerSelector struct {
	Config *ResourcesControllerMap
}

// RequiresDirectController reports whether an object uses a feature that is
// supported only by its direct controller.
func RequiresDirectController(u *unstructured.Unstructured) (bool, error) {
	if u.GroupVersionKind().GroupKind() != (schema.GroupKind{Group: "tags.cnrm.cloud.google.com", Kind: "TagsTagBinding"}) {
		return false, nil
	}

	parentKind, _, err := unstructured.NestedString(u.Object, "spec", "parentRef", "kind")
	if err != nil {
		return false, fmt.Errorf("reading spec.parentRef.kind: %w", err)
	}
	return parentKind == "SecretManagerSecret", nil
}

func NewControllerSelector(config *ResourcesControllerMap) *ControllerSelector {
	return &ControllerSelector{
		Config: config,
	}
}

func (s *ControllerSelector) SelectController(gvk schema.GroupVersionKind, ccc *v1beta1.ConfigConnectorContext) k8s.ReconcilerType {
	// Check if there is an override in ConfigConnectorContext for the specific GVK.
	if ccc != nil && ccc.Spec.Experiments.ControllerOverrides != nil {
		if controllerType, ok := ccc.Spec.Experiments.ControllerOverrides[gvk.GroupKind().String()]; ok {
			return controllerType
		}
	}

	// Fall back to the default from the central configuration.
	for k, v := range *s.Config {
		if k.Group == gvk.Group && k.Kind == gvk.Kind {
			return v.DefaultController
		}
	}

	// Should not happen if the config is complete.
	return ""
}
