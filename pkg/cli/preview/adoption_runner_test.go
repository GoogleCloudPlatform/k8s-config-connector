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

package preview

import (
	"context"
	"testing"

	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/schema/dclschemaloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestDetermineAdoptionControllerType(t *testing.T) {
	ctx := context.Background()
	scheme, err := newAdoptionScheme()
	if err != nil {
		t.Fatalf("newAdoptionScheme: %v", err)
	}
	kubeClient := newInMemoryKubeClient(scheme)

	t.Run("unsupported reconciler direct annotation on StorageBucket falls back to DefaultController (tf)", func(t *testing.T) {
		u := makeUnstructured("storage.cnrm.cloud.google.com/v1beta1", "StorageBucket", "default", "my-bucket")
		u.SetAnnotations(map[string]string{
			k8s.ReconcilerAnnotation: "direct",
		})
		got, err := determineAdoptionControllerType(ctx, kubeClient, u)
		if err != nil {
			t.Fatalf("determineAdoptionControllerType: %v", err)
		}
		if got != k8s.ReconcilerTypeTerraform {
			t.Errorf("controller = %q, want %q", got, k8s.ReconcilerTypeTerraform)
		}
	})

	t.Run("BigQueryTable explicit nil spec.labels stays tf while non-nil spec.labels selects direct", func(t *testing.T) {
		uNil := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryTable", "default", "tbl-nil")
		uNil.Object["spec"] = map[string]any{
			"labels": nil,
		}
		gotNil, err := determineAdoptionControllerType(ctx, kubeClient, uNil)
		if err != nil {
			t.Fatalf("determineAdoptionControllerType(nil labels): %v", err)
		}
		if gotNil != k8s.ReconcilerTypeTerraform {
			t.Errorf("nil spec.labels controller = %q, want %q", gotNil, k8s.ReconcilerTypeTerraform)
		}

		uSet := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryTable", "default", "tbl-set")
		uSet.Object["spec"] = map[string]any{
			"labels": map[string]any{"env": "prod"},
		}
		gotSet, err := determineAdoptionControllerType(ctx, kubeClient, uSet)
		if err != nil {
			t.Fatalf("determineAdoptionControllerType(non-nil labels): %v", err)
		}
		if gotSet != k8s.ReconcilerTypeDirect {
			t.Errorf("non-nil spec.labels controller = %q, want %q", gotSet, k8s.ReconcilerTypeDirect)
		}
	})

	t.Run("handwritten IAM policy kinds return exact per-kind ReconcilerType", func(t *testing.T) {
		cases := []struct {
			kind string
			want k8s.ReconcilerType
		}{
			{"IAMPolicy", k8s.ReconcilerTypeIAMPolicy},
			{"IAMPolicyMember", k8s.ReconcilerTypeIAMPolicyMember},
			{"IAMPartialPolicy", k8s.ReconcilerTypeIAMPartialPolicy},
			{"IAMAuditConfig", k8s.ReconcilerTypeIAMAuditConfig},
		}
		for _, tc := range cases {
			u := makeUnstructured("iam.cnrm.cloud.google.com/v1beta1", tc.kind, "default", "iam-obj")
			got, err := determineAdoptionControllerType(ctx, kubeClient, u)
			if err != nil {
				t.Fatalf("determineAdoptionControllerType(%s): %v", tc.kind, err)
			}
			if got != tc.want {
				t.Errorf("%s controller = %q, want %q", tc.kind, got, tc.want)
			}
		}
	})
}

func TestApplyClusterlessContainerDefaults(t *testing.T) {
	scheme, err := newAdoptionScheme()
	if err != nil {
		t.Fatalf("newAdoptionScheme: %v", err)
	}
	smLoader, err := servicemappingloader.New()
	if err != nil {
		t.Fatalf("servicemappingloader.New: %v", err)
	}
	dclSchemaLoader, err := dclschemaloader.New()
	if err != nil {
		t.Fatalf("dclschemaloader.New: %v", err)
	}
	serviceMetaLoader := dclmetadata.New()

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "team-ns",
			Annotations: map[string]string{
				k8s.ProjectIDAnnotation: "my-default-project",
			},
		},
	}

	t.Run("org-scoped Direct-only and child resources do NOT receive project-id annotation", func(t *testing.T) {
		noProjectKinds := []struct {
			apiVersion string
			kind       string
			spec       map[string]any
		}{
			{
				apiVersion: "orgpolicy.cnrm.cloud.google.com/v1beta1",
				kind:       "OrgPolicyCustomConstraint",
			},
			{
				apiVersion: "accesscontextmanager.cnrm.cloud.google.com/v1alpha1",
				kind:       "AccessContextManagerGCPUserAccessBinding",
				spec: map[string]any{
					"organizationRef": map[string]any{"external": "123456789"},
				},
			},
			{
				apiVersion: "bigtable.cnrm.cloud.google.com/v1alpha1",
				kind:       "BigtableCluster",
			},
			{
				apiVersion: "iam.cnrm.cloud.google.com/v1beta1",
				kind:       "IAMPolicy",
			},
		}
		for _, tc := range noProjectKinds {
			u := makeUnstructured(tc.apiVersion, tc.kind, "team-ns", "res-a")
			if tc.spec != nil {
				u.Object["spec"] = tc.spec
			}
			if err := applyClusterlessContainerDefaults(u, ns, scheme, smLoader, dclSchemaLoader, serviceMetaLoader); err != nil {
				t.Fatalf("applyClusterlessContainerDefaults(%s): %v", tc.kind, err)
			}
			if got := u.GetAnnotations()[k8s.ProjectIDAnnotation]; got != "" {
				t.Errorf("%s unexpectedly received %s=%q", tc.kind, k8s.ProjectIDAnnotation, got)
			}
		}

		// Org-scoped TF resource lacking organizationRef fails cleanly against a project-only Namespace
		// without stamping project-id.
		orgOnlyMissingRef := makeUnstructured("accesscontextmanager.cnrm.cloud.google.com/v1alpha1", "AccessContextManagerGCPUserAccessBinding", "team-ns", "res-b")
		if err := applyClusterlessContainerDefaults(orgOnlyMissingRef, ns, scheme, smLoader, dclSchemaLoader, serviceMetaLoader); err == nil {
			t.Errorf("expected error for AccessContextManagerGCPUserAccessBinding missing organizationRef in project-only Namespace")
		}
		if got := orgOnlyMissingRef.GetAnnotations()[k8s.ProjectIDAnnotation]; got != "" {
			t.Errorf("AccessContextManagerGCPUserAccessBinding unexpectedly received %s=%q", k8s.ProjectIDAnnotation, got)
		}
	})

	t.Run("IAMServiceAccount receives default project-id annotation from Namespace", func(t *testing.T) {
		u := makeUnstructured("iam.cnrm.cloud.google.com/v1beta1", "IAMServiceAccount", "team-ns", "my-sa")
		if err := applyClusterlessContainerDefaults(u, ns, scheme, smLoader, dclSchemaLoader, serviceMetaLoader); err != nil {
			t.Fatalf("applyClusterlessContainerDefaults(IAMServiceAccount): %v", err)
		}
		if got := u.GetAnnotations()[k8s.ProjectIDAnnotation]; got != "my-default-project" {
			t.Errorf("IAMServiceAccount %s = %q, want my-default-project", k8s.ProjectIDAnnotation, got)
		}
	})

	t.Run("webhook-before-SSA ordering captures defaulted spec.projectRef in synthetic managedFields while preserving existing managedFields", func(t *testing.T) {
		ds := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "team-ns", "my-ds")
		ds.Object["spec"] = map[string]any{"location": "US"}

		if err := applyClusterlessContainerDefaults(ds, ns, scheme, smLoader, dclSchemaLoader, serviceMetaLoader); err != nil {
			t.Fatalf("applyClusterlessContainerDefaults(BigQueryDataset): %v", err)
		}
		if err := EnsureSyntheticManagedFields(ds); err != nil {
			t.Fatalf("EnsureSyntheticManagedFields(BigQueryDataset): %v", err)
		}
		mfSet, err := k8s.GetK8sManagedFields(ds)
		if err != nil {
			t.Fatalf("k8s.GetK8sManagedFields: %v", err)
		}
		specMap, _ := ds.Object["spec"].(map[string]any)
		if !k8s.IsK8sManaged("projectRef", specMap, mfSet) {
			t.Errorf("expected defaulted spec.projectRef to be captured in synthetic FieldsV1, spec=%v", specMap)
		}

		// Pre-existing managedFields MUST be preserved verbatim.
		dsExisting := makeUnstructured("bigquery.cnrm.cloud.google.com/v1beta1", "BigQueryDataset", "team-ns", "my-ds-existing")
		dsExisting.Object["spec"] = map[string]any{"location": "US"}
		dsExisting.SetManagedFields([]metav1.ManagedFieldsEntry{
			{
				Manager:    "kubectl-client-side-apply",
				Operation:  metav1.ManagedFieldsOperationApply,
				FieldsType: k8s.ManagedFieldsTypeFieldsV1,
				FieldsV1:   &metav1.FieldsV1{Raw: []byte(`{"f:spec":{"f:location":{}}}`)},
			},
		})
		if err := applyClusterlessContainerDefaults(dsExisting, ns, scheme, smLoader, dclSchemaLoader, serviceMetaLoader); err != nil {
			t.Fatalf("applyClusterlessContainerDefaults(existing mf): %v", err)
		}
		if err := EnsureSyntheticManagedFields(dsExisting); err != nil {
			t.Fatalf("EnsureSyntheticManagedFields(existing mf): %v", err)
		}
		if got := dsExisting.GetManagedFields(); len(got) != 1 || got[0].Manager != "kubectl-client-side-apply" {
			t.Errorf("existing managedFields were overwritten: %+v", got)
		}
	})
}
