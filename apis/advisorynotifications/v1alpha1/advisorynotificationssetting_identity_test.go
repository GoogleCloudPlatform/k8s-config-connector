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

	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestGetIdentityFromAdvisoryNotificationsSettingSpec(t *testing.T) {
	loc := "global"
	tests := []struct {
		name    string
		obj     *AdvisoryNotificationsSetting
		want    *AdvisoryNotificationsSettingIdentity
		wantErr bool
	}{
		{
			name: "valid projectRef and location",
			obj: &AdvisoryNotificationsSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					Location: &loc,
				},
			},
			want: &AdvisoryNotificationsSettingIdentity{
				Project:  "my-project",
				Location: "global",
			},
		},
		{
			name: "valid organizationRef and location",
			obj: &AdvisoryNotificationsSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingSpec{
					OrganizationRef: &refsv1beta1.OrganizationRef{
						External: "organizations/123456789",
					},
					Location: &loc,
				},
			},
			want: &AdvisoryNotificationsSettingIdentity{
				Organization: "123456789",
				Location:     "global",
			},
		},
		{
			name: "default project from annotation and location",
			obj: &AdvisoryNotificationsSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "default-project",
					},
				},
				Spec: AdvisoryNotificationsSettingSpec{
					Location: &loc,
				},
			},
			want: &AdvisoryNotificationsSettingIdentity{
				Project:  "default-project",
				Location: "global",
			},
		},
		{
			name: "error when both projectRef and organizationRef are set",
			obj: &AdvisoryNotificationsSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					OrganizationRef: &refsv1beta1.OrganizationRef{
						External: "organizations/123456789",
					},
					Location: &loc,
				},
			},
			wantErr: true,
		},
		{
			name: "missing location",
			obj: &AdvisoryNotificationsSetting{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getIdentityFromAdvisoryNotificationsSettingSpec(context.Background(), nil, tt.obj)
			if (err != nil) != tt.wantErr {
				t.Fatalf("getIdentityFromAdvisoryNotificationsSettingSpec() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("getIdentityFromAdvisoryNotificationsSettingSpec() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestAdvisoryNotificationsSetting_GetIdentity(t *testing.T) {
	loc := "global"

	t.Run("organization parent", func(t *testing.T) {
		validExternalRef := "organizations/123456789/locations/global/settings"
		mismatchedExternalRef := "organizations/999999999/locations/global/settings"

		obj := &AdvisoryNotificationsSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-settings",
				Namespace: "test-ns",
			},
			Spec: AdvisoryNotificationsSettingSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{
					External: "organizations/123456789",
				},
				Location: &loc,
			},
		}

		got, err := obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}
		want := &AdvisoryNotificationsSettingIdentity{
			Organization: "123456789",
			Location:     "global",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}

		// With matching Status.ExternalRef
		obj.Status.ExternalRef = &validExternalRef
		got, err = obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() with matching status error = %v", err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}

		// With drifting Status.ExternalRef
		obj.Status.ExternalRef = &mismatchedExternalRef
		if _, err := obj.GetIdentity(context.Background(), nil); err == nil {
			t.Fatalf("GetIdentity() with mismatched status expected error, got nil")
		}
	})

	t.Run("project parent", func(t *testing.T) {
		validExternalRef := "projects/my-project/locations/global/settings"
		mismatchedExternalRef := "projects/other-project/locations/global/settings"

		obj := &AdvisoryNotificationsSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-settings",
				Namespace: "test-ns",
			},
			Spec: AdvisoryNotificationsSettingSpec{
				ProjectRef: &refsv1beta1.ProjectRef{
					External: "my-project",
				},
				Location: &loc,
			},
		}

		got, err := obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() error = %v", err)
		}
		want := &AdvisoryNotificationsSettingIdentity{
			Project:  "my-project",
			Location: "global",
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}

		// With matching Status.ExternalRef
		obj.Status.ExternalRef = &validExternalRef
		got, err = obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() with matching status error = %v", err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}

		// With numeric project number in Status.ExternalRef
		numericExternalRef := "projects/123456789/locations/global/settings"
		obj.Status.ExternalRef = &numericExternalRef
		got, err = obj.GetIdentity(context.Background(), nil)
		if err != nil {
			t.Fatalf("GetIdentity() with numeric status error = %v", err)
		}
		numericWant := &AdvisoryNotificationsSettingIdentity{
			Project:  "123456789",
			Location: "global",
		}
		if diff := cmp.Diff(numericWant, got); diff != "" {
			t.Errorf("GetIdentity() mismatch (-want +got):\n%s", diff)
		}

		// With reader and matching Project resource in cluster
		scheme := runtime.NewScheme()
		matchingProject := &unstructured.Unstructured{}
		matchingProject.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "resourcemanager.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "Project",
		})
		matchingProject.SetName("my-project")
		matchingProject.SetNamespace("test-ns")
		if err := unstructured.SetNestedField(matchingProject.Object, "123456789", "status", "number"); err != nil {
			t.Fatalf("SetNestedField status.number: %v", err)
		}
		matchingReader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(matchingProject).Build()
		got, err = obj.GetIdentity(context.Background(), matchingReader)
		if err != nil {
			t.Fatalf("GetIdentity() with matching Project resource error = %v", err)
		}
		if diff := cmp.Diff(numericWant, got); diff != "" {
			t.Errorf("GetIdentity() with matching Project resource mismatch (-want +got):\n%s", diff)
		}

		// With reader and mismatching Project resource in cluster
		mismatchingProject := &unstructured.Unstructured{}
		mismatchingProject.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "resourcemanager.cnrm.cloud.google.com",
			Version: "v1beta1",
			Kind:    "Project",
		})
		mismatchingProject.SetName("my-project")
		mismatchingProject.SetNamespace("test-ns")
		if err := unstructured.SetNestedField(mismatchingProject.Object, "999999999", "status", "number"); err != nil {
			t.Fatalf("SetNestedField status.number: %v", err)
		}
		mismatchingReader := fake.NewClientBuilder().WithScheme(scheme).WithObjects(mismatchingProject).Build()
		if _, err := obj.GetIdentity(context.Background(), mismatchingReader); err == nil {
			t.Fatalf("GetIdentity() with mismatching Project resource expected error, got nil")
		}

		// With drifting Status.ExternalRef
		obj.Status.ExternalRef = &mismatchedExternalRef
		if _, err := obj.GetIdentity(context.Background(), nil); err == nil {
			t.Fatalf("GetIdentity() with mismatched status expected error, got nil")
		}
	})
}
