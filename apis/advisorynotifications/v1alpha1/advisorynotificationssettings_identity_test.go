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
)

func TestGetIdentityFromAdvisoryNotificationsSettingsSpec(t *testing.T) {
	loc := "global"
	tests := []struct {
		name    string
		obj     *AdvisoryNotificationsSettings
		want    *AdvisoryNotificationsSettingsIdentity
		wantErr bool
	}{
		{
			name: "valid projectRef and location",
			obj: &AdvisoryNotificationsSettings{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingsSpec{
					ProjectRef: &refsv1beta1.ProjectRef{
						External: "my-project",
					},
					Location: &loc,
				},
			},
			want: &AdvisoryNotificationsSettingsIdentity{
				Project:  "my-project",
				Location: "global",
			},
		},
		{
			name: "valid organizationRef and location",
			obj: &AdvisoryNotificationsSettings{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingsSpec{
					OrganizationRef: &refsv1beta1.OrganizationRef{
						External: "organizations/123456789",
					},
					Location: &loc,
				},
			},
			want: &AdvisoryNotificationsSettingsIdentity{
				Organization: "123456789",
				Location:     "global",
			},
		},
		{
			name: "default project from annotation and location",
			obj: &AdvisoryNotificationsSettings{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
					Annotations: map[string]string{
						"cnrm.cloud.google.com/project-id": "default-project",
					},
				},
				Spec: AdvisoryNotificationsSettingsSpec{
					Location: &loc,
				},
			},
			want: &AdvisoryNotificationsSettingsIdentity{
				Project:  "default-project",
				Location: "global",
			},
		},
		{
			name: "error when both projectRef and organizationRef are set",
			obj: &AdvisoryNotificationsSettings{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingsSpec{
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
			obj: &AdvisoryNotificationsSettings{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-settings",
					Namespace: "test-ns",
				},
				Spec: AdvisoryNotificationsSettingsSpec{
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
			got, err := getIdentityFromAdvisoryNotificationsSettingsSpec(context.Background(), nil, tt.obj)
			if (err != nil) != tt.wantErr {
				t.Fatalf("getIdentityFromAdvisoryNotificationsSettingsSpec() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, got); diff != "" {
					t.Errorf("getIdentityFromAdvisoryNotificationsSettingsSpec() mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestAdvisoryNotificationsSettings_GetIdentity(t *testing.T) {
	loc := "global"

	t.Run("organization parent", func(t *testing.T) {
		validExternalRef := "organizations/123456789/locations/global/settings"
		mismatchedExternalRef := "organizations/999999999/locations/global/settings"

		obj := &AdvisoryNotificationsSettings{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-settings",
				Namespace: "test-ns",
			},
			Spec: AdvisoryNotificationsSettingsSpec{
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
		want := &AdvisoryNotificationsSettingsIdentity{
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

		obj := &AdvisoryNotificationsSettings{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-settings",
				Namespace: "test-ns",
			},
			Spec: AdvisoryNotificationsSettingsSpec{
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
		want := &AdvisoryNotificationsSettingsIdentity{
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

		// With drifting Status.ExternalRef
		obj.Status.ExternalRef = &mismatchedExternalRef
		if _, err := obj.GetIdentity(context.Background(), nil); err == nil {
			t.Fatalf("GetIdentity() with mismatched status expected error, got nil")
		}
	})
}
