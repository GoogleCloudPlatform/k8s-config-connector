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

	billingv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/billing/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	"github.com/google/go-cmp/cmp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

func TestLoggingSettingIdentity_FromExternal(t *testing.T) {
	tests := []struct {
		name       string
		ref        string
		wantErr    bool
		want       *LoggingSettingIdentity
		wantString string
		wantParent string
	}{
		{
			name:       "project scope",
			ref:        "projects/test-project/settings",
			want:       &LoggingSettingIdentity{Project: "test-project"},
			wantString: "projects/test-project/settings",
			wantParent: "projects/test-project",
		},
		{
			name:       "folder scope",
			ref:        "folders/123456/settings",
			want:       &LoggingSettingIdentity{Folder: "123456"},
			wantString: "folders/123456/settings",
			wantParent: "folders/123456",
		},
		{
			name:       "organization scope",
			ref:        "organizations/789012/settings",
			want:       &LoggingSettingIdentity{Organization: "789012"},
			wantString: "organizations/789012/settings",
			wantParent: "organizations/789012",
		},
		{
			name:       "billing account scope",
			ref:        "billingAccounts/012345-678901-ABCDEF/settings",
			want:       &LoggingSettingIdentity{BillingAccount: "012345-678901-ABCDEF"},
			wantString: "billingAccounts/012345-678901-ABCDEF/settings",
			wantParent: "billingAccounts/012345-678901-ABCDEF",
		},
		{
			name:    "invalid format",
			ref:     "invalid/format",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := &LoggingSettingIdentity{}
			err := i.FromExternal(tt.ref)
			if (err != nil) != tt.wantErr {
				t.Fatalf("FromExternal() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if diff := cmp.Diff(tt.want, i); diff != "" {
					t.Errorf("FromExternal() mismatch (-want +got):\n%s", diff)
				}
				if got := i.String(); got != tt.wantString {
					t.Errorf("String() = %q, want %q", got, tt.wantString)
				}
				if got := i.ParentString(); got != tt.wantParent {
					t.Errorf("ParentString() = %q, want %q", got, tt.wantParent)
				}
				if got := i.Host(); got != "logging.googleapis.com" {
					t.Errorf("Host() = %q, want %q", got, "logging.googleapis.com")
				}
			}
		})
	}
}

func TestLoggingSettingIdentity_GetIdentityFromSpec(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = AddToScheme(scheme)
	_ = billingv1alpha1.AddToScheme(scheme)
	client := fake.NewClientBuilder().WithScheme(scheme).Build()

	t.Run("projectRef specified", func(t *testing.T) {
		obj := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
			},
		}
		id, err := getIdentityFromLoggingSettingSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Project != "spec-project" {
			t.Errorf("unexpected identity: %+v", id)
		}
	})

	t.Run("folderRef specified", func(t *testing.T) {
		obj := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				FolderRef: &refsv1beta1.FolderRef{External: "folders/123456"},
			},
		}
		id, err := getIdentityFromLoggingSettingSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Folder != "123456" {
			t.Errorf("unexpected identity: %+v", id)
		}
	})

	t.Run("organizationRef specified", func(t *testing.T) {
		obj := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				OrganizationRef: &refsv1beta1.OrganizationRef{External: "organizations/789012"},
			},
		}
		id, err := getIdentityFromLoggingSettingSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.Organization != "789012" {
			t.Errorf("unexpected identity: %+v", id)
		}
	})

	t.Run("billingAccountRef specified", func(t *testing.T) {
		obj := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				BillingAccountRef: &billingv1alpha1.BillingAccountRef{External: "billingAccounts/012345-678901-ABCDEF"},
			},
		}
		id, err := getIdentityFromLoggingSettingSpec(context.Background(), client, obj)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if id.BillingAccount != "012345-678901-ABCDEF" {
			t.Errorf("unexpected identity: %+v", id)
		}
	})

	t.Run("multiple parents error", func(t *testing.T) {
		obj := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
				FolderRef:  &refsv1beta1.FolderRef{External: "123456"},
			},
		}
		_, err := getIdentityFromLoggingSettingSpec(context.Background(), client, obj)
		if err == nil {
			t.Fatal("expected error with multiple parents specified, got nil")
		}
	})

	t.Run("GetIdentity cross-check with status", func(t *testing.T) {
		matchingExternal := "projects/spec-project/settings"
		mismatchExternal := "projects/other-project/settings"

		objMatching := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
			},
			Status: LoggingSettingStatus{
				ExternalRef: &matchingExternal,
			},
		}
		_, err := objMatching.GetIdentity(context.Background(), client)
		if err != nil {
			t.Fatalf("unexpected error for matching status: %v", err)
		}

		objMismatch := &LoggingSetting{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-setting",
				Namespace: "default",
			},
			Spec: LoggingSettingSpec{
				ProjectRef: &refsv1beta1.ProjectRef{External: "spec-project"},
			},
			Status: LoggingSettingStatus{
				ExternalRef: &mismatchExternal,
			},
		}
		_, err = objMismatch.GetIdentity(context.Background(), client)
		if err == nil {
			t.Fatal("expected error for mismatching status, got nil")
		}
	})
}

func TestLoggingSettingRef(t *testing.T) {
	ref := &LoggingSettingRef{
		External: "projects/my-project/settings",
	}
	if err := ref.ValidateExternal(ref.External); err != nil {
		t.Fatalf("ValidateExternal() unexpected error: %v", err)
	}
	id, err := ref.ParseExternalToIdentity()
	if err != nil {
		t.Fatalf("ParseExternalToIdentity() unexpected error: %v", err)
	}
	if id.String() != "projects/my-project/settings" {
		t.Errorf("ParseExternalToIdentity() = %q, want %q", id.String(), "projects/my-project/settings")
	}

	invalidRef := &LoggingSettingRef{
		External: "invalid/external/string",
	}
	if err := invalidRef.ValidateExternal(invalidRef.External); err == nil {
		t.Fatal("ValidateExternal() expected error for invalid external, got nil")
	}
}
