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
	"testing"

	apisrefs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs"
	k8sv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/k8s/v1alpha1"
	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestHealthcareDatasetIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		wantErr bool
		want    *HealthcareDatasetIdentity
	}{
		{
			name: "valid relative reference",
			ref:  "projects/my-project/locations/us-central1/datasets/my-dataset",
			want: &HealthcareDatasetIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Dataset:  "my-dataset",
			},
		},
		{
			name: "valid full url with https",
			ref:  "https://healthcare.googleapis.com/projects/my-project/locations/us-central1/datasets/my-dataset",
			want: &HealthcareDatasetIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Dataset:  "my-dataset",
			},
		},
		{
			name: "valid full url with //",
			ref:  "//healthcare.googleapis.com/projects/my-project/locations/us-central1/datasets/my-dataset",
			want: &HealthcareDatasetIdentity{
				Project:  "my-project",
				Location: "us-central1",
				Dataset:  "my-dataset",
			},
		},
		{
			name:    "invalid format missing dataset",
			ref:     "projects/my-project/locations/us-central1",
			wantErr: true,
		},
		{
			name:    "invalid format wrong prefix",
			ref:     "organizations/123/locations/us-central1/datasets/my-dataset",
			wantErr: true,
		},
		{
			name:    "empty string",
			ref:     "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &HealthcareDatasetIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				expectedString := "projects/my-project/locations/us-central1/datasets/my-dataset"
				if got := i.String(); got != expectedString {
					t.Errorf("String() = %v, want %v", got, expectedString)
				}
			}
		})
	}
}

func TestHealthcareDatasetIdentity_Methods(t *testing.T) {
	id := &HealthcareDatasetIdentity{
		Project:  "my-project",
		Location: "us-central1",
		Dataset:  "my-dataset",
	}

	if got := id.Host(); got != "healthcare.googleapis.com" {
		t.Errorf("Host() = %v, want %v", got, "healthcare.googleapis.com")
	}

	wantParent := "projects/my-project/locations/us-central1"
	if got := id.ParentString(); got != wantParent {
		t.Errorf("ParentString() = %v, want %v", got, wantParent)
	}

	wantString := "projects/my-project/locations/us-central1/datasets/my-dataset"
	if got := id.String(); got != wantString {
		t.Errorf("String() = %v, want %v", got, wantString)
	}
}

func TestGetIdentityFromHealthcareDatasetSpec(t *testing.T) {
	ctx := context.Background()

	resourceID := "custom-dataset-id"
	obj := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-dataset",
			Namespace: "test-ns",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location:   "us-central1",
			ResourceID: &resourceID,
		},
	}

	got, err := getIdentityFromHealthcareDatasetSpec(ctx, nil, obj)
	if err != nil {
		t.Fatalf("getIdentityFromHealthcareDatasetSpec() unexpected error: %v", err)
	}

	want := &HealthcareDatasetIdentity{
		Project:  "test-project",
		Location: "us-central1",
		Dataset:  "custom-dataset-id",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("getIdentityFromHealthcareDatasetSpec() mismatch (-want +got):\n%s", diff)
	}

	// Test default to metadata.name when resourceID is not set
	objNoResourceID := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-dataset",
			Namespace: "test-ns",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
	}

	gotDefault, err := getIdentityFromHealthcareDatasetSpec(ctx, nil, objNoResourceID)
	if err != nil {
		t.Fatalf("getIdentityFromHealthcareDatasetSpec() unexpected error: %v", err)
	}

	wantDefault := &HealthcareDatasetIdentity{
		Project:  "test-project",
		Location: "us-central1",
		Dataset:  "test-dataset",
	}

	if diff := cmp.Diff(wantDefault, gotDefault); diff != "" {
		t.Errorf("getIdentityFromHealthcareDatasetSpec() mismatch (-want +got):\n%s", diff)
	}

	// Test missing location
	objMissingLocation := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-dataset",
			Namespace: "test-ns",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
		},
	}
	if _, err := getIdentityFromHealthcareDatasetSpec(ctx, nil, objMissingLocation); err == nil {
		t.Errorf("getIdentityFromHealthcareDatasetSpec() expected error for missing location, got nil")
	}

	// Test missing project
	objMissingProject := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-dataset",
		},
		Spec: HealthcareDatasetSpec{
			Location: "us-central1",
		},
	}
	if _, err := getIdentityFromHealthcareDatasetSpec(ctx, nil, objMissingProject); err == nil {
		t.Errorf("getIdentityFromHealthcareDatasetSpec() expected error for missing project, got nil")
	}
}

func TestHealthcareDataset_GetIdentity(t *testing.T) {
	ctx := context.Background()

	// 1. Without externalRef or selfLink
	obj := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-dataset",
			Namespace: "default",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
	}

	gotIdentity, err := obj.GetIdentity(ctx, nil)
	if err != nil {
		t.Fatalf("GetIdentity() error = %v", err)
	}

	got, ok := gotIdentity.(*HealthcareDatasetIdentity)
	if !ok {
		t.Fatalf("GetIdentity() returned %T, want *HealthcareDatasetIdentity", gotIdentity)
	}

	want := &HealthcareDatasetIdentity{
		Project:  "test-project",
		Location: "us-central1",
		Dataset:  "my-dataset",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
	}

	// 2. With matching status.externalRef
	extRef := "projects/test-project/locations/us-central1/datasets/my-dataset"
	objWithExtRef := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-dataset",
			Namespace: "default",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			ExternalRef: &extRef,
		},
	}

	gotIdentity2, err := objWithExtRef.GetIdentity(ctx, nil)
	if err != nil {
		t.Fatalf("GetIdentity() with ExternalRef error = %v", err)
	}
	if diff := cmp.Diff(want, gotIdentity2.(*HealthcareDatasetIdentity)); diff != "" {
		t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
	}

	// 3. With mismatched status.externalRef
	mismatchedExtRef := "projects/test-project/locations/us-central1/datasets/other-dataset"
	objWithMismatch := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-dataset",
			Namespace: "default",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			ExternalRef: &mismatchedExtRef,
		},
	}
	if _, err := objWithMismatch.GetIdentity(ctx, nil); err == nil {
		t.Errorf("GetIdentity() expected error on mismatched externalRef, got nil")
	}

	// 4. With matching status.selfLink fallback
	selfLink := "projects/test-project/locations/us-central1/datasets/my-dataset"
	objWithSelfLink := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-dataset",
			Namespace: "default",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			SelfLink: &selfLink,
		},
	}

	gotIdentity3, err := objWithSelfLink.GetIdentity(ctx, nil)
	if err != nil {
		t.Fatalf("GetIdentity() with SelfLink error = %v", err)
	}
	if diff := cmp.Diff(want, gotIdentity3.(*HealthcareDatasetIdentity)); diff != "" {
		t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
	}

	// 5. With mismatched status.selfLink
	mismatchedSelfLink := "projects/test-project/locations/us-central1/datasets/diff-dataset"
	objWithMismatchSelfLink := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "my-dataset",
			Namespace: "default",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			SelfLink: &mismatchedSelfLink,
		},
	}
	if _, err := objWithMismatchSelfLink.GetIdentity(ctx, nil); err == nil {
		t.Errorf("GetIdentity() expected error on mismatched selfLink, got nil")
	}
}

func TestHealthcareDatasetRef_Normalize(t *testing.T) {
	ctx := context.Background()

	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)

	readyDataset := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ready-dataset",
			Namespace: "test-ns",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			Conditions: []k8sv1alpha1.Condition{
				{
					Type:   "Ready",
					Status: "True",
				},
			},
		},
	}

	datasetWithSelfLink := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "selflink-dataset",
			Namespace: "test-ns",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			SelfLink: func(s string) *string { return &s }("projects/test-project/locations/us-central1/datasets/selflink-dataset"),
		},
	}

	notReadyDataset := &HealthcareDataset{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "not-ready-dataset",
			Namespace: "test-ns",
		},
		Spec: HealthcareDatasetSpec{
			ProjectRef: apisrefs.ProjectRef{
				External: "test-project",
			},
			Location: "us-central1",
		},
		Status: HealthcareDatasetStatus{
			Conditions: []k8sv1alpha1.Condition{
				{
					Type:   "Ready",
					Status: "False",
				},
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(readyDataset, datasetWithSelfLink, notReadyDataset).Build()

	tests := []struct {
		name             string
		ref              *HealthcareDatasetRef
		defaultNamespace string
		wantErr          bool
		wantExternal     string
	}{
		{
			name: "external reference valid",
			ref: &HealthcareDatasetRef{
				External: "projects/p1/locations/l1/datasets/d1",
			},
			defaultNamespace: "test-ns",
			wantErr:          false,
			wantExternal:     "projects/p1/locations/l1/datasets/d1",
		},
		{
			name: "external reference invalid",
			ref: &HealthcareDatasetRef{
				External: "invalid/format",
			},
			defaultNamespace: "test-ns",
			wantErr:          true,
		},
		{
			name: "by name and namespace when ready",
			ref: &HealthcareDatasetRef{
				Name:      "ready-dataset",
				Namespace: "test-ns",
			},
			defaultNamespace: "test-ns",
			wantErr:          false,
			wantExternal:     "projects/test-project/locations/us-central1/datasets/ready-dataset",
		},
		{
			name: "by name with default namespace when ready",
			ref: &HealthcareDatasetRef{
				Name: "ready-dataset",
			},
			defaultNamespace: "test-ns",
			wantErr:          false,
			wantExternal:     "projects/test-project/locations/us-central1/datasets/ready-dataset",
		},
		{
			name: "by name with status.selfLink fallback",
			ref: &HealthcareDatasetRef{
				Name:      "selflink-dataset",
				Namespace: "test-ns",
			},
			defaultNamespace: "test-ns",
			wantErr:          false,
			wantExternal:     "projects/test-project/locations/us-central1/datasets/selflink-dataset",
		},
		{
			name: "by name and namespace when not ready",
			ref: &HealthcareDatasetRef{
				Name:      "not-ready-dataset",
				Namespace: "test-ns",
			},
			defaultNamespace: "test-ns",
			wantErr:          true,
		},
		{
			name: "by name when not found",
			ref: &HealthcareDatasetRef{
				Name:      "non-existent",
				Namespace: "test-ns",
			},
			defaultNamespace: "test-ns",
			wantErr:          true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.ref.Normalize(ctx, fakeClient, tt.defaultNamespace)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Normalize() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if tt.ref.External != tt.wantExternal {
					t.Errorf("Normalize() ref.External = %v, want %v", tt.ref.External, tt.wantExternal)
				}
				if tt.ref.Name != "" || tt.ref.Namespace != "" {
					t.Errorf("Normalize() Name/Namespace not cleared: name=%q, ns=%q", tt.ref.Name, tt.ref.Namespace)
				}
			}
		})
	}
}

func TestHealthcareDatasetRef_Interface(t *testing.T) {
	ref := &HealthcareDatasetRef{
		Name:      "test-dataset",
		Namespace: "test-ns",
	}

	if got := ref.GetGVK(); got != HealthcareDatasetGVK {
		t.Errorf("GetGVK() = %v, want %v", got, HealthcareDatasetGVK)
	}

	wantNN := types.NamespacedName{
		Name:      "test-dataset",
		Namespace: "test-ns",
	}
	if gotNN := ref.GetNamespacedName(); gotNN != wantNN {
		t.Errorf("GetNamespacedName() = %v, want %v", gotNN, wantNN)
	}

	externalVal := "projects/p1/locations/l1/datasets/d1"
	ref.SetExternal(externalVal)
	if got := ref.GetExternal(); got != externalVal {
		t.Errorf("GetExternal() = %v, want %v", got, externalVal)
	}
	if ref.Name != "" || ref.Namespace != "" {
		t.Errorf("SetExternal() did not clear Name/Namespace")
	}

	if err := ref.ValidateExternal(externalVal); err != nil {
		t.Errorf("ValidateExternal(%q) unexpected error: %v", externalVal, err)
	}
	if err := ref.ValidateExternal("invalid"); err == nil {
		t.Errorf("ValidateExternal(invalid) expected error, got nil")
	}

	id, err := ref.ParseExternalToIdentity()
	if err != nil {
		t.Fatalf("ParseExternalToIdentity() error = %v", err)
	}
	datasetID, ok := id.(*HealthcareDatasetIdentity)
	if !ok {
		t.Fatalf("ParseExternalToIdentity() returned %T, want *HealthcareDatasetIdentity", id)
	}
	wantID := &HealthcareDatasetIdentity{
		Project:  "p1",
		Location: "l1",
		Dataset:  "d1",
	}
	if diff := cmp.Diff(wantID, datasetID); diff != "" {
		t.Errorf("ParseExternalToIdentity() mismatch (-want +got):\n%s", diff)
	}
}
