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

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ refs.Ref = &DLPInspectTemplateRef{}

var DLPInspectTemplateGVK = schema.GroupVersionKind{
	Group:   "dlp.cnrm.cloud.google.com",
	Version: "v1beta1",
	Kind:    "DLPInspectTemplate",
}

func init() {
	refs.Register(&DLPInspectTemplateRef{})
}

type DLPInspectTemplateRef struct {
	// A reference to an externally managed DLP Inspect Template.
	// Should be in the format `projects/[project_id]/locations/[location]/inspectTemplates/[inspect_template]`.
	External string `json:"external,omitempty"`

	// The `name` of a `DLPInspectTemplate` resource.
	Name string `json:"name,omitempty"`

	// The `namespace` of a `DLPInspectTemplate` resource.
	Namespace string `json:"namespace,omitempty"`
}

func (r *DLPInspectTemplateRef) GetGVK() schema.GroupVersionKind {
	return DLPInspectTemplateGVK
}

func (r *DLPInspectTemplateRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *DLPInspectTemplateRef) GetExternal() string {
	return r.External
}

func (r *DLPInspectTemplateRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *DLPInspectTemplateRef) ValidateExternal(ref string) error {
	if !strings.HasPrefix(ref, "projects/") || !strings.Contains(ref, "/inspectTemplates/") {
		return fmt.Errorf("invalid external format for DLPInspectTemplateRef: %q", ref)
	}
	return nil
}

func (r *DLPInspectTemplateRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	return refs.NormalizeWithFallback(ctx, reader, r, defaultNamespace, func(u *unstructured.Unstructured) string {
		resourceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID")
		if resourceID == "" {
			resourceID, _, _ = unstructured.NestedString(u.Object, "status", "resourceID")
		}
		if resourceID == "" {
			resourceID, _, _ = unstructured.NestedString(u.Object, "status", "externalRef")
		}
		if resourceID == "" {
			resourceID, _, _ = unstructured.NestedString(u.Object, "status", "name")
		}
		if resourceID == "" {
			return ""
		}
		if strings.HasPrefix(resourceID, "projects/") {
			return resourceID
		}
		projectID, _, _ := unstructured.NestedString(u.Object, "spec", "projectRef", "external")
		projectID = strings.TrimPrefix(projectID, "projects/")
		location, _, _ := unstructured.NestedString(u.Object, "spec", "location")
		if projectID != "" && location != "" {
			return fmt.Sprintf("projects/%s/locations/%s/inspectTemplates/%s", projectID, location, resourceID)
		}
		return ""
	})
}

type DLPDeidentifyTemplateRef struct {
	// A reference to an externally managed DLP Deidentify Template.
	// Should be in the format `projects/[project_id]/locations/[location]/deidentifyTemplates/[deidentify_template]`.
	External string `json:"external,omitempty"`

	// The `name` of a `DLPDeidentifyTemplate` resource.
	Name string `json:"name,omitempty"`

	// The `namespace` of a `DLPDeidentifyTemplate` resource.
	Namespace string `json:"namespace,omitempty"`
}
