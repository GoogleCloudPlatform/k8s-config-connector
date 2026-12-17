// Copyright 2024 Google LLC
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
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ Ref = &SQLInstanceRef{}

type SQLInstanceRef struct {
	/* The SQLInstance selfLink, when not managed by Config Connector. */
	External string `json:"external,omitempty"`
	/* The `name` field of a `SQLInstance` resource. */
	Name string `json:"name,omitempty"`
	/* The `namespace` field of a `SQLInstance` resource. */
	Namespace string `json:"namespace,omitempty"`
}

// TrimSQLInstanceURIPrefix trims known GCP SQL URL and URI prefixes
// to normalize the resource path to projects/{{project}}/... format.
func TrimSQLInstanceURIPrefix(ref string) string {
	prefixes := []string{
		"https://sqladmin.googleapis.com/sql/v1beta4/",
		"https://sqladmin.googleapis.com/v1beta4/",
		"https://sqladmin.googleapis.com/v1/",
		"https://sqladmin.googleapis.com/",
		"https://www.googleapis.com/sql/v1beta4/",
		"https://www.googleapis.com/v1beta4/",
		"https://www.googleapis.com/v1/",
		"https://www.googleapis.com/",
		"//sqladmin.googleapis.com/",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(ref, p) {
			return strings.TrimPrefix(ref, p)
		}
	}
	return ref
}

func (r *SQLInstanceRef) GetGVK() schema.GroupVersionKind {
	return schema.GroupVersionKind{
		Group:   "sql.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "SQLInstance",
	}
}

func (r *SQLInstanceRef) GetNamespacedName() types.NamespacedName {
	return types.NamespacedName{
		Name:      r.Name,
		Namespace: r.Namespace,
	}
}

func (r *SQLInstanceRef) GetExternal() string {
	return r.External
}

func (r *SQLInstanceRef) SetExternal(ref string) {
	r.External = ref
	r.Name = ""
	r.Namespace = ""
}

func (r *SQLInstanceRef) ValidateExternal(ref string) error {
	trimmed := TrimSQLInstanceURIPrefix(ref)
	tokens := strings.Split(trimmed, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "instances" {
		return nil
	}
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" {
		return nil
	}
	return fmt.Errorf("format of sqlinstance external=%q was not known (use projects/<projectId>/instances/<instanceName> or projects/<projectId>/locations/<location>/instances/<instanceName>)", ref)
}

func (r *SQLInstanceRef) Normalize(ctx context.Context, reader client.Reader, defaultNamespace string) error {
	if r.External != "" {
		r.External = TrimSQLInstanceURIPrefix(r.External)
		tokens := strings.Split(r.External, "/")
		if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" {
			r.External = "projects/" + tokens[1] + "/instances/" + tokens[5]
		}
	}

	fallback := func(u *unstructured.Unstructured) string {
		selfLink, _, _ := unstructured.NestedString(u.Object, "status", "selfLink")
		if selfLink != "" {
			trimmed := TrimSQLInstanceURIPrefix(selfLink)
			tokens := strings.Split(trimmed, "/")
			if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "instances" {
				return trimmed
			}
			if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" {
				return "projects/" + tokens[1] + "/instances/" + tokens[5]
			}
		}
		return ""
	}
	return NormalizeWithFallback(ctx, reader, r, defaultNamespace, fallback)
}

type SQLInstance struct {
	ProjectID       string
	Location        string
	SQLInstanceName string
}

func (s *SQLInstance) String() string {
	return "projects/" + s.ProjectID + "/locations/" + s.Location + "/instances/" + s.SQLInstanceName
}

func (s *SQLInstance) ConnectionName() string {
	return s.ProjectID + ":" + s.Location + ":" + s.SQLInstanceName
}

func ResolveSQLInstanceRef(ctx context.Context, reader client.Reader, obj client.Object, ref *SQLInstanceRef) (*SQLInstance, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.Name == "" && ref.External == "" {
		return nil, fmt.Errorf("must specify either name or external on instanceRef")
	}
	if ref.External != "" && ref.Name != "" {
		return nil, fmt.Errorf("cannot specify both spec.instanceRef.name and spec.instanceRef.external")
	}

	if ref.External != "" {
		trimmed := TrimSQLInstanceURIPrefix(ref.External)
		// External should be in the `projects/[projectID]/locations/[Location]/instances/[instanceName]` or `projects/[projectID]/instances/[instanceName]` format.
		tokens := strings.Split(trimmed, "/")
		if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "instances" {
			return &SQLInstance{
				ProjectID:       tokens[1],
				Location:        tokens[3],
				SQLInstanceName: tokens[5],
			}, nil
		}
		if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "instances" {
			return &SQLInstance{
				ProjectID:       tokens[1],
				SQLInstanceName: tokens[3],
			}, nil
		}
		return nil, fmt.Errorf("format of sqlinstance external=%q was not known (use projects/<projectId>/locations/[Location]/instances/<instanceName> or projects/<projectId>/instances/<instanceName>)", ref.External)
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = obj.GetNamespace()
	}

	sqlinstance := &unstructured.Unstructured{}
	sqlinstance.SetGroupVersionKind(schema.GroupVersionKind{
		Group:   "sql.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "SQLInstance",
	})
	if err := reader.Get(ctx, key, sqlinstance); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("referenced SQLInstance %v not found", key)
		}
		return nil, fmt.Errorf("error reading referenced SQLInstance %v: %w", key, err)
	}

	resourceID, _, err := unstructured.NestedString(sqlinstance.Object, "spec", "resourceID")
	if err != nil {
		return nil, fmt.Errorf("reading spec.resourceID from SQLInstance %s/%s: %w", sqlinstance.GetNamespace(), sqlinstance.GetName(), err)
	}
	if resourceID == "" {
		resourceID = sqlinstance.GetName()
	}

	location, _, err := unstructured.NestedString(sqlinstance.Object, "spec", "region")
	if err != nil {
		return nil, fmt.Errorf("reading spec.region from SQLInstance %s/%s: %w", sqlinstance.GetNamespace(), sqlinstance.GetName(), err)
	}

	projectID, err := ResolveProjectID(ctx, reader, sqlinstance)
	if err != nil {
		return nil, err
	}

	return &SQLInstance{
		ProjectID:       projectID,
		Location:        location,
		SQLInstanceName: resourceID,
	}, nil
}

func ResolveSQLInstanceID(ctx context.Context, reader client.Reader, obj *unstructured.Unstructured) (string, error) {
	instanceRefExternal, _, _ := unstructured.NestedString(obj.Object, "spec", "instanceRef", "external")
	if instanceRefExternal != "" {
		instanceRef := &SQLInstanceRef{
			External: instanceRefExternal,
		}
		instance, err := ResolveSQLInstanceRef(ctx, reader, obj, instanceRef)
		if err != nil {
			return "", fmt.Errorf("cannot parse instanceRef.external %q in %v %v/%v: %w", instanceRefExternal, obj.GetKind(), obj.GetNamespace(), obj.GetName(), err)
		}
		return instance.SQLInstanceName, nil
	}

	instanceRefName, _, _ := unstructured.NestedString(obj.Object, "spec", "instanceRef", "name")
	if instanceRefName != "" {
		namespace, _, _ := unstructured.NestedString(obj.Object, "spec", "instanceRef", "namespace")
		instanceRef := &SQLInstanceRef{
			Name:      instanceRefName,
			Namespace: namespace,
		}
		if instanceRef.Namespace == "" {
			instanceRef.Namespace = obj.GetNamespace()
		}
		instance, err := ResolveSQLInstanceRef(ctx, reader, obj, instanceRef)
		if err != nil {
			return "", fmt.Errorf("cannot parse instanceRef.name %q in %v %v/%v: %w", instanceRefName, obj.GetKind(), obj.GetNamespace(), obj.GetName(), err)
		}
		return instance.SQLInstanceName, nil
	}

	return "", fmt.Errorf("cannot find instance id for %v %v/%v", obj.GetKind(), obj.GetNamespace(), obj.GetName())
}
